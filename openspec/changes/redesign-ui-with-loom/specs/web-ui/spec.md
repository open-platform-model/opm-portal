## ADDED Requirements

### Requirement: The look is Loom's design system, unchanged
A page SHALL take its look from the copy of Loom's stylesheet, letters and icons, in the theme
Graphite. Each copied file SHALL be the same byte for byte as in one named commit of loom-design, and
a test SHALL fail when one differs, is missing from the list, or is listed and gone. The portal's own
stylesheet SHALL name colours only by the variables of Loom's.

#### Scenario: A changed byte

- **WHEN** one byte of the copied `loom.css` is changed
- **THEN** the UI's test suite fails and names the file

#### Scenario: A colour of its own

- **WHEN** the portal's stylesheet sets a colour that is no variable of Loom's
- **THEN** the UI's test suite fails

### Requirement: Every page has a side, and a bar on the phone
A page SHALL show at its left a side with the portal's name, a menu for the cluster, the pages
(Home, Installed, Providers, Catalogs) with the open one marked, and a menu for the reader. Up to 820 px the side
SHALL be one row at the top, and the pages SHALL stand in a bar at the lower edge. The side SHALL
stay in sight while a long page scrolls. Both menus SHALL open without script.

#### Scenario: The F1 side

- **WHEN** a signed-in browser opens Installed on the F1 capture
- **THEN** the side shows the pages with Installed as the current one, the name of the context, and
  "Reads as" with the username

#### Scenario: On the phone

- **WHEN** the same page is open at 390 px
- **THEN** the bar at the lower edge shows the pages with Installed as the current one, and the page
  does not scroll sideways

#### Scenario: A move to another page

- **WHEN** a reader with script presses a page in the side or in the bar
- **THEN** both mark the new page as the current one

### Requirement: The menu of the cluster names what is read
The menu of the cluster SHALL show the kubeconfig context, the cluster entry when its name differs,
the Kubernetes version and the version of the controller, each from the read API. What a document does not carry, or
could not be read, SHALL read "Not known". In a Pod the
side SHALL read "in cluster" and the menu SHALL name no context. A long name SHALL be
cut in the side and whole in the menu.

#### Scenario: A cluster entry that differs from the context

- **WHEN** the context is `admin@prod-east` and the cluster entry is `prod-east`
- **THEN** the side shows `admin@prod-east`, and the menu shows both, each with its name

#### Scenario: The cluster document cannot be read

- **WHEN** the read of the `Cluster` document fails
- **THEN** the page and its navigation still render, the cluster, the reader and the Kubernetes version read "Not
  known", and the browser remembers no filters for this page

#### Scenario: The Platform may not be read

- **WHEN** the reader may not read the Platform
- **THEN** the menu says "Not known" for the controller, and everything else in it stands as before

### Requirement: The menu of the reader says what the portal may do
The menu of the reader SHALL say that the portal reads with the rights of this reader and changes
nothing, lead to the read API, and offer Light, Dark and "As the computer", with the chosen one
marked for the eye and for a screen reader.

#### Scenario: Dark is chosen

- **WHEN** a reader picks Dark
- **THEN** the page turns dark at once, Dark is marked, and the next page opens dark

### Requirement: A state is a circle with a word
Every state on a page SHALL show a circle and, beside it, the word of the state, or the circle SHALL
have a name that a screen reader reads. The circles SHALL have the shapes of Loom's: finished for what
is applied, healthy or accepted, at work for what goes on, stopped for what is suspended, a red one for
what is wrong, and a dashed ring for what is not known. A value that the portal does not know SHALL
read "Not known", with the value as its title, and never as fine.

#### Scenario: A value that nobody knows

- **WHEN** the read API gives the health state `Sleeping`
- **THEN** the page shows the dashed ring and "Not known", and the title names `Sleeping`

#### Scenario: Shapes that differ from Loom's

- **WHEN** a circle of the portal has another shape than the state of the same name in Loom's
  `state.js`
- **THEN** the UI's test suite fails

### Requirement: Controller and Health have one word for each state
The state of the controller SHALL be named Controller and read Applied, Applying, Suspended, Stuck,
"Failed, tries again", Failed, "Being deleted", "By the CLI" or "Not known". The state of the objects SHALL be named
Health and read Healthy, Progressing, Degraded, Missing or "Not known". A health that is partial or
not live SHALL say so beside its word. The two SHALL never be made into one. Source: portal:D3.

#### Scenario: An app that is applied and does not run

- **WHEN** an instance is Applied and its health is Degraded
- **THEN** its row shows Controller with "Applied" and the finished circle, and Health with
  "Degraded" and the red circle

#### Scenario: A failure that is tried again

- **WHEN** the state is Failed and the controller tries again
- **THEN** the word is "Failed, tries again"

### Requirement: Installed is one table with what is wrong first
Installed SHALL list the instances and packages that the reader may list in one table: an icon and a
name for the kind, name and namespace, Controller, Health, module or source, objects and the time of the last apply. Apps
where something is wrong SHALL stand first, then what is not known, on its way, changed by hand, suspended and well,
each group by namespace and name. Where the controller recorded no apply, the page SHALL show no
time. The whole row SHALL lead to the app.

#### Scenario: A broken app stands first

- **WHEN** the health of `web/web` is Degraded and every other app is well
- **THEN** `web/web` is the first row

#### Scenario: No time was recorded

- **WHEN** the CLI applied an instance, and nothing recorded when
- **THEN** its row says "not recorded" and shows no time

#### Scenario: The cells of one row at 390 px

- **WHEN** Installed is open at 390 px
- **THEN** each row shows the name, Controller and Health, each state with its name and its word,
  and the page does not scroll sideways

### Requirement: An Installed row names a claim
A row of an app that holds a claim of a provider SHALL say so in words beside the namespace:
"provider" when it is accepted and active, and else "claim refused", "claim waiting", "accepted, not
active", "removal blocked" or "claim not known". A claim that the reader may not read SHALL read
"claim locked". Source: portal:D15:R2/R4.

#### Scenario: A refused claim

- **WHEN** an instance is Applied and Healthy and its claim is refused
- **THEN** its row says "claim refused" in the colour of an error, and the app is in the group of what
  is wrong

### Requirement: What is flapping says so beside "Degraded"
Beside "Degraded" of what is flapping SHALL stand an icon with the word "flapping": on Home, in Installed and "Used by", at the top of the
app, in its tree and in the details. Beside any other state it SHALL NOT stand. Source: portal:D3:R2.

#### Scenario: A container is up between two crashes

- **WHEN** a container of podinfo crashed twice and runs since 20 seconds
- **THEN** its rows on Home and in Installed read "Degraded" and "flapping"

### Requirement: The page says how old a reading is
Where an object is not followed live, its details SHALL say when the portal read it, and the details of its component and its app SHALL say
when the oldest of these was read. Except for this and the line of a lost stream, every time on a page SHALL be one that the cluster
recorded. Source: portal:D3:R5.

#### Scenario: A Service that lost its label

- **WHEN** the Service of podinfo is not followed live and was read 20 seconds ago
- **THEN** its details say that it was read 20 seconds ago, and the details of an object that is followed live say nothing of this

### Requirement: "All is well" says what was left out
On Home, the line "All is well" SHALL say how many of its apps were judged without their Pods, and how many the controller
could not compare with what it applied (`Drifted=Unknown`).

#### Scenario: A reader without Pods

- **WHEN** the reader may not read Pods, and 4 of 6 apps that are well have some
- **THEN** the line reads "All is well", "4 of them without their Pods, which could not be read" and 6

#### Scenario: An app that the controller may not compare

- **WHEN** one app that is well has `Drifted=Unknown/DriftCheckForbidden`
- **THEN** it counts as well, and the line says "1 of them not compared, so a change by hand would not show"

### Requirement: Every app is in one group
Every app SHALL be in the first of these groups that fits. Something is wrong: Controller is Failed or Stuck, Health is Degraded
or Missing, or a claim is refused. Not known: a state or a claim is not known, or an object that counts could not be read. On its way:
Applying (also a first apply, whose Health nobody can know), Progressing, or a claim that waits, is not active or cannot be removed. Then "Changed by hand",
Suspended, and All is well for everything else.

#### Scenario: A suspended app that is healthy

- **WHEN** an instance is suspended and Healthy
- **THEN** it is in the group Suspended

#### Scenario: A suspended app that is broken

- **WHEN** an instance is suspended and Degraded
- **THEN** it is in the group "Something is wrong"

#### Scenario: An app of the CLI whose health is not known

- **WHEN** an instance is owned by the CLI and its health is Unknown
- **THEN** it is in the group "Not known"

#### Scenario: A package that waits before its first install

- **WHEN** a package waits for another one, and nothing of it was applied so far
- **THEN** it is in the group "On its way", although its Health is not known

#### Scenario: A package suspended before its first install

- **WHEN** a package is suspended, and nothing of it was applied so far
- **THEN** it is in the group Suspended, although its Health is not known

#### Scenario: An object that the reader may not read

- **WHEN** the objects of an app that the reader may read are Healthy, and it may not read another one
- **THEN** the app is in the group "Not known", and the circle of its Health is dashed

### Requirement: Installed filters by one state
Installed SHALL offer a search, Namespace, State and Kind, and behind "More" Uses, "Managed by" and
Module. State SHALL offer the groups and then the words of both states that occur, each with the
name of its state before it, such as "Health: Degraded". Kind SHALL offer Instance, Package and
Provider. "Managed by" SHALL offer `opm-controller` and `opm-cli`. "More" SHALL be open when one of its
fields is set, and SHALL open without script. The filters SHALL stand in the address.

#### Scenario: A group from the address

- **WHEN** a browser opens `/installed?state=wrong`
- **THEN** the list holds exactly the apps of the group "Something is wrong", and the field State
  shows that name

#### Scenario: One word of one state

- **WHEN** a browser opens `/installed?state=controller:Failed`
- **THEN** the list holds exactly the apps whose Controller state is Failed

#### Scenario: Providers only

- **WHEN** a browser opens `/installed?kind=provider`
- **THEN** the list holds the instances and packages that hold a claim

#### Scenario: Two filters together

- **WHEN** a browser opens `/installed?state=wrong&namespace=default`
- **THEN** each row fits both

### Requirement: Filters of old links still apply
The parameters `applied`, `health` and `provider` of links from before SHALL still filter Installed.
They have no field, so each SHALL show as a chip that says its name and value and removes it.

#### Scenario: An old link

- **WHEN** a browser opens `/installed?health=Degraded`
- **THEN** the list holds only Degraded apps, and a chip "Health: Degraded" removes the filter

### Requirement: Installed says how many it shows
The head of Installed SHALL say how many apps there are and in how many namespaces, or with a filter
how many of how many. Where a list may not be read or failed, it SHALL say that it counts only what
the reader may read. The count SHALL follow live.

#### Scenario: Without a filter

- **WHEN** a signed-in browser opens `/installed` on the F1 capture
- **THEN** the head says "7 in 5 namespaces"

#### Scenario: With a filter

- **WHEN** it opens `/installed?namespace=default`
- **THEN** the head says "3 of 7"

### Requirement: A live refresh keeps the order of Installed
A live refresh of Installed SHALL change circles, words and counts in place and SHALL keep the rows in
the order that they had. An app that is new SHALL come in, and one that is gone SHALL go. The next
time the page is loaded, what is wrong SHALL stand first again.

#### Scenario: An app breaks while the list is open

- **WHEN** the last row of the open list becomes Degraded
- **THEN** its circle and its word change without a reload, and it stays the last row

### Requirement: The page of an app opens on an overview
The page of an instance or a package SHALL open on the tab Overview. Its head SHALL lead back to
Installed, name the app, its kind and its namespace, and show Controller and Health, each with its name,
its circle and its word, and below them what is partial or not live. An app that holds a claim SHALL show
the standing of the claim beside them. An address without `tab` SHALL open the Overview. Each other tab
SHALL keep its address.

#### Scenario: A healthy app

- **WHEN** a signed-in browser opens `/instances/default/podinfo` on the F1 capture
- **THEN** the head shows "podinfo", "Instance in default", Controller "Applied" and Health "Healthy", and no
  sentence says that something is wrong

#### Scenario: A provider

- **WHEN** it opens `/instances/default/backup-provider`
- **THEN** the head also shows Claim with the word "Accepted"

### Requirement: What is wrong is told in a sentence
Where Controller is Failed or Stuck, Health is Degraded or Missing, or a claim is refused, the Overview SHALL
begin with a part for each of these, in this order. The part SHALL show a sentence when the portal knows
the reason, and else the reason as the cluster wrote it, and the whole message of the cluster. It SHALL say
what to do where the portal knows that. A claim that was refused SHALL have one part, also when it is why Health is not good.

#### Scenario: An image that does not exist

- **WHEN** a Pod of podinfo waits with the reason `ImagePullBackOff`
- **THEN** the part says "A container image cannot be pulled", shows the message of the cluster whole, and
  "Show the Pod" opens the details of this Pod

#### Scenario: A reason that the portal does not know

- **WHEN** the reason of the worst object is one without an entry, such as `SomethingNew`
- **THEN** the part shows `SomethingNew` and the message, and no sentence

#### Scenario: Two things are wrong

- **WHEN** the controller failed and a Pod of the app is broken too
- **THEN** there is a part for the controller and then one for the health

#### Scenario: A refused claim

- **WHEN** the claim of an app that runs was refused
- **THEN** the part says "The claim of a provider was refused" with the reason and the message of the
  controller

