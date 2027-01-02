## Context

Evidence for what the controller writes: opm-controller PR 544 at `d8f68dba`, and at
`b3fbce38` for `NotTakenOver` and for suspended namespaces,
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
Nothing differed at the last check, and changes are still found, only later. So the tone is `informational`, like
`Drifted=True`, and the applied state does not change.

### DriftCheckForbidden is a note too
The account may not do the dry run, so changes are not found at all. That is the worse of the two missing
rights, and only the folded list showed it. The state stays, because the objects are applied. The card
shows the meaning and not the next step, and controller 1.6.1 writes this reason too, so the meaning
itself says what to do. `Drifted=Unknown` with another reason stays no note: at `DependencyNotHealthy` the
card says already that the package waits, and with
`ImpersonationFailed` the apply mostly fails and says so.

### The notes stand on the Applied card
The read API serves them beside the applied state, and no page drew them. One line for each, under the
sentence of the state, with the condition, its reason and its meaning. The next step stays in the list of
conditions, as for the state itself. Opening the list by default was the other option: it makes every
page long, also when nothing is to be said.

### The next step of a failed Job tells two kinds of Jobs apart
The controller creates a deleted Job again, for an instance and for a package. A Job with
`ttlSecondsAfterFinished` that is gone counts as finished, and is created again only when the render
changes it. Both were seen on a cluster. So "delete the Job" alone would be wrong for the second kind.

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
