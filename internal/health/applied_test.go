package health

import (
	"reflect"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestReadApplied_Captured(t *testing.T) {
	tests := []struct {
		file     string
		index    int
		want     AppliedState
		reason   string
		retrying bool
		notes    []string
	}{
		{"mi-podinfo-healthy.yaml", 0, AppliedStateApplied, "ReconciliationSucceeded", false, nil},
		// One minute after the image break: the controller still says applied.
		{"mi-podinfo-image-broken.yaml", 0, AppliedStateApplied, "ReconciliationSucceeded", false, nil},
		{"mi-cert-manager-phase3-healthy.yaml", 0, AppliedStateApplied, "ReconciliationSucceeded", false, nil},
		{"mi-backup-consumer-ready.yaml", 0, AppliedStateApplied, "ReconciliationSucceeded", false, nil},
		{"mi-apply-failed.yaml", 0, AppliedStateFailed, "ApplyFailed", true, nil},
		{"mi-cli-owned.yaml", 0, AppliedStateManagedExternally, "ManagedExternally", false, nil},
		{"mp-source-not-ready.yaml", 0, AppliedStateFailed, "SourceNotReady", true, nil},
		{"platform-fresh.yaml", 0, AppliedStateApplied, "Generated", false, []string{"UnfulfilledContracts"}},
		{"platform-registration-entry.yaml", 0, AppliedStateApplied, "Generated", false, []string{"UnfulfilledContracts"}},
		{"treg-catalog-unresolved.yaml", 0, AppliedStateStalled, "CatalogUnresolved", false, nil},
		{"treg-accepted-active.yaml", 0, AppliedStateApplied, "Accepted", false, nil},
		// Refusals and a blocked removal all read Stalled; only the
		// registration verdict tells them apart (TestReadRegistration_Captured).
		{"treg-refusals.yaml", 0, AppliedStateStalled, "ProvidesMismatch", false, nil},
		{"treg-refusals.yaml", 1, AppliedStateStalled, "ProviderMismatch", false, nil},
		{"treg-removal-blocked.yaml", 0, AppliedStateStalled, "DependentsRemain", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.file+"/"+tt.reason, func(t *testing.T) {
			got := ReadApplied(loadCapture(t, tt.file)[tt.index])
			if got.State != tt.want || got.Reason != tt.reason || got.Retrying != tt.retrying {
				t.Fatalf("got %+v, want %s/%s retrying=%v", got, tt.want, tt.reason, tt.retrying)
			}
			if got.Since.IsZero() {
				t.Errorf("since not set")
			}
			var notes []string
			for _, n := range got.Notes {
				notes = append(notes, n.Reason)
			}
			if !reflect.DeepEqual(notes, tt.notes) {
				t.Errorf("notes %v, want %v", notes, tt.notes)
			}
		})
	}
}

func TestReadApplied_NeverHealthAndNotAFault(t *testing.T) {
	if AppliedStateManagedExternally.IsFault() || AppliedStateSuspended.IsFault() || AppliedStateApplied.IsFault() {
		t.Error("neutral states reported as faults")
	}
	if !AppliedStateFailed.IsFault() || !AppliedStateStalled.IsFault() {
		t.Error("failures not reported as faults")
	}
}

// controllerObject builds a ModuleInstance with the given conditions and spec.
func controllerObject(kind string, spec map[string]any, conds ...map[string]any) *unstructured.Unstructured {
	raw := make([]any, 0, len(conds))
	for _, c := range conds {
		if _, ok := c["lastTransitionTime"]; !ok {
			c["lastTransitionTime"] = "2026-10-04T13:41:11Z"
		}
		raw = append(raw, c)
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1",
		"kind":       kind,
		"metadata":   map[string]any{"name": "x", "namespace": "ns"},
		"spec":       spec,
		"status":     map[string]any{"conditions": raw},
	}}
}

func cond(typ, status, reason string) map[string]any {
	return map[string]any{"type": typ, "status": status, "reason": reason, "message": reason + " message"}
}

