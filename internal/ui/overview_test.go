package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the Overview, the page that an app opens on: its head,
// what is wrong, the tree, "About" and "History". The panel with the details
// of one object stands in details_test.go.

const (
	podinfoPage   = "/instances/default/podinfo"
	providerPage  = "/instances/default/backup-provider"
	cliPage       = "/instances/web/web"
	packagePage   = "/packages/pkg/podinfo"
	refusedPage   = "/packages/pkg/provider"
	nodePodinfo   = "mi:default/podinfo"
	nodeComponent = "comp:mi/default/podinfo/podinfo"
	nodePod2      = "obj:_/Pod/default/podinfo-podinfo-d9585d794-74b7v"
	nodeBrokenPod = "obj:_/Pod/default/podinfo-podinfo-794bd8c7fb-cc5ql"
	nodeSource    = "src:source.toolkit.fluxcd.io/OCIRepository/pkg/podinfo-release"
	imageSentence = "A container image cannot be pulled"

	nodeDeployment = "obj:apps/Deployment/default/podinfo-podinfo"
	nodePod        = "obj:_/Pod/default/podinfo-podinfo-d9585d794-67j74"
	nodeService    = "obj:_/Service/default/podinfo-podinfo"
	nodeReplicaSet = "obj:apps/ReplicaSet/default/podinfo-podinfo-d9585d794"

	backupReg  = "obj:opmodel.dev/TransformerRegistration/_/default.backup-provider"
	refusedReg = "obj:opmodel.dev/TransformerRegistration/_/pkg.provider"

	certManagerID = "mi/cert-manager/cert-manager"
	cmRBAC        = "grp:configuration/" + certManagerID + "/rbac"
	cmCRDs        = "grp:configuration/" + certManagerID + "/crds"
	cmPage        = "/instances/cert-manager/cert-manager"
)

// overviewPages are Overviews of every kind of app in the captures.
var overviewPages = []string{podinfoPage, providerPage, cliPage, packagePage, cmPage, podinfoPage + "?node=" + url.QueryEscape(nodeDeployment)}

// --- what the tests build and read ---

// apiDoc is the document that the read API serves at p, a path below the
// cluster.
func apiDoc[T any](t *testing.T, s *site, p string) T {
	t.Helper()
	var doc T
	res := s.get(t, defaultAPIBase+p)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d %s", p, res.status, res.body)
	}
	if err := json.Unmarshal([]byte(res.body), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// rewriting lets change alter each document of an app before the page reads
// it: for states that no capture holds.
func rewriting(t *testing.T, api http.Handler, change func(p string, doc map[string]any)) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, defaultAPIBase)
		if !strings.HasPrefix(p, "/instances/") && !strings.HasPrefix(p, "/packages/") {
			api.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, r)
		body := rec.Body.Bytes()
		var doc map[string]any
		if rec.Code == http.StatusOK && json.Unmarshal(body, &doc) == nil {
			change(p, doc)
			var err error
			if body, err = json.Marshal(doc); err != nil {
				t.Error(err)
			}
		}
		w.Header().Set("Content-Type", rec.Header().Get("Content-Type"))
		w.WriteHeader(rec.Code)
		if _, err := w.Write(body); err != nil {
			t.Error(err)
		}
	})
}

// podinfoAs serves objs, with fields of the document of podinfo replaced.
func podinfoAs(t *testing.T, objs []*unstructured.Unstructured, fields map[string]any) *site {
	t.Helper()
	return ownerAs(t, objs, "/instances/default/podinfo", fields)
}

func ownerAs(t *testing.T, objs []*unstructured.Unstructured, owner string, fields map[string]any) *site {
	t.Helper()
	return mount(t, rewriting(t, apitest.New(t, objs, apitest.AllowAll), func(p string, doc map[string]any) {
		if p != owner {
			return
		}
		for k, v := range fields {
			doc[k] = v
		}
	}))
}

// eachMap calls fn for every map below v.
func eachMap(v any, fn func(map[string]any)) {
	switch x := v.(type) {
	case map[string]any:
		fn(x)
		for _, k := range x {
			eachMap(k, fn)
		}
	case []any:
		for _, k := range x {
			eachMap(k, fn)
		}
	}
}

// overview is one Overview, taken apart.
type overview struct {
	body                                string
	main, head                          *html.Node
	trouble, tree, about, history, side *html.Node
}

// overviewAt reads the page at p, which has to be an Overview with each of
// its parts.
func overviewAt(t *testing.T, s *site, p string) overview {
	t.Helper()
	res := s.get(t, p)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d", p, res.status)
	}
	o := overview{body: res.body, main: findByID(parsed(t, res.body), "main")}
	if o.main == nil {
		t.Fatalf("%s has no #main", p)
	}
	o.head, o.trouble, o.tree = findByID(o.main, "owner-head"), findByID(o.main, "trouble"), findByID(o.main, "tree")
	o.about, o.history, o.side = findByID(o.main, "about"), findByID(o.main, "history"), openDetails(o.main)
	var lacks []string
	for name, n := range map[string]*html.Node{"#owner-head": o.head, "#trouble": o.trouble, "#tree": o.tree, "#about": o.about, "#history": o.history} {
		if n == nil {
			lacks = append(lacks, name)
		}
	}
	slices.Sort(lacks)
	if len(lacks) > 0 {
		t.Fatalf("%s is no Overview: it has no %s", p, strings.Join(lacks, ", "))
	}
	return o
}

// openDetails is the panel at the right when it is open, or nil.
func openDetails(main *html.Node) *html.Node {
	d := findByID(main, "details")
	if d == nil || hasAttr(d, "hidden") || attr(d, "data-node") == "" {
		return nil
	}
	return d
}

// follows says whether n follows topic live: itself, or what holds it, or
// each part in it that has a topic.
func follows(n *html.Node, topic string) bool {
	has := func(e *html.Node) bool { return slices.Contains(strings.Fields(attr(e, "data-follow")), topic) }
	for e := n; e != nil; e = e.Parent {
		if has(e) {
			return true
		}
	}
	return firstNode(n, has) != nil
}

// linkSaying is the link below n with exactly these words, or nil.
func linkSaying(n *html.Node, words string) *html.Node {
	return firstNode(n, func(e *html.Node) bool { return e.Data == "a" && wordsOf(e) == words })
}

// query is the query of the address of a link.
func query(t *testing.T, a *html.Node) url.Values {
	t.Helper()
	if a == nil {
		return url.Values{}
	}
	u, err := url.Parse(attr(a, "href"))
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

// troubles are the parts of the page that say what is wrong, in order.
func (o overview) troubles() []*html.Node {
	return descendants(o.trouble, func(n *html.Node) bool { return n.Data == "article" && hasClass(n, "trouble") })
}

// by are the states that the parts speak of.
func (o overview) by() []string {
	parts := o.troubles()
	out := make([]string, 0, len(parts))
	for _, a := range parts {
		out = append(out, attr(a, "data-by"))
	}
	return out
}

// troubleBy is the one part that speaks of a state.
func (o overview) troubleBy(t *testing.T, by string) *html.Node {
	t.Helper()
	var found []*html.Node
	for _, a := range o.troubles() {
		if attr(a, "data-by") == by {
			found = append(found, a)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d parts speak of the %s, want one. The page says what is wrong by %q", len(found), by, o.by())
	}
	return found[0]
}

// headingOf is what a part begins with: the sentence, or the reason.
func headingOf(n *html.Node) string {
	return wordsOf(firstNode(n, func(e *html.Node) bool { return e.Data == "h2" || e.Data == "h3" || e.Data == "h4" }))
}

// checkLeadsToEvents: each part leads to the events of the app.
func checkLeadsToEvents(t *testing.T, part *html.Node, page string) {
	t.Helper()
	leads := func(e *html.Node) bool {
		return e.Data == "a" && strings.HasPrefix(attr(e, "href"), page+"?") && query(t, e).Get("tab") == "events"
	}
	if firstNode(part, leads) == nil {
		t.Errorf("the part for the %s has no link to the events of %s", attr(part, "data-by"), page)
	}
}

// checkShows: the button with these words opens the details of node.
func checkShows(t *testing.T, part *html.Node, words, node string) {
	t.Helper()
	a := linkSaying(part, words)
	if a == nil {
		t.Errorf("the part for the %s has no button %q: %s", attr(part, "data-by"), words, wordsOf(part))
		return
	}
	if q := query(t, a); q.Get("node") != node || (q.Get("tab") != "" && q.Get("tab") != "overview") {
		t.Errorf("%q leads to %s, want the details of %s on the Overview", words, attr(a, "href"), node)
	}
}

// treeLine is one line of the tree without the lines below it.
type treeLine struct {
	id string
	li *html.Node
}

func (o overview) lines() []treeLine {
	var out []treeLine
	for _, li := range descendants(o.tree, func(n *html.Node) bool { return n.Data == "li" && attr(n, "data-node") != "" }) {
		if insideOf(li, ".tree") {
			out = append(out, treeLine{id: attr(li, "data-node"), li: li})
		}
	}
	return out
}

func (o overview) line(t *testing.T, id string) treeLine {
	t.Helper()
	for _, l := range o.lines() {
		if l.id == id {
			return l
		}
	}
	t.Fatalf("the tree has no line for %s, only %q", id, o.lineIDs())
	return treeLine{}
}

func (o overview) lineIDs() []string {
	lines := o.lines()
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.id)
	}
	return out
}

