## MODIFIED Requirements

### Requirement: A condition's tone follows its type and status
A condition's `tone` SHALL be `abnormal` for `Stalled=True`, `progressing` for `Reconciling=True`,
`informational` for `ContractsFulfilled=False`, `Drifted=True`, `Drifted=False` with the reason
`WatchForbidden` and `Drifted=Unknown` with the reason `DriftCheckForbidden`, `normal` for every other `Drifted=False`, `abnormal` for `Ready=False`, and
`unknown` for every other `Unknown` status or a type the portal does not know. Source: portal:D2:R1,
portal:D3:R8.

#### Scenario: A refused registration's platform

- **WHEN** a client reads the F1 platform, whose `ContractsFulfilled` is `False`
- **THEN** that condition's `tone` is `informational` and its `meaning` explains unfulfilled
  contracts

#### Scenario: A missing right to watch

- **WHEN** a client reads an instance whose `Drifted` is `False` with the reason `WatchForbidden`
- **THEN** that condition's `tone` is `informational`, it carries `meaning` and `nextStep`, and it is in
  the notes of the instance's reconcile state

#### Scenario: A missing right to compare

- **WHEN** a client reads an instance whose `Drifted` is `Unknown` with the reason `DriftCheckForbidden`
- **THEN** that condition's `tone` is `informational`, it carries `meaning` and `nextStep`, and it is in
  the notes of the instance's reconcile state

#### Scenario: Nothing differs

- **WHEN** a client reads an instance whose `Drifted` is `False` with the reason `InSync`
- **THEN** that condition's `tone` is `normal`, and the reconcile state has no note about it
