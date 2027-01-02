## Context

The pages are HTML from `html/template`, swapped by htmx, with one page script and one stylesheet.
There is no build step, and the page policy allows files from the portal only and no inline style.
Loom's design system is one stylesheet, `loom.css`, with a script that draws the circles of a state.

## Goals / Non-Goals

**Goals:** the look and the parts of Loom, unchanged; pages that say what is wrong; everything that
the portal shows today can still be found.

**Non-Goals:** sign-in, an in-cluster mode, a marketplace, writing to the cluster, other themes than
Graphite, a client framework.

## Decisions

### The files of Loom are copies

`internal/ui/static/vendor/loom/` holds `loom.css`, its letters and the icons in use, and
`CHECKSUMS` beside them names the commit of loom-design and the SHA-256 of each. Nobody edits them.
What the portal adds stands in `static/portal.css`, which names colours only by the variables of
`loom.css`. Alternative: a link to the published file. The portal has to work without the internet.

### The server draws the circles

Loom's `state.js` writes colours into style attributes, which the page policy forbids. So
`circle(state, size)` in `internal/ui` draws the same shapes with attributes and without a colour,
and `portal.css` gives the colours by `data-state`. A copy of `state.js` under `testdata/loom/`
holds the shapes in a test.

### One frame

The change was built page by page, and for that time the portal held two frames and two stylesheets. Now
there is one of each: `layout.html` and `portal.css`, over the copy of `loom.css`.

### One group for each app

Each app is in the first group that fits: something is wrong, not known, on its way, changed by
hand, suspended, all is well. The function that decides this is the one source for the order of Installed, its filter
State and the counts of Home.

| Group | When |
| --- | --- |
| wrong | Controller is Failed or Stalled, Health is Degraded or Missing, a claim is refused, or the controller gave up undoing a change by hand |
| unknown | Controller or Health is unknown, an object that counts for Health could not be read, or a claim that the reader may not read or whose verdict is unknown |
| working | Controller is Reconciling, Health is Progressing, a claim is pending, it waits for another package, or it is being deleted |
| changed | somebody changed an object by hand |
| suspended | Controller is Suspended |
| fine | everything else |

Before anything of an app was applied, nobody can know its Health. So a first run is on its way and a
suspended app is suspended, and neither is unknown.

### The filter State

One field takes the place of the two fields Applied and Health. Its values are the groups, then
the words of each state with the name of the state before them: `state=wrong`,
`state=controller:Failed`, `state=health:Degraded`. The parameters `applied`, `health` and
`provider` of old links still filter. They have no field, so each shows as a chip that can be removed.

### The order of the list stays while the page is open

The server puts what is wrong first. A live refresh would let a row jump away under the pointer, so
the page script puts the rows of a fresh render into the order that is on the screen. A row that is
new comes at the place that the server gave it.

### Names in the markup

What tests and the page script hold on to:

- `.shell` with `nav.side#nav`, `.main` with `#region-banner` before `main#main`, and
  `nav.bar#nav-bar` for the phone. `html` has `data-theme="graphite"` and, once a mode is chosen,
  `data-mode`.
- `details#cluster-menu` and `details#you-menu` in the side, each with a `.menu`. The choice of the
  mode is three buttons with `data-theme-choice` (`light`, `dark`, `system`) in the second.
- A circle is `svg.state[data-state]` with `role="img"` and a name, or `aria-hidden` when its word
  stands beside it in a `.standing`. The states are `done`, `work`, `stopped`, `error`, `unknown`.
- A state on a page is `.stated[data-axis]` (`controller`, `health` or `claim`) with the name of the
  axis in `.axis`, and a `.standing`.
- Installed: `#list` with a `tbody[data-keep-order]` whose rows have `data-key="<kind>/<namespace>/<name>"`
  and `data-group`. The count is `#shown.shown` in the head of the page. The fields that are used
  less are `.more-fields` after `details#more-filters`, which is open when one of them is set.

