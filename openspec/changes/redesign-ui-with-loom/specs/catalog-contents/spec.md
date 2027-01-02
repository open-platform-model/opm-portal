## Purpose
Defines what the portal knows about the contents of OPM's own catalogs: for which versions, where it comes from, and what
the portal says about a catalog or a version that it does not know.

## ADDED Requirements

### Requirement: The portal knows the contents of OPM's catalogs
The portal SHALL hold, for each minor version of the catalogs of OPM that the documentation has from 4.5 on, each resource, trait and
blueprint with its full name, its sentence, the address of its page, and whether a provider has to bring it. It SHALL hold
them in the binary and SHALL fetch none of it while it runs.

#### Scenario: Without the internet

- **WHEN** the portal runs without a way to the internet and the Platform uses opm 4.11.0
- **THEN** the page of this catalog shows its 13 resources, 26 traits and 5 blueprints

### Requirement: A version is known or not
A version SHALL be known when the portal holds its minor version, whatever its patch is. A prerelease, a version that
cannot be read, and any other SHALL not be known. The portal SHALL never take the nearest version in its place.

#### Scenario: Another patch

- **WHEN** the Platform uses opm 4.6.3 and the data were made from 4.6.0
- **THEN** the version is known

#### Scenario: A version that is not there

- **WHEN** the Platform uses opm 5.99.0 or 5.0.0-rc.1
- **THEN** the version is not known, and no member is given

### Requirement: A contract is one member of a catalog in use
For a contract and the catalogs that the Platform uses, the portal SHALL find the one member that it is. When two of these
catalogs hold it, the member of the higher version SHALL count. A contract that none of them holds SHALL have no member.

#### Scenario: Two versions in use

- **WHEN** opm 4.11.0 and 5.0.0 are in use
- **THEN** `…/resources/container@v1beta1` is the member of 4.11 and `…/resources/container@v1beta2` the one of 5.0

### Requirement: The data come from signed bundles only
`task catalogs:update` SHALL write the data from the published documentation bundles of the catalog. It SHALL accept only a bundle that
docs-kit's publish workflow signed for the repository of the catalog. When one cannot be verified, or has a form that the task does not
know, it SHALL fail and leave the data as they were.

#### Scenario: Another signer

- **WHEN** a bundle has no signature of the workflow that is named in the configuration
- **THEN** the task fails and the file is unchanged

#### Scenario: Another form

- **WHEN** the data of a bundle name another schema than the one that the task knows
- **THEN** the task fails and names the schema

### Requirement: A weekly look finds a newer version
A workflow SHALL compare the data with the published bundles once a week. When they differ it SHALL open an issue that names the
task to run, unless that issue is open already. It SHALL have no right but to read the code and to write issues.

#### Scenario: A new minor version is out

- **WHEN** opm 5.1 is published and the portal does not hold it
- **THEN** the next run opens an issue, and the run after that opens no second one
