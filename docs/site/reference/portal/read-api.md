---
title: "Portal read API"
description: "Every resource of the portal's read API, the topics of its change stream, and its problem codes."
type: reference
weight: 10
---

This page lists every resource of the OPM portal's read API, version `v1alpha1`, the topics of its change stream and the problem codes it answers with. The full contract, with every document's fields, is the OpenAPI document [`openapi/v1alpha1.yaml`](https://github.com/open-platform-model/opm-portal/blob/main/openapi/v1alpha1.yaml) in the portal's repository.

## Rules for every resource

- Every resource lives below `/api/v1alpha1`, and every method is `GET`, except the request that changes an open stream's topics, which is `POST`. Any other method is refused with `method_not_allowed`.
- Every path names the cluster. The portal serves one cluster, `default`; any other is answered with `not_found`.
- Every document carries `apiVersion: portal.opmodel.dev/v1alpha1` and a `kind`.
- Every request is authorized for the caller before anything is looked up. A caller who may not make a read receives the same `forbidden` problem whether or not the object exists. A list the caller may not read is empty, its `access` field is `forbidden`, and it carries no count. The `Cluster` document is the one resource that sends no access review: it reads nothing from the cluster.
- An item the caller may not read inside a readable document is marked by its `access` field: `forbidden` (the caller may not read it), `notReadable` (the portal could not read it: the access review or the read failed, or the kind is not served) or `withheld` (a Secret, never read).
- Within `v1alpha1` fields and enumerated values are only added. Clients ignore fields they do not know and treat every enumerated string as open, showing an unknown value as unknown.
- No document carries an instance's or package's `spec.values`, the `values` of an earlier version in `status.revisions`, Secret data or the `kubectl.kubernetes.io/last-applied-configuration` annotation. In local mode, condition and history messages and event notes are served exactly as the controller and the API server wrote them (see the cap below). In-cluster, the text the controller wrote is left out: condition messages (a registration's conditions included), reconcile, history and registration messages, the notes of the events it reports (`reportingController` `opm-controller`), the message of `effectivePrune`, the `packageFields` of a revision, and the health and status messages of `opmodel.dev` objects. History outcomes and provider standings stay. The kubelet's and other controllers' event notes, and the health messages of the workloads a module renders, are served as written. In both modes an event note is capped at 512 Unicode code points: a longer note is cut between code points and ends in an ellipsis.
- Every condition carries a `tone`, how it reads for its type, because its status alone does not say it: `Stalled=True` is `abnormal`, `Reconciling=True` `progressing`, `ContractsFulfilled=False` `informational`. At `Drifted` the reason counts too: `Drifted=False` with `WatchForbidden` and `Drifted=Unknown` with `DriftCheckForbidden` are `informational`, because a right is missing. Every other `Unknown` status, and a type the portal does not know, is `unknown`. A condition whose reason the portal knows also carries its `meaning` and, when you can act on it, its `nextStep`. A reason that is a failure has a short `title` too. The health of an object carries `title` and `nextStep` in the same way.

## Resources

Paths are below `/api/v1alpha1`.

| Resource | Returns |
| --- | --- |
| `GET /clusters/{cluster}` | `Cluster`: the connection the portal reads with: its `mode`, its `source` (`kubeconfig` or `in-cluster`), the kubeconfig `context` and the name of its `clusterEntry`, `readingAs` with your own username, and the API server's `kubernetesVersion`, read once when the portal started and absent when that read failed. It never names a server URL, a kubeconfig user entry or a credential. |
| `GET /clusters/{cluster}/instances` | `InstanceList`: the ModuleInstances the caller may list, each with its applied state, health, render contracts and provider claims. `?namespace=` lists one namespace. |
| `GET /clusters/{cluster}/instances/{namespace}/{name}` | `Instance`: one ModuleInstance with its components and inventory. |
| `GET /clusters/{cluster}/instances/{namespace}/{name}/graph` | `Graph`: the instance's relationship graph. `?expand=` opens a group node, `?showScaledDown=true` shows ReplicaSets scaled to zero. `?components=fold` asks for the graph by level that the portal draws: each component of an app with more than 40 boxes is one box, which `expand` opens and `close` folds by its id. A broken component is open until `close` names it. `folded` and `open` in place of `fold` do the one or the other whatever the size is. `first` names the components the caller shows already, which then come first in that order, and `show` names one node whose holder is open. On a Service node you may read, `endpointsReady` is the count of ready endpoints the cluster records for it (0 included), and `endpointsUnread` is `true` instead when you may not list its EndpointSlices, the portal's role may not, or the list failed; both are absent when the cluster records no EndpointSlice for the Service, and on every other node and every other resource. |
| `GET /clusters/{cluster}/instances/{namespace}/{name}/events` | `EventList`: recent events about the instance, or, with `?group=&kind=&namespace=&name=`, about one object it reaches. With `?scope=all` (the default is `scope=owner`), the instance's events merged with those of every object its inventory reaches that you may read and of the runtime children below them, newest first. `scope=all` takes no object parameters, and any other `scope` is `400 bad_request`. The list carries `scope: all`, and `partial: true` when something was left out: an object or event namespace you may not read, a list that failed, or runtime children you may not read. The `events:` topic carries the instance's own feed alone; the `activity:` topic carries this one. |
| `GET /clusters/{cluster}/instances/{namespace}/{name}/object` | `Object`: the instance itself or one object it reaches, named by `?group=&kind=&namespace=&name=`, as the cluster serves it, without managed fields, the last-applied annotation or values. A Secret, and an object no inventory reaches, are refused with `forbidden`. |
| `GET /clusters/{cluster}/packages` | `PackageList`: the ModulePackages the caller may list, each with its interval, source artifact and provider claims. `?namespace=` lists one namespace. |
| `GET /clusters/{cluster}/packages/{namespace}/{name}` | `Package`: one ModulePackage with its components and inventory. |
| `GET /clusters/{cluster}/packages/{namespace}/{name}/graph` | `Graph`: the package's relationship graph. Its Service nodes carry the same endpoint fields as the instance graph. |
| `GET /clusters/{cluster}/packages/{namespace}/{name}/events` | `EventList`: recent events about the package, or about one object it reaches. `?scope=all` merges the package's events with those of its inventory, as for an instance, and carries `scope` and `partial` the same way. |
| `GET /clusters/{cluster}/packages/{namespace}/{name}/object` | `Object`: the package itself or one object it reaches, as for an instance. |
| `GET /clusters/{cluster}/platform` | `Platform`: the Platform, its catalogs and its transformer registrations, each with its conditions and the instances and packages that hold it. |
| `GET /clusters/{cluster}/platform/graph` | `Graph`: catalogs, registrations and the instances that provide them. |
| `GET /clusters/{cluster}/platform/events` | `EventList`: recent events about the Platform. |
| `GET /clusters/{cluster}/platform/registrations/{name}/events` | `EventList`: recent events about one TransformerRegistration. |
| `GET /clusters/{cluster}/stream` | A server-sent-events stream of the topics named in `?topics=`. |
| `POST /clusters/{cluster}/stream/{stream}/topics` | Adds and removes topics on an open stream of this session, named by the id its `open` event carries. The body is JSON, `{"add": [topic], "remove": [topic]}`, with `Content-Type: application/json`; the answer is `204`. An added topic the caller may not follow is closed on the stream. |

## Providers, sources and outcomes

These fields join objects the portal already reads, or read fields of them; none needs a read of its own.

| Field | On | Holds |
| --- | --- | --- |
| `providerOf` | `Instance`, `Package` and their list items | One entry per TransformerRegistration the inventory holds: its `registration` name and your `access` to the registrations (`ok`, `forbidden` or `notReadable`). With `access: ok`, the registration's own `accepted`, `active`, `verdict` and `reason`, and `providerRefMatches`: true only when the owner is a ModuleInstance that the registration's `spec.providerRef` names. It is always false for a package, because the reference names a ModuleInstance, and absent for a registration the inventory names but the cluster does not hold, whose `verdict` is `Unknown`. `providerOf` is absent when the inventory holds no registration. |
| `heldBy` | each registration of a `Platform` | The ModuleInstances and ModulePackages you may read whose inventory holds the registration, whatever their kind. `provider` still names the ModuleInstance `spec.providerRef` names, so the two can differ. |
| `heldByPartial` | each registration of a `Platform` | `true` when you may not list every ModuleInstance and ModulePackage, or the portal does not hold every namespace (it was started with `--namespaces`), so `heldBy` may lack a holder, even when it is empty. |
| `conditions` | each registration of a `Platform` | The registration's own status conditions, with `tone`, `meaning` and `nextStep` as on every condition. |
| `inventoryRevision` | `Instance` and its list items | The controller's `status.inventory.revision`: an integer from 1 that counts the successful applies that wrote an inventory. Absent when the controller recorded none, and never a default. Packages do not serve it. |
| `renderContracts` | `InstanceList` items, as on `Instance` | The contracts the instance's last successful render used. Not what it demands of a provider. Packages record none. |
| `interval` | `Package` and its list items | `spec.interval` as written; absent when the package sets none. |
| `prune` | `Instance`, `Package` and their list items | `spec.prune` as written; absent when the object does not set it, never a default. |
| `effectivePrune` | `Instance`, `Package` and their list items | Whether the controller deletes the objects of the instance or package, and what decided it, as the controller reports it in `status.prune`. `value` is `true` or `false`; also with `true`, Namespaces, CRDs and objects marked `opmodel.dev/keep` always stay, and PersistentVolumeClaims unless `spec.dataPolicy` is `Delete`. `from` is `Spec` (`spec.prune`), `Namespace` (the annotation `opmodel.dev/prune` on the object's own namespace) or `Default` (the controller's own default), and is an open enumeration. `message` is the controller's message about a value of that annotation that is not allowed; absent when there is none, and in-cluster. The value can differ from `prune`. `effectivePrune` is absent when the controller reports none, as one before 1.8.0 does, and for an instance the CLI owns. |
| `suspended` | `Instance`, `Package` and their list items | `true` when the object itself sets `spec.suspend`; absent otherwise. An app that its namespace suspends has the state `Suspended` and no `suspended`. |
| `flapping` | every `health`, and the `health` of a graph node | `true` when a container crashes again and again: it was started again at least twice and has not run for ten minutes since, or the cluster waits before the next start (`CrashLoopBackOff`). It can be up at this moment. For an app and a component it is `true` when one of the counted objects is. Absent otherwise. |
| `keep` | every inventory object, and its node in a graph | `true` when the object has the annotation `opmodel.dev/keep: "true"`, by which OPM never deletes it. Absent otherwise, and for an object you may not read. |
| `revisions` | `Instance` | The versions that `status.revisions` records, newest first: `revision` (its number), `module`, `appliedAt`, `healthyAt` (absent when it was never seen healthy), `restoredFrom`, `restore` (`Exact`, `PackageFields`, `LocalModule` or `TooLarge`: whether one can go back to it, as it is written there) and `packageFields`. Never their settings. Absent when none is recorded. |
| `serviceAccountName` | `Instance`, `Package` | The ServiceAccount the controller applies the objects as (`spec.serviceAccountName`); absent when the controller applies as its own identity. |
| `sourceArtifact` | `Package` and its list items | The `revision` and `digest` the controller recorded for the fetched source; absent when it recorded none. The fetch URL is not served. |
| `sourceState` | `Package`, and the `source` node of a package graph | The Flux source the package's `spec.sourceRef` names, read as you: its `access` (`ok`, `forbidden` or `notReadable`) and, with `access: ok`, its `state`: `ready`, `notReady` (the Ready condition is `False`), `noArtifact` (Ready is `True` and the source has no artifact, which the controller does not use), `unknown`, `notFound`, `kindNotServed` (the cluster serves no such kind, as when Flux is not installed) or `unsupportedKind` (the controller reads only OCIRepository, GitRepository and Bucket). Alongside it come the Ready condition's `reason` and `message` and the artifact's `revision`, as source-controller wrote them, cut to 256, 1024 and 256 Unicode code points; a longer value ends with an ellipsis. The artifact's URL is not served. Absent when the package names no source. The state is not counted in the package's `health`. These enumerations are open. |
| `outcome` | every history entry | `Succeeded` when the controller wrote phase `complete`, `Failed` when it wrote no phase and a message, `Unknown` otherwise. Served in both modes, also where the message is left out. |

## Change stream topics

`GET /clusters/{cluster}/stream?topics=<topic>,<topic>` follows several topics on one connection. Each topic carries the document its `GET` returns, rendered for the caller. The stream's first event, `open`, carries `{stream: <id>}`; post to `stream/<id>/topics` to change the topics while the stream stays open.

For those who follow an `activity:` topic already, its events are read at most once in 5 seconds, however often the app changes and however many they are. Whoever begins to follow it gets a reading of their own. An event of a Pod alone arrives with the next refresh, after 30 seconds at most.

| Topic | Document |
| --- | --- |
| `platform` | `Platform` |
| `instances` | `InstanceList`, cluster-wide |
| `instances:<namespace>` | `InstanceList` of one namespace |
| `instance:<namespace>/<name>` | `Instance` |
| `packages` | `PackageList`, cluster-wide |
| `packages:<namespace>` | `PackageList` of one namespace |
| `package:<namespace>/<name>` | `Package` |
| `events:platform` | `EventList` of the Platform |
| `events:instance:<namespace>/<name>` | `EventList` of an instance |
| `events:package:<namespace>/<name>` | `EventList` of a package |
| `events:registration:<name>` | `EventList` of a registration |
| `activity:instance:<namespace>/<name>` | `EventList` of an instance and everything below it, as with `?scope=all` |
| `activity:package:<namespace>/<name>` | `EventList` of a package and everything below it, as with `?scope=all` |
| `log:<namespace>/<pod>/<container>` | The log of one container of a Pod an OPM inventory reaches |
| `log:<namespace>/<pod>/<container>/previous` | The log of that container's previous, terminated instance |

A change to a TransformerRegistration also reaches the `instance:` or `package:` topic of every owner whose inventory holds it, and the lists that hold that owner, so their `providerOf` follows it. A change to an instance or package that holds, or held, a registration reaches `platform`, so `heldBy` follows it.

A `snapshot` event carries `{topic, items: [document]}`; `upsert`, `delete` and `k8sevent` events carry `{topic, item: document}`. A `delete`, and a snapshot of an object that does not exist, carry a `Removed` document. An `upsert` or `k8sevent` event is sent only when the document rendered for the caller differs from the last one sent on that topic, so a change the caller cannot see sends nothing; a `delete` is always sent. A reconnect with the `Last-Event-ID` of the last event received sends only what differs from what the caller already holds. A topic the caller may not follow is closed with a `closed` event naming a problem code. When the caller's session ends, the stream's last event is `expired`, carrying `{code: unauthenticated}`, and the response ends; the stream cannot be resumed, so a client stops and signs in again. To resume after a disconnect, reconnect with the `Last-Event-ID` header.

A log topic is served where the serving mode routes it; local mode does. Its snapshot carries the recent messages, and `log` and `logend` events carry `{topic, item: message}`. A Pod in an `Instance` or `Package` names its containers in `containers`, the names its log topics take. A message has a `seq`, a `type` (`line`, `marker` or `end`), its `container`, and, as its type needs, `time`, `text`, `marker` (`truncated`, `rate-limited` or `skipped`), `cut`, `dropped` or `reason`. These enumerations are open. Log text is untrusted. A session follows at most four log topics at once.

## Problem codes

Every error the read API answers is an RFC 9457 problem document, media type `application/problem+json`, with a `code`. The set of codes may grow.

| Status | `code` | Meaning |
| --- | --- | --- |
| 400 | `bad_request` | A path or query value is malformed, or a topic is malformed, not served or beyond the stream's limit. |
| 401 | `unauthenticated` | The request names no authenticated user. |
| 403 | `forbidden` | The caller may not make this read, or the portal does not serve the object. The same for an object that does not exist. |
| 404 | `not_found` | The object does not exist, and the caller may read its kind there; or the cluster is not `default`; or the path is not a read API resource. |
| 405 | `method_not_allowed` | The resource does not take the method: every resource takes `GET`, and a stream's topics take `POST`. |
| 429 | `too_many_streams` | The session, or the portal, holds as many streams as it may. |
| 503 | `not_readable_by_portal` | The portal's reading identity may not list and watch the kind, or its cache has not synced yet. |
| 503 | `upstream_unavailable` | An access review or the Kubernetes API failed, or the portal is shutting down. Try again. |

## Refusals before the read API

In local mode, the portal's front door answers some requests before the read API sees them. These answers have a plain-text body, not a problem document:

| Status | Request |
| --- | --- |
| 403 | Any request whose `Host` header is not `127.0.0.1`, `localhost`, `[::1]` or the address the portal listens on, with the portal's port. |
| 403 | A request with a method other than `GET`, `HEAD` or `OPTIONS` that comes from another origin. |
| 403 | A `GET /launch` whose token is missing, wrong or already used, from a browser without the session. A browser with the session is sent on whatever the token. |
| 405 | A `/launch` request with a method other than `GET`. |

A `GET /launch` that is not refused answers `200` with Home, under the new session; its script then moves the browser once to `/`. A request without the session cookie reaches the read API and is answered with `unauthenticated`.
