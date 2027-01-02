package ui

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds what Home tells about the Platform: its facts, its
// conditions and its events.

// --- what the tests build and read ---

// f1PlatformReady is F1 with the Platform's Ready condition set to status,
// reason and message, as the controller would write it.
func f1PlatformReady(t *testing.T, status, reason, message string) []*unstructured.Unstructured {
	t.Helper()
	objs := apitest.F1(t)
	found := false
	for _, o := range objs {
		if o.GetKind() != "Platform" {
			continue
		}
		conds, _, err := unstructured.NestedSlice(o.Object, "status", "conditions")
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range conds {
			if m, ok := c.(map[string]any); ok && m["type"] == conditionReady {
				m["status"], m["reason"], m["message"] = status, reason, message
				found = true
			}
		}
		if err := unstructured.SetNestedSlice(o.Object, conds, "status", "conditions"); err != nil {
			t.Fatal(err)
		}
	}
	if !found {
		t.Fatal("the F1 capture has no Platform Ready condition")
	}
	return objs
}

// fact is one fact of the Platform on Home.
func (h home) fact(t *testing.T, name string) *html.Node {
	t.Helper()
	n := firstNode(h.platform, func(n *html.Node) bool { return n.Data == "dd" && attr(n, "data-fact") == name })
	if n == nil {
		t.Fatalf("the Platform has no fact %q: %s", name, wordsOf(h.platform))
	}
	return n
}

// fold is one of the two parts of Home that are folded.
func (h home) fold(t *testing.T, id string) *html.Node {
	t.Helper()
	n := findByID(h.main, id)
	if n == nil || n.Data != "details" || firstNode(n, isTag("summary")) == nil {
		t.Fatalf("Home has no details#%s with a summary", id)
	}
	return n
}

// --- its facts ---

// TestThePlatformOnF1: its state, its type, both versions, and how many
// catalogs and claims there are, each with the way to their page.
func TestThePlatformOnF1(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	h := homeAt(t, s, "/")
	if circle, word := stateIn(h.fact(t, "state")); circle != "done" || word != "Applied" {
		t.Errorf("the Platform reads %q with the circle %q", word, circle)
	}
	for name, want := range map[string]string{"type": "kubernetes", "controller": "v1.0.0-beta.9", "kubernetes": "v1.36.1", "providers": "1 accepted, 1 refused"} {
		if got := wordsOf(h.fact(t, name)); !strings.EqualFold(got, want) {
			t.Errorf("the fact %s reads %q, want %q", name, got, want)
		}
	}
	if got := wordsOf(h.fact(t, "catalogs")); !regexp.MustCompile(`^2\b`).MatchString(got) {
		t.Errorf("the catalogs read %q, want 2 in use", got)
	}
	for name, page := range map[string]string{"catalogs": "/catalogs", "providers": "/providers"} {
		if got := attr(firstNode(h.fact(t, name), isTag("a")), "href"); got != page {
			t.Errorf("the fact %s leads to %q, want %q", name, got, page)
		}
	}
	// The numbers are the ones of the pages that they lead to.
	inUse := 0
	for _, r := range appRows(t, s.get(t, "/catalogs").body) {
		if _, word := stateIn(r.node); word == "In use" {
			inUse++
		}
	}
	accepted, refused := len(listed(t, s, "/providers?pstatus=accepted")), len(listed(t, s, "/providers?pstatus=refused"))
	if inUse != 2 || accepted != 1 || refused != 1 {
		t.Errorf("the pages list %d catalogs in use and %d and %d claims", inUse, accepted, refused)
	}
	if !follows(h.platform, platformTopic) {
		t.Error("the part does not follow the Platform")
	}
	if lockOn(h.platform) != nil {
		t.Errorf("a lock stands at the Platform: %s", wordsOf(h.platform))
	}
}

// TestThePlatformHasTheStateOfTheController, in the words of every page.
func TestThePlatformHasTheStateOfTheController(t *testing.T) {
	for state, want := range map[string][2]string{
		"Applied": {"done", "Applied"}, "Failed": {"error", "Failed"}, "Stalled": {"error", "Stuck"},
		"Reconciling": {"work", "Applying"}, "Suspended": {"stopped", "Suspended"}, "Sleeping": {"unknown", notKnown},
	} {
		s := having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) { p.Reconcile.State = state })
		if circle, word := stateIn(homeAt(t, s, "/").fact(t, "state")); circle != want[0] || word != want[1] {
			t.Errorf("%s reads %q with the circle %q, want %q and %q", state, word, circle, want[1], want[0])
		}
	}
}

