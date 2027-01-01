## ADDED Requirements

### Requirement: The identity card says which prune value counts

When the read API serves `effectivePrune`, the prune line of a package's or an instance's identity card SHALL read
"on" or "off" after its `value`, and SHALL name what decided it: this package or this instance for `Spec`, the
namespace by its name for `Namespace`, the default of the controller for `Default`, and any other
word as written, marked unknown.
Source: portal:D2:R2.

#### Scenario: The namespace decided

- **WHEN** a browser opens the page of a package in namespace `pkg` that sets no `spec.prune` and
  whose decision is `true` from `Namespace`
- **THEN** the prune line reads "on · decided by the namespace pkg"

#### Scenario: Nobody said anything

- **WHEN** the package sets no `spec.prune` and its decision is `false` from `Default`
- **THEN** the prune line reads "off · the default of the controller"

#### Scenario: The package decided

- **WHEN** the package sets `spec.prune: true` and its decision is `true` from `Spec`
- **THEN** the prune line reads "on · decided by this package"

#### Scenario: An unknown source

- **WHEN** the decision is `true` from `Cluster`
- **THEN** the prune line reads "on · decided by Cluster (unknown)"

#### Scenario: An instance

- **WHEN** a browser opens the page of an instance that sets `spec.prune: true` and whose decision is
  `true` from `Spec`
- **THEN** the prune line reads "on · decided by this instance"

### Requirement: Without a decision a package shows its own setting and an instance shows none

Without `effectivePrune` the prune line of a package SHALL show `spec.prune` alone, or "not set", and
the identity card of an instance SHALL have no prune line. Source: portal:D2:R2.

#### Scenario: An older controller

- **WHEN** a browser opens `/packages/pkg/podinfo` on the F1 capture, whose controller reports no decision
- **THEN** the prune line reads "on" and names nothing that decided it

#### Scenario: An instance without a decision

- **WHEN** a browser opens the page of an instance of an older controller, or of one that the CLI owns
- **THEN** its identity card has no prune line

### Requirement: The prune line names what the object says when that differs

When a package or an instance sets `spec.prune` to the other value than the decision's, the prune line
SHALL add what it says. Of the known sources only a "no" of the namespace overrules it, so with
every other known one the line SHALL word it as a change that the controller has not looked at yet,
also when it decided and no longer sets `spec.prune`. Source: portal:D2:R2.

#### Scenario: The namespace overrules the package

- **WHEN** a browser opens the page of a package in namespace `pkg` that sets `spec.prune: true` and
  whose decision is `false` from `Namespace`
- **THEN** the prune line reads "off · decided by the namespace pkg, this package says on"

#### Scenario: The namespace overrules an instance

- **WHEN** an instance in namespace `default` sets `spec.prune: true` and its decision is `false` from
  `Namespace`
- **THEN** the prune line reads "off · decided by the namespace default, this instance says on"

#### Scenario: The controller has not looked at a change yet

- **WHEN** the package sets `spec.prune: false` and its decision is still `true` from `Spec`
- **THEN** the prune line reads "on · decided by this package, which now says off"

#### Scenario: A package that said nothing was changed

- **WHEN** the package now sets `spec.prune: true` and its decision is still `false` from `Default`
- **THEN** the prune line reads "off · the default of the controller, this package now says on"

#### Scenario: A package was changed to no in a namespace that says yes

- **WHEN** a package in namespace `pkg` now sets `spec.prune: false` and its decision is still `true`
  from `Namespace`
- **THEN** the prune line reads "on · decided by the namespace pkg, this package now says off"

#### Scenario: An unknown source against the package

- **WHEN** the package sets `spec.prune: true` and its decision is `false` from `Cluster`
- **THEN** the prune line reads "off · decided by Cluster (unknown), this package says on"

#### Scenario: The package no longer sets prune

- **WHEN** the package sets no `spec.prune` and its decision is still `true` from `Spec`
- **THEN** the prune line reads "on · decided by this package, which no longer sets it"

### Requirement: The page shows the message about a value that is not allowed

When `effectivePrune` carries a `message`, the identity card SHALL show it as text below the prune line,
on the page of a package and of an instance. Source: portal:D2:R2.

#### Scenario: A typing error in the annotation

- **WHEN** the decision is `false` from `Namespace` with a message that names the value "ture"
- **THEN** the prune line shows the decision and, below it, the message as the controller wrote it, on
  both pages

#### Scenario: No message in-cluster

- **WHEN** the portal runs in-cluster
- **THEN** the prune line shows the decision and no message

### Requirement: The word Prune is explained

The prune line of an identity card SHALL carry an explanation, reachable by pointer and
keyboard, that says: the controller deletes the objects of the package or instance when it is deleted, and
those that a new version no longer has; volumes stay unless `dataPolicy` is `Delete`; Namespaces and
CRDs always stay. Source: portal:D2:R2.

#### Scenario: The explanation of Prune

- **WHEN** a browser opens the page of a package, or of an instance with a decision
- **THEN** "Prune" on its identity card is a control whose description says what prune does

### Requirement: The explanation of Prune names the keep annotation only beside a decision

Beside a decision of the controller, the explanation of Prune SHALL say that objects marked
`opmodel.dev/keep` always stay too. Without a decision it SHALL NOT name that annotation, because an
older controller can delete such an object. Source: portal:D2:R2.

#### Scenario: The keep annotation beside a decision

- **WHEN** the controller reported its decision for a package or an instance
- **THEN** the explanation says that objects marked `opmodel.dev/keep` always stay

#### Scenario: The keep annotation and an older controller

- **WHEN** the controller reported no decision for a package
- **THEN** the explanation does not name `opmodel.dev/keep`
