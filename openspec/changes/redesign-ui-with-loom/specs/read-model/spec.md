## ADDED Requirements

### Requirement: An object is read by its name before it counts as missing
The watches hold only objects with the label of an instance. An inventory object that they do not hold SHALL be read once by its name, and then as an object that
cannot be watched. When it is there, it SHALL have its health and be marked as not live. When it is not, it SHALL be Missing and live, because
the watch tells of it as soon as it is made. Source: portal:D3:R10.

#### Scenario: Somebody took the label off

- **WHEN** the Deployment of podinfo runs and has no label `module-instance.opmodel.dev/uuid`
- **THEN** it is Healthy and not live, and the app is not Missing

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
