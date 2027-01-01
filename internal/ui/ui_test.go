package ui

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

var update = flag.Bool("update", false, "rewrite the golden HTML fragments")

// TestTheUIImportsOnlyTheWireTypes (portal:D2:R1): among this module's
// packages, the UI's code imports only api/v1alpha1 and internal/catalogs,
// which holds what OPM's catalogs document and nothing of a cluster, so every
// fact about a cluster is one the read API serves. Its tests may also build the API with
// internal/api/apitest.
func TestTheUIImportsOnlyTheWireTypes(t *testing.T) {
	const module = "github.com/open-platform-model/opm-portal/"
	allowed := map[string]bool{module + "api/v1alpha1": true, module + "internal/catalogs": true}
	allowedInTests := map[string]bool{module + "internal/api/apitest": true}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("listing the package's files: %v", err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		parsed, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if !strings.HasPrefix(path, module) || allowed[path] || (strings.HasSuffix(f, "_test.go") && allowedInTests[path]) {
				continue
			}
			t.Errorf("%s imports %s: the UI reads through the read API only", f, path)
		}
	}
}

// TestVendoredFilesMatchTheirChecksums: every vendored file is listed
// with the SHA-256 it was checked in with, and nothing else is vendored. A
// folder has a list of its own.
func TestVendoredFilesMatchTheirChecksums(t *testing.T) {
	dir := filepath.Join("static", "vendor")
	f, err := os.Open(filepath.Join(dir, "CHECKSUMS"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	listed := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sum, name, ok := strings.Cut(line, "  ")
		if !ok {
			t.Fatalf("CHECKSUMS line %q is not '<sha256>  <file>'", line)
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		got := sha256.Sum256(b)
		if hex.EncodeToString(got[:]) != sum {
			t.Errorf("%s: sha256 %x, CHECKSUMS says %s", name, got, sum)
		}
		listed[name] = true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() {
			checkVendoredFolder(t, filepath.Join(dir, n))
			continue
		}
		if n == "CHECKSUMS" || strings.HasPrefix(n, "LICENSE.") {
			continue
		}
		if !listed[n] {
			t.Errorf("%s is vendored but not in CHECKSUMS", n)
		}
	}
}

// checkVendoredFolder holds the files of one origin, which stand in a folder
// with a list of their own.
func checkVendoredFolder(t *testing.T, dir string) {
	t.Helper()
	for _, line := range copyProblems(os.DirFS(dir)) {
		if line != noCommit {
			t.Errorf("%s: %s", dir, line)
		}
	}
}

// goldenPage is one page whose main region is compared with
// testdata/golden/<name>.html.
type goldenPage struct {
	name string
	path string
}

var f1Pages = []goldenPage{
	{"instance-podinfo-overview", "/instances/default/podinfo"},
	{"instance-podinfo-overview-details", "/instances/default/podinfo?node=obj:apps/Deployment/default/podinfo-podinfo"},
	{"package-podinfo-overview", "/packages/pkg/podinfo"},
	{"platform", "/"},
	{"platform-catalogs", "/?tab=catalogs"},
	{"platform-providers-refused", "/?pstatus=refused&eresource=registration:default.refused-claim-fixture"},
	{"installed", "/installed"},
	{"installed-default", "/installed?namespace=default"},
	{"installed-packages", "/installed?kind=package"},
	{"installed-uses", "/installed?uses=opmodel.dev/catalogs/opm/traits/backup@v1alpha1"},
	{"installed-ignored", "/installed?health=Bogus&q=pod"},
	{"instance-podinfo", "/instances/default/podinfo?tab=graph"},
	{"instance-podinfo-focus", "/instances/default/podinfo?tab=graph&focus=obj:apps/Deployment/default/podinfo-podinfo"},
	{"instance-backup-provider", "/instances/default/backup-provider?tab=graph"},
	{"instance-cert-manager", "/instances/cert-manager/cert-manager?tab=graph"},
	{"instance-cert-manager-expanded", "/instances/cert-manager/cert-manager?tab=graph&expand=grp:configuration/mi/cert-manager/cert-manager/rbac"},
	{"instance-web-cli-owned", "/instances/web/web?tab=graph"},
	{"package-podinfo", "/packages/pkg/podinfo?tab=graph"},
	{"instance-podinfo-events", "/instances/default/podinfo?tab=events"},
	{"instance-podinfo-logs", "/instances/default/podinfo?tab=logs"},
	{"instance-podinfo-conditions", "/instances/default/podinfo?tab=conditions"},
	{"instance-backup-provider-provider", "/instances/default/backup-provider?tab=provider"},
	{"providers", "/providers"},
	{"catalogs", "/catalogs"},
	{"catalog-opm", "/catalog?path=opmodel.dev/catalogs/opm@v4"},
	{"catalog-opm-used-by", "/catalog?path=opmodel.dev/catalogs/opm@v4&tab=users"},
	{"catalog-opm-events", "/catalog?path=opmodel.dev/catalogs/opm@v4&tab=events"},
}

// TestGoldenPages renders every page over the F1 capture and compares its
// main region, or a fragment, with its golden file.
func TestGoldenPages(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	checkGoldens(t, s, f1Pages)
}

// TestGoldenBrokenRollout: the image-break sample.
func TestGoldenBrokenRollout(t *testing.T) {
	s := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	checkGoldens(t, s, []goldenPage{{"instance-podinfo-broken", "/instances/default/podinfo?tab=graph"}})
}

// TestGoldenLocked: an unreadable kind inside an instance, and a list the
// caller may not read, render locked (portal:D5:R7).
func TestGoldenLocked(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.DenyResources("services"))
	checkLocked(t, overviewAt(t, s, podinfoPage).line(t, "obj:_/Service/default/podinfo-podinfo"), "podinfo-podinfo")

	lists := newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances"))
	checkGoldens(t, lists, []goldenPage{{"installed-instances-locked", "/installed"}})
	body := lists.get(t, "/installed").body
	words := wordsOf(findByID(parsed(t, body), "list"))
	if !strings.Contains(words, "Module instances") || !strings.Contains(words, "locked") || strings.Contains(words, "Module packages") {
		t.Errorf("a forbidden instance list alone is not locked: %s", words)
	}
	if got := keysOf(appRows(t, body)); !slices.Equal(got, []string{"package/pkg/podinfo"}) {
		t.Errorf("beside the locked instances the list holds %q, want the package", got)
	}
}

func checkGoldens(t *testing.T, s *site, pages []goldenPage) {
	t.Helper()
	for _, p := range pages {
		t.Run(p.name, func(t *testing.T) {
			res := s.get(t, p.path)
			if res.status != http.StatusOK {
				t.Fatalf("GET %s = %d\n%s", p.path, res.status, res.body)
			}
			got := strings.TrimSpace(collapse(mainOf(res.body))) + "\n"
			golden := filepath.Join("testdata", "golden", p.name+".html")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("reading %s (run with -update to write it): %v", golden, err)
			}
			if got != string(want) {
				t.Errorf("GET %s differs from %s (run with -update after checking the diff):\n%s", p.path, golden, got)
			}
		})
	}
}

