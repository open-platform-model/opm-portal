## 1. Hide the settings of earlier versions

- [x] 1.1 Tests for the scenarios of this change in `internal/readmodel`, `internal/api`, `internal/ui` and `test/e2e/check-capture_test.sh`; they fail.
- [x] 1.2 `internal/readmodel/strip.go` removes `status.revisions[].values` from the kinds whose `spec.values` it removes; the comments that list what is withheld name it.
- [x] 1.3 `test/e2e/capture.sh`, `dump.sh` and `check-capture.sh` follow the same rule; `references/e2e-fixtures.md` names it.
- [x] 1.4 `docs/DESIGN.md`: portal:D8 gains R7 and names the list in its decision.
- [x] 1.5 `openapi/v1alpha1.yaml`, `docs/site/`, `README.md` and `ROADMAP.md` say it.
- [x] 1.6 `task check`, `task docs:bundle:check` and `task api:breaking` are green.
