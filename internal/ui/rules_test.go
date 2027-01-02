package ui

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds small rules of the pages that could break without a page that
// looks broken: a claim, a catalog, a condition or a run that says a little more
// or less than what is so.

// --- claims and catalogs ---

// TestAnAcceptedClaimSaysWhyItIsNotActive: the controller has one message for the
// acceptance and one for what is missing, and only the second one helps.
func TestAnAcceptedClaimSaysWhyItIsNotActive(t *testing.T) {
	const why = "Provider ModuleInstance default/backup-provider is not Ready"
	s := claimed(t, apitest.F1(t), func(r *v1.Registration) {
		r.Active, r.ActiveReason, r.ActiveMessage, r.Message = false, "ProviderNotReady", why, "the claim is accepted"
	})
	c, _, _ := claimAt(t, s, providerPage, backupClaim)
	says(t, "a claim that is not active", c, why, "ProviderNotReady")
	saysNot(t, "a claim that is not active", c, "the claim is accepted")
}

// TestACatalogFromAnotherClaimNamesIt: who looks for the catalog finds it.
func TestACatalogFromAnotherClaimNamesIt(t *testing.T) {
	reg := &v1.Registration{Name: "mine", Catalog: "example.com/backup@v1"}
	for name, tc := range map[string]struct {
		has  []v1.Catalog
		want string
	}{
		"from this claim":  {[]v1.Catalog{{Catalog: reg.Catalog, ContributedBy: "mine"}}, "By the Platform, from this claim"},
		"from another one": {[]v1.Catalog{{Catalog: reg.Catalog, ContributedBy: "theirs"}}, "By the Platform, from theirs"},
		"from no claim":    {[]v1.Catalog{{Catalog: reg.Catalog}}, "By the Platform, not from this claim"},
		"not at all":       {[]v1.Catalog{{Catalog: "example.com/other@v1", ContributedBy: "theirs"}}, "Not by the Platform"},
	} {
		if got := takenFrom(&v1.Platform{Catalogs: tc.has}, reg); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// TestAClaimThatTwoAppsHold names both, each with its page.
func TestAClaimThatTwoAppsHold(t *testing.T) {
	s := claimed(t, apitest.F1(t), func(r *v1.Registration) {
		r.HeldBy = append(r.HeldBy, v1.ObjectRef{Group: "opmodel.dev", Kind: "ModulePackage", Namespace: "pkg", Name: "second"})
	})
	row := lineOf(t, s, "/providers", "claim/"+backupClaim)
	says(t, "a claim that two apps hold", row, "backup-provider", "pkg/second")
	if firstNode(row, func(n *html.Node) bool {
		return n.Data == "a" && strings.HasPrefix(attr(n, "href"), "/packages/pkg/second")
	}) == nil {
		t.Error("the second app has no link to its page")
	}
}

// TestAClaimThatIsNotActiveIsCounted: it was accepted, whatever it waits for.
func TestAClaimThatIsNotActiveIsCounted(t *testing.T) {
	regs := []v1.Registration{{Verdict: verdictAccepted, Accepted: true, Active: true}, {Verdict: verdictAccepted, Accepted: true}, {Verdict: "Maybe"}}
	if got, want := claimsInWords(regs), "2 accepted, 1 not known"; got != want {
		t.Errorf("the claims read %q, want %q", got, want)
	}
}

// TestACatalogThatIsStillLoading is on its way: red is for one that failed.
func TestACatalogThatIsStillLoading(t *testing.T) {
	row := &catalogRow{Source: sourceSubscription}
	for name, tc := range map[string]struct {
		ready  *v1.Condition
		circle string
	}{
		"nothing is known yet":      {nil, circleWork},
		"the Platform works on it":  {&v1.Condition{Status: "Unknown"}, circleWork},
		"the Platform is fine":      {&v1.Condition{Status: "True"}, circleWork},
		"the Platform could not do": {&v1.Condition{Status: "False"}, circleError},
	} {
		if s := catalogStanding(row, tc.ready); s.Circle != tc.circle || s.Word != "Not loaded" {
			t.Errorf("%s: %q with the circle %q, want Not loaded with %q", name, s.Word, s.Circle, tc.circle)
		}
	}
}

// TestARefusedClaimFillsNoCatalog: of a catalog that the portal does not know,
// the page shows what a claim brings, and a refused one brings nothing.
func TestARefusedClaimFillsNoCatalog(t *testing.T) {
	s := claimed(t, apitest.F1(t), func(r *v1.Registration) { r.Verdict, r.Accepted, r.Active = verdictRefused, false, false })
	if got := contentsAt(t, s, catalogPage(backupCatalog)).members(); len(got) != 0 {
		t.Errorf("the catalog of a refused claim lists %d contracts, want none", len(got))
	}
}

// --- the graph ---

// TestWhatWasFoldedStaysFoldedInALiveUpdate: after "Open all" the address says
// that everything is open, and what was folded since has to be said too.
func TestWhatWasFoldedStaysFoldedInALiveUpdate(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	for _, page := range []string{graphTab(shopPage, "expand", "all", "close", shopComp("accounts")), shopPage + "?" + url.Values{"expand": {"all"}, "close": {shopComp("accounts")}}.Encode()} {
		main := findByID(parsed(t, s.get(t, page).body), "main")
		keeps := firstNode(main, func(n *html.Node) bool { return hasAttr(n, "data-keep") })
		if keeps == nil {
			t.Fatalf("%s keeps nothing", page)
		}
		if kept := keptBy(t, keeps); !slices.Equal(kept["close"], []string{shopComp("accounts")}) {
			t.Errorf("%s: data-keep has close=%q, want accounts", page, kept["close"])
		}
	}
	p := graphTab(shopPage, "expand", "all", "close", shopComp("accounts"))
	before := levelAt(t, s, p)
	after := levelAt(t, s, refreshed(t, p, before.kept(t)))
	if slices.Contains(before.open(), shopComp("accounts")) || !slices.Equal(after.open(), before.open()) {
		t.Errorf("open are %d components before a live update and %d after it", len(before.open()), len(after.open()))
	}
}

// --- what is wrong, and what is no fault ---

// TestWhenTheControllerTriesAgain: the interval of a package is the one of its
// source, and says nothing about another failure.
func TestWhenTheControllerTriesAgain(t *testing.T) {
	for reason, want := range map[string]string{reasonSourceNotReady: "The controller tries again every 10 min.", "ApplyFailed": "The controller tries again."} {
		v := &ownerView{Kind: packageKind, Package: &v1.Package{}}
		v.Package.Interval = "10m0s"
		v.Reconcile = v1.Reconcile{State: stateFailed, Retrying: true, Reason: reason}
		if got := controllerTrouble(v, &v1.Graph{}, appLinks{}).Notes; !slices.Contains(got, want) {
			t.Errorf("%s: the notes are %q, want %q", reason, got, want)
		}
	}
}

// TestASecretIsNoCause: nobody may read one, so it says nothing about the health.
func TestASecretIsNoCause(t *testing.T) {
	unread := func(access string) v1.InventoryObject {
		return v1.InventoryObject{Ref: v1.ObjectRef{Kind: "Secret", Namespace: "a", Name: "key"}, Access: access}
	}
	for access, want := range map[string]string{
		v1.AccessWithheld:  "The portal found no reason.",
		v1.AccessForbidden: "An object that you may not read can be the cause.",
	} {
		v := shopOf(unread(access))
		v.Health.State = healthDegraded
		if got, _ := healthTrouble(v, appLinks{}); !slices.Equal(got.Notes, []string{want}) {
			t.Errorf("an object that is %s: %q, want %q", access, got.Notes, want)
		}
	}
}

// TestABrokenObjectWithoutAReason says so.
func TestABrokenObjectWithoutAReason(t *testing.T) {
	const word = "The cluster gives no reason."
	for reason, want := range map[string]bool{"": true, "Late": false} {
		got, _ := healthTrouble(shopOf(workload("Deployment", "web", healthDegraded, reason)), appLinks{})
		if slices.Contains(got.Notes, word) != want {
			t.Errorf("with the reason %q the notes are %q", reason, got.Notes)
		}
	}
}

// TestWhereAMessageNamesAnObject: its whole name and no longer one, also at the
// end of a sentence, and the first place counts.
func TestWhereAMessageNamesAnObject(t *testing.T) {
	const name = "Deployment a/web"
	for text, want := range map[string]int{
		"Deployment a/web":                        0,
		"changed: Deployment a/web.":              9,
		"changed: Deployment a/web, and more":     9,
		"changed: Deployment a/web: replicas":     9,
		"Deployment a/web-2":                      -1,
		"Deployment a/web.example":                -1,
		"XDeployment a/web":                       -1,
		"Deployment a/web-2 and Deployment a/web": 23,
		"Deployment a/webs Deployment a/web.":     18,
		"nothing":                                 -1,
		"":                                        -1,
	} {
		if got := placeOf(text, name); got != want {
			t.Errorf("%q names it at %d, want %d", text, got, want)
		}
	}
}

// TestAChangeOfASuspendedApp: nothing is put back until it is resumed.
func TestAChangeOfASuspendedApp(t *testing.T) {
	const word = "While the app is suspended, it puts nothing back."
	change := v1.Condition{Type: "Drifted", Status: "True", Reason: "DriftDetected", Message: "x"}
	for state, want := range map[string]bool{stateSuspended: true, stateApplied: false} {
		n, ok := driftNotice(&ownerView{Kind: instanceKind, Reconcile: v1.Reconcile{State: state, Notes: []v1.Condition{change}}}, appLinks{})
		if !ok || strings.Contains(n.Next, word) != want {
			t.Errorf("an app that is %s: %q", state, n.Next)
		}
	}
}

// --- versions, runs and the rest of an app ---

// TestAnUndoOfAnUndo: version 6 is 4 again, which was 1 again. So 4 and 1 are what
// runs, and the command must not offer them under their older numbers.
func TestAnUndoOfAnUndo(t *testing.T) {
	undone := []v1.Revision{
		broughtBack(version(6, "v1", 1, true, v1.RestoreExact), 4), version(5, "v5", 2, true, v1.RestoreExact),
		broughtBack(version(4, "v1", 3, true, v1.RestoreExact), 1),
	}
	first := version(1, "v1", 6, true, v1.RestoreExact)
	if got := goBackTo(append(slices.Clone(undone), first)); got != 0 {
		t.Errorf("the command goes back to %d, which runs already or was left", got)
	}
	if got := goBackTo(append(slices.Clone(undone), version(2, "v2", 5, true, v1.RestoreExact), first)); got != 2 {
		t.Errorf("the command goes back to %d, want 2", got)
	}
}

// TestWhoAppliesAnAppOfTheCLI: nobody in the cluster does.
func TestWhoAppliesAnAppOfTheCLI(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	if got := factNamed(t, overviewAt(t, s, cliPage).about, "applied as"); got != "the person at the CLI" {
		t.Errorf("an app of the CLI is applied as %q", got)
	}
	if got := factNamed(t, overviewAt(t, s, podinfoPage).about, "applied as"); got == "" || strings.Contains(got, "CLI") {
		t.Errorf("an app of the controller is applied as %q", got)
	}
}

// TestARunThatHasNotEnded has the time at which it began.
func TestARunThatHasNotEnded(t *testing.T) {
	began, ended := ago(time.Hour), ago(time.Minute)
	runs := pastRuns([]v1.HistoryEntry{{StartedAt: &began}, {StartedAt: &began, FinishedAt: &ended, Outcome: outcomeOK}})
	if runs[0].At == nil || !runs[0].At.Equal(began) || runs[1].At == nil || !runs[1].At.Equal(ended) {
		t.Errorf("the runs have the times %v and %v, want the beginning and the end", runs[0].At, runs[1].At)
	}
}

// TestLatelyHasTheTimeOfWhatItTells: a failed undo has a time of its own, and the
// word of the line is about the apply.
func TestLatelyHasTheTimeOfWhatItTells(t *testing.T) {
	since, later := ago(time.Hour), ago(time.Minute)
	a := app("a", "x", stateApplied, healthHealthy, recorded(ago(2*time.Hour), since), func(it *v1.InstanceSummary) {
		it.Reconcile.Notes = []v1.Condition{{Type: "Drifted", Status: "True", Reason: reasonUndoGivenUp, LastTransitionTime: &later}}
	}).instance
	l, ok := latest(&installedRow{Kind: instanceKind.Topic, Namespace: "a", Name: "x", Reconcile: a.Reconcile, LastApplied: a.LastAppliedAt})
	if !ok || l.Word != "Applied" || l.Circle != circleDone || !l.At.Equal(since) {
		t.Errorf("the line reads %q with the circle %q at %v, want Applied at %v", l.Word, l.Circle, l.At, since)
	}
}

// TestASecretHasNothingOfItsOwnToOpen: no events and no YAML, whatever the read
// API says about the right to read it.
func TestASecretHasNothingOfItsOwnToOpen(t *testing.T) {
	for kind, want := range map[string]bool{"Secret": false, "ConfigMap": true} {
		n := &v1.GraphNode{Kind: kindObject, Ref: &v1.ObjectRef{Version: "v1", Kind: kind, Namespace: "a", Name: "key"}}
		if got := (&detailsView{nodePanel: &nodePanel{}}).ofItsOwn(n); got != want {
			t.Errorf("a %s has events and YAML: %t, want %t", kind, got, want)
		}
	}
}

// --- conditions and logs ---

// TestAToneThatNobodyKnows is not known, and never looks fine (portal:D19:R3). A
// condition that is as it should be says nothing about what to do.
func TestAToneThatNobodyKnows(t *testing.T) {
	for tone, want := range map[string]string{"normal": circleDone, "abnormal": circleError, "glowing": circleUnknown, "": circleUnknown} {
		rows := conditionRows([]v1.Condition{{Type: "Ready", Tone: tone, NextStep: "Look."}})
		if rows[0].Circle != want {
			t.Errorf("the tone %q has the circle %q, want %q", tone, rows[0].Circle, want)
		}
		if got := rows[0].Next(); (got == "") != (tone == "normal") {
			t.Errorf("the tone %q says to do %q", tone, got)
		}
	}
}

// TestTheHintAboveALog: one for a container that keeps crashing, one for a
// container that did not start, and none for one that runs.
func TestTheHintAboveALog(t *testing.T) {
	v := &ownerView{Base: podinfoPage}
	for reason, want := range map[string]string{crashLoop: hintRestarting, "ImagePullBackOff": hintNotStarted, "": ""} {
		got := hintOf(&logPane{Reason: reason, PodValue: "/Pod/a/web"}, v)
		if got.Text != want || (want != "") != strings.Contains(got.Href, "tab=events") {
			t.Errorf("%q: %q leading to %q, want %q", reason, got.Text, got.Href, want)
		}
	}
}

// --- what is well only as far as one can see ---

// TestAllIsWellSaysWhatWasLeftOut: a reader without Pods has apps that are well,
// and the number says for how many nobody looked below the workloads.
func TestAllIsWellSaysWhatWasLeftOut(t *testing.T) {
	note := func(rule apitest.Rule) string {
		_, tallies := homeAt(t, newSite(t, apitest.F1(t), rule), "/").tallies()
		for group, a := range tallies {
			if small := firstNode(a, isTag("small")); small != nil && group != "fine" {
				t.Errorf("the group %s has a note: %q", group, wordsOf(small))
			}
		}
		return wordsOf(firstNode(tallies["fine"], isTag("small")))
	}
	if got := note(apitest.DenyResources("pods")); got != "4 of them without their Pods, which could not be read" {
		t.Errorf("without Pods the note is %q", got)
	}
	if got := note(apitest.AllowAll); got != "" {
		t.Errorf("for who reads everything the note is %q, want none", got)
	}

	// The controller lacks the right to compare one of them.
	const hand = "1 of them not compared, so a change by hand would not show"
	objs := withCondition(t, apitest.F1(t), "ModuleInstance", "Drifted", "Unknown", "DriftCheckForbidden", "may not patch")
	for want, rule := range map[string]apitest.Rule{
		hand: apitest.AllowAll, "4 of them without their Pods, which could not be read; " + hand: apitest.DenyResources("pods"),
	} {
		_, tallies := homeAt(t, newSite(t, objs, rule), "/").tallies()
		if got := wordsOf(firstNode(tallies["fine"], isTag("small"))); got != want {
			t.Errorf("the note is %q, want %q", got, want)
		}
	}
	// A change that is only seen late was looked for.
	late := withCondition(t, apitest.F1(t), "ModuleInstance", "Drifted", "False", "WatchForbidden", "may not watch")
	_, tallies := homeAt(t, newSite(t, late, apitest.AllowAll), "/").tallies()
	if small := firstNode(tallies["fine"], isTag("small")); small != nil {
		t.Errorf("an app whose changes are seen late is counted: %q", wordsOf(small))
	}
}

// TestFlappingStandsBesideDegraded: on Home, in Installed, at the top of the app,
// in its tree and in the details, also for who only hears the page.
func TestFlappingStandsBesideDegraded(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	marks := func(n *html.Node) (out []string) {
		for _, m := range descendants(n, func(n *html.Node) bool { return attr(n, "data-mark") == "flapping" }) {
			out = append(out, wordsOf(m))
			if firstNode(m, isTag("svg")) == nil {
				t.Errorf("the mark %q has no icon", wordsOf(m))
			}
		}
		return out
	}
	one := []string{"flapping"}
	const key = "instance/" + apitest.CommerceNamespace + "/" + apitest.CommerceName
	if got := marks(homeAt(t, s, "/").need(t, key)); !slices.Equal(got, one) {
		t.Errorf("Home marks the app with %q", got)
	}
	if got := marks(parsed(t, s.get(t, "/installed").body)); !slices.Equal(got, one) {
		t.Errorf("Installed has the marks %q, want the one of the app that crashes", got)
	}
	o := overviewAt(t, s, shopPage)
	if got := marks(o.head); !slices.Equal(got, one) {
		t.Errorf("the head has the marks %q", got)
	}
	// The component, its Deployment and the Pod. Its ReplicaSet says nothing.
	if got := marks(o.tree); len(got) != 3 {
		t.Errorf("the tree has %d marks, want 3", len(got))
	}
	_, side := detailsAt(t, s, shopPage, shopPod, "")
	if got := marks(side); !slices.Equal(got, one) {
		t.Errorf("the details of the Pod have the marks %q", got)
	}
	if b := levelAt(t, s, graphTab(shopPage)).box(t, shopComp("payments")); !strings.Contains(attr(b.a, "aria-label"), "Degraded, flapping") {
		t.Errorf("the box of the component is called %q", attr(b.a, "aria-label"))
	}
	if flaps(healthMissing, true) || flaps(healthDegraded, false) {
		t.Error("the mark stands beside something else than an app that is degraded by a crash loop")
	}
}

// TestHowOldAReadingIs: the portal says when it read what it does not follow, and
// nothing about the rest.
func TestHowOldAReadingIs(t *testing.T) {
	older, newer := ago(4*time.Minute), ago(20*time.Second)
	polled := map[string]time.Time{"Service": older, "Deployment": newer}
	s := mount(t, rewriting(t, apitest.New(t, apitest.F1(t), apitest.AllowAll), func(p string, doc map[string]any) {
		if p != "/instances/default/podinfo" {
			return
		}
		eachMap(doc["components"], func(m map[string]any) {
			if ref, ok := m["ref"].(map[string]any); ok {
				if at, ok := polled[fmt.Sprint(ref["kind"])]; ok {
					m["live"], m["evaluatedAt"] = false, at
				}
			}
		})
	}))
	for name, tc := range map[string]struct {
		node, says string
		at         time.Time
	}{
		"the app":       {"mi:default/podinfo", "The oldest was read", older},
		"an object":     {"obj:_/Service/default/podinfo-podinfo", "It was read", older},
		"what is newer": {"obj:apps/Deployment/default/podinfo-podinfo", "It was read", newer},
	} {
		_, side := detailsAt(t, s, podinfoPage, tc.node, "")
		got := factsIn(side)["not live"]
		if !strings.Contains(got, tc.says) || !slices.Contains(timesIn(side), tc.at.UTC().Format(time.RFC3339)) {
			t.Errorf("%s: says %q with the times %q, want %q and %s", name, got, timesIn(side), tc.says, tc.at)
		}
	}
	_, side := detailsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage, "mi:default/podinfo", "")
	if got, is := factsIn(side)["not live"]; is {
		t.Errorf("an app that is followed live says %q", got)
	}
}
