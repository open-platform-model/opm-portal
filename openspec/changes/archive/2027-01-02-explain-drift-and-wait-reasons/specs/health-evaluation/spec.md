## MODIFIED Requirements

### Requirement: Every controller condition reason has an explanation

The portal SHALL hold, for every reason the controller writes into a condition, a short meaning
and, where a person can act, a next step. A reason that says something else at one condition type
SHALL have an explanation of its own there. A reason the portal does not know SHALL be shown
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

#### Scenario: Reasons of undoing and waiting

- **WHEN** the explanation for `JobFailed` at `Healthy`, for `NotTakenOver` at `Ready`, or for
  `DriftUndoGivenUp`, `InSync` or `WatchForbidden` at `Drifted`, is requested
- **THEN** a meaning and a next step are returned

#### Scenario: A package waits for a healthy dependency

- **WHEN** the explanation for `DependencyNotHealthy` is requested at `Reconciling`, at `Ready` and at
  `Drifted`
- **THEN** `Reconciling` and `Ready` have the same meaning, that the package waits, and `Drifted` has
  another one, that changes are not looked for until the new version is applied, each with a next step

#### Scenario: Drift is not undone by itself

- **WHEN** the explanation for `DriftDetected` is requested
- **THEN** its next step names `spec.rollout.driftCorrection` as what decides whether a change goes
  back, and the message as the place that names what changed
- **AND** it says that nothing goes back while the app is suspended

#### Scenario: Suspended

- **WHEN** the explanation for `Suspended` is requested
- **THEN** its meaning says that nothing is applied and no change made by hand goes back or is looked for,
  and its next step names `spec.suspend` and the annotation `opmodel.dev/suspend` of the namespace

### Requirement: Ready=True is Applied and never Healthy
`Ready=True` SHALL be Applied and never Healthy, and the applied state SHALL NOT be derived from
health nor health from it. Failure counters SHALL never change either axis.
`ContractsFulfilled=False`, `Drifted=True`, `Drifted=False` with the reason `WatchForbidden` and
`Drifted=Unknown` with the reason `DriftCheckForbidden` SHALL be informational notes that never change the state. Any other `Drifted` SHALL be no note. Source:
portal:D3:R1/R6/R7/R8.

#### Scenario: Ready instance with a broken rollout

- **WHEN** the podinfo ModuleInstance captured one minute after the image break
  (`Ready=True/ReconciliationSucceeded`, drift counter 2) is read
- **THEN** its applied state is Applied, while its health from the same capture is Degraded

#### Scenario: Fresh Platform with unfulfilled contracts

- **WHEN** the captured fresh Platform (`Ready=True/Generated`,
  `ContractsFulfilled=False/UnfulfilledContracts`) is read
- **THEN** its applied state is Applied and it carries one informational note naming
  `UnfulfilledContracts`

#### Scenario: The controller may not watch the objects

- **WHEN** an instance with `Ready=True` and `Drifted=False/WatchForbidden` is read
- **THEN** its applied state is Applied and it carries one note naming `WatchForbidden`

#### Scenario: The account may not do the comparison

- **WHEN** an instance with `Ready=True` and `Drifted=Unknown/DriftCheckForbidden` is read
- **THEN** its applied state is Applied and it carries one note naming `DriftCheckForbidden`, whose
  meaning says which account needs a right

#### Scenario: Nothing differs

- **WHEN** an instance with `Ready=True` and `Drifted=False/InSync` is read
- **THEN** its applied state is Applied and it carries no note
