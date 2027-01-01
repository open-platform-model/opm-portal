## MODIFIED Requirements

### Requirement: The Applied card shows the reason's meaning and message
The Applied card SHALL show the reason's meaning and, in local mode, the controller's message
beneath the summary. The meaning SHALL be the one of the `Ready`, `Stalled` or `Reconciling` condition
that carries the reason, never the one of another condition with the same reason. Source:
portal:D3:R1/R4/R5, portal:D9:R1/R2, portal:D15:R2/R3/R4, portal:D8:R5/R6.

#### Scenario: Meaning and message under the summary
- **WHEN** a browser opens the page of an item whose applied state has a reason, in local mode
- **THEN** the Applied card shows the reason's meaning and the controller's message beneath the summary

#### Scenario: One reason at two conditions
- **WHEN** a browser opens the page of a package with `Drifted=Unknown` and `Reconciling=True`, both with
  the reason `DependencyNotHealthy`
- **THEN** the Applied card shows the meaning of `Reconciling`, and the list of conditions shows each
  condition with its own meaning and next step
