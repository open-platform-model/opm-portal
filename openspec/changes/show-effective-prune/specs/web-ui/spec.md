## ADDED Requirements

### Requirement: The identity card of a package says which prune value counts

When the read API serves `effectivePrune`, the prune line of a package's identity card SHALL read
"on" or "off" after its `value`, and SHALL name what decided it: this package for `Spec`, the
namespace by its name for `Namespace`, the default of the controller for `Default`, and any other
word as written, marked unknown. Without `effectivePrune` the line SHALL show `spec.prune` alone, or
"not set". Source: portal:D2:R2.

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

#### Scenario: An older controller

- **WHEN** a browser opens `/packages/pkg/podinfo` on the F1 capture, whose controller reports no decision
- **THEN** the prune line reads "on" and names nothing that decided it

### Requirement: The prune line names what the package says when that differs

When a package sets `spec.prune` to the other value than the decision's, the prune line SHALL add
what the package says. Of the known sources only a "no" of the namespace overrules a package, so with
every other known one the line SHALL word it as a change that the controller has not looked at yet,
also when the package decided and no longer sets `spec.prune`. Source: portal:D2:R2.

#### Scenario: The namespace overrules the package

- **WHEN** a browser opens the page of a package in namespace `pkg` that sets `spec.prune: true` and
  whose decision is `false` from `Namespace`
- **THEN** the prune line reads "off · decided by the namespace pkg, this package says on"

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

### Requirement: The word Prune on a package's card is explained

The prune line of a package's identity card SHALL carry an explanation, reachable by pointer and
keyboard, that says: the controller deletes the package's objects when the package is deleted, and
those that a new version no longer has; volumes stay unless `dataPolicy` is `Delete`; Namespaces and
CRDs always stay. Source: portal:D2:R2.

#### Scenario: The explanation of Prune

- **WHEN** a browser opens the page of a package
- **THEN** "Prune" on its identity card is a control whose description says what prune does
