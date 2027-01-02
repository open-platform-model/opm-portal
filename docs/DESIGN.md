# OPM portal design

The portal's design record: the problem it solves, how it is built, the decisions that bind every
change, and the questions still open. Plan and progress live in [ROADMAP.md](../ROADMAP.md);
mechanism lives in the OpenSpec changes under `openspec/`.

**Numbering.** Decisions D1 to D11, their requirements and the open questions OQ1 to OQ20 were
the numbers of the portal enhancement until that entry was withdrawn on 2026-10-05. The numbers
are unchanged. Numbers added here start at D12 and OQ21. The 2026-10-05 answers for the in-cluster milestone added D2:R7, D6:R10, D8:R5, D8:R6,
D11:R6, D12 and OQ21, and closed OQ2, OQ6, OQ8 and OQ20. D13 (2026-10-05) lets local mode run
in a Pod as a test tool. D14 to D18 and OQ22 to OQ25 (2026-10-05) come with the web UI redesign
(OpenSpec change `redesign-web-ui`), which also narrows OQ18. D19, D20, D9:R6, D14:R7 and OQ26
(2026-10-06) come with the canvas alignment (OpenSpec changes `align-shell-and-tokens`,
`align-platform-installed-catalog`, `align-owner-pages` and `align-graph`), which also amends D1,
D3 and D4:R5 and widens OQ25. The never-merged enhancements PR 101 drafted
the same answers under other numbers (for OQ20 and for the version floor); those
numbers were never adopted, and this file's are the only ones. D11:R7 (2026-10-12) lets the role
list EndpointSlices for the ready count of a Service (OpenSpec change `show-service-endpoints`).
D21 and D22 (2027-01-02) come with the redesign in Loom's design system (OpenSpec change
`redesign-ui-with-loom`), which also amends D3, D4:R5, D9, D14, D17, D18 and D19 and closes OQ25.

## Citing this record

The citation rule is in the workspace file `references/enhancements.md`. This record adds one
form, `portal:Dn`: cite a portal decision as `portal:D7`, a requirement as `portal:D7:R4`, several
decisions as `portal:D3/D4`, several requirements of one decision as `portal:D6:R2/R8`, and a
question as `portal:OQ20`. A bare `D7` names nothing outside this file. Inside this file, decisions
refer to one another without the `portal:` head.

Archived OpenSpec changes cite these decisions as `portal:Dn` too. No new text may cite the
withdrawn entry.

## How this file is maintained

- **Numbers are permanent.** A decision, requirement or question number is never reused or
  renumbered. A withdrawn one keeps a one-line tombstone.
- **Decision text states what is true now.** A changed decision is edited in place, in the PR that
  changes the behavior, and the position it replaces moves to *Alternatives considered* with the
  evidence that retired it. The file never holds two conflicting decisions.
- **A decision binds a from-scratch rewrite.** Contract, policy and scope belong here; how the
  portal caches, which libraries it uses and how packages are laid out belong in OpenSpec changes.
- **Every decision names its source:** an owner decision, a measurement in
  [docs/design/evidence/](design/evidence/), or a supervisor ruling, which says so and waits for the
  owner.
- **A question closes with a status:** `resolved-by-Dn`, `answered`, `deferred-to-<entry or
  milestone>`, or `withdrawn`. An open one says whether it blocks a milestone.
- **Writes of any kind need a new decision first.** V2 writes build on enhancement 0027; a portal
  change that delivers a line of an enhancement's `tasks.md` names that enhancement in its proposal
  (`Delivers NNNN, task X.Y.`).

## Summary

**V1 only reads (D1).** It creates, edits and deletes no stored object; the only requests it
creates are access reviews the API server never stores. Writes arrive with the marketplace (V2).

**The read API is the product (D2).** A versioned JSON and event-stream API at `/api/v1alpha1`
serves portal-shaped documents. The web UI renders only from that API, so adapters see what the UI
sees.

**Applied and healthy are two values (D3).** The controller's `Ready=True` shows as "Applied". Health
is computed from live objects, plus a Pod rule: a measured image-pull failure stayed Ready and
Available for ten minutes.

**Graphs come only from recorded state (D4).** No module is re-rendered. V1 draws no "requires"
edges, because the recorded contracts are everything a render used, not what it demands.

**Your access is the boundary (D5, D6, D7).** Locally, the portal reads with your kubeconfig; as a
single-user test tool in a Pod, with its ServiceAccount (D13).
In-cluster, a future plan, every read is checked for the signed-in user first and empty identity
is refused. Either way a missing object looks like a forbidden one.

**Nothing secret is read (D8, D10, D11).** No Secret data, no instance values, a read-only role,
logs only for OPM Pods. In-cluster, controller message text is hidden. Events are an expiring feed,
never state (D9). Kubernetes 1.34 is the floor (D12).

**The browser keeps only display preferences (D14).** A theme choice and remembered filters live
in the browser; a link with filters in it always wins. **A provider is whoever holds the claim
(D15)**, instance or package, and the controller's verdict on it is shown as it is. **"Uses" is
what a render used (D16)**, never drawn as an edge. The pages begin with what is wrong, show only
what the cluster records (D17), name the cluster, the reader and the server version (D18), and take
their look from Loom's design system (D19). Local mode listens on a fixed default port so the
browser's preferences survive a restart (D14).

**What a catalog holds comes with the binary (D21)**, from signed documentation bundles. **A change
by hand is told calmly (D22)**, as is who suspends an app and what a package waits for.

## Problem

OPM has no way to see, in one place, what it runs in a cluster. The opm-controller writes everything
a viewer needs into the Kubernetes API, spread over four kinds in `opmodel.dev/v1alpha1`:

- **Platform** (cluster-scoped singleton `cluster`): subscribed catalogs, the resolved registry,
  and conditions such as `ContractsFulfilled`.
- **ModuleInstance**: one deployed module, with conditions (`Ready`, `Reconciling`, `Stalled`), an
  inventory of every object the render applied, the contracts the render used, a short reconcile
  history, apply digests and failure counters.
- **ModulePackage**: a pre-rendered module from a Flux source, with a similar status.
- **TransformerRegistration** (cluster-scoped): a provider's claim to implement contracts, with
  verdicts in `status.accepted` and `status.active` and refusal and blocked-removal reasons in its
  conditions.

Rendered objects carry the `module-instance.opmodel.dev/name` and `.../uuid` labels but no
ownerReference back to their instance, so the instance-to-object relation exists only in the
inventory. Events are recorded through events.k8s.io/v1 by `opm-controller`.

**Nothing shows the whole picture.** The Platform, its catalogs, the registered providers, the
instances and their objects are four lists and a join the reader does in their head; generic
Kubernetes UIs cannot draw the most important relation, because no ownerReference exists.

**The obvious status is misleading.** `Ready=True` means the render applied, not that the workload
runs. On a live cluster, an instance whose new Pod could not pull its image stayed `Ready=True` for
the whole ten-minute progress deadline, and the Deployment stayed `Available=True` with it
([evidence 01](design/evidence/01-live-cluster-capture/), observation 3).

**Generic dashboards do not know OPM.** Headlamp, the Kubernetes Dashboard and Argo CD's tree draw
ownerReferences and label selectors. They cannot draw module to component to object, tell a refused
registration from a pending one, or read the inventory.

**Access is all or nothing.** The controller's only viewer role covers ModuleInstances; a non-admin
cannot read the Platform, ModulePackages or TransformerRegistrations, and no role aggregates into
the built-in `view` role.

User stories:

- As a **platform team operator**, I want to see the Platform's catalogs, the providers that
  registered and whether each registration was accepted, so that I can tell what this cluster
  offers.
- As an **application developer**, I want to open my instance and see its components, objects and
  Pods with honest health and recent events, so that I find a broken rollout in seconds.
- As a **tool author** (Headlamp plugin, Backstage adapter, MCP server), I want a stable,
  documented read API over OPM state, so that I can build on it without re-deriving the joins.

## Design

`opm-portal` reads what the opm-controller and the API server already record and serves it twice: as
a versioned JSON and server-sent-events read API, and as a server-rendered web UI that is that
API's first consumer.

### Goals

- **One place shows what OPM runs**, from the Platform's catalogs and registrations down to each
  instance's components, objects and Pods, with events and logs beside them.
- **Status never lies by omission.** Applied state and workload health are always shown apart, and
  a broken rollout shows as broken within seconds.
- **The read API is the product.** Anything the UI shows, a script or adapter can read through a
  versioned, documented API under the same identity.
- **A person sees what their RBAC allows, and nothing else.**
- **No new source of truth.** Every fact comes from a Kubernetes object the controller or the API
  server wrote. The portal does not render modules, store state, or invent edges.
- **Secrets stay unread**, and instance values are not shown in V1.

### Non-goals

- **Writes of any kind** in V1: no create, edit or delete of a stored object, no scale, restart or
  order. The only creates are access reviews the API server evaluates and never stores (D5:R6,
  D6:R9).
- **A general Kubernetes dashboard.** Objects are reachable only through an OPM inventory.
- **Contract demand and transformer provenance**, until the controller records them.
- **Persisted history.** No event store, no metrics backend; the portal is stateless apart from
  sessions.
- **Multi-cluster.** One portal reads one cluster.
- **Module presentation** (icons, cards, forms) belongs to V2.

### Approach

```
 Browser (HTMX pages)          Scripts, adapters, MCP
          |                             |
          v                             v
 +--------------------------------------------------+
 | opm-portal                                       |
 |   web UI  --in-process-->  read API (JSON + SSE) |
 |                               |                  |
 |   authorize as the user  -----+                  |
 |                               v                  |
 |   watched view of OPM kinds, inventory objects,  |
 |   runtime children; events and logs on demand    |
 +--------------------------------------------------+
          | get / list / watch (never write)
          v
 Kubernetes API: Platform, ModuleInstance, ModulePackage,
 TransformerRegistration, inventory objects, Pods, events
```

**Two milestones, one design.** Milestone 1 is a binary on the user's machine, bound to loopback,
reading with the user's kubeconfig; each read is checked first with a SelfSubjectAccessReview, so a
node the user may not read shows as locked before it is read. Milestone 2, a future plan (D6,
Status), runs the same binary in-cluster: users sign in with OIDC, every read is authorized by a
SubjectAccessReview for that user, and the portal then reads with its own narrow, read-only
ServiceAccount.

**The portal keeps a watched view.** The four OPM kinds are watched. Inventory objects are watched
per kind, selected by the OPM instance label, once an inventory names that kind. Pods and
ReplicaSets below an instance are watched only while someone has that instance open. Events and
logs are read on demand. Where the reading identity can only `get` a kind, the portal polls it and
says how old the answer is. Serving one instance's graph with request-time reads took 7.4 to 9.4 s
([evidence 01](design/evidence/01-live-cluster-capture/), observation 12), so the watched view is
required.

**Two status axes, computed apart.** `Ready=True` shows as **Applied**. Health is the portal's own
computation: per object by kstatus, plus the Pod rule of D3:R2, then worst-of through components to
the instance. An object the reader cannot see makes the result partial, not healthy.

**Graphs come from status, not from a render.** The Platform view joins the Platform's registry,
the TransformerRegistrations and the instances. The instance view runs module, instance,
components, inventory objects, then Pods and ReplicaSets found through ownerReferences below
inventory workloads. Every edge kind has exactly one source.

### API surface

V1 adds no CUE and changes no OPM schema. Its contract is the read API, described by what a client
relies on; `openapi/v1alpha1.yaml` holds the route table.

- **Versioned path.** Every resource, the change stream included, lives under `/api/v1alpha1`.
- **Portal-shaped documents** with a `kind` and the portal's own `apiVersion`
  (`portal.opmodel.dev/v1alpha1`). Raw objects appear only in explicit YAML views, stripped as D8
  requires.
- **An instance document carries both axes**: a `reconcile` block and a `health` block (state,
  per-state counts, `partial`, `evaluatedAt`, `live`), never one merged status.