// all are the elements of the line that match, without those of the lines
// below it.
func (l treeLine) all(match func(*html.Node) bool) []*html.Node {
	return descendants(l.li, func(n *html.Node) bool {
		for p := n; p != l.li; p = p.Parent {
			if p.Data == "li" || p.Data == "ul" {
				return false
			}
		}
		return match(n)
	})
}

func (l treeLine) first(match func(*html.Node) bool) *html.Node {
	if found := l.all(match); len(found) > 0 {
		return found[0]
	}
	return nil
}

// words are the words of the line, and names what is read aloud or shown by
// the pointer.
func (l treeLine) words() string { return l.joined(wordsOf) }

func (l treeLine) names() string { return l.joined(namesOf) }

func (l treeLine) joined(of func(*html.Node) string) string {
	parts := children(l.li, func(n *html.Node) bool { return n.Data != "ul" })
	out := make([]string, 0, len(parts))
	for _, n := range parts {
		out = append(out, of(n))
	}
	return strings.Join(out, " ")
}

// state is the circle and the word of the line.
func (l treeLine) state() (circle, word string) {
	word = wordsOf(l.first(withClass("standing")))
	if c := l.first(isCircle); c != nil {
		circle = attr(c, "data-state")
	}
	return circle, word
}

func (l treeLine) hasIcon() bool {
	return l.first(func(n *html.Node) bool { return (n.Data == "svg" && !isCircle(n)) || n.Data == "img" }) != nil
}

// opener is the link of the line that opens the details of its node.
func (l treeLine) opener(t *testing.T) *html.Node {
	t.Helper()
	return l.first(func(n *html.Node) bool { return n.Data == "a" && query(t, n).Get("node") == l.id })
}

// factsIn are the facts of "About": what stands beside each name.
func factsIn(n *html.Node) map[string]string {
	out := map[string]string{}
	label := ""
	for _, e := range descendants(n, func(e *html.Node) bool { return e.Data == "dt" || e.Data == "dd" }) {
		if e.Data == "dt" {
			label = strings.ToLower(wordsOf(e))
			continue
		}
		out[label] = strings.TrimSpace(out[label] + " " + wordsOf(e))
	}
	return out
}

