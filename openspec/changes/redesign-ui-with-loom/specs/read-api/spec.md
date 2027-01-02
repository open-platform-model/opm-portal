## ADDED Requirements

### Requirement: A document waits once for a cluster that does not answer
When an access review or a read of a document runs into its time limit, the portal SHALL ask nothing more for that document: each later
question SHALL fail at once and count as one that could not be made, and a decision that is held SHALL still count. Nothing of this SHALL be
remembered for the next document. Source: portal:D6:R4.

#### Scenario: A list of many apps

- **WHEN** the cluster stops answering, and a caller whose right to list the instances is held reads the list
- **THEN** one review runs into its time limit, and no other is asked
- **AND** the list has each app, with a health that says what could not be read

#### Scenario: The cluster is back

- **WHEN** the same caller reads the list after the cluster answers again
- **THEN** the health of each app is whole

### Requirement: A known reason has a short title
For a reason that the portal explains as a failure, the read API SHALL serve a short `title` beside `meaning` on a condition, and a
`title` on the health of an object. Where a person can act on the reason, the health of an object
SHALL also have `nextStep`, as a condition has. A reason without an entry SHALL have neither. The
fields SHALL be optional, so that a client of before reads the document as before.

#### Scenario: A container that cannot pull its image

- **WHEN** the health of a Pod has the reason `ImagePullBackOff`
- **THEN** the document carries the title "A container image cannot be pulled" beside it, and a
  `nextStep` that tells what to check

### Requirement: The graph reads take the options of a graph by level
The graph of an instance and of a package SHALL take `components` (`fold`, `folded` or `open`), `expand`, `close` and
`first` (each repeatable) and `show`. Any other value of `components` SHALL be refused `400`. Without `components` the
document SHALL be as before, and `close`, `first` and `show` SHALL do nothing.

#### Scenario: Folded on request

- **WHEN** a caller reads the graph of `cert-manager/cert-manager` with `components=fold`
- **THEN** the document has `folding` with `folds` true, `shown` and `total`, and each component has `fold`

#### Scenario: A reader of before

- **WHEN** a caller reads the same graph without `components`
- **THEN** the document has none of these fields, and its nodes are those of before

#### Scenario: A word that the API does not know

- **WHEN** a caller reads it with `components=some`
- **THEN** the response is `400`

### Requirement: The list of packages is a topic
The stream SHALL serve the topics `packages` and `packages:<namespace>` with the document of the list of packages, as `instances` and
`instances:<namespace>` do for the instances: under the list grant on ModulePackages alone. A change of a package, of an object of its
inventory or of a runtime child below one, SHALL reach them.

#### Scenario: A package changes

- **WHEN** a client follows `packages` and the Ready condition of `pkg/podinfo` changes
- **THEN** it receives the list with the new state

#### Scenario: One namespace

- **WHEN** a client that may list ModulePackages only in `pkg` asks for `packages` and for `packages:pkg`
- **THEN** the first closes as forbidden, and the second delivers

#### Scenario: A package is deleted

- **WHEN** `pkg/podinfo` is deleted
- **THEN** the list arrives without it

### Requirement: The merged events of an app are a topic
The stream SHALL serve `activity:instance:<namespace>/<name>` and `activity:package:<namespace>/<name>` with the document that the events
resource of this app gives for `scope=all`, under the reads that the `events:` topic of the app needs. The document SHALL be made for each
subscriber, and read again at each refresh and when the app or an object below it changes, but at most once in 5 seconds for all who follow
it already. No other object SHALL have such a topic.

#### Scenario: A new event of a Pod

- **WHEN** a client follows `activity:instance:default/podinfo` and a Pod of podinfo gets an event
- **THEN** a message with this event arrives at the next refresh, and nothing arrives when no event is new

#### Scenario: An app that changes all the time

- **WHEN** many clients follow `activity:instance:default/podinfo` and podinfo changes each second
- **THEN** its events are read at most once in 5 seconds for all of them together, and the last change still arrives

#### Scenario: A caller who may not list events

- **WHEN** the caller may get the instance and not list events in its namespace
- **THEN** the topic closes as forbidden

#### Scenario: Another object

- **WHEN** a client asks for `activity:platform`
- **THEN** the name is refused as no topic

### Requirement: An object, an instance and a graph say what stays and what ran before
`keep` SHALL be `true` on an inventory object and on its node in the graph when the object has the keep mark, and absent else. An instance
SHALL carry `revisions`, as the read model has them. Each `restore` SHALL be served as written. In-cluster, `packageFields` SHALL be
left out, because the controller wrote these names. A list item SHALL carry neither.

#### Scenario: In-cluster

- **WHEN** an in-cluster client reads an instance whose revision 2 has `restore: PackageFields`
- **THEN** the entry has `restore` and no `packageFields`

#### Scenario: No settings in any document

- **WHEN** a client reads the instance, its graph, its package and the lists
- **THEN** none holds a setting of an earlier version

## MODIFIED Requirements

### Requirement: Each topic carries the document its GET returns, rendered for the subscriber
Each topic of the `stream` resource SHALL carry exactly one document, the one its `GET` returns:
`platform` the `Platform`, `instances` the `InstanceList` and `packages` the `PackageList`, each alone or with
`:<ns>`, `instance:` the `Instance`, `package:` the `Package`, and `events:` and `activity:` an `EventList`. Snapshot and
upsert messages SHALL carry that document rendered for the subscriber. Source: portal:D2:R5.

#### Scenario: A topic's document

- **WHEN** a client follows `instance:default/podinfo`
- **THEN** each snapshot and upsert message carries the `Instance` document, rendered for the subscriber

### Requirement: A kind the cluster does not serve and an object no inventory reaches are refused
A kind the cluster does not serve, and an object that is neither the owner nor reached by the owner's
inventory, SHALL each be refused `403` with code `forbidden` by an `object` read. The owner itself SHALL be
served, without its `spec.values`. Source: portal:D7:R4, portal:D8:R1/R2/R3, portal:D2:R4.

#### Scenario: An object no inventory reaches

- **WHEN** a caller allowed to read every Deployment requests one that podinfo's inventory does
  not name
- **THEN** the response is `403` with code `forbidden`

#### Scenario: An object of a kind the cluster does not serve

- **WHEN** a caller requests the `object` of a kind the cluster does not serve
- **THEN** the response is `403` with code `forbidden`

#### Scenario: The owner itself

- **WHEN** a caller allowed to read podinfo requests the `object` of ModuleInstance `default/podinfo` under
  `instances/default/podinfo`
- **THEN** the response is the ModuleInstance, without `spec.values`

#### Scenario: Another owner

- **WHEN** the same caller requests ModuleInstance `web/web` under `instances/default/podinfo`
- **THEN** the response is `403` with code `forbidden`
