## ADDED Requirements

### Requirement: The check of the manifest names the account and the namespace
The test of the shipped manifest SHALL fail when the Deployment runs as another ServiceAccount than `opm-portal` or stands in another
namespace than `opm-portal`.

#### Scenario: Another account

- **WHEN** the Deployment names the ServiceAccount `default`, or none
- **THEN** the check says so

#### Scenario: Another namespace

- **WHEN** the Deployment stands in `kube-system`
- **THEN** the check says so