// factNamed is the value of the fact with this name, or else of the one fact
// whose name has part in it.
func factNamed(t *testing.T, n *html.Node, part string) string {
	t.Helper()
	var found []string
	facts := factsIn(n)
	if v, ok := facts[part]; ok {
		return v
	}
	for label, v := range facts {
		if strings.Contains(label, part) {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		t.Errorf("%d facts are named like %q, want one: %v", len(found), part, facts)
		return ""
	}
	return found[0]
}

// --- the page and its head ---

// TestAnAppOpensOnItsOverview: an address without a tab opens the Overview,
// and a tab that there is not does too.
func TestAnAppOpensOnItsOverview(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, page := range []string{podinfoPage, packagePage} {
		for _, q := range []string{"", "?tab=overview", "?tab=nonsense"} {
			o := overviewAt(t, s, page+q)
			tabs := firstNode(o.main, func(n *html.Node) bool { return n.Data == "nav" && hasClass(n, "tabs") && !insideOf(n, "#details") })
			if tabs == nil {
				t.Errorf("%s%s has no tabs", page, q)
				continue
			}
			var labels, current []string
			for _, a := range descendants(tabs, isTag("a")) {
				labels = append(labels, strings.Fields(wordsOf(a))[0])
				if attr(a, "aria-current") == "page" {
					current = append(current, wordsOf(a))
				}
			}
			if !slices.Equal(current, []string{"Overview"}) || len(labels) == 0 || labels[0] != "Overview" {
				t.Errorf("%s%s has the tabs %q with %q open, want Overview first and open", page, q, labels, current)
			}
			for _, want := range []string{"Graph", "Events", "Logs", "Conditions"} {
				if !slices.Contains(labels, want) {
					t.Errorf("%s%s has no tab %s: %q", page, q, want, labels)
				}
			}
			if o.side != nil {
				t.Errorf("%s%s opens with the details of %s", page, q, attr(o.side, "data-node"))
			}
		}
	}
}

// TestEveryTabLeadsToEveryOther: each tab keeps its address, in whichever
// frame it stands, and leads back to the Overview.
func TestEveryTabLeadsToEveryOther(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	all := []string{"", "graph", "events", "logs", "conditions", "provider"}
	for _, open := range all {
		p := providerPage
		if open != "" {
			p += "?tab=" + open
		}
		res := s.get(t, p)
		if res.status != http.StatusOK {
			t.Errorf("GET %s = %d", p, res.status)
			continue
		}
		strip := firstNode(parsed(t, res.body), func(n *html.Node) bool { return n.Data == "nav" && hasClass(n, "tabs") && !insideOf(n, "#details") })
		if strip == nil {
			t.Errorf("%s has no tabs", p)
			continue
		}
		to := []string{}
		for _, a := range descendants(strip, isTag("a")) {
			if !strings.HasPrefix(attr(a, "href"), providerPage) {
				t.Errorf("a tab of %s leads to %s", p, attr(a, "href"))
			}
			to = append(to, strings.TrimPrefix(query(t, a).Get("tab"), "overview"))
		}
		if !slices.Equal(to, all) {
			t.Errorf("the tabs of %s lead to %q, want %q with the Overview first", p, to, all)
		}
	}
}

// TestTheHeadOfAnApp: back to Installed, the name, the kind and namespace,
// and each state with its name, its circle and its word.
func TestTheHeadOfAnApp(t *testing.T) {
	type want struct{ axis, circle, word, value string }
	for name, tc := range map[string]struct {
		objs  []*unstructured.Unstructured
		page  string
		title string
		place string
		want  []want
	}{
		"an instance": {apitest.F1(t), podinfoPage, "podinfo", "Instance in default", []want{{"Controller", "done", "Applied", "Applied"}, {"Health", "done", "Healthy", "Healthy"}}},
		"a broken instance": {apitest.F1Broken(t), podinfoPage, "podinfo", "Instance in default",
			[]want{{"Controller", "done", "Applied", "Applied"}, {"Health", "error", "Degraded", "Degraded"}}},
		"a provider": {apitest.F1(t), providerPage, "backup-provider", "Instance in default",
			[]want{{"Controller", "done", "Applied", "Applied"}, {"Health", "done", "Healthy", "Healthy"}, {"Claim", "done", "Accepted", ""}}},
		"an app of the CLI": {apitest.F1(t), cliPage, "web", "Instance in web", []want{{"Controller", "done", "By the CLI", "ManagedExternally"}}},
		"a package":         {apitest.F1(t), packagePage, "podinfo", "Package in pkg", []want{{"Controller", "error", "Failed, tries again", "Failed"}, {"Health", "unknown", "Not known", "Unknown"}}},
		"a refused provider": {apitest.F1PackageHolder(t), refusedPage, "provider", "Package in pkg",
			[]want{{"Claim", "error", "Refused", ""}}},
	} {
		t.Run(name, func(t *testing.T) {
			o := overviewAt(t, newSite(t, tc.objs, apitest.AllowAll), tc.page)
			if o.head.Data != "header" || !hasClass(o.head, "head") {
				t.Errorf("#owner-head is a <%s class=%q>, want header.head", o.head.Data, attr(o.head, "class"))
			}
			if got := wordsOf(firstNode(o.head, isTag("h1"))); got != tc.title {
				t.Errorf("the title is %q, want %q", got, tc.title)
			}
			if got := wordsOf(o.head); !strings.Contains(got, tc.place) {
				t.Errorf("the head does not say %q: %s", tc.place, got)
			}
			back := firstNode(o.head, func(n *html.Node) bool { return n.Data == "a" && hasClass(n, "back") })
			if back == nil || attr(back, "href") != "/installed" || wordsOf(back)+namesOf(back) == "" {
				t.Error("the head has no named link back to Installed")
			}
			for _, w := range tc.want {
				checkState(t, shownState(o.head, strings.ToLower(w.axis)), w.axis, w.circle, w.word, w.value)
			}
			if !slices.ContainsFunc(tc.want, func(w want) bool { return w.axis == "Claim" }) && shownState(o.head, "claim").axis != "" {
				t.Error("an app without a claim shows one")
			}
			for _, st := range descendants(o.head, withClass("stated")) {
				if !insideOf(st, ".end") {
					t.Errorf("the state %s does not stand in .end", attr(st, "data-axis"))
				}
			}
		})
	}
}

// TestTheHeadHasOneWordForEachState: the words of Installed, here too, and a
// value that nobody knows is not known.
func TestTheHeadHasOneWordForEachState(t *testing.T) {
	counts := map[string]any{"healthy": 2}
	for _, tc := range []struct {
		state        string
		retrying     bool
		word, circle string
	}{
		{"Reconciling", false, "Applying", "work"}, {"Suspended", false, "Suspended", "stopped"}, {"Stalled", false, "Stuck", "error"},
		{"Failed", true, "Failed, tries again", "error"}, {"Failed", false, "Failed", "error"}, {"Exploded", false, "Not known", "unknown"},
	} {
		s := podinfoAs(t, apitest.F1(t), map[string]any{"reconcile": map[string]any{"state": tc.state, "retrying": tc.retrying}, "suspended": tc.state == "Suspended"})
		checkState(t, shownState(overviewAt(t, s, podinfoPage).head, "controller"), "Controller", tc.circle, tc.word, tc.state)
	}
	for _, tc := range []struct{ state, word, circle string }{
		{"Progressing", "Progressing", "work"}, {"Missing", "Missing", "error"}, {"Unknown", "Not known", "unknown"}, {"Sleeping", "Not known", "unknown"},
	} {
		s := podinfoAs(t, apitest.F1(t), map[string]any{"health": map[string]any{"state": tc.state, "live": true, "counts": counts}})
		checkState(t, shownState(overviewAt(t, s, podinfoPage).head, "health"), "Health", tc.circle, tc.word, tc.state)
	}
}

// TestTheHeadSaysWhatIsNotWhole: below the states stands what is partial or
// not live, and the word stays.
func TestTheHeadSaysWhatIsNotWhole(t *testing.T) {
	for name, tc := range map[string]struct {
		partial, live bool
		has, lack     []string
	}{
		"whole":    {false, true, nil, []string{"partial", "not live"}},
		"partial":  {true, true, []string{"partial"}, []string{"not live"}},
		"not live": {false, false, []string{"not live"}, []string{"partial"}},
		"both":     {true, false, []string{"partial", "not live"}, nil},
	} {
		s := podinfoAs(t, apitest.F1(t), map[string]any{"health": map[string]any{
			"state": "Healthy", "partial": tc.partial, "live": tc.live, "counts": map[string]any{"healthy": 2},
		}})
		head := overviewAt(t, s, podinfoPage).head
		if got := shownState(head, "health"); got.words != "Healthy" || got.circle != "done" {
			t.Errorf("%s: the health reads %q with the circle %q, want its word alone", name, got.words, got.circle)
		}
		small := ""
		for _, n := range descendants(head, isTag("small")) {
			small += " " + strings.ToLower(wordsOf(n))
		}
		for _, w := range tc.has {
			if !strings.Contains(small, w) {
				t.Errorf("%s: the head does not say %q: %q", name, w, small)
			}
		}
		for _, w := range tc.lack {
			if strings.Contains(small, w) {
				t.Errorf("%s: the head says %q: %q", name, w, small)
			}
		}
	}
}

// TestTheHeadHasOneWordForEachClaim: what was decided about the claim of a
// provider. What the reader may not read, or what nobody knows, never looks
// accepted.
func TestTheHeadHasOneWordForEachClaim(t *testing.T) {
	for name, tc := range map[string]struct {
		c       v1.ProviderClaim
		circles []string // one of these; "" is a lock in place of a circle
		word    string   // "" is any word that does not say Accepted
	}{
		"accepted":        {claim(verdictAccepted, true), []string{"done"}, "Accepted"},
		"not active":      {claim(verdictAccepted, false), []string{"work"}, "Accepted, not active"},
		"refused":         {claim(verdictRefused, false), []string{"error"}, "Refused"},
		"waiting":         {claim(verdictPending, false), []string{"work"}, "Waiting"},
		"removal blocked": {claim(verdictRemovalBlocked, true), []string{"work"}, "Removal blocked"},
		"unknown verdict": {claim("Pondering", false), []string{"unknown"}, "Not known"},
		"locked":          {lockedClaim, []string{"unknown", ""}, ""},
	} {
		s := ownerAs(t, apitest.F1(t), "/instances/default/backup-provider", map[string]any{"providerOf": []v1.ProviderClaim{tc.c}})
		got := shownState(overviewAt(t, s, providerPage).head, "claim")
		if got.axis != "Claim" || !slices.Contains(tc.circles, got.circle) {
			t.Errorf("%s: the claim stands under %q with the circle %q, want one of %q", name, got.axis, got.circle, tc.circles)
		}
		if (tc.word != "" && got.words != tc.word) || got.words == "" || (tc.word == "" && strings.HasPrefix(got.words, "Accepted")) {
			t.Errorf("%s: the claim reads %q, want %q", name, got.words, tc.word)
		}
	}
}

// --- what is wrong ---

// TestNothingIsSaidToBeWrong: a healthy app shows no part, but the place is
// there, so that a part can come while the page is open.
func TestNothingIsSaidToBeWrong(t *testing.T) {
	o := overviewAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage)
	if len(o.troubles()) != 0 || wordsOf(o.trouble) != "" {
		t.Errorf("a healthy app says that something is wrong: %q", wordsOf(o.trouble))
	}
	if !follows(o.trouble, "instance:default/podinfo") {
		t.Error("the empty place does not follow the app, so nothing could come live")
	}
}