### Requirement: A part for the health names the cause
The part for the health SHALL tell of the object that is the cause, a Pod before what stands above it,
and SHALL have a button that shows this object, such as "Show the Pod". For a health that is not good
and has no reason that the reader may read, the part SHALL say so and not invent one. Each part SHALL lead to
the events.

#### Scenario: The Pod before its Deployment

- **WHEN** a Deployment has failed, and one of its Pods cannot pull its image
- **THEN** the part tells of the Pod, and its button is "Show the Pod"

#### Scenario: The cause may not be read

- **WHEN** the health is Degraded and the reader may not read the object that is the cause
- **THEN** the part says that an object that the reader may not read can be the cause, and names no reason

### Requirement: The Overview shows what an app is made of
The Overview SHALL show a tree of the same things that the graph shows: the source of a package, each component,
its objects and what the cluster made below them. Each SHALL have an icon, its kind, its name, and a
circle with its word. The tree SHALL follow live and keep its order.

#### Scenario: The tree of podinfo

- **WHEN** a signed-in browser opens `/instances/default/podinfo` on the F1 capture
- **THEN** the tree shows the component, below it the Service and the Deployment, and below that the
  ReplicaSet and its two Pods

### Requirement: The tree folds and locks as the graph does
What is one box in the graph SHALL be one line of the tree with its counts, which opens in place, also without
script: in a large app each component that is not broken, and everywhere a group. An object that the reader may not
read SHALL have a lock and the word "Locked", and never a state. An app that has applied nothing SHALL say so.

#### Scenario: A large app

- **WHEN** a reader opens an app of 418 boxes with one broken component
- **THEN** the objects of the broken component stand in the tree, and every other component is one line

#### Scenario: A group of configuration

- **WHEN** a reader opens the group of CRDs in the tree of `cert-manager/cert-manager`
- **THEN** its members stand below it, the address holds the group as `expand`, and the graph shows the same
  group open

#### Scenario: An object without rights

- **WHEN** the reader may not read Services
- **THEN** the Service of podinfo stands in the tree with a lock and "Locked"

#### Scenario: Pods without rights

- **WHEN** the reader may not read Pods
- **THEN** each workload, and each component that holds one, says "Pods not read", and the graph has a box with a
  lock in the place of its Pods

### Requirement: The details of an object open at the right
A press on a line of the tree SHALL open its details in a panel at the right, 480 px wide, and over the whole window up to
820 px, while the page beside it stays as it was. The address SHALL hold what is open as `node`, so a link opens the same.
The details SHALL close with a button and with Escape, and the focus SHALL then be back on the line.

#### Scenario: Opened and closed

- **WHEN** a reader presses the Deployment in the tree and then Escape
- **THEN** the panel opens with the Deployment, closes again, and the focus is on the line of the
  Deployment

#### Scenario: On the phone

- **WHEN** the details open at 390 px
- **THEN** they cover the whole window, and the button that closes them is in sight

### Requirement: The details show one object
The panel SHALL show the kind, the name, the state with its word, and the tabs About, Events and
YAML, and for a Pod a link to its log. A component and a group, which are no objects of Kubernetes, SHALL
have About only. A live update SHALL renew what the panel shows and SHALL NOT close it. Without script
each of this SHALL work as a link.

#### Scenario: The YAML of the app itself

- **WHEN** a reader presses the name of the app in "About"
- **THEN** the panel opens with the ModuleInstance, and its tab YAML shows the document without `spec.values`

#### Scenario: An object that is gone

- **WHEN** a link names a `node` that the app does not have
- **THEN** the panel says that it is not there any more, and the page beside it is whole

#### Scenario: A package that the app depends on

- **WHEN** the details of its box open
- **THEN** they have a link to the page of that package

#### Scenario: A locked object

- **WHEN** the details of an object open that the reader may not read
- **THEN** the panel shows a lock and why, and neither facts nor events nor YAML

#### Scenario: A box that the graph leaves out

- **WHEN** everything is open in an app of 881 boxes, and the address names an object that is not among the 600 that
  are drawn
- **THEN** the panel says that it is not among the boxes, and not that it is gone

### Requirement: The Overview tells about the app
"About" SHALL show what the cluster records: the module and its version, or the source, path,
interval, pruning, revision and dependencies of a package; the namespace, "Managed by" with `opm-controller`
or `opm-cli`, the ServiceAccount that applies, the number of objects, when it was last
applied, and the contracts that the render used. What is not recorded SHALL say "not recorded".

#### Scenario: An app of the CLI

- **WHEN** a signed-in browser opens `/instances/web/web` on the F1 capture
- **THEN** "About" says `opm-cli` beside "Managed by", and that what it uses is not recorded

#### Scenario: A package

- **WHEN** it opens `/packages/pkg/podinfo`
- **THEN** "About" shows the source `OCIRepository pkg/podinfo-release`, its interval, whether it prunes, and "not
  recorded" beside the revision

### Requirement: The Overview tells the history
"History" SHALL show each recorded run with its outcome as a circle and a word, its time and its
message, and its number, the newest first. A time SHALL stand only where the cluster recorded one.

#### Scenario: A run that failed

- **WHEN** the newest recorded run failed and the one before it succeeded
- **THEN** the first line has the red circle and the message of the run, and the second the circle
  for what is finished

#### Scenario: Nothing was recorded

- **WHEN** the history of an app is empty
- **THEN** "History" says that no run is recorded

### Requirement: The tab Graph shows a graph by level
The tab Graph of an instance and of a package SHALL draw the graph by level, folded when the app is large, as SVG
made by the server. Each column SHALL have its title, which stays in sight while the graph scrolls. The lines SHALL
run from each box to what it made. Above it SHALL stand "Shows 43 of 418 boxes", or the number alone when all are
drawn. An app that has applied nothing SHALL say so.

#### Scenario: A large app

- **WHEN** a browser opens the Graph tab of an app of 418 boxes with one broken component
- **THEN** the page says "Shows 43 of 418 boxes", the broken component stands open at the top, and every other
  component is one line with "6 objects" and "3 Pods" beside it

#### Scenario: A small app

- **WHEN** a browser opens the Graph tab of `default/podinfo` on the F1 capture
- **THEN** every box is drawn, and there is nothing to fold

#### Scenario: Nothing applied

- **WHEN** a browser opens the Graph tab of `/packages/pkg/podinfo` on the F1 capture
- **THEN** it shows the package and its source, and says that nothing is applied yet

### Requirement: A box has a circle, a name and a line below
A box SHALL show the circle of its state, a name and a line below it: for an object its kind and then its name, for a
ReplicaSet, a Job or a Pod the part of its name that tells it apart and then its reason or state, for a component
what it holds. What is broken SHALL have a red border, and what the cluster made a dashed one. The accessible name SHALL
hold the kind, the whole name and the word of the state.

#### Scenario: A Pod that waits

- **WHEN** a Pod of podinfo waits with the reason `ImagePullBackOff`
- **THEN** its box has the red circle, a dashed red border, the last part of its name and `ImagePullBackOff`

#### Scenario: A box that may not be read

- **WHEN** the reader may not read Services
- **THEN** the box of the Service has a lock and "Locked", and no circle

### Requirement: The graph says the state of a claim and of a source
The box of a TransformerRegistration SHALL show the standing of its claim, and a component that is folded SHALL NOT look
well while it holds a claim that is not accepted. The box of a source SHALL show whether the source is ready, with its
reason. A package that another one depends on SHALL have no circle, because its state is not read.

#### Scenario: An accepted claim

- **WHEN** a browser opens the Graph tab of `default/backup-provider` on the F1 capture
- **THEN** the box of the registration says "Accepted"

#### Scenario: A kind that is not installed

- **WHEN** a browser opens the Graph tab of `/packages/pkg/podinfo` on the F1 capture
- **THEN** the box of the source says "Kind not installed"

### Requirement: A line opens and folds in place
A press on a folded line SHALL open it where it stands, and a press on an open component of a large app or an open family
SHALL fold it. Several MAY be open at once. "Open all" and "Fold all" SHALL do so for the whole graph. What is open SHALL stand
in the address, as `expand` and `close`, and SHALL be open in the tree of the Overview too. Without script each SHALL work
as a link.

#### Scenario: Two are open

- **WHEN** a reader opens one component of a large app and then a second one
- **THEN** both are open, the address names both, and the order of the lines is as before

#### Scenario: A broken component is folded

- **WHEN** a reader presses the broken component, which is open, and then loads the page again
- **THEN** it is folded, and the address names it as `close`

#### Scenario: Seen in the tree

- **WHEN** a reader opens a component in the graph and then the tab Overview
- **THEN** the objects of this component stand in the tree

### Requirement: A live update leaves the graph as it was
A live update SHALL change circles, words and counts in the graph and in the tree. It SHALL NOT change the order of the
components, open or fold anything, move what the reader looks at, change the zoom, leave the full screen or
close the details. This SHALL hold too when a component breaks or gets well, and when the app grows or shrinks past 40 boxes.

#### Scenario: A rollout while two components are open

- **WHEN** a reader has two components of a large app open, one of them broken, and the details of an object, and a new version
  is rolled out that heals the one and breaks another
- **THEN** the circles change without a reload, both components are still open and no other is, the lines have the order
  of before, the box at the top of the view stands where it stood, and the details are open

#### Scenario: A small app grows

- **WHEN** an app of 38 boxes gets 5 more Pods while its graph is open
- **THEN** every component is still open

#### Scenario: Loaded again

- **WHEN** the reader then loads the page again
- **THEN** the component that is broken now stands first

### Requirement: A press on a box opens its details
A press on a box that is no line to open SHALL open the details of its object at the right, as the tree does, with the same
tabs, and mark the box. The box of the app itself SHALL open the details of the app. The graph SHALL keep its place, its
zoom and its full screen. Escape SHALL close the details first and then leave the full screen.

#### Scenario: The YAML of a Deployment

- **WHEN** a reader presses the Deployment in the graph and then the tab YAML
- **THEN** the details show its YAML, the box is marked, and the address holds `node`

#### Scenario: In the full screen

- **WHEN** a reader opens the details of a Pod while the graph fills the window, and presses Escape twice
- **THEN** the first press closes the details, and the second leaves the full screen

### Requirement: The details lead to the graph
The details of an object SHALL have the link "Show in the graph", and the details of an object of a component a link to
the details of this component. "Show in the graph" SHALL open the tab Graph with `focus` in the address: the box is in the
middle of the view, and everything that is neither above nor below it is faint. The details SHALL stay open, but close
where they would cover the graph. "Show everything" SHALL end this, and change nothing else.

#### Scenario: From the tree into the graph

- **WHEN** a reader presses "Show in the graph" in the details of a Pod of podinfo
- **THEN** the Graph tab opens with this Pod, its ReplicaSet, its Deployment, the component and the app in full, and the Service
  faint

#### Scenario: A Pod in a folded component

- **WHEN** a link has `focus` with a Pod of a component that is folded
- **THEN** the component is open, and the Pod is in sight

#### Scenario: Show everything

- **WHEN** the reader then presses "Show everything"
- **THEN** nothing is faint, the details are as they were, and the address holds no `focus`

#### Scenario: On a phone

- **WHEN** a reader presses "Show in the graph" on a phone
- **THEN** the details close, and the box is in sight

### Requirement: The graph zooms, fits and fills the window
With script the graph SHALL have buttons for smaller, larger, back to 100 %, fit, and full screen, each with a name. It
SHALL open at 100 %. Ctrl or Cmd with the wheel SHALL zoom at the pointer, from 10 % to 200 %, and a pull with the mouse
SHALL move the graph and press nothing. The full screen SHALL fill the window of the page and stay while lines open and
fold.

#### Scenario: Fit

- **WHEN** a reader presses "Fit" on a graph that is larger than its view
- **THEN** the whole graph is in sight, and the button for 100 % says the new size

#### Scenario: A pull is no press

- **WHEN** a reader pulls the graph with the mouse from a box
- **THEN** the view moves and no details open

### Requirement: A key says what the borders mean
Below the graph a key SHALL say which border means "Applied by" and the name of who manages the app, `opm-controller` or
`opm-cli`, and which one "Made by the cluster".

#### Scenario: An app of the CLI

- **WHEN** a browser opens the Graph tab of `web/web` on the F1 capture
- **THEN** the key says "Applied by opm-cli"

### Requirement: The tabs of an app are in order
The page of an app SHALL have the tabs Overview, Graph, Events, Logs and Conditions, in this order, Versions after
Graph when earlier versions are recorded, and Provider last when the app holds a claim. Each SHALL be a link that the server renders. Events SHALL
carry its count as before. `tab=resources` SHALL lead to the Overview, and `tab=yaml` to the details with
the YAML of the object that the address names, else of the app itself, each with `308` and with `node`,
`focus` and `reason` kept.

#### Scenario: The tabs of a provider

- **WHEN** a signed-in browser opens `/instances/default/backup-provider` on the F1 capture
- **THEN** the tabs read Overview, Graph, Events, Logs, Conditions and Provider

#### Scenario: An old link to the YAML of an object

- **WHEN** it opens `/instances/default/podinfo?tab=yaml&object=<the Deployment>`
- **THEN** it is led to the Overview with `node=<the Deployment>` and `view=yaml`, and the YAML is there

#### Scenario: An old link to the resources with a reason

- **WHEN** it opens `/instances/default/podinfo?tab=resources&reason=ImagePullBackOff`
- **THEN** it is led to the Overview with `reason=ImagePullBackOff`

