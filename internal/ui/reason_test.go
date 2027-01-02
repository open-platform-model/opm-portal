package ui

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the tree of an app filtered by one reason.

const crash = "CrashLoopBackOff"

// reasonField is the field Reason above the tree, or nil.
func reasonField(o overview) *filterField {
	n := firstNode(o.main, func(e *html.Node) bool {
		return (e.Data == "select" || e.Data == "input") && attr(e, "name") == "reason" && attr(e, "type") != "hidden" && !insideOf(e, "#details")
	})
	if n == nil {
		return nil
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Data == "form" {
			return fieldLabelled(p, "Reason")
		}
	}
	return nil
}

// without is the link of the page that takes the reason away and keeps the
// rest, or nil.
func (o overview) without(t *testing.T) *html.Node {
	t.Helper()
	return firstNode(o.main, func(e *html.Node) bool {
		return e.Data == "a" && (hasClass(e, "chip") || insideOf(e, "#tree")) && strings.HasPrefix(attr(e, "href"), "/") &&
			!query(t, e).Has("reason") && !query(t, e).Has("node") && query(t, e).Get("tab") != "graph"
	})
}

// TestTheTreeShowsWhatHasOneReason: also what is folded away otherwise, below
// what it belongs to, and nothing else.
func TestTheTreeShowsWhatHasOneReason(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	folded := shopPage + "?close=" + url.QueryEscape(shopComp("payments"))
	if slices.Contains(overviewAt(t, s, folded).lineIDs(), shopPod) {
		t.Fatal("the Pod is not folded away, so the test checks less than it says")
	}
	o := overviewAt(t, s, folded+"&reason="+crash)
	chain := []string{shopComp("payments"), shopDown, "obj:apps/ReplicaSet/commerce/commerce-payments-7d9f8b6c5", shopPod}
	got := slices.DeleteFunc(o.lineIDs(), func(id string) bool { return id == shopRoot })
	if !slices.Equal(got, chain) {
		t.Errorf("the tree has the lines %q, want %q", got, chain)
	}
	if !hasAttr(o.tree, "data-filtered") {
		t.Error("the tree does not say that it is filtered")
	}
	if len(got) == len(chain) {
		checkChain(t, o, chain)
	}
	// The workload takes the reason of its Pod, so two objects have it.
	if words := wordsOf(o.tree); !strings.Contains(words, crash) || !regexp.MustCompile(`\b2\b`).MatchString(wordsOf(firstNode(o.tree, func(e *html.Node) bool { return e.Data == "p" || e.Data == "header" }))) {
		t.Errorf("the tree does not say how many objects have the reason: %.300s", words)
	}
	if a := o.without(t); a == nil {
		t.Error("nothing takes the filter away")
	} else if all := overviewAt(t, s, attr(a, "href")); len(all.lineIDs()) <= len(chain)+1 || hasAttr(all.tree, "data-filtered") {
		t.Errorf("after %s the tree has %d lines", attr(a, "href"), len(all.lineIDs()))
	}
	// A line opens its details as in the whole tree, and the filter stays.
	if a := o.line(t, shopPod).opener(t); a == nil || query(t, a).Get("reason") != crash {
		t.Error("the line of the Pod does not open its details with the filter kept")
	}
}

// checkChain: each line of the chain stands below the one before it.
func checkChain(t *testing.T, o overview, chain []string) {
	t.Helper()
	for i := 1; i < len(chain); i++ {
		above, line := attr(o.line(t, chain[i-1]).li, "data-depth"), attr(o.line(t, chain[i]).li, "data-depth")
		if line <= above {
			t.Errorf("%s stands at depth %q and %s at %q, want it below", chain[i], line, chain[i-1], above)
		}
	}
}

