## MODIFIED Requirements

### Requirement: Every controller condition reason has an explanation

The portal SHALL hold, for every reason the controller writes into a condition, a short meaning
and, where a person can act, a next step. A reason the portal does not know SHALL be shown
raw, with no explanation and no error. Explanations SHALL NOT cite enhancement decisions.

#### Scenario: Known refusal reason

- **WHEN** the explanation for `ProvidesMismatch` is requested
- **THEN** a meaning and a next step are returned

#### Scenario: Platform refused for a core major mismatch

- **WHEN** the explanation for `CoreMajorMismatch` is requested
- **THEN** a meaning and a next step are returned

#### Scenario: Unknown reason

- **WHEN** the explanation for a reason the controller does not write is requested
- **THEN** no explanation is returned

#### Scenario: Controller adds a reason

- **WHEN** the copied list of controller reasons gains a reason the table has no row for
- **THEN** the test suite fails, naming the reason
