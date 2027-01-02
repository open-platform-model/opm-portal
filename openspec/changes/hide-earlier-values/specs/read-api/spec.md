## MODIFIED Requirements

### Requirement: Values, Secrets and the apply annotation are never served

No document SHALL contain an instance's or package's `spec.values`, the `values` of an earlier
version in `status.revisions`, Secret data, or the
`kubectl.kubernetes.io/last-applied-configuration` annotation. In `local` mode condition, history
and event messages SHALL be served as the controller and the API server wrote them; in
`in-cluster` mode the text the controller wrote SHALL be omitted, as the in-cluster requirement
lists. Source: portal:D8:R2/R3/R5/R6/R7.

#### Scenario: No values in any document

- **WHEN** every resource is read for every F1 instance, package and the platform
- **THEN** no response contains a `values` field or the last-applied annotation

#### Scenario: No setting of an earlier version in any document

- **WHEN** an instance records earlier versions with their settings, and every resource that shows
  the instance is read
- **THEN** no response contains one of those settings

### Requirement: A served object lacks managed fields, the apply annotation and values

The object an `Object` document carries SHALL lack `metadata.managedFields` and the
`kubectl.kubernetes.io/last-applied-configuration` annotation and, on a ModuleInstance or
ModulePackage, `spec.values` and the `values` of each entry of `status.revisions`. Source:
portal:D7:R4, portal:D8:R1/R2/R3/R7, portal:D2:R4.

#### Scenario: A stripped ModuleInstance

- **WHEN** a caller requests the `object` of a ModuleInstance
- **THEN** the `Object` document lacks `metadata.managedFields`, the `kubectl.kubernetes.io/last-applied-configuration` annotation, `spec.values` and the `values` of each entry of `status.revisions`
