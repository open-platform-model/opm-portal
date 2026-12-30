## 1. The prune decision of a package

- [ ] 1.1 `internal/readmodel`: tests for the scenarios of the read-model spec, then `PackageItem.EffectivePrune`.
- [ ] 1.2 `api/v1alpha1`, `internal/api`, `openapi/v1alpha1.yaml`: tests for the scenarios of the read-api spec, then the field on `Package` and `PackageSummary`.
- [ ] 1.3 `internal/ui`: tests for the scenarios of the web-ui spec, then the line and its explanation. Update the golden files and read their diff.
- [ ] 1.4 `docs/site/reference/portal/read-api.md`: a row for `effectivePrune`.
- [ ] 1.5 `ROADMAP.md`: the change and "Last updated".
- [ ] 1.6 See each value and each source on the page against a controller that reports `status.prune`, and the page against controller 1.6.0.
- [ ] 1.7 `task check`, `task api:breaking`, `task docs:bundle:check` and `task test:browser` are green.
