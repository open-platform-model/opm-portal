package ui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the Installed page: its rows, the states in words and as
// circles, the groups, the filters and the count.

// --- what the tests build and read ---

// item is one app as the read API lists it.
type item struct {
	instance *v1.InstanceSummary
	pkg      *v1.PackageSummary
}

// applied is when the apps of the tests were applied, unless a test says so.
var applied = time.Date(2026, 10, 21, 15, 10, 0, 0, time.UTC)

// app is an instance with one object, a controller state and a health.
func app(ns, name, controller, health string, more ...func(*v1.InstanceSummary)) item {
	at := applied
	it := v1.InstanceSummary{
		Ref:    v1.ObjectRef{Group: "opmodel.dev", Kind: "ModuleInstance", Namespace: ns, Name: name},
		Module: v1.Module{Path: "opmodel.dev/modules/web_app@v1", Version: "v1.2.3"}, Owner: "controller",
		Reconcile: v1.Reconcile{State: controller}, Health: v1.Health{State: health, Live: true, Counts: v1.HealthCounts{Healthy: 1}},
		InventoryCount: 1, LastAppliedAt: &at, RenderContracts: []string{},
	}
	for _, m := range more {
		m(&it)
	}
	return item{instance: &it}
}

// pkg is a package with one object.
func pkg(ns, name, controller, health string, more ...func(*v1.PackageSummary)) item {
	at := applied
	it := v1.PackageSummary{
		Ref:       v1.ObjectRef{Group: "opmodel.dev", Kind: "ModulePackage", Namespace: ns, Name: name},
		Source:    v1.SourceRef{Kind: "OCIRepository", Name: name + "-release"},
		Reconcile: v1.Reconcile{State: controller}, Health: v1.Health{State: health, Live: true, Counts: v1.HealthCounts{Healthy: 1}},
		InventoryCount: 1, LastAppliedAt: &at,
	}
	for _, m := range more {
		m(&it)
	}
	return item{pkg: &it}
}

// claims gives an instance the claims it holds.
func claims(cs ...v1.ProviderClaim) func(*v1.InstanceSummary) {
	return func(it *v1.InstanceSummary) { it.ProviderOf = cs }
}

// claim is a claim that the reader may read.
func claim(verdict string, active bool) v1.ProviderClaim {
	return v1.ProviderClaim{
		Registration: "reg", Access: v1.AccessOK, Verdict: verdict, Active: active,
		Accepted: verdict == verdictAccepted || verdict == verdictRemovalBlocked,
	}
}

var lockedClaim = v1.ProviderClaim{Registration: "reg", Access: v1.AccessForbidden}

func byCLI(it *v1.InstanceSummary)        { it.Owner = "cli" }
func neverApplied(it *v1.InstanceSummary) { it.LastAppliedAt = nil }

// bySpec is an app that asks for its suspension itself. Without it the
// namespace suspends the app.
func bySpec(it *v1.InstanceSummary) { it.Suspended = true }

// drifts gives an instance the condition Drifted, as the lists carry it.
func drifts(status, reason string) func(*v1.InstanceSummary) {
	return func(it *v1.InstanceSummary) {
		it.Reconcile.Notes = append(it.Reconcile.Notes, v1.Condition{Type: "Drifted", Status: status, Reason: reason})
	}
}

// waitsFor gives a package the reason for which it waits for another one.
func waitsFor(reason string) func(*v1.PackageSummary) {
	return func(it *v1.PackageSummary) { it.Reconcile.Reason = reason }
}

// notInstalled is a package of which nothing was applied so far.
func notInstalled(it *v1.PackageSummary) {
	it.InventoryCount, it.LastAppliedAt, it.Health.Counts = 0, nil, v1.HealthCounts{}
}

// answering serves docs, by their path below the cluster, before api.
func answering(t *testing.T, api http.Handler, docs map[string]any) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		doc, ok := docs[strings.TrimPrefix(r.URL.Path, defaultAPIBase)]
		if !ok || !strings.HasPrefix(r.URL.Path, defaultAPIBase) {
			api.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(doc); err != nil {
			t.Error(err)
		}
	})
}

// installedOf serves the pages over a cluster that holds these apps.
func installedOf(t *testing.T, rule apitest.Rule, items ...item) *site {
	t.Helper()
	meta := func(kind string) v1.TypeMeta {
		return v1.TypeMeta{APIVersion: "portal.opmodel.dev/v1alpha1", Kind: kind}
	}
	is := v1.InstanceList{TypeMeta: meta("InstanceList"), Access: v1.AccessOK, Items: []v1.InstanceSummary{}}
	ps := v1.PackageList{TypeMeta: meta("PackageList"), Access: v1.AccessOK, Items: []v1.PackageSummary{}}
	for _, it := range items {
		if it.instance != nil {
			is.Items = append(is.Items, *it.instance)
		} else {
			ps.Items = append(ps.Items, *it.pkg)
		}
	}
	return mount(t, answering(t, apitest.New(t, apitest.F1(t), rule), map[string]any{"/instances": is, "/packages": ps}))
}

func parsed(t *testing.T, body string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// firstNode is the first element below n, or nil.
func firstNode(n *html.Node, match func(*html.Node) bool) *html.Node {
	if all := descendants(n, match); len(all) > 0 {
		return all[0]
	}
	return nil
}

func isCircle(n *html.Node) bool { return n.Data == "svg" && hasClass(n, "state") }

func withClass(class string) func(*html.Node) bool {
	return func(n *html.Node) bool { return hasClass(n, class) }
}

func isTag(tag string) func(*html.Node) bool {
	return func(n *html.Node) bool { return n.Data == tag }
}

// wordsOf is what stands on n: its texts in order, with one space between.
func wordsOf(n *html.Node) string {
	if n == nil {
		return ""
	}
	var out []string
	// A <wbr> is a place where a long word may break, and no space.
	glue := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Data == "wbr" && n.Type == html.ElementNode {
			glue = true
		}
		if n.Type == html.TextNode {
			words := strings.Fields(n.Data)
			if glue && len(words) > 0 && len(out) > 0 {
				out[len(out)-1] += words[0]
				words = words[1:]
			}
			glue = false
			out = append(out, words...)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(out, " ")
}

// namesOf are the names on n that nobody sees written: a screen reader reads
// them, or the pointer shows them.
func namesOf(n *html.Node) string {
	var out []string
	for _, e := range append([]*html.Node{n}, descendants(n, func(*html.Node) bool { return true })...) {
		for _, key := range []string{"aria-label", "title"} {
			if v := attr(e, key); v != "" {
				out = append(out, v)
			}
		}
		if e.Data == "title" {
			out = append(out, wordsOf(e))
		}
	}
	return strings.Join(out, " | ")
}

// appRow is one row of Installed.
type appRow struct {
	key, group, href string
	node             *html.Node
}

// appRows are the rows of the list, in order.
func appRows(t *testing.T, body string) []appRow {
	t.Helper()
	list := findByID(parsed(t, body), "list")
	if list == nil {
		t.Fatal("the page has no #list")
	}
	trs := descendants(list, func(n *html.Node) bool { return n.Data == "tr" && attr(n, "data-key") != "" })
	out := make([]appRow, 0, len(trs))
	for _, tr := range trs {
		if tr.Parent == nil || tr.Parent.Data != "tbody" || !hasAttr(tr.Parent, "data-keep-order") {
			t.Errorf("the row %s is not in a tbody[data-keep-order]", attr(tr, "data-key"))
		}
		r := appRow{key: attr(tr, "data-key"), group: attr(tr, "data-group"), node: tr}
		if a := firstNode(tr, isTag("a")); a != nil {
			r.href = attr(a, "href")
		}
		out = append(out, r)
	}
	return out
}

func keysOf(rows []appRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.key)
	}
	return out
}

