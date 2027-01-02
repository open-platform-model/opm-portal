package health

import (
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// AppliedState is what the controller says it applied. It is its own axis and
// never a health value: Ready=True means every apply succeeded, not that the
// workload runs (portal:D3).
type AppliedState string

// Applied states.
const (
	AppliedStateApplied           AppliedState = "Applied"
	AppliedStateReconciling       AppliedState = "Reconciling"
	AppliedStateFailed            AppliedState = "Failed"
	AppliedStateStalled           AppliedState = "Stalled"
	AppliedStateSuspended         AppliedState = "Suspended"
	AppliedStateManagedExternally AppliedState = "ManagedExternally"
	AppliedStateUnknown           AppliedState = "Unknown"
)

// IsFault reports whether the state is a failure a person should act on.
// ManagedExternally and Suspended are deliberate and neutral.
func (s AppliedState) IsFault() bool {
	return s == AppliedStateFailed || s == AppliedStateStalled
}

// Condition types and reasons the applied axis reads.
const (
	conditionReady              = "Ready"
	conditionReconciling        = "Reconciling"
	conditionStalled            = "Stalled"
	conditionActive             = "Active"
	conditionDrifted            = "Drifted"
	conditionContractsFulfilled = "ContractsFulfilled"
	conditionHealthy            = "Healthy"

	reasonManagedExternally = "ManagedExternally"
	reasonSuspended         = "Suspended"
	reasonDependentsRemain  = "DependentsRemain"
	reasonDeadline          = "ProgressDeadlineExceeded"
	reasonWatchForbidden    = "WatchForbidden"
	reasonCheckForbidden    = "DriftCheckForbidden"
	reasonDependencies      = "DependenciesNotReady"
	reasonDeleting          = "DeletionInProgress"
	reasonDeletionBlocked   = "DeletionBlocked"
	reasonDeletionNoAccount = "DeletionSAMissing"

	controllerGroup = "opmodel.dev"
)

// controllerKinds are the kinds whose conditions the applied axis knows.
var controllerKinds = map[string]bool{
	"ModuleInstance":          true,
	"ModulePackage":           true,
	"Platform":                true,
	"TransformerRegistration": true,
}

// Condition is one status condition as the controller wrote it.
type Condition struct {
	Type               string
	Status             metav1.ConditionStatus
	Reason             string
	Message            string
	LastTransitionTime time.Time
	ObservedGeneration int64
}

// Note is an informational condition shown beside the applied state. It
// never changes the state.
type Note = Condition

// Applied is a controller object's applied state and the condition that
// decided it.
type Applied struct {
	State   AppliedState
	Reason  string
	Message string
	// Since is the deciding condition's last transition; zero where no
	// condition records this state yet.
	Since time.Time
	// Retrying is set on a Failed state the controller is still retrying
	// (Reconciling=True beside Ready=False).
	Retrying bool
	// Notes are informational conditions: ContractsFulfilled=False on a
	// Platform, which is normal on a fresh install, Drifted=True, and
	// a Drifted that is not True because a right is missing.
	Notes []Note
}

// ReadApplied reads the applied state of a ModuleInstance, ModulePackage,
// Platform or TransformerRegistration from its conditions and spec. The
// first match wins: a CLI owner, suspension (except while the object is being
// deleted), Stalled, a Ready=False that only
// waits (Reconciling), any other Ready=False, Reconciling or Ready=Unknown, a Ready=True written for an older generation
// (Reconciling), Ready=True. Failure counters are never read: the drift
// counter climbs on healthy instances.
//
// For a TransformerRegistration the verdict from ReadRegistration, not this
// state, decides how the registration is shown: a blocked removal reads
// Stalled here, the same as a refusal, but its verdict is RemovalBlocked and
// it is never shown as refused (portal:D4:R7).
func ReadApplied(u *unstructured.Unstructured) Applied {
	if u == nil || u.GroupVersionKind().Group != controllerGroup || !controllerKinds[u.GetKind()] {
		return Applied{State: AppliedStateUnknown, Message: "not an OPM controller kind"}
	}
	conds := conditions(u)
	ready, hasReady := conds[conditionReady]
	stalled := conds[conditionStalled]
	reconciling := conds[conditionReconciling]
	notes := appliedNotes(conds)

	if state, ok := deliberateState(u, ready); ok {
		a := fromCondition(state, ready, notes)
		if ready.Reason != string(state) {
			// Somebody just chose it, and the condition is about what was before.
			a.Since = time.Time{}
		}
		return a
	}

	switch {
	case ready.Reason == reasonSuspended:
		// Nobody suspends it any more.
		return notLookedYet(u, ready, notes)
	case stalled.Status == metav1.ConditionTrue:
		return fromCondition(AppliedStateStalled, stalled, notes)
	case readyWaits(u, ready):
		return fromCondition(AppliedStateReconciling, ready, notes)
	case ready.Status == metav1.ConditionFalse:
		a := fromCondition(AppliedStateFailed, ready, notes)
		a.Retrying = reconciling.Status == metav1.ConditionTrue
		return a
	case reconciling.Status == metav1.ConditionTrue:
		return fromCondition(AppliedStateReconciling, reconciling, notes)
	case !hasReady:
		return Applied{State: AppliedStateUnknown, Message: "no Ready condition yet", Notes: notes}
	}
	return readyAlone(u, ready, notes)
}

// readyAlone is the state where only Ready, which did not fail, has a say.
func readyAlone(u *unstructured.Unstructured, ready Condition, notes []Condition) Applied {
	switch {
	case ready.Status == metav1.ConditionUnknown:
		return fromCondition(AppliedStateReconciling, ready, notes)
	case ready.Status == metav1.ConditionTrue && older(u, ready):
		return notLookedYet(u, ready, notes)
	case ready.Status == metav1.ConditionTrue:
		return fromCondition(AppliedStateApplied, ready, notes)
	}
	return fromCondition(AppliedStateUnknown, ready, notes)
}

// deliberateState reports a state a person chose: the CLI owns the object,
// or it is suspended. Both are neutral and win over every condition. A word
// about a suspension that is older than the spec does not count: whoever takes
// spec.suspend away would read that the namespace suspends the object. Nor does
// a suspension hold up a deletion: the controller looks at the deletion first.
func deliberateState(u *unstructured.Unstructured, ready Condition) (AppliedState, bool) {
	switch {
	case stringAt(u.Object, "spec", "owner") == "cli" || ready.Reason == reasonManagedExternally:
		return AppliedStateManagedExternally, true
	case ready.Reason == reasonDeleting || ready.Reason == reasonDeletionBlocked || ready.Reason == reasonDeletionNoAccount:
		return "", false
	case boolAt(u.Object, "spec", "suspend") || ready.Reason == reasonSuspended && !older(u, ready):
		return AppliedStateSuspended, true
	default:
		return "", false
	}
}

// readyWaits reports a Ready=False that is no fault of the object: it waits for
// a package it depends on, or its deletion goes on. A package that names a
// dependency in another namespace, which the controller refuses, waits for ever
// under the same reason, so that one stays a failure.
func readyWaits(u *unstructured.Unstructured, ready Condition) bool {
	if ready.Status != metav1.ConditionFalse {
		return false
	}
	switch ready.Reason {
	case reasonDeleting:
		return true
	case reasonDependencies:
		return !dependsElsewhere(u)
	}
	return false
}

// dependsElsewhere reports a spec.dependsOn that names an object of another
// namespace than the object's own.
func dependsElsewhere(u *unstructured.Unstructured) bool {
	raw, _, err := unstructured.NestedSlice(u.Object, "spec", "dependsOn")
	if err != nil {
		return false
	}
	for _, d := range raw {
		if m, ok := d.(map[string]any); ok {
			if ns := stringAt(m, "namespace"); ns != "" && ns != u.GetNamespace() {
				return true
			}
		}
	}
	return false
}

// older reports a condition written for an older generation than the object's.
// One without observedGeneration is not judged.
func older(u *unstructured.Unstructured, c Condition) bool {
	return c.ObservedGeneration > 0 && c.ObservedGeneration < u.GetGeneration()
}

// notLookedYet is the state after the spec changed, before the controller
// reports on it.
func notLookedYet(u *unstructured.Unstructured, ready Condition, notes []Note) Applied {
	a := fromCondition(AppliedStateReconciling, ready, notes)
	a.Since = time.Time{}
	a.Message = fmt.Sprintf("generation %d not reconciled yet; Ready=%s is for generation %d", u.GetGeneration(), ready.Status, ready.ObservedGeneration)
	return a
}

func fromCondition(state AppliedState, c Condition, notes []Note) Applied {
	return Applied{State: state, Reason: c.Reason, Message: c.Message, Since: c.LastTransitionTime, Notes: notes}
}

func appliedNotes(conds map[string]Condition) []Note {
	var notes []Note
	if c, ok := conds[conditionContractsFulfilled]; ok && c.Status == metav1.ConditionFalse {
		notes = append(notes, c)
	}
	if c, ok := conds[conditionDrifted]; ok && (c.Status == metav1.ConditionTrue || driftRightMissing(c)) {
		notes = append(notes, c)
	}
	return notes
}

// driftRightMissing reports a Drifted that is not True because a right is
// missing: the controller may not watch the objects, so it finds a change late,
// or the account may not do the comparison, so it finds none.
func driftRightMissing(c Condition) bool {
	return c.Type == conditionDrifted &&
		(c.Status == metav1.ConditionFalse && c.Reason == reasonWatchForbidden ||
			c.Status == metav1.ConditionUnknown && c.Reason == reasonCheckForbidden)
}

// conditions decodes status.conditions by type. A malformed entry is
// skipped: the axis then reports what is left, down to Unknown.
func conditions(u *unstructured.Unstructured) map[string]Condition {
	raw, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil || !found {
		return map[string]Condition{}
	}
	out := make(map[string]Condition, len(raw))
	for _, r := range raw {
		m, ok := r.(map[string]any)
		if !ok {
			continue
		}
		c := Condition{
			Type:    stringAt(m, "type"),
			Status:  metav1.ConditionStatus(stringAt(m, "status")),
			Reason:  stringAt(m, "reason"),
			Message: stringAt(m, "message"),
		}
		if c.Type == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, stringAt(m, "lastTransitionTime")); err == nil {
			c.LastTransitionTime = t
		}
		if g, found, err := unstructured.NestedInt64(m, "observedGeneration"); err == nil && found {
			c.ObservedGeneration = g
		}
		out[c.Type] = c
	}
	return out
}

