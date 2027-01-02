package ui

import (
	"cmp"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the tab Graph as the server makes it: what a box says, what
// folds and opens, and where each link leads. Which box stands where, and which
// are open by themselves, internal/graph holds; zoom, pull, full screen and the
// live update are held in a browser.

const (
	shopPage = "/instances/" + apitest.CommerceNamespace + "/" + apitest.CommerceName
	shopRoot = "mi:" + apitest.CommerceNamespace + "/" + apitest.CommerceName
	shopDown = "obj:apps/Deployment/commerce/commerce-payments"
	// shopPod is the Pod of payments that crashes.
	shopPod   = "obj:_/Pod/commerce/commerce-payments-7d9f8b6c5-9wzrt"
	kioskPage = "/instances/" + apitest.KioskNamespace + "/" + apitest.KioskName
)

// shopComp is the id of a component of the large app.
func shopComp(name string) string { return "comp:mi/commerce/commerce/" + name }

// levelGraph is a tab Graph, taken apart.
type levelGraph struct {
	body        string
	main, sheet *html.Node
	// side is the panel with the details, or nil.
	side *html.Node
}

// graphTab is the address of the tab Graph of page, with pairs of a parameter
// and its value.
func graphTab(page string, pairs ...string) string {
	q := url.Values{"tab": {"graph"}}
	for i := 0; i+1 < len(pairs); i += 2 {
		q.Add(pairs[i], pairs[i+1])
	}
	return page + "?" + q.Encode()
}

// levelAt reads the page at p, which has to be a tab Graph.
func levelAt(t *testing.T, s *site, p string) levelGraph {
	t.Helper()
	res := s.get(t, p)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d", p, res.status)
	}
	g := levelGraph{body: res.body, main: findByID(parsed(t, res.body), "main")}
	g.sheet = findByID(g.main, "graph")
	if g.sheet == nil || g.sheet.Data != "section" || !hasClass(g.sheet, "graph") || !hasAttr(g.sheet, "data-graph") {
		t.Fatalf("%s has no section.graph#graph[data-graph]", p)
	}
	g.side = openDetails(g.main)
	return g
}

// levelBox is one box of the graph.
type levelBox struct {
	id string
	a  *html.Node
}

// boxes are the boxes in the order of the document, which is the order of the
// keyboard.
func (g levelGraph) boxes() []levelBox {
	found := descendants(firstNode(g.sheet, withClass("drawing")), isBox)
	out := make([]levelBox, 0, len(found))
	for _, a := range found {
		out = append(out, levelBox{id: attr(a, "data-node"), a: a})
	}
	return out
}

func isBox(n *html.Node) bool {
	return n.Data == "a" && hasClass(n, "node") && attr(n, "data-node") != ""
}

func (g levelGraph) ids() []string {
	bs := g.boxes()
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.id)
	}
	return out
}

func (g levelGraph) box(t *testing.T, id string) levelBox {
	t.Helper()
	for _, b := range g.boxes() {
		if b.id == id {
			return b
		}
	}
	t.Fatalf("the graph has no box for %s, only %q", id, g.ids())
	return levelBox{}
}

// open are the components and families that say they are open.
func (g levelGraph) open() []string {
	out := []string{}
	for _, b := range g.boxes() {
		if attr(b.a, "aria-expanded") == "true" {
			out = append(out, b.id)
		}
	}
	slices.Sort(out)
	return out
}

// components are the boxes of components, from the top.
func (g levelGraph) components() []string {
	return slices.DeleteFunc(g.ids(), func(id string) bool { return !strings.HasPrefix(id, "comp:") })
}

// has is the first element with an attribute, or nil.
func (g levelGraph) has(key string) *html.Node {
	return firstNode(g.sheet, func(n *html.Node) bool { return hasAttr(n, key) })
}

// shows is what stands above the graph about its size.
func (g levelGraph) shows() string { return wordsOf(g.has("data-box-count")) }

// kept is what the graph carries for a live refresh.
func (g levelGraph) kept(t *testing.T) url.Values { return keptBy(t, g.sheet) }

// keptBy is the query that n carries for a live refresh.
func keptBy(t *testing.T, n *html.Node) url.Values {
	t.Helper()
	q, err := url.ParseQuery(strings.TrimPrefix(attr(n, "data-keep"), "?"))
	if err != nil {
		t.Fatalf("data-keep=%q: %v", attr(n, "data-keep"), err)
	}
	return q
}

// openLines are the components among what a page names as open.
func openLines(kept url.Values) []string {
	lines := slices.DeleteFunc(slices.Clone(kept["expand"]), func(id string) bool { return !strings.HasPrefix(id, "comp:") })
	slices.Sort(lines)
	return lines
}

// refreshed is the address p as a live refresh asks for it, with what the page
// carries.
func refreshed(t *testing.T, p string, kept url.Values) string {
	t.Helper()
	u, err := url.Parse(p)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	maps.Copy(q, kept)
	u.RawQuery = q.Encode()
	return u.String()
}

func (b levelBox) name() string { return wordsOf(firstNode(b.a, withClass("name"))) }

func (b levelBox) more() string { return wordsOf(firstNode(b.a, withClass("more"))) }

func (b levelBox) state() string { return attr(b.a, "data-state") }

// checkBox holds a box to its circle, its two texts and its name for a screen
// reader. The line below the name has to contain more.
func checkBox(t *testing.T, g levelGraph, id, circle, name, more string, said ...string) {
	t.Helper()
	b := g.box(t, id)
	if b.state() != circle {
		t.Errorf("%s has data-state=%q, want %q", id, b.state(), circle)
	}
	found := descendants(b.a, isCircle)
	circles := make([]string, 0, len(found))
	for _, c := range found {
		circles = append(circles, attr(c, "data-state"))
	}
	want := []string{circle}
	if circle == "" || circle == "locked" {
		want = []string{}
	}
	if !slices.Equal(circles, want) {
		t.Errorf("%s has the circles %q, want %q", id, circles, want)
	}
	if b.name() != name || !strings.Contains(b.more(), more) {
		t.Errorf("%s reads %q with %q below, want %q with %q", id, b.name(), b.more(), name, more)
	}
	for _, want := range said {
		if !strings.Contains(attr(b.a, "aria-label"), want) {
			t.Errorf("%s is read aloud as %q, want it to hold %q", id, attr(b.a, "aria-label"), want)
		}
	}
}

// --- what a box says ---

// TestTheGraphOfPodinfo: every box is drawn, each with its circle and its two
// texts, and nothing folds.
func TestTheGraphOfPodinfo(t *testing.T) {
	g := levelAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), graphTab(podinfoPage))
	want := []string{nodePodinfo, nodeComponent, nodeDeployment, nodeReplicaSet, nodePod, nodePod2, nodeService}
	if got := g.ids(); !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
		t.Fatalf("the boxes are %q, want %q", got, want)
	}
	if got := g.shows(); got != "7 boxes" {
		t.Errorf("above the graph stands %q, want the number alone, %q", got, "7 boxes")
	}
	checkBox(t, g, nodePodinfo, "done", "podinfo", "", "podinfo", "Healthy")
	checkBox(t, g, nodeComponent, "done", "podinfo", "2 objects", "Component", "podinfo", "Healthy")
	checkBox(t, g, nodeDeployment, "done", "Deployment", "podinfo-podinfo", "Deployment", "podinfo-podinfo", "Healthy")
	checkBox(t, g, nodeService, "done", "Service", "podinfo-podinfo", "Service", "podinfo-podinfo", "Healthy")
	checkBox(t, g, nodeReplicaSet, "done", "d9585d794", "", "ReplicaSet", "podinfo-podinfo-d9585d794", "Healthy")
	checkBox(t, g, nodePod, "done", "67j74", "", "Pod", "podinfo-podinfo-d9585d794-67j74", "Healthy")
	for _, b := range g.boxes() {
		if made := b.id == nodeReplicaSet || b.id == nodePod || b.id == nodePod2; (attr(b.a, "data-made") == "cluster") != made {
			t.Errorf("%s has data-made=%q, and the cluster made it: %t", b.id, attr(b.a, "data-made"), made)
		}
		if hasAttr(b.a, "aria-expanded") || hasClass(b.a, "faint") || hasAttr(b.a, "aria-current") {
			t.Errorf("%s folds, is faint or is marked when nobody asked for it", b.id)
		}
		if title := firstNode(b.a, isTag("title")); wordsOf(title) == "" {
			t.Errorf("%s has no title", b.id)
		}
	}
	for _, key := range []string{"data-open-all", "data-fold-all", "data-show-all", "data-fold-pods", "data-sum"} {
		if g.has(key) != nil {
			t.Errorf("a graph with nothing to fold has a [%s]", key)
		}
	}
	// The module is in "About", and no box.
	if strings.Contains(attr(g.box(t, nodePodinfo).a, "aria-label"), "@v0") || slices.ContainsFunc(g.ids(), func(id string) bool { return strings.HasPrefix(id, "mod") }) {
		t.Errorf("the graph shows the module: %q", g.ids())
	}
}

