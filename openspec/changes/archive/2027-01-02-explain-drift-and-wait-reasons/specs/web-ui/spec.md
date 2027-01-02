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

## ADDED Requirements

### Requirement: The Applied card shows the notes of the applied state
The Applied card SHALL show each note of the applied state as a line with the condition's type, its
reason and, when the portal explains the reason, its meaning. A note SHALL NOT change the card's word or
colour. Source: portal:D3:R1/R7/R8.

#### Scenario: The controller may not watch the objects
- **WHEN** a browser opens the page of an applied instance with `Drifted=False/WatchForbidden`
- **THEN** the Applied card reads Applied and shows a line that names `Drifted` and `WatchForbidden` with
  its meaning

#### Scenario: The account may not do the comparison
- **WHEN** a browser opens the page of an applied instance with `Drifted=Unknown/DriftCheckForbidden`
- **THEN** the Applied card reads Applied and shows a line that names `Drifted` and `DriftCheckForbidden`
  with its meaning

#### Scenario: An object was changed by hand
- **WHEN** a browser opens the page of an applied instance with `Drifted=True/DriftDetected`
- **THEN** the Applied card reads Applied in its own colour and shows a line that names `Drifted` and
  `DriftDetected` with its meaning

#### Scenario: Nothing to note
- **WHEN** a browser opens the page of an applied instance with `Drifted=False/InSync`
- **THEN** the Applied card shows no line about `Drifted`