// listed are the keys of the rows at path.
func listed(t *testing.T, s *site, path string) []string {
	t.Helper()
	res := s.get(t, path)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d", path, res.status)
	}
	return keysOf(appRows(t, res.body))
}

// onlyRow is the one row of a list that has one app.
func onlyRow(t *testing.T, s *site) appRow {
	t.Helper()
	rows := appRows(t, s.get(t, "/installed").body)
	if len(rows) != 1 {
		t.Fatalf("%d rows, want one", len(rows))
	}
	return rows[0]
}

// shownAs is one state on a page: the name of its axis, its circle and its
// words, and what its title says.
type shownAs struct{ axis, circle, words, names string }

func shownState(n *html.Node, axis string) shownAs {
	st := firstNode(n, func(e *html.Node) bool { return hasClass(e, "stated") && attr(e, "data-axis") == axis })
	if st == nil {
		return shownAs{}
	}
	out := shownAs{
		axis: wordsOf(firstNode(st, withClass("axis"))), words: wordsOf(firstNode(st, withClass("standing"))),
		names: namesOf(st),
	}
	if c := firstNode(st, isCircle); c != nil {
		out.circle = attr(c, "data-state")
	}
	return out
}

// headCount is what the head of Installed says about how many there are.
func headCount(t *testing.T, body string) string {
	t.Helper()
	doc := parsed(t, body)
	n := findByID(doc, "shown")
	if n == nil || !hasClass(n, "shown") {
		t.Fatal("the page has no #shown.shown")
	}
	if list := findByID(doc, "list"); list != nil && findByID(list, "shown") != nil {
		t.Error("the count stands in the list and not in the head of the page")
	}
	return wordsOf(n)
}

// filterField is one field of the filter form, found by its label.
type filterField struct {
	name    string
	node    *html.Node
	options []filterOption
}

type filterOption struct {
	value, text, selected string
}

// filterForm of the page: the one that holds the search.
func installedFormOf(t *testing.T, body string) *html.Node {
	t.Helper()
	form := firstNode(parsed(t, body), func(n *html.Node) bool {
		return n.Data == "form" && attr(n, "action") == "/installed" &&
			firstNode(n, func(e *html.Node) bool { return e.Data == "input" && attr(e, "name") == "q" }) != nil
	})
	if form == nil {
		t.Fatal("the page has no filter form with a search")
	}
	return form
}

// fieldLabelled is the field whose label, or accessible name, is label.
func fieldLabelled(form *html.Node, label string) *filterField {
	for _, n := range descendants(form, func(n *html.Node) bool { return n.Data == "select" || n.Data == "input" }) {
		if attr(n, "type") == "hidden" {
			continue
		}
		name := attr(n, "aria-label")
		if name == "" {
			if l := firstNode(form, func(e *html.Node) bool {
				return e.Data == "label" && attr(e, "for") == attr(n, "id") && attr(n, "id") != ""
			}); l != nil {
				name = wordsOf(l)
			}
		}
		for p := n.Parent; name == "" && p != nil; p = p.Parent {
			if p.Data == "label" {
				name = wordsOf(p)
			}
		}
		if name != label && !strings.HasPrefix(name, label+" ") {
			continue
		}
		f := &filterField{name: attr(n, "name"), node: n}
		for _, o := range descendants(n, isTag("option")) {
			opt := filterOption{value: attr(o, "value"), text: wordsOf(o)}
			if hasAttr(o, "selected") {
				opt.selected = "selected"
			}
			f.options = append(f.options, opt)
		}
		return f
	}
	return nil
}

// optionTexts are the options without the count that can stand behind one.
func (f *filterField) optionTexts() []string {
	out := make([]string, 0, len(f.options))
	for _, o := range f.options {
		text := o.text
		if i := strings.LastIndex(text, " ("); i > 0 {
			text = text[:i]
		}
		out = append(out, text)
	}
	return out
}

// chosen is the text of the option that a select shows.
func (f *filterField) chosen() string {
	for i, o := range f.options {
		if o.selected != "" {
			return f.optionTexts()[i]
		}
	}
	if len(f.options) > 0 {
		return f.optionTexts()[0]
	}
	return ""
}

// --- the rows ---

// TestInstalledListsWhatIsWrongFirst: one table with every instance and
// package that the reader may list. The groups stand in their order, and each
// is sorted by namespace and name, whatever the kind.
func TestInstalledListsWhatIsWrongFirst(t *testing.T) {
	s := installedOf(t, apitest.AllowAll,
		app("a", "fine", "Applied", "Healthy"),
		app("a", "suspended", "Suspended", "Healthy"),
		app("z", "changed", "Applied", "Healthy", drifts("True", "DriftDetected")),
		app("a", "working", "Reconciling", "Healthy"),
		app("a", "unknown", "Applied", "Unknown"),
		app("z", "wrong", "Applied", "Degraded"),
		app("b", "z-wrong", "Failed", "Healthy"),
		pkg("b", "a-wrong", "Stalled", "Healthy"),
		pkg("b", "fine", "Applied", "Healthy"),
		app("b", "a-fine", "Applied", "Healthy"),
	)
	want := []string{
		"package/b/a-wrong", "instance/b/z-wrong", "instance/z/wrong",
		"instance/a/unknown", "instance/a/working", "instance/z/changed", "instance/a/suspended",
		"instance/a/fine", "instance/b/a-fine", "package/b/fine",
	}
	if got := listed(t, s, "/installed"); !slices.Equal(got, want) {
		t.Errorf("the rows are\n%q, want\n%q", got, want)
	}
}

