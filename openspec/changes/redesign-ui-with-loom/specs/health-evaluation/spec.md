## MODIFIED Requirements

### Requirement: Applied state, first four matches
The portal SHALL read the applied state of a ModuleInstance, ModulePackage, Platform or TransformerRegistration
as one of Applied, Reconciling, Failed, Stalled, Suspended, ManagedExternally or Unknown, by the first match of: a CLI owner or
`ManagedExternally` reason is ManagedExternally; suspension without a deletion is Suspended; `Stalled=True` is Stalled; `Ready=False` is Failed, marked as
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

### Requirement: A container that crashes again and again stays broken
A Pod with a container or init container that was started again at least twice, and whose last run ended in a crash after less than ten minutes, SHALL be
Degraded with the reason `CrashLoopBackOff` whatever its state is now, until the container has run
for ten minutes. An end with exit code 0 SHALL count for a container that is always restarted. Its workload SHALL be Degraded as by the Pod rule. Source: portal:D3:R2.

#### Scenario: Between two crashes

- **WHEN** a container was started again 4 times, ended with exit code 3 after 12 seconds, and runs since 3 seconds
- **THEN** the Pod, its workload, its component and its app are Degraded with the reason `CrashLoopBackOff`

#### Scenario: It runs again for good

- **WHEN** the same container has run for ten minutes
- **THEN** the Pod is Healthy

#### Scenario: One crash after a long run

- **WHEN** a container ran for a day, ended with an error, and runs again
- **THEN** the Pod is not Degraded for that

### Requirement: What crashes again and again is flapping
The health of an object with the reason `CrashLoopBackOff` SHALL say that it is flapping, and its message how often the container was
started again, its exit code and since when it runs. So SHALL the health of each component and app
that counts such an object say that it is flapping, and no other health. Source: portal:D3:R2.

#### Scenario: One Pod of an app

- **WHEN** one Pod of an app is in a crash loop, and another component of the app is well
- **THEN** the Pod, its workload, its component and the app are flapping, and the other component is not

### Requirement: A Pod that no node takes degrades its workload
A Pod with `PodScheduled=False/Unschedulable` that is at least 15 seconds old SHALL be Degraded with the reason `Unschedulable` and the message of the scheduler,
and so SHALL be its workload, as by the Pod rule. Source: portal:D3:R2.

#### Scenario: No node has the label

- **WHEN** the only Pod of a Deployment asks for a node that does not exist, for a minute
- **THEN** the Deployment and the app are Degraded, and the message is the one of the scheduler

### Requirement: A suspension that is over
`Ready=False/Suspended` of an older generation than the object's SHALL NOT read Suspended where `spec.suspend` is not true. It SHALL read
Reconciling, with a message that names both generations, because the controller has not looked since the spec changed.

#### Scenario: Somebody resumed the app

- **WHEN** an instance of generation 7 has no `spec.suspend`, and `Ready=False/Suspended` of generation 6
- **THEN** its applied state is Reconciling

#### Scenario: The namespace suspends it

- **WHEN** the same condition is of generation 7
- **THEN** its applied state is Suspended

### Requirement: A state has only a time of its own
A state that no condition records yet SHALL have no `since`: one that is not reconciled yet, and Suspended or ManagedExternally while the condition
`Ready` has another reason. Its time would be the one of the state before. Source: portal:D19:R5.

#### Scenario: Somebody just suspended the app

- **WHEN** `spec.suspend` is true, and `Ready` still has the reason `ReconciliationSucceeded`
- **THEN** the applied state is Suspended, without a time

### Requirement: What waits or goes away is on its way
`Ready=False` with the reason `DependenciesNotReady` or `DeletionInProgress` SHALL read Reconciling and not Failed, because a package
that waits for another one in its namespace, and an object whose deletion goes on, have no fault of their own. A CLI owner,
`Stalled=True` and, except for a deletion, suspension SHALL still come first.

#### Scenario: A package that waits for another one

- **WHEN** a ModulePackage has `Ready=False/DependenciesNotReady`
- **THEN** its applied state is Reconciling with this reason and its message

#### Scenario: A dependency that is not supported

- **WHEN** such a package depends on a package of another namespace, which the controller refuses
- **THEN** its applied state is Failed

#### Scenario: An app that is being deleted

- **WHEN** an instance has `Ready=False/DeletionInProgress` and `Reconciling=True/DeletionInProgress`
- **THEN** its applied state is Reconciling

#### Scenario: A suspended app that is being deleted

- **WHEN** an instance with `spec.suspend: true` has `Ready=False` with the reason `DeletionInProgress`, `DeletionBlocked` or
  `DeletionSAMissing`
- **THEN** its applied state is the one of the deletion and not Suspended, because the controller deletes it all the same

#### Scenario: A deletion that does not end

- **WHEN** it has `Ready=False/DeletionBlocked` and `Stalled=True/DeletionBlocked`
- **THEN** its applied state is Stalled