// TestWhatIsWrongHasAPartForEach: a part for the controller, the health and
// the claim, in this order, and for nothing that is only on its way,
// suspended or not known.
func TestWhatIsWrongHasAPartForEach(t *testing.T) {
	refused := claim(verdictRefused, false)
	refused.Reason = "DuplicateClaim"
	for _, tc := range []struct {
		controller, health string
		claim              v1.ProviderClaim
		want               []string
	}{
		{"Applied", "Healthy", claim(verdictAccepted, true), nil},
		{"Failed", "Healthy", claim(verdictAccepted, true), []string{"controller"}},
		{"Stalled", "Healthy", claim(verdictAccepted, true), []string{"controller"}},
		{"Applied", "Degraded", claim(verdictAccepted, true), []string{"health"}},
		{"Applied", "Missing", claim(verdictAccepted, true), []string{"health"}},
		{"Applied", "Healthy", refused, []string{"claim"}},
		{"Failed", "Degraded", refused, []string{"controller", "health", "claim"}},
		{"Suspended", "Degraded", claim(verdictAccepted, true), []string{"health"}},
		{"ManagedExternally", "Missing", refused, []string{"health", "claim"}},
		{"Reconciling", "Progressing", claim(verdictPending, false), nil},
		{"Suspended", "Healthy", claim(verdictAccepted, false), nil},
		{"Unknown", "Unknown", claim("Pondering", false), nil},
		{"Exploded", "Sleeping", lockedClaim, nil},
		{"Applied", "Healthy", claim(verdictRemovalBlocked, true), nil},
	} {
		s := ownerAs(t, apitest.F1(t), "/instances/default/backup-provider", map[string]any{
			"reconcile":  map[string]any{"state": tc.controller},
			"health":     map[string]any{"state": tc.health, "live": true, "counts": map[string]any{"healthy": 1}},
			"providerOf": []v1.ProviderClaim{tc.claim},
		})
		if got := overviewAt(t, s, providerPage).by(); !slices.Equal(got, tc.want) && len(got)+len(tc.want) > 0 {
			t.Errorf("%s, %s and the claim %q: the parts speak of %q, want %q", tc.controller, tc.health, tc.claim.Verdict, got, tc.want)
		}
	}
}

// brokenPodMessage is the whole message of the broken Pod, as the read API
// serves it.
func brokenPodMessage(t *testing.T, s *site) string {
	t.Helper()
	nodes := apiDoc[v1.Graph](t, s, podinfoPage+"/graph").Nodes
	for i := range nodes {
		if n := &nodes[i]; n.ID == nodeBrokenPod && n.Health != nil && n.Health.Message != "" {
			return strings.Join(strings.Fields(n.Health.Message), " ")
		}
	}
	t.Fatal("no Pod of the capture waits for its image")
	return ""
}

// TestAnImageThatCannotBePulled: the sentence, the message of the cluster
// whole, and a button to the Pod, not to the Deployment that carries the same
// reason.
func TestAnImageThatCannotBePulled(t *testing.T) {
	s := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	o := overviewAt(t, s, podinfoPage)
	if got := o.by(); !slices.Equal(got, []string{"health"}) {
		t.Fatalf("the parts speak of %q, want the health alone", got)
	}
	part := o.troubleBy(t, "health")
	if got := headingOf(part); got != imageSentence {
		t.Errorf("the part begins with %q, want %q", got, imageSentence)
	}
	if want := brokenPodMessage(t, s); !strings.Contains(wordsOf(part), want) {
		t.Errorf("the part does not show the message whole:\n%s\nwant\n%s", wordsOf(part), want)
	}
	checkShows(t, part, "Show the Pod", nodeBrokenPod)
	checkLeadsToEvents(t, part, podinfoPage)
	// It is the first thing below the head.
	if first := firstNode(o.main, func(n *html.Node) bool { return slices.Contains([]string{"trouble", "tree", "about"}, attr(n, "id")) }); first != o.trouble {
		t.Errorf("#%s stands before what is wrong", attr(first, "id"))
	}
}

// TestAReasonThatNobodyKnows: the word of the cluster stands there as it was
// written, with the message, and no sentence is invented.
func TestAReasonThatNobodyKnows(t *testing.T) {
	rename := func(_ string, doc map[string]any) {
		eachMap(doc, func(m map[string]any) {
			if m["reason"] == "ImagePullBackOff" {
				m["reason"], m["message"] = "SomethingNew", "the whale has left the shore"
				delete(m, "title")
				delete(m, "meaning")
				delete(m, "nextStep")
			}
		})
	}
	o := overviewAt(t, mount(t, rewriting(t, apitest.New(t, apitest.F1Broken(t), apitest.AllowAll), rename)), podinfoPage)
	part := o.troubleBy(t, "health")
	if got := headingOf(part); got != "SomethingNew" {
		t.Errorf("the part begins with %q, want the reason as it was written", got)
	}
	if got := wordsOf(part); !strings.Contains(got, "the whale has left the shore") || strings.Contains(got, imageSentence) {
		t.Errorf("the part says %q, want the message and no sentence", got)
	}
	checkShows(t, part, "Show the Pod", nodeBrokenPod)
}

// failedToApply lets the last apply of podinfo fail with reason.
func failedToApply(t *testing.T, objs []*unstructured.Unstructured, reason, message string) []*unstructured.Unstructured {
	t.Helper()
	conds := []any{map[string]any{
		"type": "Ready", "status": "False", "reason": reason, "message": message,
		"lastTransitionTime": "2026-10-21T16:05:00Z", "observedGeneration": int64(1),
	}}
	if err := unstructured.SetNestedSlice(instanceNamed(t, objs, "default", "podinfo").Object, conds, "status", "conditions"); err != nil {
		t.Fatal(err)
	}
	return objs
}

// TestTwoThingsAreWrong: the controller first, with its sentence, its message
// and what to do, and then the health.
func TestTwoThingsAreWrong(t *testing.T) {
	const message = `apply failed: deployments.apps "podinfo-podinfo" is forbidden`
	s := newSite(t, failedToApply(t, apitest.F1Broken(t), "ApplyFailed", message), apitest.AllowAll)
	o := overviewAt(t, s, podinfoPage)
	if got := o.by(); !slices.Equal(got, []string{"controller", "health"}) {
		t.Fatalf("the parts speak of %q, want the controller and then the health", got)
	}
	var ready v1.Condition
	for _, c := range apiDoc[v1.Instance](t, s, "/instances/default/podinfo").Conditions {
		if c.Type == "Ready" {
			ready = c
		}
	}
	part := o.troubleBy(t, "controller")
	if got := headingOf(part); ready.Title == "" || got != ready.Title {
		t.Errorf("the part of the controller begins with %q, want the title %q that the read API serves", got, ready.Title)
	}
	for _, want := range []string{message, strings.Join(strings.Fields(ready.NextStep), " ")} {
		if want == "" || !strings.Contains(wordsOf(part), want) {
			t.Errorf("the part of the controller lacks %q: %s", want, wordsOf(part))
		}
	}
	checkLeadsToEvents(t, part, podinfoPage)
	if got := headingOf(o.troubleBy(t, "health")); got != imageSentence {
		t.Errorf("the part of the health begins with %q", got)
	}
}

// TestAControllerReasonThatNobodyKnows: the same rule for the controller.
func TestAControllerReasonThatNobodyKnows(t *testing.T) {
	s := newSite(t, failedToApply(t, apitest.F1(t), "SomethingNew", "the whale has left the shore"), apitest.AllowAll)
	part := overviewAt(t, s, podinfoPage).troubleBy(t, "controller")
	if got := headingOf(part); got != "SomethingNew" {
		t.Errorf("the part begins with %q, want the reason as it was written", got)
	}
	if !strings.Contains(wordsOf(part), "the whale has left the shore") {
		t.Errorf("the part lacks the message: %s", wordsOf(part))
	}
}

// TestASourceThatIsNotReady: a package that cannot be applied says why, and
// what the portal knows to do.
func TestASourceThatIsNotReady(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	o := overviewAt(t, s, packagePage)
	if got := o.by(); !slices.Equal(got, []string{"controller"}) {
		t.Fatalf("the parts speak of %q, want the controller alone: its health is not known and not wrong", got)
	}
	part := o.troubleBy(t, "controller")
	if got := headingOf(part); got != "The source of the package is not ready" {
		t.Errorf("the part begins with %q", got)
	}
	for _, want := range []string{"getting OCIRepository pkg/podinfo-release: no matches for kind", "Check the source object the package names"} {
		if !strings.Contains(wordsOf(part), want) {
			t.Errorf("the part lacks %q: %s", want, wordsOf(part))
		}
	}
	checkLeadsToEvents(t, part, packagePage)
}

