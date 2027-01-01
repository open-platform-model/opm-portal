package api

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

// TestConditionCarriesToneAndExplanation: a known reason brings its meaning,
// an unknown one brings none and keeps the controller's message.
func TestConditionCarriesToneAndExplanation(t *testing.T) {
	known := condition(health.Condition{Type: "Stalled", Status: metav1.ConditionTrue, Reason: "RenderFailed", Message: "boom"})
	if known.Tone != "abnormal" || known.Meaning == "" {
		t.Errorf("Stalled=True RenderFailed: tone %q meaning %q", known.Tone, known.Meaning)
	}
	unknown := condition(health.Condition{Type: "Shiny", Status: metav1.ConditionTrue, Reason: "NoSuchReason", Message: "as written"})
	if unknown.Tone != "unknown" || unknown.Meaning != "" || unknown.NextStep != "" || unknown.Message != "as written" {
		t.Errorf("unknown reason: %+v", unknown)
	}
}

// podinfoDrifted reads instance default/podinfo of F1 with a Drifted condition
// added, with the given status and reason, and returns the document and that
// condition.
func podinfoDrifted(t *testing.T, status, reason string) (v1.Instance, v1.Condition) {
	t.Helper()
	objs := loadF1(t)
	obj := readmodeltest.Find(t, objs, "ModuleInstance", "podinfo")
	conds, _, err := unstructured.NestedSlice(obj.Object, "status", "conditions")
	if err != nil {
		t.Fatal(err)
	}
	conds = append(conds, map[string]any{
		"type": "Drifted", "status": status, "reason": reason, "message": "as the controller wrote it",
		"lastTransitionTime": "2026-10-21T16:05:00Z", "observedGeneration": int64(1),
	})
	if err := unstructured.SetNestedSlice(obj.Object, conds, "status", "conditions"); err != nil {
		t.Fatal(err)
	}
	doc := decode[v1.Instance](t, newEnv(t, objs, readmodeltest.AllowAll).get(t, base+"/instances/default/podinfo"))
	if doc.Reconcile.State != "Applied" {
		t.Errorf("state %q, want Applied", doc.Reconcile.State)
	}
	for i := range doc.Conditions {
		if doc.Conditions[i].Type == "Drifted" {
			return doc, doc.Conditions[i]
		}
	}
	t.Fatal("the document has no Drifted condition")
	return doc, v1.Condition{}
}

func TestInstanceNotesAMissingRight(t *testing.T) {
	// Scenarios: A missing right to watch; A missing right to compare
	// Fails when: the condition is served with another tone, without its explanation, or not in the notes.
	for reason, status := range map[string]string{"WatchForbidden": "False", "DriftCheckForbidden": "Unknown"} {
		t.Run(reason, func(t *testing.T) {
			doc, c := podinfoDrifted(t, status, reason)
			if c.Tone != "informational" || c.Meaning == "" || c.NextStep == "" {
				t.Errorf("tone %q, meaning %q, next step %q; want informational and both texts", c.Tone, c.Meaning, c.NextStep)
			}
			if n := doc.Reconcile.Notes; len(n) != 1 || n[0].Type != "Drifted" || n[0].Reason != reason ||
				n[0].Tone != "informational" || n[0].Meaning != c.Meaning {
				t.Errorf("notes %+v; want the Drifted condition alone", n)
			}
		})
	}
}

func TestInstanceInSyncIsNoNote(t *testing.T) {
	// Scenario: Nothing differs
	// Fails when: Drifted=False/InSync is served with another tone than normal, or as a note.
	doc, c := podinfoDrifted(t, "False", "InSync")
	if c.Tone != "normal" {
		t.Errorf("tone %q, want normal", c.Tone)
	}
	if len(doc.Reconcile.Notes) != 0 {
		t.Errorf("notes %+v; want none", doc.Reconcile.Notes)
	}
}
