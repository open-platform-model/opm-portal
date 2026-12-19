## Why

opm-controller now reports a Platform whose module is built on another `opmodel.dev/core` major
than the controller's kernel as `Ready=False` with its own reason, `CoreMajorMismatch`
(opm-controller PR 390, merged as `addab6af`). The portal's reason table has no row for it, so the
Platform page and the read API show the reason raw, with no meaning and no next step. The portal
spec requires a row for every reason that the controller writes into a condition.

Part of https://github.com/open-platform-model/.github/issues/46

## What Changes

- `internal/health` gets a row for `CoreMajorMismatch`, with a meaning and a next step:
  - Meaning: "A catalog or the platform module is built on another opmodel.dev/core major than the
    controller, so the controller refuses the platform."
  - Next step: "Pin a version of the module the message names that is built on the controller's
    core major, in spec.registry."
- The copied list of controller condition reasons in the tests of `internal/health` gains
  `CoreMajorMismatch`, and its comment names opm-controller `main` at `addab6af`.
- The `BuildFailed` row stays as it is: its text never named a core major mismatch.

SemVer: PATCH. The table only gains a row. No field, path or meaning of the read API changes.
On the 0.x line it ships as `fix(health)`, a patch release.

## User stories

- As a platform operator, I want the Platform page to explain `CoreMajorMismatch`, so that I know
  which pin to change to make the Platform ready again.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `health-evaluation`: the requirement that every controller condition reason has an explanation
  gains a scenario for `CoreMajorMismatch`.
- `web-ui`: the requirement that the status block names why Ready is not True lists
  `CoreMajorMismatch` among the Platform `Ready` reasons, with a scenario for it.

## Impact

- Packages: `internal/health` only. `internal/api` and `internal/ui` take the meaning and the next
  step from `health.Explain`, so the Platform page and the `meaning` and `nextStep` fields of a
  Platform condition show the new row with no other code edit. A test in `internal/ui` proves the
  status block shows the reason with its meaning and next step.
- API resources and UI pages: no new resource, field or page.
- Principle V: the change reads no new kind and reads as no new identity.
- Portal decisions: none changes, and `docs/DESIGN.md` gets no edit.

## Enhancement

None.
