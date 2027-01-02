package ui

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the calm parts of the Overview: what the portal says of an
// app that needs no repair. What is wrong stands in overview_test.go.

// --- what the tests build and read ---

// noticesOf are the calm parts of the page, by what they are about. The place
// for them has to be there also when it is empty, so that one can come live.
func noticesOf(t *testing.T, o overview) (order []string, parts map[string]*html.Node) {
	t.Helper()
	place := findByID(o.main, "notices")
	if place == nil {
		t.Fatal("the Overview has no #notices")
	}
	parts = map[string]*html.Node{}
	for _, a := range descendants(place, func(n *html.Node) bool { return n.Data == "article" && hasAttr(n, "data-notice") }) {
		about := attr(a, "data-notice")
		if parts[about] != nil {
			t.Errorf("two calm parts are about %q", about)
		}
		if !hasClass(a, "calm") || hasClass(a, "trouble") {
			t.Errorf("the part about %q is an article of the class %q, want calm", about, attr(a, "class"))
		}
		order, parts[about] = append(order, about), a
	}
	return order, parts
}

// onlyNotice is the calm part of a page that has one, which is about this.
func onlyNotice(t *testing.T, o overview, about string) *html.Node {
	t.Helper()
	order, parts := noticesOf(t, o)
	if !slices.Equal(order, []string{about}) {
		t.Fatalf("the calm parts are about %q, want %q alone", order, about)
	}
	return parts[about]
}

// checkCalm: the part begins with this sentence, has the message of the
// cluster, leads to the events, and nothing in it is red.
func checkCalm(t *testing.T, part *html.Node, page, sentence, message string) {
	t.Helper()
	if got := headingOf(part); got != sentence {
		t.Errorf("the calm part begins with %q, want %q", got, sentence)
	}
	whole := wordsOf(firstNode(part, func(n *html.Node) bool { return n.Data == "p" && hasClass(n, "whole") }))
	if whole != message {
		t.Errorf("%s: the message reads %q, want %q", sentence, whole, message)
	}
	checkLeadsToEvents(t, part, page)
	checkNotRed(t, part)
}

func checkNotRed(t *testing.T, part *html.Node) {
	t.Helper()
	for _, n := range append([]*html.Node{part}, descendants(part, func(*html.Node) bool { return true })...) {
		if attr(n, "data-state") == "error" || attr(n, "data-by") == "error" || hasClass(n, "trouble") {
			t.Errorf("the calm part %q has something red in it: <%s>", headingOf(part), n.Data)
		}
	}
}

// showing are the buttons of n that open an object.
func showing(n *html.Node) []string {
	var out []string
	for _, a := range descendants(n, isTag("a")) {
		if w := wordsOf(a); strings.HasPrefix(w, "Show ") || strings.HasPrefix(w, "Open ") {
			out = append(out, w)
		}
	}
	return out
}

// specOf sets one field of the spec of podinfo, an instance or a package.
func specOf(t *testing.T, objs []*unstructured.Unstructured, kind, field string, value any) []*unstructured.Unstructured {
	t.Helper()
	for _, o := range objs {
		if o.GetKind() == kind && o.GetName() == "podinfo" {
			if err := unstructured.SetNestedField(o.Object, value, "spec", field); err != nil {
				t.Fatal(err)
			}
			return objs
		}
	}
	t.Fatalf("the cluster has no %s podinfo", kind)
	return nil
}

// --- a change by hand ---

// TestAnObjectWasChangedByHand: a calm part with the sentence, the message,
// what to do, and a button that opens the details of the object.
func TestAnObjectWasChangedByHand(t *testing.T) {
	s := newSite(t, drifted(t, apitest.F1(t), "True", "DriftDetected", driftMessage), apitest.AllowAll)
	o := overviewAt(t, s, podinfoPage)
	if got := o.by(); len(got) != 0 {
		t.Errorf("a change by hand is told as something wrong: %q", got)
	}
	part := onlyNotice(t, o, "changed")
	checkCalm(t, part, podinfoPage, "An object was changed by hand", driftMessage)
	says(t, "the calm part", part, "What to do", "spec.rollout.driftCorrection")
	checkShows(t, part, "Show the Deployment", nodeDeployment)
	checkState(t, shownState(o.head, "controller"), "Controller", "done", "Applied", "")
}