// TestInstalledOnF1: the package that cannot be applied stands first and all
// else is well, so that order is by namespace and name.
func TestInstalledOnF1(t *testing.T) {
	want := []string{
		"package/pkg/podinfo", "instance/cert-manager/cert-manager", "instance/default/backup-consumer",
		"instance/default/backup-provider", "instance/default/podinfo", "instance/opm-system/opm-controller", "instance/web/web",
	}
	if got := listed(t, newSite(t, apitest.F1(t), apitest.AllowAll), "/installed"); !slices.Equal(got, want) {
		t.Errorf("the rows are\n%q, want\n%q", got, want)
	}
	// The image that cannot be pulled: applied, and it does not run.
	rows := appRows(t, newSite(t, apitest.F1Broken(t), apitest.AllowAll).get(t, "/installed").body)
	if got := keysOf(rows); len(got) < 2 || !slices.Equal(got[:2], []string{"instance/default/podinfo", "package/pkg/podinfo"}) {
		t.Fatalf("with a broken image the first rows are %q", got)
	}
	c, h := shownState(rows[0].node, "controller"), shownState(rows[0].node, "health")
	if c.words != "Applied" || c.circle != "done" || h.words != "Degraded" || h.circle != "error" {
		t.Errorf("the broken app reads %+v and %+v, want Applied with the finished circle and Degraded with the red one", c, h)
	}
}

// TestARowOfInstalled: what one row shows of an instance and of a package.
func TestARowOfInstalled(t *testing.T) {
	inst := onlyRow(t, installedOf(t, apitest.AllowAll, app("shop", "web", "Applied", "Healthy", func(it *v1.InstanceSummary) { it.InventoryCount = 42 })))
	if inst.key != "instance/shop/web" || inst.href != "/instances/shop/web" {
		t.Errorf("the row of the instance has the key %q and leads to %q", inst.key, inst.href)
	}
	for _, want := range []string{"web", "shop", "opmodel.dev/modules/web_app@v1", "v1.2.3", "42"} {
		if !strings.Contains(strings.ReplaceAll(wordsOf(inst.node), " ", ""), want) {
			t.Errorf("the row of the instance lacks %q: %s", want, wordsOf(inst.node))
		}
	}
	p := onlyRow(t, installedOf(t, apitest.AllowAll, pkg("shop", "tools", "Applied", "Healthy", func(it *v1.PackageSummary) {
		it.SourceArtifact = &v1.SourceArtifact{Revision: "v3", Digest: "sha256:abcdef0123456789"}
	})))
	if p.key != "package/shop/tools" || p.href != "/packages/shop/tools" {
		t.Errorf("the row of the package has the key %q and leads to %q", p.key, p.href)
	}
	if got := wordsOf(p.node); !strings.Contains(got, "OCIRepository shop/tools-release") || !strings.Contains(got, "sha256:abcdef01") {
		t.Errorf("the row of the package lacks its source or its revision: %s", got)
	}
	// The kind has an icon, and a name that is written or read aloud.
	for kind, row := range map[string]appRow{"Instance": inst, "Package": p} {
		first := firstNode(row.node, func(n *html.Node) bool { return n.Data == "td" || n.Data == "th" })
		if firstNode(first, func(n *html.Node) bool { return (n.Data == "svg" && !isCircle(n)) || n.Data == "img" }) == nil {
			t.Errorf("the row of the %s has no icon for its kind", kind)
		}
		if !strings.Contains(wordsOf(first)+" "+namesOf(first), kind) {
			t.Errorf("the row of the %s does not name its kind: %q, %q", kind, wordsOf(first), namesOf(first))
		}
	}
}

// TestInstalledShowsOnlyARecordedTime: the time of the last apply is the
// recorded one, and where none was recorded there is no time.
func TestInstalledShowsOnlyARecordedTime(t *testing.T) {
	row := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "Healthy")))
	times := descendants(row.node, isTag("time"))
	if len(times) != 1 || attr(times[0], "datetime") != "2026-10-21T15:10:00Z" {
		t.Errorf("the row shows %d times, want the one of the last apply", len(times))
	}
	for name, it := range map[string]item{
		"applied by the CLI": app("a", "x", "ManagedExternally", "Healthy", byCLI, neverApplied),
		"a package":          pkg("a", "x", "Failed", "Unknown", func(it *v1.PackageSummary) { it.LastAppliedAt = nil }),
	} {
		row := onlyRow(t, installedOf(t, apitest.AllowAll, it))
		if n := len(descendants(row.node, isTag("time"))); n != 0 || !strings.Contains(wordsOf(row.node), "not recorded") {
			t.Errorf("%s: the row shows %d times and reads %q, want no time and \"not recorded\"", name, n, wordsOf(row.node))
		}
	}
}

// --- the states ---

// checkState holds one state of a row: the name of the axis, the circle, the
// word, and the value of the cluster in the title.
func checkState(t *testing.T, got shownAs, axis, circle, word, value string) {
	t.Helper()
	if got.axis != axis || got.circle != circle || got.words != word {
		t.Errorf("%s %q reads %q with the circle %q under the name %q, want %q with %q", axis, value, got.words, got.circle, got.axis, word, circle)
	}
	if value != "" && !strings.Contains(got.names, value) {
		t.Errorf("%s: the title of %q does not name the value of the cluster %q: %q", axis, word, value, got.names)
	}
}

// TestEachStateHasOneWordAndOneCircle: both states of an app stand in its
// row, each with its name, its circle and its word. A value that nobody knows
// is not known, never fine.
func TestEachStateHasOneWordAndOneCircle(t *testing.T) {
	controller := []struct {
		state        string
		retrying     bool
		word, circle string
	}{
		{"Applied", false, "Applied", "done"},
		{"Reconciling", false, "Applying", "work"},
		{"Suspended", false, "Suspended", "stopped"},
		{"Stalled", false, "Stuck", "error"},
		{"Failed", true, "Failed, tries again", "error"},
		{"Failed", false, "Failed", "error"},
		{"ManagedExternally", false, "By the CLI", "done"},
		{"Unknown", false, "Not known", "unknown"},
		{"Exploded", false, "Not known", "unknown"},
	}
	for _, tc := range controller {
		row := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", tc.state, "Healthy", func(it *v1.InstanceSummary) {
			it.Reconcile.Retrying, it.Suspended = tc.retrying, tc.state == "Suspended"
		})))
		checkState(t, shownState(row.node, "controller"), "Controller", tc.circle, tc.word, tc.state)
		checkState(t, shownState(row.node, "health"), "Health", "done", "Healthy", "")
	}
	health := []struct{ state, word, circle string }{
		{"Healthy", "Healthy", "done"}, {"Progressing", "Progressing", "work"}, {"Degraded", "Degraded", "error"},
		{"Missing", "Missing", "error"}, {"Unknown", "Not known", "unknown"}, {"Sleeping", "Not known", "unknown"},
	}
	for _, tc := range health {
		row := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", tc.state)))
		checkState(t, shownState(row.node, "health"), "Health", tc.circle, tc.word, tc.state)
		checkState(t, shownState(row.node, "controller"), "Controller", "done", "Applied", "")
	}
	// A state that the cluster did not record at all.
	row := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "", "")))
	checkState(t, shownState(row.node, "controller"), "Controller", "unknown", "Not known", "")
	checkState(t, shownState(row.node, "health"), "Health", "unknown", "Not known", "")
}

