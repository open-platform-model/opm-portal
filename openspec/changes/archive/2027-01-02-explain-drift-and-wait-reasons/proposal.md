## Why

The controller gets a setting, `spec.rollout.driftCorrection`, that reports or undoes changes made by
hand, and a package can wait until another one is healthy. It reports both with five new condition
reasons. The portal shows a reason that it does not know as a bare word. It also shows
`Drifted=False` as normal, so a missing right (`WatchForbidden`) reads as "all is well". And the next
step of `DriftDetected` says that the next reconcile reapplies the objects, which is not true.

Part of https://github.com/open-platform-model/.github/issues/57

## What Changes

- `JobFailed`, `DriftUndoGivenUp`, `InSync`, `WatchForbidden` and `DependencyNotHealthy` get a meaning
  and a next step.
- `NotTakenOver` gets them too: an instance was given from the CLI to the controller, and the cluster
  refuses the change of its objects. The controller gets this reason with the same issue.
- `DependencyNotHealthy` has two meanings. At `Reconciling` and `Ready` it says that the package waits.
  At `Drifted` it says that nothing is compared until the new version is applied.
- The next step of `DriftDetected` says that `spec.rollout.driftCorrection` decides whether a change
  goes back, and that the message names what changed. Nothing goes back while the app is suspended.
- `Suspended` says so too, and gets a next step: a namespace can suspend its apps since controller 1.8.0.
- `Drifted=False` with `WatchForbidden` has the tone `informational` and is one of the notes of the
  applied state. Every other `Drifted=False` stays `normal`.
- `Drifted=Unknown` with `DriftCheckForbidden`, the other missing right, has the same tone and is a note
  too. Its sentence says what to do, because controllers before this issue write it as well.
- The Applied card takes its sentence only from the conditions that decide the applied state. With one
  reason at two conditions it could show the wrong one.
- The Applied card shows the notes of the applied state, each with its reason and meaning. The list of
  conditions is folded, so a missing right or a change made by hand was not visible on the open page.
- Nine reasons that the controller wrote before and the portal did not know get a row: `ApplyRefused`,
  `DuplicateOwner`, `DeletionInProgress`, `DeletionBlocked`, `DiskRefused`, `WaitingForRender`,
  `ProviderUpgradeRefused`, `ProviderUpgradePending` and `IdentityChangeUnsettled`.

No field and no path of the read API changes, and the portal gets no control that writes.

SemVer: MINOR. New values of existing fields. On the 0.x line it ships as `feat(health)`.

## User stories

- As a platform operator, I want each new report to say what it means and what to do, so that I can
  act without the source of the controller.
- As a platform operator, I want to see that the controller lacks a right, so that I do not take
  "nothing differs" for "changes are noticed at once".

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `health-evaluation`: an explanation can depend on the condition type, and `WatchForbidden` and
  `DriftCheckForbidden` are notes.
- `read-api`: the tone of `Drifted=False` with `WatchForbidden` and of `Drifted=Unknown` with
  `DriftCheckForbidden`.
- `web-ui`: where the sentence of the Applied card comes from, and the notes on that card.

## Impact

- Packages: `internal/health`, `internal/api` and `internal/ui`. Pages: instance and package.
- Principle V: the change reads no new kind and reads as no new identity.
- Portal decisions: none changes, and `docs/DESIGN.md` gets no edit.

## Enhancement

None.