// TestTheButtonOpensTheObjectThatTheMessageNames: the first of several, by its
// kind and its whole name, and none where the message names no object of the
// app. The Deployment and the Service of podinfo have the same name.
func TestTheButtonOpensTheObjectThatTheMessageNames(t *testing.T) {
	for name, tc := range map[string]struct{ message, button, node string }{
		"the Service":      {"1 resource(s) drifted from desired state: Service default/podinfo-podinfo (.spec.ports changed by kubectl)", "Show the Service", nodeService},
		"two, one first":   {"2 resource(s) drifted from desired state: Service default/podinfo-podinfo (.spec.ports changed by kubectl); Deployment default/podinfo-podinfo (.spec.replicas changed by kubectl)", "Show the Service", nodeService},
		"two, other first": {"2 resource(s) drifted from desired state: Deployment default/podinfo-podinfo (.spec.replicas changed by kubectl); Service default/podinfo-podinfo (.spec.ports changed by kubectl)", "Show the Deployment", nodeDeployment},
		"other words":      {"somebody touched Deployment default/podinfo-podinfo", "Show the Deployment", nodeDeployment},
		"a longer name":    {"1 resource(s) drifted from desired state: Deployment default/podinfo-podinfo-canary (.spec.replicas changed by kubectl)", "", ""},
		"elsewhere":        {"1 resource(s) drifted from desired state: Deployment other/podinfo-podinfo (.spec.replicas changed by kubectl)", "", ""},
		"another kind":     {"1 resource(s) drifted from desired state: ConfigMap default/podinfo-podinfo (.data changed by kubectl)", "", ""},
		"no object":        {"some resources drifted", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t, drifted(t, apitest.F1(t), "True", "DriftDetected", tc.message), apitest.AllowAll)
			part := onlyNotice(t, overviewAt(t, s, podinfoPage), "changed")
			checkCalm(t, part, podinfoPage, "An object was changed by hand", tc.message)
			says(t, "the calm part", part, "What to do")
			if tc.button == "" {
				if got := showing(part); len(got) != 0 {
					t.Errorf("the part has the buttons %q, want none", got)
				}
				return
			}
			checkShows(t, part, tc.button, tc.node)
			if got := showing(part); len(got) != 1 {
				t.Errorf("the part has the buttons %q, want one", got)
			}
		})
	}
}

// TestInClusterACalmPartHasNoMessage: the sentence and what to do stand there,
// and no button, because nobody knows the object.
func TestInClusterACalmPartHasNoMessage(t *testing.T) {
	s := newInClusterSite(t, drifted(t, apitest.F1(t), "True", "DriftDetected", driftMessage), apitest.AllowAll)
	part := onlyNotice(t, overviewAt(t, s, podinfoPage), "changed")
	checkCalm(t, part, podinfoPage, "An object was changed by hand", "")
	says(t, "the calm part", part, "What to do")
	if got := showing(part); len(got) != 0 {
		t.Errorf("the part has the buttons %q, want none", got)
	}
}

// TestACalmPartStandsBelowWhatIsWrong, and above what the app is made of.
func TestACalmPartStandsBelowWhatIsWrong(t *testing.T) {
	s := newSite(t, drifted(t, apitest.F1Broken(t), "True", "DriftDetected", driftMessage), apitest.AllowAll)
	o := overviewAt(t, s, podinfoPage)
	if got := o.by(); !slices.Equal(got, []string{"health"}) {
		t.Errorf("the page says what is wrong by %q, want the health alone", got)
	}
	onlyNotice(t, o, "changed")
	found := descendants(o.main, func(n *html.Node) bool { return slices.Contains([]string{"trouble", "notices", "tree"}, attr(n, "id")) })
	order := make([]string, 0, len(found))
	for _, n := range found {
		order = append(order, attr(n, "id"))
	}
	if !slices.Equal(order, []string{"trouble", "notices", "tree"}) {
		t.Errorf("the parts stand in the order %q", order)
	}
}

// --- what the controller cannot find out ---