### Requirement: The tree is filtered by a reason
Above the tree of an app with more than 40 boxes the Overview SHALL offer the field Reason, with the
reasons of the health of its objects and how many objects have each. A `reason` in the address SHALL filter the tree of
any app: it SHALL show each object with this reason, also one that is folded away otherwise, below what it
belongs to, and say how many there are. One press SHALL take the filter away.

#### Scenario: One reason in a large app

- **WHEN** a reader opens an app of 418 boxes with `reason=ImagePullBackOff`
- **THEN** the tree shows the Pods with this reason, with their ReplicaSet, Deployment and component above
  them, and nothing else

#### Scenario: A reason that nothing has

- **WHEN** a reader opens podinfo with `reason=ImagePullBackOff` and every object is healthy
- **THEN** the tree says that no object has this reason, and offers to show all

### Requirement: The tab Events is a table
The tab Events SHALL be a table with what happened, to which object, the message, how often and when last,
the newest first, with a warning told apart by a sign and not by colour alone. The object SHALL be a link that
filters by it. Fields SHALL filter by resource and by type, and a `reason` in the address SHALL show as a chip that removes
it. The tab SHALL say that Kubernetes keeps events for about an hour and that no state comes from them.

#### Scenario: From an event to all events of its object

- **WHEN** the user follows the Deployment in a line of podinfo's Events
- **THEN** only the events of the Deployment are listed, and the field Resource names it

#### Scenario: No event

- **WHEN** an app has no event in the last hour
- **THEN** the tab says so, and that the history on the Overview goes further back

### Requirement: The tab Logs shows one container
The tab Logs SHALL have one field that picks a container of a Pod, the lines with their numbers as text, and
the state of the log as a circle with a word. A button SHALL show the log from before the last restart, and one
SHALL wrap long lines. An app without a Pod SHALL say that logs come from Pods.

#### Scenario: Podinfo's log

- **WHEN** a browser with script opens podinfo's tab Logs
- **THEN** the first container of its first Pod is picked, its lines come in with their numbers, and the state
  reads "Live"

#### Scenario: One more Pod

- **WHEN** a second Pod, whose name comes first, is there while the log of the first is open
- **THEN** the field offers both, and the log stays and reads "Live"

#### Scenario: The Pods cannot be read for a moment

- **WHEN** a live change finds that the Pods may not be read while a log is open
- **THEN** the log stays and does not say that the Pod is gone

#### Scenario: Nothing is applied

- **WHEN** the tab opens for an app that has applied nothing
- **THEN** it says that there is no Pod yet, and no log is asked for

### Requirement: The tab Conditions shows what the controller wrote
The tab Conditions SHALL show each condition of the app in a table: its type, its status as a circle with the
word of the cluster, its reason with what it means and the message, and since when. The conditions of
each claim that the app holds SHALL follow in a table of their own. What the reader may not read SHALL say so.

#### Scenario: Podinfo's conditions

- **WHEN** a signed-in browser opens `/instances/default/podinfo?tab=conditions` on the F1 capture
- **THEN** each condition has a line with its status, its reason, its meaning and its time

#### Scenario: The conditions of a claim

- **WHEN** it opens the same tab of `default/backup-provider`
- **THEN** below the conditions of the app there is a table for `default.backup-provider`

### Requirement: The tab Provider tells what the app brings
The tab Provider SHALL show for each claim that the app holds what it provides, each contract with its
sentence and its documentation where the portal knows them, and with the number of apps that use it. Beside it SHALL
stand the claim: its state in words, its registration, its catalog as a link, its version, whether the
Platform has taken the catalog in from it, and the provider that it names when that is another one. The state SHALL be the
verdict of the controller and never one of the portal.

#### Scenario: An accepted provider

- **WHEN** a signed-in browser opens `/instances/default/backup-provider?tab=provider` on the F1 capture
- **THEN** it shows "Accepted", the contract `backup@v1alpha1` with "1 app", and a link to the catalog

#### Scenario: A refused provider

- **WHEN** it opens the tab of a package whose claim was refused with `ProviderMismatch`
- **THEN** it says that OPM refused the claim, with the reason and the message, and that nothing of it can be
  used until that is solved

#### Scenario: A removal that is blocked

- **WHEN** the verdict of a claim is `RemovalBlocked`
- **THEN** the state reads "Removal blocked" with the message, and what it provides is still there

#### Scenario: The Platform may not be read

- **WHEN** the reader may list the registrations and not read the Platform
- **THEN** the tab names the claim with its state, and says that its catalog and its version are locked

### Requirement: Providers is a page of its own
`/providers` SHALL be a table of the claims that the reader may read, and a page of the side and of the
bar on the phone. Each line SHALL show the app that holds the claim, its state in words, the contracts
that it brings, and its catalog with the version, and SHALL lead to the tab Provider of the app. A claim that is not
accepted or not active SHALL show its reason and that it brings nothing so far. Any other SHALL show by how many apps it is used.

#### Scenario: The F1 capture

- **WHEN** a signed-in browser opens `/providers` on the F1 capture
- **THEN** `backup-provider` reads "Accepted" and "used by 1 app", and the claim
  `default.refused-claim-fixture` reads "Refused" with `CatalogUnresolved`

#### Scenario: A claim without an app

- **WHEN** no app that the reader may read holds a claim
- **THEN** its line has the name of the registration and says so, and leads to its catalog

#### Scenario: A claim that names another app

- **WHEN** `spec.providerRef` names an app that does not hold the claim
- **THEN** its line, and "About" on the page of its catalog, name that app

#### Scenario: The claims may not be read

- **WHEN** the reader may not list TransformerRegistrations
- **THEN** the page says that they are locked, and never that there are none

#### Scenario: The users cannot be counted

- **WHEN** the reader may not list the instances of every namespace
- **THEN** no line says by how many apps a claim is used

### Requirement: Catalogs is a page of its own
`/catalogs` SHALL be a table of the catalogs that the Platform subscribes to, has taken in, or that a claim
names, and a page of the side and of the bar on the phone. Each line SHALL show the path, the state "In use",
"Not in use", "Switched off" or "Not loaded", the version, and where the catalog comes from, and SHALL lead to its page.
"Not in use" SHALL be a catalog that only a claim names, and "Not loaded" one that the Platform wants and does not have.

#### Scenario: The F1 capture

- **WHEN** a signed-in browser opens `/catalogs` on the F1 capture
- **THEN** `opmodel.dev/catalogs/opm@v4` is "In use" and the Platform subscribes to it, the backup catalog is
  "In use" and brought by `backup-provider`, and the catalog of the refused claim is "Not in use"

#### Scenario: Two versions of a catalog

- **WHEN** the Platform uses `opmodel.dev/catalogs/opm@v4` 4.11.0 and `opmodel.dev/catalogs/opm@v5` 5.0.0
- **THEN** each has a line and a page of its own

#### Scenario: The Platform may not be read

- **WHEN** the reader may not read the Platform
- **THEN** the page says that it is locked and names no catalog

### Requirement: Catalogs names what no provider brings
When the Platform says that contracts have no provider, `/catalogs` SHALL say so below the table, with the
name of each contract that the message of the controller holds, and the message itself folded below. It SHALL be told as
something that waits and not as an error.

#### Scenario: The F1 capture

- **WHEN** a signed-in browser opens `/catalogs` on the F1 capture
- **THEN** a notice says that no provider brings `backup-command@v1alpha1` yet

#### Scenario: A message in another form

- **WHEN** the message of the controller has a form that the portal does not know
- **THEN** the notice says that some contracts have no provider, and shows the message whole

### Requirement: Old filters of providers and catalogs still apply
The parameters `pq`, `pstatus` and `provides` SHALL filter `/providers`, and `cq`, `csource` and `claimed` SHALL filter
`/catalogs`. They have no field, so each SHALL show as a chip that says its name and value and removes it. Each page SHALL
then say how many lines it shows of how many. The pages SHALL not remember them.

#### Scenario: Refused claims only

- **WHEN** a browser opens `/providers?pstatus=refused`
- **THEN** only refused claims are listed, and a chip "State: Refused" removes the filter

### Requirement: The page of a catalog shows what it holds
`/catalog?path=` SHALL open on the tab Contents. For a catalog of OPM in a version that the portal knows it SHALL list
every resource, trait and blueprint of this version in groups, each with its name, its version, one sentence and a link to its
documentation, and a button SHALL lead to the documentation of this version. This SHALL need no internet. A
contract that a provider has to bring SHALL say which app brings it, or that no provider does.

#### Scenario: Two versions side by side

- **WHEN** the Platform uses opm 4.11.0 and 5.0.0 and a reader opens the page of each
- **THEN** the first lists `container@v1beta1` and the second `container@v1beta2`, and each links to
  the documentation of its own version

#### Scenario: A contract that a provider brings

- **WHEN** a signed-in browser opens the page of `opmodel.dev/catalogs/opm@v4` on the F1 capture
- **THEN** `backup@v1alpha1` says "Provided by backup-provider", and `backup-command@v1alpha1` that no provider brings
  it here

#### Scenario: A provider whose app may not be read

- **WHEN** the reader may read the claim of `backup@v1alpha1` and not the app that holds it
- **THEN** the contract names the claim as its provider

#### Scenario: The old tab of claims

- **WHEN** a browser opens a catalog with `tab=claims`
- **THEN** the tab Contents is open

### Requirement: The contents are filtered
The contents SHALL be filtered by a search in name and sentence, by kind, and by whether an app here uses them, with the
filters in the address. Each contract that apps use SHALL show by how many, which leads to the tab "Used by"
with this contract. A blueprint SHALL have no such count, and the page SHALL say that the cluster records only the resources and
traits in it. Where the instances of every namespace cannot be listed there SHALL be no count.

#### Scenario: What is used here

- **WHEN** a browser opens the page of `opmodel.dev/catalogs/opm@v4` with `used=yes` on the F1 capture
- **THEN** it lists only resources and traits that an app uses, each with its number of apps

#### Scenario: Nothing fits

- **WHEN** a search finds nothing
- **THEN** the page says so and offers to clear the filters

### Requirement: A catalog that the portal does not know says so
For a catalog of OPM in a version that the portal does not know, the page SHALL say so, show the contracts that the apps here use
from it, and link to the overview of all its versions. It SHALL never show the contents of another version. For
any other catalog it SHALL show what the claims for it provide, and say that the rest is not known.

#### Scenario: A newer version

- **WHEN** the Platform uses `opmodel.dev/catalogs/opm@v5` 5.99.0
- **THEN** the page says that this portal does not know the version, lists what the apps here use, and links to
  `https://open-platform-model.github.io/opmodel.dev/catalogs/opm/`

#### Scenario: A catalog of somebody else

- **WHEN** a signed-in browser opens the page of the backup catalog on the F1 capture
- **THEN** it lists `backup@v1alpha1`, and says that the cluster does not tell what else is in the catalog

### Requirement: The page of a catalog tells about the catalog
Beside the contents "About" SHALL show the version, where the catalog comes from, each claim for it with its state and its
app, how much it holds, and by how many apps it is used. A catalog that was refused or not loaded SHALL begin with a part as the
page of an app has: the reason, the message, since when, what to do where the portal knows that, and a link to the events
with this reason. The tab Events SHALL list the events of the Platform and of the claims, with fields for
type and reason.

#### Scenario: A refused catalog

- **WHEN** a signed-in browser opens the page of the catalog that `default.refused-claim-fixture` claims
- **THEN** the page begins with `CatalogUnresolved` and the message of the controller, and its link opens the tab Events
  filtered by this reason

#### Scenario: The claims may not be read

- **WHEN** the reader may read the Platform and not list the registrations
- **THEN** "About" says that the claims are locked, and the state of the Platform's own catalogs is shown

### Requirement: "Used by" is a list like Installed
The tab "Used by" of a catalog, and the tab Provider of an app, SHALL list the apps that use its contracts with the name, the
namespace, Controller and Health as on Installed, what they use and when they were last applied, and a press SHALL lead to the
app. A field Contract SHALL filter the list. What an app uses SHALL belong to the one catalog in use that
holds it. For a catalog of somebody else the contracts SHALL be those that its claims provide.

#### Scenario: From a provider to an app and back

- **WHEN** a browser opens the tab Provider of `default/backup-provider` and presses `backup-consumer` in "Used by"
- **THEN** the page of `backup-consumer` opens, and the contract `backup` in its "About" and its catalog lead back

#### Scenario: One contract

- **WHEN** the tab "Used by" opens with a `contract`
- **THEN** it lists only the apps that use this contract, and the field names it

### Requirement: "Used by" says who cannot stand in it
"Used by" SHALL say that packages, and apps that the CLI applies, do not record what they use. It SHALL say that it may be
incomplete where the reader may not list the instances of every namespace, and that it is locked where no list can be read. It
SHALL say that no app uses it only where the whole list was read and it is known what the claim provides.

#### Scenario: One namespace only

- **WHEN** the reader may list instances only in `default` and opens the tab Provider of `default/backup-provider`
- **THEN** the list shows `backup-consumer` and says that it may be incomplete, and no count says "1 app"

#### Scenario: A claim that may not be read

- **WHEN** the reader may not read the claim of `default/backup-provider`, which an app uses
- **THEN** the tab Provider neither counts apps nor says that no app uses it

#### Scenario: Nobody uses it

- **WHEN** no app uses the contracts of a catalog and every list was read
- **THEN** the tab says that no app uses it yet

