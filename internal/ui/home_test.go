package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/html"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds Home, the page at /: what is wrong, the number of apps in
// each group, and what the controller recorded last. The part about the
// Platform stands in platform_test.go, and the number beside Home in the side
// in side_test.go.

// --- what the tests build and read ---

// home is the page at /, taken apart.
type home struct {
	body                            string
	doc, main                       *html.Node
	wrong, groups, platform, lately *html.Node
}

// homeAt reads Home at the address p, which has to have each of its parts.
func homeAt(t *testing.T, s *site, p string) home {
	t.Helper()
	res := s.get(t, p)
	// As the other pages, Home can answer with the status of a read that failed.
	if res.status != http.StatusOK && res.status != http.StatusServiceUnavailable {
		t.Fatalf("GET %s = %d", p, res.status)
	}
	h := home{body: res.body, doc: parsed(t, res.body)}
	h.main = findByID(h.doc, "main")
	var lacks []string
	for _, part := range []struct {
		id string
		n  **html.Node
	}{{"wrong", &h.wrong}, {"groups", &h.groups}, {"platform", &h.platform}, {"lately", &h.lately}} {
		if *part.n = findByID(h.main, part.id); *part.n == nil || (*part.n).Data != "section" {
			lacks = append(lacks, "section#"+part.id)
		}
	}
	if len(lacks) > 0 {
		t.Fatalf("%s is not Home: it has no %s", p, strings.Join(lacks, ", "))
	}
	return h
}

// needs are the rows of what is wrong, in order.
func (h home) needs() []*html.Node {
	list := firstNode(h.wrong, func(n *html.Node) bool { return hasAttr(n, "data-keep-order") })
	return descendants(list, func(n *html.Node) bool { return hasClass(n, "need") })
}

// keys say which rows there are.
func (h home) keys() []string {
	rows := h.needs()
	out := make([]string, 0, len(rows))
	for _, n := range rows {
		out = append(out, attr(n, "data-key"))
	}
	return out
}

// need is the one row with this key.
func (h home) need(t *testing.T, key string) *html.Node {
	t.Helper()
	var found []*html.Node
	for _, n := range h.needs() {
		if attr(n, "data-key") == key {
			found = append(found, n)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d rows are for %s, want one. The rows are %q", len(found), key, h.keys())
	}
	return found[0]
}

// heading is what Home says about how much is wrong.
func (h home) heading() string { return wordsOf(firstNode(h.wrong, isTag("h2"))) }

// things is the heading for so many rows.
func things(n int) string {
	switch n {
	case 0:
		return "Nothing is wrong"
	case 1:
		return "1 thing is wrong"
	}
	return strconv.Itoa(n) + " things are wrong"
}

// checkWrong: Home has exactly these rows in this order, and its heading and
// its data-count say how many.
func checkWrong(t *testing.T, what string, h home, want ...string) {
	t.Helper()
	if got := h.keys(); !slices.Equal(got, want) && len(got)+len(want) > 0 {
		t.Errorf("%s: the rows are\n%q, want\n%q", what, got, want)
	}
	if got := h.heading(); got != things(len(want)) {
		t.Errorf("%s: the heading is %q, want %q", what, got, things(len(want)))
	}
	if got := attr(h.wrong, "data-count"); got != strconv.Itoa(len(want)) {
		t.Errorf("%s: data-count is %q, want %d", what, got, len(want))
	}
}

// contextOf is the message of the cluster in a row.
func contextOf(n *html.Node) string {
	return wordsOf(firstNode(n, func(e *html.Node) bool { return e.Data == "p" && hasClass(e, "context") }))
}

// openOf is where the button "Open" of a row leads.
func openOf(t *testing.T, n *html.Node) string {
	t.Helper()
	a := firstNode(n, func(e *html.Node) bool { return e.Data == "a" && hasClass(e, "button") })
	if a == nil || !strings.HasPrefix(wordsOf(a), "Open") {
		t.Errorf("the row %s has no button Open: %s", attr(n, "data-key"), wordsOf(n))
		return ""
	}
	return attr(a, "href")
}

// statesOf are the states that stand in n, each with its name, its circle and
// its word.
func statesOf(n *html.Node) []string {
	all := descendants(n, func(e *html.Node) bool {
		return hasAttr(e, "data-axis") && (hasClass(e, "stated") || hasClass(e, "standing"))
	})
	out := make([]string, 0, len(all))
	for _, e := range all {
		circle, said := attr(firstNode(e, isCircle), "data-state"), e
		if in := firstNode(e, withClass("standing")); in != nil {
			said = in
		}
		word := strings.TrimSpace(strings.TrimPrefix(wordsOf(said), wordsOf(firstNode(said, withClass("axis")))))
		out = append(out, attr(e, "data-axis")+": "+word+" ("+circle+")")
	}
	return out
}

// timesIn are the times that stand in n.
func timesIn(n *html.Node) []string {
	times := descendants(n, isTag("time"))
	out := make([]string, 0, len(times))
	for _, e := range times {
		out = append(out, attr(e, "datetime"))
	}
	return out
}

// lockOn is the part of n that says that something is locked, or nil. It has
// a lock and words.
func lockOn(n *html.Node) *html.Node {
	return firstNode(n, func(e *html.Node) bool {
		return hasClass(e, "locked") && wordsOf(e) != "" && firstNode(e, isTag("svg")) != nil
	})
}

// calmF1 is the capture with nothing wrong in it: without the package whose
// source is not there, and without the claim that was refused.
func calmF1(t *testing.T) []*unstructured.Unstructured {
	t.Helper()
	return lacking(t, lacking(t, apitest.F1(t), "ModulePackage", "podinfo"), kindRegistration, refusedClaim)
}

// lacking is objs without one object.
func lacking(t *testing.T, objs []*unstructured.Unstructured, kind, name string) []*unstructured.Unstructured {
	t.Helper()
	out := slices.DeleteFunc(slices.Clone(objs), func(o *unstructured.Unstructured) bool {
		return o.GetKind() == kind && o.GetName() == name
	})
	if len(out) != len(objs)-1 {
		t.Fatalf("the cluster has %d %s with the name %s, want one", len(objs)-len(out), kind, name)
	}
	return out
}

// readyIs gives an instance the one condition Ready, with a reason that says
// why it is False.
func readyIs(t *testing.T, objs []*unstructured.Unstructured, ns, name, reason, message string) []*unstructured.Unstructured {
	t.Helper()
	conds := []any{map[string]any{
		"type": "Ready", "status": "False", "reason": reason, "message": message,
		"lastTransitionTime": "2026-10-21T16:05:00Z", "observedGeneration": int64(1),
	}}
	if err := unstructured.SetNestedSlice(instanceNamed(t, objs, ns, name).Object, conds, "status", "conditions"); err != nil {
		t.Fatal(err)
	}
	return objs
}

const (
	claimOfNobody = "claim/" + refusedClaim
	packageKey    = "package/pkg/podinfo"
	holderKey     = "package/pkg/provider"
	podinfoKey    = "instance/default/podinfo"
	providerKey   = "instance/default/backup-provider"
	consumerKey   = "instance/default/backup-consumer"
	renderMessage = "rendering the module: components.backup: conflicting values"
)

// fourFaults is a cluster with four apps that are wrong, each in another way:
// an image that is not there, a package without its source, a refused claim
// that an app holds, and an app that cannot be rendered.
func fourFaults(t *testing.T) []*unstructured.Unstructured {
	t.Helper()
	objs := readyIs(t, apitest.F1Broken(t), "default", "backup-consumer", "RenderFailed", renderMessage)
	for _, o := range objs {
		if o.GetKind() != kindRegistration || o.GetName() != backupClaim {
			continue
		}
		conds := make([]any, 0, 2)
		for kind, status := range map[string]string{"Stalled": "True", "Ready": "False"} {
			conds = append(conds, map[string]any{
				"type": kind, "status": status, "reason": "DuplicateClaim", "message": "Another claim came first",
				"lastTransitionTime": "2026-10-21T16:04:30Z", "observedGeneration": o.GetGeneration(),
			})
		}
		if err := unstructured.SetNestedSlice(o.Object, conds, "status", "conditions"); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"accepted", "active"} {
			if err := unstructured.SetNestedField(o.Object, false, "status", field); err != nil {
				t.Fatal(err)
			}
		}
	}
	return lacking(t, objs, kindRegistration, refusedClaim)
}

