package ui

import (
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds what the page of an app says about deleting: which objects
// stay, and what its value of "Prunes" means. Who decided that value stands in
// effectiveprune_test.go.

const keepMark = "opmodel.dev/keep"

// keeping marks the objects that match as ones that stay.
func keeping(objs []*unstructured.Unstructured, match func(*unstructured.Unstructured) bool) []*unstructured.Unstructured {
	for _, o := range objs {
		if match(o) {
			notes := o.GetAnnotations()
			if notes == nil {
				notes = map[string]string{}
			}
			notes[keepMark] = "true"
			o.SetAnnotations(notes)
		}
	}
	return objs
}

func isPodinfoService(o *unstructured.Unstructured) bool {
	return o.GetKind() == "Service" && o.GetNamespace() == "default" && o.GetName() == "podinfo-podinfo"
}

// checkPin: the mark has a picture that is no circle, and the word.
func checkPin(t *testing.T, where string, marks []*html.Node) {
	t.Helper()
	if len(marks) != 1 {
		t.Errorf("%s has %d pins, want one", where, len(marks))
		return
	}
	if svg := firstNode(marks[0], isTag("svg")); svg == nil || isCircle(svg) || !strings.Contains(wordsOf(marks[0]), "stays") {
		t.Errorf("the pin of %s has no picture or not the word \"stays\": %q", where, wordsOf(marks[0]))
	}
}

// pins are the marks of a line, without those of the lines below it.
func (l treeLine) pins() []*html.Node {
	return l.all(func(n *html.Node) bool { return attr(n, "data-mark") == "keep" })
}

// TestAServiceThatStays: its line in the tree and its details have the pin and
// the word, and nothing else of the app has them.
func TestAServiceThatStays(t *testing.T) {
	s := newSite(t, keeping(apitest.F1(t), isPodinfoService), apitest.AllowAll)
	o := overviewAt(t, s, podinfoPage)
	checkPin(t, "the line of the Service", o.line(t, nodeService).pins())
	for _, l := range o.lines() {
		if l.id != nodeService && len(l.pins()) != 0 {
			t.Errorf("the line of %s has a pin", l.id)
		}
	}
	_, side := detailsAt(t, s, podinfoPage, nodeService, "")
	checkPin(t, "the details of the Service", marked(side, "keep"))
	says(t, "the details of the Service", side, "OPM never deletes", keepMark)
	for _, node := range []string{nodeDeployment, nodePod, nodePodinfo} {
		_, side := detailsAt(t, s, podinfoPage, node, "")
		if len(marked(side, "keep")) != 0 || strings.Contains(wordsOf(side), "OPM never deletes") {
			t.Errorf("the details of %s say that it stays", node)
		}
	}
}

// TestALineForSeveralObjectsHasNoPin: in an app that folds, each object that
// stays says so itself, and no component and no group does.
func TestALineForSeveralObjectsHasNoPin(t *testing.T) {
	s := newSite(t, keeping(apitest.F1WithCommerce(t, false), func(o *unstructured.Unstructured) bool {
		return o.GetNamespace() == apitest.CommerceNamespace && o.GetKind() != kindPod && o.GetKind() != kindReplicaSet
	}), apitest.AllowAll)
	stays := map[string]bool{}
	for _, c := range apiDoc[v1.Instance](t, s, shopPage).Components {
		for i := range c.Objects {
			if c.Objects[i].Keep {
				stays[objectNodeID(c.Objects[i].Ref)] = true
			}
		}
	}
	pinned, folded := 0, 0
	for _, page := range []string{shopPage, shopPage + "?expand=all"} {
		for _, l := range overviewAt(t, s, page).lines() {
			if !strings.HasPrefix(l.id, "obj:") {
				folded++
			}
			got := len(l.pins())
			if (got == 1) != stays[l.id] {
				t.Errorf("%s: the line of %s has %d pins, and the object stays: %v", page, l.id, got, stays[l.id])
			}
			pinned += got
		}
	}
	if pinned == 0 || folded == 0 {
		t.Errorf("%d lines have a pin and %d stand for several objects, so the test checks nothing", pinned, folded)
	}
}

// TestALockedObjectHasNoPin: the portal says nothing about an object that the
// reader may not read.
func TestALockedObjectHasNoPin(t *testing.T) {
	objs := keeping(apitest.F1(t), func(o *unstructured.Unstructured) bool {
		return isPodinfoService(o) || o.GetKind() == "Deployment"
	})
	s := newSite(t, objs, apitest.DenyResources("services"))
	o := overviewAt(t, s, podinfoPage)
	checkPin(t, "the line of the Deployment, which may be read,", o.line(t, nodeDeployment).pins())
	if got := o.line(t, nodeService); len(got.pins()) != 0 || strings.Contains(got.words(), "stays") {
		t.Errorf("the line of a locked object says that it stays: %q", got.words())
	}
	_, side := detailsAt(t, s, podinfoPage, nodeService, "")
	if len(marked(side, "keep")) != 0 || strings.Contains(wordsOf(side), "stays") {
		t.Errorf("the details of a locked object say that it stays: %q", wordsOf(side))
	}
}

// --- what "Prunes" means ---

var (
	objectsGo   = regexp.MustCompile(`(?i)\bdelete[sd]?\b[^.]*\bobjects\b|\bobjects\b[^.]*\bdelete[sd]?\b`)
	objectsStay = regexp.MustCompile(`(?i)\bobjects\b[^.]*\bstay\b|\bkeeps\b[^.]*\bobjects\b`)
)

// prunesMeans are the details of the package or the instance podinfo itself.
func prunesMeans(t *testing.T, kind string, spec, report any) *html.Node {
	t.Helper()
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() != kind || o.GetName() != "podinfo" {
			continue
		}
		for _, f := range []struct {
			value any
			path  []string
		}{{spec, []string{"spec", "prune"}}, {report, []string{"status", "prune"}}} {
			unstructured.RemoveNestedField(o.Object, f.path...)
			if f.value == nil {
				continue
			}
			if err := unstructured.SetNestedField(o.Object, f.value, f.path...); err != nil {
				t.Fatal(err)
			}
		}
	}
	page, node := packagePage, "mp:pkg/podinfo"
	if kind == "ModuleInstance" {
		page, node = podinfoPage, nodePodinfo
	}
	_, side := detailsAt(t, newSite(t, objs, apitest.AllowAll), page, node, "")
	return side
}