// TestARefusedClaim: the claim was refused, and the part says so with the
// reason and the message of the controller.
func TestARefusedClaim(t *testing.T) {
	part := overviewAt(t, newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), refusedPage).troubleBy(t, "claim")
	if got := headingOf(part); got != "The claim of a provider was refused" {
		t.Errorf("the part begins with %q", got)
	}
	for _, want := range []string{"ProviderMismatch", "Claim names provider ModuleInstance pkg/provider, which does not exist, so the claim is not rendered output"} {
		if !strings.Contains(wordsOf(part), want) {
			t.Errorf("the part lacks %q: %s", want, wordsOf(part))
		}
	}
	checkLeadsToEvents(t, part, refusedPage)
}

// deadlineExceeded lets the rollout of podinfo fail after its deadline.
func deadlineExceeded(t *testing.T, objs []*unstructured.Unstructured) []*unstructured.Unstructured {
	t.Helper()
	conds := []any{map[string]any{
		"type": "Progressing", "status": "False", "reason": "ProgressDeadlineExceeded",
		"message": `ReplicaSet "podinfo-podinfo-794bd8c7fb" has timed out progressing.`,
	}}
	for _, o := range objs {
		if o.GetKind() == "Deployment" && o.GetName() == "podinfo-podinfo" {
			if err := unstructured.SetNestedSlice(o.Object, conds, "status", "conditions"); err != nil {
				t.Fatal(err)
			}
			return objs
		}
	}
	t.Fatal("the capture has no Deployment of podinfo")
	return nil
}

// TestThePodComesBeforeItsDeployment: both failed, and the Pod is the cause.
// Where no Pod is broken, the object that failed is shown.
func TestThePodComesBeforeItsDeployment(t *testing.T) {
	part := overviewAt(t, newSite(t, deadlineExceeded(t, apitest.F1Broken(t)), apitest.AllowAll), podinfoPage).troubleBy(t, "health")
	if got := headingOf(part); got != imageSentence {
		t.Errorf("the part begins with %q, want the sentence of the Pod", got)
	}
	checkShows(t, part, "Show the Pod", nodeBrokenPod)
	if linkSaying(part, "Show the Deployment") != nil {
		t.Error("the part also leads to the Deployment")
	}

	part = overviewAt(t, newSite(t, deadlineExceeded(t, apitest.F1(t)), apitest.AllowAll), podinfoPage).troubleBy(t, "health")
	checkShows(t, part, "Show the Deployment", nodeDeployment)
	if linkSaying(part, "Show the Pod") != nil {
		t.Error("the part leads to a Pod that is well")
	}
}

// TestAnObjectThatIsMissing: an app that was applied and lost an object.
func TestAnObjectThatIsMissing(t *testing.T) {
	objs := slices.DeleteFunc(apitest.F1(t), func(o *unstructured.Unstructured) bool {
		return o.GetKind() == "Service" && o.GetName() == "podinfo-podinfo"
	})
	s := newSite(t, objs, apitest.AllowAll)
	if got := apiDoc[v1.Instance](t, s, "/instances/default/podinfo").Health.State; got != "Missing" {
		t.Fatalf("the health is %s, so the test checks nothing", got)
	}
	o := overviewAt(t, s, podinfoPage)
	checkShows(t, o.troubleBy(t, "health"), "Show the Service", nodeService)
	says(t, "what is missing", o.troubleBy(t, "health"), "The Service podinfo-podinfo is not there")
	if circle, word := o.line(t, nodeService).state(); circle != "error" || word != "Missing" {
		t.Errorf("the line of the missing Service reads %q with the circle %q", word, circle)
	}
}

// TestACauseThatMayNotBeRead: the part says so, names no reason and opens
// nothing. Nor does it invent a reason where everything can be read.
func TestACauseThatMayNotBeRead(t *testing.T) {
	health := func(p string, doc map[string]any) {
		if p == "/instances/default/podinfo" {
			doc["health"].(map[string]any)["state"] = "Degraded"
		}
	}
	known := regexp.MustCompile(`Show the |Current|InProgress|NotFound|Failed|cannot be pulled`)
	s := mount(t, rewriting(t, apitest.New(t, apitest.F1(t), apitest.DenyResources("deployments")), health))
	part := overviewAt(t, s, podinfoPage).troubleBy(t, "health")
	if got := wordsOf(part); !strings.Contains(got, "may not read") || known.MatchString(got) {
		t.Errorf("the part says %q, want that an object that the reader may not read can be the cause, and no reason", got)
	}
	checkLeadsToEvents(t, part, podinfoPage)

	s = mount(t, rewriting(t, apitest.New(t, apitest.F1(t), apitest.AllowAll), health))
	part = overviewAt(t, s, podinfoPage).troubleBy(t, "health")
	if got := wordsOf(part); got == "" || known.MatchString(got) {
		t.Errorf("no object has a reason, and the part says %q", got)
	}
}

// TestWhatIsWrongInsideTheCluster: the portal in the cluster drops the text
// of the controller, and the sentence still stands.
func TestWhatIsWrongInsideTheCluster(t *testing.T) {
	const message = "apply failed: the secret is hunter2"
	s := newInClusterSite(t, failedToApply(t, apitest.F1(t), "ApplyFailed", message), apitest.AllowAll)
	part := overviewAt(t, s, podinfoPage).troubleBy(t, "controller")
	if got := headingOf(part); got == "" || got == "ApplyFailed" {
		t.Errorf("the part begins with %q, want the sentence of the reason", got)
	}
	if strings.Contains(overviewAt(t, s, podinfoPage).body, "hunter2") {
		t.Error("the page shows the text of the controller")
	}
}

// --- the tree ---

// below says whether the lines of kids stand below the line of parent, before
// any line that is not below it.
func below(ids []string, parent string, kids ...string) bool {
	i := slices.Index(ids, parent)
	if i < 0 || i+1+len(kids) > len(ids) {
		return false
	}
	got := slices.Sorted(slices.Values(ids[i+1 : i+1+len(kids)]))
	return slices.Equal(got, slices.Sorted(slices.Values(kids)))
}

// TestTheTreeOfPodinfo: the component, below it its objects, and below these
// what the cluster made, each with its icon, its kind, its name and its
// state.
func TestTheTreeOfPodinfo(t *testing.T) {
	o := overviewAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage)
	if ul := firstNode(o.tree, func(n *html.Node) bool { return n.Data == "ul" && hasClass(n, "tree") }); ul == nil {
		t.Fatal("there is no ul.tree")
	}
	ids := o.lineIDs()
	if !below(ids, nodeComponent, nodeService, nodeDeployment, nodeReplicaSet, nodePod, nodePod2) ||
		!below(ids, nodeDeployment, nodeReplicaSet, nodePod, nodePod2) || !below(ids, nodeReplicaSet, nodePod, nodePod2) {
		t.Errorf("the lines are\n%q\nwant the component, its two objects, and below the Deployment the ReplicaSet and its two Pods", ids)
	}
	for id, want := range map[string][2]string{
		nodeComponent: {"Component", "podinfo"}, nodeService: {"Service", "podinfo-podinfo"}, nodeDeployment: {"Deployment", "podinfo-podinfo"},
		nodeReplicaSet: {"ReplicaSet", "podinfo-podinfo-d9585d794"}, nodePod: {"Pod", "podinfo-podinfo-d9585d794-67j74"},
	} {
		l := o.line(t, id)
		if !strings.Contains(l.words()+" "+l.names(), want[0]) || !strings.Contains(l.words(), want[1]) {
			t.Errorf("the line of %s reads %q, want the kind %s and the name %s", id, l.words(), want[0], want[1])
		}
		if !l.hasIcon() {
			t.Errorf("the line of %s has no icon", id)
		}
		if circle, word := l.state(); circle != "done" || word != "Healthy" {
			t.Errorf("the line of %s reads %q with the circle %q", id, word, circle)
		}
		if a := l.opener(t); a == nil || !strings.HasPrefix(attr(a, "href"), podinfoPage+"?") {
			t.Errorf("the line of %s has no link that opens its details", id)
		}
	}
}