// TestAHealthThatIsNotWholeSaysSo: partial, and not live where something was
// counted, stand beside the word, which stays.
func TestAHealthThatIsNotWholeSaysSo(t *testing.T) {
	health := func(h v1.Health) func(*v1.InstanceSummary) {
		return func(it *v1.InstanceSummary) { it.Health = h }
	}
	counted := v1.HealthCounts{Healthy: 2}
	for name, tc := range map[string]struct {
		h         v1.Health
		has, lack []string
	}{
		"whole":           {v1.Health{State: "Healthy", Live: true, Counts: counted}, nil, []string{"partial", "not live"}},
		"partial":         {v1.Health{State: "Healthy", Live: true, Partial: true, Counts: counted}, []string{"partial"}, []string{"not live"}},
		"not live":        {v1.Health{State: "Healthy", Counts: counted}, []string{"not live"}, []string{"partial"}},
		"both":            {v1.Health{State: "Healthy", Partial: true, Counts: counted}, []string{"partial", "not live"}, nil},
		"nothing counted": {v1.Health{State: "Unknown"}, nil, []string{"not live"}},
	} {
		row := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "", health(tc.h))))
		st := firstNode(row.node, func(e *html.Node) bool { return hasClass(e, "stated") && attr(e, "data-axis") == "health" })
		got := wordsOf(st)
		word := map[string]string{"Healthy": "Healthy", "Unknown": "Not known"}[tc.h.State]
		if !strings.Contains(got, word) {
			t.Errorf("%s: the health reads %q without its word %q", name, got, word)
		}
		for _, w := range tc.has {
			if !strings.Contains(got, w) {
				t.Errorf("%s: the health reads %q and does not say %q", name, got, w)
			}
		}
		for _, w := range tc.lack {
			if strings.Contains(got, w) {
				t.Errorf("%s: the health reads %q and should not say %q", name, got, w)
			}
		}
	}
}

// TestAHealthWithoutAnObjectIsNotKnown: what was read is healthy, and the
// circle does not promise more than that.
func TestAHealthWithoutAnObjectIsNotKnown(t *testing.T) {
	for _, tc := range []struct {
		state, circle string
		counts        v1.HealthCounts
	}{
		{"Healthy", "unknown", v1.HealthCounts{Healthy: 2, Forbidden: 1}},
		{"Healthy", "unknown", v1.HealthCounts{Healthy: 2, NotReadable: 1}},
		{"Healthy", "done", v1.HealthCounts{Healthy: 2}},
		{"Progressing", "work", v1.HealthCounts{Progressing: 2, Forbidden: 1}},
		{"Degraded", "error", v1.HealthCounts{Degraded: 2, Forbidden: 1}},
	} {
		got := shownState(onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", tc.state, leavingOut(tc.counts)))).node, "health")
		if got.circle != tc.circle || !strings.Contains(got.words, tc.state) {
			t.Errorf("%s with %+v: the circle is %q and the word %q, want %q", tc.state, tc.counts, got.circle, got.words, tc.circle)
		}
	}
}

// TestNoCountOverAListThatIsLocked: with one of the two lists unread the
// groups carry no number, because a zero would say that nothing is wrong.
func TestNoCountOverAListThatIsLocked(t *testing.T) {
	for _, denied := range []string{"modulepackages", "moduleinstances"} {
		body := newSite(t, apitest.F1(t), apitest.DenyResources(denied)).get(t, "/installed").body
		for _, o := range fieldLabelled(installedFormOf(t, body), "State").options {
			if strings.Contains(o.text, "(") {
				t.Errorf("without the right to read %s, State offers %q", denied, o.text)
			}
		}
	}
}

// TestEveryCircleIsNamed: a circle has its word beside it, or a name that a
// screen reader reads.
func TestEveryCircleIsNamed(t *testing.T) {
	s := newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	for _, path := range []string{"/installed", "/installed?state=wrong", "/installed?kind=provider"} {
		circles := descendants(parsed(t, s.get(t, path).body), isCircle)
		if len(circles) == 0 {
			t.Errorf("%s shows no circle", path)
		}
		for _, c := range circles {
			beside := false
			for p := c.Parent; p != nil && !beside; p = p.Parent {
				beside = hasClass(p, "standing") && wordsOf(p) != ""
			}
			named := attr(c, "role") == "img" && attr(c, "aria-label") != "" && attr(c, "aria-hidden") != "true"
			if !named && (!beside || attr(c, "aria-hidden") != "true") {
				t.Errorf("%s: the circle %q has no word beside it and no name", path, attr(c, "data-state"))
			}
		}
	}
}

// --- the claims ---

// claimWords are the words that a row can say about a claim.
var claimWords = []string{"claim refused", "claim waiting", "accepted, not active", "removal blocked", "claim not known", "claim locked"}

// TestARowNamesItsClaim: what the controller wrote about a claim stands in
// words on the row, and a claim that the reader may not read is locked.
func TestARowNamesItsClaim(t *testing.T) {
	for name, tc := range map[string]struct {
		claim        v1.ProviderClaim
		words, group string
	}{
		"accepted and active": {claim(verdictAccepted, true), "provider", "fine"},
		"refused":             {claim(verdictRefused, false), "claim refused", "wrong"},
		"waits":               {claim(verdictPending, false), "claim waiting", "working"},
		"not active":          {claim(verdictAccepted, false), "accepted, not active", "working"},
		"removal blocked":     {claim(verdictRemovalBlocked, true), "removal blocked", "working"},
		"not known":           {claim("Unknown", false), "claim not known", "unknown"},
		"a new verdict":       {claim("Pondering", false), "claim not known", "unknown"},
		"locked":              {lockedClaim, "claim locked", "unknown"},
	} {
		row := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "Healthy", claims(tc.claim))))
		got := wordsOf(row.node)
		if !strings.Contains(got, tc.words) {
			t.Errorf("%s: the row reads %q, want %q in it", name, got, tc.words)
		}
		for _, other := range claimWords {
			if other != tc.words && strings.Contains(got, other) {
				t.Errorf("%s: the row also says %q", name, other)
			}
		}
		if row.group != tc.group {
			t.Errorf("%s: the app is in the group %q, want %q", name, row.group, tc.group)
		}
	}
	// A claim that is there and cannot be read is not fine either.
	broken := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "Healthy", claims(v1.ProviderClaim{Registration: "reg", Access: v1.AccessNotReadable}))))
	if broken.group != "unknown" || !strings.Contains(wordsOf(broken.node), "claim not known") {
		t.Errorf("a claim that cannot be read is in the group %q and reads %q", broken.group, wordsOf(broken.node))
	}
	// No claim, no word about one.
	if got := wordsOf(onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "Healthy"))).node); strings.Contains(got, "provider") || strings.Contains(got, "claim") {
		t.Errorf("an app without a claim reads %q", got)
	}
	// One good claim does not hide a refused one.
	row := onlyRow(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "Healthy", claims(claim(verdictAccepted, true), claim(verdictRefused, false)))))
	if row.group != "wrong" || !strings.Contains(wordsOf(row.node), "claim refused") {
		t.Errorf("an app with a good and a refused claim is in the group %q and reads %q", row.group, wordsOf(row.node))
	}
}