var blankLines = regexp.MustCompile(`\n[ \t]*\n+`)

// collapse removes the blank lines template actions leave, so goldens
// change only when the markup does.
func collapse(s string) string { return blankLines.ReplaceAllString(s, "\n") }

func between(s, from, to string) string {
	i := strings.Index(s, from)
	if i < 0 {
		return ""
	}
	j := strings.Index(s[i:], to)
	if j < 0 {
		return s[i:]
	}
	return s[i : i+j]
}

// mainOf returns the page's main element.
func mainOf(page string) string {
	i := strings.Index(page, "<main ")
	j := strings.LastIndex(page, "</main>")
	if i < 0 || j < i {
		return ""
	}
	return page[i : j+len("</main>")]
}

// TestEveryPageCarriesThePagePolicy: every page and fragment is served
// with the page policy, and no element carries an inline style, an inline
// script or an event-handler attribute.
func TestEveryPageCarriesThePagePolicy(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	pages := append([]goldenPage{{"not-found", "/nope"}}, f1Pages...)
	for _, p := range pages {
		res := s.get(t, p.path)
		if got := res.header.Get("Content-Security-Policy"); got != PagePolicy {
			t.Errorf("%s: Content-Security-Policy %q", p.path, got)
		}
		checkNoInlineCode(t, p.path, res.body)
	}
	if res := s.get(t, "/", anonymous); res.header.Get("Content-Security-Policy") != PagePolicy {
		t.Error("the sign-in page lacks the page policy")
	}
}

