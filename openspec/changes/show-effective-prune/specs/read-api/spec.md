## ADDED Requirements

### Requirement: Packages carry the prune decision that counts

A package document and a package list item SHALL carry `effectivePrune` with `value` and `from`, the
decision the controller reports in `status.prune`, and nothing when it reports none. `prune` SHALL
stay the package's `spec.prune` as written. A `from` the portal does not know SHALL be served as
written. Source: portal:D2:R2.

#### Scenario: The namespace overrules the package

- **WHEN** a client reads a package that sets `spec.prune: true` and whose `status.prune` is
  `{value: false, from: Namespace}`
- **THEN** it carries `prune: true` and `effectivePrune: {value: false, from: Namespace}`, in its
  document and in the list, in local and in in-cluster mode

#### Scenario: An older controller

- **WHEN** a client reads package `pkg/podinfo` from the F1 capture, whose controller reports no decision
- **THEN** it carries `prune: true` and no `effectivePrune` field
