## MODIFIED Requirements

### Requirement: The status block names why Ready is not True
The status block SHALL show the `Ready` reason (`BuildFailed`, `CoreMajorMismatch`, `GenerateFailed`,
`ContractCollisions`, `OverSubscribedContracts`, `ComparablePredicates`) when `Ready` is not `True`,
linking to its condition with the meaning, next step and message. Source: portal:D4:R4/R7,
portal:D3:R8, portal:D17, portal:D9:R2/R4, portal:D19:R3/R5.

#### Scenario: The Ready reason
- **WHEN** the Platform's `Ready` is not `True`
- **THEN** the status block shows the `Ready` reason, linking to its condition with the meaning, next step and message

#### Scenario: A Platform refused for a core major mismatch
- **WHEN** the Platform's `Ready` is `False` with the reason `CoreMajorMismatch`
- **THEN** the status block shows `CoreMajorMismatch`, linking to its condition with the meaning and the next step that the portal gives for that reason