// --- the groups ---

// leavingOut gives an app a health that does not count all of its objects.
func leavingOut(counts v1.HealthCounts) func(*v1.InstanceSummary) {
	return func(it *v1.InstanceSummary) { it.Health.Partial, it.Health.Counts = true, counts }
}

// groupCases are apps with the group that each belongs to.
var groupCases = []struct {
	item  item
	group string
}{
	{app("a", "failed", "Failed", "Healthy"), "wrong"},
	{app("a", "failed-tries", "Failed", "Healthy", func(it *v1.InstanceSummary) { it.Reconcile.Retrying = true }), "wrong"},
	{app("a", "stuck", "Stalled", "Healthy"), "wrong"},
	{app("a", "degraded", "Applied", "Degraded"), "wrong"},
	{app("a", "missing", "Applied", "Missing"), "wrong"},
	{app("a", "refused", "Applied", "Healthy", claims(claim(verdictRefused, false))), "wrong"},
	{app("a", "suspended-and-broken", "Suspended", "Degraded", bySpec), "wrong"},
	{app("a", "cli-broken", "ManagedExternally", "Degraded", byCLI), "wrong"},
	{app("a", "failed-and-unknown", "Failed", "Unknown"), "wrong"},
	{pkg("a", "package-failed", "Failed", "Unknown"), "wrong"},
	{app("a", "changed-and-broken", "Applied", "Degraded", drifts("True", "DriftDetected")), "wrong"},
	{app("a", "undo-given-up", "Applied", "Healthy", drifts("True", "DriftUndoGivenUp")), "wrong"},
	{app("a", "no-controller-state", "Unknown", "Healthy"), "unknown"},
	{app("a", "no-health", "Applied", "Unknown"), "unknown"},
	{app("a", "cli-no-health", "ManagedExternally", "Unknown", byCLI), "unknown"},
	{app("a", "new-word", "Applied", "Sleeping"), "unknown"},
	{app("a", "locked-claim", "Applied", "Healthy", claims(lockedClaim)), "unknown"},
	{app("a", "applying-and-unknown", "Reconciling", "Unknown"), "unknown"},
	{app("a", "suspended-and-unknown", "Suspended", "Unknown", bySpec), "unknown"},
	{app("a", "changed-and-unknown", "Applied", "Unknown", drifts("True", "DriftDetected")), "unknown"},
	{app("a", "object-locked", "Applied", "Healthy", leavingOut(v1.HealthCounts{Healthy: 2, Forbidden: 1})), "unknown"},
	{app("a", "object-not-read", "Applied", "Healthy", leavingOut(v1.HealthCounts{Healthy: 2, NotReadable: 1})), "unknown"},
	{app("a", "object-locked-and-broken", "Applied", "Degraded", leavingOut(v1.HealthCounts{Degraded: 1, Forbidden: 1})), "wrong"},
	{app("a", "applying", "Reconciling", "Healthy"), "working"},
	{app("a", "progressing", "Applied", "Progressing"), "working"},
	{app("a", "waits", "Applied", "Healthy", claims(claim(verdictPending, false))), "working"},
	{app("a", "suspended-and-progressing", "Suspended", "Progressing", bySpec), "working"},
	{app("a", "changed-and-applying", "Reconciling", "Healthy", drifts("True", "DriftDetected")), "working"},
	{pkg("a", "waits-until-ready", "Reconciling", "Healthy", waitsFor("DependenciesNotReady")), "working"},
	{pkg("a", "waits-until-healthy", "Reconciling", "Healthy", waitsFor("DependencyNotHealthy")), "working"},
	// Nothing of it is there yet, so nobody misses its health.
	{pkg("a", "waits-before-the-first-install", "Reconciling", "Unknown", waitsFor("DependencyNotHealthy"), notInstalled), "working"},
	{pkg("a", "first-install", "Reconciling", "Unknown", notInstalled), "working"},
	// Its objects go one after the other.
	{app("a", "goes-away", "Reconciling", "Missing", deleting, claims(claim(verdictRefused, false))), "working"},
	{app("a", "deletion-blocked", "Stalled", "Missing", func(it *v1.InstanceSummary) { it.Reconcile.Reason = "DeletionBlocked" }), "wrong"},
	{pkg("a", "nothing-said-yet", "Unknown", "Unknown", notInstalled), "unknown"},
	{app("a", "changed", "Applied", "Healthy", drifts("True", "DriftDetected")), "changed"},
	{app("a", "changed-and-suspended", "Suspended", "Healthy", bySpec, drifts("True", "DriftDetected")), "changed"},
	{pkg("a", "package-changed", "Applied", "Healthy", func(it *v1.PackageSummary) {
		it.Reconcile.Notes = []v1.Condition{{Type: "Drifted", Status: "True", Reason: "DriftDetected"}}
	}), "changed"},
	{app("a", "suspended", "Suspended", "Healthy", bySpec), "suspended"},
	{app("a", "suspended-by-namespace", "Suspended", "Healthy"), "suspended"},
	{pkg("a", "suspended-before-the-first-install", "Suspended", "Unknown", notInstalled), "suspended"},
	{app("a", "well", "Applied", "Healthy"), "fine"},
	// Its Pods were not read, and its Deployment says itself that it runs.
	{app("a", "pods-locked", "Applied", "Healthy", leavingOut(v1.HealthCounts{Healthy: 2})), "fine"},
	{app("a", "with-a-secret", "Applied", "Healthy", func(it *v1.InstanceSummary) { it.Health.Counts.Withheld = 1 }), "fine"},
	{app("a", "cli-well", "ManagedExternally", "Healthy", byCLI), "fine"},
	// The CLI took them over, so an old word of the controller does not hold.
	{app("a", "cli-changed-before", "ManagedExternally", "Healthy", byCLI, drifts("True", "DriftDetected")), "fine"},
	{app("a", "cli-given-up-before", "ManagedExternally", "Healthy", byCLI, drifts("True", "DriftUndoGivenUp")), "fine"},
	{pkg("a", "package-well", "Applied", "Healthy"), "fine"},
	// A change was not found, late or not at all.
	{app("a", "in-sync", "Applied", "Healthy", drifts("False", "InSync")), "fine"},
	{app("a", "seen-late", "Applied", "Healthy", drifts("False", "WatchForbidden")), "fine"},
	{app("a", "not-compared", "Applied", "Healthy", drifts("Unknown", "DriftCheckForbidden")), "fine"},
}