// TestTheGraphOfABrokenApp: the Pod that waits has the red circle, what the
// cluster made is marked as such, and the line below says the reason.
func TestTheGraphOfABrokenApp(t *testing.T) {
	g := levelAt(t, newSite(t, apitest.F1Broken(t), apitest.AllowAll), graphTab(podinfoPage))
	checkBox(t, g, nodeBrokenPod, "error", "cc5ql", "ImagePullBackOff", "Pod", "podinfo-podinfo-794bd8c7fb-cc5ql", "Degraded")
	if b := g.box(t, nodeBrokenPod); attr(b.a, "data-made") != "cluster" {
		t.Errorf("the Pod has data-made=%q", attr(b.a, "data-made"))
	}
	checkBox(t, g, nodeDeployment, "error", "Deployment", "podinfo-podinfo", "Degraded")
	checkBox(t, g, nodeComponent, "error", "podinfo", "", "Degraded")
	checkBox(t, g, "obj:apps/ReplicaSet/default/podinfo-podinfo-794bd8c7fb", "work", "794bd8c7fb", "", "Progressing")
	checkBox(t, g, nodeService, "done", "Service", "podinfo-podinfo", "Healthy")
}

// TestABoxThatMayNotBeRead: a lock and its word, and no state.
func TestABoxThatMayNotBeRead(t *testing.T) {
	g := levelAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("services")), graphTab(podinfoPage))
	checkBox(t, g, nodeService, "locked", "Service", "Locked", "Service", "podinfo-podinfo", "Locked")
	b := g.box(t, nodeService)
	if said := wordsOf(b.a) + " " + namesOf(b.a); strings.Contains(said, "Healthy") || strings.Contains(said, "Not known") {
		t.Errorf("the locked box says a state: %q", said)
	}
	if firstNode(b.a, isTag("svg")) == nil {
		t.Error("the locked box has no lock")
	}
}

// TestTheBoxOfAClaim: a registration says the standing of its claim.
func TestTheBoxOfAClaim(t *testing.T) {
	f1, held := newSite(t, apitest.F1(t), apitest.AllowAll), newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	locked := newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations"))
	for name, tc := range map[string]struct {
		s                       *site
		page, id, circle, words string
	}{
		"accepted": {f1, providerPage, backupReg, "done", "Accepted"},
		"refused":  {held, refusedPage, refusedReg, "error", "Refused"},
		"locked":   {locked, providerPage, backupReg, "locked", "Locked"},
	} {
		t.Run(name, func(t *testing.T) {
			b := levelAt(t, tc.s, graphTab(tc.page)).box(t, tc.id)
			if b.state() != tc.circle || !strings.Contains(wordsOf(b.a), tc.words) || !strings.Contains(attr(b.a, "aria-label"), tc.words) {
				t.Errorf("the box reads %q, %q with data-state=%q, want %q with %q", wordsOf(b.a), attr(b.a, "aria-label"), b.state(), tc.words, tc.circle)
			}
		})
	}
}

// TestAFoldedClaimDoesNotLookWell: a component that is folded takes the
// standing of a claim that it holds and that is not accepted.
func TestAFoldedClaimDoesNotLookWell(t *testing.T) {
	for verdict, circle := range map[string]string{"Refused": "error", "Pending": "work", "Unknown": "unknown"} {
		t.Run(verdict, func(t *testing.T) {
			api := rewriting(t, apitest.New(t, apitest.F1WithCommerce(t, false), apitest.AllowAll), func(p string, doc map[string]any) {
				nodes, _ := doc["nodes"].([]any)
				for _, n := range nodes {
					if n := n.(map[string]any); n["id"] == shopComp("accounts") {
						n["fold"] = map[string]any{"open": false, "objects": 6, "objectsState": "Healthy", "pods": 3, "podsState": "Healthy", "claim": verdict}
					}
				}
			})
			if got := levelAt(t, mount(t, api), graphTab(shopPage)).box(t, shopComp("accounts")).state(); got != circle {
				t.Errorf("the folded component has data-state=%q, want %q", got, circle)
			}
		})
	}
}

// TestTheGraphOfAPackage: the source says whether it is ready and why not, and
// nothing is applied.
func TestTheGraphOfAPackage(t *testing.T) {
	g := levelAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), graphTab(packagePage))
	if got := g.ids(); len(got) != 2 || got[1] != nodeSource {
		t.Fatalf("the boxes are %q, want the package and its source", got)
	}
	src := g.box(t, nodeSource)
	if !strings.Contains(wordsOf(src.a), "Kind not installed") || src.state() == "done" || src.state() == "" {
		t.Errorf("the source reads %q with data-state=%q", wordsOf(src.a), src.state())
	}
	if said := attr(src.a, "aria-label"); !strings.Contains(said, "OCIRepository") || !strings.Contains(said, "podinfo-release") {
		t.Errorf("the source is read aloud as %q", said)
	}
	if got := strings.ToLower(wordsOf(g.sheet)); !strings.Contains(got, "nothing is applied yet") {
		t.Errorf("the graph does not say that nothing is applied yet: %q", got)
	}
	if got := strings.ToLower(wordsOf(levelAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), graphTab(podinfoPage)).sheet)); strings.Contains(got, "nothing is applied") {
		t.Error("the graph of an app with objects says that nothing is applied")
	}
}

// TestThePackageThatAnotherWaitsFor has a box without a state, and its details
// lead to its page.
func TestThePackageThatAnotherWaitsFor(t *testing.T) {
	waits := newSite(t, packageWith(t, func(spec map[string]any) {
		spec["dependsOn"] = []any{map[string]any{"name": "podinfo-base"}}
	}), apitest.AllowAll)
	g := levelAt(t, waits, graphTab(packagePage))
	n := 0
	for _, b := range g.boxes() {
		if !strings.Contains(attr(b.a, "aria-label"), "podinfo-base") {
			continue
		}
		n++
		side := findByID(parsed(t, waits.get(t, attr(b.a, "href")).body), "details")
		if firstNode(side, func(e *html.Node) bool { return e.Data == "a" && attr(e, "href") == "/packages/pkg/podinfo-base" }) == nil {
			t.Errorf("the details of the package it depends on do not lead to its page: %s", wordsOf(side))
		}
		if hasAttr(b.a, "data-state") || firstNode(b.a, isCircle) != nil {
			t.Errorf("the package it depends on has the state %q, which nobody read", b.state())
		}
	}
	if n != 1 {
		t.Errorf("%d boxes for the package it depends on, want one: %q", n, g.ids())
	}
}

// --- the drawing ---

// TestTheColumnsOfAGraphAreNamed: each column has its title, in its own
// drawing, which stays when the boxes scroll.
func TestTheColumnsOfAGraphAreNamed(t *testing.T) {
	s := newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	for page, root := range map[string]string{podinfoPage: "ModuleInstance", packagePage: "ModulePackage", cmPage: "ModuleInstance"} {
		g := levelAt(t, s, graphTab(page))
		heads := firstNode(g.sheet, func(n *html.Node) bool { return n.Data == "svg" && hasClass(n, "heads") })
		var got []string
		if heads != nil {
			for _, n := range descendants(heads, withClass("col-name")) {
				got = append(got, wordsOf(n))
			}
		}
		if len(got) != 5 || got[0] != root || got[1] != "Component" || got[4] != "Pod" || slices.Contains(got, "") {
			t.Errorf("%s: the columns are %q, want five from %s to Pod", page, got, root)
		}
		if heads != nil && !insideOf(heads, ".view") {
			t.Errorf("%s: the titles do not stand in the part that scrolls", page)
		}
	}
}