// TestTheTreeShowsWhatTheGraphShows: each box of the graph by level has one
// line, no line is there that the graph has not, and what hangs on another
// stands below it.
func TestTheTreeShowsWhatTheGraphShows(t *testing.T) {
	for name, tc := range map[string]struct {
		objs []*unstructured.Unstructured
		page string
	}{
		"podinfo": {apitest.F1(t), podinfoPage}, "broken": {apitest.F1Broken(t), podinfoPage}, "provider": {apitest.F1(t), providerPage},
		"cli": {apitest.F1(t), cliPage}, "groups": {apitest.F1(t), cmPage}, "package": {apitest.F1PackageHolder(t), refusedPage},
		"large": {apitest.F1WithCommerce(t, false), shopPage},
	} {
		s := newSite(t, tc.objs, apitest.AllowAll)
		g := apiDoc[v1.Graph](t, s, tc.page+"/graph?components=fold")
		want := []string{}
		own := map[string]bool{}
		for _, n := range g.Nodes {
			// The app itself is the page, and the module is in "About".
			if n.Kind == "instance" || n.Kind == "package" || n.Kind == "module" {
				own[n.ID] = true
				continue
			}
			want = append(want, n.ID)
		}
		got := []string{}
		for _, id := range overviewAt(t, s, tc.page).lineIDs() {
			if !own[id] {
				got = append(got, id)
			}
		}
		if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
			t.Errorf("%s: the tree has the lines\n%q\nand the graph has\n%q", name, got, want)
			continue
		}
		for _, e := range g.Edges {
			if from, to := slices.Index(got, e.From), slices.Index(got, e.To); from >= 0 && to >= 0 && from > to && slices.Contains([]string{"hasComponent", "owns", "controls"}, e.Kind) {
				t.Errorf("%s: %s stands above %s, on which it hangs", name, e.To, e.From)
			}
		}
	}
}

// TestTheTreeOfABrokenApp: the lines show what is broken, each its own state.
func TestTheTreeOfABrokenApp(t *testing.T) {
	o := overviewAt(t, newSite(t, apitest.F1Broken(t), apitest.AllowAll), podinfoPage)
	for id, want := range map[string][2]string{
		nodeBrokenPod: {"error", "Degraded"}, nodeDeployment: {"error", "Degraded"}, nodeComponent: {"error", "Degraded"}, nodeService: {"done", "Healthy"},
		"obj:apps/ReplicaSet/default/podinfo-podinfo-794bd8c7fb": {"work", "Progressing"},
	} {
		if circle, word := o.line(t, id).state(); circle != want[0] || word != want[1] {
			t.Errorf("the line of %s reads %q with the circle %q, want %q with %q", id, word, circle, want[1], want[0])
		}
	}
}

// TestTheTreeOfAPackage: its source stands first, and a package that applied
// nothing says so.
func TestTheTreeOfAPackage(t *testing.T) {
	o := overviewAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), packagePage)
	ids := slices.DeleteFunc(o.lineIDs(), func(id string) bool { return strings.HasPrefix(id, "mp:") })
	if !slices.Equal(ids, []string{nodeSource}) {
		t.Fatalf("the tree has the lines %q, want the source alone", ids)
	}
	l := o.line(t, nodeSource)
	if !strings.Contains(l.words()+" "+l.names(), "OCIRepository") || !strings.Contains(l.words(), "podinfo-release") || !l.hasIcon() {
		t.Errorf("the line of the source reads %q", l.words())
	}
	if circle, word := l.state(); circle == "done" || word == "Healthy" {
		t.Errorf("a source that does not exist reads %q with the circle %q", word, circle)
	}
	if got := strings.ToLower(wordsOf(o.tree)); !strings.Contains(got, "nothing is applied") {
		t.Errorf("the tree does not say that nothing is applied: %q", got)
	}
	if got := strings.ToLower(wordsOf(overviewAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage).tree)); strings.Contains(got, "nothing is applied") {
		t.Error("the tree of an app with objects says that nothing is applied")
	}
}

// groupLink is the link of a group's line that opens or closes it.
func groupLink(t *testing.T, l treeLine) *html.Node {
	t.Helper()
	return l.first(func(n *html.Node) bool { return n.Data == "a" && query(t, n).Get("node") == "" })
}

// TestAGroupIsOneLineThatOpens: closed, a group has its counts and none of
// its members. Its link opens it in place, the address holds it, the graph
// shows the same one open, and a second press closes it.
func TestAGroupIsOneLineThatOpens(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	closed := overviewAt(t, s, cmPage)
	for id, want := range map[string]string{cmCRDs: "CRDs 1 component", cmRBAC: "RBAC 13 components"} {
		words := strings.Join(strings.FieldsFunc(closed.line(t, id).words(), func(r rune) bool { return r == ' ' || r == '·' || r == ',' }), " ")
		if !strings.Contains(words, want) {
			t.Errorf("the line of %s reads %q, want its name and its count, %q", id, words, want)
		}
	}
	members := membersOfRBAC(t, s)
	for _, id := range members {
		if slices.Contains(closed.lineIDs(), id) {
			t.Errorf("the closed group shows %s", id)
		}
	}
	a := groupLink(t, closed.line(t, cmRBAC))
	if got := query(t, a)["expand"]; !slices.Equal(got, []string{cmRBAC}) {
		t.Fatalf("the line of the group leads to expand=%q", got)
	}
	open := overviewAt(t, s, attr(a, "href"))
	ids := open.lineIDs()
	at := slices.Index(ids, cmRBAC)
	for _, id := range members {
		if i := slices.Index(ids, id); at < 0 || i < at {
			t.Errorf("%s does not stand below its open group", id)
		}
	}
	if next := slices.IndexFunc(ids[at+1:], func(id string) bool { return strings.HasPrefix(id, "grp:") }); next >= 0 && next < len(members) {
		t.Error("another group stands among the members of the open one")
	}
	checkSameGroupInTheGraph(t, s, open)
	if got := query(t, groupLink(t, open.line(t, cmRBAC)))["expand"]; slices.Contains(got, cmRBAC) {
		t.Errorf("the line of the open group leads to expand=%q, want it closed", got)
	}
}

// membersOfRBAC are the components that the graph holds in this group.
func membersOfRBAC(t *testing.T, s *site) []string {
	t.Helper()
	members := []string{}
	nodes := apiDoc[v1.Graph](t, s, cmPage+"/graph?expand="+url.QueryEscape(cmRBAC)).Nodes
	for i := range nodes {
		if nodes[i].MemberOf == cmRBAC {
			members = append(members, nodes[i].ID)
		}
	}
	if len(members) != 13 {
		t.Fatalf("the group has %d members, so the test checks nothing", len(members))
	}
	return members
}

// checkSameGroupInTheGraph follows the tab Graph of a page with RBAC open.
func checkSameGroupInTheGraph(t *testing.T, s *site, o overview) {
	t.Helper()
	tab := linkSaying(o.main, "Graph")
	if got := query(t, tab)["expand"]; !slices.Equal(got, []string{cmRBAC}) {
		t.Fatalf("the tab Graph leads to expand=%q, want the open group", got)
	}
	g := levelAt(t, s, attr(tab, "href"))
	for id, want := range map[string]string{cmRBAC: "true", cmCRDs: "false"} {
		if got := attr(g.box(t, id).a, "aria-expanded"); got != want {
			t.Errorf("the graph has the group %s with aria-expanded=%q, want %q", id, got, want)
		}
	}
	for _, id := range membersOfRBAC(t, s) {
		if !slices.Contains(g.ids(), id) {
			t.Errorf("the graph has the group open without %s", id)
		}
	}
}

