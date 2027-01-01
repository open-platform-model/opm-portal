## Context

Evidence for what the controller writes: opm-controller PR 544 at `d8f68dba`,
`internal/status/conditions.go` and `internal/status/ownership.go` (the reasons),
`internal/reconcile/undo.go` (`reportLeft`), `internal/reconcile/dependencies.go` (`judgeOnly`, `mark`)
and `internal/reconcile/health.go`.

## Decisions

### An explanation belongs to a condition type and a reason
`DependencyNotHealthy` stands at `Reconciling` and, before the first install, at `Ready`: the package
waits. It also stands at `Drifted=Unknown`: nothing is compared. One sentence for both would be vague in
each place. `Explain` therefore takes the condition type too. A row for a type wins over the row for the
reason, and only `Drifted`/`DependencyNotHealthy` has one. A full table by type was the other option: it
repeats the rows of `Ready` and `Stalled`, which carry the same reason in every failure.

### The Applied card looks at Ready, Stalled and Reconciling
The applied state is read from these three, so its reason is always the reason of one of them. The card
looked through all conditions and took the first with that reason, which could be `Drifted`.

### WatchForbidden is information, not a fault
Nothing differs, and changes are still found, only later. So the tone is `informational`, like
`Drifted=True`, and the applied state does not change.

### The next step of a failed Job names a changed Job
A Job with `ttlSecondsAfterFinished` that is gone counts as finished, and the controller does not create
it again while the render is the same. So "delete the Job" would not run it again. A render with another
Job does.

## Interface

```go
// Explain returns the explanation for a reason at a condition of the given type.
func Explain(conditionType, reason string) (Explanation, bool)
```

```json
{"type": "Drifted", "status": "False", "reason": "WatchForbidden", "tone": "informational",
 "meaning": "...", "nextStep": "..."}
```

No new request, error case or grant.