- The page of an app: `header.head#owner-head` with `a.back`, `h1`, and the states in `.end`. The tabs
  are `nav.tabs` with links, the open one `aria-current="page"`. The Overview has `#trouble` with one
  `article.trouble[data-by]` (`controller`, `health` or `claim`) for each thing that is wrong, `#tree`
  with `ul.tree > li[data-node]`, `#about` and `#history`. Each follows live by `data-follow`.
- The details are `aside.panel#details[data-node]` inside `main`, with `a#details-close` and `nav.tabs`.
  Its tab stands in the address as `view` (`about`, `events`, `yaml`).

### The tree is drawn from the graph

The tree of the Overview and the graph show the same things, so the tree is made from the graph document:
its nodes, its edges and its groups. What opens in one is `expand` in the address, and opens in the other.
Alternative: a second walk over the inventory, as the Resources tab has. It would fold by rules of its
own, and the two would come apart.

### The folding is a mode of the graph, in `internal/graph`

`graph.Options` gets `Components` (`graph.Fold`, `graph.Folded`, `graph.Open`, empty for the graph of before), `Close`, `First`
and `Show` beside `Expand`. The constants are `FewBoxes = 40` and `LevelNodeCap = 600`. With `Components` set,
`Instance` and `Package` build the graph by level, else exactly the graph of before, so nobody who reads the API sees a
change. In the document (`api/v1alpha1` and `openapi/`), each field optional:

| Field | What it says |
| --- | --- |
| `folding` on the graph | `folds` (the components fold), `shown` and `total` (boxes) |
| `layout.frames[]` | `group`, `x`, `y`, `width`, `height`: the frame of an open family |
| `layout.columns[].width` | The width of the boxes of this column |
| `nodes[].height` | The height of this box |
| `nodes[].fold` | `open`, `objects`, `objectsState`, `pods`, `podsState`, `podsUnread` (Pods in it could not be read), and `claim` with the verdict of a claim that is not accepted. Only on what can fold: each component of an app whose components fold, and each family, which is a node also while it is open |

In the scope of a graph by level, the Pods of a parent that are open keep `memberOf` with the id of their group, as today.
Alternative: folding in the pages. The tree, the graph and any other reader would then each have rules of their own.

### What is open when nobody said so

The first rule that fits decides whether a component, a family or a group of Pods is open: `expand` names it; it holds
the node of `show`; `close` names it; `expand=all`; `close=all`; for a component that `first` names: folded; the app does not
fold: open; a component that is broken: open; else folded.

### A live update asks for what is on the screen

What is open by itself, because it is broken, would fold when it gets well, and a small app would fold when it grows. So the
page carries in `data-keep` the query of what it shows: `expand` and `close`, `first` with every component in its order, and
`folds` (`1` or `0`, which become `folded` and `open`). A live refresh, and a press on a link in the page, send these beside
the address, and the answer to a press names the address without them (`HX-Push-Url`). The address never holds `first` or `folds`, so a page that is loaded again begins with its own order. Links
inside the page name everything that is open now in `expand`, and what a person folded in `close`. The live update also names the
Pods that stand one by one because they are few. Without them, a rollout that makes one more would fold them while somebody looks.

The view is kept by the box: the topmost box in sight that OPM applied stays at its place on the screen. What the cluster
made does not count, because a rollout replaces it.

### The details stand beside the graph, or over it

From 1200 px on the graph gets narrower while details are open, and its view moves sideways only as far as the box needs.
On a smaller screen the details cover it, so there "Show in the graph" leaves `node` out of its address and they close.

### Names in the markup of the graph

- `section.sheet.graph#graph[data-graph]` with `data-follow`. `.full` is the full screen. `data-keep` stands on it, and on
  `#tree` of the Overview.
- In its `header`: `.shows[data-box-count]`, the links `[data-open-all]`, `[data-fold-all]` (only where something folds)
  and `[data-show-all]` ("Show everything", only with `focus`), and the buttons `[data-zoom]` with `out`, `one`, `in`, `fit`, and
  `[data-graph-full]`.
- `.view` scrolls. In it `svg.heads` with a `text.col-name` for each column, and `svg.drawing` with `rect.frame[data-frame-for]`,
  `path.wire[data-from][data-to]` and the boxes.