// TestTheReasonsOfAnApp: a field where the app folds, with how many objects
// have each, and in any app where the address has a reason.
func TestTheReasonsOfAnApp(t *testing.T) {
	large := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	f := reasonField(overviewAt(t, large, shopPage))
	if f == nil {
		t.Fatal("a large app has no field Reason")
	}
	texts := make([]string, 0, len(f.options))
	for _, o := range f.options {
		texts = append(texts, o.text)
	}
	if len(f.options) < 3 || f.options[0].value != "" || f.options[0].text == "" || !slices.Contains(texts, crash+" (2)") || !slices.Contains(texts, "InProgress (4)") {
		t.Errorf("the field offers %q, want an empty choice in words, %s (2) and InProgress (4)", texts, crash)
	}
	if f := reasonField(overviewAt(t, large, shopPage+"?reason="+crash)); f == nil || f.chosen() != crash {
		t.Error("the field does not name the reason that is set")
	}
	if f := reasonField(overviewAt(t, newSite(t, apitest.F1WithKiosk(t, false), apitest.AllowAll), kioskPage)); f != nil {
		t.Error("a small app has the field Reason")
	}
	broken := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	if f := reasonField(overviewAt(t, broken, podinfoPage)); f != nil {
		t.Error("podinfo has the field Reason, and nobody asked for one")
	}
	o := overviewAt(t, broken, podinfoPage+"?reason=ImagePullBackOff")
	want := []string{nodeComponent, nodeDeployment, "obj:apps/ReplicaSet/default/podinfo-podinfo-794bd8c7fb", nodeBrokenPod}
	if got := slices.DeleteFunc(o.lineIDs(), func(id string) bool { return id == nodePodinfo }); !slices.Equal(got, want) {
		t.Errorf("a small app with a reason has the lines %q, want %q", got, want)
	}
	if reasonField(o) == nil {
		t.Error("a reason in the address of a small app shows no field")
	}
}

// TestAReasonThatNothingHas: the tree says so and offers to show all.
func TestAReasonThatNothingHas(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, reason := range []string{"ImagePullBackOff", hostile} {
		o := overviewAt(t, s, podinfoPage+"?reason="+url.QueryEscape(reason))
		says(t, "the tree", o.tree, "no object has this reason", "all")
		if n := len(o.lineIDs()); n != 0 {
			t.Errorf("the tree has %d lines, and every object is healthy", n)
		}
		if a := o.without(t); a == nil {
			t.Error("nothing leads to the whole tree")
		}
		if strings.Contains(o.body, "<script>alert(1)") || strings.Contains(o.body, "<img src=x") {
			t.Error("the page writes a reason of its address as markup")
		}
	}
	// An empty reason is none.
	if o := overviewAt(t, s, podinfoPage+"?reason="); len(o.lineIDs()) == 0 || hasAttr(o.tree, "data-filtered") {
		t.Error("an empty reason filters the tree")
	}
}

// TestAReasonInAVeryLargeApp: the graph has at most 600 boxes, and the tree
// shows each object with the reason all the same.
func TestAReasonInAVeryLargeApp(t *testing.T) {
	objs := apitest.F1WithHugeApp(t)
	pods := 0
	for _, o := range objs {
		if o.GetKind() == kindPod && o.GetNamespace() == apitest.CommerceNamespace {
			pods++
			o.Object["status"] = map[string]any{"phase": "Pending", "containerStatuses": []any{map[string]any{
				"name": "main", "ready": false, "state": map[string]any{"waiting": map[string]any{"reason": "ImagePullBackOff", "message": "no such image"}},
			}}}
		}
	}
	s := newSite(t, objs, apitest.AllowAll)
	o := overviewAt(t, s, shopPage+"?reason=ImagePullBackOff")
	lines := o.lineIDs()
	shown, found := 0, map[string]bool{}
	for _, id := range lines {
		if found[id] {
			t.Errorf("the line %s is there twice", id)
		}
		found[id] = true
		if strings.HasPrefix(id, "obj:_/Pod/") {
			shown++
		}
	}
	if pods != 220 || shown != pods {
		t.Errorf("the tree shows %d of %d Pods", shown, pods)
	}
	chain := []string{shopComp("c109"), "obj:apps/Deployment/commerce/commerce-c109", "obj:apps/ReplicaSet/commerce/commerce-c109-7d9f8b6c5", apitest.BoxOfHugeApp}
	for _, id := range chain {
		if !found[id] {
			t.Errorf("the tree lacks %s", id)
		}
	}
	if !t.Failed() {
		checkChain(t, o, chain)
		// Such a line opens its details like any other.
		d := overviewAt(t, s, attr(o.line(t, apitest.BoxOfHugeApp).opener(t), "href")).side
		says(t, "the details", d, "ImagePullBackOff", "no such image", "c109")
		saysNot(t, "the details", d, "not among the boxes")
	}
}
