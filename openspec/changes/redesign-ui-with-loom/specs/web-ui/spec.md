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
(Platform, Installed) with the open one marked, and a menu for the reader. Up to 820 px the side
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
"Failed, tries again", Failed, "By the CLI" or "Not known". The state of the objects SHALL be named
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
where something is wrong SHALL stand first, then what is not known, on its way, suspended and well,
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

### Requirement: Every app is in one group
Every app SHALL be in the first of these groups that fits. Something is wrong: Controller is Failed or
Stuck, Health is Degraded or Missing, or a claim is refused. Not known: one of the two states or a
claim is not known, or an object that counts for Health or a claim could not be read. On its way:
Applying, Progressing, or a claim that waits. Suspended: the app is suspended. All is well:
everything else.

#### Scenario: A suspended app that is healthy

- **WHEN** an instance is suspended and Healthy
- **THEN** it is in the group Suspended

#### Scenario: A suspended app that is broken

- **WHEN** an instance is suspended and Degraded
- **THEN** it is in the group "Something is wrong"

#### Scenario: An app of the CLI whose health is not known

- **WHEN** an instance is owned by the CLI and its health is Unknown
- **THEN** it is in the group "Not known"

#### Scenario: An object that the reader may not read

- **WHEN** the objects of an app that the reader may read are Healthy, and it may not read another one
- **THEN** the app is in the group "Not known", and the circle of its Health is dashed

### Requirement: Installed filters by one state
Installed SHALL offer a search, Namespace, State and Kind, and behind "More" Uses, "Managed by" and
Module. State SHALL offer the five groups and then the words of both states that occur, each with the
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
what to do where the portal knows that.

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
message, the newest first. A time SHALL stand only where the cluster recorded one.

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

## MODIFIED Requirements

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

When the page's stream is not open (reconnecting, offline, topics refused, or a signed-out
answer), the page SHALL show a red line above its content that stays in sight, so that a reader
scrolled down the page still sees it, with the live mark's word, the time of the data on screen, and
a Reload link. The banner SHALL be neither a live region nor given a role. While the stream is healthy the
page SHALL record the time of every stream message, a heartbeat included, and at load.

#### Scenario: The stream drops

- **WHEN** the stream's connection drops 20 seconds after its last heartbeat at 10:42:07 UTC
- **THEN** the live mark reads "Reconnecting"
- **AND** the banner reads "Showing data read 20s ago. Reconnecting." with a Reload link

#### Scenario: A reader scrolled far down

- **WHEN** the reader has scrolled 3000 px down a Resources page and the stream drops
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
"Topics refused", and "Session expired, reload". It SHALL be the one status region of the page, for a
screen reader only: who sees the page learns of a lost stream from the red line above the content.
Source: portal:D19.

#### Scenario: A live page

- **WHEN** a page's stream is open
- **THEN** the live mark reads "Live", and nothing on the page is in sight for it

#### Scenario: The stream is lost

- **WHEN** the page's stream drops and the browser is offline
- **THEN** the live mark reads "Offline" and the page keeps what it last rendered

### Requirement: Filter selects keep the full contract and a URL value

On the filter forms of the Installed list, the Platform's Providers and Catalogs tabs and recent
events, and the Catalog page's Events tab, a contract SHALL show by its last two path segments
with its version, with the full contract as its value. A value in the URL that is not among the
choices SHALL still apply and show as selected. Source: portal:D14:R1/R2, portal:D19.

#### Scenario: A value not among the choices

- **WHEN** a browser opens `/installed?namespace=team-z` on the F1 capture
- **THEN** the Namespace select shows `team-z` selected, and the list is empty

### Requirement: Filter forms show what they apply

On the filter forms of the Platform's Providers and Catalogs tabs and recent events, and the Catalog
page's Events tab, each active filter's chip SHALL read "Label: value". The form SHALL always show how
many rows it shows of how many, and "Clear all" when a filter is active. On Installed each field SHALL
show its value, the head SHALL show the count, and "Clear" SHALL show when a filter is active. Source: portal:D14:R1/R3.

#### Scenario: Chip, count and Clear all

- **WHEN** a signed-in browser opens `/installed?namespace=default` on the F1 capture
- **THEN** the field Namespace shows `default`, the head shows "3 of 7", and "Clear" is there

### Requirement: A filter's new count is announced once

On the Platform page, the Installed list and the Catalog page, when a filter change (a field, a
chip's remove link, "Clear" or "Clear all") has applied, the page SHALL announce the new count once, in the
words that the page shows for it, through the live mark's polite status region. A live refresh, a change of the
stream's state and a move to another page SHALL NOT announce it again. No other live region SHALL
be added. Source: portal:D14:R1, WCAG 2.2 success criterion 4.1.3.

#### Scenario: Typing announces the count

- **WHEN** a browser with script types `backup` into Installed's search field and the list applies
- **THEN** the status region holds the text "2 of 7" once, and focus stays in
  the search field

#### Scenario: A form with no count announces nothing

- **WHEN** a browser with script searches the Platform's Providers tab and the response leaves the
  Providers form without a count
- **THEN** the status region holds no text: the count announced is the one inside the
  form that made the request, and the Recent events count is not announced in its place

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

- **WHEN** the count "2 of 7" has been announced on Installed and the user opens the
  Platform page from the main navigation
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
- **AND** opening the Resources tab then lists the new ReplicaSet and the waiting Pod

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
