## MODIFIED Requirements

### Requirement: Objects can be viewed as YAML without values

Selecting an object an inventory reaches SHALL show it as YAML from the read API's object
resource, without `spec.values`, the `values` of earlier versions in `status.revisions`, managed
fields or the last-applied annotation. Source: portal:D8:R2/R3/R7, portal:D2:R4.

#### Scenario: podinfo's Deployment as YAML

- **WHEN** the user selects the `podinfo-podinfo` Deployment's YAML view
- **THEN** the panel shows the Deployment's YAML with its pod template and without
  `managedFields` or the last-applied annotation

#### Scenario: An app with earlier versions as YAML

- **WHEN** the user selects the YAML view of a package's ModuleInstance that records earlier
  versions
- **THEN** the panel shows each earlier version's number and module, and no settings