### Requirement: What an app uses leads to its documentation
Each contract under "Uses" on the Overview SHALL be a link to its page in the documentation, in the version of
the catalog that the Platform uses and that holds it. When two catalogs in use hold it, the higher version SHALL
count. Where the portal knows no such page, or the reader may not read the Platform, it SHALL be plain text. A link to
the documentation SHALL open a new tab and SHALL tell the site neither the address of the page nor anything about the
cluster.

#### Scenario: The version that the Platform uses

- **WHEN** an app uses `opmodel.dev/catalogs/opm/resources/container@v1beta1` and the Platform uses opm 4.11.0 and 5.0.0
- **THEN** the link leads to `…/catalogs/opm/4.11/resources/container/`

#### Scenario: A contract of somebody else

- **WHEN** an app uses a contract of a catalog that the portal does not know
- **THEN** its name is plain text

### Requirement: The tab Events carries a count
The tab Events of an app SHALL show after its label the number of lines that it lists without a filter, when every
object's events could be read, and no number else. Versions SHALL show how many there are. The other tabs of an app and of a catalog SHALL have none.

#### Scenario: A filter does not change the count

- **WHEN** a browser opens podinfo's page with `tab=events&type=Warning`
- **THEN** the count is the number without the filter, and the list shows only warnings

#### Scenario: Events left out

- **WHEN** the events of some objects could not be read
- **THEN** the tab has no count, and the list says that some are left out

### Requirement: Home is the first page
`/` SHALL be Home, the first page of the side and of the bar on the phone. It SHALL show in this order: what is wrong, the number of apps in
each group, the Platform, and below "Lately" what the controller recorded last. Beside its title it SHALL name the cluster and say "read
live" while the stream is open, and "not live" at any other time and without script.

#### Scenario: The F1 capture

- **WHEN** a signed-in browser opens `/` on the F1 capture
- **THEN** the page has the title "Home" and begins with what is wrong

#### Scenario: The stream is lost

- **WHEN** the connection of the open page is lost
- **THEN** the words beside the title say "not live", and "read live" again once what the page shows was read again

### Requirement: Home names everything that is wrong
Home SHALL have one row for each app of the group "Something is wrong", in the order of Installed. Before them SHALL stand the Platform when
its Controller state is Failed or Stuck, and after them each refused claim that no app holds. The heading SHALL say how many rows there
are. Without a row it SHALL say that nothing is wrong, and when not everything could be read, also of one app, that this holds for what
was read.

#### Scenario: Four faults of different kinds

- **WHEN** one app does not pull its image, one package has no source, one app holds a refused claim, and one app cannot be rendered
- **THEN** the heading says "4 things are wrong", and each of them has a row

#### Scenario: Nothing is wrong

- **WHEN** every app is well, on its way or suspended
- **THEN** the page says "Nothing is wrong" and has no row

#### Scenario: A refused claim without an app

- **WHEN** a signed-in browser opens `/` on the F1 capture
- **THEN** `default.refused-claim-fixture` has a row that says that no app holds it, and its link leads to the page of its catalog, which has
  the whole message and what to do

#### Scenario: The Platform failed

- **WHEN** the Platform's `Ready` is `False` with the reason `CoreMajorMismatch`
- **THEN** its row stands first, and its link opens the conditions of the Platform on Home

#### Scenario: Packages may not be read

- **WHEN** the reader may list no ModulePackage, and no instance is wrong
- **THEN** the heading says that nothing is wrong in what the reader may read, and a lock names the packages

#### Scenario: Pods may not be read

- **WHEN** the reader may list both kinds of app and no Pod, and an app is broken only in its Pods
- **THEN** the heading says that nothing is wrong in what could be read, and a line says in how many apps not everything could be read

#### Scenario: A cluster without a Platform

- **WHEN** the cluster has no Platform, and every app is well
- **THEN** the page says that nothing is wrong, and that a refused claim that no app holds does not stand there

#### Scenario: The cluster does not answer

- **WHEN** neither list can be read
- **THEN** the heading says that what is wrong is not known, and never that nothing is wrong

### Requirement: Home covers the namespaces that the portal was given
Started with `--namespaces`, the portal SHALL read the apps of Home and of Installed in each of these namespaces, follow them live, and say on both
pages which ones they are and that it reads only them. A lock SHALL name those in which the reader may not list a kind. Without a fault the heading SHALL say
that nothing is wrong in the namespaces that the portal reads. Source: portal:D5:R5.

#### Scenario: A reader with rights in one namespace

- **WHEN** the portal is started with `--namespaces default`, and its reader may list the apps only there
- **THEN** Home names what is wrong in `default`, counts its apps, and says that it reads only the apps in `default`

#### Scenario: One of two namespaces is locked

- **WHEN** it is started with `--namespaces default,web`, and the reader may list nothing in `web`
- **THEN** Home shows the apps of `default`, and a lock names `web`

#### Scenario: A locked namespace beside one without apps

- **WHEN** it is started with `--namespaces nothing-here,web`, `nothing-here` has no app, and the reader may list nothing in `web`
- **THEN** Installed names `web` at a lock, and does not say that nothing is installed

### Requirement: Who uses it, in the namespaces that the portal was given
Started with `--namespaces`, the pages of a provider and of a catalog SHALL name that option as the reason why "Used by" and what the apps use
may be incomplete, and SHALL speak of missing rights only for a namespace in which the reader may not list module instances. Source: portal:D5:R5.

#### Scenario: A reader with every right

- **WHEN** the portal is started with `--namespaces default,web`, and its reader may list everything
- **THEN** "Used by" says that the portal reads only the apps in `default` and `web`, and not that the reader may not list something

### Requirement: A row of Home tells one fault
Each row SHALL show the sentence of the first trouble of the page of that app, the message of the cluster in one line, the app with its
namespace, its states as on that page, and a link "Open" to the app. The time of the fault SHALL stand there where the cluster recorded one. All rows
SHALL have the same height, also on the phone. An app whose document could not be read SHALL keep its row, with its states and without a cause.

#### Scenario: The same sentence as on the page of the app

- **WHEN** an app is Degraded because an image cannot be pulled
- **THEN** its row on Home and the page of the app have the same sentence and the same message

#### Scenario: More than one trouble

- **WHEN** an app has two troubles
- **THEN** its one row tells the first, and says "and 1 more"

#### Scenario: A cause without a sentence

- **WHEN** the portal has no sentence for the reason
- **THEN** the row shows the reason as the cluster wrote it

#### Scenario: Many faults

- **WHEN** more than 50 apps are wrong
- **THEN** each has a row, and the ones after the first 50 say that the cause stands on the page of the app

### Requirement: Home counts the apps in groups
Home SHALL show each group with its circle, its word and its number, in the order of Installed, "Not known" only when an app is in it. Each
SHALL be a link to Installed with this group as the filter, whose list has as many rows as the number. When a list could not be read whole,
the numbers SHALL stand for what the reader may read, and the page SHALL say so; no number SHALL stand there when neither list could be read.

#### Scenario: A count hands off

- **WHEN** the user presses "Something is wrong" on Home
- **THEN** the browser opens `/installed?state=wrong`, and the list has as many rows as Home said

#### Scenario: Instances may not be read

- **WHEN** the reader may list ModulePackages and no ModuleInstance
- **THEN** the numbers count the packages, and a lock says that the instances are not among them

### Requirement: Home tells the state of the Platform
Home SHALL show of the Platform its Controller state, its type, the versions of the controller and of Kubernetes, how many catalogs are in use, and how many claims are accepted, refused, waiting or blocked.
The last two SHALL link to `/catalogs` and `/providers`. Its conditions SHALL stand below, folded. What the reader may not read
SHALL be locked, never zero.

#### Scenario: The F1 capture

- **WHEN** a signed-in browser opens `/` on the F1 capture
- **THEN** the Platform is "Applied", has 2 catalogs in use, and its providers read "1 accepted, 1 refused"

#### Scenario: The Platform may not be read

- **WHEN** the reader may not read the Platform
- **THEN** its part is locked, and the apps are still told

#### Scenario: Claims may not be read

- **WHEN** the reader may read the Platform and list no TransformerRegistration
- **THEN** the line of the providers is locked, and no number of refused claims stands anywhere

#### Scenario: There is no Platform

- **WHEN** the cluster has no Platform
- **THEN** its part says so in words, without an error

### Requirement: Lately shows what the controller recorded
Below "Lately" Home SHALL list the eight apps with the newest recorded time: when the app was last applied, or since when its Controller
state is what it is, whichever is later. Each line SHALL have the circle and the word of that record, the app and the time, and lead to the app. An app without a recorded time
SHALL not be listed. Health SHALL not be told there, because nobody records when it changed.

#### Scenario: A run that failed after the last apply

- **WHEN** an app was applied an hour ago and its Controller state is Failed since five minutes
- **THEN** its line says "Failed, tries again" and five minutes

#### Scenario: An app that was just suspended

- **WHEN** `spec.suspend` is true and no condition says Suspended yet
- **THEN** its line says when it was last applied, and never the new state with the time of an older one

#### Scenario: Nothing is recorded

- **WHEN** no app has a recorded time
- **THEN** the page says that the controller recorded nothing so far

### Requirement: The events of the Platform stand on Home
Below "Lately" Home SHALL hold, folded, the events of the Platform and of each claim that may be read, newest first, in the form of the tab Events of
an app, with the field Resource. The field SHALL be the parameter `eresource`, and an address that has it SHALL open the events. A feed
that could not be read SHALL be named.

#### Scenario: An old link to one claim

- **WHEN** a browser opens `/?eresource=registration:default.refused-claim-fixture`
- **THEN** the events are open and hold only the ones of this claim

### Requirement: Old addresses of the Platform page lead on
`/` with `tab=providers`, or without `tab` and with `pq`, `pstatus` or `provides`, SHALL answer with `308` to `/providers`, and with `tab=catalogs`, or
with `cq`, `csource` or `claimed` alone, with `308` to `/catalogs`. The filters of the new page SHALL go along, and every other
parameter SHALL be left out. Any other `tab` SHALL show Home.

#### Scenario: Refused claims in an old link

- **WHEN** a browser opens `/?tab=providers&pstatus=refused&cq=opm`
- **THEN** it ends at `/providers?pstatus=refused`

#### Scenario: An old tab Catalogs

- **WHEN** a browser opens `/?tab=catalogs&csource=claim`
- **THEN** it ends at `/catalogs?csource=claim`

### Requirement: Home carries the number of faults in the side
The entry Home of the side SHALL show how many things are wrong, the same number as the heading of Home, on every page, and a screen reader
SHALL hear what the number means. It SHALL follow live. Without a fault, and when neither list could be read, no number SHALL stand there.

#### Scenario: An app breaks while another page is open

- **WHEN** an app breaks while the page of a catalog is open
- **THEN** the number beside Home goes up without a reload

### Requirement: Rows of Home stay where they are
While Home is open a live update SHALL change the text, states and numbers of its rows and keep their order. An app that breaks SHALL get a row behind the
ones that stand before it in the order of Installed, and one that is well again SHALL lose its row. The next load SHALL have the order of Installed again. What is folded open SHALL stay open.

#### Scenario: A second app breaks

- **WHEN** an app breaks while Home shows one fault
- **THEN** the heading says "2 things are wrong", and the first row stays where it was

### Requirement: Every filter field names its empty choice
The first option of every select of a filter form SHALL name the empty choice in words, such as "Any state", "All
namespaces" or "Either".

#### Scenario: The fields of Installed

- **WHEN** a signed-in browser opens `/installed` on the F1 capture
- **THEN** the first option of State is "Any state", and the one of Namespace is "All namespaces"

### Requirement: A list that may not be read has no count
In a filter form an option whose rows come from a list that the reader may not read, or that failed, SHALL carry no
count, never a zero. The field Namespace SHALL then stay one to type into, so that a reader who may list some
namespaces can name one.

#### Scenario: A reader of one namespace

- **WHEN** the reader may list ModuleInstances and ModulePackages only in `default` and opens `/installed`
- **THEN** both lists are locked, the field Namespace can be typed into, and no option has a count

#### Scenario: Packages may not be read

- **WHEN** the reader may list ModuleInstances and no ModulePackage and opens `/installed`
- **THEN** the option "Package" of Kind has no count, and no option of State has one

### Requirement: Only Installed remembers its filters
The browser SHALL remember the filters of Installed and of no other page. `tab` and `focus` SHALL never be stored and
SHALL not count as a filter in the address.

#### Scenario: Filters that an earlier portal remembered

- **WHEN** a browser that remembers `pstatus=refused` from an earlier version opens `/` or `/providers`
- **THEN** the page opens without a filter

### Requirement: An app that somebody changed has a group
An app whose condition `Drifted` is True SHALL be in the group "Changed by hand", with a pencil, after "On its way" and before
"Suspended", when no group before it fits. Home SHALL count it and Installed SHALL mark its row with the pencil and these words. With
the reason `DriftUndoGivenUp` the app SHALL be in "Something is wrong", and the word of its Controller state SHALL be "Undo failed".

#### Scenario: Somebody scaled an app

- **WHEN** podinfo is Applied and Healthy with `Drifted=True/DriftDetected`
- **THEN** Home counts 1 under "Changed by hand", this opens Installed with exactly podinfo, and its two states still read Applied and Healthy

#### Scenario: A broken app that was changed too

- **WHEN** such an app is Degraded
- **THEN** it is in "Something is wrong", and its row in Installed still has the pencil

#### Scenario: The controller gave up

- **WHEN** podinfo has `Drifted=True/DriftUndoGivenUp`
- **THEN** it is in "Something is wrong", Home has a row "A change by hand could not be put back", and the Overview begins with this part