// TestReadApplied_ASuspensionThatIsOver: the controller has not looked since
// spec.suspend was taken away, so its old word does not say who suspends.
func TestReadApplied_ASuspensionThatIsOver(t *testing.T) {
	old := cond("Ready", "False", "Suspended")
	old["observedGeneration"] = int64(6)
	for name, tc := range map[string]struct {
		generation int64
		spec       map[string]any
		want       AppliedState
	}{
		"resumed":                   {7, map[string]any{"suspend": false}, AppliedStateReconciling},
		"the namespace suspends it": {6, map[string]any{"suspend": false}, AppliedStateSuspended},
		"changed while suspended":   {7, map[string]any{"suspend": true}, AppliedStateSuspended},
	} {
		obj := controllerObject("ModuleInstance", tc.spec, old)
		obj.SetGeneration(tc.generation)
		got := ReadApplied(obj)
		if got.State != tc.want {
			t.Errorf("%s: the state is %s, want %s", name, got.State, tc.want)
		}
		if resumed := tc.want == AppliedStateReconciling; resumed != (got.Message == "generation 7 not reconciled yet; Ready=False is for generation 6") {
			t.Errorf("%s: the message is %q", name, got.Message)
		}
	}
}

// TestReadApplied_AStateHasOnlyATimeOfItsOwn: the time of a condition is not
// the one of a state that the condition does not record yet.
func TestReadApplied_AStateHasOnlyATimeOfItsOwn(t *testing.T) {
	old := cond("Ready", "True", "ReconciliationSucceeded")
	old["observedGeneration"] = int64(1)
	for name, tc := range map[string]struct {
		spec  map[string]any
		ready map[string]any
		want  AppliedState
		timed bool
	}{
		"just suspended":     {map[string]any{"suspend": true}, old, AppliedStateSuspended, false},
		"suspended":          {map[string]any{"suspend": true}, cond("Ready", "False", "Suspended"), AppliedStateSuspended, true},
		"just taken over":    {map[string]any{"owner": "cli"}, old, AppliedStateManagedExternally, false},
		"managed by the CLI": {map[string]any{"owner": "cli"}, cond("Ready", "Unknown", "ManagedExternally"), AppliedStateManagedExternally, true},
		"just changed":       {nil, old, AppliedStateReconciling, false},
		"applied":            {nil, cond("Ready", "True", "ReconciliationSucceeded"), AppliedStateApplied, true},
	} {
		obj := controllerObject("ModuleInstance", tc.spec, tc.ready)
		obj.SetGeneration(2)
		if got := ReadApplied(obj); got.State != tc.want || got.Since.IsZero() == tc.timed {
			t.Errorf("%s: %s since %s, want %s with a time: %t", name, got.State, got.Since, tc.want, tc.timed)
		}
	}
}

func TestReadApplied_Synthetic(t *testing.T) {
	tests := []struct {
		name   string
		obj    *unstructured.Unstructured
		want   AppliedState
		reason string
	}{
		{"stalled", controllerObject("ModuleInstance", nil, cond("Stalled", "True", "ImpersonationFailed"), cond("Ready", "False", "ImpersonationFailed")), AppliedStateStalled, "ImpersonationFailed"},
		{"suspended by spec", controllerObject("ModulePackage", map[string]any{"suspend": true}, cond("Ready", "True", "ReconciliationSucceeded")), AppliedStateSuspended, "ReconciliationSucceeded"},
		{"suspended by reason", controllerObject("ModuleInstance", nil, cond("Ready", "False", "Suspended")), AppliedStateSuspended, "Suspended"},
		{"reconciling", controllerObject("ModuleInstance", nil, cond("Reconciling", "True", "Progressing"), cond("Ready", "Unknown", "Progressing")), AppliedStateReconciling, "Progressing"},
		{"ready unknown alone", controllerObject("TransformerRegistration", nil, cond("Ready", "Unknown", "ProviderInventoryPending")), AppliedStateReconciling, "ProviderInventoryPending"},
		{"cli owner without conditions", controllerObject("ModuleInstance", map[string]any{"owner": "cli"}), AppliedStateManagedExternally, ""},
		{"no conditions", controllerObject("ModuleInstance", nil), AppliedStateUnknown, ""},
		{"unknown kind", controllerObject("Widget", nil, cond("Ready", "True", "Fine")), AppliedStateUnknown, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ReadApplied(tt.obj)
			if got.State != tt.want || got.Reason != tt.reason {
				t.Fatalf("got %+v, want %s/%s", got, tt.want, tt.reason)
			}
		})
	}
}

