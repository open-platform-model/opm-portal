# Decisions

The context tool printed this file from the log. Do not edit it: the next print writes it again.

## Least confident

### Layout: where does the row and the copy entry go?

> Row after BuildFailed in the Platform group of reasons.go; CoreMajorMismatch after BuildFailed in controllerConditionReasons; the copy comment names opm-controller main addab6af

**Doubt:** The next-step wording names spec.registry; if the Platform field that pins a catalog version is named otherwise for a reader, the text misleads.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| What does the CoreMajorMismatch row tell the reader? | Meaning and next step from the controller docs | agent |
| Does the change also reword the BuildFailed row, now that a core major mismatch no longer reports BuildFailed? | Leave BuildFailed as it is | agent |
| Track: is this an enhancement of the opm-enhancements store, and which tracking item is it part of? | One change in opm-portal, part of open-platform-model/.github#46 | rule |

### What does the CoreMajorMismatch row tell the reader?

> Meaning and next step from the controller docs

**Why:** The table rule gives a next step where a person can act, and the controller docs name the fix: pin a build of the named module on the controller's core major. Meaning: 'A catalog or the platform module is built on another opmodel.dev/core major than the controller, so the controller refuses the platform.' Next step: 'Pin a version of the module the message names that is built on the controller's core major, in spec.registry.'

**Not chosen:**

- Meaning only: Leaves the reader with no fix, though a person can act

---

### Does the change also reword the BuildFailed row, now that a core major mismatch no longer reports BuildFailed?

> Leave BuildFailed as it is

**Why:** The portal's BuildFailed text names an unresolved catalog and unreadable contracts, and never named a core mismatch, so it stays true after PR 390.

**Not chosen:**

- Reword BuildFailed: Changes a row the idea does not name

---

### Track: is this an enhancement of the opm-enhancements store, and which tracking item is it part of?

> One change in opm-portal, part of open-platform-model/.github#46

**Why:** Work of several repos that is no enhancement is a workspace run with a tracking item, and the owner named the item in the idea, so the proposal ends its Why with Part of https://github.com/open-platform-model/.github/issues/46.

**Not chosen:**

- An enhancement entry: The work is one row in one repo

### Critical behaviours

No behaviour of this change is marked as critical.

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which parts does the change touch? | The reason table of internal/health and its copied controller reason list | agent |
| Seam of the reason table | health.Explain, through the existing tests of internal/health | agent |

### Which parts does the change touch?

> The reason table of internal/health and its copied controller reason list

**Why:** The UI and the read API take meaning and nextStep from health.Explain, so one row reaches both with no other edit.

**Not chosen:**

- Also the UI or the API: Both render the table through health.Explain and list no reason

---

### Seam of the reason table

> health.Explain, through the existing tests of internal/health

**Why:** TestExplain_EveryControllerReasonHasARow fails once CoreMajorMismatch joins the copied list, and TestControllerReasonsMatchSource proves the copy against an opm-controller checkout. The repo tests the table at this seam only. No outside system: the controller source is a local checkout named by OPM_CONTROLLER_SRC.

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Layout: where does the row and the copy entry go? | Row after BuildFailed in the Platform group of reasons.go; CoreMajorMismatch after BuildFailed in controllerConditionReasons; the copy comment names opm-controller main addab6af | agent |
| How does the change meet the spec rule, given that the requirement already covers every reason? | Modify the requirement with a scenario for CoreMajorMismatch | agent |

### Layout: where does the row and the copy entry go?

> Row after BuildFailed in the Platform group of reasons.go; CoreMajorMismatch after BuildFailed in controllerConditionReasons; the copy comment names opm-controller main addab6af

**Why:** The controller declares the constant right after BuildFailedReason, and the list comment records the controller commit it was copied at.

---

### How does the change meet the spec rule, given that the requirement already covers every reason?

> Modify the requirement with a scenario for CoreMajorMismatch

**Why:** The API and the Platform page gain a meaning and a next step for a new reason, which is observable; a scenario names it, and invents no requirement.

**Not chosen:**

- skip_specs, no delta: The portal gains an observable explanation, so behaviour changes

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| The cut of the change | One slice: S1 adds CoreMajorMismatch to the copied list (test red), then the row (green) | agent |

### The cut of the change

> One slice: S1 adds CoreMajorMismatch to the copied list (test red), then the row (green)

**Why:** A change of one slice is not cut: one row and one list entry, proven at the health.Explain seam.