#### Scenario: Nothing was changed

- **WHEN** `Drifted` is False, Unknown or not there
- **THEN** the app is in no group because of it

### Requirement: The Overview tells calmly what is no fault
Below what is wrong, and never in red, the Overview SHALL have a part for each of these: an object was changed by hand, what the
controller cannot find out about such changes (`WatchForbidden`, `DriftCheckForbidden`), the app is suspended, and a package waits for
another one. Each SHALL have a sentence, the message of the cluster and, where the portal knows it, what to do. An app that the CLI
manages SHALL have none of them.

#### Scenario: A change by hand

- **WHEN** podinfo has `Drifted=True/DriftDetected` with a message that names its Deployment
- **THEN** a calm part says "An object was changed by hand" with the message, and "Show the Deployment" opens its details

#### Scenario: A message that names no object of the app

- **WHEN** the message names no object of the inventory, or there is none because the portal runs in-cluster
- **THEN** the part has the sentence and what to do, and no such button

#### Scenario: A missing right

- **WHEN** podinfo has `Drifted=False/WatchForbidden`
- **THEN** a calm part says "Changes by hand are seen late", and the app stays in the group "All is well"

### Requirement: The Overview says who suspends an app
Where the app itself does not ask for it, its namespace suspends it. Then the Controller state SHALL read "Suspended by the
namespace", and the part SHALL say "The namespace <name> suspends this app" and name the annotation to take off. Where the app asks for it,
the part SHALL say "This app is suspended" and name `spec.suspend`. Where the message names both, the part SHALL name both. A message that
is not about the suspension SHALL be left out, because the controller has not looked since.

#### Scenario: The namespace suspends the app

- **WHEN** podinfo has `Ready=False/Suspended` and no `spec.suspend`
- **THEN** the head reads "Suspended by the namespace", and the part names `opmodel.dev/suspend` on the namespace `default`

#### Scenario: Both suspend it

- **WHEN** it has `spec.suspend: true` and the message names the annotation too
- **THEN** the part says that both have to go before the app goes on

#### Scenario: The app was just resumed

- **WHEN** `Ready=False/Suspended` is of an older generation than the instance, which has no `spec.suspend` any more
- **THEN** the head reads "Applying", and nothing says that the namespace suspends the app

### Requirement: A package that waits leads to the other one
For a package that waits with `DependenciesNotReady` or `DependencyNotHealthy`, the Controller state SHALL read "Waiting", and the part SHALL
say which package it waits for, with a button that opens it, when the message names one of its dependencies. Else the part SHALL say that
it waits for another package.

#### Scenario: It waits for a database

- **WHEN** `pkg/podinfo` depends on `database` and its message names `pkg/database`
- **THEN** the part says "It waits for the package database", "Open database" leads to `/packages/pkg/database`, and the package is in "On its way"

### Requirement: An app that is being deleted is no fault
For an app with the reason `DeletionInProgress` the Controller state SHALL read "Being deleted", and the app SHALL be in the group "On its way",
whatever its Health is, and also when it is suspended. The Overview SHALL tell nothing as wrong, and a calm part SHALL say that the app is being deleted, with the message of the
controller. A deletion that is blocked SHALL be told as wrong. Source: portal:D22:R7.

#### Scenario: Its Deployment is gone already

- **WHEN** podinfo is being deleted and its Deployment is not there any more
- **THEN** its page says "This app is being deleted", Home has no row for it, and it counts as on its way

### Requirement: What stays is marked with a pin
In the tree and in the details of an object, an object that has the keep mark SHALL have a pin with the word "stays". The details
SHALL also say that OPM never deletes it and name the annotation `opmodel.dev/keep`. A line that stands for several objects, and an object that the
reader may not read, SHALL NOT have it.

#### Scenario: A Service that stays

- **WHEN** the Service of podinfo has the mark
- **THEN** its line in the tree has the pin and "stays", its details have them too, and no other line has them

### Requirement: "Prunes" says whether the objects go too
"About" SHALL say "Prunes" with "yes" or "no" after the value of `effectivePrune`, what decided it (this package or instance, the namespace by its
name, the default of the controller, or any other word as written, marked as not known), and below it the message of the controller. Without
`effectivePrune` a package SHALL show `spec.prune` alone, and an instance SHALL have no such line. Source: portal:D2:R2.

#### Scenario: The namespace decided

- **WHEN** a package in `pkg` sets no `spec.prune` and its decision is `true` from `Namespace`
- **THEN** the line reads "yes", and below it "decided by the namespace pkg"

#### Scenario: The namespace overrules the package

- **WHEN** the package sets `spec.prune: true` and the decision is `false` from `Namespace`
- **THEN** the line reads "no", and below it "decided by the namespace pkg, this package says yes"

#### Scenario: The controller has not looked at a change yet

- **WHEN** the package sets `spec.prune: false` and its decision is still `true` from `Spec`
- **THEN** it reads "yes", and below it "decided by this package, which now says no"

#### Scenario: A wrong value of the annotation

- **WHEN** the decision has a message that names the value "ture"
- **THEN** the message stands below it as the controller wrote it, and not in-cluster

### Requirement: The details of an app say what "Prunes" means
The details of the app itself SHALL say what its value of "Prunes" means: with "yes", that the controller deletes its objects with the app and those that a
new version no longer has; with "no", that they stay. With "yes" they SHALL say that volumes stay unless `dataPolicy` is `Delete`, and that Namespaces and CRDs
always stay, and, only beside a decision of the controller, objects marked `opmodel.dev/keep` too. Source: portal:D2:R2.

#### Scenario: An app with a decision

- **WHEN** a browser opens the details of a package whose decision is `true`
- **THEN** they say that its objects are deleted with it, and name what stays, with `opmodel.dev/keep`

#### Scenario: An older controller

- **WHEN** the controller reported no decision for a package with `spec.prune: true`
- **THEN** the sentence does not name `opmodel.dev/keep`

### Requirement: The tab Versions shows what ran before
Where an instance records earlier versions, its page SHALL have the tab Versions: a table with the newest first, each with its number, the version of the
module, when it was applied, "Was healthy" or "Never seen healthy", and whether one can go back to it. The newest SHALL say "It runs now". One that was
restored SHALL name from which. The page SHALL say that it does not show the settings of a version, because they can hold passwords.

#### Scenario: Four versions

- **WHEN** podinfo records four versions
- **THEN** the tab says 4, and the table has four rows with 4 first and "It runs now" beside it

#### Scenario: No versions

- **WHEN** an instance records none, or a browser asks for `tab=versions` of a package
- **THEN** there is no such tab, and the address shows the Overview

### Requirement: The tab Versions says how to go back
For an earlier version the table SHALL say "Possible" for `Exact`, and else "Not possible" with why: files of the app set fields beside the settings, with
how many and their names where they are served; the module came from files; or the settings were too large to keep. Without `restore`, or with a word that the
portal does not know, it SHALL say "Not known". Below, the page SHALL show the command for the newest version that was healthy and that one can go back to.

#### Scenario: The command

- **WHEN** version 4 runs, 3 was never seen healthy, and 2 was healthy and is `Exact`
- **THEN** the page shows `opm instance rollback podinfo 2 -n default`

#### Scenario: No way back

- **WHEN** no earlier version is healthy and `Exact`
- **THEN** the page shows no command

### Requirement: The command passes over a version that was left
The command on the tab Versions SHALL pass over the version that runs, and a version that somebody went back from, also where it stands in the list more than
once: two entries are the same version where one was restored from the other, and the last time that it ran decides. Without another version there SHALL be
no command.

#### Scenario: Somebody went back from the newest one

- **WHEN** version 4 runs and was restored from 1, and 3 and 2 were healthy and are `Exact`
- **THEN** the command names 2, because somebody went back from 3

#### Scenario: Only the one that was left

- **WHEN** version 4 runs and was restored from 2, and there is only 3 besides
- **THEN** there is no command

### Requirement: Packages and the events of objects follow live
Installed, Home and the number in the side SHALL follow the packages as they follow the instances, each list only where the reader may read it. The tab
Events of an app and its count SHALL follow the events of the app and of every object below it.

#### Scenario: A package breaks

- **WHEN** Home is open and a package fails
- **THEN** it gets a row, and the groups and the number in the side follow, without a reload

#### Scenario: An event of a Pod

- **WHEN** the tab Events of podinfo is open and one of its Pods gets a new event
- **THEN** the event stands in the table without a reload, and the count follows

### Requirement: Text and signs can be told from their ground
Text SHALL have a contrast ratio of at least 4.5:1 against what it stands on, and the line of a field and the
lines of a circle at least 3:1, in the light and in the dark mode. A test SHALL compute the ratios from the colours of
the copied stylesheet. Where the system forces its own colours, a state SHALL still be told by its shape and its word.
Source: WCAG 2.2 AA, portal:D19.

#### Scenario: A colour that cannot be read

- **WHEN** a new copy of Loom's stylesheet brings a text colour below 4.5:1 on its ground
- **THEN** the UI's test suite fails and names the pair and the mode

### Requirement: An open family stands in a frame
The boxes of an open family of configuration SHALL stand inside one frame, apart from the other boxes.

#### Scenario: The roles of cert-manager

- **WHEN** a browser opens the Graph tab of `cert-manager/cert-manager` with its family RBAC open
- **THEN** one frame holds the objects of this family, and no other box

## MODIFIED Requirements

### Requirement: Pages do not animate in

No element SHALL animate when a page loads or a tab opens, whatever the user's motion preference.
Source: the owner's decision of 2026-10-11, portal:D19.

#### Scenario: A page loads

- **WHEN** `/installed` loads with motion allowed
- **THEN** no animation runs on any element inside `main`

#### Scenario: No entrance rule remains

- **WHEN** the stylesheet of the portal is checked
- **THEN** the line of a slow request is the only thing in it that is animated

### Requirement: A request open for a second shows a loading bar

Once any request that the page script's htmx sends has been open for 1 second, the page SHALL
show a 3 px line along its upper edge, still under `prefers-reduced-motion`. The line
SHALL end when no such request is open. A request that ends in an error, an abort or a timeout
SHALL end like a success, and a second end event of one request SHALL change nothing. The stream's
background refreshes SHALL not show the line.

#### Scenario: A request that ends in under a second

- **WHEN** a boosted navigation answers in 300 ms
- **THEN** no line appears

#### Scenario: Two requests overlap

- **WHEN** a request for the details and a boosted navigation are open and the first one ends first
- **THEN** the line stays until the navigation ends

#### Scenario: A request fails

- **WHEN** a request that has shown the line ends in a server error
- **THEN** the line is gone and the page shows its error

#### Scenario: A refresh from the stream

- **WHEN** a followed topic changes and the page re-renders its regions in the background for
  4 seconds
- **THEN** no line appears

### Requirement: The red family marks only failures

Red SHALL stand only for what is degraded, missing, failed, stuck or refused, for Warning events, and for a
lost stream. Reasons, versions, kinds and other decoration SHALL not use it. A condition SHALL be shown by its
`tone`, never by its status alone. Source: portal:D3:R1/R5/R6/R8, portal:D2:R3.

#### Scenario: Decoration is not red

- **WHEN** a page shows a reason, a version or a kind
- **THEN** it does not use red

#### Scenario: A condition is coloured by its tone

- **WHEN** a page shows a condition
- **THEN** its circle follows its `tone`, not its status alone

### Requirement: Escape steps back one thing per press

Escape SHALL step back one thing per press: an open menu, the details at the right, the full screen of the graph.
Source: portal:D4:R5.

#### Scenario: Escape steps back

- **WHEN** the user has the graph in full screen, the details of an object open and a menu open, and presses
  Escape three times
- **THEN** the first press closes the menu, the second the details, and the third leaves full screen

### Requirement: The theme is chosen per browser

The menu of the reader SHALL offer Light, Dark and System, which it calls "As the computer". System
SHALL follow the operating
system's preference; Light and Dark SHALL override it. The choice SHALL be kept in the browser's
`localStorage` and applied before first paint by a script served from `/static` and loaded
without `defer` in the page head, so a page never paints in the other theme first. With storage
unavailable or throwing, pages SHALL render in System. Source: portal:D14:R4/R5.

#### Scenario: Dark chosen on a light system

- **WHEN** a browser that chose Dark loads any page on a system set to light
- **THEN** the first paint is in the dark theme

#### Scenario: Storage blocked

- **WHEN** `localStorage` throws on access
- **THEN** every page renders, follows the system preference, and the theme menu still switches
  the theme for the open page

### Requirement: A lost stream shows a banner

When the page's stream is not open, the cluster does not answer the portal, the reader is signed out, or what the page shows was deleted, the page
SHALL show a red line above its content that stays in sight on a page that is scrolled, with the live mark's word, the time of the data on
screen, and a Reload link. The banner SHALL be neither a live region nor given a role. While the stream is healthy the page SHALL
record the time of every stream message, a heartbeat included, and at load.

#### Scenario: The stream drops

- **WHEN** the stream's connection drops 20 seconds after its last heartbeat at 10:42:07 UTC
- **THEN** the live mark reads "Reconnecting"
- **AND** the banner reads "Showing data read 20s ago. Reconnecting." with a Reload link

#### Scenario: The cluster does not answer the portal

- **WHEN** the stream is open, the cluster stops answering, and the server closes the topic of the apps
- **THEN** the page keeps what it shows, and the banner ends with "The cluster does not answer."
- **AND** once the page can be read again the banner goes, and its topics are followed again

