## ADDED Requirements

### Requirement: Package views carry the prune decision the controller reports

A package view SHALL carry `value` and `from` of the package's `status.prune` as the controller wrote
them, beside `spec.prune` as written. It SHALL carry no decision when `value` is not a boolean or
`from` is not a non-empty string, and SHALL never derive one. Source: portal:D2:R2.

#### Scenario: The namespace overrules the package

- **WHEN** a package sets `spec.prune: true` and its `status.prune` is `{value: false, from: Namespace}`
- **THEN** its decision is `false` from `Namespace`, and its prune setting is `true`

#### Scenario: An older controller

- **WHEN** a package has no `status.prune`
- **THEN** its view carries no decision

#### Scenario: Half a report

- **WHEN** a package's `status.prune` lacks `value` or `from`
- **THEN** its view carries no decision
