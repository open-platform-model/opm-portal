## 1. The CoreMajorMismatch row

Seam: health.Explain, through the existing tests of internal/health
Evidence: none

- [ ] 1.1 In `internal/health/reasons_test.go`, add `CoreMajorMismatch` after `BuildFailed` to the copied list of controller condition reasons, and name opm-controller `main` at `addab6af` in its comment. Add a test that covers the scenario "Platform refused for a core major mismatch".
- [ ] 1.2 In `internal/health/reasons.go`, add the `CoreMajorMismatch` row after `BuildFailed` in the Platform group, with the meaning and the next step of the proposal.
- [ ] 1.3 Run `TestControllerReasonsMatchSource` with `OPM_CONTROLLER_SRC` set to an opm-controller checkout at `addab6af` or later, and confirm that it passes.
- [ ] 1.4 In `ROADMAP.md`, add the change to "Also merged" and update "Last updated".
- [ ] 1.5 `task check` is green.