- **Graph documents**: nodes with stable ids that never embed a UID, an access state (`ok`,
  `forbidden`, `notReadable`) and an optional collapsed summary; edges with a kind and their source.
- **One change stream per client**: server-sent events carrying the same document shapes as the
  GETs, plus Kubernetes events and log lines as topics, resumable or answered with a resync.
- **Problem documents**: RFC 9457, with a closed but extensible `code` set (unauthenticated,
  forbidden, not readable by the portal, not found, bad request, too many streams, upstream
  unavailable).

### Affected repos

- **opm-portal**: the read API and change stream, the web UI, local mode, in-cluster mode,
  binaries and an image, later an install manifest.
- **opm-controller**: viewer roles a cluster administrator can bind (D11:R4). Follow-ups, not V1:
  provider-contract demand (OQ18), a transformer per inventory entry (OQ5), accepting a
  ModulePackage as a provider (OQ23) and recording a package's render contracts (OQ24).
- **opmodel.dev**: the portal's documentation bundle, published from `docs/site/`.

## Decisions

Each decision carries a **Kind** (`contract`, `policy` or `scope`), the decision, its requirements,
the alternatives considered, the rationale and the source. **Depends** names an enhancement
decision it rests on.

### D1: V1 is read-only

**Kind:** scope

**Decision:** The V1 portal creates, edits and deletes no stored object, in either milestone. The
only requests it creates are access reviews the API server evaluates and never stores: the self
reviews of D5:R6 locally and the SubjectAccessReview of D6:R9 in-cluster, which D11 grants. It reads
the four OPM kinds, the objects their inventories name, the runtime children below those objects,
the one Flux source object a ModulePackage's `spec.sourceRef` names (D20), events and Pod logs; and
two kinds of non-resource path, the API server's discovery documents
(`/api`, `/apis`), which resolve kinds, and its `/version` (D18). Writes, including ordering a
module, arrive with the marketplace (V2), which
builds on the self-service kinds of enhancement 0027. A CLI-owned ModuleInstance is shown like any
other instance and is equally read-only.