// TestAMissingRightIsToldCalmly: the controller may not watch the objects, or
// may not compare them. The app stays as it is.
func TestAMissingRightIsToldCalmly(t *testing.T) {
	for name, tc := range map[string]struct{ status, reason, message, about, sentence, next string }{
		"watch":   {"False", "WatchForbidden", "1 kind(s) cannot be watched: the ServiceAccount default/podinfo-applier may not list and watch deployments.apps", "seen-late", "Changes by hand are seen late", "list and watch"},
		"compare": {"Unknown", "DriftCheckForbidden", "the ServiceAccount default/podinfo-applier may not patch deployments.apps", "not-compared", "It is not known whether an object was changed", "right"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t, drifted(t, apitest.F1(t), tc.status, tc.reason, tc.message), apitest.AllowAll)
			o := overviewAt(t, s, podinfoPage)
			part := onlyNotice(t, o, tc.about)
			checkCalm(t, part, podinfoPage, tc.sentence, tc.message)
			says(t, "the calm part", part, "What to do", tc.next)
			if got := o.by(); len(got) != 0 {
				t.Errorf("the page says that something is wrong: %q", got)
			}
			if row := rowOf(t, s, podinfoKey); row.group != "fine" || len(marked(row.node, "changed")) != 0 {
				t.Errorf("podinfo is in the group %q with %d marks, want it in \"All is well\" without one", row.group, len(marked(row.node, "changed")))
			}
		})
	}
}

// --- suspended ---

const (
	suspendedByNamespace = "Reconciliation is suspended by the annotation opmodel.dev/suspend on the namespace default"
	suspendedByBoth      = "Reconciliation is suspended by spec.suspend and by the annotation opmodel.dev/suspend on the namespace default"
	suspendedBySpec      = "Reconciliation is suspended"
	controllerByNS       = "Suspended by the namespace"
)

// TestWhoSuspendsAnApp: the namespace, the app itself, or both, in the head and
// in the part, with what has to go before the app goes on.
func TestWhoSuspendsAnApp(t *testing.T) {
	for name, tc := range map[string]struct {
		bySpec                  bool
		message, word, sentence string
		names, not              []string
	}{
		"the namespace": {false, suspendedByNamespace, controllerByNS, "The namespace default suspends this app", []string{"opmodel.dev/suspend"}, []string{"spec.suspend"}},
		"the app":       {true, suspendedBySpec, "Suspended", "This app is suspended", []string{"spec.suspend"}, []string{"opmodel.dev/suspend", "both"}},
		"both":          {true, suspendedByBoth, "Suspended", "This app is suspended", []string{"spec.suspend", "opmodel.dev/suspend", "both"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			objs := withCondition(t, apitest.F1(t), "ModuleInstance", "Ready", "False", "Suspended", tc.message)
			if tc.bySpec {
				objs = specOf(t, objs, "ModuleInstance", "suspend", true)
			}
			s := newSite(t, objs, apitest.AllowAll)
			o := overviewAt(t, s, podinfoPage)
			checkState(t, shownState(o.head, "controller"), "Controller", "stopped", tc.word, "")
			part := onlyNotice(t, o, "suspended")
			checkCalm(t, part, podinfoPage, tc.sentence, tc.message)
			// What the portal says itself, without the message.
			next := firstNode(part, func(n *html.Node) bool { return n.Data == "p" && strings.HasPrefix(wordsOf(n), "What to do") })
			says(t, "what to do", next, tc.names...)
			if len(tc.not) > 0 {
				saysNot(t, "what to do", next, tc.not...)
			}
			row := rowOf(t, s, podinfoKey)
			checkState(t, shownState(row.node, "controller"), "Controller", "stopped", tc.word, "")
			if row.group != "suspended" {
				t.Errorf("podinfo is in the group %q", row.group)
			}
		})
	}
}

// TestAnAppThatWasJustSuspended: until the controller has looked, its last word
// is about something else, and the part leaves it out.
func TestAnAppThatWasJustSuspended(t *testing.T) {
	const old = "Reconciliation succeeded"
	objs := withCondition(t, apitest.F1(t), "ModuleInstance", "Ready", "True", "ReconciliationSucceeded", old)
	part := onlyNotice(t, overviewAt(t, newSite(t, specOf(t, objs, "ModuleInstance", "suspend", true), apitest.AllowAll), podinfoPage), "suspended")
	checkCalm(t, part, podinfoPage, "This app is suspended", "")
	saysNot(t, "the calm part", part, old, "ReconciliationSucceeded", "Since")
}