// Between a spec edit and the controller's next reconcile, Ready=True still
// describes the previous generation.
func TestReadApplied_StaleReadyIsReconciling(t *testing.T) {
	obj := loadCapture(t, "mi-podinfo-image-broken.yaml")[0]
	obj.SetGeneration(obj.GetGeneration() + 1)
	got := ReadApplied(obj)
	if got.State != AppliedStateReconciling || got.Reason != "ReconciliationSucceeded" {
		t.Fatalf("got %+v, want Reconciling", got)
	}
	// A condition without observedGeneration cannot be judged stale.
	synthetic := controllerObject("ModuleInstance", nil, cond("Ready", "True", "ReconciliationSucceeded"))
	synthetic.SetGeneration(3)
	if got := ReadApplied(synthetic); got.State != AppliedStateApplied {
		t.Fatalf("without observedGeneration got %+v, want Applied", got)
	}
}

// The registration verdict, not the applied state, tells a refusal from a
// blocked removal: both are Stalled on the applied axis.
func TestRegistrationVerdictSeparatesWhatAppliedCannot(t *testing.T) {
	refused := loadCapture(t, "treg-refusals.yaml")[0]
	blocked := loadCapture(t, "treg-removal-blocked.yaml")[0]
	if ReadApplied(refused).State != ReadApplied(blocked).State {
		t.Fatal("expected both registrations Stalled on the applied axis")
	}
	if ReadRegistration(refused).Verdict != VerdictRefused || ReadRegistration(blocked).Verdict != VerdictRemovalBlocked {
		t.Fatal("verdicts do not separate a refusal from a blocked removal")
	}
}

func TestReadApplied_DriftIsANote(t *testing.T) {
	got := ReadApplied(controllerObject("ModuleInstance", nil, cond("Ready", "True", "ReconciliationSucceeded"), cond("Drifted", "True", "DriftDetected")))
	if got.State != AppliedStateApplied || len(got.Notes) != 1 || got.Notes[0].Reason != "DriftDetected" {
		t.Fatalf("got %+v", got)
	}
}

// A Drifted that is not True is a note only when a right is missing, and it
// never changes the state.
func TestReadApplied_AMissingRightIsANote(t *testing.T) {
	// Scenarios: The controller may not watch the objects; The account may not do the comparison; Nothing differs
	// Fails when: WatchForbidden or DriftCheckForbidden is no note, any other Drifted that is not True is one, or one of them moves the state.
	ready := func() map[string]any { return cond("Ready", "True", "ReconciliationSucceeded") }
	tests := []struct {
		name  string
		obj   *unstructured.Unstructured
		state AppliedState
		notes []string
	}{
		{"may not watch", controllerObject("ModuleInstance", nil, ready(), cond("Drifted", "False", "WatchForbidden")), AppliedStateApplied, []string{"WatchForbidden"}},
		{"may not watch, package", controllerObject("ModulePackage", nil, ready(), cond("Drifted", "False", "WatchForbidden")), AppliedStateApplied, []string{"WatchForbidden"}},
		{"may not watch, failed", controllerObject("ModuleInstance", nil, cond("Ready", "False", "ApplyFailed"), cond("Drifted", "False", "WatchForbidden")), AppliedStateFailed, []string{"WatchForbidden"}},
		{"may not compare", controllerObject("ModuleInstance", nil, ready(), cond("Drifted", "Unknown", "DriftCheckForbidden")), AppliedStateApplied, []string{"DriftCheckForbidden"}},
		{"identity refused", controllerObject("ModuleInstance", nil, ready(), cond("Drifted", "Unknown", "ImpersonationFailed")), AppliedStateApplied, nil},
		{"nothing differs", controllerObject("ModuleInstance", nil, ready(), cond("Drifted", "False", "InSync")), AppliedStateApplied, nil},
		{"nothing compared", controllerObject("ModulePackage", nil, ready(), cond("Reconciling", "True", "DependencyNotHealthy"), cond("Drifted", "Unknown", "DependencyNotHealthy")), AppliedStateReconciling, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ReadApplied(tt.obj)
			if got.State != tt.state {
				t.Errorf("state %s, want %s", got.State, tt.state)
			}
			var notes []string
			for _, n := range got.Notes {
				notes = append(notes, n.Reason)
			}
			if !reflect.DeepEqual(notes, tt.notes) {
				t.Errorf("notes %v, want %v", notes, tt.notes)
			}
		})
	}
}