// TestTheDetailsSayWhatPrunesMeans: whether the objects go with the app, and
// what stays all the same. Only a controller that reports its decision knows the
// mark that keeps one object.
func TestTheDetailsSayWhatPrunesMeans(t *testing.T) {
	// With no nothing is deleted, so dataPolicy has nothing to say.
	stays := []string{"volumes", "dataPolicy", "Delete", "Namespaces", "CRDs"}
	for name, tc := range map[string]struct {
		kind         string
		spec, report any
		goes, keep   bool
	}{
		"a package, yes":                    {"ModulePackage", nil, decision(true, "Namespace"), true, true},
		"a package, no":                     {"ModulePackage", nil, decision(false, "Namespace"), false, false},
		"the decision counts, not the spec": {"ModulePackage", true, decision(false, "Namespace"), false, false},
		"an instance, yes":                  {"ModuleInstance", nil, decision(true, "Spec"), true, true},
		"an instance, no":                   {"ModuleInstance", nil, decision(false, "Default"), false, false},
		"an older controller, yes":          {"ModulePackage", true, nil, true, false},
		"an older controller, no":           {"ModulePackage", false, nil, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			side := prunesMeans(t, tc.kind, tc.spec, tc.report)
			words := wordsOf(side)
			says(t, "the details", side, "new version")
			if tc.goes {
				says(t, "the details", side, stays...)
			} else {
				saysNot(t, "the details", side, "dataPolicy")
			}
			if re := map[bool]*regexp.Regexp{true: objectsGo, false: objectsStay}[tc.goes]; !re.MatchString(words) {
				t.Errorf("the details do not say whether the objects are deleted (%v): %s", tc.goes, words)
			}
			if got := strings.Contains(words, keepMark); got != tc.keep {
				t.Errorf("the details name %s: %v, want %v", keepMark, got, tc.keep)
			}
		})
	}
}

// TestNoWordAboutPrunesWithoutAValue: an instance of an older controller and a
// package that sets nothing have no value, so the details explain none. The
// details of an object of the app never do.
func TestNoWordAboutPrunesWithoutAValue(t *testing.T) {
	if said := wordsOf(prunesMeans(t, "ModulePackage", nil, decision(true, "Default"))); !strings.Contains(said, "dataPolicy") {
		t.Error("the details of an app with a value do not explain it, so this checks nothing")
	}
	saysNot(t, "an instance without a decision", prunesMeans(t, "ModuleInstance", nil, nil), "dataPolicy", keepMark)
	saysNot(t, "a package without a value", prunesMeans(t, "ModulePackage", nil, nil), "dataPolicy", keepMark)
	_, side := detailsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage, nodeDeployment, "")
	saysNot(t, "the details of the Deployment", side, "dataPolicy")
}

// TestAnObjectThatTheGraphHasNoRoomForHasItsPin: the graph has at most 600
// boxes, and the tree of one reason shows each object all the same.
func TestAnObjectThatTheGraphHasNoRoomForHasItsPin(t *testing.T) {
	const reason = "ImagePullBackOff"
	objs := keeping(apitest.F1WithHugeApp(t), func(o *unstructured.Unstructured) bool {
		return o.GetNamespace() == apitest.CommerceNamespace && o.GetKind() == "Deployment"
	})
	for _, o := range objs {
		if o.GetKind() == kindPod && o.GetNamespace() == apitest.CommerceNamespace {
			o.Object["status"] = map[string]any{"phase": "Pending", "containerStatuses": []any{map[string]any{
				"name": "main", "ready": false, "state": map[string]any{"waiting": map[string]any{"reason": reason, "message": "no such image"}},
			}}}
		}
	}
	deployments := 0
	for _, l := range overviewAt(t, newSite(t, objs, apitest.AllowAll), shopPage+"?reason="+reason).lines() {
		if !strings.HasPrefix(l.id, "obj:apps/Deployment/") {
			continue
		}
		deployments++
		if len(l.pins()) != 1 {
			t.Errorf("the line of %s has no pin", l.id)
		}
	}
	if deployments < 100 {
		t.Errorf("the tree shows %d Deployments, so the test checks little", deployments)
	}
}

// TestTheDetailsBesideTheGraphHaveThePinToo: they are the same panel.
func TestTheDetailsBesideTheGraphHaveThePinToo(t *testing.T) {
	s := newSite(t, keeping(apitest.F1(t), isPodinfoService), apitest.AllowAll)
	main := findByID(parsed(t, s.get(t, graphTab(podinfoPage, "node", nodeService)).body), "main")
	side := openDetails(main)
	if side == nil {
		t.Fatal("the details are not open beside the graph")
	}
	checkPin(t, "the details beside the graph", marked(side, "keep"))
}
