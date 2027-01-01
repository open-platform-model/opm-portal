## 1. The prune decision of a package

- [x] 1.1 `internal/readmodel`: tests for the scenarios of the read-model spec, then `PackageItem.EffectivePrune`.
- [x] 1.2 `api/v1alpha1`, `internal/api`, `openapi/v1alpha1.yaml`: tests for the scenarios of the read-api spec, then the field on `Package` and `PackageSummary`.
- [x] 1.3 `internal/ui`: tests for the scenarios of the web-ui spec, then the line and its explanation. Update the golden files and read their diff.
- [x] 1.4 `docs/site/reference/portal/read-api.md`: a row for `effectivePrune`.
- [x] 1.5 `ROADMAP.md`: the change and "Last updated".
- [x] 1.6 See each value and each source on the page against a controller that reports `status.prune`, and the page against controller 1.6.0.
- [x] 1.7 `task check`, `task api:breaking`, and `task docs:bundle:check` are green. `task test:browser` fails in no test that passes on `main`.

## 2. Instances, and the message about a wrong value

- [x] 2.1 `internal/readmodel`: tests for the new scenarios of the read-model spec, then `Prune` and `EffectivePrune` of an instance, and the message.
- [x] 2.2 `api/v1alpha1`, `internal/api`, `openapi/v1alpha1.yaml`: tests for the new scenarios of the read-api spec, then the fields, and the message omitted in in-cluster mode, also from the raw object.
- [x] 2.3 `internal/ui`: tests for the new scenarios of the web-ui spec, then the line of an instance and the message on both pages. Update the golden files and read their diff.
- [x] 2.4 `docs/site/reference/portal/read-api.md` and `ROADMAP.md`.
- [x] 2.5 See both pages against a controller that reports `status.prune`, and against controller 1.6.0.
- [x] 2.6 `task check`, `task api:breaking` and `task docs:bundle:check` are green. `task test:browser` fails in no test that passes on `main`.