// deleting is an app whose deletion goes on.
func deleting(it *v1.InstanceSummary) { it.Reconcile.Reason = "DeletionInProgress" }

// groupNames are the six groups in their order, with their words.
var groupNames = []struct{ value, words string }{
	{"wrong", "Something is wrong"}, {"unknown", "Not known"}, {"working", "On its way"},
	{"changed", "Changed by hand"}, {"suspended", "Suspended"}, {"fine", "All is well"},
}

func groupSite(t *testing.T) *site {
	t.Helper()
	items := make([]item, 0, len(groupCases))
	for _, c := range groupCases {
		items = append(items, c.item)
	}
	return installedOf(t, apitest.AllowAll, items...)
}

func (it item) key() string {
	if it.instance != nil {
		return "instance/" + it.instance.Ref.Namespace + "/" + it.instance.Ref.Name
	}
	return "package/" + it.pkg.Ref.Namespace + "/" + it.pkg.Ref.Name
}

// TestEachAppIsInTheFirstGroupThatFits: whatever its states and its claims
// are, an app stands in one group, the worst that fits.
func TestEachAppIsInTheFirstGroupThatFits(t *testing.T) {
	got := map[string]string{}
	for _, r := range appRows(t, groupSite(t).get(t, "/installed").body) {
		if _, twice := got[r.key]; twice {
			t.Errorf("%s stands twice in the list", r.key)
		}
		got[r.key] = r.group
	}
	for _, c := range groupCases {
		if got[c.item.key()] != c.group {
			t.Errorf("%s is in the group %q, want %q", c.item.key(), got[c.item.key()], c.group)
		}
	}
}

// --- the filters ---

// TestInstalledFiltersByAGroup: each group of the address lists exactly its
// apps, the field State shows its name, and the head says how many.
func TestInstalledFiltersByAGroup(t *testing.T) {
	s := groupSite(t)
	for _, g := range groupNames {
		var want []string
		for _, c := range groupCases {
			if c.group == g.value {
				want = append(want, c.item.key())
			}
		}
		path := "/installed?state=" + g.value
		got := listed(t, s, path)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s lists\n%q, want\n%q", path, got, want)
		}
		body := s.get(t, path).body
		state := fieldLabelled(installedFormOf(t, body), "State")
		if state == nil || state.chosen() != g.words {
			t.Errorf("%s: the field State does not show %q", path, g.words)
		}
		if count := headCount(t, body); !strings.HasPrefix(count, itoa(int64(len(want)))+" of "+itoa(int64(len(groupCases)))) {
			t.Errorf("%s: the head says %q, want %d of %d", path, count, len(want), len(groupCases))
		}
	}
}

// TestTheFieldState: first the six groups, then the words that occur, each
// with the name of its state, and each choice lists what it says.
func TestTheFieldState(t *testing.T) {
	s := groupSite(t)
	form := installedFormOf(t, s.get(t, "/installed").body)
	state := fieldLabelled(form, "State")
	if state == nil || state.name != "state" || len(state.options) < 7 {
		t.Fatalf("there is no field State with choices: %+v", state)
	}
	texts := state.optionTexts()
	for i, g := range groupNames {
		if texts[i+1] != g.words || state.options[i+1].value != g.value {
			t.Errorf("choice %d is %q (%s), want %q (%s)", i+1, texts[i+1], state.options[i+1].value, g.words, g.value)
		}
	}
	words := texts[7:]
	for _, want := range []string{"Controller: Applied", "Controller: Applying", "Controller: Suspended", "Controller: Stuck", "Controller: Failed",
		"Controller: Undo failed", "Controller: Waiting", "Controller: Suspended by the namespace",
		"Controller: By the CLI", "Controller: Not known", "Health: Healthy", "Health: Progressing", "Health: Degraded", "Health: Missing", "Health: Not known"} {
		if !slices.Contains(words, want) {
			t.Errorf("the field State does not offer %q: %q", want, words)
		}
	}
	for i, w := range words {
		checkChoice(t, s, w, state.options[7+i].value)
	}
	// A word that no app has is not offered.
	few := fieldLabelled(installedFormOf(t, installedOf(t, apitest.AllowAll, app("a", "x", "Applied", "Healthy")).get(t, "/installed").body), "State")
	if few == nil || len(few.options) < 7 || !slices.Equal(few.optionTexts()[7:], []string{"Controller: Applied", "Health: Healthy"}) {
		t.Errorf("with one app that is well the field offers %+v", few)
	}
}

// checkChoice holds one choice of the field State that is a word of a state:
// it names the state, and lists the apps whose state reads that word.
func checkChoice(t *testing.T, s *site, choice, value string) {
	t.Helper()
	axis, word, ok := strings.Cut(choice, ": ")
	if !ok || (axis != "Controller" && axis != "Health") {
		t.Errorf("the choice %q does not name its state", choice)
		return
	}
	if !strings.HasPrefix(value, strings.ToLower(axis)+":") {
		t.Errorf("the choice %q has the value %q", choice, value)
	}
	rows := appRows(t, s.get(t, "/installed?state="+url.QueryEscape(value)).body)
	if len(rows) == 0 {
		t.Errorf("the choice %q lists nothing, although only words that occur are offered", choice)
	}
	for _, r := range rows {
		if got := shownState(r.node, strings.ToLower(axis)).words; got != word && !strings.HasPrefix(got, word+",") {
			t.Errorf("the choice %q lists %s, which reads %q", choice, r.key, got)
		}
	}
}