// TestTheClaimsInNumbers: each verdict with its number, and none that no claim
// has.
func TestTheClaimsInNumbers(t *testing.T) {
	verdicts := func(vs ...string) *site {
		return having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) {
			p.Registrations = []v1.Registration{}
			for i, v := range vs {
				ok := v == verdictAccepted || v == verdictRemovalBlocked
				p.Registrations = append(p.Registrations, v1.Registration{Name: fmt.Sprintf("claim-%d", i), Catalog: "c@v0", Verdict: v, Accepted: ok, Active: ok})
			}
		})
	}
	h := homeAt(t, verdicts(verdictAccepted, verdictAccepted, verdictRefused, verdictPending, verdictPending, verdictPending, verdictRemovalBlocked), "/")
	if got, want := strings.ToLower(wordsOf(h.fact(t, "providers"))), "2 accepted, 1 refused, 3 waiting, 1 blocked"; got != want {
		t.Errorf("the providers read %q, want %q", got, want)
	}
	h = homeAt(t, verdicts(verdictAccepted), "/")
	if got := strings.ToLower(wordsOf(h.fact(t, "providers"))); got != "1 accepted" {
		t.Errorf("one claim reads %q", got)
	}
	none := homeAt(t, verdicts(), "/").fact(t, "providers")
	if got := wordsOf(none); got == "" || strings.Contains(got, "accepted") || lockOn(none) != nil {
		t.Errorf("no claim at all reads %q", got)
	}
}