// Something that waits for another package, or whose deletion goes on, has no
// fault of its own.
func TestReadApplied_WhatWaitsOrGoesAwayIsOnItsWay(t *testing.T) {
	// Scenarios: A package that waits for another one; An app that is being deleted
	// Fails when: one of the two reasons reads Failed for a kind, or loses its reason, its message or its time, or is marked as retrying.
	since := time.Date(2026, 10, 4, 13, 41, 11, 0, time.UTC)
	for _, kind := range []string{"ModuleInstance", "ModulePackage", "Platform", "TransformerRegistration"} {
		for _, reason := range []string{"DependenciesNotReady", "DeletionInProgress"} {
			for name, more := range map[string][]map[string]any{
				"alone":                    nil,
				"with Reconciling=True":    {cond("Reconciling", "True", reason)},
				"with another reconciling": {cond("Reconciling", "True", "Progressing")},
			} {
				t.Run(kind+"/"+reason+"/"+name, func(t *testing.T) {
					conds := append([]map[string]any{cond("Ready", "False", reason)}, more...)
					got := ReadApplied(controllerObject(kind, nil, conds...))
					if got.State != AppliedStateReconciling || got.State.IsFault() {
						t.Errorf("state %s (a fault: %v), want %s", got.State, got.State.IsFault(), AppliedStateReconciling)
					}
					if got.Reason != reason || got.Message != reason+" message" || !got.Since.Equal(since) {
						t.Errorf("reason %q, message %q, since %v, want those of the Ready condition", got.Reason, got.Message, got.Since)
					}
					if got.Retrying {
						t.Error("marked as retrying, and nothing failed")
					}
				})
			}
		}
	}
}

// A package that depends on one of another namespace waits for ever, under the
// same reason, because the controller refuses it.
func TestReadApplied_ADependencyThatIsNotSupportedIsAFault(t *testing.T) {
	// Scenario: A dependency that is not supported
	// Fails when: such a package reads as on its way, or one that names its own namespace reads as failed.
	for namespace, want := range map[string]AppliedState{"": AppliedStateReconciling, "pkg": AppliedStateReconciling, "other": AppliedStateFailed} {
		u := controllerObject("ModulePackage", map[string]any{"dependsOn": []any{
			map[string]any{"name": "first"}, map[string]any{"name": "database", "namespace": namespace},
		}}, cond("Ready", "False", "DependenciesNotReady"))
		u.SetNamespace("pkg")
		if got := ReadApplied(u); got.State != want {
			t.Errorf("namespace %q: state %s, want %s", namespace, got.State, want)
		}
	}
}

// The reasons that are no fault come after everything that reads before a
// failed Ready condition, and no other reason goes with them.
func TestReadApplied_OnlyAWaitIsOnItsWay(t *testing.T) {
	// Scenarios: A deletion that does not end; CLI-owned instance; Apply failed and retrying; Package without a source
	// Fails when: a waiting reason hides a suspension, a CLI owner or a stall, or another reason of Ready=False is no longer a failure.
	suspend := map[string]any{"suspend": true}
	tests := []struct {
		name string
		obj  *unstructured.Unstructured
		want AppliedState
	}{
		{"suspended while it waits", controllerObject("ModulePackage", suspend, cond("Ready", "False", "DependenciesNotReady")), AppliedStateSuspended},
		{"suspended, and deleted since", controllerObject("ModuleInstance", suspend, cond("Ready", "False", "DeletionInProgress"), cond("Reconciling", "True", "DeletionInProgress")), AppliedStateReconciling},
		{"suspended, and its deletion does not end", controllerObject("ModuleInstance", suspend, cond("Ready", "False", "DeletionBlocked"), cond("Stalled", "True", "DeletionBlocked")), AppliedStateStalled},
		{"suspended, and its deletion lacks the account", controllerObject("ModulePackage", suspend, cond("Ready", "False", "DeletionSAMissing"), cond("Stalled", "True", "DeletionSAMissing")), AppliedStateStalled},
		{"the cli owns it", controllerObject("ModuleInstance", map[string]any{"owner": "cli"}, cond("Ready", "False", "DeletionInProgress")), AppliedStateManagedExternally},
		{"stalled while it waits", controllerObject("ModulePackage", nil, cond("Ready", "False", "DependenciesNotReady"), cond("Stalled", "True", "DependenciesNotReady")), AppliedStateStalled},
		{"a deletion that does not end", controllerObject("ModuleInstance", nil, cond("Ready", "False", "DeletionBlocked"), cond("Stalled", "True", "DeletionBlocked")), AppliedStateStalled},
		{"a blocked deletion before it is stalled", controllerObject("ModuleInstance", nil, cond("Ready", "False", "DeletionBlocked")), AppliedStateFailed},
		{"an apply that failed", controllerObject("ModuleInstance", nil, cond("Ready", "False", "ApplyFailed"), cond("Reconciling", "True", "DependenciesNotReady")), AppliedStateFailed},
		{"a source that is not ready", controllerObject("ModulePackage", nil, cond("Ready", "False", "SourceNotReady")), AppliedStateFailed},
		{"no reason", controllerObject("ModulePackage", nil, cond("Ready", "False", "")), AppliedStateFailed},
		{"an unknown kind", controllerObject("Widget", nil, cond("Ready", "False", "DependenciesNotReady")), AppliedStateUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ReadApplied(tt.obj); got.State != tt.want {
				t.Errorf("state %s, want %s", got.State, tt.want)
			}
		})
	}
}

