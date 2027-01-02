## 1. The new reasons and the note

Seam: health.Explain, health.ConditionTone and health.ReadApplied; the instance and package documents of the read API; the owner page
Evidence: none

- [x] 1.1 `internal/health`: bring the copied lists of controller reasons up to opm-controller `d8f68dba`, and let the comparison with its source read every file of `internal/status`. Tests for the scenarios of the health-evaluation spec.
- [x] 1.2 `internal/health`: `Explain` with the condition type, the rows, the next step of `DriftDetected`, the tone and the note of `WatchForbidden`.
- [x] 1.3 `internal/api`: tests for the new scenarios of the read-api spec; pass the condition type to `Explain`.
- [x] 1.4 `internal/ui`: a test for the new scenario of the web-ui spec; the sentence of the Applied card comes from `Ready`, `Stalled` or `Reconciling`.
- [x] 1.5 `internal/ui`: tests for the two scenarios of the notes, then the notes on the Applied card.
- [x] 1.6 Run `TestControllerReasonsMatchSource` with `OPM_CONTROLLER_SRC` set to opm-controller at `d8f68dba`.
- [x] 1.7 `ROADMAP.md`: the change and "Last updated".
- [x] 1.8 See each new reason on the page against a controller that reports it, and the page against controller 1.6.1.
- [x] 1.11 `DriftCheckForbidden` as a note: tests in the three layers, then tone, note and sentence. See it on the page with the controller at `d8f68dba` and with 1.6.1.
- [x] 1.9 `task check`, `task api:breaking` and `task cite-lint` are green. `task test:browser` fails in no test that passes on `main`.
- [x] 1.12 The texts hold for an app that its namespace suspends: nothing goes back and nothing is looked for. See it on the page with the controller at `b3fbce38`.
- [x] 1.10 See `NotTakenOver` on the page against a controller that reports it, and run `TestControllerReasonsMatchSource` against that controller.