// TestHomeNamesTheControllerVersion: the one that the status of the Platform
// has. It differs from the one of the capture, so the test proves which field
// is read.
func TestHomeNamesTheControllerVersion(t *testing.T) {
	const want = "v1.0.0-beta.99"
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() == kindPlatform {
			if err := unstructured.SetNestedField(o.Object, want, "status", "controllerVersion"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := wordsOf(homeAt(t, newSite(t, objs, apitest.AllowAll), "/").fact(t, "controller")); got != want {
		t.Errorf("the version of the controller reads %q, want %q", got, want)
	}
	// What no document carries is not known.
	s := withCluster(t, http.StatusOK, strings.Replace(clusterDoc(t, "dev", ""), `"kubernetesVersion":"v1.36.1",`, "", 1))
	if got := wordsOf(homeAt(t, s, "/").fact(t, "kubernetes")); got != notKnown {
		t.Errorf("a version that nobody knows reads %q", got)
	}
}

// --- what may not be read ---

// TestAPlatformThatMayNotBeRead: its part is locked, and the apps are told.
func TestAPlatformThatMayNotBeRead(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.DenyResources("platforms"))
	h := homeAt(t, s, "/")
	says(t, "the part", lockOn(h.platform), "Platform")
	saysNot(t, "the part", h.platform, "0 in use", "0 accepted", "there is no platform")
	checkWrong(t, "the apps", h, packageKey)
	checkTallies(t, "the apps", s, h, map[string]int{"wrong": 1, "working": 0, "changed": 0, "suspended": 0, "fine": 6})
	// One that does not answer is not there either, and is not locked.
	h = homeAt(t, mount(t, failing(apitest.New(t, apitest.F1(t), apitest.AllowAll), "/platform")), "/")
	says(t, "a Platform that does not answer", h.platform, "did not answer")
	if lockOn(h.platform) != nil {
		t.Errorf("a Platform that does not answer is locked: %s", wordsOf(h.platform))
	}
	checkWrong(t, "a Platform that does not answer", h, packageKey)
}

// TestClaimsThatMayNotBeRead: the line of the providers is locked, no number of
// refused claims stands anywhere, and the rest of the Platform is told.
func TestClaimsThatMayNotBeRead(t *testing.T) {
	h := homeAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")), "/")
	providers := h.fact(t, "providers")
	if lockOn(h.platform) == nil || lockOn(providers) == nil && !hasClass(providers, "locked") {
		t.Errorf("the providers are not locked: %s", wordsOf(h.platform))
	}
	if got := wordsOf(h.main); regexp.MustCompile(`(?i)\b\d+ (refused|accepted|waiting|blocked)`).MatchString(got) {
		t.Errorf("Home counts claims that the reader may not read: %s", got)
	}
	if got := wordsOf(h.fact(t, "catalogs")); !strings.HasPrefix(got, "2") {
		t.Errorf("the catalogs read %q", got)
	}
	checkWrong(t, "the apps", h, packageKey)
}

// TestAClusterWithoutAPlatform says so in words, and it is no error.
func TestAClusterWithoutAPlatform(t *testing.T) {
	s := newSite(t, lacking(t, apitest.F1(t), kindPlatform, "cluster"), apitest.AllowAll)
	h := homeAt(t, s, "/")
	says(t, "the part", h.platform, "no Platform")
	saysNot(t, "the part", h.platform, "did not answer", "locked", "may not", "not_found", "error")
	if lockOn(h.platform) != nil || firstNode(h.platform, func(n *html.Node) bool { return attr(n, "data-by") == "error" }) != nil {
		t.Errorf("a cluster without a Platform shows a lock or an error: %s", wordsOf(h.platform))
	}
	checkTallies(t, "the apps", s, h, map[string]int{"wrong": 1, "working": 0, "changed": 0, "suspended": 0, "fine": 6})
}

// --- its conditions ---

// TestTheConditionsOfThePlatform: folded, each as the controller wrote it, and
// open at the address that asks for them.
func TestTheConditionsOfThePlatform(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	want := apiDoc[v1.Platform](t, s, "/platform").Conditions
	if len(want) != 2 {
		t.Fatalf("the Platform has %d conditions, want two", len(want))
	}
	for address, open := range map[string]bool{"/": false, "/?open=conditions": true, "/?open=nothing": false} {
		n := homeAt(t, s, address).fold(t, "platform-conditions")
		if hasAttr(n, "open") != open {
			t.Errorf("%s: the conditions are open: %v, want %v", address, !open, open)
		}
		says(t, address, firstNode(n, isTag("summary")), "Conditions")
		lines := map[string]*html.Node{}
		for _, tr := range descendants(n, func(e *html.Node) bool { return e.Data == "tr" && hasAttr(e, "data-condition") }) {
			lines[attr(tr, "data-condition")] = tr
		}
		checkConditions(t, address, lines, want)
	}
}

// --- its events ---

// claimFeeds are the feeds of events that Home reads.
var claimFeeds = []string{"/platform/events", "/platform/registrations/" + backupClaim + "/events", "/platform/registrations/" + refusedClaim + "/events"}

// laterEvents is objs with two more events of the Platform and two of the claim
// that is in use, each at a time of its own.
func laterEvents(t *testing.T, objs []*unstructured.Unstructured) []*unstructured.Unstructured {
	t.Helper()
	var like *unstructured.Unstructured
	for _, o := range objs {
		if kind, _, _ := unstructured.NestedString(o.Object, "regarding", "kind"); o.GetKind() == "Event" && kind == kindPlatform {
			like = o
		}
	}
	if like == nil {
		t.Fatal("F1 holds no event of the Platform to copy")
	}
	out := slices.Clone(objs)
	for i, about := range [][2]string{{kindPlatform, "cluster"}, {kindRegistration, backupClaim}, {kindPlatform, "cluster"}, {kindRegistration, backupClaim}} {
		o := like.DeepCopy()
		o.SetName(fmt.Sprintf("later-%d", i))
		o.SetUID(types.UID(fmt.Sprintf("00000000-0000-0000-0000-00000000e3e%d", i)))
		at := ago(time.Duration(4-i) * time.Minute).Format(time.RFC3339)
		delete(o.Object, "series")
		delete(o.Object, "eventTime")
		o.Object["deprecatedFirstTimestamp"], o.Object["deprecatedLastTimestamp"], o.Object["deprecatedCount"] = at, at, int64(1)
		o.Object["reason"] = fmt.Sprintf("Later%d", i)
		ref, _, _ := unstructured.NestedMap(o.Object, "regarding")
		ref["kind"], ref["name"] = about[0], about[1]
		delete(ref, "uid")
		o.Object["regarding"] = ref
		out = append(out, o)
	}
	return out
}

// TestTheEventsOnHome: folded, the ones of the Platform and of each claim in
// one table, the newest first, as the tab Events of an app has them.
func TestTheEventsOnHome(t *testing.T) {
	s := newSite(t, laterEvents(t, apitest.F1(t)), apitest.AllowAll)
	want := make([]v1.Event, 0, 6)
	for _, feed := range claimFeeds {
		want = append(want, apiDoc[v1.EventList](t, s, feed).Items...)
	}
	slices.SortStableFunc(want, func(a, b v1.Event) int { return b.LastSeen.Compare(*a.LastSeen) })
	if len(want) < 6 {
		t.Fatalf("the capture has %d events, so this checks little", len(want))
	}
	n := homeAt(t, s, "/").fold(t, "platform-events")
	if hasAttr(n, "open") {
		t.Error("the events are open when nobody asked for them")
	}
	says(t, "the fold", firstNode(n, isTag("summary")), "Events")
	rows := eventLines(n)
	if len(rows) != len(want) {
		t.Fatalf("the table has %d lines, want %d", len(rows), len(want))
	}
	for i, row := range rows {
		e, words := want[i], wordsOf(row)
		if attr(row, "data-type") != e.Type || !strings.Contains(words, e.Reason) || !strings.Contains(words, strings.Join(strings.Fields(e.Note), " ")) {
			t.Errorf("line %d reads %q, want %s %s with its message", i+1, words, e.Type, e.Reason)
		}
		checkTimes(t, "events", row, e.LastSeen.Format(time.RFC3339))
		// The object of a line leads to its events alone.
		to := firstNode(row, func(a *html.Node) bool { return a.Data == "a" && query(t, a).Has("eresource") })
		if got := query(t, to).Get("eresource"); got != eresourceOf(e) {
			t.Errorf("line %d leads to the events of %q, want %q", i+1, got, eresourceOf(e))
		}
	}
	for _, topic := range []string{"events:platform", "events:registration:" + backupClaim, "events:registration:" + refusedClaim} {
		if !follows(n, topic) {
			t.Errorf("the events do not follow %s", topic)
		}
	}
}

// eresourceOf is the object of an event in the field Resource, as old links
// have it.
func eresourceOf(e v1.Event) string {
	if e.Regarding.Kind == kindPlatform {
		return "platform"
	}
	return "registration:" + e.Regarding.Name
}

// pickedIn is the value of the option that is selected by name, or "".
func pickedIn(f *filterField) string {
	for _, o := range f.options {
		if o.selected != "" {
			return o.value
		}
	}
	return ""
}

// TestTheFieldOfTheEventsOnHome: an address that has the parameter opens the
// events and leaves the ones of that object, and a value that there is not is
// named and not applied.
func TestTheFieldOfTheEventsOnHome(t *testing.T) {
	s := newSite(t, laterEvents(t, apitest.F1(t)), apitest.AllowAll)
	all := len(eventLines(homeAt(t, s, "/").fold(t, "platform-events")))
	for value, feed := range map[string]string{"platform": claimFeeds[0], "registration:" + backupClaim: claimFeeds[1], "registration:" + refusedClaim: claimFeeds[2]} {
		n := homeAt(t, s, "/?eresource="+url.QueryEscape(value)).fold(t, "platform-events")
		if !hasAttr(n, "open") {
			t.Errorf("%s: the events are not open", value)
		}
		if got, want := len(eventLines(n)), len(apiDoc[v1.EventList](t, s, feed).Items); got != want || got == 0 {
			t.Errorf("%s: the table has %d lines, want %d", value, got, want)
		}
		f := fieldLabelled(n, "Resource")
		if f == nil || f.name != "eresource" {
			t.Errorf("%s: there is no field Resource with the name eresource", value)
			continue
		}
		if picked := pickedIn(f); picked != value {
			t.Errorf("%s: the field shows %q", value, f.chosen())
		}
		if len(f.options) != 4 || f.options[0].value != "" || f.options[0].text == "" {
			t.Errorf("%s: the field offers %+v, want an empty choice in words, the Platform and two claims", value, f.options)
		}
	}
	n := homeAt(t, s, "/?eresource=registration:nope").fold(t, "platform-events")
	if got := len(eventLines(n)); got != all || !hasAttr(n, "open") {
		t.Errorf("an object that there is not leaves %d lines of %d, open %v", got, all, hasAttr(n, "open"))
	}
	says(t, "an object that there is not", n, "ignored", "registration:nope")
	// A press on the field keeps what the address has besides.
	form := firstNode(homeAt(t, s, "/?open=conditions&eresource=platform").fold(t, "platform-events"), isTag("form"))
	if attr(form, "action") != "/" && !strings.HasPrefix(attr(form, "action"), "/#") {
		t.Errorf("the field sends to %q, want Home", attr(form, "action"))
	}
}

// TestTheEventsOnHomeThatCouldNotBeRead: the feed is named, and the others are
// told.
func TestTheEventsOnHomeThatCouldNotBeRead(t *testing.T) {
	api := apitest.New(t, apitest.F1(t), apitest.AllowAll)
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for i, name := range map[int]string{0: "Platform", 2: refusedClaim} {
		n := homeAt(t, mount(t, failing(api, claimFeeds[i])), "/").fold(t, "platform-events")
		want := 0
		for j, feed := range claimFeeds {
			if j != i {
				want += len(apiDoc[v1.EventList](t, s, feed).Items)
			}
		}
		if got := len(eventLines(n)); got != want {
			t.Errorf("without the events of %s the table has %d lines, want the %d others", name, got, want)
		}
		says(t, "the events without "+name, n, name, "could not be read")
	}
	// Nobody may read an event, or the claims: nothing says that none happened.
	for name, rule := range map[string]apitest.Rule{"events": apitest.DenyResources("events"), "the Platform": apitest.DenyResources("platforms", "transformerregistrations")} {
		n := homeAt(t, newSite(t, apitest.F1(t), rule), "/").fold(t, "platform-events")
		if got := len(eventLines(n)); got != 0 {
			t.Errorf("a reader without %s sees %d events", name, got)
		}
		saysNot(t, "a reader without "+name, n, "nothing in the last hour")
	}
}
