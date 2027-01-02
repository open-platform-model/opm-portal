## MODIFIED Requirements

### Requirement: The security page states that Secret data and spec.values are never read

The security page SHALL state that the portal never reads Secret data and serves no instance's or
package's `spec.values` and no settings of earlier versions that an instance records, and that
values a module renders into a non-Secret object stay readable to anyone who may read that object,
in the portal as in `kubectl`. Source: portal:D8:R4/R7.

#### Scenario: A reader asks whether a password set in values is safe

- **WHEN** a reader looks up whether the portal can show a password they passed in values
- **THEN** the security page says the instance's values are never shown, those of earlier versions
  included, and that a value the module rendered into a ConfigMap or a container's environment is
  readable to anyone who may read that object
