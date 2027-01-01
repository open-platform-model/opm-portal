## 1. The new reasons and the note

Seam: health.Explain, health.ConditionTone and health.ReadApplied; the instance and package documents of the read API; the owner page
Evidence: none

- [ ] 1.1 `internal/health`: bring the copied lists of controller reasons up to opm-controller `d8f68dba`, and let the comparison with its source read every file of `internal/status`. Tests for the scenarios of the health-evaluation spec.
- [ ] 1.2 `internal/health`: `Explain` with the condition type, the rows, the next step of `DriftDetected`, the tone and the note of `WatchForbidden`.
- [ ] 1.3 `internal/api`: tests for the new scenarios of the read-api spec; pass the condition type to `Explain`.
- [ ] 1.4 `internal/ui`: a test for the new scenario of the web-ui spec; the sentence of the Applied card comes from `Ready`, `Stalled` or `Reconciling`.
- [ ] 1.5 Run `TestControllerReasonsMatchSource` with `OPM_CONTROLLER_SRC` set to opm-controller at `d8f68dba`.
- [ ] 1.6 `ROADMAP.md`: the change and "Last updated".
- [ ] 1.7 See each new reason on the page against a controller that reports it, and the page against controller 1.6.1.
- [ ] 1.8 `task check`, `task api:breaking` and `task cite-lint` are green. `task test:browser` fails in no test that passes on `main`.