// TestManyPodsAreOneLine: in an app that folds, more than five Pods of one
// parent are one line with their count, which opens.
func TestManyPodsAreOneLine(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	o := overviewAt(t, s, shopPage+"?expand="+url.QueryEscape(shopComp("storefront")))
	var group string
	for _, id := range o.lineIDs() {
		if strings.HasPrefix(id, "grp:pods") {
			group = id
		}
		if strings.Contains(id, "/Pod/commerce/commerce-storefront-") {
			t.Errorf("the closed line of 14 Pods stands beside %s", id)
		}
	}
	if group == "" {
		t.Fatalf("14 Pods are no group: %q", o.lineIDs())
	}
	l := o.line(t, group)
	if !strings.Contains(l.words(), "14") || !strings.Contains(l.words(), "Pods") {
		t.Errorf("the line of the Pods reads %q", l.words())
	}
	n := 0
	for _, id := range overviewAt(t, s, attr(groupLink(t, l), "href")).lineIDs() {
		if strings.Contains(id, "/Pod/commerce/commerce-storefront-") {
			n++
		}
	}
	if n != 14 {
		t.Errorf("the open line shows %d Pods, want 14", n)
	}
}

// checkLocked: a line with a lock and its word, and never a state.
func checkLocked(t *testing.T, l treeLine, word string) {
	t.Helper()
	if l.first(isCircle) != nil || !strings.Contains(l.words(), word) {
		t.Errorf("the line of %s reads %q, want %q and no circle", l.id, l.words(), word)
	}
	for _, state := range []string{"Healthy", "Degraded", "Progressing", "Missing", "Not known"} {
		if strings.Contains(l.words()+l.names(), state) {
			t.Errorf("the line of %s has a lock and the state %s", l.id, state)
		}
	}
	if !l.hasIcon() {
		t.Errorf("the line of %s has no lock", l.id)
	}
}

// TestAnObjectWithoutRightsIsLocked: it stays in the tree, with a lock.
func TestAnObjectWithoutRightsIsLocked(t *testing.T) {
	o := overviewAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("services")), podinfoPage)
	checkLocked(t, o.line(t, nodeService), "Locked")
	if circle, word := o.line(t, nodeDeployment).state(); circle != "done" || word != "Healthy" {
		t.Errorf("the Deployment that may be read reads %q with %q", word, circle)
	}
}

// withSecret puts a Secret into the inventory of podinfo.
func withSecret(t *testing.T) []*unstructured.Unstructured {
	t.Helper()
	objs := apitest.F1(t)
	o := instanceNamed(t, objs, "default", "podinfo")
	entries, _, err := unstructured.NestedSlice(o.Object, "status", "inventory", "entries")
	if err != nil {
		t.Fatal(err)
	}
	entries = append(entries, map[string]any{"component": "podinfo", "kind": "Secret", "name": "podinfo-key", "namespace": "default", "v": "v1"})
	if err := unstructured.SetNestedSlice(o.Object, entries, "status", "inventory", "entries"); err != nil {
		t.Fatal(err)
	}
	return objs
}

const nodeSecret = "obj:_/Secret/default/podinfo-key"

// TestASecretIsNamedAndNeverRead: a Secret that an app holds stands in the
// tree with a lock, and nobody may have it read.
func TestASecretIsNamedAndNeverRead(t *testing.T) {
	asked := false
	rule := func(_ string, a authorizationv1.ResourceAttributes) bool {
		asked = asked || a.Resource == "secrets"
		return true
	}
	o := overviewAt(t, newSite(t, withSecret(t), rule), podinfoPage+"?node="+url.QueryEscape(nodeSecret)+"&view=yaml")
	checkLocked(t, o.line(t, nodeSecret), "podinfo-key")
	if asked {
		t.Error("the portal asked for the right to read a Secret")
	}
	if o.side == nil || firstNode(o.side, isTag("pre")) != nil {
		t.Error("the details of the Secret are not there, or show a document")
	}
}

// --- About ---

// TestAboutAnInstance: what the cluster recorded, and a link to the details
// of the app itself.
func TestAboutAnInstance(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	o := overviewAt(t, s, podinfoPage)
	doc := apiDoc[v1.Instance](t, s, "/instances/default/podinfo")
	words := strings.ReplaceAll(wordsOf(o.about), " ", "")
	for _, want := range []string{"testing.opmodel.dev/modules/controller/podinfo@v0", "v0.1.12", "podinfo-applier"} {
		if !strings.Contains(words, want) {
			t.Errorf("About lacks %q: %s", want, wordsOf(o.about))
		}
	}
	for label, want := range map[string]string{"namespace": "default", "managed by": "opm-controller", "objects": "2"} {
		if got := factNamed(t, o.about, label); got != want {
			t.Errorf("About says %q beside %q, want %q", got, label, want)
		}
	}
	if len(doc.RenderContracts) != 7 {
		t.Fatalf("podinfo records %d contracts, so the test checks nothing", len(doc.RenderContracts))
	}
	for _, c := range doc.RenderContracts {
		if !strings.Contains(words, path.Base(c)) {
			t.Errorf("About does not name the contract %s", c)
		}
	}
	checkTimes(t, "About", o.about, "2026-10-21T16:04:28Z")
	itself := firstNode(o.about, func(n *html.Node) bool { return n.Data == "a" && query(t, n).Get("node") == nodePodinfo })
	if itself == nil || !strings.Contains(wordsOf(itself), "podinfo") {
		t.Error("About has no name of the app that opens the details of the app itself")
	}
}

// checkTimes: the times that stand in n, as the cluster recorded them.
func checkTimes(t *testing.T, what string, n *html.Node, want ...string) {
	t.Helper()
	times := descendants(n, isTag("time"))
	got := make([]string, 0, len(times))
	for _, e := range times {
		got = append(got, attr(e, "datetime"))
	}
	if !slices.Equal(got, want) && len(got)+len(want) > 0 {
		t.Errorf("%s: the times are %q, want %q", what, got, want)
	}
}

// TestAboutAnAppOfTheCLI: the CLI does not record what it used.
func TestAboutAnAppOfTheCLI(t *testing.T) {
	o := overviewAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), cliPage)
	if got := factNamed(t, o.about, "managed by"); got != "opm-cli" {
		t.Errorf("About says %q beside \"Managed by\"", got)
	}
	if got := strings.ToLower(factNamed(t, o.about, "uses")); !strings.Contains(got, "not recorded") {
		t.Errorf("About says that the app uses %q, want that it is not recorded", got)
	}
	// Who else may come to manage an app is not one of these two.
	objs := apitest.F1(t)
	if err := unstructured.SetNestedField(instanceNamed(t, objs, "web", "web").Object, "robot", "spec", "owner"); err != nil {
		t.Fatal(err)
	}
	if got := factNamed(t, overviewAt(t, newSite(t, objs, apitest.AllowAll), cliPage).about, "managed by"); strings.HasPrefix(got, "opm-") || got == "" {
		t.Errorf("an owner that nobody knows reads %q", got)
	}
}

// packageWith changes the spec of the package podinfo.
func packageWith(t *testing.T, change func(spec map[string]any)) []*unstructured.Unstructured {
	t.Helper()
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() == "ModulePackage" && o.GetName() == "podinfo" {
			change(o.Object["spec"].(map[string]any))
			return objs
		}
	}
	t.Fatal("the capture has no package")
	return nil
}