#### Scenario: One read fails and the page can be read

- **WHEN** a topic closes because its read failed, and the page itself can be read
- **THEN** no banner shows, and the next heartbeat asks for the topic again

#### Scenario: The portal was started again

- **WHEN** the stream of an open page drops, and the read API answers the page with 401
- **THEN** the live mark reads "Signed out", and the banner begins with "Signed out." and ends with "Open the newest link that opm-portal serve printed."
- **AND** further attempts of the stream do not bring "Reconnecting" back

#### Scenario: The app of the page was deleted

- **WHEN** the page of an app is read again and answered with 404
- **THEN** the page keeps what it shows, and the banner reads "This app is not there any more. Showing data read" and the time
- **AND** the banner goes when the app is there again, or with the next page

#### Scenario: A page without data

- **WHEN** the reader is not signed in and opens a page
- **THEN** the page says how to sign in, opens no stream, and shows no banner

#### Scenario: A reader scrolled far down

- **WHEN** the reader has scrolled 3000 px down a page and the stream drops
- **THEN** the banner and its Reload link are inside the viewport, at the top

#### Scenario: The page makes no announcement of its own

- **WHEN** the banner appears
- **THEN** it has no `role` and no `aria-live`, and the only status text that changes is the
  live mark's

#### Scenario: No script

- **WHEN** a page is served and its script does not run
- **THEN** the banner stays hidden and the page renders as before

### Requirement: The live mark names the stream's state in words

The live mark SHALL say the state of the page's stream in capitalised words: "Live"
while the stream is open, "Not live" before it opens, "Reconnecting", "Offline", "Signed out",
"Topics refused", "The cluster does not answer", "Not there any more", and "Session expired, reload". It SHALL be the one status region of the page, for a
screen reader only: who sees the page learns of a lost stream from the red line above the content.
Source: portal:D19.

#### Scenario: A live page

- **WHEN** a page's stream is open
- **THEN** the live mark reads "Live", and nothing on the page is in sight for it

#### Scenario: The stream is lost

- **WHEN** the page's stream drops and the browser is offline
- **THEN** the live mark reads "Offline" and the page keeps what it last rendered

### Requirement: Filter selects keep the full contract and a URL value

On every filter form that offers contracts, a contract SHALL show by its last two path segments
with its version, with the full contract as its value. A value in the URL that is not among the
choices SHALL still apply and show as selected. Source: portal:D14:R1/R2, portal:D19.

#### Scenario: A value not among the choices

- **WHEN** a browser opens `/installed?namespace=team-z` on the F1 capture
- **THEN** the Namespace select shows `team-z` selected, and the list is empty

### Requirement: Filter forms show what they apply

On every filter form each field SHALL show its value, the heading of the list SHALL show the count, and "Clear" SHALL
show when a filter is active. A filter that has no field of its own SHALL show as a chip that reads "Label: value". Source: portal:D14:R1/R3.

#### Scenario: Chip, count and Clear all

- **WHEN** a signed-in browser opens `/installed?namespace=default` on the F1 capture
- **THEN** the field Namespace shows `default`, the head shows "3 of 7", and "Clear" is there

### Requirement: A filter's new count is announced once

