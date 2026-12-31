## Context

The controller (opm-controller PR 537, `api/v1alpha1/common_types.go`, `PruneStatus`) writes
`status.prune` on a ModulePackage and a ModuleInstance: `value`, a boolean, `from`, one of `Spec`, `Namespace` and
`Default`, and a `message` only for a value of the annotation that is not allowed. A "no" wins,
wherever it is set, so `spec.prune: true` and a reported `false` can stand side by side.

## Decisions

### Show the report, never work it out
The portal MUST take the value from `status.prune` only. The controller alone knows its launch
parameter, and a second copy of its rule could disagree with it. The report can be older than a
change of the package for a moment. Reading the namespace instead was the other option: it needs a
new read and still misses the parameter.

### An incomplete report is no report
The read model serves `effectivePrune` only when `value` is a boolean and `from` is a non-empty
string. Both are required in the controller's schema, so half a report is of a form that the portal
does not know, and the page falls back to `spec.prune`.

### `from` is open
A word that the portal does not know is served as written, and the page shows it with "(unknown)".

### The page names the package's own word only when it differs
Always naming both would repeat the same word on nearly every page. A "no" wins, so only a "no" of the
namespace overrules what a package says. With `Spec`, `Default`, or a "yes" of the namespace, a
difference means that the package was changed and the controller has not looked yet, and the line says
"now". This chooses words only: the value stays the reported one.

### An instance shows the line only when the controller decided
The controller writes no decision for an instance that the CLI owns, and clears the last one after a
move to the CLI. Until it has looked, that one still stands in the status. The read model therefore serves none when the owner is `cli`. The page of
an instance never showed `spec.prune`, so without a decision it stays as it was, while the page of a
package falls back to `spec.prune`.

### The message is controller text
`message` names the annotation, its value and the namespace. Local mode shows it as written. In-cluster
mode omits it from `effectivePrune` and from the raw object, like every other message of the controller
(portal:D8:R5). `value` and `from` stay.

## Interface

```go
// EffectivePrune is status.prune of a package or an instance.
type EffectivePrune struct {
	Value   bool   `json:"value"`
	From    string `json:"from"`
	Message string `json:"message,omitempty"`
}
```

```json
{"kind": "Package", "prune": true, "effectivePrune": {"value": false, "from": "Namespace"}}
```

No new request, error case or grant: the field rides the documents that carry `prune`.