**Requirements:** none (scope boundary; the observable consequences are D5's and D6's review-only
creates and D11's read-only role)

**Alternatives considered:**

- **Simple writes in V1** (restart a workload, suspend an instance, delete). Each needs a write
  identity, which in-cluster means impersonation or token passthrough. Both reverse the posture D6
  takes for reads and widen the blast radius of the empty-identity class of bug. Deferred to the
  marketplace (V2), where the write identity is an open question in its own right.
- **Ordering modules in V1.** Needs the 0027 definition kind, a draft, plus a presentation contract
  that does not exist yet.

**Rationale:** A read-only V1 ships on today's controller with no dependency on unaccepted
enhancements, and removes every write-side security question from the first release.

**Source:** Owner decision 2026-10-04 (V1 read-only, writes in V2 through 0027 kinds); see
[ROADMAP](../ROADMAP.md). Owner decision 2026-10-04 ("Keep the seam": the only allowed creates are the non-persisted review APIs).

### D2: The versioned read API is the durable contract, and the web UI is its first consumer

**Kind:** contract

**Decision:** The portal's contract is a read API under a versioned path, `/api/v1alpha1`, serving
JSON documents over `GET` and a server-sent-events change stream. The web UI renders from that
API's documents, in-process, under the caller's identity: it has no read path of its own. The
documents are shaped for the portal (cluster, instance, package, platform, registration, contract,
graph, event), never a passthrough of a custom resource's status. The API stays at `v1alpha1` until a
declared stability point (OQ10); within the version, changes are additive and clients ignore what
they do not know. The change stream writes a subscriber only what changed in the documents rendered
for that subscriber, so one subscriber cannot time a change only another may see.

**Requirements:**

- R1: Every fact the web UI shows is available from the read API to a client holding the same
  identity, with the same filtering.
- R2: The API version is part of every path; within one version, a field or enum value may be added
  but not removed or renamed without the release notes marking the change as breaking.
- R3: Clients are told to ignore unknown fields and to treat every enum as open; the portal's own UI
  renders an unknown enum value as "unknown", never as an error.
- R4: No API document embeds a raw custom-resource status; raw objects are served only by explicit
  YAML views, under D8's stripping rules.
- R5: The change stream carries the same document shapes as the corresponding `GET`, and a client
  that reconnects either resumes from its last event or is told to re-read.
- R6: Errors are RFC 9457 problem documents carrying a `code` from a closed but extensible set, so a
  client can tell "you may not read this" from "the portal may not read this" from "not found".
- R7: A subscriber receives a change event only when the document rendered for it differs from the
  last one sent to it on that stream; a change it cannot see produces no event, no event id and no
  other observable signal. A delete, a snapshot and a topic's closing are always sent. Log lines
  are exempt: they are only ever sent to a reader of that Pod.

**Alternatives considered:**

- **HTMX pages with no public API** (the API added later). Fastest V1, but every adapter later
  re-derives the joins. Rejected by the owner.
- **A JavaScript single-page app over the JSON API.** Costs a client build and client templates.
- **UI and API as two presenters over a shared service layer.** The API then has no consumer in V1
  except tests, so nothing keeps it complete.
- **Version `v1` from day one.** Everything upstream is `opmodel.dev/v1alpha1` and may still change.
- **Change detection per topic only** (R7's earlier absence). Every subscriber of a topic re-renders
  on any change, so in-cluster a user learns when something they cannot see changed, though not
  what.

**Rationale:** Standalone Kubernetes UIs have a poor survival record (Kubernetes Dashboard,
Kubeapps and Glasskube are archived), and the portals that last expose a neutral read model that
adapters build on ([research](design/evidence/prior-art-and-access.md)). Making the UI a real
consumer keeps the API complete.

**Source:** Owner decision 2026-10-04 ("Go API + HTMX on top"); [research](design/evidence/prior-art-and-access.md),
portals and dashboards. R7: supervisor ruling 2026-10-05 answering OQ20, pending the owner.

### D3: Applied state and workload health are two axes, never merged

**Kind:** contract

**Depends:** enhancement 0015 ("The registration CR is excluded by kind from its package's readiness; pure-registration modules are legal" and "An unfulfilled contract is reported, never refused; only over-subscription refuses platform-package generation")

**Decision:** Every instance and package shows two values side by side. **Applied** state comes
from the controller's conditions: `Ready=True` is shown as "Applied" and never as healthy, because the
controller's Ready means every apply succeeded, with no wait on workload health. **Health** is the
portal's own computation from live objects: each object's status by kstatus, plus one Pod rule,
rolled up worst-of through components to the instance, with unreadable objects excluded and the
result marked partial. The Pod rule exists because an image-pull failure stays invisible to both
the controller and kstatus for the whole progress deadline: a container waiting with `ErrImagePull`,
`ImagePullBackOff`, `CrashLoopBackOff`, `CreateContainerConfigError` or `InvalidImageName` marks
the Pod's owning workload Degraded. So does one that crashes again and again, also between two
crashes: the kubelet says `CrashLoopBackOff` only for a part of that time, and while the container runs for a few seconds
everything looks well. Such an app is **flapping**, and says so beside Degraded. And so does a Pod that no node takes. A CLI-owned instance shows its applied state as "By the CLI",
without an error style, and its health is still computed from the inventory the CLI wrote.
The controller's failure counters and drift flag are diagnostics, never health. On the pages the two
are named **Controller** and **Health**, each a circle with a word.

**Requirements:**

- R1: An instance's applied state and its workload health are shown as two separate values; neither
  is derived from the other, and a `Ready=True` instance is never labelled healthy.
- R2: A Pod whose container waits with an image-pull, crash-loop, container-config or invalid-image
  reason marks its owning workload, and so its component and instance, Degraded, even while the
  workload's own conditions report it available. The same holds for a container that was started again
  at least twice and whose last run ended in a crash after less than ten minutes, until it has run for ten
  minutes, and for a Pod that has been unschedulable for 15 seconds. What crashes again and again also
  says that it is flapping, beside its state and never in place of it.
- R3: In the scripted image break (the instance's image set to a tag that does not exist, so the
  new Pod cannot pull while the old replicas keep serving), the instance's health is Degraded within
  seconds of the new Pod reporting its waiting reason, while its applied state stays Applied.
- R4: An object the portal or the user cannot read is excluded from the roll-up and the result says
  it is partial; a Secret is never read and does not make a result partial.
- R5: An object whose health is refreshed by polling rather than by a watch shows when it was last
  evaluated, and the instance's health says it is not live.
- R6: A CLI-owned instance shows its applied state as "By the CLI", without an error style,
  and shows workload health computed from its inventory.
- R7: The controller's failure counters and drift flag never change either axis. When the
  controller gave up undoing a change by hand, the word of its state is "Undo failed" (D22:R2).
- R8: A Platform reporting unfulfilled provider contracts is shown as information, not as a
  failure.
- R9: An instance page and its graph are answered from state the portal already holds; their
  response time does not grow with one Kubernetes read per inventory object.
- R10: The watches hold only objects with the label of an instance. An object that they do not hold is
  read by its name before it counts as missing; when it is there, it is shown as not live.

**Alternatives considered:**

- **One merged status badge.** With Ready meaning applied, it shows green for the whole ten-minute
  window in which a rollout is broken (evidence 01, observation 3).
- **kstatus alone for health** (the design before the capture). The Deployment stayed
  `Available=True` and kstatus said InProgress until `ProgressDeadlineExceeded`, about 600 s after
  the break.
- **Failure counters as a health hint.** The drift counter climbs on healthy instances because the
  controller's drift check ignores the instance's ServiceAccount (opm-controller issue 209).
- **Wait for a controller `Healthy` condition.** None existed when this was decided. Since 1.9.0 the controller
  has one, and looks at an app that works every 5 to 10 minutes only, so a crash between two looks does not
  show there.
- **A state "Flapping"** in place of Degraded. It would be a fifth word for health, and an app where something else is
  broken too could have only one of the two (owner decision 2027-01-02).
- **Wait for `CrashLoopBackOff` alone** (this decision until 2027-01-02). On Kubernetes 1.36 a container that
  exits after twelve seconds stood as "Error" for most of the pause: the app came and went on Home, and
  counted as well while the container ran.
- **Health computed per request** (one read per inventory object). Measured at 7.4 to 9.4 s for
  cert-manager's graph at client-go's default rate limit.
- **No runtime health for configuration objects** (the canvas's "configuration has no runtime
  health", gap graph-26 in [evidence 05](design/evidence/05-canvas-gap-report/)). kstatus answers
  for ServiceAccounts, RBAC objects, CRDs and webhook configurations as for any object, and a CRD
  that is not Established is a real failure; dropping their health would hide it.

**Rationale:** The portal's main promise is that a broken rollout looks broken. Ready is correct for
what it says, apply success, so the portal keeps it and labels it honestly, and computes health from
the objects that show the failure.

**Source:** [Evidence 01](design/evidence/01-live-cluster-capture/), observations 3, 6, 11 and 12,
and the CLI-owned instance addendum. Enhancement 0015 (readiness means apply success; an
unfulfilled contract is reported, never refused), which R8 follows. Owner decision 2026-10-04 to
capture a CLI-owned instance on the throwaway cluster. Configuration objects keep kstatus health on
the graph and in group roll-ups: supervisor ruling 2026-10-06, pending the owner. On instance and
package graphs a TransformerRegistration node's fill and outline carry the claim's standing rather
than its kstatus health, which its details still show in words; the applied square stays
the node's only applied mark, so R1 holds (planner, 2026-10-06, OpenSpec change `align-graph`,
pending the supervisor and the owner).

### D4: Graphs derive only from controller- and API-server-written state

**Kind:** contract

**Depends:** enhancement 0015 ("A transformer registration is a cluster-scoped CR, gated by the RBAC the operator already enforces")

**Decision:** The portal never renders a module. Every node and edge comes from a field a Kubernetes
object already carries, and each edge kind has exactly one source: subscriptions from the Platform's
resolved registry; registration-to-catalog from the registry entries a registration contributed;
registration-to-instance from the registration's provider reference, cross-checked against the
provider's inventory; instance-to-module from the instance spec; component and object edges from
the inventory; runtime children from ownerReferences walked below inventory workloads;
package-to-package from the package's dependencies. **V1 draws no "requires" edge from an instance
to a provider contract**: the instance's recorded contracts are every contract its render used,
most fulfilled by the catalog itself, not the provider contracts it demands, so V1 lists them as
text, and requires edges wait for the controller to record provider demand. Registrations show acceptance and
activation as separate states, read from `status.accepted` and `status.active`, never inferred from
the `Stalled` and `Ready` conditions: the same condition pair marks both a refused claim and an
accepted, active claim whose removal is blocked by dependents. A blocked removal is its own state.
Configuration-only components are grouped by default per kind family: CRDs
(`apiextensions.k8s.io`), RBAC (`rbac.authorization.k8s.io`), webhook configuration
(`admissionregistration.k8s.io`) and other configuration, one expandable node per family that
folds two or more objects. The pages draw the graph by level, one column for the app, its
components, its objects and what the cluster made of them, and in an app of more than 40 boxes each
component folds too. What is broken stands open. Any number may be open at once.

**Requirements:**

- R1: Every node and edge in a portal graph is traceable to a field of a Kubernetes object; no graph
  is produced by rendering a module.
- R2: Where two sources for the same relation disagree (a registration's provider reference and the
  provider's inventory), the graph shows the disagreement instead of picking one.
- R3: V1 shows no edge from an instance to a contract; the contracts an instance's render used are
  listed on the instance, each a link to its documentation where that is known (D21), labelled as the
  render's contracts, not its provider demand.
- R4: A registration shows whether it was accepted and whether it is active as two separate states,
  taken from its `status.accepted` and `status.active`; a refused registration shows its refusal
  reason and message.
- R5: Components that own no workload are grouped by default into one expandable node per kind
  family (CRDs, RBAC, webhook configuration, other configuration), sorted by the API group of
  their objects, when the family holds two or more objects. An open family stands in a frame, apart
  from every other node. In an app of more than 40 boxes each component folds into one node that
  says how many objects and Pods it holds and the worst state among them, and a component that is
  broken stands first and is open until the reader folds it, also one that holds only configuration and
  would be in a family otherwise. On an open page nothing leaves or enters a family. Opening one closes no other. The address says what is
  open, and the tree of the page Overview opens and folds the same.
- R6: Graph node identifiers are stable across portal restarts and do not change when the
  underlying object is deleted and recreated.
- R7: A registration that is being deleted while instances still demand its contracts is shown as
  removal blocked, naming the reason and message, and keeps showing as accepted and active; it is
  never shown as refused.

**Alternatives considered:**

- **Requires edges from `status.requiredContracts`** (the design before the capture). cert-manager
  lists 15 contracts and podinfo 7, nearly all catalog-fulfilled, so the edges would claim every
  instance depends on every core resource. Waiting for a controller field that records provider
  demand (OQ18) is the honest path.
- **Re-render modules in the portal** for provenance and demand. Tens of megabytes per module,
  registry access, and a second render path that can disagree with the controller's.
- **Instance-to-object edges from labels.** The uuid label is not on Pods or ReplicaSets, and labels
  are a cross-check, not the record.
- **Acceptance read from the conditions.** Phase 9 of the capture showed `Stalled=True` plus
  `Ready=False`, reason `DependentsRemain`, on a claim that stayed accepted and active.
- **Every component as its own node.** cert-manager's graph had 86 nodes and 85 edges, 20 of them
  components (observation 13).
- **One expandable node for all configuration components** (R5 until 2026-10-06). cert-manager's
  17 configuration components folded into one node, so RBAC, CRDs and webhook configuration could
  not be opened apart ([evidence 05](design/evidence/05-canvas-gap-report/), gap graph-01).
- **One family open at a time** (R5 until 2027-01-02). In a large app the reader compares two
  components, and a live update must not fold what somebody reads.
- **Everything drawn at once.** An app of 418 boxes gave a picture that nobody could read.
- **Families by component-name pattern** (`-rbac`, `-role`, `webhook-*`), as the canvas mock
  groups. Names are the module author's choice; the API group of the inventory's objects is
  recorded (R1).

**Rationale:** One source per edge kind makes every edge explainable and every disagreement
visible. Drawing an edge the data does not support is worse than drawing none, because a platform
team would act on it.

**Source:** [Evidence 01](design/evidence/01-live-cluster-capture/), observations 2, 8, 9 and 13,
phases 7 to 9; [evidence 02](design/evidence/02-live-graph-spike/). Registration verdicts as
enhancement 0015 defines them (a registration is a cluster-scoped CR, gated by the RBAC the operator already enforces). R5: owner decision 2026-10-06, asked how the graph should group
configuration: "Groups per kind (Recommended)" (groups per kind family, an accordion with one open
at a time, a dotted frame, Collapse and Overview, zoom to the group;
[evidence 05](design/evidence/05-canvas-gap-report/), gaps graph-01, graph-04, graph-06,
graph-21). Families keyed by API group rather than component names: supervisor ruling 2026-10-06,
pending the owner. The columns by level, the folding of each component and several open at once:
owner decisions 2026-12-31 ("By level", "Each component folds"), on mocks of a real large app.

### D5: Milestone 1 runs locally, and the user's kubeconfig is the boundary

**Kind:** contract

**Decision:** In local mode the portal is a binary on the user's machine that reads the cluster
only as the kubeconfig's identity; the same mode may also run in a Pod as a single-user test tool,
reading as the Pod's ServiceAccount (D13). It binds to loopback only, refuses a request whose `Host` is not
that loopback address, and admits a browser only through a one-time launch token exchanged for a
session cookie. There is no login code against the cluster, and on a user's machine nothing to
install in it. Before
each read the portal asks the API server whether the kubeconfig's identity may make it, with a
SelfSubjectAccessReview for the exact verb, resource, namespace and name, and learns who that
identity is with a SelfSubjectReview. A node the user may not read is shown locked up front, and
in-cluster mode swaps the review for D6's SubjectAccessReview behind the same check. These two
reviews are the only objects local mode creates; the API server evaluates them and stores nothing.

**Requirements:**

- R1: In local mode every cluster read is made as the kubeconfig's identity, or in a Pod as the
  Pod's ServiceAccount (D13); the portal adds no credential of its own, and on a user's machine
  installs nothing in the cluster.
- R2: Local mode refuses to listen on a non-loopback address.
- R3: A request that does not carry the session established from the launch token is refused, so
  another local user or process cannot read the cluster through the portal.
- R4: A request whose `Host` header names anything other than the loopback address and port is
  refused.
- R5: A user who cannot list the OPM kinds cluster-wide can still use the portal on the namespaces
  they can read. Started with `--namespaces`, Home and Installed read the apps of each of these, and say that
  they cover only them.
- R6: In local mode the only create requests the portal sends are `selfsubjectaccessreviews` and
  `selfsubjectreviews`; it sends no other create, update, patch or delete.
- R7: In local mode every read is preceded by an allowed SelfSubjectAccessReview for the
  kubeconfig's identity and the exact request attributes, and an object the identity may not read
  is shown as locked without being read, except the discovery documents and `/version`, read once
  without a review (D18).

**Alternatives considered:**

- **In-cluster first.** Needs OIDC, a session store, RBAC and an install manifest before anyone can
  see anything.
- **Loopback without a launch token.** Any local process or user can reach loopback; the token is
  the same defence notebook servers use.
- **A container image as the only artifact.** A container cannot reach a kind API server on host
  loopback or serve a browser on loopback without host networking. The image does run local mode
  in a Pod, reached through `kubectl port-forward`, but only as the test tool of D13, beside the
  binary.
- **No access review in local mode** (read, and map the API server's refusal). The UI learns a node
  is locked only after a failed read, and in-cluster mode would need a second authorization path.

**Rationale:** The user's own RBAC is already the right boundary on their machine. Local mode
exercises every read path and the whole API before any authentication code exists. A
SelfSubjectAccessReview asks about whoever sends it, which locally is the user, so R6 allows the
self reviews here and D6:R9 allows only the SubjectAccessReview in-cluster.

**Source:** Owner decision 2026-10-04 ("Local first, then in-cluster"). Owner decision 2026-10-04
("Keep the seam": the only allowed creates are `subjectaccessreviews`, `selfsubjectaccessreviews`
and `selfsubjectreviews`; milestone 1 shows locked nodes up front, and milestone 2 swaps the
backend without rewriting the seam).

### D6: Milestone 2 authorizes every read as the signed-in user, then reads as the portal

**Kind:** contract

**Status:** in-cluster mode is a future plan, and its OIDC half is not implemented. Owner decision
2026-10-05, asked about the merged OIDC sign-in after writing "I thought you only would add local
auth, and not oidc?": "Remove OIDC, but keet it as future plans". The OIDC text below (sign-in with
the authorization code flow and PKCE, bearer JWTs, the identity mapping and its prefixes) and R5,
R6 and R8, with the claim-mapping parts of R2 and R3, are a future plan, kept with their numbers.
Their implementation (PR 28) was removed by the change `remove-oidc-sessions`; it is preserved in
the archived change `2026-10-05-add-oidc-sessions` and in git history at f5a8eaa. The review half
stays on main, dormant: the SubjectAccessReview authorizer (R1, R3's review side, R4, R7, R9, R10)
and the read API's refusal of an empty identity before any review (R2). No command constructs
in-cluster mode yet.

**Decision:** In-cluster, users sign in through OIDC (authorization code with PKCE); programmatic
clients present a bearer JWT from the same issuer, naming the portal's configured audience. For
every read the portal sends a SubjectAccessReview carrying the user's mapped name and groups for
the exact verb, resource, namespace and name, and reads with its own ServiceAccount only on allow.
Identity mapping fails closed: an empty mapped username is refused before any Kubernetes call, a
`system:` username is refused, every `system:` group from the identity provider is stripped, and
`system:authenticated` is added for every authenticated principal. Mapped names carry a non-empty
prefix unless the deployment declares that the API server trusts the same issuer with the same
prefixes. A review that errors or times out is a denial. The reads that keep the watched view
current are not a person's: they are authorized by a SubjectAccessReview for the portal's own
ServiceAccount, with exactly the groups the API server gives it, sent at startup and renewed at a
bounded interval. A denied, failed or expired review stops that read, and no person's request is
ever answered with that review. The portal holds no impersonate permission and no write verb other than
`create` on the review API of R9; the only object it creates is the SubjectAccessReview, which the
API server evaluates and does not store. It keeps a per-user log of reads because the API server's
audit log sees only the portal's ServiceAccount.

**Requirements:**

- R1: In-cluster, every read is preceded by an allowed SubjectAccessReview for the signed-in user's
  mapped identity and the exact request attributes.
- R2: A principal whose mapped username is empty is refused with no Kubernetes call made on its
  behalf.
- R3: No `system:` group asserted by the identity provider reaches a SubjectAccessReview, a
  `system:` username is refused, and `system:authenticated` is present for every authenticated
  principal.
- R4: A SubjectAccessReview that errors, times out or returns an evaluation error without allowing
  is treated as a denial and is never cached.
- R5: A bearer-token client sees exactly what the same user sees in the browser.
- R6: Unless the deployment declares that the API server trusts the portal's issuer, the portal
  refuses to start with an empty username or groups prefix.
- R7: The portal records, per authenticated person, each read it authorized and each it denied.
- R8: A bearer token is accepted only when it is signed by the configured issuer and names the
  configured audience; any other token is refused with no Kubernetes call made on its behalf.
- R9: In-cluster, the only create request the portal sends is `subjectaccessreviews`; it sends no
  other create, update, patch or delete.
- R10: In-cluster, a background read the portal makes for no single user is preceded by an allowed
  SubjectAccessReview naming the portal's own ServiceAccount for that read's attributes, never by a
  self review, sent at startup and renewed at a bounded interval; a denied, failed or expired review
  stops that read, and what it would have read is shown as not readable. No person's request is
  answered with that ServiceAccount's review. The exception is the discovery documents and
  `/version`, read once without a review (D18).

**Alternatives considered:**

- **Impersonation** (the Flux Operator UI's model). Requires the impersonate verb, the blast radius
  of the empty-identity bug class (CVE-2026-23990: empty claims fell through to the server's own
  identity). Revisiting it after V1 is OQ1.
- **Token passthrough.** Works only where the API server trusts the portal's issuer; it stays an
  option for writes in V2.
- **A shared portal identity with no per-user check.** Rejected outright.
- **Background reads with no review** (the read model trusts its own role). Leaves the background
  path as the one read that skips the seam every other read goes through.

**Rationale:** Reads need the user's authorization, not the user's credential. Checking with a
SubjectAccessReview and reading with a narrow ServiceAccount keeps the user's RBAC as the boundary
without granting the portal the power to become anyone. The cost, users being invisible in the API
server's audit log, is paid by R7. In-cluster a self review would describe the portal's own
ServiceAccount, not the user, so R9 forbids it: a check that answers for the portal would make it a
confused deputy.

**Source:** Owner decision 2026-10-04 (milestone 2: in-cluster Deployment, OIDC login,
SubjectAccessReview-as-user, fail closed on empty identity). Owner decision 2026-10-04 ("Keep the
seam"). Owner decision 2026-10-05 ("Remove OIDC, but keet it as future plans"; see Status). R10: owner answer 2026-10-05 ("SAR for its own SA (Recommended)": at startup and per TTL
the portal sends a SubjectAccessReview naming its own ServiceAccount, background reads hold that
grant, and every user-facing answer is still gated by a review as the user). [Research](design/evidence/prior-art-and-access.md),
access model.

### D7: Authorize before lookup, and never reveal existence

**Kind:** contract

**Decision:** Every request is authorized on its attributes (verb, resource, namespace, name)
before anything is looked up, in both milestones. A caller who may not read a kind in a namespace
gets the same refusal whether or not the object exists. Lists return only what the caller may read.
Partial access inside a response is reported per item as an access state, not as a failed request.
Only objects reachable from an OPM inventory are served: the portal is not a general cluster
browser.

**Requirements:**

- R1: A caller without read access to a kind in a namespace receives the same refusal for an
  existing and a non-existing object of that kind.
- R2: A list contains only items the caller may read, and a caller with no access receives an empty
  list with no count or name of hidden items.
- R3: Objects inside a readable response that the caller cannot read are marked forbidden, and
  objects the portal itself cannot read are marked not readable; neither fails the response.
- R4: A request for an object no OPM inventory reaches, including an events request about such an
  object, is refused with the same `forbidden` problem document a forbidden read gets (R1); there
  is no distinct not-in-inventory code, so a caller cannot learn whether such an object exists.

**Alternatives considered:**

- **Look up first, then authorize.** A missing-versus-forbidden difference leaks which objects
  exist.
- **Serve any object the caller may read.** Turns the portal into a general cluster browser and
  widens its role.
- **A distinct not-in-inventory refusal** (the earlier R4). Tells a caller who passed authorization
  that the object is outside every inventory, and an events request would answer whether a named
  object exists.

**Rationale:** A shared cache serving many users is exactly where a cross-tenant leak happens.
Making authorization the first step of every read path, and testing that a caller without access
sees nothing, is cheaper than auditing each handler.

**Source:** Portal architecture, error model and access sections;
[research](design/evidence/prior-art-and-access.md), access model. R4: supervisor ruling 2026-10-04,
pending the owner.

### D8: Secret data is never read, and values are not shown in V1

**Kind:** contract

**Depends:** enhancement 0013 ("Diagnostics never carry a value at a marked path")

**Decision:** The portal never reads a Secret's data, in any mode, so it can never serve one. In V1
it shows no instance's `spec.values`: users supply plain values that unification marks as secrets
only inside the module's schema, and modules still take plain-string passwords, so no marker in the
stored values identifies what to hide. The `kubectl.kubernetes.io/last-applied-configuration`
annotation is stripped from every object the portal serves, because a client-side apply copies the
full values into it. The settings of earlier versions, which a ModuleInstance can record in
`status.revisions`, are the same settings of another day and are hidden too. Hiding `spec.values`
does not hide what the values became: a value a module renders into a non-Secret object is shown in
that object's YAML view to any user whose RBAC lets them read it, exactly as `kubectl` would show it. Keeping a value out of reach means rendering it
into a Secret. The controller's embedded kernel does not redact secret paths in the text it writes,
so in-cluster the portal shows the reason of every condition, history entry, registration verdict
and event the controller writes, and never the controller's message text; local mode shows that text
verbatim, because it reveals nothing the user's kubeconfig cannot read. Text other writers wrote,
the kubelet's and other controllers' event notes and the health messages of rendered workloads,
is shown in both modes.

**Requirements:**

- R1: The portal reads no Secret's data in any mode, and its in-cluster role grants no access to
  Secrets.
- R2: No API document, YAML view or page in V1 contains an instance's or package's `spec.values`.
- R3: No object the portal serves carries the `kubectl.kubernetes.io/last-applied-configuration`
  annotation.
- R4: The portal's documentation states that values rendered into non-Secret objects are visible
  to anyone who may read those objects, in the portal as in `kubectl`.
- R5: In-cluster, no API document, stream event or page carries message text the controller or the
  kernel wrote (condition, history, registration and prune messages, the notes of events whose
  `reportingController` is `opm-controller`, the reconcile message built from them, and the
  messages in an OPM object's health and raw status); reasons are shown. An event that names no
  reporting controller and regards an OPM object is treated as the controller's. The kubelet's and
  other controllers' event notes and the kstatus health messages of rendered workloads are shown.
  This holds until the kernel redacts that text.
- R6: In local mode, condition, event and history messages are shown verbatim.
- R7: No API document, YAML view or page in V1 contains the `values` of an entry of an instance's
  or package's `status.revisions`. The other fields of an entry, such as the module version and the
  times, are shown in the YAML view. A list or an entry of another form is left out whole.

**Alternatives considered:**

- **Show values with secret leaves masked.** There is nothing to mask on: secret markers are added
  by unification inside the module, not stored in `spec.values`.
- **Show values to users who may read Secrets in every namespace the inventory renders a Secret
  into.** Still cannot find secret leaves without the module's schema walker. Left for later (OQ7).
- **Show controller messages in-cluster** (OQ8's other answer). A message can carry a value the user
  could not otherwise read, and the portal cannot tell which.
- **Hide every message and event note in-cluster, whoever wrote it.** Removes the kubelet's
  image-pull and probe notes, the remediation users need most, to guard against a kernel that did
  not write them. Rejected by the supervisor's scope ruling under R5.

**Rationale:** A client-side apply copies every value into the annotation (observation 14). Hiding
values and stripping the annotation is the only rule V1 can keep without reading module schemas.
Messages are hidden in-cluster for the same reason: without kernel redaction there is nothing to
mask on.

**Source:** [Evidence 01](design/evidence/01-live-cluster-capture/), observation 14. Core's secret
marker shape and the plain-string password fields in the first-party modules, read from source. R5:
owner answer 2026-10-05 to OQ8 ("Hide messages in-cluster"). R6: the local-mode half of the same
answer, which the question's text recorded (local mode reveals nothing the kubeconfig cannot read).
R5's scope: supervisor ruling 2026-10-05, not an owner decision. The question asked about controller
messages, so in-cluster hides the text the controller writes (OPM resource condition messages,
`status.history` messages, events whose `reportingController` is `opm-controller`, and the
reconcile message built from them); the kubelet's and other controllers' event notes and the
kstatus health messages of rendered workloads stay visible, because they are not kernel
diagnostics and carry the remediation users need.

### D9: Conditions and history are the record; events are an expiring feed

**Kind:** contract

**Decision:** The states and the durable part of the timeline come from conditions and
`status.history`. Kubernetes events are a recent-activity feed with the API server's roughly
one-hour lifetime, labelled as such, and no displayed state is inferred from them. The portal
deduplicates events itself: the recorder folds a repeat into `series` only when it regards the same
object version, so repeats after the object's status changed arrive as separate events, and kubelet
events count through the deprecated count and timestamp fields, so
repeated events about the same object with the same reason and message become one line with a count
and the latest time, however each repeat was recorded. Events about the cluster-scoped Platform and
TransformerRegistrations, which Kubernetes records in namespace `default`, appear on those objects'
pages. Render warnings the controller records only as events are labelled on the instance page as
expiring with the feed. On an instance's or package's page the feed opens on the events of the
owner and of every object and runtime child its inventory reaches that the reader may read, merged
newest first, so a Pod's warnings show without first picking the Pod. Filters narrow it, and the
feed follows live: a new event of a Pod shows without a reload. The merged feed is read with one
list per event namespace and regarded kind, never one read per object, and objects whose events
the reader may not read are left out with a mark that the feed is partial.

**Requirements:**

- R1: Every status value the portal shows comes from conditions or status history; none is
  inferred from an event.
- R2: The events feed is labelled as recent activity that expires.
- R3: Repeated events about the same object with the same reason and message appear once, with a
  count and the latest occurrence time, for both controller and kubelet events, whether each repeat
  was recorded as a separate event, in an event's `series`, or in its deprecated count.
- R4: Events about the Platform and about each TransformerRegistration appear on that object's
  page.
- R5: The instance page states that render warnings are kept only as events and that older ones are
  gone.
- R6: An instance's or package's events view opens on the merged events of the owner and every
  object and runtime child its inventory reaches that the caller may read, newest first, bounded
  by the inventory. A resource, type or reason filter narrows it. Objects whose events the caller
  may not read are left out, and the view says so.

**Alternatives considered:**

- **Rely on event `series` for collapsing.** In the capture only three controller events carried
  `series`, all from an unreleased build; cert-manager's four identical `ApplyFailed` repeats were
  four separate events, and kubelet events have `eventTime: null` (observation 4).
- **Look for Platform events in the Platform's namespace.** It has none; they are in `default`
  (observation 5).
- **Persist events in the portal.** Makes the portal stateful and a second record of history (OQ9).
- **Only the owner's own events by default** (the redesign's choice, 2026-10-05). In the image break
  the Pod's pull warnings stay hidden until the user picks the Pod, the object the reader is trying
  to find ([evidence 05](design/evidence/05-canvas-gap-report/), gap instance-44).
- **Merge in the UI with one read per reached object.** cert-manager's 42 entries cost about 50
  reviewed reads and inventory walks per page, the per-object cost D3:R9 rules out.

**Rationale:** Events are transition-only and expire, so they cannot carry state. Labelling them
honestly and folding repeats keeps the feed useful without pretending it is history.

**Source:** [Evidence 01](design/evidence/01-live-cluster-capture/), observations 4, 5, 7 and 10.
R6: owner decision 2026-10-06 ("Merge all (Recommended)"), asked how the instance and package
Events tab should open; the gap report ([evidence 05](design/evidence/05-canvas-gap-report/), gap
instance-44). Reading per event namespace and regarded kind: OpenSpec change `align-owner-pages`,
design.md "Where the merged feed is built".

### D10: Logs stream only for Pods an inventory reaches, bounded by the portal

**Kind:** contract

**Decision:** Pod logs can be streamed only for a Pod reachable from an instance's or package's
inventory through workload ownership: Deployment to ReplicaSet to Pod, StatefulSet or DaemonSet to
Pod, Job to Pod, and CronJob to Job to Pod. The user's `pods/log` access is checked before a stream
starts and again on reconnect. The portal bounds each stream itself: an oversize line is truncated
with a marker, lines beyond a per-stream rate are dropped and counted, and an oversize initial tail
skips ahead to live output with a marker. It never uses the Kubernetes byte limit, which ends a
followed stream outright.

**Requirements:**

- R1: A log stream is refused for any Pod no OPM inventory reaches through workload ownership.
- R2: A log stream starts only after the user's `pods/log` access is confirmed, and is re-checked
  on every reconnect.
- R3: A stream never ends because of a byte limit; truncated and dropped lines are marked in the
  stream, with a count of what was dropped.
- R4: A container that stops ends its stream with an explicit end-of-stream message.

**Alternatives considered:**

- **Logs for any Pod the user can read.** Makes the portal a general log viewer and widens its role.
- **The API server's `limitBytes`.** Ends the whole stream, followed output included.

**Rationale:** Keeping logs inside the OPM view keeps the role narrow. Bounding in the portal
protects the browser and the portal without cutting off the live tail a developer is watching.

**Source:** Portal architecture, logs section. The Deployment to ReplicaSet to Pod chain was
measured ([evidence 01](design/evidence/01-live-cluster-capture/), observation 8); the capture held no StatefulSet, DaemonSet, Job or CronJob, so those chains are
design, read from the Kubernetes controllers' ownerReference behaviour.

### D11: The portal's role is read-only, follows the catalog, and the controller ships viewer roles

**Kind:** contract

**Decision:** The in-cluster portal's ClusterRole grants `get`, `list` and `watch` on the four OPM
kinds and their status, on events, on every non-Secret kind the pinned OPM catalog's transformers
can render, and on the runtime children those workloads own (Pods, `apps` ReplicaSets, and `batch`
Jobs a CronJob creates); `list` on `endpointslices` in `discovery.k8s.io`, for the ready count of a
Service (a Service owns its slices, so they are not among the workload children above);
`create` on `subjectaccessreviews`; and `get` on `pods/log`. The role
grants no other create, no update, patch or delete, no impersonate and no Secrets. The kind list is
checked against the pinned catalog, so a catalog bump that adds a kind fails before release. Kinds
that provider modules define (cert-manager's Certificate, for example) are not covered in V1 and
show as not readable. On the user side, the opm-controller ships viewer roles a cluster administrator
binds so non-admins may read Platforms, ModulePackages and TransformerRegistrations. They do not
aggregate into the built-in `view`, `edit` or `admin` roles: platform state is shown only to whom
an administrator grants it.

**Requirements:**

- R1: The in-cluster portal's role contains no impersonate verb, no access to Secrets, and no verb
  that stores or changes an object; its only `create` is on `subjectaccessreviews`.
- R2: Every non-Secret kind the pinned OPM catalog can render, and every runtime child kind below
  those workloads (Pods, ReplicaSets, Jobs), is readable by the portal's role, and a catalog that
  adds a kind the role does not cover is caught before the portal releases.
- R3: An inventory object of a kind the portal's role does not cover is shown as not readable, with
  the reason, never omitted.
- R4: A cluster administrator can grant a non-admin read access to Platforms, ModulePackages and
  TransformerRegistrations using a role the controller ships.
- R5: A user without read access to the Platform sees that it is hidden by their access, not an
  empty Platform.
- R6: No viewer role the controller ships carries an aggregation label for the built-in `view`,
  `edit` or `admin` roles.
- R7: The role grants `list` and no other verb on `endpointslices`, and the portal serves only a
  ready count, or the mark that it could not be read, from them: no name, address, port, hostname,
  node name, zone or Pod reference.

**Alternatives considered:**

- **A wildcard read role.** Covers Secrets and every other tenant's objects; rejected.
- **Aggregate provider kinds into the portal's role through a label in V1.** Needs a decision on
  which provider kinds a portal may read; moved to a follow-up.
- **No controller change, and document hand-written roles.** Leaves every installation to rediscover
  the same role.
- **Aggregate the viewer roles into `view`** (OQ6's other answer). Every namespace viewer would see
  platform state, and in `kubectl` the `spec.values` of every ModuleInstance in reach.
- **Omit the read.** The Service panel cannot say whether a Service has ready endpoints, which the
  owner chose to fix (answer of 2026-10-12).
- **Derive the count from the Service's selector and the Pods.** It invents a readiness the
  cluster did not record, against Principle IV.
- **A watch on EndpointSlices.** It needs `watch` and a held informer, a second widening of the
  role. A supervisor ruling of 2026-10-12 refused it, and waits for the owner.

**Rationale:** A read-only role is the in-cluster form of D1. Checking it against the catalog keeps
"read-only" from silently turning into "cannot see half the objects" after a catalog bump.

**Source:** Owner decision 2026-10-04 ("Keep the seam"). opm-controller's shipped RBAC, read from
source; kind list from the opm catalog's transformer outputs, read from source;
[research](design/evidence/prior-art-and-access.md). R6: owner answer 2026-10-05 to OQ6 ("No
aggregation"). The `endpointslices` rule and R7: owner answer of 2026-10-12 on the Service panel's ready
endpoints ("Add the read").

### D12: Kubernetes 1.34 is the supported floor

**Kind:** policy

**Decision:** The portal supports Kubernetes 1.34 and later, the oldest version OPM is tested on.
Every Kubernetes feature the portal relies on (the events.k8s.io/v1 field selectors of D9, the
review APIs of D5 and D6) must work at that floor, and features introduced later (such as
ConstrainedImpersonation, OQ1) are not used until the floor moves.

**Requirements:**

- R1: The portal's documentation states 1.34 as the minimum supported version.
- R2: The events field selectors the portal sends (`regarding.*`, `reason`, `type`) are verified
  against a 1.34 API server before the in-cluster release.
- R3: The portal's CI keeps at least one job on a Kubernetes 1.34 cluster, and that job exercises
  the events field selectors the portal relies on.

**Alternatives considered:**

- **1.36, the only version the event selectors were measured on.** Excludes clusters OPM itself
  supports.
- **No declared floor.** Every installer would guess.

**Rationale:** The portal reads what OPM writes, so it should run where OPM runs. A floor is only a
promise if something tests it, which is why R3 keeps a job there. The owner's answer also puts the
opm-controller on the same floor with its own CI job; that half is tracked in the roadmap, because
this record binds only the portal.

**Source:** Owner answer 2026-10-05 to OQ2 ("1.34 (Recommended)": the oldest version tested today;
CI keeps one job on the floor and event field selectors are checked there). OPM's tested range (1.34 to 1.36) and the
event selector measurement at 1.36 ([evidence 01](design/evidence/01-live-cluster-capture/),
observation 7).

### D13: Local mode may run in a Pod as a single-user test tool

**Kind:** scope

**Decision:** The portal ships a manifest that runs local mode, unchanged, in a Pod: bound to
loopback, admitting a browser only through the launch token, learning its identity with a
SelfSubjectReview and checking each read with a SelfSubjectAccessReview. With no kubeconfig in the
Pod, client-go loads the in-cluster configuration, so the identity is the Pod's ServiceAccount,
bound to a read-only role. The manifest has no Service, Ingress or probe: the only way in is
`kubectl port-forward` to the bound port, and the launch link is in the Pod's log. Everyone who
holds the launch token reads what that ServiceAccount may read, not what they themselves may
read. The token reaches more people than the port-forward grant suggests: the built-in `view`
role includes `pods/log`, so any viewer of the namespace, or of the whole cluster, can take an
unspent token; log shippers and the node's `/var/log/pods` copy it; and anyone who may patch the
Deployment can mint a new one with a rollout restart. The docs therefore advise opening the link
right after deploying, since a spent token is useless, and keeping log, port-forward and patch
access in the namespace to the people meant to use it. This is a tool for trying the portal on a
cluster, not D6's in-cluster mode, which stays a future plan: no OIDC, no SubjectAccessReview for
a signed-in user, no per-user access.

**Requirements:**

- R1: A Pod running local mode reads as its ServiceAccount with local mode's safeguards unchanged:
  loopback bind, one-time launch token and session, `Host` allowlist, self reviews, and a refusal
  to start on an empty or anonymous identity.
- R2: The shipped manifest holds no Service, Ingress or probe, so a port-forward to the bound port
  is the only way to reach the portal.
- R3: The shipped role grants only `get`, `list` and `watch`, with no write verb, no impersonate,
  no Secrets and no wildcard, and a test fails on any of them. Its kind list is maintained by hand
  against the pinned catalog's transformers (4.6.0 when it shipped); a kind it misses shows as
  not readable, and the automated catalog-coverage check of D11:R2 stays with the in-cluster
  plan.
- R4: The portal's documentation states the trust model plainly: everyone who holds the token sees
  what the ServiceAccount sees; getting the token needs `pods/log` and reaching the portal needs
  `pods/portforward` in the portal's namespace, `view` includes `pods/log`, log shippers and the
  node keep copies, and patching the Deployment mints a new token; open the link right after
  deploying and keep that access to the intended users; and it is a test tool, not the
  in-cluster mode of D6.

**Alternatives considered:**

- **Wait for in-cluster mode (D6).** Needs OIDC, a session store and per-user authorization before
  anyone can try the portal on a shared cluster; the owner wanted a way to try it now.
- **Fix the port mismatch in code** (accept any forwarded port). Weakens D5:R4's `Host` check, the
  DNS-rebinding defence, for a convenience; the docs name `8090:8090` instead.
- **Bind the built-in `view` role.** `view` is not a narrower choice, it is a different one: it
  covers namespaced kinds the portal never shows, and none of the cluster-scoped RBAC objects,
  CRDs and webhook configurations an OPM inventory holds, which the explicit role reads; like the
  explicit role it grants no Secrets. An explicit list matches what the portal reads and keeps the
  role reviewable and the test meaningful.
- **A Service with a NodePort or Ingress.** Opens the portal to the network with one shared
  identity behind a token in a log; rejected.

**Rationale:** Local mode already treats the identity it is given as the boundary and adds every
safeguard a browser needs on loopback; in a Pod, the identity is a ServiceAccount an administrator
chose and bound, and the port-forward grants decide who reaches it. Writing the trust model down
keeps a shared test tool from being mistaken for per-user access.

**Source:** Owner request 2026-10-05 ("How much work is left so that it can be used in the
cluster. Still with only local auth but as a tool to test out?", then "go"). Manual run on kind,
2026-10-05: the stock image served in a Pod as `system:serviceaccount:opm-portal:opm-portal`
through `kubectl port-forward 8090:8090`, and `8091:8090` was refused by the `Host` check.
Supervisor ruling 2026-10-05 on the manifest's shape, which waits for the owner's review.

### D14: The browser keeps display preferences, and a link's filters always win

**Kind:** policy

**Decision:** The web UI may keep two kinds of state in the viewer's browser, in `localStorage`:
a theme choice (Light, Dark or System, which the page calls "As the computer"), and the filters last
shown on Installed. Every other page remembers nothing.
Filters live in the page's URL query, which is their source of truth: when a URL carries any of a
view's filters, the view shows exactly those, whatever is stored; when it carries none, the view
opens with the filters stored for it, if any, without first painting the unfiltered view, and the
URL then shows them. A view stores the filters it shows, so a hand-off link overwrites what was
remembered. A stored query is checked against the view's parameters and values before use; what
does not fit is dropped. The theme is applied before first paint by a small script served from
`/static` and loaded without `defer` in the page head; the page policy is unchanged. When storage
is unavailable or throws, the page works with the System theme and nothing remembered.

Browser storage belongs to an origin: scheme, host and port. Preferences survive a restart of
local mode only because local mode listens on a fixed default port (`127.0.0.1:7878`); a portal
started with another `--addr` starts with none, and a Pod reached through a port-forward keeps
them per forwarded port. One origin can read different clusters across restarts, so stored
filters are kept per kubeconfig context (or the in-cluster source) and never restored against
another. Any other local process that later serves pages on the same origin can read what is
stored there, which is why only filter queries and the theme are stored.

**Requirements:**

- R1: Browser storage holds the theme choice and, per list view and kubeconfig context, the filter
  query the viewer had in that view's URL. Filter values can name namespaces, modules and contracts, which are cluster
  facts the viewer already saw; nothing else from a document, and no identity, session, token or
  authorization result, is stored.
- R2: A list view whose URL carries one of its filter parameters shows exactly the filters in the
  URL.
- R3: A list view whose URL carries none of its filter parameters opens with the valid filters
  stored for it, the URL shows them, and the unfiltered view is never painted first.
- R4: System follows the operating system's light or dark preference; Light and Dark override it;
  the choice is applied before first paint, under the unchanged page policy.
- R5: With browser storage unavailable or throwing, every page renders and works, in the System
  theme with no remembered filters.
- R6: Local mode listens on `127.0.0.1:7878` unless `--addr` says otherwise, and refuses to start,
  naming the address and `--addr` and before any cluster call, when that port is taken.
- R7: A filter form offers as choices, and counts, only the values found in rows the caller may
  read. When a list behind the form is locked or failed, its counts cover only the readable rows
  and say so, no count stands for a list the caller may not read, and the namespace filter stays a
  field the user can type into, so a reader who may list only some namespaces can still name one
  (D7:R2).

**Alternatives considered:**

- **No browser state** (Principle VII as it stood: "no client-side component state in V1"). Every
  visit starts unfiltered, and the theme can only follow the operating system.
- **Preferences in a server-side store or a second cookie.** The portal keeps no state beyond
  sessions, and in-cluster mode would need per-user storage; a cookie would send preferences with
  every request for the server to parse.
- **Filters only in browser storage.** A count on Home could not hand off a filtered
  view as a plain link, and a shared link would show the receiver's own filters.
- **Filters only in the URL.** Nothing is remembered between visits.
- **Remember the filters of Providers and Catalogs too** (until 2027-01-02). Both lists are short,
  and a remembered filter hid rows that the reader did not think of.
- **Keep the random default port** (`127.0.0.1:0`, the behaviour before this decision). Every
  restart is a new origin, so everything stored is lost.

**Rationale:** Display preferences are not cluster state, so keeping them in the browser adds no
new source of truth. Making the URL win keeps every hand-off a plain link that means the same thing
to everyone.

**Source:** Owner decision 2026-10-05 ("Allow both in the browser"), asked whether the UI may
remember filters per device and offer a Light, Dark or System theme stored per browser; it amends
Principle VII in `openspec/config.yaml` and `CONSTITUTION.md`. R6: owner answer 2026-10-05 ("Fixed
default port (Recommended)"), asked what local mode should do since a random port loses the stored
preferences on every restart. The URL-wins and store-what-you-show rules: supervisor ruling
2026-10-05, pending the owner. R7: supervisor ruling 2026-10-06, pending the owner. It follows the
owner's decision to follow the canvas (D19; filters as selects with counts) without letting a
choice list or a count reveal what a reader may not list (OpenSpec change
`align-platform-installed-catalog`).

### D15: A provider is whoever holds the claim, instance or package

**Kind:** contract

**Depends:** enhancement 0015 ("Every field of the claim is derived or stamped; the only authored fact is the module's catalog dependency version")

**Decision:** The portal finds a TransformerRegistration's provider by inventory, not by kind:
every ModuleInstance and every ModulePackage whose `status.inventory` holds a
TransformerRegistration of that name is shown as a provider of it. Its standing (accepted, active,
verdict, reason) is the controller's, read from the registration as D4:R4 says, and never
computed by the portal. The registration's `spec.providerRef` is shown as the controller reads it;
when it and the holder disagree, both are shown (D4:R2). The controller today judges a claim only
against the ModuleInstance its `spec.providerRef` names: the catalog's transformer stamps
`providerRef` from the rendering context's name and namespace, and acceptance gets a
ModuleInstance by that reference and looks for the claim in its inventory. A claim a ModulePackage
rendered is therefore refused with reason `ProviderMismatch` once its catalog and provides checks
pass, with a message saying the named ModuleInstance does not exist (or, when an instance of the
same name exists, that its inventory does not own the claim). Before that verdict the claim can sit
pending: with no generated Platform the controller defers it with `PlatformNotReady`, and when an
instance of the same name exists but has written no inventory yet, with
`ProviderInventoryPending` (`Ready=Unknown`). The portal shows such a package as a
refused provider with the controller's reason and message, as it shows any refusal, until the
controller accepts package providers (OQ23).

**Requirements:**

- R1: An instance or package whose inventory holds a TransformerRegistration is shown as a
  provider of it, whatever its kind.
- R2: A provider's standing is the registration's own accepted, active, verdict and reason; the
  portal does not compute or correct it.
- R3: A package holding a claim the controller refused shows as a refused provider with the
  controller's reason and, in local mode, its message.
- R4: A provider whose registration the caller may not read shows that it holds a registration
  whose standing is locked, never a guessed standing.

**Alternatives considered:**

- **Providers are instances only**, as the controller accepts today. Hides a package that ships a
  claim, which the kernel renders the same way as an instance's.
- **Label a refused package provider as a known controller gap.** The portal would be correcting
  the controller's verdict (Principle IV).

**Rationale:** The inventory is the record of what an owner applied, for instances and packages
alike, so it answers "who ships this claim" without trusting the claim. Showing the controller's
verdict unedited keeps the gap visible where it lives.

**Source:** Owner decision 2026-10-05, asked "Can a ModulePackage be a provider? Today the
controller only accepts a ModuleInstance as a TransformerRegistration's provider ...": "Yes it
can. Both Instance and Package are rendered the same way in in the kernel. Meaning if both have
TransformerRegistation both will render them." Controller behaviour read from source (opm-controller
277ca18): `catalog_opm/src/transformers/transformer_registration_transformer.cue:80` stamps
`providerRef`; `internal/controller/transformerregistration_controller.go:140-147` defers with
`PlatformNotReady`, `:175-180` defers with `ProviderInventoryPending` or refuses with
`ProviderMismatch`, and `checkProviderIdentity` (`:369-401`) gets a ModuleInstance by the reference
(messages at `:380` and `:399`); `api/v1alpha1/common_types.go:48` documents the reference as
naming a ModuleInstance.

### D16: "Uses" is what an instance's render used, and is never an edge

**Kind:** contract

**Depends:** enhancement 0015 ("A transformer registration is a cluster-scoped CR, gated by the RBAC the operator already enforces" and "Shrinking `provides` while dependents exist is a removal, and is refused before the old claim is lost")

**Decision:** The pages show, per ModuleInstance, the contracts its last successful render used,
read from `status.requiredContracts` (served as `renderContracts`), under the label "Uses" with the
explanation that these are the contracts the render used. They are a list and a filter, never an
edge (D4:R3 holds). A ModulePackage records no such list, so it shows "not recorded"; a Uses filter
leaves packages out and says so. For a contract a registration provides, "Used by" lists the
readable instances whose `renderContracts` contain it: the intersection of their contracts with
the registration's `spec.provides`, which is the same intersection the controller uses to count a
claim's dependents before it lets the claim go.

**Requirements:**

- R1: An instance's render contracts are shown labelled as what its render used, never as an edge
  and never as the instance's provider demand.
- R2: A package shows that it records no contracts; a Uses filter excludes packages and the view
  says that packages are not included.
- R3: "Used by" for a provided contract lists the readable instances whose render contracts
  contain it, and says when the caller could not list instances everywhere.

**Alternatives considered:**

- **Wait for recorded provider demand** (OQ18). The owner wants instance usage now, and the
  intersection is the one the controller already relies on.
- **Infer a package's usage from its inventory kinds.** A guess (Principle IV).

**Rationale:** The field is recorded and the controller already relies on it for its removal
guard; labelling it as usage keeps it from reading as demand. D4:R3 is unchanged.

**Source:** Owner decision 2026-10-05 ("Instances now, packages later"). opm-controller 277ca18:
`api/v1alpha1/moduleinstance_types.go:168-185` (the field and its use by the removal guard);
`internal/controller/transformerregistration_dependents.go:43-81` (dependents are the instances
whose `requiredContracts` meet the claim's `spec.provides`). Packages recording contracts is OQ24.

### D17: The redesigned UI shows what the cluster records, under the user's words

**Kind:** scope

**Decision:** The web UI has four top-level pages: **Home**, which begins with what is wrong,
**Installed** (ModuleInstances and ModulePackages in one table), **Providers** and **Catalogs**, and a
page per instance, package and catalog. What is wrong is told in a sentence, with the message of the
cluster and the object it is about. Every count on Home opens the list it counts. Page text says
"controller" for opm-controller, "Providers" for TransformerRegistrations and the instances and
packages that hold them, and "Installed" for instances and packages; the read API uses the same
name (`controllerVersion`, owner `controller`). The pages show only what the cluster records, and
what a catalog holds as D21 says. They leave out, until a source exists: a catalog's registry and
digest, which the Platform does not record (OQ26); a health for the Platform itself (OQ22); and the
transformer behind each object (OQ5). The pages show the registrations and catalogs as lists
instead of the platform graph; the read API keeps serving `platform/graph`.

**Requirements:**

- R1: The main navigation is Home, Installed, Providers and Catalogs. The former addresses
  (`/instances`, `/packages` and the tabs of the Platform page) lead to their new place and keep
  their filters.
- R2: Page text names the controller, Providers and Installed; read API field and enum names are
  unchanged by this decision.
- R3: The page of a catalog shows what the Platform and the registrations record (path, version,
  source, enablement, claimants, the contributing registration and the claiming providers), who
  uses it (D16), and its contents (D21). Of a catalog or version that the portal does not know it
  says so, and shows no contents.
- R4: No page shows a Platform health until one has a source.

**Alternatives considered:**

- **Draw the reviewed canvas in full, with placeholders** where data is missing. Shows invented
  facts (Principle IV).
- **Keep Instances and Packages as two views.** Two lists answer one question, what is installed.
- **Begin with the Platform** (until 2027-01-02). The first page described the Platform, and who
  looks after the cluster had to search for the app that is broken.
- **Keep the platform graph on the Platform page.** At a handful of catalogs and registrations the
  rows carry the same joins, with filters, and the graph remains in the API for any client.

**Rationale:** Whoever opens the portal wants to know what is wrong, so that comes first. Showing
recorded data only keeps D3's and D4's promises. Words a platform team uses beat kind names on the
page, while the API keeps its contract.

**Source:** Owner decision 2026-10-05 on catalog contents ("Defer those tabs"). Navigation,
vocabulary, the Platform health omission and the platform graph's removal from the Platform page:
supervisor ruling 2026-10-05 from the owner-reviewed canvas
([evidence 03](design/evidence/03-ui-canvas/)), pending the owner. The wire rename is the
controller rename plan's portal change (PORTAL-1). Home, the four pages, the sentences and the
counts that open a list: owner decisions 2026-12-31, on a mock that the owner tried.

### D18: Every page names the cluster, the reader and the server version

**Kind:** contract

**Decision:** The read API serves a `Cluster` document at `/api/v1alpha1/clusters/{cluster}`, and
every page shows it: the side names the cluster, its menu the kubeconfig context, the name of its
cluster entry (or that the portal runs with in-cluster credentials) and the Kubernetes version of the
API server, and a second menu the username the caller reads as. The version is read once at start from the API server's `/version`, a
non-resource path, the way the portal already reads the discovery documents `/api` and `/apis`:
without an access review. Both are open to every authenticated identity through the built-in
`system:public-info-viewer` and `system:discovery` roles and say nothing about any object; with
discovery, this is the exception to D5:R7's review before every read. When the read fails the
version is absent and pages say it is unknown. The document names nothing else about the
kubeconfig: no server URL, no user entry, no credential. The username is the caller's own.

**Requirements:**

- R1: The `Cluster` document carries the context name and the cluster entry's name, or the
  in-cluster source, and never a server URL, kubeconfig user entry or credential.
- R2: The document's username is the requesting caller's own identity, never another person's or
  the portal's.
- R3: The Kubernetes version is read from `/version` once at start, without a review, and is absent
  when that read failed; the portal reads no non-resource path other than `/version` and the
  discovery documents.

**Alternatives considered:**

- **Review `/version` through the authorization seam.** Needs a second attribute shape
  (non-resource paths) in security-critical code to guard a fact every authenticated identity may
  read, while discovery, read the same way, is not reviewed either.
- **Put these facts in the Platform document.** A caller who may not read the Platform still needs
  to know which cluster and identity the portal reads with, and none of the facts come from the
  Platform object.
- **The kubelet version from Node objects.** A new kind to read, with a list grant on Nodes.
- **No identity on the page.** A user with several kubeconfigs cannot tell which one the portal
  reads with.

**Rationale:** A read-only portal is trusted only as far as the reader knows what it is reading
and as whom; a few short facts, one press away on every page, settle that.

**Source:** Supervisor rulings 2026-10-05, pending the owner: the header facts, from the canvas's
identity card and "reading as" mark ([evidence 03](design/evidence/03-ui-canvas/)); reading
`/version` like discovery, without a review. The supervisor's brief placed the version and context
in the Platform document; the separate document is the writer's proposal for the reason above.
The side with its two menus in place of the header: owner decision 2026-12-31.

### D19: The pages take their look from Loom's design system

**Kind:** scope

**Depends:** D3, D17

**Decision:** The web UI uses the design system of Loom, the owner's other project, unchanged: its
stylesheet, letters and icons are copies from one named commit of loom-design, in the theme Graphite,
light, dark or as the computer. So the two look like relatives. What the portal needs beside them stands in one
stylesheet of its own, which names colours only by Loom's variables. A state is a circle with a word,
finished, at work, stopped, wrong or not known, and never a colour alone. Red stands only for what is
wrong. Each state has the name of its axis before it or above it. A tab shows a count only when the
page already holds it and it covers everything the tab lists. Lists are tables, and on the phone
each row stands by itself.

**Requirements:**

- R1: Every copied file is the same byte for byte as in the commit that is named beside it, and a
  test fails when one differs. A change of the look is made in loom-design and copied.
- R2: The portal's own stylesheet sets no colour that is not a variable of Loom's. A test holds it.
- R3: Every state shows a circle and its word, or the circle has a name that a screen reader reads.
  Where the two states of an app stand together, each has visible text that names it. A value that
  the portal does not know reads "Not known" and never as fine. D3:R1 holds.
- R4: A tab count is shown only when the page holds it without another read and it covers everything
  the tab lists; otherwise the tab shows none.
- R5: A state shows a time only when its source records one for it.
- R6: Text has a contrast ratio of at least 4.5:1 against what it stands on, and the line of a field
  and the lines of a circle at least 3:1, in light and in dark (WCAG 2.2 AA). A test computes it from the
  copied colours, and the browser tests measure it on the pages. A colour of Loom that fails is
  corrected in loom-design.
- R7: withdrawn 2027-01-02: it held the ink and tint of each tone, which the pages no longer have.

**Alternatives considered:**

- **The reviewed canvas's flat look** (this decision until 2027-01-02): a sticky header, square
  badges, state blocks and a stylesheet of the portal's own. It was a second design system to keep,
  and its words, such as "Applied | Applied", did not say what is wrong ([evidence
  03](design/evidence/03-ui-canvas/)).
- **Keep the drafting-table look** (blueprint grid, shadowed panels with registration marks, diamond
  headings, mono labels), which an earlier redesign shipped without recording it ([evidence
  05](design/evidence/05-canvas-gap-report/), section A).
- **"Ready" / "Not ready" for the state of the controller.** It folds Failed, Stalled and
  Reconciling into one word, losing what D3 shows apart.
- **A link to Loom's published stylesheet.** The portal has to work without the internet.
- **Another theme of Loom.** The owner looked at several on real pages and chose Graphite, so that the
  only strong colour on a page is red.

**Rationale:** One design system for both projects is less to keep and connects them. A circle
with a word can be read at a glance and without colour.

**Source:** Owner decisions 2026-12-31 to 2027-01-01, on pictures and a mock ("I want to copy my
design system from Loom"; the theme Graphite; circles also for what is fine). R4 and R5 come from
Principle IV, D7 and D17. R6: owner decision 2026-10-11 to record the floor.

### D20: A package's source is read as the caller, and its own state is shown

**Kind:** contract

**Depends:** D1, D4, D7, D11, D18

**Decision:** The portal reads the Flux source a ModulePackage's `spec.sourceRef` names, so the
package's graph and page show what the cluster says about the source itself: its Ready condition,
its artifact revision, and whether the cluster serves its kind at all. It reads only the kinds the
controller reads (OCIRepository, GitRepository and Bucket in `source.toolkit.fluxcd.io`), chosen as
the controller chooses them, by the sourceRef's kind alone, in the sourceRef's namespace or else
the package's, with one `get` per request for the caller after the
caller's access review and the reader's own, never with list or watch, and it does not follow the
source's `secretRef`. A kind the cluster does not serve is found through discovery without a review
and shown as not installed; the server re-checks that discovery on a timer, never on a request, so
a Flux installed later is found. A Ready source with no artifact is shown as having none, since the
controller does not use it. The artifact's fetch URL is never served. The source is not watched: the
controller watches it and re-reconciles the package, which refreshes the package's page.

**Requirements:**

- R1: The source is read with `get` only, by name, only for OCIRepository, GitRepository and Bucket
  in `source.toolkit.fluxcd.io`, chosen by kind alone whatever `apiVersion` the sourceRef names;
  any other kind is shown as not read, without a review or a read, and a core Secret is refused
  before any review.
- R2: A caller who may not get the source sees it locked, and a reader denied the get sees it as not
  readable by the portal; a failed source read never fails the package's page or document.
- R3: A kind the cluster does not serve is shown as not installed, found through discovery without a
  review (D18:R3); the server re-checks that discovery on a timer of its own, never on a request.
- R4: The served state carries the Ready condition's status, reason and message and
  `status.artifact.revision`, and never `status.artifact.url`.
- R5: The portal's roles gain no rule for the source kinds in V1 (D11:R3). In a Pod run from
  `deploy/` the ServiceAccount is the caller (D13), so the source shows locked; in-cluster, a user
  the cluster allows to get the source sees it as not readable by the portal.
- R6: The Ready condition's message is served cut to at most 1024 Unicode code points, and its
  reason and `status.artifact.revision` to at most 256 each, in local mode and in-cluster; a longer
  value ends with an ellipsis.

**Alternatives considered:**

- **Show the controller's reason only** (`SourceNotReady`). It is already on the page of the app and
  says nothing about the source object; on F1 the only sign that Flux is missing was the
  controller's message.
- **Read whatever kind `spec.sourceRef` names.** A spec field would steer which objects the portal
  reads; the controller refuses other kinds anyway.
- **Watch source objects.** Another watched kind per namespace for a value the package's own topic
  already refreshes.
- **Add the source kinds to the `deploy/` role.** Every launch-token holder would see Flux source
  specs (repository URLs and references); left to the operator of the Pod.

**Rationale:** "Source not ready" has two very different causes, an unready artifact and a missing
source-controller; reading the source as the caller tells them apart without trusting anything the
portal did not read.

**Source:** Owner decision 2026-10-06, asked whether the package graph should read its source: "Read
the source (Recommended)": an authorized get of the package's sourceRef object, showing its Ready
state, its revision, and "kind not installed" when the CRD is missing ([evidence
05](design/evidence/05-canvas-gap-report/), gap instance-25). Controller behaviour read from source
(opm-controller 59537b7): `internal/source/resolve.go:17-22` (the three kinds), `:41-44` (namespace
default), `:60-73` (Ready condition and artifact),
`internal/controller/modulepackage_controller.go:178-241` (the watches, guarded for a missing CRD).
F1's package Ready message (`no matches for kind "OCIRepository"`) shows the not-installed case.
The kind chosen by kind alone and the no-artifact case follow `resolve.go:52,64-69,84-95`. The
three-kind limit and R5: supervisor rulings 2026-10-06, pending the owner. The discovery timer:
planner, 2026-10-06, pending the supervisor and the owner.

R6 (the length cap) is the owner's decision of 2026-10-11 to record the cap as a new requirement
under D20: the owner answered "yes". The three values (1024, 256 and 256 code points) are the
supervisor's rulings of the same day on the E4 gate reviews. The OpenSpec change `align-graph`
carries it.

### D21: What a catalog holds comes with the binary, from signed bundles

**Kind:** contract

**Depends:** D17

**Decision:** The cluster records a catalog by its path and version and nothing of what is in it. The
portal therefore holds the contents of OPM's own catalogs: for each minor version from 4.5 on,
each resource, trait and blueprint with its full name, its sentence, its page on the documentation
site, and whether a provider has to bring it. The data are written from the signed
documentation bundles of the catalog when somebody runs `task catalogs:update`, and are built into the
binary. While it runs, the portal fetches nothing. A weekly workflow looks for a new version and
opens an issue.

**Requirements:**

- R1: The data come only from bundles that docs-kit's publish workflow signed for the repository of
  the catalog. One that cannot be verified fails the task and leaves the data as they were.
- R2: The portal makes no request for these data while it runs.
- R3: A version is known when its minor version is in the data. Of any other version the page says
  that it is not known, and never shows the nearest one.
- R4: Links to the documentation lead to the version that the Platform uses.

**Alternatives considered:**

- **Fetch the data while the portal runs.** It would need the internet and talk to somebody else
  than the cluster.
- **Fetch or evaluate the CUE module of the catalog.** A registry client and a second evaluation in
  a program that only reads status (Principle I, D4).
- **Wait for a contract inventory in the Platform's status** (OQ4). It would cover catalogs that are not
  OPM's, and stays open for that reason.

**Rationale:** Who opens a catalog asks what is in it and where that is explained. The documentation
already answers both, signed and for each version.

**Source:** Owner comment 2026-12-31 on the mock: the page of a catalog should show more of the
catalog and link to its documentation, in the version that is used. It answers OQ25.

### D22: What the controller reports beside its state is told calmly

**Kind:** contract

**Depends:** D3, D8, D17

**Decision:** The controller reports more than whether an app was applied: that somebody changed an
object by hand, that the app or its namespace is suspended, that a package waits for another one, that an app is being deleted,
which objects stay when the app goes, whether the app prunes, and which versions ran before. None
of these is a fault, so none is red. An app that was changed by hand is in a group of its own, "Changed by
hand", on Home and in Installed, behind everything that is wrong or on its way. The page of the app
says each in a sentence, with the message and what to do. An object with the keep mark has a pin and the word
"stays". The versions stand in a tab, with the command that goes back to one; the portal only shows
it, because it writes nothing (D1).

**Requirements:**

- R1: A change by hand changes neither state of the app (D3:R7). The app is counted once, in the first
  group that fits.
- R2: When the controller gave up undoing a change, the app counts as wrong and its Controller state
  reads "Undo failed".
- R3: A package that waits for another one counts as on its way, and its page leads to the other
  one where the message names it.
- R4: Who suspends an app is named: the app itself, its namespace, or both. A word of the controller
  about a suspension that is older than the spec of the app does not count, so nobody who set
  `spec.suspend` to false is sent to the namespace.
- R5: "Prunes" shows the value that counts and who decided it, as the controller wrote it.
- R6: The tab Versions never shows the settings of a version (D8:R7) and says so. It offers the
  command only for a version that was healthy and that can be built again, and not for the one that
  runs or one that somebody went back from, as far as the list shows that. `opm` also compares the
  settings, which the portal never reads, so in rare lists the two name different versions.
- R7: An app whose deletion goes on counts as on its way and has no fault, whatever is missing of it, also when it is
  suspended: the controller deletes it all the same.
  A deletion that is blocked is a fault.

**Alternatives considered:**

- **Count a change by hand as a fault.** Somebody who scales an app on purpose would make Home red.
- **Say it only on the page of the app.** Nobody would look there, because the two states read fine.
- **A button that goes back to a version.** A write (D1).

**Rationale:** Red has to stay for what needs repair. The rest has to be found without a search.

**Source:** Owner decisions 2027-01-02, on pictures: "On the app, and counted on Home", "Prunes: yes",
the pin with its word, and a tab "Versions".

## Open questions

Each question carries a status. An open one carries **Blocking:** `milestone 2` (must be answered
before the in-cluster release), `V2`, a named release or event it must precede, or `deferrable`.

### Access and identity

- **OQ1: Which identity model follows V1 in-cluster: SubjectAccessReview-then-read, impersonation,
  or token passthrough?** Status: open. Blocking: V2. D6 settles V1 on
  SubjectAccessReview-then-read. Impersonation (classic, then ConstrainedImpersonation once the
  floor is 1.36 or later) puts users in the audit log at the cost of an impersonate grant; token
  passthrough works only where the API server trusts the portal's issuer. Binding when V2 adds
  writes (see the open question of enhancement 0027 on the identity under which an in-cluster UI writes an order).
- **OQ2: What is the minimum Kubernetes version?** Status: resolved-by-D12 (owner answer
  2026-10-05: 1.34). The selector check at 1.34 is D12:R2, and the CI job that keeps it is D12:R3.
- **OQ6: Who may read the cluster-scoped Platform and TransformerRegistrations, and do the
  controller's viewer roles aggregate into `view`?** Status: resolved-by-D11 (owner answer
  2026-10-05: no aggregation; D11:R6).
- **OQ8: Does the controller's embedded kernel redact marked secret paths in condition and event
  messages?** Status: resolved-by-D8 (owner answer 2026-10-05: "Hide messages in-cluster"; the
  kernel was found not to redact; D8:R5). Local mode shows messages verbatim (D8:R6).
- **OQ20: Does change detection in the change stream leak a timing signal across access boundaries
  in-cluster?** Status: resolved-by-D2 (supervisor ruling 2026-10-05, pending the owner: compare each
  subscriber's rendered document with the last one sent to it and send only on a difference;
  D2:R7).
- **OQ21: How are background reads authorized in-cluster?** Status: resolved-by-D6 (owner answer
  2026-10-05: a SubjectAccessReview for the portal's own ServiceAccount; D6:R10).

### Status and history

- **OQ3: Should the controller report workload health, or does health stay a consumer concern?**
  Status: open. Blocking: deferrable. D3 computes health in the portal. A controller condition would
  let the CLI and other consumers share one answer; it would also be a health wait the controller has
  deliberately not built. A health for the Platform itself is left out (D17:R4) and asked as OQ22.
- **OQ9: Is a one-hour event feed enough, or should the portal or the controller persist events or
  extend status history?** Status: open. Blocking: deferrable. The controller keeps at most ten
  history entries, so a run of failed retries pushes every earlier entry out. The Overview shows
  exactly those entries.
- **OQ19: Should the controller record render warnings durably in status, not only as events?**
  Status: open. Blocking: deferrable. D9:R5 labels the gap on the instance page.
- **OQ22: Should the Platform show a health of its own, and computed from what?** Status: open.
  Blocking: deferrable. Nothing records one: the Platform's `Ready` is module generation and its
  `ContractsFulfilled` is information (D3:R8), and a roll-up over installed workloads would be the
  portal's invention. Until one is defined, D17:R4 leaves it out.

### Graph and data the controller does not record

- **OQ4: What shape should the Platform's contract inventory take in its status?** Status: open.
  Blocking: deferrable. It would let the Platform view draw which catalog defines which contract and
  which provider fulfils it, and show the contents of a catalog that is not OPM's (D21).
- **OQ5: Should each inventory entry record the transformer that produced it?** Status: open.
  Blocking: deferrable. It would give a transformer-to-object provenance edge, and the transformers
  a provider ships, which the pages leave out (D17).
- **OQ12: Should rendered objects and pod templates carry the instance uuid and namespace labels?**
  Status: open. Blocking: deferrable. V1 walks ownerReferences instead (D10), so this is a
  convenience for other consumers.
- **OQ16: Should the portal draw Flux Kustomization to ModuleInstance edges from Flux labels?**
  Status: open. Blocking: deferrable. Not observed on a live cluster; the capture had no Flux.
- **OQ18: How should provider-contract demand be recorded, and for which owners?** Status: open,
  narrowed 2026-10-05. Blocking: deferrable. `status.requiredContracts` lists every contract the
  render used, so it is not demand. D16 shows its intersection with a registration's
  `spec.provides` as "Used by" on a provider: the same intersection the controller uses to count a
  claim's dependents (`internal/controller/transformerregistration_dependents.go:43-81` at
  opm-controller 277ca18). That is a list, not demand; D4:R3 holds. Still open: a record of demand
  an edge could be drawn from, and what ModulePackages use, which they do not record (OQ24).
  Candidates: per-entry fulfilment, or a separate provider-contract list.
- **OQ23: Should the controller accept a ModulePackage as a TransformerRegistration's provider?**
  Status: open, tracked as
  [opm-controller#254](https://github.com/open-platform-model/opm-controller/issues/254). Blocking:
  deferrable. A controller change, not a portal one. The owner's answer
  that a package can be a provider (D15) meets an acceptance check that gets a ModuleInstance by
  `spec.providerRef`, so a package's claim is refused with `ProviderMismatch`. Accepting it needs
  the reference to name a kind, or acceptance to look for the claim in a package's inventory too,
  and the activation gate to read a package's readiness. Until then D15:R3 shows the refusal.
- **OQ24: Should ModulePackage status record the contracts its render used?** Status: open.
  Blocking: deferrable. A controller change. The owner chose "instances now, packages later";
  until packages record them, D16:R2 shows "not recorded", and the controller's removal guard
  does not count packages as dependents either (it lists ModuleInstances only).
- **OQ25: Where should the portal read a catalog's contents (definitions, their descriptions and
  documentation links, transformers) and the catalog's own description from?** Status:
  resolved-by-D21 (the signed documentation bundles, built into the binary) for OPM's own
  catalogs. The transformers of a catalog are not in them, and a catalog of somebody else waits on
  OQ4.
- **OQ26: Should the controller record, per resolved catalog, when it resolved and the digest it
  resolved to?** Status: open, tracked as
  [opm-controller#230](https://github.com/open-platform-model/opm-controller/issues/230). Blocking:
  deferrable. A controller change. The canvas's Catalog page says "resolved 9 min ago" and shows a
  digest (gap catalog-09 in [evidence 05](design/evidence/05-canvas-gap-report/)). The Platform's
  `status.registry` entries carry neither, and the only times are Platform-wide
  (`Reconcile.Since`, the `Ready` condition's transition), which would claim a per-catalog fact
  (Principle IV). Until the controller records them, the Catalog page shows no resolve time and no
  digest (D17). An unresolved catalog can still show the claiming registration's condition time.
  Candidates: `resolvedAt` and `digest` on each `status.registry` entry, served in
  `v1alpha1.Catalog`.

### Scope of what is shown

- **OQ7: Should a later version show values, and how?** Status: open. Blocking: V2. Options: show
  them to users who may read Secrets in every namespace the inventory renders a Secret into, or have
  the kernel expose a secret-aware projection of values. Either needs the module's schema.
- **OQ11: Should CLI-owned instances be shown?** Status: resolved-by-D3 (shown read-only, with
  health from the CLI's inventory; D3:R6).

### Product and distribution

- **OQ10: When does the read API leave `v1alpha1`, and who may depend on it before then?** Status:
  open. Blocking: before the first release outside `0.x`, and before any adapter is published as
  depending on the API. In the portal enhancement it blocked acceptance; with no acceptance stage left, it binds where
  the promise does. Adapters need to know what the additive-only promise of D2 is worth.
  Candidate: a declared stability point after which a removal needs a new version served beside the
  old one for at least one minor release.
- **OQ13: Is the portal published as an OPM module?** Status: open. Blocking: deferrable. V1 ships
  binaries, an image and an install manifest.
- **OQ14: Does opm-portal join the release cascade as a consumer of opm-controller, or stay a leaf?**
  Status: open. Blocking: deferrable. It starts as a leaf with hand-moved pins.
- **OQ15: Is a multi-cluster hub a goal, or never?** Status: open. Blocking: deferrable. V1 has no
  cluster parameter in its paths; a hub would add a parallel route set.
- **OQ17:** withdrawn: it asked about repo vocabulary outside this design.

## Risks

**Highest: a security failure in a shared, multi-user service.**

- **A shared cache leaks across tenants.** One handler that skips the per-user check shows one team
  another team's objects. *Mitigation:* D7 makes authorization the first step of every read and
  requires the same refusal for existing and missing objects; tests assert a principal without
  access gets zero items from every list.
- **Empty or forged identity reaches the cluster** (CVE-2026-23990 in the Flux Operator UI).
  *Mitigation:* D6 refuses an empty username before any Kubernetes call, strips every `system:`
  group, requires prefixes, and holds no impersonate grant.
- **Values leak through a side door**: the instance spec, the last-applied annotation, and controller
  messages. *Mitigation:* D8 strips the first two everywhere and hides messages in-cluster.

**Next: status that misleads.**

- **Health is wrong in a way the capture did not cover** (a stuck volume attach, a Pod with no
  node). *Mitigation:* health never claims more than kstatus plus D3:R2; unknown and progressing
  are shown as such, and the rule list can grow.
- **Users read "Applied" as "healthy".** *Mitigation:* D3 shows both axes everywhere; the docs
  explain the difference.
- **Controller status is stale or wrong** (issue 209's drift counter, contracts that are not demand,
  ten-entry history). *Mitigation:* D3:R7, D4:R3; OQ9 and OQ18 carry the gaps.

**Then: operational.**

- **The portal breaks on a controller upgrade.** *Mitigation:* the portal pins the controller version
  it reads and moves the pin by hand (OQ14), tested against a captured cluster for that version.
- **Many watched kinds on a provider-heavy cluster.** *Mitigation:* watches are label-selected and
  keep only metadata and status; a scale budget is follow-up work.
- **The project joins the archived dashboards.** *Mitigation:* D2 makes the read API the product,
  so adapters can outlive the UI.

**Drawbacks.** A new repo and release line; no writes and no values in V1; two status values where
users expect one; provider-defined kinds show as not readable; in milestone 2 users are invisible
in the API server's audit log, so the portal's access log is the only record of who read what.

**Alternatives not taken.**

- **A Headlamp plugin instead of a portal.** Plugins run only in the browser, so per-user filtering
  of a shared cache, server-side health and log bounds cannot live there. A plugin over this API
  stays a follow-up.
- **Embed the UI in the controller** (the Flux Operator model). The controller holds cluster-wide
  impersonate and write on ModuleInstances; a UI bug there has the controller's blast radius.
- **Backstage as the base.** A heavy platform with a shared server-side identity by default; it
  stays an adapter target.
- **Re-render modules in the portal.** A second render path that can disagree with the controller's.

## Operations

- **Observability.** RFC 9457 problem documents distinguish `forbidden` (the user's RBAC) from
  `not_readable_by_portal` (the portal's role). Items carry access states and health results say
  when they are partial or polled (`evaluatedAt`, `live`). In-cluster, one structured access-log
  line per authorized or denied read (D6:R7). Liveness, readiness and version endpoints sit outside
  the versioned API.
- **Versioning.** Releases start at `0.1.0` and stay `0.x` until the read API declares stability
  (OQ10). Leaving alpha adds a new path version served beside the old one.
- **Rollback.** The portal writes nothing and keeps no state beyond in-memory sessions: stop the
  binary, or delete the Deployment, its ServiceAccount, role and binding. The controller's viewer
  roles are unbound by default and harmless to leave.
- **Cross-repo ordering.** The controller's viewer roles (D11:R4) must be released before milestone
  2 can show a non-admin platform state; milestone 1 needs nothing from the controller. Any requires
  edge waits on OQ18, provenance on OQ5, a contract inventory on OQ4. The portal pins one controller
  version: the API module it imports and the controller its e2e tests install move together.

## Related enhancements

| Entry | Why |
| --- | --- |
| 0015 (archived) | Catalog contracts and transformer registration: the registration verdicts the Platform view reads, and the readiness rule behind "Applied" (D3, D4) |
| 0027 | Self-service kinds, which V2's writes build on; its open questions hold the marketplace contract |
| 0013 | Secrets, and the diagnostics redaction rule behind D8:R5 |
| The portal enhancement (withdrawn 2026-10-05) | This design's former home |
| The module presentation enhancement (withdrawn 2026-10-05) | The module presentation contract draft; its evidence informs V2 |