// TestAboutAPackage: its source with what the package asks for, and "not
// recorded" for what is not there.
func TestAboutAPackage(t *testing.T) {
	about := func(objs []*unstructured.Unstructured) *html.Node {
		return overviewAt(t, newSite(t, objs, apitest.AllowAll), packagePage).about
	}
	a := about(apitest.F1(t))
	if got := factNamed(t, a, "source"); !strings.HasPrefix(got, "OCIRepository pkg/podinfo-release") {
		t.Errorf("the source reads %q", got)
	}
	for label, want := range map[string]string{"interval": "every 1 min", "path": ".", "namespace": "pkg", "managed by": "opm-controller", "objects": "0", "revision": "not recorded", "last applied": "not recorded"} {
		if got := factNamed(t, a, label); !strings.EqualFold(got, want) {
			t.Errorf("About says %q beside %q, want %q", got, label, want)
		}
	}
	checkTimes(t, "a package that was never applied", a)

	yes := factNamed(t, a, "prun")
	no := factNamed(t, about(packageWith(t, func(spec map[string]any) { spec["prune"] = false })), "prun")
	none := factNamed(t, about(packageWith(t, func(spec map[string]any) { delete(spec, "prune") })), "prun")
	if yes == "" || no == "" || yes == no || !strings.EqualFold(none, "not recorded") {
		t.Errorf("pruning reads %q, without it %q, and where it is not set %q", yes, no, none)
	}
	deps := wordsOf(about(packageWith(t, func(spec map[string]any) {
		spec["dependsOn"] = []any{map[string]any{"name": "first"}, map[string]any{"name": "second", "namespace": "infra"}}
	})))
	if !strings.Contains(deps, "pkg/first") || !strings.Contains(deps, "infra/second") {
		t.Errorf("About does not name the packages that it depends on: %s", deps)
	}
}

// --- History ---

// runsOf are the lines of the history, each with one circle.
func runsOf(t *testing.T, history *html.Node) []*html.Node {
	t.Helper()
	circles := descendants(history, isCircle)
	out := make([]*html.Node, 0, len(circles))
	for _, c := range circles {
		n := c.Parent
		for n != nil && n.Data != "li" && n.Data != "tr" {
			n = n.Parent
		}
		if n == nil {
			t.Fatal("a circle of the history stands in no line")
		}
		out = append(out, n)
	}
	return out
}

// TestTheHistoryTellsEachRun: the newest first, with its outcome, its time
// and its message, and a time only where one was recorded.
func TestTheHistoryTellsEachRun(t *testing.T) {
	at := time.Date(2026, 10, 21, 16, 5, 0, 0, time.UTC)
	earlier := at.Add(-time.Hour)
	s := podinfoAs(t, apitest.F1(t), map[string]any{"history": []v1.HistoryEntry{
		{Action: "reconcile", Outcome: "Failed", Sequence: 9, StartedAt: &at, FinishedAt: &at, Message: "apply failed: the registry is away"},
		{Action: "reconcile", Phase: "complete", Outcome: "Succeeded", Sequence: 8, StartedAt: &earlier, FinishedAt: &earlier, InventoryCount: 2},
		{Action: "reconcile", Outcome: "Unknown", Sequence: 7},
	}})
	h := overviewAt(t, s, podinfoPage).history
	runs := runsOf(t, h)
	if len(runs) != 3 {
		t.Fatalf("the history has %d runs, want 3: %s", len(runs), wordsOf(h))
	}
	for i, want := range []struct{ circle, word, message, time string }{
		{"error", "Failed", "apply failed: the registry is away", "2026-10-21T16:05:00Z"},
		{"done", "", "", "2026-10-21T15:05:00Z"}, // any word that does not say Failed
		{"unknown", "Not known", "", ""},
	} {
		circle, word := attr(firstNode(runs[i], isCircle), "data-state"), wordsOf(firstNode(runs[i], withClass("standing")))
		if circle != want.circle || word == "" || (want.word != "" && word != want.word) || (want.word == "" && strings.Contains(word, "Failed")) {
			t.Errorf("run %d reads %q with the circle %q, want %q with %q", i+1, word, circle, want.word, want.circle)
		}
		if number := "run " + strconv.Itoa(9-i); !strings.Contains(wordsOf(runs[i]), number) {
			t.Errorf("run %d has no number: %s", i+1, wordsOf(runs[i]))
		}
		if !strings.Contains(wordsOf(runs[i]), want.message) {
			t.Errorf("run %d lacks its message: %s", i+1, wordsOf(runs[i]))
		}
		times := []string{}
		if want.time != "" {
			times = append(times, want.time)
		}
		checkTimes(t, "a run", runs[i], times...)
	}
}

// TestAHistoryWithoutARun says so, and shows no time.
func TestAHistoryWithoutARun(t *testing.T) {
	h := overviewAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), cliPage).history
	if got := strings.ToLower(wordsOf(h)); !strings.Contains(got, "no run is recorded") {
		t.Errorf("the empty history says %q", got)
	}
	checkTimes(t, "an empty history", h)
	if firstNode(h, isCircle) != nil {
		t.Error("the empty history has a circle")
	}
}

// --- every Overview ---

// TestThePartsFollowTheApp: each part of the page names the topic of the app,
// so it changes while the page is open.
func TestThePartsFollowTheApp(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, topic := range map[string]string{podinfoPage: "instance:default/podinfo", packagePage: "package:pkg/podinfo"} {
		o := overviewAt(t, s, page)
		for name, n := range map[string]*html.Node{"the head": o.head, "what is wrong": o.trouble, "the tree": o.tree, "About": o.about, "History": o.history} {
			if !follows(n, topic) {
				t.Errorf("%s: %s does not follow %s", page, name, topic)
			}
		}
	}
}

// TestEveryOverviewIsSound: each can be read by a screen reader, has no code
// written into it, names each id once and writes cluster text as text.
func TestEveryOverviewIsSound(t *testing.T) {
	fine, hostileSite := newSite(t, apitest.F1(t), apitest.AllowAll), newSite(t, hostileF1(t), apitest.AllowAll)
	shown := 0
	for _, page := range overviewPages {
		o := overviewAt(t, fine, page)
		checkAccessible(t, page, o.body)
		checkNoInlineCode(t, page, o.body)
		seen := map[string]bool{}
		for _, n := range descendants(parsed(t, o.body), func(n *html.Node) bool { return attr(n, "id") != "" }) {
			if seen[attr(n, "id")] {
				t.Errorf("%s repeats the id %q", page, attr(n, "id"))
			}
			seen[attr(n, "id")] = true
		}
		// A circle has its word beside it, or a name.
		for _, c := range descendants(o.main, isCircle) {
			if attr(c, "role") != "img" && !insideOf(c, ".standing") {
				t.Errorf("%s: a circle %q has neither a word nor a name", page, attr(c, "data-state"))
			}
		}
		h := overviewAt(t, hostileSite, page)
		if strings.Contains(h.body, "<script>alert") || strings.Contains(h.body, "<img src=x") {
			t.Errorf("%s writes cluster text as markup", page)
		}
		shown += strings.Count(wordsOf(h.main), "<script>alert(1)</script>")
	}
	if shown == 0 {
		t.Error("no Overview shows the hostile text at all, so the test checks nothing")
	}
}

// TestAnAppThatCannotBeShown: nobody is signed in, there is no such app, or
// the reader may not read it. Nothing of an Overview stands there.
func TestAnAppThatCannotBeShown(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	denied := newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances"))
	for name, tc := range map[string]struct {
		res    result
		status int
		says   string
	}{
		"signed out": {s.get(t, podinfoPage, anonymous), http.StatusUnauthorized, "You are not signed in"},
		"no such":    {s.get(t, "/instances/default/nope"), http.StatusNotFound, "Not found."},
		"locked":     {denied.get(t, podinfoPage), http.StatusOK, "you may not read this"},
	} {
		if tc.res.status != tc.status || !strings.Contains(tc.res.body, tc.says) {
			t.Errorf("%s = %d, want %d and %q", name, tc.res.status, tc.status, tc.says)
		}
		doc := parsed(t, tc.res.body)
		if findByID(doc, "tree") != nil || findByID(doc, "details") != nil || firstNode(doc, withClass("stated")) != nil {
			t.Errorf("%s: parts of an Overview stand there", name)
		}
	}
}