// TestTheWiresOfAGraph: a wire for each edge, made of horizontal and vertical
// parts from the edge of a box to the edge of another, and no arrowheads.
func TestTheWiresOfAGraph(t *testing.T) {
	elbow := regexp.MustCompile(`^M ?-?[\d.]+[ ,]-?[\d.]+( ?[HV] ?-?[\d.]+)+$`)
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	for _, page := range []string{podinfoPage, shopPage, packagePage} {
		g := levelAt(t, s, graphTab(page))
		drawn := g.ids()
		got := map[string]int{}
		for _, w := range descendants(g.sheet, withClass("wire")) {
			if d := attr(w, "d"); w.Data != "path" || !elbow.MatchString(d) {
				t.Errorf("%s: a wire is the <%s> %q, want M, H and V alone", page, w.Data, d)
			}
			got[attr(w, "data-from")+" > "+attr(w, "data-to")]++
		}
		for _, n := range descendants(g.sheet, func(*html.Node) bool { return true }) {
			if n.Data == "marker" || hasAttr(n, "marker-end") || hasAttr(n, "marker-start") {
				t.Errorf("%s: the graph has an arrowhead", page)
			}
		}
		for _, e := range apiDoc[v1.Graph](t, s, page+"/graph?components=fold").Edges {
			if slices.Contains(drawn, e.From) && slices.Contains(drawn, e.To) && got[e.From+" > "+e.To] != 1 {
				t.Errorf("%s: %d wires from %s to %s, want one", page, got[e.From+" > "+e.To], e.From, e.To)
			}
		}
	}
}

// TestTheKeyboardGoesDown: the boxes come in the order of a reader, from the
// top to the bottom, each component before what it holds and before the next.
func TestTheKeyboardGoesDown(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	p := graphTab(shopPage, "expand", shopComp("accounts"))
	g := levelAt(t, s, p)
	ids := g.ids()
	if len(ids) == 0 || ids[0] != shopRoot {
		t.Fatalf("the keyboard begins at %q, want the app", ids)
	}
	if got, want := attr(g.box(t, shopRoot).a, "tabindex"), "-1"; got == want {
		t.Error("the keyboard cannot reach the app")
	}
	doc := apiDoc[v1.Graph](t, s, shopPage+"/graph?components=fold&expand="+url.QueryEscape(shopComp("accounts")))
	y, parent := map[string]int{}, map[string]string{}
	for _, n := range doc.Nodes {
		y[n.ID] = n.Y
	}
	for _, e := range doc.Edges {
		if slices.Contains([]string{"owns", "controls"}, e.Kind) {
			parent[e.To] = e.From
		}
	}
	at, last := "", -1
	checked := 0
	for _, id := range ids[1:] {
		if up := parent[id]; up != "" {
			for parent[up] != "" {
				up = parent[up]
			}
			if up != at {
				t.Errorf("%s comes after %s, and %s holds it", id, at, up)
			}
			if slices.Index(ids, parent[id]) > slices.Index(ids, id) {
				t.Errorf("%s comes before %s, which made it", id, parent[id])
			}
			checked++
			continue
		}
		if y[id] < last {
			t.Errorf("%s comes after %s and stands above it", id, at)
		}
		at, last = id, y[id]
	}
	if checked < 10 {
		t.Errorf("only %d boxes hang on a component, so the test checks little", checked)
	}
}

// TestTheGraphHasItsTools: each button has a name, and the key says what the
// two borders mean.
func TestTheGraphHasItsTools(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, by := range map[string]string{podinfoPage: "opm-controller", cliPage: "opm-cli", packagePage: "opm-controller"} {
		g := levelAt(t, s, graphTab(page))
		var zooms []string
		names := map[string]bool{}
		for _, b := range descendants(g.sheet, func(n *html.Node) bool { return hasAttr(n, "data-zoom") || hasAttr(n, "data-graph-full") }) {
			if hasAttr(b, "data-zoom") {
				zooms = append(zooms, attr(b, "data-zoom"))
			}
			name := firstOf(attr(b, "aria-label"), wordsOf(b))
			if b.Data != "button" || name == "" || names[name] {
				t.Errorf("%s: <%s data-zoom=%q> has the name %q, want a button with a name of its own", page, b.Data, attr(b, "data-zoom"), name)
			}
			names[name] = true
		}
		slices.Sort(zooms)
		if !slices.Equal(zooms, []string{"fit", "in", "one", "out"}) || g.has("data-graph-full") == nil {
			t.Errorf("%s: the buttons are %q, want smaller, 100 %%, larger, fit and the full screen", page, zooms)
		}
		if one := firstNode(g.sheet, func(n *html.Node) bool { return attr(n, "data-zoom") == "one" }); !strings.Contains(wordsOf(one), "100") {
			t.Errorf("%s: the button for 100 %% says %q", page, wordsOf(one))
		}
		var lines []string
		for _, li := range descendants(firstNode(g.sheet, withClass("key")), isTag("li")) {
			lines = append(lines, wordsOf(li))
		}
		if want := []string{"Applied by " + by, "Made by the cluster"}; !slices.Equal(lines, want) {
			t.Errorf("%s: the key says %q, want %q", page, lines, want)
		}
	}
}

// --- a large app ---

// TestTheGraphOfALargeApp: the number of boxes, the broken component open at
// the top, and each other one a line with what it holds beside it.
func TestTheGraphOfALargeApp(t *testing.T) {
	g := levelAt(t, newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll), graphTab(shopPage))
	if got := g.shows(); got != "Shows 43 of 418 boxes" {
		t.Errorf("above the graph stands %q, want %q", got, "Shows 43 of 418 boxes")
	}
	comps := g.components()
	if len(comps) != 28 || comps[0] != shopComp("payments") {
		t.Fatalf("the components are %q, want 28 with payments at the top", comps)
	}
	if got := g.open(); !slices.Equal(got, []string{shopComp("payments")}) {
		t.Errorf("open are %q, want payments alone", got)
	}
	checkBox(t, g, shopComp("payments"), "error", "payments", "", "Component", "payments", "Degraded")
	checkBox(t, g, shopPod, "error", "9wzrt", "CrashLoopBackOff", "Pod", "commerce-payments-7d9f8b6c5-9wzrt", "Degraded")
	checkBox(t, g, shopComp("accounts"), "done", "accounts", "", "Component", "accounts", "Healthy", "6 objects", "3 Pods")
	checkSums(t, g, shopComp("accounts"), "6 objects", "3 Pods")
	checkSums(t, g, shopComp("mail-templates"), "", "")
	checkSums(t, g, shopComp("payments"), "", "")
	for _, id := range g.ids() {
		if b := g.box(t, id); strings.HasPrefix(id, "comp:") || strings.HasPrefix(id, "grp:configuration/") {
			if want := id == shopComp("payments"); attr(b.a, "aria-expanded") != map[bool]string{true: "true", false: "false"}[want] {
				t.Errorf("%s has aria-expanded=%q", id, attr(b.a, "aria-expanded"))
			}
		} else if hasAttr(b.a, "aria-expanded") && !strings.HasPrefix(id, "grp:pods/") {
			t.Errorf("%s says that it opens something", id)
		}
	}
}

// checkSums: the two boxes beside a folded component say the same as its
// name, so the keyboard passes them. Without objects there is to be none.
func checkSums(t *testing.T, g levelGraph, id, objects, pods string) {
	t.Helper()
	for what, want := range map[string]string{"objects": objects, "pods": pods} {
		var found []*html.Node
		for _, n := range descendants(g.sheet, func(n *html.Node) bool { return n.Data == "a" && attr(n, "data-sum") == what }) {
			if attr(n, "data-sum-of") == id {
				found = append(found, n)
			}
		}
		if want == "" {
			if len(found) > 0 {
				t.Errorf("%s has a box for its %s beside it", id, what)
			}
			continue
		}
		if len(found) != 1 || !strings.Contains(wordsOf(found[0]), want) {
			t.Errorf("%s has %d boxes for its %s, want one that says %q", id, len(found), what, want)
			continue
		}
		if attr(found[0], "tabindex") != "-1" || isBox(found[0]) {
			t.Errorf("the box %q of %s is in the order of the keyboard, or is counted", want, id)
		}
	}
}

