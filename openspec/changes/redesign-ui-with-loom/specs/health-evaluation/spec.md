## MODIFIED Requirements

### Requirement: Applied state, first four matches
The portal SHALL read the applied state of a ModuleInstance, ModulePackage, Platform or TransformerRegistration
as exactly one of Applied, Reconciling, Failed, Stalled, Suspended, ManagedExternally or Unknown, by the first match of: a CLI owner or
`ManagedExternally` reason is ManagedExternally; suspension is Suspended; `Stalled=True` is Stalled; `Ready=False` is Failed, marked as
retrying while `Reconciling=True`, except for what waits or goes away. Source: portal:D3:R1/R6/R7/R8.

#### Scenario: CLI-owned instance

- **WHEN** the captured CLI-owned instance (`spec.owner: cli`, `Ready=Unknown/ManagedExternally`)
  is read
- **THEN** its applied state is ManagedExternally, which is not a fault, and its health is
  still computed from its inventory objects

#### Scenario: Apply failed and retrying

- **WHEN** the captured cert-manager instance with `Reconciling=True` and
  `Ready=False/ApplyFailed` is read
- **THEN** its applied state is Failed with reason `ApplyFailed`, marked as retrying

#### Scenario: Package without a source

- **WHEN** the captured ModulePackage with `Ready=False/SourceNotReady` is read
- **THEN** its applied state is Failed with reason `SourceNotReady`

## ADDED Requirements

### Requirement: What waits or goes away is on its way
`Ready=False` with the reason `DependenciesNotReady` or `DeletionInProgress` SHALL read Reconciling and not Failed, because a package
that waits for another one in its namespace, and an object whose deletion goes on, have no fault of their own. Suspension, a CLI owner and
`Stalled=True` SHALL still come first.

#### Scenario: A package that waits for another one

- **WHEN** a ModulePackage has `Ready=False/DependenciesNotReady`
- **THEN** its applied state is Reconciling with this reason and its message

#### Scenario: A dependency that is not supported

- **WHEN** such a package depends on a package of another namespace, which the controller refuses
- **THEN** its applied state is Failed

#### Scenario: An app that is being deleted

- **WHEN** an instance has `Ready=False/DeletionInProgress` and `Reconciling=True/DeletionInProgress`
- **THEN** its applied state is Reconciling

#### Scenario: A deletion that does not end

- **WHEN** it has `Ready=False/DeletionBlocked` and `Stalled=True/DeletionBlocked`
- **THEN** its applied state is Stalled
