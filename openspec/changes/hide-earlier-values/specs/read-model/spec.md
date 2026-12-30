## MODIFIED Requirements

### Requirement: Held objects carry no values or apply annotation

Every object the read model holds or returns SHALL have no `metadata.managedFields` and no
`kubectl.kubernetes.io/last-applied-configuration` annotation, and no ModuleInstance or
ModulePackage it holds or returns SHALL carry `spec.values` or the `values` of an entry of
`status.revisions`. The other fields of an entry SHALL stay. A `status.revisions` that is not a
list, and an entry that is not an object, SHALL be removed whole. No view SHALL embed a raw custom
resource status. Source: portal:D8:R2/R3/R7, portal:D2:R4.

#### Scenario: Client-side applied instance

- **WHEN** the cluster serves a ModuleInstance with `spec.values`, managed fields and the
  last-applied annotation holding those values
- **THEN** neither the held object nor any view built from it contains the values, the managed
  fields or the annotation

#### Scenario: Instance that records earlier versions

- **WHEN** the cluster serves a ModuleInstance whose `status.revisions` holds two entries with
  `values`
- **THEN** neither the held object nor any view built from it contains those values
- **AND** the held object keeps both entries with their revision, module, times and render digest

#### Scenario: Earlier versions in a form the portal does not know

- **WHEN** `status.revisions` is not a list, or one of its entries is not an object
- **THEN** the held object lacks the list, or that entry

### Requirement: One object is read on demand for a caller whose grant covers get, and is returned stripped

The read model SHALL read one object by kind, namespace and name on demand for a caller whose grant
covers `get` on it, after the reader identity's own `get` review, and SHALL return it without
`metadata.managedFields`, the `kubectl.kubernetes.io/last-applied-configuration` annotation, or, on
a ModuleInstance or ModulePackage, `spec.values` and the `values` of each entry of
`status.revisions`. The read model SHALL keep the fields the held copies drop for memory, such as a
Deployment's pod template. Source: portal:D8:R1/R2/R3/R7.

#### Scenario: A Deployment with its template

- **WHEN** a caller allowed `get` on Deployments in `default` reads `apps` `Deployment`
  `default/podinfo-podinfo`
- **THEN** the object carries `spec.template` and no managed fields or last-applied annotation

#### Scenario: A ModuleInstance with earlier versions

- **WHEN** a caller allowed `get` on it reads a ModuleInstance whose `status.revisions` holds
  entries with `values`
- **THEN** the object carries the entries without their `values`