// follow goes where the box of a line leads.
func (g levelGraph) follow(t *testing.T, s *site, id string) (levelGraph, url.Values) {
	t.Helper()
	a := g.box(t, id).a
	q := query(t, a)
	checkAddress(t, attr(a, "href"))
	return levelAt(t, s, attr(a, "href")), q
}

// checkAddress: a link stays on the tab, and never holds what only a live
// refresh says.
func checkAddress(t *testing.T, href string) {
	t.Helper()
	q := mustQuery(t, href)
	if q.Get("tab") != "graph" || q.Has("first") || q.Has("folds") {
		t.Errorf("a link of the graph leads to %s, want the tab Graph without first and folds", href)
	}
}

// TestALineOpensWhereItStands: a press on a folded line opens it, and a second
// one another; both are open, the address names both, and no line moved.
func TestALineOpensWhereItStands(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	first := levelAt(t, s, graphTab(shopPage))
	pay, acc, cat := shopComp("payments"), shopComp("accounts"), shopComp("catalog")
	one, _ := first.follow(t, s, acc)
	two, q := one.follow(t, s, cat)
	if got := two.open(); !slices.Equal(got, []string{acc, cat, pay}) {
		t.Errorf("open are %q, want payments and the two that were pressed", got)
	}
	if !slices.Contains(q["expand"], acc) || !slices.Contains(q["expand"], cat) {
		t.Errorf("the address has expand=%q, want both", q["expand"])
	}
	if got, want := two.components(), first.components(); !slices.Equal(got, want) {
		t.Errorf("the lines stand as %q, want the order of before, %q", got, want)
	}
	// Pressed again, it folds, and the others stay.
	folded, q := two.follow(t, s, acc)
	if got := folded.open(); !slices.Equal(got, []string{cat, pay}) || slices.Contains(q["expand"], acc) {
		t.Errorf("open are %q with expand=%q, want accounts folded and the others open", got, q["expand"])
	}
	// The two boxes beside a folded line open it too.
	for _, sum := range descendants(first.sheet, func(n *html.Node) bool { return n.Data == "a" && attr(n, "data-sum-of") == acc }) {
		if got := levelAt(t, s, attr(sum, "href")).open(); !slices.Equal(got, []string{acc, pay}) {
			t.Errorf("the box %q opens %q, want accounts beside payments", wordsOf(sum), got)
		}
	}
}

// TestABrokenComponentFolds: what is open because it is broken folds too, and
// the address says so; a press opens it again.
func TestABrokenComponentFolds(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	pay := shopComp("payments")
	folded, q := levelAt(t, s, graphTab(shopPage)).follow(t, s, pay)
	if !slices.Equal(q["close"], []string{pay}) || slices.Contains(q["expand"], pay) {
		t.Errorf("the address has close=%q and expand=%q, want payments in close", q["close"], q["expand"])
	}
	if got := folded.open(); len(got) != 0 {
		t.Errorf("open are %q, want none", got)
	}
	checkBox(t, folded, pay, "error", "payments", "", "Degraded")
	checkSums(t, folded, pay, "6 objects", "3 Pods")
	open, q := folded.follow(t, s, pay)
	if got := open.open(); !slices.Equal(got, []string{pay}) || slices.Contains(q["close"], pay) {
		t.Errorf("pressed again, open are %q with close=%q", got, q["close"])
	}
}

// TestOpenAllAndFoldAll: two links for the whole graph.
func TestOpenAllAndFoldAll(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	g := levelAt(t, s, graphTab(shopPage, "expand", shopComp("accounts"), "close", shopComp("payments")))
	openAll, foldAll := g.has("data-open-all"), g.has("data-fold-all")
	if openAll == nil || foldAll == nil || wordsOf(openAll) != "Open all" || wordsOf(foldAll) != "Fold all" {
		t.Fatalf("the links read %q and %q, want %q and %q", wordsOf(openAll), wordsOf(foldAll), "Open all", "Fold all")
	}
	if q := query(t, openAll); !slices.Equal(q["expand"], []string{"all"}) || q.Has("close") {
		t.Errorf("%q leads to %s", wordsOf(openAll), attr(openAll, "href"))
	}
	if q := query(t, foldAll); !slices.Equal(q["close"], []string{"all"}) || q.Has("expand") {
		t.Errorf("%q leads to %s", wordsOf(foldAll), attr(foldAll, "href"))
	}
	all := levelAt(t, s, attr(openAll, "href"))
	if got := all.shows(); got != "418 boxes" || len(all.components()) != 61 {
		t.Errorf("with all open stands %q above %d components, want 418 boxes and 61 components", got, len(all.components()))
	}
	// One of them folds, and the others stay open.
	less, _ := all.follow(t, s, shopComp("accounts"))
	if got, want := len(less.open()), len(all.open())-1; got != want || slices.Contains(less.open(), shopComp("accounts")) {
		t.Errorf("%d are open after one was folded, want %d", got, want)
	}
	none := levelAt(t, s, attr(foldAll, "href"))
	if got := none.open(); len(got) != 0 {
		t.Errorf("with all folded, open are %q", got)
	}
	// And one of them opens.
	if more, _ := none.follow(t, s, shopComp("accounts")); !slices.Equal(more.open(), []string{shopComp("accounts")}) {
		t.Errorf("open are %q after one was opened, want it alone", more.open())
	}
}

// TestAFamilyOpensWithAFrame: the box of a family says what it stands for,
// and opens into a frame around its components.
func TestAFamilyOpensWithAFrame(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	g := levelAt(t, s, graphTab(cmPage))
	if b := g.box(t, cmRBAC); attr(b.a, "aria-expanded") != "false" || !strings.Contains(wordsOf(b.a), "RBAC") || !strings.Contains(attr(b.a, "aria-label"), "13 components") {
		t.Errorf("the family reads %q, %q with aria-expanded=%q", wordsOf(b.a), attr(b.a, "aria-label"), attr(b.a, "aria-expanded"))
	}
	frames := func(g levelGraph) []string {
		found := descendants(g.sheet, func(n *html.Node) bool { return n.Data == "rect" && hasClass(n, "frame") })
		out := make([]string, 0, len(found))
		for _, r := range found {
			out = append(out, attr(r, "data-frame-for"))
		}
		return out
	}
	if got := frames(g); len(got) != 0 {
		t.Errorf("a closed family has a frame: %q", got)
	}
	open, _ := g.follow(t, s, cmRBAC)
	if got := frames(open); !slices.Equal(got, []string{cmRBAC}) || attr(open.box(t, cmRBAC).a, "aria-expanded") != "true" {
		t.Errorf("the frames are %q with aria-expanded=%q, want one for the family", got, attr(open.box(t, cmRBAC).a, "aria-expanded"))
	}
	for _, id := range membersOfRBAC(t, s) {
		if b := open.box(t, id); attr(b.a, "aria-expanded") != "false" {
			t.Errorf("%s has aria-expanded=%q in its family, want it folded", id, attr(b.a, "aria-expanded"))
		}
	}
	if again, _ := open.follow(t, s, cmRBAC); len(frames(again)) != 0 {
		t.Error("a press on the open family leaves it open")
	}
}

// TestManyPodsFoldAtTheirParent: 14 Pods are one box, which opens, and the
// box of their parent folds them.
func TestManyPodsFoldAtTheirParent(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	isPod := func(id string) bool { return strings.HasPrefix(id, "obj:_/Pod/commerce/commerce-storefront-") }
	g := levelAt(t, s, graphTab(shopPage, "expand", shopComp("storefront")))
	i := slices.IndexFunc(g.ids(), func(id string) bool { return strings.HasPrefix(id, "grp:pods/") })
	if i < 0 || slices.ContainsFunc(g.ids(), isPod) {
		t.Fatalf("the 14 Pods are not one box: %q", g.ids())
	}
	group := g.ids()[i]
	if b := g.box(t, group); !strings.Contains(wordsOf(b.a), "14 Pods") || attr(b.a, "aria-expanded") != "false" || attr(b.a, "data-made") != "cluster" {
		t.Errorf("the box of the Pods reads %q, aria-expanded=%q, data-made=%q", wordsOf(b.a), attr(b.a, "aria-expanded"), attr(b.a, "data-made"))
	}
	open, q := g.follow(t, s, group)
	if n := len(slices.DeleteFunc(open.ids(), func(id string) bool { return !isPod(id) })); n != 14 || !slices.Contains(q["expand"], group) {
		t.Errorf("%d Pods are drawn with expand=%q, want 14", n, q["expand"])
	}
	folds := open.has("data-fold-pods")
	if folds == nil || folds.Data != "a" || wordsOf(folds)+namesOf(folds) == "" {
		t.Fatal("the open Pods have no link with a name that folds them")
	}
	checkAddress(t, attr(folds, "href"))
	again := levelAt(t, s, attr(folds, "href"))
	if slices.ContainsFunc(again.ids(), isPod) || !slices.Contains(again.ids(), group) || !slices.Contains(again.open(), shopComp("storefront")) {
		t.Errorf("after that the boxes are %q, want the Pods as one box in the open component", again.ids())
	}
}

