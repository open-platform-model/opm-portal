## ADDED Requirements

### Requirement: A known reason has a short title
For a reason that the portal explains as a failure, the read API SHALL serve a short `title` beside `meaning` on a condition, and a
`title` on the health of an object. A reason without an entry SHALL have none. The field SHALL be
optional, so that a client of before reads the document as before.

#### Scenario: A container that cannot pull its image

- **WHEN** the health of a Pod has the reason `ImagePullBackOff`
- **THEN** the document carries the title "A container image cannot be pulled" beside it

## MODIFIED Requirements

### Requirement: A kind the cluster does not serve and an object no inventory reaches are refused
A kind the cluster does not serve, and an object that is neither the owner nor reached by the owner's
inventory, SHALL each be refused `403` with code `forbidden` by an `object` read. The owner itself SHALL be
served, without its `spec.values`. Source: portal:D7:R4, portal:D8:R1/R2/R3, portal:D2:R4.

#### Scenario: An object no inventory reaches

- **WHEN** a caller allowed to read every Deployment requests one that podinfo's inventory does
  not name
- **THEN** the response is `403` with code `forbidden`

#### Scenario: An object of a kind the cluster does not serve

- **WHEN** a caller requests the `object` of a kind the cluster does not serve
- **THEN** the response is `403` with code `forbidden`

#### Scenario: The owner itself

- **WHEN** a caller allowed to read podinfo requests the `object` of ModuleInstance `default/podinfo` under
  `instances/default/podinfo`
- **THEN** the response is the ModuleInstance, without `spec.values`

#### Scenario: Another owner

- **WHEN** the same caller requests ModuleInstance `web/web` under `instances/default/podinfo`
- **THEN** the response is `403` with code `forbidden`