func TestReadApplied_FailureCountersChangeNothing(t *testing.T) {
	for _, file := range []string{"mi-podinfo-image-broken.yaml", "mi-apply-failed.yaml", "mp-source-not-ready.yaml"} {
		t.Run(file, func(t *testing.T) {
			obj := loadCapture(t, file)[0]
			before := ReadApplied(obj)
			if err := unstructured.SetNestedMap(obj.Object, map[string]any{"reconcile": int64(99), "apply": int64(99), "drift": int64(99)}, "status", "failureCounters"); err != nil {
				t.Fatal(err)
			}
			if after := ReadApplied(obj); !reflect.DeepEqual(before, after) {
				t.Fatalf("failure counters changed the applied axis: %+v to %+v", before, after)
			}
		})
	}
}

func TestReadRegistration_Captured(t *testing.T) {
	tests := []struct {
		file             string
		index            int
		accepted, active bool
		verdict          Verdict
		reason           string
		activeReason     string
	}{
		{"treg-refusals.yaml", 0, false, false, VerdictRefused, "ProvidesMismatch", ""},
		{"treg-refusals.yaml", 1, false, false, VerdictRefused, "ProviderMismatch", ""},
		{"treg-catalog-unresolved.yaml", 0, false, false, VerdictRefused, "CatalogUnresolved", ""},
		{"treg-rendered-refused-beta5.yaml", 0, false, false, VerdictRefused, "CatalogUnresolved", ""},
		{"treg-accepted-active.yaml", 0, true, true, VerdictAccepted, "Accepted", "ProviderReady"},
		{"treg-removal-blocked.yaml", 0, true, true, VerdictRemovalBlocked, "DependentsRemain", "ProviderReady"},
	}
	for _, tt := range tests {
		t.Run(tt.file+"/"+tt.reason, func(t *testing.T) {
			got := ReadRegistration(loadCapture(t, tt.file)[tt.index])
			if got.Accepted != tt.accepted || got.Active != tt.active || got.Verdict != tt.verdict ||
				got.Reason != tt.reason || got.ActiveReason != tt.activeReason {
				t.Fatalf("got %+v", got)
			}
			if got.Message == "" {
				t.Error("message not carried")
			}
		})
	}
}

func TestReadRegistration_Synthetic(t *testing.T) {
	pending := controllerObject("TransformerRegistration", nil, cond("Ready", "Unknown", "ProviderInventoryPending"))
	if got := ReadRegistration(pending); got.Verdict != VerdictPending {
		t.Errorf("pending: %+v", got)
	}
	inactive := controllerObject("TransformerRegistration", nil, cond("Ready", "True", "Accepted"), cond("Active", "False", "ProviderNotReady"))
	inactive.Object["status"].(map[string]any)["accepted"] = true
	if got := ReadRegistration(inactive); got.Verdict != VerdictAccepted || got.Active || got.ActiveReason != "ProviderNotReady" {
		t.Errorf("accepted inactive: %+v", got)
	}
	if got := ReadRegistration(controllerObject("TransformerRegistration", nil)); got.Verdict != VerdictUnknown {
		t.Errorf("no conditions: %+v", got)
	}
	if got := ReadRegistration(controllerObject("ModuleInstance", nil)); got.Verdict != VerdictUnknown {
		t.Errorf("wrong kind: %+v", got)
	}
}

// The two axes of one captured moment disagree, and both are reported: the
// controller says applied while the workload is broken.
func TestAxesStayApart_ImageBreak(t *testing.T) {
	applied := ReadApplied(loadCapture(t, "mi-podinfo-image-broken.yaml")[0])
	health := Evaluate(inputFromCapture(t, "mi-podinfo-image-broken.yaml", "objects-podinfo-phase4-broken-1min.yaml"))
	if applied.State != AppliedStateApplied || health.Instance.State != Degraded {
		t.Fatalf("applied %s, health %s; want Applied and Degraded", applied.State, health.Instance.State)
	}
}
