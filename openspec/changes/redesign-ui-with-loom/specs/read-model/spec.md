## ADDED Requirements

### Requirement: An inventory object carries the keep mark
An inventory object that the caller may read SHALL say whether it has the annotation `opmodel.dev/keep` with the value `true`, by
which OPM never deletes it. Any other value, and an object that could not be read, SHALL NOT say so. No other annotation SHALL be carried.

#### Scenario: A marked object

- **WHEN** the Service of podinfo has the annotation `opmodel.dev/keep: "true"`
- **THEN** the Service says that it is kept, and the Deployment does not

#### Scenario: A value that is not allowed

- **WHEN** the annotation has the value `yes`
- **THEN** the object does not say that it is kept

### Requirement: An instance carries its earlier versions without their settings
An instance SHALL carry each entry of `status.revisions`, the newest first: its number, the module path and version, when it was applied and
first seen healthy, which one it was restored from, whether going back to it is possible (`restore`), and the names of the fields that
stand in the way (`packageFields`). It SHALL NOT carry their settings. An entry without a number SHALL be left out.

#### Scenario: Two earlier versions

- **WHEN** an instance records revision 1, which was healthy, and revision 2, which was never seen healthy
- **THEN** it carries 2 and then 1, only 1 with a time when it was healthy, and no setting of either

#### Scenario: A controller that records none

- **WHEN** the instance has no `status.revisions`
- **THEN** it carries no versions
