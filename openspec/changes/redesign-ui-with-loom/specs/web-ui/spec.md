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
could not be read, SHALL read "Not known". In a Pod it SHALL read "in cluster". A long name SHALL be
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
claim is not known, or the reader may not read the claim. On its way: Applying, Progressing, or a
claim that waits. Suspended: the app is suspended. All is well: everything else.

#### Scenario: A suspended app that is healthy

- **WHEN** an instance is suspended and Healthy
- **THEN** it is in the group Suspended

#### Scenario: A suspended app that is broken

- **WHEN** an instance is suspended and Degraded
- **THEN** it is in the group "Something is wrong"

#### Scenario: An app of the CLI whose health is not known

- **WHEN** an instance is owned by the CLI and its health is Unknown
- **THEN** it is in the group "Not known"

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
- **THEN** the head says "6 in 4 namespaces"

#### Scenario: With a filter

- **WHEN** it opens `/installed?namespace=default`
- **THEN** the head says "3 of 6"

### Requirement: A live refresh keeps the order of Installed
A live refresh of Installed SHALL change circles, words and counts in place and SHALL keep the rows in
the order that they had. An app that is new SHALL come in, and one that is gone SHALL go. The next
time the page is loaded, what is wrong SHALL stand first again.

#### Scenario: An app breaks while the list is open

- **WHEN** the last row of the open list becomes Degraded
- **THEN** its circle and its word change without a reload, and it stays the last row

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