var fourKeys = []string{consumerKey, providerKey, podinfoKey, packageKey}

// failing answers 503 for these documents, as a cluster does that does not
// answer.
func failing(api http.Handler, paths ...string) http.Handler {
	return refusing(api, http.StatusServiceUnavailable, "upstream_unavailable", paths...)
}

func refusing(api http.Handler, status int, code string, paths ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(paths, strings.TrimPrefix(r.URL.Path, defaultAPIBase)) {
			api.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"type":"about:blank","title":"No","status":%d,"code":%q}`, status, code)
	})
}

// --- the page ---

// TestHomeIsTheFirstPage: / has the title Home, and its parts in the order in
// which somebody needs them, what is wrong first.
func TestHomeIsTheFirstPage(t *testing.T) {
	h := homeAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), "/")
	if got := wordsOf(firstNode(h.doc, isTag("title"))); !strings.HasPrefix(got, "Home") {
		t.Errorf("the window is titled %q", got)
	}
	head := firstNode(h.main, func(n *html.Node) bool { return n.Data == "header" && hasClass(n, "head") })
	if got := wordsOf(firstNode(head, isTag("h1"))); got != "Home" {
		t.Errorf("the page is titled %q", got)
	}
	parts := descendants(h.main, func(n *html.Node) bool {
		return n == head || slices.Contains([]string{"wrong", "groups", "platform", "platform-conditions", "lately", "platform-events"}, attr(n, "id"))
	})
	got := make([]string, 0, len(parts))
	for _, n := range parts {
		got = append(got, attr(n, "id"))
	}
	if want := []string{attr(head, "id"), "wrong", "groups", "platform", "platform-conditions", "lately", "platform-events"}; !slices.Equal(got, want) {
		t.Errorf("the parts stand in the order %q, want %q", got, want)
	}
	for _, n := range []*html.Node{h.wrong, h.groups, h.platform, h.lately} {
		if firstNode(n, func(e *html.Node) bool { return e.Data == "h2" }) == nil {
			t.Errorf("#%s has no heading", attr(n, "id"))
		}
	}
}

// TestHomeSaysWhichClusterAndWhetherItIsLive: beside the title, and "not live"
// until the script hears the stream, so also without script. Only the live mark
// of the frame speaks about it.
func TestHomeSaysWhichClusterAndWhetherItIsLive(t *testing.T) {
	for name, tc := range map[string]struct {
		s    *site
		want string
	}{
		"a context":                {newSite(t, apitest.F1(t), apitest.AllowAll), apitest.Context},
		"in a Pod":                 {newInClusterSite(t, apitest.F1(t), apitest.AllowAll), "in cluster"},
		"the Cluster is not there": {withCluster(t, http.StatusServiceUnavailable, failedCluster), notKnown},
	} {
		h := homeAt(t, tc.s, "/")
		live := findByID(h.main, "read-live")
		if live == nil || !insideOf(live, ".head") {
			t.Errorf("%s: there is no #read-live beside the title", name)
			continue
		}
		if got := wordsOf(live); !strings.Contains(strings.ToLower(got), strings.ToLower(tc.want)) {
			t.Errorf("%s: beside the title stands %q, want %q in it", name, got, tc.want)
		}
		if got := wordsOf(firstNode(live, func(n *html.Node) bool { return hasAttr(n, "data-live-word") })); got != "not live" {
			t.Errorf("%s: the page comes with %q, want \"not live\"", name, got)
		}
		for n := live; n != nil; n = n.Parent {
			if hasAttr(n, "role") && attr(n, "role") == "status" || attr(n, "aria-live") == "polite" || attr(n, "aria-live") == "assertive" {
				t.Errorf("%s: the words beside the title speak on their own", name)
			}
		}
	}
}

// --- what is wrong ---

// TestHomeOnF1: the package without its source, and then the refused claim
// that no app holds, which leads to its catalog.
func TestHomeOnF1(t *testing.T) {
	h := homeAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), "/")
	checkWrong(t, "F1", h, packageKey, claimOfNobody)
	row := h.need(t, claimOfNobody)
	says(t, "the refused claim", row, refusedClaim, "no app holds")
	if got, err := url.Parse(openOf(t, row)); err != nil || got.Path != "/catalog" || got.Query().Get("path") != refusedCatalog {
		t.Errorf("the refused claim leads to %q, want its catalog", openOf(t, row))
	}
	if got := headingOf(row); got == "" || got == "CatalogUnresolved" {
		t.Errorf("the row of the claim begins with %q, want a sentence", got)
	}
	for _, r := range apiDoc[v1.Platform](t, newSite(t, apitest.F1(t), apitest.AllowAll), "/platform").Registrations {
		if want := strings.Join(strings.Fields(r.Message), " "); r.Name == refusedClaim && contextOf(row) != want {
			t.Errorf("the row of the claim has the message %q, want %q", contextOf(row), want)
		}
	}
	if !follows(h.wrong, "instances") || !follows(h.wrong, "packages") || !follows(h.wrong, platformTopic) {
		t.Error("what is wrong does not follow the apps and the Platform")
	}
}

// TestFourFaultsOfDifferentKinds: each has a row with what is the matter, and
// the heading says four.
func TestFourFaultsOfDifferentKinds(t *testing.T) {
	h := homeAt(t, newSite(t, fourFaults(t), apitest.AllowAll), "/")
	checkWrong(t, "four faults", h, fourKeys...)
	for key, want := range map[string]string{podinfoKey: imageSentence, packageKey: "The source of the package is not ready"} {
		if got := headingOf(h.need(t, key)); got != want {
			t.Errorf("the row of %s begins with %q, want %q", key, got, want)
		}
	}
	if got := statesOf(h.need(t, providerKey)); !slices.Contains(got, "claim: Refused (error)") {
		t.Errorf("the app that holds a refused claim shows the states %q", got)
	}
	if got := contextOf(h.need(t, consumerKey)); got != renderMessage {
		t.Errorf("the app that cannot be rendered has the message %q", got)
	}
}

// TestNothingIsWrong: when every app is well, on its way or suspended, the page
// says so and has no row.
func TestNothingIsWrong(t *testing.T) {
	checkWrong(t, "every app is well", homeAt(t, newSite(t, calmF1(t), apitest.AllowAll), "/"))
	calm := newSite(t, calmF1(t), apitest.AllowAll)
	p := apiDoc[v1.Platform](t, calm, "/platform")
	list := v1.InstanceList{Access: v1.AccessOK}
	for _, it := range []item{app("a", "well", "Applied", "Healthy"), app("a", "waits", "Reconciling", "Progressing"), app("a", "sleeps", "Suspended", "Healthy")} {
		list.Items = append(list.Items, *it.instance)
	}
	checkWrong(t, "no app is wrong", homeAt(t, mount(t, answering(t, calm.handler, map[string]any{"/platform": p, "/instances": list})), "/"))
	empty := map[string]any{"/platform": p, "/instances": v1.InstanceList{Access: v1.AccessOK}, "/packages": v1.PackageList{Access: v1.AccessOK}}
	checkWrong(t, "nothing is installed", homeAt(t, mount(t, answering(t, calm.handler, empty)), "/"))
}

// TestTheRowsStandInTheOrderOfInstalled, each app of the group once, and after
// them the claim of nobody.
func TestTheRowsStandInTheOrderOfInstalled(t *testing.T) {
	s := groupSite(t)
	want := listed(t, s, "/installed?state=wrong")
	if len(want) < 10 {
		t.Fatalf("only %d apps are wrong, so this checks little", len(want))
	}
	checkWrong(t, "apps of every group", homeAt(t, s, "/"), append(want, claimOfNobody)...)
}

// TestThePlatformThatFailed stands first. Its row says that it is the Platform
// and opens its conditions.
func TestThePlatformThatFailed(t *testing.T) {
	const message = "catalog opmodel.dev/catalogs/opm@v4 is built on opmodel.dev/core@v1, the controller on opmodel.dev/core@v2"
	s := newSite(t, f1PlatformReady(t, "False", "CoreMajorMismatch", message), apitest.AllowAll)
	h := homeAt(t, s, "/")
	checkWrong(t, "a Platform that failed", h, "platform", packageKey, claimOfNobody)
	row := h.need(t, "platform")
	if got := headingOf(row); got != "A catalog does not fit the controller" {
		t.Errorf("the row begins with %q, want the title of the reason", got)
	}
	if got := contextOf(row); got != message {
		t.Errorf("the row has the message %q", got)
	}
	says(t, "the row", firstNode(row, isTag("small")), "the Platform")
	if got := statesOf(row); !slices.Equal(got, []string{"controller: Failed (error)"}) {
		t.Errorf("the row shows the states %q, want the one of the Platform", got)
	}
	if got := timesIn(row); !slices.Equal(got, []string{"2026-10-21T16:04:17Z"}) {
		t.Errorf("the row has the times %q, want since when it failed", got)
	}
	open := openOf(t, row)
	if u, err := url.Parse(open); err != nil || u.Path != "/" || u.Query().Get("open") != "conditions" {
		t.Fatalf("the row leads to %q, want the conditions on Home", open)
	}
	address, _, _ := strings.Cut(open, "#")
	conds := homeAt(t, s, address).fold(t, "platform-conditions")
	if !hasAttr(conds, "open") {
		t.Error("the conditions are not open there")
	}
	says(t, "the conditions", conds, "CoreMajorMismatch", "is built on another opmodel.dev/core major than the controller", "Pin a version of the module the message names")
}

// TestWhenThePlatformIsARow: when it failed or is stuck, and in no other state.
// A contract that nobody fulfills is no fault.
func TestWhenThePlatformIsARow(t *testing.T) {
	for state, row := range map[string]bool{"Failed": true, "Stalled": true, "Applied": false, "Reconciling": false, "Suspended": false} {
		s := having(t, calmF1(t), func(p *v1.Platform, _ *v1.InstanceList) { p.Reconcile.State = state })
		var want []string
		if row {
			want = []string{"platform"}
		}
		checkWrong(t, "a Platform that is "+state, homeAt(t, s, "/"), want...)
	}
}

// TestAClaimIsToldOnce: with the app that holds it, or alone when no app does,
// and only when it was refused.
func TestAClaimIsToldOnce(t *testing.T) {
	held := homeAt(t, newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), "/")
	checkWrong(t, "a claim that an app holds", held, packageKey, holderKey, claimOfNobody)
	saysNot(t, "the row of the app that holds a claim", held.need(t, holderKey), "no app holds")
	for _, verdict := range []string{verdictPending, verdictRemovalBlocked, verdictAccepted, "Maybe"} {
		s := having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) {
			for i := range p.Registrations {
				if p.Registrations[i].Name == refusedClaim {
					p.Registrations[i].Verdict = verdict
				}
			}
		})
		checkWrong(t, "a claim with the verdict "+verdict, homeAt(t, s, "/"), packageKey)
	}
}

// TestAClaimWhoseAppMayNotBeRead keeps its row, because something is wrong,
// and the portal does not say that no app holds it.
func TestAClaimWhoseAppMayNotBeRead(t *testing.T) {
	h := homeAt(t, newSite(t, apitest.F1PackageHolder(t), apitest.DenyResources("modulepackages")), "/")
	saysNot(t, "a claim whose app may not be read", h.need(t, "claim/pkg.provider"), "no app holds")
}

// TestNothingIsWrongInWhatWasRead: what could not be read is named, and the
// heading does not speak for it.
func TestNothingIsWrongInWhatWasRead(t *testing.T) {
	calm := calmF1(t)
	for name, tc := range map[string]struct {
		s     *site
		names string
	}{
		"no packages":                   {newSite(t, calm, apitest.DenyResources("modulepackages")), "package"},
		"no instances":                  {newSite(t, calm, apitest.DenyResources("moduleinstances")), "instance"},
		"no Platform":                   {newSite(t, calm, apitest.DenyResources("platforms")), "platform"},
		"no claims":                     {newSite(t, calm, apitest.DenyResources("transformerregistrations")), "provider"},
		"the packages do not answer":    {mount(t, failing(apitest.New(t, calm, apitest.AllowAll), "/packages")), "package"},
		"the instances do not answer":   {mount(t, failing(apitest.New(t, calm, apitest.AllowAll), "/instances")), "instance"},
		"the Platform does not answer":  {mount(t, failing(apitest.New(t, calm, apitest.AllowAll), "/platform")), "platform"},
		"packages in one namespace":     {newSite(t, calm, onlyInDefault("modulepackages")), "package"},
		"no packages, and one is wrong": {newSite(t, lacking(t, apitest.F1(t), kindRegistration, refusedClaim), apitest.DenyResources("modulepackages")), "package"},
	} {
		h := homeAt(t, tc.s, "/")
		if got := h.keys(); len(got) != 0 {
			t.Errorf("%s: the rows are %q, want none", name, got)
		}
		got := strings.ToLower(h.heading())
		if !strings.Contains(got, "nothing is wrong") || !strings.Contains(got, "read") {
			t.Errorf("%s: the heading is %q, want that it holds for what was read", name, h.heading())
		}
		says(t, name, h.wrong, tc.names)
		if strings.HasPrefix(name, "no ") {
			says(t, name+": the lock", lockOn(h.wrong), tc.names)
		}
	}
	// No Platform at all is nothing that could not be read. The claims are read
	// with it, so the page says that they are not told.
	none := homeAt(t, newSite(t, lacking(t, calm, kindPlatform, "cluster"), apitest.AllowAll), "/")
	checkWrong(t, "a cluster without a Platform", none)
	says(t, "a cluster without a Platform", none.wrong, "no Platform", "a refused claim that no app holds does not stand here")
	whole := homeAt(t, newSite(t, calm, apitest.AllowAll), "/")
	saysNot(t, "everything was read", whole.wrong, "no Platform", "read")
}

// TestNothingIsWrongInTheAppsThatWereReadInPart: an app whose Pods were not read
// is judged by its workloads alone and can look well, so the heading does not
// speak for it and the page says how many there are.
func TestNothingIsWrongInTheAppsThatWereReadInPart(t *testing.T) {
	broken := lacking(t, lacking(t, apitest.F1Broken(t), kindRegistration, refusedClaim), "ModulePackage", "podinfo")
	checkWrong(t, "a reader of everything", homeAt(t, newSite(t, broken, apitest.AllowAll), "/"), podinfoKey)
	silent := apitest.New(t, broken, apitest.AllowAll)
	p, list := apiDoc[v1.Platform](t, mount(t, silent), "/platform"), v1.InstanceList{Access: v1.AccessOK}
	for _, name := range []string{"one", "two"} {
		a := app("a", name, "Applied", "Healthy").instance
		a.Health.Partial, a.Health.Counts.NotReadable = true, 1
		list.Items = append(list.Items, *a)
	}
	for name, tc := range map[string]struct {
		s    *site
		apps string
	}{
		"Pods may not be read":  {newSite(t, broken, apitest.DenyResources("pods")), `In \d+ apps? not everything`},
		"objects do not answer": {mount(t, answering(t, silent, map[string]any{"/platform": p, "/instances": list})), "In 2 apps not everything"},
	} {
		h := homeAt(t, tc.s, "/")
		if got := h.keys(); len(got) != 0 {
			t.Fatalf("%s: the rows are %q, want none", name, got)
		}
		if got := h.heading(); got != "Nothing is wrong in what could be read" {
			t.Errorf("%s: the heading is %q", name, got)
		}
		if got := wordsOf(h.wrong); !regexp.MustCompile(tc.apps).MatchString(got) {
			t.Errorf("%s: the page does not say how many apps were read in part: %s", name, got)
		}
	}
}

// TestSomethingIsWrongAndNotAllWasRead: the heading counts the rows there are,
// and the page still names what is missing.
func TestSomethingIsWrongAndNotAllWasRead(t *testing.T) {
	h := homeAt(t, newSite(t, apitest.F1Broken(t), apitest.DenyResources("modulepackages")), "/")
	checkWrong(t, "no packages", h, podinfoKey, claimOfNobody)
	says(t, "no packages: the lock", lockOn(h.wrong), "package")
	h = homeAt(t, newSite(t, apitest.F1Broken(t), apitest.DenyResources("transformerregistrations")), "/")
	checkWrong(t, "no claims", h, podinfoKey, packageKey)
	saysNot(t, "no claims", h.main, refusedClaim)
}

// TestWhatIsWrongIsNotKnown: without a list the page never says that nothing is
// wrong, whoever refused it, and it has no number.
func TestWhatIsWrongIsNotKnown(t *testing.T) {
	api := apitest.New(t, calmF1(t), apitest.AllowAll)
	for name, s := range map[string]*site{
		"a cluster that does not answer": mount(t, failing(api, "/instances", "/packages", "/platform")),
		"both lists fail":                mount(t, failing(api, "/instances", "/packages")),
		"neither list may be read":       newSite(t, calmF1(t), apitest.DenyResources("moduleinstances", "modulepackages")),
		"a reader of one namespace":      newSite(t, calmF1(t), onlyInDefault("moduleinstances", "modulepackages")),
		"one fails, one is forbidden":    mount(t, failing(apitest.New(t, calmF1(t), apitest.DenyResources("modulepackages")), "/instances")),
	} {
		h := homeAt(t, s, "/")
		if got := strings.ToLower(h.heading()); !strings.Contains(got, "not known") || strings.ContainsAny(got, "0123456789") {
			t.Errorf("%s: the heading is %q, want that it is not known", name, h.heading())
		}
		saysNot(t, name, h.main, "nothing is wrong", "all is well 0", "nothing is installed")
		if got := attr(h.wrong, "data-count"); got != "" {
			t.Errorf("%s: data-count is %q, want none", name, got)
		}
		if got := h.keys(); len(got) != 0 {
			t.Errorf("%s: the rows are %q", name, got)
		}
		for _, n := range descendants(h.groups, func(n *html.Node) bool { return hasClass(n, "tally") || n.Data == "b" }) {
			if strings.ContainsAny(wordsOf(n), "0123456789") {
				t.Errorf("%s: a group has the number %q", name, wordsOf(n))
			}
		}
		if got := wordsOf(h.groups); strings.Contains(got, "All 0") {
			t.Errorf("%s: the groups say %q", name, got)
		}
	}
}

// --- a row ---

// wrongApps are the keys of the rows that are an app, with its page.
func (h home) wrongApps() map[string]string {
	out := map[string]string{}
	for _, key := range h.keys() {
		kind, name, _ := strings.Cut(key, "/")
		if path := map[string]string{"instance": "/instances/", "package": "/packages/"}[kind]; path != "" {
			out[key] = path + name
		}
	}
	return out
}

// TestARowReadsAsThePageOfItsApp: the same sentence, the same message, the same
// states and the same time as the first trouble there, and a button to it.
func TestARowReadsAsThePageOfItsApp(t *testing.T) {
	const message = `apply failed: deployments.apps "podinfo-podinfo" is forbidden`
	for name, objs := range map[string][]*unstructured.Unstructured{
		"four faults":      fourFaults(t),
		"two at one app":   failedToApply(t, apitest.F1Broken(t), "ApplyFailed", message),
		"no sentence":      failedToApply(t, apitest.F1(t), "SomethingNew", "the whale has left the shore"),
		"no reason at all": failedToApply(t, apitest.F1(t), "", ""),
	} {
		s := newSite(t, objs, apitest.AllowAll)
		h := homeAt(t, s, "/")
		apps := h.wrongApps()
		if len(apps) < 2 {
			t.Errorf("%s: only the apps %v have a row", name, slices.Sorted(maps.Keys(apps)))
		}
		for key, page := range apps {
			row, o := h.need(t, key), overviewAt(t, s, page)
			first := o.troubles()[0]
			if got, want := headingOf(row), headingOf(first); got != want || got == "" {
				t.Errorf("%s: the row of %s begins with %q, its page with %q", name, key, got, want)
			}
			if got, want := contextOf(row), wordsOf(firstNode(first, withClass("whole"))); got != want {
				t.Errorf("%s: the row of %s has the message\n%q, its page\n%q", name, key, got, want)
			}
			if got, want := statesOf(row), statesOf(o.head); !slices.Equal(got, want) || len(got) < 2 {
				t.Errorf("%s: the row of %s shows the states %q, its page %q", name, key, got, want)
			}
			if got, want := timesIn(row), timesIn(first); !slices.Equal(got, want) {
				t.Errorf("%s: the row of %s has the times %q, its page %q", name, key, got, want)
			}
			if got := openOf(t, row); got != page {
				t.Errorf("%s: the row of %s leads to %q", name, key, got)
			}
			parts := strings.Split(key, "/")
			says(t, name+": whose the row of "+key+" is", firstNode(row, isTag("small")), parts[1], parts[2])
		}
	}
}

// TestACauseWithoutASentence: the row has the reason as the cluster wrote it.
func TestACauseWithoutASentence(t *testing.T) {
	s := newSite(t, failedToApply(t, apitest.F1(t), "SomethingNew", "the whale has left the shore"), apitest.AllowAll)
	row := homeAt(t, s, "/").need(t, podinfoKey)
	if got := headingOf(row); got != "SomethingNew" {
		t.Errorf("the row begins with %q, want the reason as it was written", got)
	}
	if got := contextOf(row); got != "the whale has left the shore" {
		t.Errorf("the row has the message %q", got)
	}
}

// TestMoreThanOneTrouble: an app has one row for all of them, which tells the
// first and says how many more there are.
func TestMoreThanOneTrouble(t *testing.T) {
	s := newSite(t, failedToApply(t, apitest.F1Broken(t), "ApplyFailed", "no"), apitest.AllowAll)
	if got := overviewAt(t, s, podinfoPage).by(); len(got) != 2 {
		t.Fatalf("the page of the app tells %q, so this checks nothing", got)
	}
	h := homeAt(t, s, "/")
	checkWrong(t, "two troubles at one app", h, podinfoKey, packageKey, claimOfNobody)
	says(t, "the row with two troubles", h.need(t, podinfoKey), "and 1 more")
	for _, key := range []string{packageKey, claimOfNobody} {
		saysNot(t, "a row with one", h.need(t, key), " more")
	}
}

// TestAnAppWhoseDocumentCannotBeRead keeps its row with the states of the list.
// The row tells no cause and does not guess one.
func TestAnAppWhoseDocumentCannotBeRead(t *testing.T) {
	api := apitest.New(t, apitest.F1Broken(t), apitest.AllowAll)
	for name, srv := range map[string]http.Handler{
		"it does not answer": failing(api, podinfoPage),
		"it may not be read": refusing(api, http.StatusForbidden, v1.CodeForbidden, podinfoPage),
		"it is gone by now":  refusing(api, http.StatusNotFound, "not_found", podinfoPage),
	} {
		h := homeAt(t, mount(t, srv), "/")
		checkWrong(t, name, h, podinfoKey, packageKey, claimOfNobody)
		row := h.need(t, podinfoKey)
		if got, want := statesOf(row), []string{"controller: Applied (done)", "health: Degraded (error)"}; !slices.Equal(got, want) {
			t.Errorf("%s: the row shows the states %q, want %q", name, got, want)
		}
		if got := openOf(t, row); got != podinfoPage {
			t.Errorf("%s: the row leads to %q", name, got)
		}
		if headingOf(row) == "" {
			t.Errorf("%s: the row has no heading: %s", name, wordsOf(row))
		}
		says(t, name, row, "could not be read, so its cause is not known")
		saysNot(t, name, row, imageSentence, "ImagePullBackOff", "found no reason", "Back-off")
		// The others are told as before.
		if got := headingOf(h.need(t, packageKey)); got != "The source of the package is not ready" {
			t.Errorf("%s: the next row begins with %q", name, got)
		}
	}
}

// TestAnAppThatIsWellByNow: its document is newer than the list. The row stays
// until the next update and tells the states of the list.
func TestAnAppThatIsWellByNow(t *testing.T) {
	broken := apiDoc[v1.InstanceList](t, newSite(t, apitest.F1Broken(t), apitest.AllowAll), "/instances")
	h := homeAt(t, mount(t, answering(t, apitest.New(t, apitest.F1(t), apitest.AllowAll), map[string]any{"/instances": broken})), "/")
	checkWrong(t, "an app that is well by now", h, podinfoKey, packageKey, claimOfNobody)
	if got, want := statesOf(h.need(t, podinfoKey)), []string{"controller: Applied (done)", "health: Degraded (error)"}; !slices.Equal(got, want) {
		t.Errorf("the row shows the states %q, want the ones of the list %q", got, want)
	}
}

// appReads counts the apps whose documents a page reads, and how many of the
// reads run at once.
type appReads struct {
	mu        sync.Mutex
	apps      map[string]bool
	now, most int
}

func (c *appReads) start(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.apps[name] = true
	c.now++
	c.most = max(c.most, c.now)
}

func (c *appReads) end() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now--
}

func (c *appReads) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.apps, c.now, c.most = map[string]bool{}, 0, 0
}

// manyFaults is a cluster with n apps whose image cannot be pulled, whose
// documents take a moment.
func manyFaults(t *testing.T, n int) (*site, *appReads) {
	t.Helper()
	broken, seen := apitest.New(t, apitest.F1Broken(t), apitest.AllowAll), &appReads{apps: map[string]bool{}}
	list := v1.InstanceList{Access: v1.AccessOK}
	for i := range n {
		list.Items = append(list.Items, *app("many", fmt.Sprintf("app-%03d", i), "Applied", "Degraded").instance)
	}
	const many = defaultAPIBase + "/instances/many/"
	apps := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, many)
		if !ok {
			broken.ServeHTTP(w, r)
			return
		}
		name, _, whole := strings.Cut(rest, "/")
		seen.start(name)
		defer seen.end()
		time.Sleep(5 * time.Millisecond)
		// The document of the app that is broken, under another name.
		r = r.Clone(r.Context())
		r.URL.Path = defaultAPIBase + podinfoPage + strings.TrimPrefix(rest, name)
		rec := httptest.NewRecorder()
		broken.ServeHTTP(rec, r)
		body := rec.Body.Bytes()
		var doc map[string]any
		if !whole && json.Unmarshal(body, &doc) == nil {
			if ref, ok := doc["ref"].(map[string]any); ok {
				ref["namespace"], ref["name"] = "many", name
			}
			body, _ = json.Marshal(doc)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rec.Code)
		_, _ = w.Write(body)
	})
	return mount(t, answering(t, apps, map[string]any{"/instances": list, "/packages": v1.PackageList{Access: v1.AccessOK}})), seen
}

// TestMoreThanFiftyFaults: each has a row. The causes of the first fifty are
// read, a few at a time, and a later row says where its cause stands.
func TestMoreThanFiftyFaults(t *testing.T) {
	s, seen := manyFaults(t, 60)
	h := homeAt(t, s, "/")
	if got := h.heading(); got != things(61) || len(h.needs()) != 61 {
		t.Errorf("the heading is %q over %d rows, want 60 apps and a claim", got, len(h.needs()))
	}
	for i, row := range h.needs() {
		if i >= 60 {
			break
		}
		key, page := attr(row, "data-key"), fmt.Sprintf("/instances/many/app-%03d", i)
		if key != "instance/many/app-"+page[len(page)-3:] || openOf(t, row) != page {
			t.Errorf("row %d is %s and leads to %q", i+1, key, openOf(t, row))
		}
		if got := statesOf(row); len(got) != 2 {
			t.Errorf("row %d has the states %q", i+1, got)
		}
		if i < 50 {
			if got := headingOf(row); got != imageSentence {
				t.Errorf("row %d begins with %q", i+1, got)
			}
			continue
		}
		says(t, fmt.Sprintf("row %d", i+1), row, "page of the app")
		saysNot(t, fmt.Sprintf("row %d", i+1), row, imageSentence, "could not be read")
	}
	if len(seen.apps) != 50 {
		t.Errorf("Home reads the documents of %d apps, want 50", len(seen.apps))
	}
	if seen.most > 8 || seen.most < 2 {
		t.Errorf("%d reads ran at once, want some and at most eight", seen.most)
	}
	// The number in the side needs the lists alone.
	seen.reset()
	s.get(t, "/catalogs")
	if len(seen.apps) != 0 {
		t.Errorf("another page reads the documents of %d apps", len(seen.apps))
	}
}

// --- the groups ---

// tallies are the groups that Home shows, by their value.
func (h home) tallies() (order []string, tallies map[string]*html.Node) {
	tallies = map[string]*html.Node{}
	for _, n := range descendants(h.groups, func(n *html.Node) bool { return n.Data == "a" && hasClass(n, "tally") }) {
		order = append(order, attr(n, "data-group"))
		tallies[attr(n, "data-group")] = n
	}
	return order, tallies
}

// checkTallies: each group with its circle and its word, and a number that is
// as long as the list that it opens. "Changed by hand" is no state, so it has a
// picture that is no circle.
func checkTallies(t *testing.T, what string, s *site, h home, want map[string]int) {
	t.Helper()
	order, tallies := h.tallies()
	var names []string
	circles := map[string]string{"wrong": "error", "unknown": "unknown", "working": "work", "changed": "", "suspended": "stopped", "fine": "done"}
	for _, g := range groupNames {
		n, shown := want[g.value]
		if !shown {
			continue
		}
		names = append(names, g.value)
		a := tallies[g.value]
		if a == nil {
			t.Errorf("%s: the group %q is not there", what, g.words)
			continue
		}
		if got := wordsOf(firstNode(a, isTag("b"))); got != strconv.Itoa(n) {
			t.Errorf("%s: %q has the number %q, want %d", what, g.words, got, n)
		}
		if got := attr(firstNode(a, isCircle), "data-state"); got != circles[g.value] || !strings.Contains(wordsOf(a), g.words) {
			t.Errorf("%s: the group %s has the circle %q and reads %q", what, g.value, got, wordsOf(a))
		}
		if firstNode(a, isTag("svg")) == nil {
			t.Errorf("%s: the group %s has no picture", what, g.value)
		}
		to := attr(a, "href")
		if to != "/installed?state="+g.value {
			t.Errorf("%s: %q leads to %q", what, g.words, to)
			continue
		}
		if got := len(appRows(t, s.get(t, to).body)); got != n {
			t.Errorf("%s: %q says %d and opens a list of %d", what, g.words, n, got)
		}
	}
	if !slices.Equal(order, names) {
		t.Errorf("%s: the groups are %q, want %q", what, order, names)
	}
}

// TestHomeCountsTheAppsInGroups: each app once, in the order of Installed.
// "Not known" stands there only when an app is in it.
func TestHomeCountsTheAppsInGroups(t *testing.T) {
	want := map[string]int{}
	for _, c := range groupCases {
		want[c.group]++
	}
	all := groupSite(t)
	h := homeAt(t, all, "/")
	checkTallies(t, "apps of every group", all, h, want)
	if a := linkSaying(h.groups, fmt.Sprintf("All %d", len(groupCases))); a == nil || attr(a, "href") != "/installed" {
		t.Errorf("no link leads to all %d apps: %s", len(groupCases), wordsOf(h.groups))
	}
	f1 := newSite(t, apitest.F1(t), apitest.AllowAll)
	h = homeAt(t, f1, "/")
	checkTallies(t, "F1", f1, h, map[string]int{"wrong": 1, "working": 0, "changed": 0, "suspended": 0, "fine": 6})
	if linkSaying(h.groups, "All 7") == nil {
		t.Errorf("F1: no link says \"All 7\": %s", wordsOf(h.groups))
	}
	if !follows(h.groups, "instances") || !follows(h.groups, "packages") {
		t.Errorf("the groups do not follow the apps, only %q", attr(h.groups, "data-follow"))
	}
	if lockOn(h.groups) != nil {
		t.Errorf("F1: a lock stands at the groups: %s", wordsOf(h.groups))
	}
}

// TestHomeCountsWhatMayBeRead: the numbers stand for the list that could be
// read, and the page says which one is not among them.
func TestHomeCountsWhatMayBeRead(t *testing.T) {
	f1 := apitest.F1(t)
	onlyPackages := map[string]int{"wrong": 1, "working": 0, "changed": 0, "suspended": 0, "fine": 0}
	onlyInstances := map[string]int{"wrong": 0, "working": 0, "changed": 0, "suspended": 0, "fine": 6}
	for name, tc := range map[string]struct {
		s      *site
		want   map[string]int
		names  string
		locked bool
	}{
		"no instances":                {newSite(t, f1, apitest.DenyResources("moduleinstances")), onlyPackages, "instances", true},
		"instances in one namespace":  {newSite(t, f1, onlyInDefault("moduleinstances")), onlyPackages, "instances", true},
		"no packages":                 {newSite(t, f1, apitest.DenyResources("modulepackages")), onlyInstances, "packages", true},
		"the instances do not answer": {mount(t, failing(apitest.New(t, f1, apitest.AllowAll), "/instances")), onlyPackages, "instances", false},
	} {
		h := homeAt(t, tc.s, "/")
		checkTallies(t, name, tc.s, h, tc.want)
		says(t, name, h.groups, tc.names)
		if tc.locked {
			says(t, name+": the lock", lockOn(h.groups), tc.names)
		}
	}
}

// TestHomeOfAPortalThatKeepsToNamespaces: started with --namespaces, for
// somebody who may list the apps only there. Home reads those, says that it
// covers only them, and follows them live.
func TestHomeOfAPortalThatKeepsToNamespaces(t *testing.T) {
	rule := onlyInDefault("moduleinstances", "modulepackages")
	given := func(t *testing.T, namespaces ...string) *site {
		return mountGiven(t, apitest.New(t, apitest.F1Broken(t), rule), namespaces...)
	}
	topics := func(h home) []string { return strings.Fields(attr(h.main, "data-topics")) }

	s := given(t, "default")
	h := homeAt(t, s, "/")
	checkWrong(t, "one namespace", h, podinfoKey, claimOfNobody)
	checkTallies(t, "one namespace", s, h, map[string]int{"wrong": 1, "working": 0, "changed": 0, "suspended": 0, "fine": 2})
	says(t, "one namespace", h.wrong, "reads only the apps in default, as --namespaces says")
	if lockOn(h.groups) != nil {
		t.Errorf("a lock stands at the groups: %s", wordsOf(h.groups))
	}
	for _, topic := range []string{"instances:default", "packages:default"} {
		if !slices.Contains(topics(h), topic) {
			t.Errorf("Home follows %q, want %s too", topics(h), topic)
		}
	}
	if slices.Contains(topics(h), "instances") {
		t.Errorf("Home follows %q, and the stream refuses the list of every namespace", topics(h))
	}
	if got := listed(t, s, "/installed"); len(got) != 3 {
		t.Errorf("Installed lists %q, want the three apps of the namespace", got)
	}

	// One of the two may not be read.
	h = homeAt(t, given(t, "default", "web"), "/")
	checkWrong(t, "a namespace without rights", h, podinfoKey, claimOfNobody)
	says(t, "a namespace without rights", h.wrong, "reads only the apps in default and web", "Module instances are locked: you may not list them in web.", "in what you may read")
	if slices.Contains(topics(h), "instances:web") {
		t.Errorf("Home follows %q, and the stream refuses the namespace web", topics(h))
	}

	// Nothing is wrong, in these.
	h = homeAt(t, mountGiven(t, apitest.New(t, calmF1(t), apitest.AllowAll), "default"), "/")
	if got := h.heading(); got != "Nothing is wrong in the namespaces that the portal reads" {
		t.Errorf("the heading is %q", got)
	}
	// None of them may be read, or they do not answer.
	for name, s := range map[string]*site{
		"no rights": given(t, "web"),
		"no answer": mountGiven(t, failing(apitest.New(t, calmF1(t), apitest.AllowAll), "/instances", "/packages"), "default", "web"),
	} {
		if h := homeAt(t, s, "/"); !strings.Contains(h.heading(), "not known") {
			t.Errorf("%s: the heading is %q, want that it is not known", name, h.heading())
		}
	}
	empty := mountGiven(t, apitest.New(t, calmF1(t), apitest.AllowAll), "nothing-here").get(t, "/installed")
	says(t, "Installed with nothing in it", findByID(parsed(t, empty.body), "main"), "There is no ModuleInstance and no ModulePackage in nothing-here.")
}

// --- Lately ---

// recorded gives an instance the time of its last apply and since when its
// controller state holds; the zero time is not recorded.
func recorded(last, since time.Time) func(*v1.InstanceSummary) {
	return func(it *v1.InstanceSummary) {
		it.LastAppliedAt, it.Reconcile.Since = nil, nil
		if !last.IsZero() {
			it.LastAppliedAt = &last
		}
		if !since.IsZero() {
			it.Reconcile.Since = &since
		}
	}
}

// ago is a time before the clock of the tests.
func ago(d time.Duration) time.Time { return apitest.Now.Add(-d) }

// latelyOf are the lines below Lately, in order.
func (h home) latelyOf() []*html.Node {
	return descendants(h.lately, func(n *html.Node) bool { return n.Data == "li" && hasAttr(n, "data-key") })
}

// TestLatelyTellsTheLaterRecord: when the app was last applied, or since when
// its controller state holds. The newest stands first, and who has no time is
// not there.
func TestLatelyTellsTheLaterRecord(t *testing.T) {
	retries := func(it *v1.InstanceSummary) { it.Reconcile.Retrying = true }
	never := time.Time{}
	s := installedOf(t, apitest.AllowAll,
		app("a", "was-applied", "Applied", "Degraded", recorded(ago(40*time.Minute), ago(50*time.Minute))),
		app("a", "failed", "Failed", "Healthy", recorded(ago(time.Hour), ago(5*time.Minute)), retries),
		app("a", "sleeps", "Suspended", "Healthy", bySpec, recorded(ago(3*time.Hour), ago(20*time.Minute))),
		app("a", "by-hand", "ManagedExternally", "Healthy", byCLI, recorded(ago(30*time.Minute), ago(2*time.Hour))),
		app("a", "first-try", "Reconciling", "Unknown", recorded(never, ago(time.Minute))),
		app("a", "nothing", "Applied", "Healthy", recorded(never, never)),
		pkg("b", "pack", "Failed", "Unknown", func(it *v1.PackageSummary) {
			since := ago(10 * time.Minute)
			it.LastAppliedAt, it.Reconcile.Since = nil, &since
		}),
	)
	want := []struct{ key, href, word, circle, name string }{
		{"instance/a/first-try", "/instances/a/first-try", "Applying", "work", "first-try"},
		{"instance/a/failed", "/instances/a/failed", "Failed, tries again", "error", "failed"},
		{"package/b/pack", "/packages/b/pack", "Failed", "error", "pack"},
		{"instance/a/sleeps", "/instances/a/sleeps", "Suspended", "stopped", "sleeps"},
		{"instance/a/by-hand", "/instances/a/by-hand", "Applied", "done", "by-hand"},
		{"instance/a/was-applied", "/instances/a/was-applied", "Applied", "done", "was-applied"},
	}
	times := []time.Duration{time.Minute, 5 * time.Minute, 10 * time.Minute, 20 * time.Minute, 30 * time.Minute, 40 * time.Minute}
	lines := homeAt(t, s, "/").latelyOf()
	if len(lines) != len(want) {
		t.Errorf("there are %d lines, want the %d apps with a time", len(lines), len(want))
	}
	for i, li := range lines[:min(len(lines), len(want))] {
		w, a := want[i], firstNode(li, func(n *html.Node) bool { return n.Data == "a" && hasClass(n, "event") })
		if got := attr(li, "data-key"); got != w.key || attr(a, "href") != w.href {
			t.Errorf("line %d is %s and leads to %q, want %s", i+1, got, attr(a, "href"), w.key)
			continue
		}
		says(t, w.key, a, w.name)
		small := wordsOf(firstNode(a, isTag("small")))
		if !strings.Contains(small, w.word) || attr(firstNode(a, isCircle), "data-state") != w.circle {
			t.Errorf("%s reads %q with the circle %q, want %q and %q", w.key, small, attr(firstNode(a, isCircle), "data-state"), w.word, w.circle)
		}
		checkTimes(t, w.key, li, ago(times[i]).Format(time.RFC3339))
		saysNot(t, w.key, li, "healthy", "degraded", "health")
	}
}

// TestLatelyHasEightLines: the newest ones of all.
func TestLatelyHasEightLines(t *testing.T) {
	items := make([]item, 0, 12)
	var want []string
	for i := range 12 {
		// The newest stands last in the list.
		it := app("a", fmt.Sprintf("app-%02d", i), "Applied", "Healthy", recorded(ago(time.Duration(60-i)*time.Minute), time.Time{}))
		items = append(items, it)
		want = append([]string{it.key()}, want...)
	}
	h := homeAt(t, installedOf(t, apitest.AllowAll, items...), "/")
	lines := h.latelyOf()
	got := make([]string, 0, len(lines))
	for _, li := range lines {
		got = append(got, attr(li, "data-key"))
	}
	if !slices.Equal(got, want[:8]) {
		t.Errorf("the lines are %q, want %q", got, want[:8])
	}
	if !follows(h.lately, "instances") || !follows(h.lately, "packages") {
		t.Error("the lines do not follow the apps")
	}
}

// TestNothingIsRecorded: the page says that the controller recorded nothing so
// far, and does not say it of a list that it could not read.
func TestNothingIsRecorded(t *testing.T) {
	const nothing = "recorded nothing"
	h := homeAt(t, installedOf(t, apitest.AllowAll, app("a", "new", "Unknown", "Unknown", neverApplied)), "/")
	if got := len(h.latelyOf()); got != 0 {
		t.Errorf("there are %d lines", got)
	}
	says(t, "no app with a time", h.lately, nothing)
	for name, s := range map[string]*site{
		"neither list may be read": newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances", "modulepackages")),
		"neither list answers":     mount(t, failing(apitest.New(t, apitest.F1(t), apitest.AllowAll), "/instances", "/packages")),
	} {
		saysNot(t, name, homeAt(t, s, "/").lately, nothing)
	}
}

// TestALockedNamespaceIsNotEmpty: where one namespace has no app and another
// may not be read, Installed does not say that nothing is installed.
func TestALockedNamespaceIsNotEmpty(t *testing.T) {
	rule := onlyInDefault("moduleinstances", "modulepackages")
	installed := func(t *testing.T, namespaces ...string) *html.Node {
		return mainAt(t, mountGiven(t, apitest.New(t, apitest.F1(t), rule), namespaces...), "/installed")
	}
	locked := installed(t, "default", "web")
	says(t, "apps beside a locked namespace", locked, "podinfo", "you may not list them in web", "in 1 namespace")

	nothing := apitest.New(t, apitest.F1(t), func(_ string, a authorizationv1.ResourceAttributes) bool { return a.Namespace != "web" })
	main := mainAt(t, mountGiven(t, nothing, "nothing-here", "web"), "/installed")
	says(t, "nothing beside a locked namespace", main, "you may not list them in web")
	saysNot(t, "nothing beside a locked namespace", main, "nothing is installed", "none")

	// One kind alone is locked, and there is nothing of the other.
	half := mainAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances")), "/installed?namespace=nothing-here")
	saysNot(t, "a locked kind", half, "nothing is installed")
	says(t, "nothing at all", mainAt(t, mountGiven(t, nothing, "nothing-here"), "/installed"), "nothing is installed")
}