// TestAnAppThatWasJustResumed: nobody suspends it any more, and the page says
// so before the controller does.
func TestAnAppThatWasJustResumed(t *testing.T) {
	objs := withCondition(t, apitest.F1(t), "ModuleInstance", "Ready", "False", "Suspended", suspendedBySpec)
	for _, o := range objs {
		if o.GetKind() == "ModuleInstance" && o.GetName() == "podinfo" {
			o.SetGeneration(o.GetGeneration() + 1)
		}
	}
	o := overviewAt(t, newSite(t, objs, apitest.AllowAll), podinfoPage)
	checkState(t, shownState(o.head, "controller"), "Controller", "work", "Applying", "")
	if order, _ := noticesOf(t, o); len(order) != 0 {
		t.Errorf("the calm parts are about %q, want none", order)
	}
}

// TestInClusterBothAreNamed: the message that names both is left out there.
func TestInClusterBothAreNamed(t *testing.T) {
	objs := withCondition(t, apitest.F1(t), "ModuleInstance", "Ready", "False", "Suspended", suspendedByBoth)
	part := onlyNotice(t, overviewAt(t, newInClusterSite(t, specOf(t, objs, "ModuleInstance", "suspend", true), apitest.AllowAll), podinfoPage), "suspended")
	says(t, "the calm part", part, "set spec.suspend to false", "opmodel.dev/suspend")
}

// TestInClusterTheNamespaceIsNamedToo: without the message of the controller it
// is still known that the app itself does not ask for it.
func TestInClusterTheNamespaceIsNamedToo(t *testing.T) {
	s := newInClusterSite(t, withCondition(t, apitest.F1(t), "ModuleInstance", "Ready", "False", "Suspended", suspendedByNamespace), apitest.AllowAll)
	part := onlyNotice(t, overviewAt(t, s, podinfoPage), "suspended")
	checkCalm(t, part, podinfoPage, "The namespace default suspends this app", "")
	says(t, "the calm part", part, "opmodel.dev/suspend")
}

// TestAnAppThatIsChangedAndSuspended: each has a part of its own.
func TestAnAppThatIsChangedAndSuspended(t *testing.T) {
	objs := withCondition(t, apitest.F1(t), "ModuleInstance", "Ready", "False", "Suspended", suspendedBySpec)
	objs = drifted(t, specOf(t, objs, "ModuleInstance", "suspend", true), "True", "DriftDetected", driftMessage)
	order, _ := noticesOf(t, overviewAt(t, newSite(t, objs, apitest.AllowAll), podinfoPage))
	slices.Sort(order)
	if !slices.Equal(order, []string{"changed", "suspended"}) {
		t.Errorf("the calm parts are about %q, want the change and the suspension", order)
	}
}

// --- a package that waits ---

const (
	waitsUntilReady   = "spec.dependsOn: waiting for ModulePackage pkg/database to be Ready"
	waitsUntilHealthy = "spec.dependsOn: waiting for ModulePackage pkg/database to be Healthy"
)

// waiting is F1 with the package podinfo installed, which depends on other
// packages and waits with this condition.
func waiting(t *testing.T, typ, status, reason, message string, on ...any) []*unstructured.Unstructured {
	t.Helper()
	objs := specOf(t, apitest.F1(t), "ModulePackage", "dependsOn", on)
	for _, o := range objs {
		if o.GetKind() != "ModulePackage" || o.GetName() != "podinfo" {
			continue
		}
		for path, value := range map[string]any{
			"conditions": []any{},
			"inventory": map[string]any{"count": int64(1), "revision": int64(1), "entries": []any{map[string]any{
				"component": "podinfo", "group": "apps", "kind": "Deployment", "namespace": "default", "name": "podinfo-podinfo", "v": "v1",
			}}},
		} {
			if err := unstructured.SetNestedField(o.Object, value, "status", path); err != nil {
				t.Fatal(err)
			}
		}
	}
	if typ != "Ready" {
		objs = withCondition(t, objs, "ModulePackage", "Ready", "True", "ReconciliationSucceeded", "Applied")
	}
	return withCondition(t, objs, "ModulePackage", typ, status, reason, message)
}

