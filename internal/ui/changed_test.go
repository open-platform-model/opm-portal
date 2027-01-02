package ui

import (
	"net/http"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds what the lists say of an app that somebody changed by hand,
// and the words that its Controller state has beside those of installed_test.go.
// Which group an app is in stands in groupCases.

// The messages are those that the controller writes.
const (
	driftMessage   = "1 resource(s) drifted from desired state: Deployment default/podinfo-podinfo (.spec.replicas changed by kubectl)"
	givenUpMessage = "gave up putting 1 object(s) back: Deployment default/podinfo-podinfo (.spec.replicas changed by kubectl)"
	changedWords   = "Changed by hand"
	givenUpWords   = "A change by hand could not be put back"
)

// withCondition gives the instance or the package podinfo this condition, in
// place of the one of the same type.
func withCondition(t *testing.T, objs []*unstructured.Unstructured, kind, typ, status, reason, message string) []*unstructured.Unstructured {
	t.Helper()
	for _, o := range objs {
		if o.GetKind() != kind || o.GetName() != "podinfo" {
			continue
		}
		old, _, err := unstructured.NestedSlice(o.Object, "status", "conditions")
		if err != nil {
			t.Fatal(err)
		}
		conds := make([]any, 0, len(old)+1)
		for _, c := range old {
			if m, ok := c.(map[string]any); ok && m["type"] != typ {
				conds = append(conds, m)
			}
		}
		conds = append(conds, map[string]any{
			"type": typ, "status": status, "reason": reason, "message": message,
			"lastTransitionTime": "2026-10-21T16:05:00Z", "observedGeneration": o.GetGeneration(),
		})
		if err := unstructured.SetNestedSlice(o.Object, conds, "status", "conditions"); err != nil {
			t.Fatal(err)
		}
		return objs
	}
	t.Fatalf("the cluster has no %s podinfo", kind)
	return nil
}

// drifted gives the instance podinfo the condition Drifted.
func drifted(t *testing.T, objs []*unstructured.Unstructured, status, reason, message string) []*unstructured.Unstructured {
	t.Helper()
	return withCondition(t, objs, "ModuleInstance", "Drifted", status, reason, message)
}

// marked are the elements of n with this mark.
func marked(n *html.Node, mark string) []*html.Node {
	return descendants(n, func(e *html.Node) bool { return attr(e, "data-mark") == mark })
}

// rowOf is the row of Installed with this key.
func rowOf(t *testing.T, s *site, key string) appRow {
	t.Helper()
	for _, r := range appRows(t, s.get(t, "/installed").body) {
		if r.key == key {
			return r
		}
	}
	t.Fatalf("%s is not in the list", key)
	return appRow{}
}

// TestSomebodyScaledAnApp: Home counts it under its own group, which opens a
// list with exactly this app, and its two states stay as they were.
func TestSomebodyScaledAnApp(t *testing.T) {
	s := newSite(t, drifted(t, apitest.F1(t), "True", "DriftDetected", driftMessage), apitest.AllowAll)
	h := homeAt(t, s, "/")
	checkTallies(t, "a change by hand", s, h, map[string]int{"wrong": 1, "working": 0, "changed": 1, "suspended": 0, "fine": 5})
	checkWrong(t, "a change by hand is not wrong", h, packageKey, claimOfNobody)
	if got := listed(t, s, "/installed?state=changed"); len(got) != 1 || got[0] != podinfoKey {
		t.Errorf("the group lists %q, want podinfo alone", got)
	}
	row := rowOf(t, s, podinfoKey)
	checkState(t, shownState(row.node, "controller"), "Controller", "done", "Applied", "")
	checkState(t, shownState(row.node, "health"), "Health", "done", "Healthy", "")
}

// TestAnAppThatWasChangedHasAPencil: a picture and the words, also where the
// app stands in another group, and on no row that was not changed.
func TestAnAppThatWasChangedHasAPencil(t *testing.T) {
	change := drifts("True", "DriftDetected")
	for name, tc := range map[string]struct {
		it   item
		want bool
	}{
		"changed":               {app("a", "x", "Applied", "Healthy", change), true},
		"changed and broken":    {app("a", "x", "Applied", "Degraded", change), true},
		"changed and suspended": {app("a", "x", "Suspended", "Healthy", bySpec, change), true},
		"in sync":               {app("a", "x", "Applied", "Healthy", drifts("False", "InSync")), false},
		"seen late":             {app("a", "x", "Applied", "Healthy", drifts("False", "WatchForbidden")), false},
		"not compared":          {app("a", "x", "Applied", "Healthy", drifts("Unknown", "DriftCheckForbidden")), false},
		"another note": {app("a", "x", "Applied", "Healthy", func(it *v1.InstanceSummary) {
			it.Reconcile.Notes = []v1.Condition{{Type: "ContractsFulfilled", Status: "False", Reason: "Unfulfilled"}}
		}), false},
		"nothing said": {app("a", "x", "Applied", "Healthy"), false},
	} {
		marks := marked(onlyRow(t, installedOf(t, apitest.AllowAll, tc.it)).node, "changed")
		if !tc.want {
			if len(marks) != 0 {
				t.Errorf("%s: the row has the mark", name)
			}
			continue
		}
		if len(marks) != 1 {
			t.Errorf("%s: the row has %d marks, want one", name, len(marks))
			continue
		}
		says(t, name+": the mark", marks[0], changedWords)
		if svg := firstNode(marks[0], isTag("svg")); svg == nil || isCircle(svg) {
			t.Errorf("%s: the mark has no pencil", name)
		}
	}
}

// TestTheControllerGaveUp: a change that cannot be put back is wrong. Home has
// a row for it that begins with the sentence, and the lists say "Undo failed".
func TestTheControllerGaveUp(t *testing.T) {
	s := newSite(t, drifted(t, apitest.F1(t), "True", "DriftUndoGivenUp", givenUpMessage), apitest.AllowAll)
	h := homeAt(t, s, "/")
	checkTallies(t, "the controller gave up", s, h, map[string]int{"wrong": 2, "working": 0, "changed": 0, "suspended": 0, "fine": 5})
	checkWrong(t, "the controller gave up", h, podinfoKey, packageKey, claimOfNobody)
	row := rowOf(t, s, podinfoKey)
	if got := shownState(row.node, "controller"); got.words != "Undo failed" || got.circle != "error" {
		t.Errorf("Controller reads %q with the circle %q, want \"Undo failed\" in red", got.words, got.circle)
	}
	checkState(t, shownState(row.node, "health"), "Health", "done", "Healthy", "")

	need := h.need(t, podinfoKey)
	if got := headingOf(need); got != givenUpWords {
		t.Errorf("the row of Home begins with %q, want %q", got, givenUpWords)
	}
	if got := contextOf(need); got != givenUpMessage {
		t.Errorf("the row of Home has the message %q", got)
	}
	says(t, "the row of Home", need, "Undo failed", "Healthy")
}

// TestTheOverviewBeginsWithWhatCouldNotBePutBack, also when something else is
// wrong, and does not tell the same calmly once more.
func TestTheOverviewBeginsWithWhatCouldNotBePutBack(t *testing.T) {
	for name, tc := range map[string]struct {
		objs  []*unstructured.Unstructured
		parts int
	}{"an app that runs": {apitest.F1(t), 1}, "an app that is broken too": {apitest.F1Broken(t), 2}} {
		s := newSite(t, drifted(t, tc.objs, "True", "DriftUndoGivenUp", givenUpMessage), apitest.AllowAll)
		o := overviewAt(t, s, podinfoPage)
		if got := shownState(o.head, "controller"); got.words != "Undo failed" || got.circle != "error" {
			t.Errorf("%s: Controller reads %q with the circle %q", name, got.words, got.circle)
		}
		parts := o.troubles()
		if len(parts) != tc.parts {
			t.Errorf("%s: %d parts say what is wrong, want %d", name, len(parts), tc.parts)
		}
		if len(parts) == 0 {
			continue
		}
		if got := headingOf(parts[0]); got != givenUpWords {
			t.Errorf("%s: the Overview begins with %q, want %q", name, got, givenUpWords)
		}
		says(t, name+": the part", parts[0], givenUpMessage, "What to do", "opmodel.dev/unmanaged-fields")
		checkLeadsToEvents(t, parts[0], podinfoPage)
		if _, calm := noticesOf(t, o); calm["changed"] != nil {
			t.Errorf("%s: a calm part tells it too", name)
		}
	}
}

// TestAnUndoThatFailedIsNoRefusedClaim: a row whose app could not be read for
// its cause tells what the list knows.
func TestAnUndoThatFailedIsNoRefusedClaim(t *testing.T) {
	s := installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "Healthy", drifts("True", "DriftUndoGivenUp")))
	need := homeAt(t, s, "/").need(t, "instance/a/x")
	says(t, "the row", need, "Undo failed")
	if got := headingOf(need); got == claimRefused || got == "" {
		t.Errorf("the row begins with %q", got)
	}
}

// TestInClusterAChangeIsCountedWithoutItsMessage: the group, the mark and the
// words need no text of the controller.
func TestInClusterAChangeIsCountedWithoutItsMessage(t *testing.T) {
	s := newInClusterSite(t, drifted(t, apitest.F1(t), "True", "DriftDetected", driftMessage), apitest.AllowAll)
	if row := rowOf(t, s, podinfoKey); row.group != "changed" || len(marked(row.node, "changed")) != 1 {
		t.Errorf("podinfo is in the group %q with %d marks", row.group, len(marked(row.node, "changed")))
	}
	for _, page := range []string{"/", "/installed", podinfoPage} {
		res := s.get(t, page)
		if res.status != http.StatusOK || strings.Contains(res.body, ".spec.replicas changed by kubectl") {
			t.Errorf("%s answers %d, or carries the message of the controller", page, res.status)
		}
	}
}