// --- the graph and the tree ---

// TestTheTreeOfALargeApp: the objects of the broken component stand in the
// tree, and each other component is one line.
func TestTheTreeOfALargeApp(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	o := overviewAt(t, s, shopPage)
	ids := o.lineIDs()
	if !slices.Contains(ids, shopPod) || !slices.Contains(ids, shopDown) {
		t.Errorf("the tree lacks the objects of the broken component: %q", ids)
	}
	for _, id := range ids {
		if strings.HasPrefix(id, "obj:") && !strings.Contains(id, "payments") {
			t.Errorf("the tree shows %s of a component that is folded", id)
		}
	}
	if first := slices.IndexFunc(ids, func(id string) bool { return strings.HasPrefix(id, "comp:") }); first < 0 || ids[first] != shopComp("payments") {
		t.Errorf("the first component of the tree is not the broken one: %q", ids)
	}
}

// TestALineOfTheTreeOpens: a component that is folded is a line with its
// counts, and a press on it opens it beside the one that is open.
func TestALineOfTheTreeOpens(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	o := overviewAt(t, s, shopPage)
	l := o.line(t, shopComp("accounts"))
	words := l.words()
	if !strings.Contains(words, "6 objects") || !strings.Contains(words, "3 Pods") {
		t.Errorf("the folded line reads %q, want its counts", words)
	}
	for id, want := range map[string]string{shopComp("accounts"): "false", shopComp("payments"): "true"} {
		if a := o.line(t, id).first(func(n *html.Node) bool { return hasAttr(n, "aria-expanded") }); attr2(a, "aria-expanded") != want {
			t.Errorf("the line of %s has aria-expanded=%q, want %q", id, attr2(a, "aria-expanded"), want)
		}
	}
	a := l.first(func(n *html.Node) bool { return n.Data == "a" && hasAttr(n, "aria-expanded") })
	if a == nil {
		t.Fatal("the folded line has no link that opens it")
	}
	if q := query(t, a); q.Has("first") || q.Has("folds") {
		t.Errorf("the line leads to %s", attr(a, "href"))
	}
	open := overviewAt(t, s, attr(a, "href"))
	if got := open.lineIDs(); !slices.Contains(got, "obj:apps/Deployment/commerce/commerce-accounts") || !slices.Contains(got, shopPod) {
		t.Errorf("after the press the tree has %q, want the objects of both", got)
	}
}

// attr2 is attr of a node that may be missing.
func attr2(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	return attr(n, key)
}

// TestWhatIsOpenIsOpenInBoth: the graph and the tree open and fold the same.
func TestWhatIsOpenIsOpenInBoth(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	g, _ := levelAt(t, s, graphTab(shopPage, "close", shopComp("payments"))).follow(t, s, shopComp("accounts"))
	tab := linkSaying(firstNode(g.main, withClass("tabs")), "Overview")
	if tab == nil {
		t.Fatal("the page has no tab Overview")
	}
	o := overviewAt(t, s, attr(tab, "href"))
	ids := o.lineIDs()
	if !slices.Contains(ids, "obj:apps/Deployment/commerce/commerce-accounts") || slices.Contains(ids, shopDown) {
		t.Errorf("the tree at %s has %q, want the objects of accounts and not those of payments", attr(tab, "href"), ids)
	}
	back := linkSaying(firstNode(o.main, withClass("tabs")), "Graph")
	if got := levelAt(t, s, attr2(back, "href")).open(); !slices.Equal(got, []string{shopComp("accounts")}) {
		t.Errorf("back in the graph, open are %q, want accounts alone", got)
	}
}

// --- a live update ---

// TestARefreshAsksForWhatIsOnTheScreen: after a rollout that heals the broken
// component and breaks another, the refreshed page has the same order and the
// same open, and only the circles are new.
func TestARefreshAsksForWhatIsOnTheScreen(t *testing.T) {
	before := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	after := newSite(t, apitest.F1WithCommerce(t, true), apitest.AllowAll)
	pay, acc, cat := shopComp("payments"), shopComp("accounts"), shopComp("catalog")
	p := graphTab(shopPage, "expand", cat, "node", shopRoot)
	g := levelAt(t, before, p)
	kept := g.kept(t)
	// The Pods that are in sight are named too: a rollout that makes one more
	// would else fold them into one box while somebody looks.
	if got := openLines(kept); !slices.Equal(got, []string{cat, pay}) || !slices.Contains(kept["expand"], "grp:pods/obj/apps/ReplicaSet/commerce/commerce-payments-7d9f8b6c5") {
		t.Errorf("data-keep has expand=%q, want what is open, catalog and payments and their Pods", kept["expand"])
	}
	if got := slices.DeleteFunc(slices.Clone(kept["first"]), func(id string) bool { return !strings.HasPrefix(id, "comp:") }); !slices.Equal(got, g.components()) {
		t.Errorf("data-keep has first=%q, want the components in their order, %q", got, g.components())
	}
	if kept.Get("folds") != "1" {
		t.Errorf("data-keep has folds=%q, want 1", kept.Get("folds"))
	}
	r := levelAt(t, after, refreshed(t, p, kept))
	if got, want := r.components(), g.components(); !slices.Equal(got, want) {
		t.Errorf("the refreshed lines are %q, want the order of before", got)
	}
	if got := r.open(); !slices.Equal(got, []string{cat, pay}) {
		t.Errorf("after the refresh, open are %q, want catalog and payments", got)
	}
	if a, b := r.box(t, pay).state(), r.box(t, acc).state(); a != "done" || b != "error" {
		t.Errorf("payments is %q and accounts %q, want done and error", a, b)
	}
	if r.side == nil {
		t.Error("the refresh closed the details")
	}
	if got := r.kept(t); !slices.Equal(got["first"], kept["first"]) || got.Get("folds") != "1" {
		t.Errorf("the refreshed page forgets its order: %q", got)
	}
	for _, a := range descendants(r.main, isTag("a")) {
		if q := query(t, a); q.Has("first") || q.Has("folds") {
			t.Errorf("a link of the refreshed page holds what only a refresh says: %s", attr(a, "href"))
			break
		}
	}
}

// TestLoadedAgainTheOrderIsNew: what is broken now stands first and is open.
func TestLoadedAgainTheOrderIsNew(t *testing.T) {
	after := newSite(t, apitest.F1WithCommerce(t, true), apitest.AllowAll)
	acc, cat := shopComp("accounts"), shopComp("catalog")
	again := levelAt(t, after, graphTab(shopPage, "expand", cat, "node", shopRoot))
	if got := again.components(); len(got) == 0 || got[0] != acc {
		t.Errorf("loaded again the lines begin with %q, want accounts", got[:min(3, len(got))])
	}
	if got := again.open(); !slices.Equal(got, []string{acc, cat}) {
		t.Errorf("loaded again, open are %q, want accounts and catalog", got)
	}
}