// TestInstalledFiltersFromTheAddress: the scenarios of the filters that are
// not a group.
func TestInstalledFiltersFromTheAddress(t *testing.T) {
	uses := func(c string) func(*v1.InstanceSummary) {
		return func(it *v1.InstanceSummary) { it.RenderContracts = []string{c} }
	}
	const backup = "opmodel.dev/catalogs/opm/traits/backup@v1beta1"
	s := installedOf(t, apitest.AllowAll,
		app("default", "failed", "Failed", "Healthy"),
		app("other", "tries", "Failed", "Degraded", func(it *v1.InstanceSummary) { it.Reconcile.Retrying = true }),
		app("default", "broken", "Applied", "Degraded", uses(backup)),
		app("default", "well", "Applied", "Healthy", claims(claim(verdictAccepted, true))),
		app("other", "locked", "Applied", "Healthy", claims(lockedClaim)),
		app("other", "by-cli", "ManagedExternally", "Healthy", byCLI),
		pkg("default", "tools", "Applied", "Healthy", func(it *v1.PackageSummary) {
			it.ProviderOf = []v1.ProviderClaim{claim(verdictRefused, false)}
		}),
	)
	for path, want := range map[string][]string{
		"state=controller:Failed":         {"instance/default/failed", "instance/other/tries"},
		"state=health:Degraded":           {"instance/default/broken", "instance/other/tries"},
		"kind=provider":                   {"package/default/tools", "instance/other/locked", "instance/default/well"},
		"kind=package":                    {"package/default/tools"},
		"kind=instance&namespace=default": {"instance/default/broken", "instance/default/failed", "instance/default/well"},
		"state=wrong&namespace=default":   {"instance/default/broken", "instance/default/failed", "package/default/tools"},
		"state=wrong&kind=provider":       {"package/default/tools"},
		"uses=" + backup:                  {"instance/default/broken"},
		"q=TOOLS":                         {"package/default/tools"},
		"q=web_app&state=health:Degraded": {"instance/default/broken", "instance/other/tries"},
		"namespace=nowhere":               {},
		// The parameters of links from before.
		"health=Degraded":                    {"instance/default/broken", "instance/other/tries"},
		"applied=Failed&namespace=default":   {"instance/default/failed"},
		"provider=yes&namespace=default":     {"package/default/tools", "instance/default/well"},
		"provider=no&state=fine":             {"instance/other/by-cli"},
		"owner=cli":                          {"instance/other/by-cli"},
		"health=Degraded&state=wrong&q=brok": {"instance/default/broken"},
	} {
		if got := listed(t, s, "/installed?"+path); !slices.Equal(got, want) {
			t.Errorf("/installed?%s lists\n%q, want\n%q", path, got, want)
		}
	}
}

// TestAFilterThatNobodyKnowsIsNamed: it filters nothing, and the page says
// that it was ignored.
func TestAFilterThatNobodyKnowsIsNamed(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, q := range []string{"state=bogus", "state=health:Bogus", "health=Bogus", "kind=thing"} {
		body := s.get(t, "/installed?"+q).body
		if n := len(appRows(t, body)); n != 7 {
			t.Errorf("/installed?%s lists %d apps, want all 7", q, n)
		}
		_, value, _ := strings.Cut(q, "=")
		if main := wordsOf(findByID(parsed(t, body), "main")); !strings.Contains(main, value) || !strings.Contains(strings.ToLower(main), "ignored") {
			t.Errorf("/installed?%s does not say that the filter was ignored", q)
		}
	}
}

// TestTheFieldsOfTheFilters: a search, Namespace, State and Kind stand at
// once, and Uses, "Managed by" and Module behind "More". A form without
// script has a button that sends it.
func TestTheFieldsOfTheFilters(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	body := s.get(t, "/installed").body
	form := installedFormOf(t, body)
	more := firstNode(form, withClass("more-fields"))
	if more == nil {
		t.Fatal("there is no .more-fields")
	}
	for label, behind := range map[string]bool{"Namespace": false, "State": false, "Kind": false, "Uses": true, "Managed by": true, "Module": true} {
		f := fieldLabelled(form, label)
		if f == nil {
			t.Errorf("there is no field %q", label)
			continue
		}
		if got := fieldLabelled(more, label) != nil || slices.Contains(descendants(more, isTag("select")), f.node); got != behind {
			t.Errorf("the field %q stands behind More: %v, want %v", label, got, behind)
		}
	}
	if firstNode(more, func(n *html.Node) bool { return attr(n, "name") == "q" }) != nil {
		t.Error("the search stands behind More")
	}
	checkFieldOrder(t, form)
	for label, want := range map[string][]string{"Kind": {"Instance", "Package", "Provider"}, "Managed by": {"opm-controller", "opm-cli"}} {
		if f := fieldLabelled(form, label); f == nil || len(f.options) != len(want)+1 || !slices.Equal(f.optionTexts()[1:], want) {
			t.Errorf("the field %q offers %+v, want %q", label, f, want)
		}
	}
	if strings.ToLower(attr(form, "method")) == "post" || firstNode(form, func(n *html.Node) bool {
		return n.Data == "button" && attr(n, "type") != "button"
	}) == nil {
		t.Error("the form cannot be sent without script")
	}
}

// checkFieldOrder: the search first, then the fields in the order of their
// use.
func checkFieldOrder(t *testing.T, form *html.Node) {
	t.Helper()
	controls := descendants(form, func(n *html.Node) bool {
		return (n.Data == "select" || n.Data == "input") && attr(n, "type") != "hidden"
	})
	order := make([]string, 0, len(controls))
	for _, n := range controls {
		order = append(order, attr(n, "name"))
	}
	want := []string{"q"}
	for _, label := range []string{"Namespace", "State", "Kind", "Uses", "Managed by", "Module"} {
		if f := fieldLabelled(form, label); f != nil {
			want = append(want, f.name)
		}
	}
	if !slices.Equal(order, want) {
		t.Errorf("the fields stand in the order %q, want %q", order, want)
	}
}

// TestManagedByListsWhatItSays: each of its two choices.
func TestManagedByListsWhatItSays(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	f := fieldLabelled(installedFormOf(t, s.get(t, "/installed").body), "Managed by")
	if f == nil || len(f.options) != 3 {
		t.Fatalf("there is no field \"Managed by\" with two choices: %+v", f)
	}
	got := listed(t, s, "/installed?"+f.name+"="+url.QueryEscape(f.options[2].value))
	if want := []string{"instance/opm-system/opm-controller", "instance/web/web"}; !slices.Equal(got, want) {
		t.Errorf("managed by opm-cli lists %q, want %q", got, want)
	}
	if got := listed(t, s, "/installed?"+f.name+"="+url.QueryEscape(f.options[1].value)); len(got) != 5 {
		t.Errorf("managed by opm-controller lists %q, want five", got)
	}
}