- A box is `a.node[data-node]` with `data-state` (the circle, or `locked`, or none), `data-made="cluster"` for what the cluster
  made, `aria-current="true"` when its details are open, `.faint` outside the spotlight, and `aria-expanded` when a press opens or
  folds it. Its texts are `.name` and `.more`.
- The two boxes beside a folded component are `a[data-sum="objects"]` and `a[data-sum="pods"]` with `data-sum-of`, the id of
  the component. They are not counted and not in the order of the keyboard, because the component says the same.
- The Pods of a parent that are open fold with `a[data-fold-pods]` at the box of the parent.
- Below: `ul.key` with two lines. In the details: `a[data-in-graph]` ("Show in the graph") and `a[data-component]`.
- In the tree a component that folds has `aria-expanded` like a group.

### The app itself has a YAML view

The details of the app itself show its document, which the `object` read refused until now, although the
events of one object already accept the owner. It is the same document that the reader sees with `kubectl`,
without `spec.values`, under the same two reviews as any other object.

### The contents of OPM's catalogs come with the portal

The cluster records a catalog with its path and version and nothing of what is in it. The docs site is built from public
data that hold each resource, trait and blueprint with its sentence and its page, one bundle for each minor version from 4.5
on, signed. `task catalogs:update` pulls them with `.bin/opm-docs pull`, which checks the signature and refuses anything
else, and `hack/catalogs` writes `internal/catalogs/catalogs.json` from them. The configuration of the pull, with the
signer that is accepted, is `hack/catalogs/bundles.cue`.

`internal/catalogs` embeds that file and imports no package of the module:

| Name | What it gives |
| --- | --- |
| `Contents(path, version)` | The catalog with its `Members` and its `Docs` address, and whether this version is known |
| `Overview(path)` | The address of the overview of all versions, empty for a catalog that is not one of OPM |
| `Find(contract, uses)` | The one member that the contract is, among the catalogs in use (`Use{Path, Version}`) |

A `Member` has `Kind` (`resource`, `trait`, `blueprint`), `Name`, `Version`, `Contract` (the full name), `Sentence`, `Page` (the
whole address) and `ByProvider`. A version is known when its minor version is in the file, because the docs have one page for each
minor version. A prerelease is not known. When two catalogs in use hold a contract, `Find` takes the higher version.

Alternative: fetch the data while the portal runs. It would then need the internet and talk to somebody else than the cluster.

### A weekly look opens an issue

`.github/workflows/catalogs.yml` runs `task catalogs:update` each week and looks whether the file changed. When it did, it
opens an issue that says to run the task, or leaves the one that is open. A run that cannot verify a bundle fails. Alternative: a pull request. The
workflows of this repository may not open one, and a secret that could belongs to the release only.

### One more circle

`circle` gets Loom's `planned`, for a catalog that is named and not in use.

### Where the old tabs lead

`tab=resources` and `tab=yaml` answer with `308` before anything is read, because the address alone says where they go.
`object` becomes the `node` of this object. `tab=conditions` is new.

### A filter on the tree

With `reason` in the address the page asks for the graph with everything open and keeps what has this reason in its health,
with all that stands above it. So the filter sees what is folded too. What the graph has no room for, above 600 boxes, comes from
the document of the app, which has every object, and so do the details of such a line. The field stands above the tree when the app folds or a
reason is set, and its choices come from the inventory.

### Who uses it

`usersOf(contracts)` in `internal/ui` is the one source for every count and every list "Used by". It reads the list of instances
once for a page. Where that list is not whole no page says how many apps there are in
all, and no number stands beside the contracts that the apps use. "Used by" then says how many of them the reader may read.
While it is not known what a claim provides, no list says that no app uses it. Who uses a claim that is accepted and not active
stays in the list, because they wait for it. A refused claim has no such list.

### One more Pod while a log is open

The address of the tab Logs need not name a container, and then the first one is shown. A refresh names the log that is shown, so
a new Pod that sorts before it does not take its place. Only a tab that could read the Pods tells that one is gone. When a Pod is
back under its name, its log is asked for again.