// TestASmallAppGrows: an app that passes 40 boxes while its page is open stays
// open completely, and folds when the page is loaded again.
func TestASmallAppGrows(t *testing.T) {
	before, after := newSite(t, apitest.F1WithKiosk(t, false), apitest.AllowAll), newSite(t, apitest.F1WithKiosk(t, true), apitest.AllowAll)
	p := graphTab(kioskPage)
	g := levelAt(t, before, p)
	if got := g.shows(); got != "38 boxes" {
		t.Errorf("above the graph stands %q, want 38 boxes", got)
	}
	kept := g.kept(t)
	if kept.Get("folds") != "0" {
		t.Errorf("data-keep has folds=%q, want 0", kept.Get("folds"))
	}
	if got := levelAt(t, after, refreshed(t, p, kept)); got.shows() != "43 boxes" {
		t.Errorf("after the refresh stands %q, want all 43 boxes", got.shows())
	}
	if got := levelAt(t, after, p); !strings.HasPrefix(got.shows(), "Shows ") || len(got.open()) != 0 {
		t.Errorf("loaded again stands %q with %q open, want it folded", got.shows(), got.open())
	}
	// The other way: a large app that shrinks still folds.
	large := levelAt(t, after, p).kept(t)
	if got := levelAt(t, before, refreshed(t, p, large)); large.Get("folds") != "1" || len(got.open()) != 0 || !strings.HasPrefix(got.shows(), "Shows ") {
		t.Errorf("an app that shrinks shows %q with %q open, want it folded as before", got.shows(), got.open())
	}
}

// TestTheTreeKeepsItsLines: the tree carries the same for a refresh as the
// graph, and keeps its order and what is open.
func TestTheTreeKeepsItsLines(t *testing.T) {
	before := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	after := newSite(t, apitest.F1WithCommerce(t, true), apitest.AllowAll)
	comps := func(o overview) []string {
		return slices.DeleteFunc(o.lineIDs(), func(id string) bool { return !strings.HasPrefix(id, "comp:") })
	}
	o := overviewAt(t, before, shopPage)
	kept := keptBy(t, o.tree)
	if !slices.Equal(openLines(kept), []string{shopComp("payments")}) || kept.Get("folds") != "1" || len(kept["first"]) < 28 {
		t.Errorf("the tree keeps %q", kept)
	}
	r := overviewAt(t, after, refreshed(t, shopPage, kept))
	if got, want := comps(r), comps(o); !slices.Equal(got, want) {
		t.Errorf("the refreshed lines are %q, want %q", got, want)
	}
	if ids := r.lineIDs(); !slices.Contains(ids, shopDown) || slices.Contains(ids, "obj:apps/Deployment/commerce/commerce-accounts") {
		t.Errorf("the refreshed tree has %q, want the objects of payments and not those of accounts", ids)
	}
	if circle, _ := r.line(t, shopComp("accounts")).state(); circle != "error" {
		t.Errorf("accounts has the circle %q after it broke", circle)
	}
}

// TestTheGraphIsReadOnce: each part that follows live, the counts beside the
// tabs too, comes from one read of the graph.
func TestTheGraphIsReadOnce(t *testing.T) {
	api, reads := apitest.New(t, apitest.F1(t), apitest.AllowAll), 0
	s := mount(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/graph") {
			reads++
		}
		api.ServeHTTP(w, r)
	}))
	g := levelAt(t, s, graphTab(podinfoPage, "node", nodePod))
	for id, want := range map[string]string{"count-events": "18"} {
		if got := wordsOf(findByID(g.main, id)); got != want {
			t.Errorf("#%s beside the tab says %q, want %s", id, got, want)
		}
	}
	if reads != 1 {
		t.Errorf("the page read the graph %d times, want once", reads)
	}
	if g.side == nil {
		t.Fatal("the details are not open")
	}
	for name, n := range map[string]*html.Node{"the graph": g.sheet, "the details": g.side, "the head": findByID(g.main, "owner-head")} {
		if n == nil || !follows(n, "instance:default/podinfo") {
			t.Errorf("%s does not follow the app", name)
		}
	}
}

// --- the details ---

// TestABoxOpensItsDetails: a press on a box that is no line opens the details
// of its object at the right, on the same tab, and marks it.
func TestABoxOpensItsDetails(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	first := levelAt(t, s, graphTab(shopPage, "expand", shopComp("accounts")))
	for _, id := range []string{shopDown, shopPod, shopRoot} {
		g, q := first.follow(t, s, id)
		if g.side == nil || attr(g.side, "data-node") != id || q.Get("node") != id {
			t.Fatalf("a press on %s leads to %s, want its details", id, attr(first.box(t, id).a, "href"))
		}
		if got := g.open(); !slices.Equal(got, first.open()) {
			t.Errorf("open are %q beside the details, want %q", got, first.open())
		}
		var marked []string
		for _, b := range g.boxes() {
			if attr(b.a, "aria-current") == "true" {
				marked = append(marked, b.id)
			}
		}
		if !slices.Equal(marked, []string{id}) {
			t.Errorf("marked are %q, want %s", marked, id)
		}
		views, order, _ := viewsOf(t, g.side)
		if !slices.Equal(order, []string{"About", "Events", "YAML"}) {
			t.Errorf("the details of %s have the tabs %q", id, order)
			continue
		}
		for _, a := range views {
			checkAddress(t, attr(a, "href"))
		}
		yaml := levelAt(t, s, attr(views["YAML"], "href"))
		if yaml.side == nil || firstNode(yaml.side, isTag("pre")) == nil || attr(yaml.box(t, id).a, "aria-current") != "true" {
			t.Errorf("the tab YAML of %s shows no document beside its marked box", id)
		}
		done := findByID(g.side, "details-close")
		checkClose(t, g.side, shopPage)
		checkAddress(t, attr2(done, "href"))
	}
}

// TestFoldingClosesTheDetailsOfWhatItHides: details of a box that goes away go
// too, and those of any other stay.
func TestFoldingClosesTheDetailsOfWhatItHides(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	pay, acc := shopComp("payments"), shopComp("accounts")
	g := levelAt(t, s, graphTab(shopPage, "node", shopPod, "expand", acc))
	if g.side == nil {
		t.Fatal("the details of the Pod are not open")
	}
	if after, q := g.follow(t, s, pay); after.side != nil || q.Has("node") {
		t.Errorf("payments folds to node=%q, want the details of its Pod closed", q.Get("node"))
	}
	if after, _ := g.follow(t, s, acc); after.side == nil {
		t.Error("another line that folds closes the details")
	}
}

// TestTheDetailsLeadToTheGraph: the details of an object lead to its box, and
// to the component that it belongs to, from both tabs.
func TestTheDetailsLeadToTheGraph(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for name, side := range map[string]*html.Node{
		"the Overview": overviewAt(t, s, detailsPage(podinfoPage, nodePod, "")).side,
		"the Graph":    levelAt(t, s, graphTab(podinfoPage, "node", nodePod)).side,
	} {
		if side == nil {
			t.Fatalf("%s: the details are not open", name)
		}
		in := firstNode(side, func(n *html.Node) bool { return n.Data == "a" && hasAttr(n, "data-in-graph") })
		if wordsOf(in) != "Show in the graph" {
			t.Errorf("%s: the details have no link %q", name, "Show in the graph")
			continue
		}
		if q := query(t, in); q.Get("tab") != "graph" || q.Get("focus") != nodePod || q.Get("node") != nodePod {
			t.Errorf("%s: %q leads to %s", name, wordsOf(in), attr(in, "href"))
		}
		comp := firstNode(side, func(n *html.Node) bool { return n.Data == "a" && hasAttr(n, "data-component") })
		if comp == nil || !strings.Contains(wordsOf(comp), "podinfo") || query(t, comp).Get("node") != nodeComponent {
			t.Errorf("%s: the details do not lead to the component: %s", name, attr2(comp, "href"))
			continue
		}
		if got, want := query(t, comp).Get("tab"), map[string]string{"the Graph": "graph"}[name]; got != want {
			t.Errorf("%s: the component opens on the tab %q", name, got)
		}
	}
	// The component has no component of its own.
	if side := overviewAt(t, s, detailsPage(podinfoPage, nodeComponent, "")).side; side == nil || firstNode(side, func(n *html.Node) bool { return hasAttr(n, "data-component") }) != nil {
		t.Error("the details of the component lead to its component")
	}
}

// --- what one box belongs to ---

// full are the boxes that are not faint.
func (g levelGraph) full() []string {
	out := []string{}
	for _, b := range g.boxes() {
		if !hasClass(b.a, "faint") {
			out = append(out, b.id)
		}
	}
	slices.Sort(out)
	return out
}

