## ADDED Requirements

### Requirement: Packages and instances carry the prune decision that counts

A package or instance document and list item SHALL carry `effectivePrune` with `value` and `from`, the
decision the controller reports in `status.prune`, and nothing when the view carries none. `prune` SHALL
be the object's `spec.prune` as written, and absent when it is not set. A `from` the portal does not know
SHALL be served as written. Source: portal:D2:R2.

#### Scenario: The namespace overrules the package

- **WHEN** a client reads a package that sets `spec.prune: true` and whose `status.prune` is
  `{value: false, from: Namespace}`
- **THEN** it carries `prune: true` and `effectivePrune: {value: false, from: Namespace}`, in its
  document and in the list, in local and in in-cluster mode

#### Scenario: The namespace overrules the instance

- **WHEN** a client reads an instance of the controller with the same `spec.prune` and `status.prune`
- **THEN** it carries the same two fields, in its document and in the list, in both modes

#### Scenario: An older controller

- **WHEN** a client reads package `pkg/podinfo` or instance `default/podinfo` from the F1 capture, whose
  controller reports no decision
- **THEN** it carries `prune: true` and no `effectivePrune` field

#### Scenario: An instance the CLI owns

- **WHEN** a client reads an instance with `spec.owner: cli` whose status still holds a `status.prune`
- **THEN** it carries no `effectivePrune` field

### Requirement: The message of a prune decision is served in local mode only

`effectivePrune` SHALL carry the `message` of `status.prune` as `message` in local mode, and no such
field when the controller wrote none. In-cluster no document SHALL carry it, the raw object of a package
or an instance included. Source: portal:D8:R5.

#### Scenario: A wrong value in local mode

- **WHEN** a client reads, in local mode, a package or an instance whose `status.prune` has a `message`
- **THEN** `effectivePrune.message` is that message

#### Scenario: A wrong value in-cluster

- **WHEN** a client reads the same package or instance in-cluster, its document, the list or its raw object
- **THEN** no answer carries the message, and `value` and `from` are there