### Names in the markup of section 4

- Every tab of an app has one `section` with the id of the tab: `#events`, `#logs`, `#conditions`, `#provider`, each with `data-follow`.
- Events: `#events table tbody tr[data-type]` (`Warning` or `Normal`), the fields `resource` and `type`, and `a.chip` for `reason`.
- Logs: `#logs [data-log-topic][data-log-previous]` holds `pre.code.log-lines`, whose lines are `span[data-n]`, `.log-state` with a
  `.standing`, and the buttons `[data-log-before]` and `[data-log-wrap]` with `aria-pressed`. The field is `log`.
- Conditions: `#conditions table[data-of]` with `app` or the name of the registration, each row `tr[data-condition]`.
- Provider: `#provider article.claim[data-registration]` with `.provides li[data-contract]` and `.claimed`.
- The list of users: `section#users` with a `tr[data-key]` and `data-group` as on Installed, the field `contract`, and `.users-note`.
- Providers: `#list tr[data-key="claim/<registration>"]`. Catalogs: `#list tr[data-key="catalog/<path>"]`, and `#missing` for the
  contracts that no provider brings, each `[data-contract]`.
- One catalog: `header.head#catalog-head` with `a.back` and `a[data-docs]`, `#trouble`, `nav.tabs`, and `#contents` with `li[data-member]`
  (the full name of the contract) in `section[data-kind]`, the fields `q`, `kind` and `used` (`yes`, `no`), or `#users`, or
  `#events`; `#about` beside the contents.
- Every link to the documentation is `a[data-docs]` with `target="_blank"` and `rel="noopener noreferrer"`.
- Above the tree: the field `reason`, and `#tree[data-filtered]` when it is set.

### What is wrong comes from one function

`troubles(app)` in `internal/ui` gives, for one app, what is wrong: the sentence or the reason, the
message, and the object to show. The page of the app shows all of them, and Home shows the first.

### Home reads the lists, then each app that is wrong

Home takes the two lists and the document of the Platform, as Installed and Providers do. The lists say which app is wrong, and the cause
stands only in the document of the app. So Home reads that document for each app that is wrong, for at most 50, eight at a time, and asks
`troubles` for the sentence: the same function as the page of the app, so the two cannot differ. Later ones have a row without a cause.
When the document says that the app is well by now, because it is newer than the list, the row stays until the next update and tells the state of the
list. Alternative: a cause in the lists of the read API. Every reader of the lists would then pay for it.

### What counts as a thing that is wrong

A row is an app of the group `wrong`, the Platform when its Controller state is Failed or Stalled, or a refused claim that no app
holds. The number in the heading counts the rows, and the number of the group "Something is wrong" counts apps, because it has to be as long as
the list that it opens. So the two can differ by the rows that are no app, and the page names those in words: their row says "the Platform" or "no app holds this claim".

An app whose Pods could not be read is judged by its workloads alone, so it can stand in another group and still be broken. The heading then
holds for what could be read, and a line names the number of these apps. Alternative: such an app is "not known". A reader without Pods would
then have no app that is well.

### The number in the side

Every page draws it, so every page reads the two lists, and follows their topics for that one region. The reads are made by the same
function as the heading of Home. Alternative: the number on Home only. Somebody who looks at another page would not see that something broke.

### Old addresses

The redirect is decided from the address alone, before anything is read. A browser that remembers filters of the old tabs keeps them unused,
because the page no longer names these views.

### A cluster that does not answer

Found on the fixture cluster with its node paused. Three things kept a page from saying so:

- A page made its reads one after the other, and each waited for itself. They run together now (`atOnce`), and Installed shares its lists with the side.
- The list of the instances asked for a review for each object of each app, 5 seconds each, so Installed did not come at all. The first review or read that
  runs into its limit ends the waiting of its document (`authz.OneWait`). Alternative: remember the failure for all readers. But a failure is never cached
  (portal:D6:R4).
- A page that stayed open said "read live", because its stream to the portal was fine. The server closes a topic that it cannot authorize. The
  page then reads itself again: when that fails too, the red line shows, and each heartbeat tries again. When it can be read, the next heartbeat asks for that one topic again.