// TestWhatABoxBelongsTo: with focus, the box and all that is above and below it
// stand out, until "Show everything".
func TestWhatABoxBelongsTo(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	everything := levelAt(t, s, graphTab(podinfoPage)).ids()
	slices.Sort(everything)
	for id, want := range map[string][]string{
		nodePod:       {nodePodinfo, nodeComponent, nodeDeployment, nodeReplicaSet, nodePod},
		nodeService:   {nodePodinfo, nodeComponent, nodeService},
		nodeComponent: everything,
		nodePodinfo:   everything,
	} {
		g := levelAt(t, s, graphTab(podinfoPage, "focus", id, "node", id))
		want = slices.Sorted(slices.Values(want))
		if got := g.full(); !slices.Equal(got, want) {
			t.Errorf("focus on %s leaves %q in full, want %q", id, got, want)
		}
		all := g.has("data-show-all")
		if all == nil || wordsOf(all) != "Show everything" {
			t.Errorf("focus on %s has no link %q", id, "Show everything")
			continue
		}
		checkAddress(t, attr(all, "href"))
		if q := query(t, all); q.Has("focus") || q.Get("node") != id {
			t.Errorf("%q leads to %s, want node and no focus", wordsOf(all), attr(all, "href"))
		}
		after := levelAt(t, s, attr(all, "href"))
		if !slices.Equal(after.full(), everything) || after.side == nil || after.has("data-show-all") != nil {
			t.Errorf("after %q the boxes in full are %q, and the details are open: %t", wordsOf(all), after.full(), after.side != nil)
		}
	}
	// A box that is not there makes nothing faint.
	if got := levelAt(t, s, graphTab(podinfoPage, "focus", "obj:_/Pod/default/gone")).full(); !slices.Equal(got, everything) {
		t.Errorf("focus on what is gone leaves %q in full", got)
	}
}

// TestFocusOpensTheWay: a Pod of a component that is folded is drawn, also
// when the address folds its component.
func TestFocusOpensTheWay(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	acc := shopComp("accounts")
	const pod = "obj:_/Pod/commerce/commerce-accounts-84c6f7d5b-x2kqp"
	for name, p := range map[string]string{"folded": graphTab(shopPage, "focus", pod), "folded by name": graphTab(shopPage, "focus", pod, "close", acc)} {
		g := levelAt(t, s, p)
		if !slices.Contains(g.ids(), pod) || !slices.Contains(g.open(), acc) {
			t.Errorf("%s: open are %q, want accounts with the Pod", name, g.open())
			continue
		}
		if got := g.full(); !slices.Contains(got, pod) || slices.Contains(got, shopPod) || slices.Contains(got, shopComp("search")) {
			t.Errorf("%s: in full are %q", name, got)
		}
	}
}

// boxOf is the id of the box of an object, where a colon of a name is written
// as %3A.
func boxOf(r *v1.ObjectRef) string {
	return "obj:" + cmp.Or(r.Group, "_") + "/" + r.Kind + "/" + cmp.Or(r.Namespace, "_") + "/" + strings.ReplaceAll(r.Name, ":", "%3A")
}

// TestEveryObjectLeadsToItsBox: "Show in the graph" in the details of each
// object leads to the graph with its box in full, also where its component or
// family is folded.
func TestEveryObjectLeadsToItsBox(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	count := 0
	comps := apiDoc[v1.Instance](t, s, cmPage).Components
	for i := range comps {
		for j := range comps[i].Objects {
			count++
			id := boxOf(&comps[i].Objects[j].Ref)
			in := linkSaying(overviewAt(t, s, detailsPage(cmPage, id, "")).side, "Show in the graph")
			if in == nil {
				t.Errorf("the details of %s have no link to the graph", id)
				continue
			}
			if g := levelAt(t, s, attr(in, "href")); query(t, in).Get("focus") != id || !slices.Contains(g.full(), id) {
				t.Errorf("%s does not lead to the box of %s in full", attr(in, "href"), id)
			}
		}
	}
	if count < 42 {
		t.Errorf("%d objects, want each object of the inventory", count)
	}
}

// --- what a graph never does ---

// TestEveryGraphIsSound: the page is accessible, holds no code and no id
// twice, and writes cluster text as text.
func TestEveryGraphIsSound(t *testing.T) {
	fine, hostileSite := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll), newSite(t, hostileF1(t), apitest.AllowAll)
	for _, p := range []string{graphTab(podinfoPage), graphTab(podinfoPage, "focus", nodePod, "node", nodePod), graphTab(packagePage), graphTab(providerPage),
		graphTab(shopPage), graphTab(shopPage, "expand", "all"), graphTab(cmPage, "expand", cmRBAC)} {
		g := levelAt(t, fine, p)
		checkAccessible(t, p, g.body)
		checkNoInlineCode(t, p, g.body)
		seen := map[string]bool{}
		for _, n := range descendants(parsed(t, g.body), func(n *html.Node) bool { return attr(n, "id") != "" }) {
			if seen[attr(n, "id")] {
				t.Errorf("%s repeats the id %q", p, attr(n, "id"))
			}
			seen[attr(n, "id")] = true
		}
		for _, a := range descendants(g.sheet, isTag("a")) {
			if !strings.HasPrefix(attr(a, "href"), strings.SplitN(p, "?", 2)[0]+"?") {
				t.Errorf("%s: %q is a link to %q, want the page itself, also without script", p, namesOf(a)+wordsOf(a), attr(a, "href"))
			}
		}
		if strings.HasPrefix(p, shopPage) {
			continue
		}
		if h := levelAt(t, hostileSite, p); strings.Contains(h.body, "<script>alert") || strings.Contains(h.body, "<img src=x") {
			t.Errorf("%s writes cluster text as markup", p)
		}
	}
}

// TestAHostileNameIsText: a name with markup stands in a box as text.
func TestAHostileNameIsText(t *testing.T) {
	const bad = `<img src=x onerror=alert(1)>`
	api := rewriting(t, apitest.New(t, apitest.F1(t), apitest.AllowAll), func(_ string, doc map[string]any) {
		nodes, _ := doc["nodes"].([]any)
		for _, n := range nodes {
			if n := n.(map[string]any); n["id"] == nodeComponent {
				n["label"] = bad
			}
		}
	})
	g := levelAt(t, mount(t, api), graphTab(podinfoPage))
	if b := g.box(t, nodeComponent); !strings.Contains(attr(b.a, "aria-label"), bad) {
		t.Errorf("the box is read aloud as %q, want the whole name", attr(b.a, "aria-label"))
	}
	if strings.Contains(g.body, "<img src=x") {
		t.Error("a name of the cluster is markup on the page")
	}
}

// TestAGraphThatCannotBeShown: no part of a graph stands where the app may not
// be read or is not there; a graph that cannot be read says so.
func TestAGraphThatCannotBeShown(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	denied := newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances"))
	for name, tc := range map[string]struct {
		res    result
		status int
		says   string
	}{
		"signed out": {s.get(t, graphTab(podinfoPage), anonymous), http.StatusUnauthorized, "You are not signed in"},
		"no such":    {s.get(t, graphTab("/instances/default/nope")), http.StatusNotFound, "Not found."},
		"locked":     {denied.get(t, graphTab(podinfoPage)), http.StatusOK, "you may not read this"},
	} {
		if tc.res.status != tc.status || !strings.Contains(tc.res.body, tc.says) {
			t.Errorf("%s = %d, want %d and %q", name, tc.res.status, tc.status, tc.says)
		}
		doc := parsed(t, tc.res.body)
		if findByID(doc, "graph") != nil || firstNode(doc, isBox) != nil || firstNode(doc, withClass("shell")) == nil && tc.status != http.StatusUnauthorized {
			t.Errorf("%s: parts of a graph stand there, or the page is not in the new frame", name)
		}
	}

	api := apitest.New(t, apitest.F1(t), apitest.AllowAll)
	broken := mount(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/graph") {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(failedCluster))
			return
		}
		api.ServeHTTP(w, r)
	}))
	res := broken.get(t, graphTab(podinfoPage))
	main := findByID(parsed(t, res.body), "main")
	if res.status != http.StatusOK || findByID(main, "owner-head") == nil || !strings.Contains(wordsOf(main), "upstream_unavailable") {
		t.Errorf("a graph that cannot be read = %d: %s", res.status, wordsOf(main))
	}
}