func checkNoInlineCode(t *testing.T, path, body string) {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(body))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		hasSrc := false
		for _, a := range tok.Attr {
			if msg := inlineCode(a); msg != "" {
				t.Errorf("%s: <%s> %s", path, tok.Data, msg)
			}
			hasSrc = hasSrc || a.Key == "src"
		}
		if (tok.Data == "script" && !hasSrc) || tok.Data == "style" {
			t.Errorf("%s: inline <%s>", path, tok.Data)
		}
	}
}

// inlineCode says what is wrong with an attribute under the page policy,
// or "".
func inlineCode(a html.Attribute) string {
	switch {
	case a.Key == "style":
		return "has an inline style"
	case strings.HasPrefix(a.Key, "hx-on"):
		return "has " + a.Key + ", which needs eval"
	case strings.HasPrefix(a.Key, "on"):
		return "has the event handler " + a.Key
	case a.Key == "hx-trigger" && strings.Contains(a.Val, "["):
		return "has a trigger filter, which needs eval"
	case a.Key == "src" && !strings.HasPrefix(a.Val, "/static/"):
		return "loads " + a.Val + " from outside the portal"
	}
	return ""
}

// TestAccessibilitySmoke: one h1 per page; every form control has a
// label; every button and box of a graph has an accessible name; no positive
// tabindex reorders focus.
func TestAccessibilitySmoke(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, p := range f1Pages {
		checkAccessible(t, p.path, s.get(t, p.path).body)
	}
}

func checkAccessible(t *testing.T, path, body string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	c := &a11y{t: t, path: path, labels: map[string]bool{}}
	c.walk(doc)
	c.finish()
}

// a11y collects what the accessibility smoke check needs from one page.
type a11y struct {
	t        *testing.T
	path     string
	labels   map[string]bool
	h1       int
	controls []*html.Node
}

func (c *a11y) walk(n *html.Node) {
	if n.Type == html.ElementNode {
		c.element(n)
	}
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		c.walk(k)
	}
}

func (c *a11y) element(n *html.Node) {
	switch n.Data {
	case "h1":
		c.h1++
	case "label":
		c.labels[attr(n, "for")] = true
	case "input", "select", "textarea":
		if attr(n, "type") != "hidden" {
			c.controls = append(c.controls, n)
		}
	case "button":
		if strings.TrimSpace(text(n)) == "" && attr(n, "aria-label") == "" {
			c.t.Errorf("%s: a button has no accessible name", c.path)
		}
	case "a":
		if hasClass(n, "node") && attr(n, "aria-label") == "" {
			c.t.Errorf("%s: graph node %s has no accessible name", c.path, attr(n, "href"))
		}
	}
	if ti := attr(n, "tabindex"); ti != "" && ti != "0" && ti != "-1" {
		c.t.Errorf("%s: tabindex %s reorders focus", c.path, ti)
	}
}

func (c *a11y) finish() {
	if c.h1 != 1 {
		c.t.Errorf("%s: %d h1 elements, want 1", c.path, c.h1)
	}
	for _, n := range c.controls {
		hasLabel := c.labels[attr(n, "id")] && attr(n, "id") != ""
		if !hasLabel && attr(n, "aria-label") == "" && (n.Parent == nil || n.Parent.Data != "label") {
			c.t.Errorf("%s: <%s name=%q> has no label", c.path, n.Data, attr(n, "name"))
		}
	}
}

