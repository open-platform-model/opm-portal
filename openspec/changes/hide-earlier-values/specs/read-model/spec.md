## ADDED Requirements

### Requirement: Objects carry no settings of earlier versions

No ModuleInstance or ModulePackage the read model holds, or returns for a read on demand, SHALL
carry the `values` of an entry of `status.revisions`. The other fields of an entry SHALL stay. A
`status.revisions` that is not a list, and an entry that is not an object, SHALL be removed whole.
Source: portal:D8:R7.

#### Scenario: Held instance that records earlier versions

- **WHEN** the cluster serves a ModuleInstance whose `status.revisions` holds two entries with
  `values`
- **THEN** neither the held object nor any view built from it contains those values
- **AND** the held object keeps both entries with their revision, module, times and render digest

#### Scenario: Instance read on demand

- **WHEN** a caller allowed `get` on it reads that ModuleInstance on demand
- **THEN** the object carries both entries without their `values`

#### Scenario: Earlier versions in a form the portal does not know

- **WHEN** `status.revisions` is not a list, or one of its entries is not an object
- **THEN** the object lacks the list, or that entry

#### Scenario: Another kind with a field of the same name

- **WHEN** an object of a kind outside `opmodel.dev` has `values` in its `status.revisions`
- **THEN** the object keeps them