// TestTheGraphInsideTheCluster: the portal in the cluster shows no text of the
// controller beside its graph either.
func TestTheGraphInsideTheCluster(t *testing.T) {
	const apiBase = "/api/v1alpha1/clusters/default"
	local, in := newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), newInClusterSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	checked := 0
	for _, page := range []string{packagePage, refusedPage, podinfoPage} {
		g := levelAt(t, in, graphTab(page, "node", attr(levelAt(t, in, graphTab(page)).boxes()[0].a, "data-node")))
		for _, text := range controllerTexts(t, local.get(t, apiBase+page).body) {
			checked++
			if strings.Contains(wordsOf(g.main)+namesOf(g.main), text) {
				t.Errorf("%s shows the text of the controller %q", page, text)
			}
		}
	}
	if checked == 0 {
		t.Error("the local read API serves no text of the controller, so the test checks nothing")
	}
}

// TestAComponentThatIsNotReadWhole: with an object that is locked, neither its
// box nor the one that sums up its objects promises that it is well, and it
// stands before those that are.
func TestAComponentThatIsNotReadWhole(t *testing.T) {
	g := levelAt(t, newSite(t, apitest.F1WithCommerce(t, false), apitest.DenyResources("statefulsets")), graphTab(shopPage))
	locked := shopComp("orders-db")
	if got := g.box(t, locked).state(); got != "unknown" {
		t.Errorf("the component has the circle %q, want the dashed one", got)
	}
	sum := firstNode(g.sheet, func(n *html.Node) bool { return attr(n, "data-sum") == "objects" && attr(n, "data-sum-of") == locked })
	if got := attr(sum, "data-state"); got != "unknown" {
		t.Errorf("the box of its objects has the circle %q, want the dashed one", got)
	}
	if order := g.components(); slices.Index(order, locked) > slices.Index(order, shopComp("accounts")) {
		t.Errorf("the lines are %q, want %s before what is well", order, locked)
	}
}

// TestPodsThatMayNotBeReadAreNamed: an app whose Pods the reader may not read
// does not look like one without Pods: what holds them says so, folded and
// open, in the graph and in the tree.
func TestPodsThatMayNotBeReadAreNamed(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.DenyResources("pods"))
	cart, acc := shopComp("cart"), shopComp("accounts")
	deploy := "obj:apps/Deployment/commerce/commerce-cart"
	g := levelAt(t, s, graphTab(shopPage, "expand", cart))
	for _, id := range []string{cart, acc, deploy} {
		if got := attr(g.box(t, id).a, "aria-label"); !strings.Contains(got, podsNotRead) {
			t.Errorf("%s is read aloud as %q, want it to hold %q", id, got, podsNotRead)
		}
	}
	for _, id := range []string{acc, deploy} {
		checkSums(t, g, id, map[bool]string{true: "6 objects"}[id == acc], "Pods")
		sum := firstNode(g.sheet, func(n *html.Node) bool { return attr(n, "data-sum") == "pods" && attr(n, "data-sum-of") == id })
		if sum == nil || firstNode(sum, isCircle) != nil || !strings.Contains(wordsOf(sum), lockedWord) {
			t.Errorf("the box for the Pods of %s has a circle or no %q", id, lockedWord)
		}
	}
	o := overviewAt(t, s, shopPage+"?expand="+url.QueryEscape(cart))
	for _, id := range []string{acc, deploy} {
		if got := wordsOf(o.line(t, id).li); !strings.Contains(got, podsNotRead) {
			t.Errorf("the line of %s says %q, want it to hold %q", id, got, podsNotRead)
		}
	}
	// Who may read Pods is told nothing of the kind.
	if g := levelAt(t, newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll), graphTab(shopPage)); strings.Contains(attr(g.box(t, acc).a, "aria-label"), podsNotRead) {
		t.Errorf("%s says %q to a reader who may read them", acc, podsNotRead)
	}
}

// TestTheDetailsOfABoxThatIsLeftOut: above 600 boxes the graph leaves some out.
// Their details do not say that the object is gone.
func TestTheDetailsOfABoxThatIsLeftOut(t *testing.T) {
	s := newSite(t, apitest.F1WithHugeApp(t), apitest.AllowAll)
	pod := apitest.BoxOfHugeApp
	said := func(pairs ...string) string {
		g := levelAt(t, s, graphTab(shopPage, pairs...))
		if g.side == nil {
			t.Fatalf("no details open at %q", pairs)
		}
		return wordsOf(g.side)
	}
	const gone, out = "It is not there any more", "It is not among the boxes"
	if got := said("expand", "all", "node", pod); !strings.Contains(got, out) || strings.Contains(got, gone) {
		t.Errorf("with everything open the details of %s say %q, want that it is not among the boxes", pod, got)
	}
	if got := said("node", pod); strings.Contains(got, out) || strings.Contains(got, gone) {
		t.Errorf("folded, the details of %s say %q, want the Pod", pod, got)
	}
	for _, open := range []string{"", "all"} {
		if got := said("expand", open, "node", "obj:_/Pod/commerce/nobody"); !strings.Contains(got, gone) || strings.Contains(got, out) {
			t.Errorf("with expand=%q the details of an object that is not there say %q", open, got)
		}
	}
}

// without makes the graph answer without the box of the object.
func without(doc map[string]any, id string) {
	nodes, ok := doc["nodes"].([]any)
	if !ok {
		return
	}
	doc["nodes"] = slices.DeleteFunc(nodes, func(n any) bool { return n.(map[string]any)["id"] == id })
	edges, _ := doc["edges"].([]any)
	doc["edges"] = slices.DeleteFunc(edges, func(e any) bool {
		return e.(map[string]any)["from"] == id || e.(map[string]any)["to"] == id
	})
}

// TestTheDetailsOfAnOldRevision: a ReplicaSet at zero is there and has no box.
func TestTheDetailsOfAnOldRevision(t *testing.T) {
	api := rewriting(t, apitest.New(t, apitest.F1(t), apitest.AllowAll), func(_ string, doc map[string]any) {
		without(doc, nodeReplicaSet)
		eachMap(doc, func(m map[string]any) {
			if ref, ok := m["ref"].(map[string]any); ok && ref["kind"] == "ReplicaSet" {
				m["replicas"] = 0
			}
		})
	})
	_, side := detailsAt(t, mount(t, api), podinfoPage, nodeReplicaSet, "")
	if got := wordsOf(side); !strings.Contains(got, "It is an old revision") || strings.Contains(got, "not there any more") {
		t.Errorf("the details of a ReplicaSet at zero say %q", got)
	}
}

// TestAFoldedClaimIsShown: the way to a refused claim does not hang on its box,
// because the component that holds it can be folded.
func TestAFoldedClaimIsShown(t *testing.T) {
	api := rewriting(t, apitest.New(t, apitest.F1PackageHolder(t), apitest.AllowAll), func(_ string, doc map[string]any) { without(doc, refusedReg) })
	checkShows(t, overviewAt(t, mount(t, api), refusedPage).troubleBy(t, "claim"), "Show the claim", refusedReg)
}

// TestWhatIsLeftOutIsReadAloud: a dashed line says to a screen reader, as its
// circle says to the eye, that not all of it is known.
func TestWhatIsLeftOutIsReadAloud(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.DenyResources("statefulsets"))
	b := levelAt(t, s, graphTab(shopPage)).box(t, shopComp("orders-db"))
	if got := attr(b.a, "aria-label"); strings.HasSuffix(got, ", Healthy") {
		t.Errorf("the component with a locked object is read aloud as %q", got)
	}
}

// TestTheAddressHoldsNothingOfAnOpenPage: what an open page says of its lines
// on a live update is not in the address that the browser gets.
func TestTheAddressHoldsNothingOfAnOpenPage(t *testing.T) {
	s := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	p := graphTab(shopPage, "expand", shopComp("cart"))
	res := s.get(t, refreshed(t, p, url.Values{"first": {shopComp("search")}, "folds": {"1"}}), boostedFrom(p))
	pushed := res.header.Get("HX-Push-Url")
	got, err := url.Parse(pushed)
	if err != nil || got.Path == "" {
		t.Fatalf("HX-Push-Url = %q, want an address", pushed)
	}
	want, err := url.Parse(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != want.Path || got.Query().Encode() != want.Query().Encode() {
		t.Errorf("the browser gets the address %s, want %s", got, want)
	}
}
