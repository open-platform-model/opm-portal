## MODIFIED Requirements

### Requirement: The portal accepts exactly the named topics
The portal SHALL accept exactly these topic names on a stream: `platform`, `registration:<name>`, `instances` and `packages`, each alone or
with `:<namespace>`, the app topics `instance:<namespace>/<name>` and `package:<namespace>/<name>`, `events:` before `platform`, a registration or an
app topic, `activity:` before an app topic, and `log:<namespace>/<pod>/<container>` with an optional trailing `/previous` for the logs
of the previous container.

#### Scenario: A well-formed topic is accepted

- **WHEN** a client opens a stream with topics `instance:apps/blog` and `events:instance:apps/blog`
- **THEN** the stream opens with both topics attached

### Requirement: The instance list topics follow the read model's list rule
The list topics `instances` and `packages`, each alone or with `:<namespace>`, SHALL follow the read model's
list rule, as a `GET` list does: alone they SHALL require a cluster-wide `list` grant on their kind, with a
namespace a `list` grant in it, and a reader without it SHALL be refused
the topic with the same denial the `GET` list gives. Source: portal:D7:R2, portal:D5:R5,
portal:D6:R4.

#### Scenario: A reader allowed single names is refused the list topic

- **WHEN** subscriber A may read instance `team-b/two` by name but may not list namespace `team-b`
- **AND** A attaches `instances:team-b`
- **THEN** the topic is closed with code `forbidden` and delivers nothing

### Requirement: A list topic carries the items within its grant with no review per item
A list topic (`instances` or `packages`, alone or with a namespace) SHALL carry only items within the namespace
scope of the reader's `list` grant, with no authorization review per item. Source: portal:D7:R2,
portal:D5:R5, portal:D6:R4.

#### Scenario: A list topic sends no review per item

- **WHEN** a reader follows a list topic its `list` grant covers and the topic carries many items
- **THEN** the only authorization review sent is the topic's own `list` read