On Home, Installed and the page of a catalog, when a filter change (a field, a
chip's remove link, "Clear" or "Clear all") has applied, the page SHALL announce the new count once, in the
words that the page shows for it, through the live mark's polite status region. A live refresh, a change of the
stream's state and a move to another page SHALL NOT announce it again. No other live region SHALL
be added. Source: portal:D14:R1, WCAG 2.2 success criterion 4.1.3.

#### Scenario: Typing announces the count

- **WHEN** a browser with script types `backup` into Installed's search field and the list applies
- **THEN** the status region holds the text "2 of 7" once, and focus stays in
  the search field

#### Scenario: A form with no count announces nothing

- **WHEN** a browser with script changes a filter of a form whose list shows no count, because what it lists could not be read
- **THEN** the status region holds no text, and no other number of the page is announced in its place

#### Scenario: Removing a chip announces the count

- **WHEN** a browser with script opens `/installed?health=Healthy` on the F1 capture and removes the
  chip "Health: Healthy"
- **THEN** the status region holds the text "7 in 5 namespaces" once

#### Scenario: Clear all announces the count

- **WHEN** a browser with script opens `/installed?namespace=default` on the F1 capture and
  follows "Clear"
- **THEN** the status region holds the text "7 in 5 namespaces" once

#### Scenario: A refresh does not announce

- **WHEN** a live refresh changes the rows or the count of an Installed list the user has not
  touched
- **THEN** the status region keeps the text it held before

#### Scenario: A change of the stream's state does not repeat the count

- **WHEN** the count "2 of 7" has been announced and the stream's state then changes to
  "Reconnecting"
- **THEN** the status region presents the new state only, and the count is not read again

#### Scenario: A move to another page forgets the count

- **WHEN** the count "2 of 7" has been announced on Installed and the user opens Home from the
  side
- **THEN** the hidden count is empty, and a later change of the stream's state does not present it

### Requirement: Installed counts every namespace the caller may list

When the caller may list ModuleInstances and ModulePackages in every namespace, Installed SHALL
apply its namespace filter to the full lists, so its total, its filter counts and its namespace
choices cover every namespace. Source: portal:D7:R2, portal:D14:R2/R7.

#### Scenario: The total under a namespace filter

- **WHEN** a signed-in browser opens `/installed?namespace=default` on the F1 capture
- **THEN** the list holds the three instances in `default` and says it shows 3 of 7

### Requirement: Each graph renders server-side as SVG
Each graph SHALL render server-side as SVG from the read API's laid-out graph document, with no edge
from an instance to a contract. Edges SHALL be drawn as orthogonal elbows through the document's
route points, without arrowheads. Graphs SHALL appear on instance and package pages; the Platform
page SHALL not draw one. The instance page SHALL not draw the module node; the module's path and
version stand in "About" on the Overview. Source: portal:D4:R1/R3/R5, portal:D3:R1, portal:D17,
portal:D19.

#### Scenario: Elbow edges

- **WHEN** any instance graph is rendered
- **THEN** every edge path is made of horizontal and vertical segments and carries no arrowhead

### Requirement: Graph nodes are named and reachable with the keyboard
Each box of a graph SHALL be a link with an accessible name and a title with its full label, and SHALL be
reachable with the keyboard from the top to the bottom, each component before what it holds. A name too long for its
box SHALL keep the part that tells boxes apart. A line that opens SHALL say whether it is open. Source: portal:D4:R1/R3/R5,
portal:D3:R1, portal:D17.

#### Scenario: Keyboard focus

- **WHEN** the user tabs into podinfo's graph
- **THEN** focus moves from the app to the component and its objects, and each announces its kind, name and
  health

### Requirement: A change on a followed topic re-renders the open page
A change on a followed topic SHALL re-render every region of the open page tab that shows it, and
the states at its head, from one fetch of the page, so the regions of one refresh come from the same
moment. A refresh SHALL keep the open page tab, the `focus` parameter, the selected node, the zoom
and what is open; a page tab not shown SHALL be rendered fresh when opened.

#### Scenario: An image break on the open page

- **WHEN** podinfo's image is changed to a tag that does not exist while its page is open on the
  Graph tab
- **THEN** without a reload the graph shows the new ReplicaSet and the Pod waiting on the image,
  Health reads Degraded and Controller still reads Applied, and the Graph tab stays open with its
  zoom
- **AND** opening the tab Overview then lists the new ReplicaSet and the waiting Pod

### Requirement: Tabs are underlined

Every tab strip SHALL be drawn as the tabs of Loom's stylesheet: no box around a tab, the current one marked
by a line below it and by the colour of its text. A tab SHALL be a link that works without script, and the current one SHALL
say so to a screen reader.

#### Scenario: A tab without script

- **WHEN** a browser with script off follows podinfo's tab Events
- **THEN** the page opens on that tab, drawn with the line below it

### Requirement: A region a tab opens has no visible heading

A region a tab opens SHALL not show a visible heading that repeats the name of the tab, and SHALL have that name for
assistive technology.

#### Scenario: A region named by its tab

- **WHEN** podinfo's tab Events is open
- **THEN** no visible heading repeats "Events" above the list, and the region's accessible name
  starts with "Events"

### Requirement: No tab makes the page scroll sideways at 360 px
At 360 px wide, no tab of an app or of a catalog, and neither Providers nor Catalogs, SHALL make the page scroll
sideways. Every table SHALL lay out each row as a card on the phone.

#### Scenario: Owner tabs at 360 px

- **WHEN** a browser 360 px wide opens the tabs of `backup-provider`, the two pages and the page of a catalog
- **THEN** the page does not scroll sideways on any of them, and each row of a table is a card

### Requirement: A node panel is re-rendered with its page

The details of an object SHALL be rendered again with the other regions of the page when a topic that the page follows
changes, from the same one fetch, without being announced again. A refresh SHALL not replace them while a
request into them is open, and SHALL keep the reader's focus, including focus on a link in the details.

#### Scenario: A selected node changes health

- **WHEN** the details of podinfo's Deployment are open and read Progressing, and the Deployment becomes Healthy
- **THEN** without a reload the page and the details both read Healthy, the details stay open and
  the address still carries `node`

#### Scenario: Focus on a panel link survives a refresh

- **WHEN** a keyboard user has focus on the details' YAML tab and a followed topic changes
- **THEN** after the refresh the focus is on the YAML tab of the new details

#### Scenario: A request into the panel is open

- **WHEN** a followed topic changes while a request for the details is open
- **THEN** the refresh leaves the details alone and those that the request returns are shown

#### Scenario: A locked node

- **WHEN** the reader may not read Services, the details of a Service are open, and a followed topic
  changes
- **THEN** the details still show it locked, with no YAML and no events

#### Scenario: The selected node is gone

- **WHEN** the object of the open details is deleted and a followed topic changes
- **THEN** the details say that it is not there any more

### Requirement: The banner and the stale note print their time like every other time

The time in the line of a lost stream SHALL have the form of the `time` partial: relative
text, the ISO time in `datetime` and the absolute time in UTC in `title`. It SHALL keep counting
like every other relative time.

#### Scenario: The time carries both forms

- **WHEN** the banner shows the last message of 10:42:07 UTC, 20 seconds old
- **THEN** its `time` carries `datetime="2026-10-11T10:42:07Z"` and the `title`
  "2026-10-11 10:42:07 UTC", and reads "20s ago"

#### Scenario: The banner keeps counting

- **WHEN** the banner shows "Showing data read 20s ago." and the stream stays down for 60 more
  seconds
- **THEN** the banner reads "Showing data read 1m ago."

### Requirement: Every fact on a page comes from a read API document
Every fact about the cluster that a page shows SHALL come from a read API document fetched through the read API's own
handler chain, in-process, with the caller's session, so a client holding the same identity can read
the same fact with the same filtering. What a catalog of OPM holds comes with the portal and is the same for
every reader. Source: portal:D2:R1.

#### Scenario: The UI reads through the API

- **WHEN** a signed-in browser requests `/instances/default/podinfo`
- **THEN** the page is built from the `Instance`, `Graph` and `EventList` documents the read API
  serves for that session

#### Scenario: A condition's meaning

- **WHEN** a page shows a condition with a reason the portal explains
- **THEN** the meaning and next step it shows are the `meaning` and `nextStep` of that condition
  in the read API's document

### Requirement: The UI imports only the read API types
Among this module's packages, `internal/ui` SHALL import only `api/v1alpha1` and `internal/catalogs`, which holds no
fact about a cluster and imports no package of the module, and a test SHALL fail
when a file of `internal/ui` imports any other package of the module. Source: portal:D2:R1.

#### Scenario: The import rule

- **WHEN** a file under `internal/ui` imports `internal/readmodel` or `internal/health`
- **THEN** the UI's test suite fails

### Requirement: In-cluster pages omit the controller's messages
Pages served over an `in-cluster` read API SHALL show no condition message (the conditions of a
registration included), reconcile message, history message, registration message or note of an event
the controller reported, because the read API does not serve them. Source: owner answer to portal:OQ8
(portal:D8:R5); its scope is the supervisor ruling recorded under portal:D8.

#### Scenario: The broken podinfo page in-cluster

- **WHEN** the instance page of the image-break sample is rendered over an in-cluster read API
- **THEN** it shows Controller and Health, each condition's reason, meaning and next
  step, and no message text the controller wrote

#### Scenario: Attempt dots and the Provider tab in-cluster

- **WHEN** backup-provider's page is rendered over an in-cluster read API
- **THEN** its recorded runs keep their outcomes, the conditions of its registration show type, status,
  reason and meaning, and no message text the controller wrote appears

### Requirement: Filter forms offer the values present

Each filter form SHALL draw its fields in the order of its page. A filter whose values are facts of the listed rows, as
the namespace, the contracts and the module on Installed, SHALL be a select of the values present in the rows that the
caller may read. Source: portal:D14:R1/R2, portal:D19.

#### Scenario: Namespace choices with counts

- **WHEN** a signed-in browser opens `/installed` on the F1 capture
- **THEN** the Namespace filter offers `cert-manager (1)`, `default (3)`, `pkg (1)` and
  `web (1)` after "All namespaces"

### Requirement: Filter counts cover only what the caller may list

In every filter form an option with a count SHALL count the rows before filtering. A select SHALL offer as choices, and
count, only values found in rows the caller may list, the Uses options included. Source: portal:D14:R7, portal:D7:R2.

#### Scenario: A reader who may list one namespace sees that namespace only

- **WHEN** the caller may list ModuleInstances and ModulePackages only in namespace `default` and
  opens `/installed?namespace=default` on the F1 capture
- **THEN** every option count, the Uses counts included, counts rows in `default` only, the Uses
  options hold no contract that only rows in `cert-manager` or `web` use (such as `crds`), and the
  namespace choices hold `default` only

### Requirement: Filter forms keep the URL as their source

In every filter form the URL query SHALL stay the filters' source of truth. Without script the Apply button SHALL show
and every filter SHALL work as a plain `GET`. Source: portal:D14:R1/R3.

#### Scenario: Without script

- **WHEN** a browser with script disabled submits Installed's filter form with search `backup`
- **THEN** the Apply button is visible and the page shows `/installed?q=backup`

### Requirement: Filter forms apply as the user types

On every page, with script, a search or text field of a `data-filters` form SHALL apply after a short pause in typing,
with the user's focus, caret and any text typed meanwhile kept, and that form's Apply button SHALL be hidden until it
takes keyboard focus. Source: portal:D14:R1/R2, portal:D19.

#### Scenario: A text field applies when the user tabs out of it

- **WHEN** a browser with script types `BackOff` into a text field that is not a search, in a
  `data-filters` form whose Apply button has a stable id, and presses Tab
- **THEN** focus is on that form's Apply button, the list applies, and focus is on the new Apply
  button after the swap, because the button has a stable id

#### Scenario: Typing applies the search

- **WHEN** a browser with script types `backup` into Installed's search field and stops typing
- **THEN** the page shows `/installed?q=backup` listing `default/backup-provider` and
  `default/backup-consumer`, with focus and caret still in the search field, and no Apply button
  is visible

### Requirement: List filters read the URL query

Installed, Providers, Catalogs, the contents and the users of a catalog, the events, and the tree of an app SHALL filter
from their URL query, server-side, so a filtered view is a plain link that works without script. Source:
portal:D14:R1/R2/R3, portal:D16:R2.

#### Scenario: Without script

- **WHEN** a browser with script disabled opens `/installed?kind=package`
- **THEN** the list holds only packages

### Requirement: A tab holds one stream across navigation

A tab SHALL hold one `EventSource` on the read API's stream across navigation, and each page SHALL
add the topics it needs and remove the ones it no longer needs through the topic-change request.

#### Scenario: Navigating keeps the stream

- **WHEN** the user moves from `/` to `/instances/default/podinfo`
- **THEN** the same stream adds `instance:default/podinfo` and `events:instance:default/podinfo`, and drops
  the topics of `/` that the new page does not follow

### Requirement: An expired session shows a banner with the time of the data
When the stream ends with an `expired` event, the page SHALL show a visible banner above the
content, in sight however far the reader has scrolled, that says the session expired, states the time of the data the page shows in the form of the
`time` partial (relative text, the ISO time in `datetime`, the absolute time in UTC in `title`), and
carries a Reload link that loads the page afresh. The banner SHALL be neither a live region nor
given a role: the live mark SHALL stay the one announcer.

#### Scenario: Reload after the session expired

- **WHEN** the user activates the banner's Reload link
- **THEN** the browser loads the current address as a new page, with a new stream

### Requirement: A tab count is never partial, adds no read and follows the page live

A tab whose list the caller may not read in full, or whose source is a problem, SHALL show no
count, never a partial one. Showing a count SHALL not add a read. A count SHALL update when the
page's regions refresh live, without reloading the page, and a count that has become unreadable
SHALL be removed by that refresh. A tab that can carry a count SHALL always draw its count element,
empty when it shows none, so the refresh can fill or empty it. Source: portal:D19:R4,
portal:D7:R2/R3.

#### Scenario: Registrations not all readable

- **WHEN** the caller may read an app but not the events of each object of it
- **THEN** its tab Events shows no count, and the tab itself says that events are left out

#### Scenario: Platform forbidden

- **WHEN** the caller may not read the Platform and opens the page of an app that holds a claim
- **THEN** the tab Provider shows no count

#### Scenario: A count follows the page live

- **WHEN** podinfo's page is open on its Graph tab and a new event about the instance arrives
- **THEN** the Events tab's count updates without a reload, and the tabs keep working as links

#### Scenario: A count goes when its source becomes a problem

- **WHEN** podinfo's page shows an Events count and a live refresh finds the events unreadable
- **THEN** the Events tab shows no count, and a later refresh that finds the events readable shows
  the count again

### Requirement: A remembered view opens with its stored filters
When the URL carries none of a remembered view's filter parameters and the browser holds valid
filters for that view, the view SHALL open with them and the URL SHALL show them, without painting
the unfiltered view first, on a full load and on a boosted navigation alike; no other request SHALL
be rewritten. Source: portal:D14:R1/R2/R3, portal:D16:R2.

#### Scenario: Remembered filters restored

- **WHEN** a browser that remembered `namespace=default` for Installed follows the Installed
  link in the side
- **THEN** the page shows `/installed?namespace=default` and was never painted unfiltered

### Requirement: The details panel shows a node's kind, state and object facts
The panel SHALL show the node's kind and name, each state as a circle with its word, its health message, marked as a
fault when it is one, and its facts: for a Deployment, StatefulSet, DaemonSet, ReplicaSet, Pod or Service, the
replica, image, strategy, node, restart, start, type and port facts its object document carries.
Source: portal:D8:R2, portal:D9:R3/R6, portal:D10, portal:D14:R7, portal:D7, portal:D11:R7.

#### Scenario: Object facts in the panel

- **WHEN** the panel opens on podinfo's Deployment
- **THEN** it shows the desired replicas and the container image from the Deployment object, and
  no environment variable

### Requirement: Events filter by resource
Events SHALL filter by resource (grouped by kind, with "All of them" and the item itself as
choices, and otherwise only objects that have events in the feed), each choice with its count. On a
feed that left objects out, the tab SHALL say so above the list, and its counts SHALL cover only what could be read. Source:
portal:D8:R2, portal:D9:R3/R6, portal:D10, portal:D14:R7, portal:D7, portal:D11:R7.

#### Scenario: Only objects with events are offered

- **WHEN** a browser opens podinfo's Events tab and one reached object has no event in the feed
- **THEN** the Resource filter does not offer that object

### Requirement: The Events tab says when events could not be read
When some reached objects' events could not be read, the Events tab SHALL say that they are left
out, never show their absence as no events. Source: portal:D4:R3, portal:D9:R2/R3/R5/R6, portal:D10,
portal:D16:R1.

#### Scenario: Events of one namespace not readable

- **WHEN** the caller may list events in the instance's namespace but not in `default`, where the
  events about the instance's cluster-scoped objects live, and opens its Events tab
- **THEN** the tab lists the events it could read and says that some objects' events could not
  be read and are left out

#### Scenario: Events of a caller who cannot list the Pods

- **WHEN** a caller who may get the instance and list events in `default` but may not list Pods
  opens `/instances/default/podinfo?tab=events` on the F1 capture
- **THEN** no ReplicaSet, Pod or Job is offered in the Resource choice or listed in the table, the
  Events tab carries no count, the line above the list says that events are left out, and no
  count in the filters includes an event about one of them

### Requirement: The controller version and owner are worded as controller
The read API's `controllerVersion` SHALL be labelled "Controller", and its owner values
`controller` and `cli` SHALL read `opm-controller` and `opm-cli`, as the field manager in a manifest. Any other owner value SHALL be shown as the read API
serves it, marked as unknown, and SHALL NOT read as the controller or the CLI. Source: portal:D17:R2.

#### Scenario: The owner column

- **WHEN** the page of an instance shows one whose owner is `controller` in the read API
- **THEN** "Managed by" reads `opm-controller`

#### Scenario: An owner value the portal does not know

- **WHEN** the page of an instance shows one whose owner in the read API is neither `controller` nor `cli`
- **THEN** "Managed by" shows that value marked "(not known)", and does not name the controller

### Requirement: Anything the API reports as unreadable renders locked
Every object, row, node, list, card or section the read API reports as forbidden, not readable or
withheld SHALL render locked: a distinct locked style, a lock mark and text saying the user may not
read it or the portal cannot, showing only what the API document carries, with no link to a detail
it cannot open. Source: portal:D5:R7, portal:D7:R3.

#### Scenario: A forbidden kind inside an instance

- **WHEN** the caller may not read Services and opens `/instances/default/podinfo`
- **THEN** podinfo's Service renders locked in the tree and in the graph, and the Deployment renders
  normally

## REMOVED Requirements

### Requirement: Installed lists instances and packages together

**Reason**: Installed is rebuilt. The states have circles and words, and what is wrong stands first.
**Migration**: "Installed is one table with what is wrong first", "An Installed row names a claim".

### Requirement: An Installed row shows a provider badge with a tooltip

**Reason**: The standing stands in words on the row, so it needs no tooltip.
**Migration**: "An Installed row names a claim".

### Requirement: Installed offers its filters as removable chips

**Reason**: Each filter has a field that shows its value. Only a filter without a field needs a chip.
**Migration**: "Installed filters by one state", "Filters of old links still apply".

### Requirement: Every page carries a sticky header

**Reason**: The side takes its place.
**Migration**: "Every page has a side, and a bar on the phone", "The menu of the cluster names what is
read", "The menu of the reader says what the portal may do".

### Requirement: The header names the cluster and its entry name

**Reason**: The menu of the cluster shows both names.
**Migration**: "The menu of the cluster names what is read".

### Requirement: A version the document does not carry reads unknown

**Reason**: The version stands in the menu of the cluster and reads "Not known" there.
**Migration**: "The menu of the cluster names what is read".

### Requirement: The header survives a failed Cluster document

**Reason**: The side takes the place of the header.
**Migration**: "The menu of the cluster names what is read".

### Requirement: The header slims on scroll

**Reason**: There is no header.
**Migration**: None.

### Requirement: The sticky header never covers a focused element

**Reason**: Nothing at the top covers a page any more, except the line of a lost stream, and Loom's
stylesheet keeps what is focused above the bar at the lower edge.
**Migration**: None.

### Requirement: The identity card names the kind, the name and the module or source

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The page of an app opens on an overview", "The Overview tells about the app", "The Overview tells the history".

### Requirement: The identity card carries the namespace, owner and applier

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The Overview tells about the app", "The Overview tells the history".

### Requirement: The identity card takes one column on a narrow screen

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The Overview tells about the app", "The Overview tells the history".

### Requirement: The page shows an Applied card, a Health card and a Provider card

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The page of an app opens on an overview".

### Requirement: Each card is a state block

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "A state is a circle with a word".

### Requirement: The Applied card shows the applied state as its word

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The page of an app opens on an overview".

### Requirement: The Applied card composes its summary from recorded facts

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The Overview tells about the app", "The Overview tells the history".

### Requirement: The Applied card shows the reason's meaning and message

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "What is wrong is told in a sentence".

### Requirement: The Applied card marks a Reconciling condition

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "Controller and Health have one word for each state".

### Requirement: The Applied card counts Warning events by reason

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: The events are in their tab.

### Requirement: The Applied card draws one dot per history entry

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The Overview tells about the app", "The Overview tells the history".

### Requirement: The Applied card offers the history

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The Overview tells about the app", "The Overview tells the history".

### Requirement: The Health card shows the health state as its word

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The page of an app opens on an overview".

### Requirement: The Health card marks a partial or stale health

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The page of an app opens on an overview".

### Requirement: The Health card counts objects by health reason

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "What is wrong is told in a sentence", "The Overview shows what an app is made of".

### Requirement: The Provider card shows each held registration's standing

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "The page of an app opens on an overview".

### Requirement: The Provider card summary is not a verdict the portal composed

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "What is wrong is told in a sentence".

### Requirement: The Provider card has a fixed sentence when the controller said nothing

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "What is wrong is told in a sentence".

### Requirement: The Provider card reads Unknown for a standing it does not know

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: "An Installed row names a claim".

### Requirement: A non-success provider reason links to the Provider tab

**Reason**: The cards of the page of an app are gone. The head, the sentence, "About" and "History" take
their place.
**Migration**: The tab Provider stands beside the Overview.

### Requirement: Selecting a graph node fills the details panel

**Reason**: The graph is drawn by level: a press on a box opens the details at the right, as in the tree.
**Migration**: None.

### Requirement: Configuration groups open one at a time inside a frame

**Reason**: The graph is drawn by level: several lines can be open at once.
**Migration**: None.

### Requirement: The graph toolbar groups and counts configuration

**Reason**: The graph is drawn by level: "Open all" and "Fold all" stand above the graph, and a small app is open completely.
**Migration**: None.

### Requirement: The graph explains its marks

**Reason**: The graph is drawn by level: a key says what the borders mean, and every circle has its word.
**Migration**: None.

### Requirement: An empty inventory shows a placeholder

**Reason**: The graph is drawn by level: a sentence below the graph says that nothing is applied yet.
**Migration**: None.

### Requirement: Registration and source nodes show their own state

**Reason**: The graph is drawn by level: "The graph says the state of a claim and of a source" replaces it.
**Migration**: None.

### Requirement: A source node is toned and labelled by the source's state

**Reason**: The graph is drawn by level: "The graph says the state of a claim and of a source" replaces it.
**Migration**: None.

### Requirement: The resting node is marked apart and a selection returns to it

**Reason**: The graph is drawn by level: the details open only when something is pressed.
**Migration**: None.

### Requirement: A node's fill, outline and mark carry its state

**Reason**: The graph is drawn by level: the circle carries the state, and the states of the app stand at the head of the page.
**Migration**: None.

### Requirement: A graph node shows three lines

**Reason**: The graph is drawn by level: a box has a circle and two lines.
**Migration**: None.

### Requirement: A graph can be selected, fitted, panned and zoomed

**Reason**: The graph is drawn by level: "The graph zooms, fits and fills the window" replaces it.
**Migration**: None.

### Requirement: A graph shows a card beside a node

**Reason**: The graph is drawn by level: the details at the right hold what the card held.
**Migration**: None.

### Requirement: Activating a graph node selects it and dims nothing

**Reason**: The graph is drawn by level: "A press on a box opens its details" replaces it.
**Migration**: None.

### Requirement: A focus parameter spotlights a node and its chain

**Reason**: The graph is drawn by level: "The details lead to the graph" replaces it.
**Migration**: None.

### Requirement: Clear selection removes the selection and the spotlight

**Reason**: The graph is drawn by level: closing the details ends the selection, and "Show everything" the spotlight.
**Migration**: None.

### Requirement: A graph opens in full screen

**Reason**: The graph is drawn by level: "The graph zooms, fits and fills the window" replaces it.
**Migration**: None.

### Requirement: A graph zooms, fits and pans

**Reason**: The graph is drawn by level: "The graph zooms, fits and fills the window" replaces it.
**Migration**: None.

### Requirement: A group node expands in place

**Reason**: The graph is drawn by level: "A line opens and folds in place" replaces it.
**Migration**: None.

### Requirement: The instance page shows its graph, resources and conditions

**Reason**: The tree of the Overview and the details at the right take the place of the tab Resources and its panel.
**Migration**: "The Overview shows what an app is made of", "The tree folds and locks as the graph does", "The details show one object".

### Requirement: The package page shows the same for a ModulePackage

**Reason**: The tree of the Overview and the details at the right take the place of the tab Resources and its panel.
**Migration**: "The Overview shows what an app is made of", "The tree folds and locks as the graph does", "The details show one object".

### Requirement: The Resources tab folds configuration components and idle ReplicaSets

**Reason**: The tree of the Overview and the details at the right take the place of the tab Resources and its panel.
**Migration**: "The Overview shows what an app is made of", "The tree folds and locks as the graph does", "The details show one object".

### Requirement: Resources is a table of inventory objects and runtime children

**Reason**: The tree of the Overview and the details at the right take the place of the tab Resources and its panel.
**Migration**: "The Overview shows what an app is made of", "The tree folds and locks as the graph does", "The details show one object".

### Requirement: Resources rows are marked and link to the graph

**Reason**: The tree of the Overview and the details at the right take the place of the tab Resources and its panel.
**Migration**: "The Overview shows what an app is made of", "The tree folds and locks as the graph does", "The details show one object".

### Requirement: A package's Resources start with its source

**Reason**: The tree of the Overview and the details at the right take the place of the tab Resources and its panel.
**Migration**: "The Overview shows what an app is made of", "The tree folds and locks as the graph does", "The details show one object".

### Requirement: Resources folds configuration and filters by reason

**Reason**: The tree of the Overview and the details at the right take the place of the tab Resources and its panel.
**Migration**: "The tree is filtered by a reason".

### Requirement: The instance page shows its history, contracts and events

**Reason**: The parts stand on the Overview and in tabs.
**Migration**: "The Overview tells about the app", "The Overview tells the history", "The tab Events is a table".

### Requirement: The details panel rests on the node that needs attention

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: The details panel rests on the node the graph rests on

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: Clear selection returns the details panel to the resting node

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: The panel request keeps its own swap selection, and a locked node fills it

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: The details panel of the item's own node shows identity facts

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: The details panel shows an instance's inventory and its revision

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: A slow panel request marks the details panel busy

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: The details panel keeps its links

**Reason**: The details of an object open only when somebody asks for them, and nothing is shown at rest.
**Migration**: "The details of an object open at the right", "The details show one object".

### Requirement: A YAML or Events view says when it is old

**Reason**: The details are live, also their events and their YAML, so no note is needed.
**Migration**: "A node panel is re-rendered with its page".

### Requirement: YAML opens on the selected object and shows no Secret

**Reason**: YAML is a tab of the details of each object.
**Migration**: "The details show one object", "The tabs of an app are in order".

### Requirement: Instance and package pages offer their tabs in order

**Reason**: The tabs are others, and in another order.
**Migration**: "The tabs of an app are in order".

### Requirement: Tabs carry their counts

**Reason**: Only Events keeps a count.
**Migration**: "The tab Events carries a count".

### Requirement: Events filter by type and reason

**Reason**: The tab is one table in the new form.
**Migration**: "The tab Events is a table".

### Requirement: Events are a table with the regarded resource

**Reason**: The tab is one table in the new form.
**Migration**: "The tab Events is a table".

### Requirement: The Logs tab picks a Pod and container

**Reason**: The tab shows one log in the new form.
**Migration**: "The tab Logs shows one container".

### Requirement: A holder of a registration shows a Provider pill, card and tab

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The provider standing is the registration's own

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: A disagreeing providerRef is shown beside the holder

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The Provider tab opens with a sentence about the provider

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The Provider tab shows each registration's standing once

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The Provider tab shows a grid of facts

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The Contracts fact counts what is provided and in use

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The Provider tab tabulates what the registration provides

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: A claim not yet active says that nothing is provided yet

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: A claim whose removal is blocked says so

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: A claim of unknown standing says it is not known

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The Provider tab renders locked what the Platform document holds

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "The page of an app opens on an overview", "The tab Provider tells what the app brings".

### Requirement: The Provider tab shows the registration's conditions

**Reason**: The conditions of a claim stand with those of the app.
**Migration**: "The tab Conditions shows what the controller wrote".

### Requirement: Provider tab rows are cards below 760 px

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "No tab makes the page scroll sideways at 360 px".

### Requirement: Each contract lists its first three users

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "'Used by' is a list like Installed", "'Used by' says who cannot stand in it".

### Requirement: A contract nobody uses says so

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "'Used by' is a list like Installed", "'Used by' says who cannot stand in it".

### Requirement: An incomplete list of users says it may be incomplete

**Reason**: The tab Provider is rebuilt: what the claim brings, the claim, and who uses it.
**Migration**: "'Used by' is a list like Installed", "'Used by' says who cannot stand in it".

### Requirement: The Catalog page shows any catalog the Platform knows

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: The Catalog page shows the catalog's origin and source

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: The Catalog page shows the catalog's enablement

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: The Catalog page shows whether the catalog is resolved

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: An unresolved catalog shows the time since it was refused

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: Each refusal reason links to the filtered Events tab

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: The Catalog page lists the registrations that claim it

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: The Catalog page tabulates the events of the Platform and its claimants

**Reason**: The page of a catalog is rebuilt, and shows what the catalog holds.
**Migration**: "The page of a catalog shows what it holds", "The page of a catalog tells about the catalog".

### Requirement: The Catalog page says what is not recorded

**Reason**: The contents of the catalogs of OPM come with the portal.
**Migration**: "The page of a catalog shows what it holds", "A catalog that the portal does not know says so".

### Requirement: The Platform page opens on an identity card

**Reason**: Home takes its place.
**Migration**: "Home is the first page" and "Home tells the state of the Platform".

### Requirement: The status block shows the applied state of Ready

**Reason**: Home takes its place.
**Migration**: "Home tells the state of the Platform".

### Requirement: The status block counts refusals and removal blocks by reason

**Reason**: Home names each refused claim.
**Migration**: "Home names everything that is wrong" and "Home tells the state of the Platform".

### Requirement: The Installed card counts by health and applied state

**Reason**: The apps are counted once, in groups.
**Migration**: "Home counts the apps in groups".

### Requirement: The Installed card counts providers

**Reason**: The claims are counted with the Platform.
**Migration**: "Home tells the state of the Platform".

### Requirement: The Providers tab shows each registration's standing

**Reason**: Providers is a page of its own.
**Migration**: "Providers is a page of its own".

### Requirement: A removal-blocked registration is not shown as refused

**Reason**: Providers is a page of its own, with one word for each standing.
**Migration**: "The tab Provider tells what the app brings" and "Providers is a page of its own".

### Requirement: The Catalogs tab shows each catalog's source and claimants

**Reason**: Catalogs is a page of its own.
**Migration**: "Catalogs is a page of its own".

### Requirement: The Platform events merge the Platform's and its registrations' events

**Reason**: They stand on Home.
**Migration**: "The events of the Platform stand on Home".

### Requirement: The Platform page says what the caller could not read

**Reason**: Home says it in each of its parts.
**Migration**: "Home counts the apps in groups" and "Home tells the state of the Platform".

### Requirement: Filter selects name their empty choice

**Reason**: Its scenario was about a tab that is gone.
**Migration**: "Every filter field names its empty choice".

### Requirement: A list the caller may not read gives no count

**Reason**: Its scenarios were about tabs that are gone.
**Migration**: "A list that may not be read has no count".

### Requirement: Only the list views remember their filters

**Reason**: Providers and Catalogs remember none.
**Migration**: "Only Installed remembers its filters".

### Requirement: Summary rows share their width

**Reason**: No page has summary cards any more.
**Migration**: The pages of this change.

### Requirement: Summary cards share one state block

**Reason**: A state is a circle with a word.
**Migration**: "A state is a circle with a word".

### Requirement: A state block carries its notes, reasons and links

**Reason**: A state is a circle with a word.
**Migration**: "What is wrong is told in a sentence".

### Requirement: A state block never reads a missing source as a state

**Reason**: A state is a circle with a word.
**Migration**: "A state is a circle with a word".

### Requirement: The identity card says which prune value counts

**Reason**: The cards of the page of an app are gone. "About" and the details of the app say the same.
**Migration**: The requirement that "Prunes" says whether the objects go too.

### Requirement: Without a decision a package shows its own setting and an instance shows none

**Reason**: The cards of the page of an app are gone. "About" and the details of the app say the same.
**Migration**: The requirement that "Prunes" says whether the objects go too.

### Requirement: The prune line names what the object says when that differs

**Reason**: The cards of the page of an app are gone. "About" and the details of the app say the same.
**Migration**: The requirement that "Prunes" says whether the objects go too.

### Requirement: The page shows the message about a value that is not allowed

**Reason**: The cards of the page of an app are gone. "About" and the details of the app say the same.
**Migration**: The requirement that "Prunes" says whether the objects go too.

### Requirement: The word Prune is explained

**Reason**: The cards of the page of an app are gone. "About" and the details of the app say the same.
**Migration**: The requirement that the details of an app say what "Prunes" means.

### Requirement: The explanation of Prune names the keep annotation only beside a decision

**Reason**: The cards of the page of an app are gone. "About" and the details of the app say the same.
**Migration**: The requirement that the details of an app say what "Prunes" means.

### Requirement: The Applied card shows the notes of the applied state

**Reason**: The cards of the page of an app are gone. A calm part of the Overview tells each note.
**Migration**: "The Overview tells calmly what is no fault".

### Requirement: Applied and health are two badges, never one

**Reason**: A state is a circle and a word now. The two are still never one.
**Migration**: "A state is a circle with a word", "Controller and Health have one word for each state".

### Requirement: A badge stands where visible text names its axis

**Reason**: There are no badges. Each state has its name before it or above it.
**Migration**: "A state is a circle with a word", "Controller and Health have one word for each state".

### Requirement: The applied badge reads the controller's state words

**Reason**: The states have words of their own, the same on every page.
**Migration**: "Controller and Health have one word for each state".

### Requirement: A partial or stale health is marked apart

**Reason**: The words "partial" and "not live" stand beside the state, without a hatch.
**Migration**: "A state is a circle with a word", "Controller and Health have one word for each state".

### Requirement: Muted text meets WCAG 2.2 AA contrast in both themes

**Reason**: The colours are Loom's.
**Migration**: "Text and signs can be told from their ground".

### Requirement: Text inputs and selects have a boundary of at least 3:1

**Reason**: The fields are Loom's.
**Migration**: "Text and signs can be told from their ground".

### Requirement: Tone ink and link colours meet the same contrast floor

**Reason**: There are no tones with an ink and a tint.
**Migration**: "Text and signs can be told from their ground".

### Requirement: Pages share one flat look

**Reason**: The look is Loom's.
**Migration**: "The look is Loom's design system, unchanged".

### Requirement: Pages share one type scale and link colour

**Reason**: The letters and their sizes are Loom's.
**Migration**: "The look is Loom's design system, unchanged".

### Requirement: Every colour is a token in both themes

**Reason**: The colours are the variables of Loom's stylesheet.
**Migration**: "The look is Loom's design system, unchanged".

### Requirement: An info tip can be dismissed, hovered and opened by tap

**Reason**: What stood in a tip stands on the page in words, so there are no tips.
**Migration**: None.

### Requirement: Badges, the state block and the info tip keep a border in forced-colours mode

**Reason**: There are no badges, state blocks or tips.
**Migration**: "Text and signs can be told from their ground".

### Requirement: An open configuration group is drawn inside a dotted frame

**Reason**: The line of the family itself folds it, so the frame needs no header and no control.
**Migration**: "An open family stands in a frame", "A line opens and folds in place".

### Requirement: The status block names why Ready is not True

**Reason**: Home takes its place.
**Migration**: "Home names everything that is wrong", "Home tells the state of the Platform".

### Requirement: Unfulfilled provider contracts show as information

**Reason**: The page Catalogs takes its place.
**Migration**: "Catalogs names what no provider brings".