// Verdict is a TransformerRegistration's standing.
type Verdict string

// Registration verdicts.
const (
	VerdictAccepted       Verdict = "Accepted"
	VerdictRefused        Verdict = "Refused"
	VerdictPending        Verdict = "Pending"
	VerdictRemovalBlocked Verdict = "RemovalBlocked"
	VerdictUnknown        Verdict = "Unknown"
)

// Registration is a TransformerRegistration's acceptance, activation and
// verdict.
type Registration struct {
	// Accepted and Active come from status.accepted and status.active; an
	// absent field is false.
	Accepted bool
	Active   bool
	Verdict  Verdict
	// Reason and Message are the Ready condition's.
	Reason  string
	Message string
	// ActiveReason and ActiveMessage are the Active condition's, which
	// explain an accepted claim that is not active yet.
	ActiveReason  string
	ActiveMessage string
}

// ReadRegistration reads a TransformerRegistration's standing from its status
// fields, never from the Stalled and Ready pair alone: the same pair marks a
// refused claim and an accepted, active claim whose removal is blocked by
// dependents (portal:D4:R4/R7).
func ReadRegistration(u *unstructured.Unstructured) Registration {
	if u == nil || u.GroupVersionKind().Group != controllerGroup || u.GetKind() != "TransformerRegistration" {
		return Registration{Verdict: VerdictUnknown, Message: "not a TransformerRegistration"}
	}
	conds := conditions(u)
	ready, hasReady := conds[conditionReady]
	active := conds[conditionActive]
	r := Registration{
		Accepted:      boolAt(u.Object, "status", "accepted"),
		Active:        boolAt(u.Object, "status", "active"),
		Reason:        ready.Reason,
		Message:       ready.Message,
		ActiveReason:  active.Reason,
		ActiveMessage: active.Message,
	}
	switch {
	case ready.Reason == reasonDependentsRemain:
		r.Verdict = VerdictRemovalBlocked
	case r.Accepted:
		r.Verdict = VerdictAccepted
	case ready.Status == metav1.ConditionFalse:
		r.Verdict = VerdictRefused
	case ready.Status == metav1.ConditionUnknown:
		r.Verdict = VerdictPending
	case !hasReady:
		r.Verdict = VerdictUnknown
	default:
		// Ready=True without status.accepted contradicts the controller's
		// contract; say so instead of choosing.
		r.Verdict = VerdictUnknown
	}
	return r
}

// boolAt returns the bool at the field path, false when absent or not a bool.
func boolAt(obj map[string]any, fields ...string) bool {
	v, found, err := unstructured.NestedBool(obj, fields...)
	if err != nil || !found {
		return false
	}
	return v
}
