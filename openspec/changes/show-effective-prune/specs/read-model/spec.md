## ADDED Requirements

### Requirement: Package and instance views carry the prune decision the controller reports

A package view and an instance view SHALL carry `value`, `from` and `message` of the object's
`status.prune` as the controller wrote them, beside `spec.prune` as written. They SHALL carry no
decision when `value` is not a boolean or `from` is not a non-empty string, and SHALL never derive one.
Source: portal:D2:R2.

#### Scenario: The namespace overrules the package

- **WHEN** a package sets `spec.prune: true` and its `status.prune` is `{value: false, from: Namespace}`
- **THEN** its decision is `false` from `Namespace`, and its prune setting is `true`

#### Scenario: The namespace overrules the instance

- **WHEN** an instance of the controller sets `spec.prune: true` and its `status.prune` is
  `{value: false, from: Namespace}`
- **THEN** its decision is `false` from `Namespace`, and its prune setting is `true`

#### Scenario: A value that is not allowed

- **WHEN** `status.prune` also has a `message`
- **THEN** the decision carries that message as written

#### Scenario: An older controller

- **WHEN** a package or an instance has no `status.prune`
- **THEN** its view carries no decision

#### Scenario: Half a report

- **WHEN** a package's or an instance's `status.prune` lacks `value` or `from`
- **THEN** its view carries no decision

### Requirement: An instance the CLI owns carries no prune decision

An instance view SHALL carry no decision when the instance's owner is `cli`, also when a `status.prune`
from before stands in its status, because the controller does not delete its objects. Source:
portal:D2:R2.

#### Scenario: A report left over from the controller

- **WHEN** an instance has `spec.owner: cli` and a `status.prune`
- **THEN** its view carries no decision, and `spec.prune` as written