The red line comes when the held decisions run out and the page could not be read again. That is most often within a minute after the
cluster went away, and on Home up to about 70 seconds with two claims and 5 more for each further one: Home follows the events of each
claim, and the topics are checked one after the other.

### Names in the markup of section 5

- Home: `header.head` with `h1` "Home" and `#read-live`, which holds the name of the cluster, and `[data-live-word]` with "read live" or "not live".
- `section#wrong[data-count]` with its heading `h2` and the list `[data-keep-order]` of `.need[data-key]`. The key is `platform`,
  `instance/<namespace>/<name>`, `package/<namespace>/<name>` or `claim/<registration>`. A row has `h3` for the sentence, `p.context` for the message,
  `small` for whose it is, a `.standing[data-axis]` for each state, and `a.button` "Open".
- `section#groups` with `a.tally[data-group]` for each group, whose number stands in `b`, and a link "All <n>" to Installed.
- `section#platform` with the facts as `dl.facts`, each `dd[data-fact]`: `state`, `type`, `controller`, `kubernetes`, `catalogs`, `providers`.
  Below it `details#platform-conditions` with the table of the tab Conditions, which the parameter `open=conditions` opens.
- `section#lately` with `li[data-key]`, each an `a.event` with the circle, the name, and a `small` with the word and the time. Below it `details#platform-events` with the table of the tab Events
  and the field `eresource`, open when the address has that parameter.
- The side: `#nav-home` and `#bar-home`; `#nav-pages` holds `#nav-home .count` and follows the lists. What is locked has `.locked` with a lock, as on Installed.

### Names of section 6

| Where | Name | What it is |
| --- | --- | --- |
| `internal/stream` | `KindPackages` (`packages`, `packages:<ns>`), `KindActivity` (`activity:<topic of an instance or package>`) | The list of packages, and the merged events of an app. `ListResource(Kind)` names the resource of a list topic |
| `internal/readmodel` | `InventoryObject.Keep`, `InstanceDetail.Revisions []Revision` | The keep mark, and the earlier versions |
| `api/v1alpha1` | `keep` on `InventoryObject` and `GraphNode`; `revisions` on `Instance`; `suspended` on both summaries | `Revision{revision, module, appliedAt, healthyAt, restoredFrom, restore, packageFields}`. `suspended` is `spec.suspend` as written, `true` or absent |
| `internal/health` | `readyWaits` | The reasons of `Ready=False` that are no fault |
| `internal/ui` | `groupChanged` (`changed`), `notices(v, ln)`, `tabVersions` (`versions`) | The group, the calm parts, and the tab |

- A calm part is `article.calm[data-notice]` in `#notices`, which stands below `#trouble`. `data-notice` is `changed`, `seen-late`, `not-compared`, `suspended`
  or `waits`. Its heading, `p.whole` with the message, and its buttons are as in a trouble.
- The mark of a row in Installed is `[data-mark="changed"]`, and the pin in the tree and in the details is `[data-mark="keep"]`.
- Versions: `section#versions table tbody tr[data-revision]`, and `p#rollback` with the command in `code`.
- "Show the Deployment" looks for the objects of the inventory in the message and never takes the message apart. Of several it takes the first
  in the message. The words of the controller can change, and then the button is not there.

### The events of Pods have a topic of their own

The topic `events:` of an app carries only the events about the app itself, so a new event of a Pod changed nothing in it. `activity:`
carries what the page shows. Alternative: widen `events:`. Somebody who follows it would get another document than before.

## Research & Decisions

### Where the look is settled

**Context**: The owner chose the look from mocks in several rounds.
**Decision**: The mock decides the look and the words, and the plan of the work decides where the two
differ. Both belong to the design work of 2026-12-31.

## Risks / Trade-offs

- [The pull request is large] → six sections, each green, and a pause after the second when it grows
  too large to review.
- [Two frames at once] → only on the branch. The last section fails when the old one is still there.
- [The words hide the word of the cluster] → each word has the value of the cluster as its title.