func dependency(name string) map[string]any { return map[string]any{"name": name} }

// TestAPackageThatWaitsNamesTheOther: with a button that opens its page, for
// each of the two reasons. The package is on its way.
func TestAPackageThatWaitsNamesTheOther(t *testing.T) {
	for name, tc := range map[string]struct{ typ, status, reason, message string }{
		"until it is ready":   {"Ready", "False", "DependenciesNotReady", waitsUntilReady},
		"until it is healthy": {"Reconciling", "True", "DependencyNotHealthy", waitsUntilHealthy},
		"it is not there":     {"Ready", "False", "DependenciesNotReady", "spec.dependsOn: waiting for ModulePackage pkg/database (not found)"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t, waiting(t, tc.typ, tc.status, tc.reason, tc.message, dependency("cache"), dependency("database")), apitest.AllowAll)
			o := overviewAt(t, s, packagePage)
			checkState(t, shownState(o.head, "controller"), "Controller", "work", "Waiting", "")
			if got := o.by(); len(got) != 0 {
				t.Errorf("a package that waits is told as something wrong: %q", got)
			}
			part := onlyNotice(t, o, "waits")
			checkCalm(t, part, packagePage, "It waits for the package database", tc.message)
			if a := linkSaying(part, "Open database"); a == nil || attr(a, "href") != "/packages/pkg/database" {
				t.Errorf("\"Open database\" leads to %q, want the page of the package", attr(a, "href"))
			}
			if got := showing(part); len(got) != 1 {
				t.Errorf("the part has the buttons %q, want one", got)
			}
			row := rowOf(t, s, packageKey)
			checkState(t, shownState(row.node, "controller"), "Controller", "work", "Waiting", "")
			if row.group != "working" {
				t.Errorf("the package is in the group %q, want \"On its way\"", row.group)
			}
		})
	}
}

// TestAPackageThatWaitsForSomethingElse: the message names none of its
// dependencies, or there is no message, so the part names nobody.
func TestAPackageThatWaitsForSomethingElse(t *testing.T) {
	type mounted func(testing.TB, []*unstructured.Unstructured, apitest.Rule) *site
	for name, tc := range map[string]struct {
		mount          mounted
		on             any
		message, shown string
	}{
		"another name":        {newSite, dependency("cache"), waitsUntilReady, waitsUntilReady},
		"a shorter name":      {newSite, dependency("data"), waitsUntilReady, waitsUntilReady},
		"a longer name":       {newSite, dependency("database-two"), waitsUntilReady, waitsUntilReady},
		"without the message": {newInClusterSite, dependency("database"), waitsUntilReady, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := tc.mount(t, waiting(t, "Ready", "False", "DependenciesNotReady", tc.message, tc.on), apitest.AllowAll)
			part := onlyNotice(t, overviewAt(t, s, packagePage), "waits")
			checkCalm(t, part, packagePage, "It waits for another package", tc.shown)
			if got := showing(part); len(got) != 0 {
				t.Errorf("the part has the buttons %q, want none", got)
			}
		})
	}
}

// TestAPackageThatCanNeverGoOnDoesNotWait: the controller refuses a dependency
// in another namespace for ever, so this is a failure.
func TestAPackageThatCanNeverGoOnDoesNotWait(t *testing.T) {
	s := newSite(t, waiting(t, "Ready", "False", "DependenciesNotReady", "spec.dependsOn: ModulePackage infra/database is in another namespace", map[string]any{"name": "database", "namespace": "infra"}), apitest.AllowAll)
	o := overviewAt(t, s, packagePage)
	if order, _ := noticesOf(t, o); len(order) != 0 {
		t.Errorf("the calm parts are about %q, want none", order)
	}
	if got := shownState(o.head, "controller"); got.circle != "error" || !slices.Equal(o.by(), []string{"controller"}) {
		t.Errorf("Controller reads %q, and the page says what is wrong by %q", got.words, o.by())
	}
}

// --- who has none ---

