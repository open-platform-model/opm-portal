## MODIFIED Requirements

### Requirement: A captured object lacks managed fields, the apply annotation and values

Every object `task e2e:capture` writes SHALL lack `metadata.managedFields` and the
`kubectl.kubernetes.io/last-applied-configuration` annotation, and every ModuleInstance and
ModulePackage SHALL lack `spec.values` and the `values` of each entry of `status.revisions`.
CustomResourceDefinitions SHALL be captured without `spec.versions[].schema`. Source: portal:D8.

#### Scenario: A captured object

- **WHEN** `task e2e:capture` writes an object
- **THEN** the object lacks `metadata.managedFields` and the `kubectl.kubernetes.io/last-applied-configuration` annotation, a ModuleInstance or ModulePackage lacks `spec.values` and the `values` of each entry of `status.revisions`, and a CustomResourceDefinition lacks `spec.versions[].schema`

### Requirement: The capture check fails a file that breaks a rule or does not parse

A file under `testdata/clusters/` that breaks any of the rules of a capture (no Secret, no
`metadata.managedFields`, no last-applied annotation, no `spec.values` and no `values` in an entry
of `status.revisions` on a ModuleInstance or ModulePackage, no `spec.versions[].schema` on a
CustomResourceDefinition), or does not parse, SHALL fail `task e2e:capture:check`. Source: portal:D8.

#### Scenario: Values left in a capture

- **WHEN** a capture file holds a ModuleInstance with `spec.values`
- **THEN** `task e2e:capture:check` exits non-zero and names the file and the object

#### Scenario: Settings of an earlier version left in a capture

- **WHEN** a capture file holds a ModuleInstance with `values` in an entry of `status.revisions`
- **THEN** `task e2e:capture:check` exits non-zero and names the file and the object

#### Scenario: Unparseable capture file

- **WHEN** a file under `testdata/clusters/` does not parse as YAML
- **THEN** `task e2e:capture:check` exits non-zero and names the file

### Requirement: A failing test uploads its output, a cluster dump and the screenshots

When a test fails the e2e workflow SHALL upload the test output, a dump of the fixture cluster's OPM
objects, Pods and events, and the browser screenshots. The dump SHALL hold no Secret, and its OPM
objects SHALL lack `spec.values`, the `values` of each entry of `status.revisions` and the
last-applied annotation. Messages, events and logs are kept as written.

#### Scenario: A failing test

- **WHEN** a test fails in the e2e workflow
- **THEN** it uploads the test output, a dump of the fixture cluster's OPM objects, Pods and events that holds no Secret, and the browser screenshots

#### Scenario: Settings recorded in an instance

- **WHEN** a dumped ModuleInstance records settings in `spec.values`, in `status.revisions` and in the last-applied annotation
- **THEN** the dump holds the instance without them
