## ADDED Requirements

### Requirement: A graph by level is built when it is asked for
With the option `components`, an instance or package graph SHALL have one column for each level, in this
order: ModuleInstance or ModulePackage, Component, Object, the kinds between an object and its Pods (such as
"ReplicaSet", "Job" or "ReplicaSet, Job"), and Pod. All five SHALL always be there. It SHALL hold no module
node. Without the option the graph SHALL be as it was before.

#### Scenario: podinfo by level

- **WHEN** the graph of `default/podinfo` is built from the F1 capture with `components=fold`
- **THEN** its columns are ModuleInstance, Component, Object, ReplicaSet and Pod, and its two Pods stand in
  the last one

#### Scenario: A StatefulSet

- **WHEN** an app has a StatefulSet with Pods
- **THEN** the Pods stand in the column Pod, and the column before it holds none of its boxes

#### Scenario: Not asked for

- **WHEN** the same graph is built without `components`
- **THEN** it is byte-identical to the graph of before this change, except that what crashes again and again says `flapping`

### Requirement: The source and the dependencies stand first in the column Component
In a graph by level, the source of a package SHALL be the first box of the column Component, and the packages it
depends on SHALL follow. The components SHALL come after them, and the lines of configuration last.

#### Scenario: A package with a source

- **WHEN** the graph of a package with a source and one dependency is built by level
- **THEN** the column Component begins with the source, then the dependency, then the components

### Requirement: A large app is folded
With `components=fold`, an app of more than 40 boxes SHALL have each component folded to one box, except a broken
one. Each family of configuration with two or more objects SHALL be one box, and more than 5 Pods of one parent
too. An app of 40 boxes or fewer SHALL be open completely. `components=folded` and `components=open` SHALL do the one or
the other whatever the size is.

#### Scenario: An app of 418 boxes

- **WHEN** an app of 418 boxes with 28 components, one of them broken, and 4 families of configuration is built
  with `components=fold`
- **THEN** only the broken component shows its objects, and every other component and family is one box

#### Scenario: A small app

- **WHEN** an app of 12 boxes with two ConfigMaps in one component is built with `components=fold`
- **THEN** every object is a box, and there is no group

#### Scenario: A large app that shrank

- **WHEN** an app of 38 boxes is built with `components=folded`
- **THEN** its components are folded as in a large app

### Requirement: A broken component is open and stands first
A component SHALL count as broken when its health is Degraded or Missing, or when it holds a claim that was
refused. In a graph by level the components SHALL be ordered by their state (broken, not known or not all readable, on its way, well),
then by name. In an open component the workloads SHALL come first, then the other objects by kind and name.

#### Scenario: One broken component

- **WHEN** the component `payments` of a large app is Degraded, and `accounts` is Healthy
- **THEN** `payments` stands above `accounts` and is open

#### Scenario: A refused claim

- **WHEN** a component of a large app holds a TransformerRegistration whose claim was refused
- **THEN** the component is open, stands among the broken ones, and is in no family

#### Scenario: A missing ConfigMap

- **WHEN** a component of a large app holds only configuration, and a ConfigMap of it is missing
- **THEN** the component is open, stands among the broken ones, and is in no family

### Requirement: What is open is named by its id
`expand` SHALL open what it names, a component, a family or the Pods of a parent, and `close` SHALL fold what it
names, also a broken component. `expand=all` SHALL open everything except what `close` names, and `close=all` SHALL
fold everything except what `expand` names. `expand` SHALL win over `close` for the same id. An id that does not
exist SHALL be ignored.

#### Scenario: A component inside a family

- **WHEN** `expand` names the RBAC family and one of its components
- **THEN** the family is open, this component shows its objects, and the other components of the family are
  folded

#### Scenario: A broken component that was closed

- **WHEN** `close` names the broken component
- **THEN** it is one box

#### Scenario: Everything open

- **WHEN** an app of 418 boxes is built with `expand=all`
- **THEN** 418 boxes are drawn

#### Scenario: An id of nothing

- **WHEN** `expand` names an id that the graph does not have
- **THEN** the graph is the same as without it

### Requirement: What the reader sees stays as it is
`first` SHALL name components in the order in which the reader sees them. They SHALL come first in this order,
whatever their state is now, and one of them SHALL be open only when `expand` or `show` opens it, also when it is broken.
A component that `first` does not name SHALL follow by state and name. `first` SHALL name the families too, and a component that
stands in an open family after it. With `first`, no component SHALL leave its family or enter one because its state changed.

#### Scenario: Another component breaks

- **WHEN** `first` names `payments` and then `accounts`, `expand` names `payments`, and by now `payments` is well
  and `accounts` is broken
- **THEN** `payments` stays first and open, and `accounts` stays second and folded, with the health Degraded

#### Scenario: A new component

- **WHEN** the app has a component that `first` does not name
- **THEN** it stands below those that `first` names

#### Scenario: Configuration breaks while the page is open

- **WHEN** `first` names a family, and by now a component in it is broken
- **THEN** the component stays in the family, whose box has the worst state of what it holds

### Requirement: The way to a named node is open
`show` SHALL name one node, and the family, the component and the Pods that hold it SHALL be open, also when `close`
names them. When there is no such node, nothing more SHALL be open.

#### Scenario: A Pod in a folded component

- **WHEN** `show` names a Pod of a folded component that has 8 Pods
- **THEN** the component and its Pods are open, and every other component stays as it was

### Requirement: A folded box says what it stands for
In a graph by level, each component that can fold SHALL say whether it is open, how many objects and how many Pods it
has, and the worst health of each of the two. It SHALL say the verdict of a claim that it holds when this one is not
accepted. A family SHALL be a node also while it is open.

#### Scenario: A folded component

- **WHEN** a component with 6 objects and 3 Pods, one of them Degraded, is folded
- **THEN** it says 6 objects, 3 Pods, and that the worst of the Pods is Degraded

### Requirement: The boxes are counted
A graph by level SHALL say how many boxes it draws and how many the app has with everything open. A family that
is open SHALL not count, because its components do.

#### Scenario: Folded and open

- **WHEN** an app of 418 boxes is built folded and then with `expand=all`
- **THEN** the first says 43 of 418 and the second 418 of 418

### Requirement: A graph by level draws at most 600 boxes
A graph by level SHALL hold at most 600 boxes. Above that, one box at the end of the column Component SHALL count the
rest by kind, with the worst health among them.

#### Scenario: 700 boxes

- **WHEN** an app of 700 boxes is built with `expand=all`
- **THEN** 600 boxes are drawn, and the last one says "101 more nodes"

### Requirement: The boxes of a level never overlap
In a graph by level each column SHALL have its width and each node its height. No two boxes SHALL overlap, what the
cluster made SHALL stand beside or below its owner, and an open family SHALL have a frame around its components and
what they hold, and around nothing else. The same input SHALL give the same layout.

#### Scenario: Every box has its place

- **WHEN** the graph of an app of 418 boxes is built folded, with two components open, with a family open, and
  with everything open
- **THEN** in none of them do two boxes overlap, and the frame of the family holds its members and no other box