// TestAnAppThatNeedsNoWordHasNoCalmPart: the place is there and follows the
// app, so that a part can come while the page is open.
func TestAnAppThatNeedsNoWordHasNoCalmPart(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, topic := range map[string]string{podinfoPage: "instance:default/podinfo", packagePage: "package:pkg/podinfo"} {
		o := overviewAt(t, s, page)
		if order, _ := noticesOf(t, o); len(order) != 0 || wordsOf(findByID(o.main, "notices")) != "" {
			t.Errorf("%s has the calm parts %q", page, order)
		}
		if !follows(findByID(o.main, "notices"), topic) {
			t.Errorf("%s: the empty place does not follow %s", page, topic)
		}
	}
}

// TestAnAppOfTheCLIHasNoCalmPart: the controller only records it, so nothing
// that it wrote before holds.
func TestAnAppOfTheCLIHasNoCalmPart(t *testing.T) {
	s := ownerAs(t, apitest.F1(t), cliPage, map[string]any{"suspended": true, "reconcile": map[string]any{
		"state": "ManagedExternally", "reason": "ManagedExternally",
		"notes": []v1.Condition{{Type: "Drifted", Status: "True", Reason: "DriftDetected", Message: driftMessage}},
	}})
	o := overviewAt(t, s, cliPage)
	if order, _ := noticesOf(t, o); len(order) != 0 {
		t.Errorf("an app of the CLI has the calm parts %q", order)
	}
	checkState(t, shownState(o.head, "controller"), "Controller", "done", "By the CLI", "")
}

// TestAnAppThatIsBeingDeleted: its objects go one after the other, so what is
// missing is no fault, on its page, in Installed and on Home.
func TestAnAppThatIsBeingDeleted(t *testing.T) {
	const message = "deleting: 1 object is left"
	objs := slices.DeleteFunc(apitest.F1(t), func(o *unstructured.Unstructured) bool {
		return o.GetKind() == "Deployment" && o.GetName() == "podinfo-podinfo"
	})
	objs = withCondition(t, objs, "ModuleInstance", "Ready", "False", "DeletionInProgress", message)
	s := newSite(t, objs, apitest.AllowAll)
	o := overviewAt(t, s, podinfoPage)
	checkState(t, shownState(o.head, "controller"), "Controller", "work", "Being deleted", "")
	if got := o.by(); len(got) != 0 {
		t.Errorf("an app that is being deleted is told as something wrong: %q", got)
	}
	part := onlyNotice(t, o, "goes-away")
	checkCalm(t, part, podinfoPage, "This app is being deleted", message)
	says(t, "the part", part, "missing now is no fault", "finalizer")
	if row := rowOf(t, s, podinfoKey); row.group != "working" {
		t.Errorf("the app is in the group %q, want \"On its way\"", row.group)
	}

	// The controller deletes a suspended app all the same.
	s = newSite(t, specOf(t, objs, "ModuleInstance", "suspend", true), apitest.AllowAll)
	o = overviewAt(t, s, podinfoPage)
	checkState(t, shownState(o.head, "controller"), "Controller", "work", "Being deleted", "")
	checkCalm(t, onlyNotice(t, o, "goes-away"), podinfoPage, "This app is being deleted", message)
	saysNot(t, "a suspended app that is being deleted", o.main, "to resume", "goes on running")
	if got := o.by(); len(got) != 0 {
		t.Errorf("a suspended app that is being deleted is told as something wrong: %q", got)
	}
	blocked := withCondition(t, specOf(t, objs, "ModuleInstance", "suspend", true), "ModuleInstance", "Ready", "False", "DeletionBlocked", "blocked")
	blocked = withCondition(t, blocked, "ModuleInstance", "Stalled", "True", "DeletionBlocked", "blocked")
	s = newSite(t, blocked, apitest.AllowAll)
	o = overviewAt(t, s, podinfoPage)
	checkState(t, shownState(o.head, "controller"), "Controller", "error", "Stuck", "")
	says(t, "a suspended app that cannot be deleted", o.main, "The app cannot be deleted completely")
	if row := rowOf(t, s, podinfoKey); row.group != "wrong" {
		t.Errorf("a suspended app that cannot be deleted is in the group %q", row.group)
	}
}