// TestMoreOpensWhenOneOfItsFieldsIsSet: and it opens without script.
func TestMoreOpensWhenOneOfItsFieldsIsSet(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	menu := findByID(parsed(t, s.get(t, "/installed").body), "more-filters")
	if menu == nil || menu.Data != "details" || firstNode(menu, isTag("summary")) == nil {
		t.Fatal("More is no details#more-filters with a summary")
	}
	for path, open := range map[string]bool{
		"/installed": false, "/installed?state=wrong&namespace=default&kind=package&q=x": false,
		"/installed?uses=opmodel.dev/catalogs/opm/traits/backup@v1alpha1": true,
		"/installed?module=opmodel.dev/modules/web_app@v1":                true,
		"/installed?owner=cli": true,
	} {
		d := findByID(parsed(t, s.get(t, path).body), "more-filters")
		if d == nil || hasAttr(d, "open") != open {
			t.Errorf("%s: More is open: want %v", path, open)
		}
	}
}

// linksWith are the links of the page's main part that lead to href.
func linksWith(t *testing.T, body, href string) []*html.Node {
	t.Helper()
	return descendants(findByID(parsed(t, body), "main"), func(n *html.Node) bool { return n.Data == "a" && attr(n, "href") == href })
}

// TestAFilterOfAnOldLinkIsAChip: a parameter without a field shows as a chip
// that says its name and value and takes it away. One with a field has none.
func TestAFilterOfAnOldLinkIsAChip(t *testing.T) {
	s := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	for path, want := range map[string]struct{ words, href string }{
		"/installed?health=Degraded&namespace=default": {"Health: Degraded", "/installed?namespace=default"},
		"/installed?applied=Applied&namespace=default": {"Applied", "/installed?namespace=default"},
		"/installed?provider=yes&namespace=default":    {"Provider:", "/installed?namespace=default"},
	} {
		body := s.get(t, path).body
		chips := linksWith(t, body, want.href)
		if len(chips) != 1 {
			t.Errorf("%s: %d links lead to %s, want the one of the chip", path, len(chips), want.href)
			continue
		}
		if got := wordsOf(chips[0]) + " " + wordsOf(chips[0].Parent); !strings.Contains(got, want.words) {
			t.Errorf("%s: the chip reads %q, want %q in it", path, got, want.words)
		}
		if name := wordsOf(chips[0]) + namesOf(chips[0]); strings.TrimSpace(name) == "" {
			t.Errorf("%s: the link of the chip has no name", path)
		}
	}
	body := s.get(t, "/installed?namespace=default&state=wrong&kind=instance").body
	for _, href := range []string{"/installed?kind=instance&state=wrong", "/installed?kind=instance&namespace=default", "/installed?namespace=default&state=wrong"} {
		if len(linksWith(t, body, href)) != 0 {
			t.Errorf("a filter with a field also has a chip that leads to %s", href)
		}
	}
	if len(linksWith(t, body, "/installed")) == 0 {
		t.Error("nothing clears the filters")
	}
}

// --- how many ---

// TestInstalledSaysHowMany: the head counts the apps and their namespaces,
// or with a filter how many of how many, and follows the list live.
func TestInstalledSaysHowMany(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	// F1 holds six instances and one package. The scenarios of the change
	// say 6 in 4 namespaces, which leaves out the package.
	for path, want := range map[string]string{
		"/installed":                               "7 in 5 namespaces",
		"/installed?namespace=default":             "3 of 7",
		"/installed?q=no-such-app":                 "0 of 7",
		"/installed?health=Degraded":               "0 of 7",
		"/installed?state=wrong&namespace=default": "0 of 7",
	} {
		body := s.get(t, path).body
		if got := headCount(t, body); got != want {
			t.Errorf("%s: the head says %q, want %q", path, got, want)
		}
		doc := parsed(t, body)
		if follow := attr(findByID(doc, "shown"), "data-follow"); follow == "" || follow != attr(findByID(doc, "list"), "data-follow") {
			t.Errorf("%s: the count follows %q, the list %q", path, follow, attr(findByID(doc, "list"), "data-follow"))
		}
	}
	// What the reader may not read is not counted, and the page says so.
	for name, rule := range map[string]apitest.Rule{"packages": apitest.DenyResources("modulepackages"), "instances": apitest.DenyResources("moduleinstances")} {
		body := newSite(t, apitest.F1(t), rule).get(t, "/installed").body
		want := map[string]string{"packages": "6 in 4 namespaces", "instances": "1 in 1 namespace"}[name]
		if got := headCount(t, body); !strings.HasPrefix(got, want) || !strings.Contains(got, "may read") {
			t.Errorf("without the %s the head says %q, want %q and that this is what you may read", name, got, want)
		}
	}
	// A list that failed is not a list that is empty.
	failed := mount(t, func(api http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == defaultAPIBase+"/packages" {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"type":"about:blank","title":"Unavailable","status":503,"code":"upstream_unavailable"}`))
				return
			}
			api.ServeHTTP(w, r)
		}
	}(apitest.New(t, apitest.F1(t), apitest.AllowAll)))
	if got := headCount(t, failed.get(t, "/installed").body); !strings.HasPrefix(got, "6 in 4 namespaces") || !strings.Contains(got, "may read") {
		t.Errorf("with a list that failed the head says %q", got)
	}
}

// TestInstalledWithNothingToShow: nothing installed, nothing that matches,
// and nothing that may be read are three different things.
func TestInstalledWithNothingToShow(t *testing.T) {
	empty := installedOf(t, apitest.AllowAll).get(t, "/installed").body
	list := func(body string) string { return strings.ToLower(wordsOf(findByID(parsed(t, body), "list"))) }
	if got := list(empty); !strings.Contains(got, "nothing is installed") || strings.Contains(got, "match") {
		t.Errorf("an empty cluster reads %q", got)
	}
	none := newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/installed?q=no-such-app").body
	if got := list(none); !strings.Contains(got, "match") || strings.Contains(got, "nothing is installed") {
		t.Errorf("a filter that matches nothing reads %q", got)
	}
	if len(descendants(findByID(parsed(t, none), "list"), func(n *html.Node) bool { return n.Data == "a" && attr(n, "href") == "/installed" })) == 0 {
		t.Error("the empty list offers nothing that clears the filters")
	}
	locked := newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances", "modulepackages")).get(t, "/installed")
	if got := list(locked.body); locked.status != http.StatusOK || !strings.Contains(got, "locked") || strings.Contains(got, "nothing is installed") {
		t.Errorf("lists that may not be read answer %d and read %q", locked.status, got)
	}
}