func attr(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func text(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// TestPagesDeclareTheirTopics: each page names the stream topics its
// regions follow.
func TestPagesDeclareTheirTopics(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for path, want := range map[string]string{
		"/":                                    "platform instances events:platform events:registration:default.backup-provider events:registration:default.refused-claim-fixture",
		"/installed":                           "instances",
		"/installed?namespace=web":             "instances", // the lists are read for every namespace (installed-23)
		"/installed?namespace=Not_A_Label":     "instances",
		"/instances/default/podinfo":           "instance:default/podinfo events:instance:default/podinfo platform",
		"/packages/pkg/podinfo":                "package:pkg/podinfo events:package:pkg/podinfo platform",
		"/instances/default/podinfo?tab=graph": "instance:default/podinfo events:instance:default/podinfo",
		"/packages/pkg/podinfo?tab=graph":      "package:pkg/podinfo events:package:pkg/podinfo",
	} {
		body := s.get(t, path).body
		main := between(body, "<main ", ">")
		if got := between(main, `data-topics="`, `" `); got != `data-topics="`+want {
			t.Errorf("%s: %s, want topics %q", path, got, want)
		}
		if !strings.Contains(body, `sse-connect="/api/v1alpha1/clusters/default/stream?topics=`) {
			t.Errorf("%s: no stream on the body", path)
		}
		// The stream's expired event closes it for good and is shown.
		if !strings.Contains(body, `sse-close="expired"`) || !strings.Contains(body, "sse:expired") {
			t.Errorf("%s: the page does not stop its stream on expired", path)
		}
	}
}

// TestAPageFollowsOnlyWhatItsStreamHas: what a part of a page follows is a topic
// of the page, else it never learns of a change.
func TestAPageFollowsOnlyWhatItsStreamHas(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, page := range framed {
		main := findByID(parsed(t, s.get(t, page).body), "main")
		topics := strings.Fields(attr(main, "data-topics"))
		// A page that only tells something has nothing to follow.
		if len(topics) == 0 && page != "/nope" {
			t.Errorf("%s has no topics", page)
		}
		for _, n := range descendants(main, func(n *html.Node) bool { return hasAttr(n, "data-follow") }) {
			for _, topic := range strings.Fields(attr(n, "data-follow")) {
				if !slices.Contains(topics, topic) {
					t.Errorf("%s: #%s follows %s, which the page does not, only %q", page, attr(n, "id"), topic, topics)
				}
			}
		}
	}
}

// TestSignInWithoutASession: a page without the session is the sign-in
// page with 401, and asks for no review.
func TestSignInWithoutASession(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, path := range []string{"/", "/installed", "/instances/default/podinfo", "/providers", "/catalogs"} {
		res := s.get(t, path, anonymous)
		if res.status != http.StatusUnauthorized || !strings.Contains(res.body, "You are not signed in") {
			t.Errorf("GET %s without a session = %d", path, res.status)
		}
	}
}

// TestProblemsRenderAsRegions: a missing instance and an unknown address are
// not found, and a page is only read.
func TestProblemsRenderAsRegions(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	if res := s.get(t, "/instances/default/nope"); res.status != http.StatusNotFound || !strings.Contains(res.body, "Not found.") {
		t.Errorf("missing instance = %d", res.status)
	}
	if res := s.get(t, "/nope"); res.status != http.StatusNotFound {
		t.Errorf("unknown page = %d", res.status)
	}
	if res := s.get(t, "/", func(r *http.Request) { r.Method = http.MethodPost }); res.status != http.StatusMethodNotAllowed {
		t.Errorf("POST / = %d", res.status)
	}
}

// TestYAMLHidesWhatIsNeverServed: the YAML view carries the pod template
// but no managed fields, last-applied annotation or values.
func TestYAMLHidesWhatIsNeverServed(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	body := s.get(t, "/instances/default/podinfo?view=yaml&node="+url.QueryEscape("obj:apps/Deployment/default/podinfo-podinfo")).body
	if !strings.Contains(body, "template:") {
		t.Error("the YAML lacks the pod template")
	}
	for _, never := range []string{"managedFields", "last-applied-configuration", "values:"} {
		if strings.Contains(body, never) {
			t.Errorf("the YAML carries %s", never)
		}
	}
}

// TestUnknownValuesReadUnknown (portal:D2:R3).
func TestUnknownValuesReadUnknown(t *testing.T) {
	cases := []badge{
		appliedBadge(v1Reconcile("Exploded")),
		stateBadge("Glowing"),
		verdictBadge("Maybe"),
	}
	for _, b := range cases {
		if b.Text != "unknown" || !strings.HasSuffix(b.Class, "-unknown") || b.Title == "" {
			t.Errorf("badge %+v, want unknown with the raw value as its title", b)
		}
	}
}

// TestStaticAssetsAreServed: the page's assets come from the binary.
func TestStaticAssetsAreServed(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	err := fs.WalkDir(staticFS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if res := s.get(t, "/"+p, anonymous); res.status != http.StatusOK {
			t.Errorf("GET /%s = %d", p, res.status)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func v1Reconcile(state string) v1.Reconcile { return v1.Reconcile{State: state} }

// onlyInDefault is a caller who may use the named resources in the namespace
// default only (a RoleBinding there) and everything else everywhere.
func onlyInDefault(resources ...string) apitest.Rule {
	return func(_ string, ra authorizationv1.ResourceAttributes) bool {
		return !slices.Contains(resources, ra.Resource) || ra.Namespace == "default"
	}
}

var countRE = regexp.MustCompile(` \((\d+)\)$`)

// installedForm reads the filter form of Installed: the options of each
// select as "value|text", the values offered beside each text field, and what
// the head says about how many there are.
func installedForm(t *testing.T, body string) (selects, lists map[string][]string, shown string) {
	t.Helper()
	form := installedFormOf(t, body)
	selects, lists = map[string][]string{}, map[string][]string{}
	for _, n := range descendants(form, isTag("select")) {
		for _, o := range descendants(n, isTag("option")) {
			selects[attr(n, "name")] = append(selects[attr(n, "name")], attr(o, "value")+"|"+wordsOf(o))
		}
	}
	for _, n := range descendants(form, isTag("input")) {
		for _, o := range descendants(findByID(form, attr(n, "list")), isTag("option")) {
			lists[attr(n, "name")] = append(lists[attr(n, "name")], attr(o, "value"))
		}
	}
	return selects, lists, headCount(t, body)
}

// optionValues are the values of "value|text" options.
func optionValues(opts []string) []string {
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		v, _, _ := strings.Cut(o, "|")
		out = append(out, v)
	}
	return out
}

// checkCountsInside fails for any option count above total: a count that
// large includes a row outside the namespace.
func checkCountsInside(t *testing.T, selects map[string][]string, total int) {
	t.Helper()
	for name, opts := range selects {
		for _, o := range opts {
			if m := countRE.FindStringSubmatch(o); m != nil {
				if n, _ := strconv.Atoi(m[1]); n > total {
					t.Errorf("%s option %q counts %d rows, more than the %d in default", name, o, n, total)
				}
			}
		}
	}
}

// checkDefaultOnly asserts what a reader who may list only in default sees
// on /installed?namespace=default (cases 1 and 2).
func checkDefaultOnly(t *testing.T, s *site) {
	t.Helper()
	res := s.get(t, "/installed?namespace=default")
	selects, lists, shown := installedForm(t, res.body)
	if !strings.HasPrefix(shown, "3 of 3") {
		t.Errorf("the head says %q; want 3 of 3", shown)
	}
	if got := attr(findByID(parsed(t, res.body), "shown"), "data-follow"); got != "instances:default" {
		t.Errorf("the count follows %q; want instances:default", got)
	}
	checkCountsInside(t, selects, 3)
	if got, want := selects["kind"], []string{"instance|Instance (3)", "package|Package (0)"}; len(got) != 4 || !slices.Equal(got[1:3], want) {
		t.Errorf("kind options = %q; want %q in them", got, want)
	}
	if got := lists["namespace"]; !slices.Equal(got, []string{"default"}) {
		t.Errorf("namespace choices = %q; want default only", got)
	}
	if _, isSelect := selects["namespace"]; isSelect {
		t.Error("the namespace is a select; a reader who may list one namespace must be able to type another")
	}
	uses := optionValues(selects["uses"])
	for _, outside := range []string{"resources/crds", "resources/namespaces", "resources/mutating-webhooks", "resources/role@", "traits/workload-identity"} {
		if slices.ContainsFunc(uses, func(u string) bool { return strings.Contains(u, outside) }) {
			t.Errorf("the Uses options hold %s, which only rows outside default use: %q", outside, uses)
		}
	}
	for _, row := range appRows(t, res.body) {
		if !strings.Contains(row.key, "/default/") {
			t.Errorf("the list holds %s, outside default", row.key)
		}
	}
}

// checkUsesAreTheRowsContracts is case 4: the Uses choices are the union of
// the readable instances' renderContracts, so no blueprint name appears.
func checkUsesAreTheRowsContracts(t *testing.T, s *site) {
	t.Helper()
	var doc v1.InstanceList
	if err := json.Unmarshal([]byte(s.get(t, defaultAPIBase+"/instances").body), &doc); err != nil {
		t.Fatal(err)
	}
	var want []string
	for i := range doc.Items {
		for _, c := range doc.Items[i].RenderContracts {
			if !slices.Contains(want, c) {
				want = append(want, c)
			}
		}
	}
	slices.Sort(want)
	selects, _, _ := installedForm(t, s.get(t, "/installed").body)
	got := optionValues(selects["uses"])
	if len(got) > 0 {
		got = got[1:] // after the empty choice
	}
	if !slices.Equal(got, want) {
		t.Errorf("Uses choices = %q; want the union of the rows' renderContracts %q", got, want)
	}
	for _, c := range got {
		if strings.Contains(c, "/blueprints/") {
			t.Errorf("the Uses options hold a blueprint: %s", c)
		}
	}
}

// TestInstalledCountsFollowTheCallersNamespaces (SR8, portal:D14:R7,
// portal:D7:R2): a number on the Installed form is a count over rows the
// caller may list. The read API returns nothing outside a granted
// namespace, so no choice or count can include a row outside it; the page
// keeps both kinds to the filtered namespace where one kind is read there.
func TestInstalledCountsFollowTheCallersNamespaces(t *testing.T) {
	f1 := apitest.F1(t)
	t.Run("case 1: instances and packages in default only", func(t *testing.T) {
		checkDefaultOnly(t, newSite(t, f1, onlyInDefault("moduleinstances", "modulepackages")))
	})
	t.Run("case 2: instances everywhere, packages in default only", func(t *testing.T) {
		checkDefaultOnly(t, newSite(t, f1, onlyInDefault("modulepackages")))
	})
	t.Run("case 3: a reader who may list everywhere", func(t *testing.T) {
		s := newSite(t, f1, apitest.AllowAll)
		selects, _, shown := installedForm(t, s.get(t, "/installed?namespace=default").body)
		if shown != "3 of 7" {
			t.Errorf("the head says %q; want 3 of 7", shown)
		}
		want := []string{"cert-manager|cert-manager (1)", "default|default (3)", "opm-system|opm-system (1)", "pkg|pkg (1)", "web|web (1)"}
		if got := selects["namespace"]; len(got) != 6 || !slices.Equal(got[1:], want) {
			t.Errorf("namespace options = %q; want %q", selects["namespace"], want)
		}
		if !slices.ContainsFunc(selects["uses"], func(u string) bool { return strings.Contains(u, "resources/crds") }) {
			t.Error("the Uses options leave out a contract that a row outside default uses")
		}
	})
	t.Run("case 4: the Uses choices are the contracts of the readable rows", func(t *testing.T) {
		checkUsesAreTheRowsContracts(t, newSite(t, f1, apitest.AllowAll))
	})
}

// TestInstalledTotalCoversEveryNamespace (installed-23): with the caller
// allowed everywhere, a namespace filter narrows the rows and not the total.
func TestInstalledTotalCoversEveryNamespace(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	_, _, shown := installedForm(t, s.get(t, "/installed?namespace=default").body)
	if shown != "3 of 7" {
		t.Errorf("the head says %q; want 3 of 7", shown)
	}
	// The namespace-only reader reads each kind in the namespace asked and
	// follows its stream; the others follow every namespace.
	ns := newSite(t, apitest.F1(t), onlyInDefault("moduleinstances", "modulepackages"))
	if body := ns.get(t, "/installed?namespace=default").body; !strings.Contains(body, `data-topics="instances:default"`) {
		t.Error("the scoped fallback does not follow instances:default")
	}
	// Both lists locked for every namespace and no namespace named: both
	// render locked, the namespace is a field to type into, and no option
	// count stands for a locked list.
	res := ns.get(t, "/installed")
	selects, lists, _ := installedForm(t, res.body)
	if _, isSelect := selects["namespace"]; isSelect || len(lists["namespace"]) != 0 {
		t.Errorf("namespace = select %v, datalist %v; want a text field and no names read", selects["namespace"], lists["namespace"])
	}
	if got := selects["kind"]; len(got) != 4 || !slices.Equal(got[1:3], []string{"instance|Instance (locked)", "package|Package (locked)"}) {
		t.Errorf("kind options = %q; want both kinds locked with no count", got)
	}
	// Nor does a count stand for a state, a provider or who manages an app:
	// with neither list read, "(0)" would say nothing is wrong (portal:D14:R7).
	for _, name := range []string{"state", "kind", "owner"} {
		for _, o := range selects[name] {
			if strings.Contains(o, "(0)") {
				t.Errorf("%s option %q carries a zero count for a list the caller may not read", name, o)
			}
		}
	}
	list := wordsOf(findByID(parsed(t, res.body), "list"))
	if !strings.Contains(list, "Module instances") || !strings.Contains(list, "Module packages") || strings.Count(list, "locked") < 2 {
		t.Errorf("want both kinds rendered locked: %s", list)
	}
}

// TestInstalledPackageSourceIsAModule (installed-26, installed-19): the
// module filter offers a package's source string and matches it, no note
// says packages are excluded, and search matches the kind word and the
// source.
func TestInstalledPackageSourceIsAModule(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	const source = "OCIRepository pkg/podinfo-release"
	res := s.get(t, "/installed?module="+url.QueryEscape(source))
	main := mainOf(res.body)
	if got := keysOf(appRows(t, res.body)); !slices.Equal(got, []string{"package/pkg/podinfo"}) {
		t.Errorf("module=%s lists %v; want the package only", source, got)
	}
	if strings.Contains(main, "records a source, not a module") || strings.Contains(main, "Packages are not included") {
		t.Error("a note still says packages are left out of the module filter")
	}
	selects, _, _ := installedForm(t, res.body)
	if !slices.Contains(selects["module"], source+"|"+source+" (1)") {
		t.Errorf("module options = %q; want the package's source with its count", selects["module"])
	}
	for q, want := range map[string][]string{
		"package":        {"package/pkg/podinfo"},
		"ocirepository":  {"package/pkg/podinfo"},
		"pkg/podinfo-re": {"package/pkg/podinfo"},
	} {
		if got := listed(t, s, "/installed?q="+url.QueryEscape(q)); !slices.Equal(got, want) {
			t.Errorf("q=%s lists %v; want %v", q, got, want)
		}
	}
}

// TestInstalledRowsNameTheirSource: a package without a recorded revision says
// so and shows no empty path, a healthy provider is only a provider, and a
// search without a match offers to clear the filters in the browser too.
func TestInstalledRowsNameTheirSource(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	words := map[string]string{}
	for _, r := range appRows(t, s.get(t, "/installed").body) {
		words[r.key] = wordsOf(r.node)
	}
	if got := words["package/pkg/podinfo"]; !strings.Contains(got, "OCIRepository pkg/podinfo-release") || !strings.Contains(got, "no revision recorded") || strings.Contains(got, "path") {
		t.Errorf("the row of the package reads %q", got)
	}
	if got := words["instance/default/backup-provider"]; !strings.Contains(got, "default provider") {
		t.Errorf("the row of the provider reads %q, want \"provider\" beside its namespace", got)
	}
	none := findByID(parsed(t, s.get(t, "/installed?q=zzz").body), "list")
	if firstNode(none, func(n *html.Node) bool {
		return attr(n, "data-clear-filters") == "installed" && attr(n, "href") == "/installed"
	}) == nil {
		t.Error("the empty list offers nothing that also clears the filters the browser keeps")
	}
}

// TestInstalledRowOfAPackageWithARevision (installed-15): a package that
// recorded a source artifact shows the digest as sha256 and its first eight
// hex characters, the revision in the title, and its path when it has one.
func TestInstalledRowOfAPackageWithARevision(t *testing.T) {
	row := packageRow(&v1.PackageSummary{
		Ref: v1.ObjectRef{Namespace: "pkg", Name: "x"}, Path: "./deploy",
		Source:         v1.SourceRef{Kind: "OCIRepository", Name: "x-release"},
		SourceArtifact: &v1.SourceArtifact{Revision: "v1.2.3@sha256:abcdef0123456789", Digest: "sha256:abcdef0123456789"},
	})
	if got := row.Revision(); got.Text != "sha256:abcdef01" || got.Title != "v1.2.3@sha256:abcdef0123456789" {
		t.Errorf("revision line = %+v", got)
	}
	if !row.ShowPath() {
		t.Error("a path other than . is not shown")
	}
	row.Path = "."
	if row.ShowPath() {
		t.Error("the path . is shown")
	}
	row.SourceArtifact = &v1.SourceArtifact{Revision: "main@sha1:aa"}
	if got := row.Revision(); got.Text != "main@sha1:aa" {
		t.Errorf("a revision with no digest reads %+v", got)
	}
}

// TestPlatformNamesTheControllerVersion: the version the Platform's
// status.controllerVersion records reaches the API document, the platform
// graph's platform node and the page. The value differs
// from the one the F1 capture holds, so the test proves which field is read.
func TestPlatformNamesTheControllerVersion(t *testing.T) {
	const want = "v1.0.0-beta.99"
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() == "Platform" {
			if err := unstructured.SetNestedField(o.Object, want, "status", "controllerVersion"); err != nil {
				t.Fatal(err)
			}
		}
	}
	s := newSite(t, objs, apitest.AllowAll)
	res := s.get(t, defaultAPIBase+"/platform")
	var doc v1.Platform
	if err := json.Unmarshal([]byte(res.body), &doc); res.status != http.StatusOK || err != nil {
		t.Fatalf("platform document: status %d, %v", res.status, err)
	}
	if doc.ControllerVersion != want {
		t.Errorf("platform document controllerVersion = %q, want %s", doc.ControllerVersion, want)
	}
	res = s.get(t, defaultAPIBase+"/platform/graph")
	var g v1.Graph
	if err := json.Unmarshal([]byte(res.body), &g); res.status != http.StatusOK || err != nil {
		t.Fatalf("platform graph: status %d, %v", res.status, err)
	}
	var got []string
	for _, n := range g.Nodes {
		if n.Platform != nil {
			got = append(got, n.Platform.ControllerVersion)
		}
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("platform graph platform controllerVersion = %q, want one node with %s", got, want)
	}
	if main := mainOf(s.get(t, "/").body); !strings.Contains(main, `<dt>Controller</dt><dd class="mono">`+want+`</dd>`) {
		t.Errorf("the platform page does not name the controller version:\n%s", main)
	}
}

// TestUnknownOwnerIsShownAsWritten: a spec.owner the portal does not know,
// here the value the CRD of an earlier release allowed, reaches the API
// document as written and the pages mark it unknown. It never reads as the
// controller.
func TestUnknownOwnerIsShownAsWritten(t *testing.T) {
	const old = "operator"
	objs := apitest.F1(t)
	found := false
	for _, o := range objs {
		if o.GetKind() == "ModuleInstance" && o.GetNamespace() == "default" && o.GetName() == "podinfo" {
			if err := unstructured.SetNestedField(o.Object, old, "spec", "owner"); err != nil {
				t.Fatal(err)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("F1 holds no ModuleInstance default/podinfo")
	}
	s := newSite(t, objs, apitest.AllowAll)
	res := s.get(t, defaultAPIBase+"/instances/default/podinfo")
	var doc v1.Instance
	if err := json.Unmarshal([]byte(res.body), &doc); res.status != http.StatusOK || err != nil {
		t.Fatalf("instance document: status %d, %v", res.status, err)
	}
	if doc.Owner != old {
		t.Errorf("instance document owner = %q, want %q as written", doc.Owner, old)
	}
	// Neither choice of "Managed by" claims it.
	for _, owner := range []string{"controller", "cli"} {
		if got := listed(t, s, "/installed?namespace=default&owner="+owner); slices.Contains(got, "instance/default/podinfo") {
			t.Errorf("an unknown owner is listed as managed by the %s", owner)
		}
	}
	about := findByID(parsed(t, s.get(t, "/instances/default/podinfo").body), "about")
	if words := wordsOf(about); !strings.Contains(words, old) || !strings.Contains(words, "not known") || strings.Contains(words, "the controller") {
		t.Errorf("the page does not mark the owner unknown as written: %s", words)
	}
}
