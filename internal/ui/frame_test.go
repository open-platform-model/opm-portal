package ui

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the frame with the side: its parts, the two menus, and how
// the browser moves between its pages.

// framed are the pages that stand in the frame with the side.
var framed = append([]string{
	"/", "/?eresource=platform", "/installed", "/installed?state=wrong",
	"/instances/default/podinfo", "/instances/default/podinfo?tab=overview", "/packages/pkg/podinfo",
	"/instances/default/podinfo?tab=graph", "/packages/pkg/podinfo?tab=graph", "/packages/pkg/podinfo?tab=conditions", "/nope",
}, tabPages...)

const failedCluster = `{"type":"about:blank","title":"Unavailable","status":503,"code":"upstream_unavailable"}`

// withCluster serves F1 with this answer for the Cluster document.
func withCluster(t *testing.T, status int, doc string) *site {
	t.Helper()
	return mount(t, clusterAs(apitest.New(t, apitest.F1(t), apitest.AllowAll), status, doc))
}

// sideOf is the side of the page at /installed.
func sideOf(t *testing.T, s *site) (doc, side *html.Node) {
	t.Helper()
	res := s.get(t, "/installed")
	if res.status != http.StatusOK {
		t.Fatalf("GET /installed = %d", res.status)
	}
	doc = parsed(t, res.body)
	side = findByID(doc, "nav")
	if side == nil || side.Data != "nav" || !hasClass(side, "side") {
		t.Fatal("the page has no nav.side#nav")
	}
	return doc, side
}

// menuOf is a menu of the side: what is always seen, and what opens.
func menuOf(t *testing.T, side *html.Node, id string) (closed, menu *html.Node) {
	t.Helper()
	d := findByID(side, id)
	if d == nil || d.Data != "details" {
		t.Fatalf("the side has no details#%s", id)
	}
	closed, menu = firstNode(d, isTag("summary")), firstNode(d, withClass("menu"))
	if closed == nil || menu == nil {
		t.Fatalf("#%s has no summary or no .menu", id)
	}
	if hasAttr(d, "open") {
		t.Errorf("#%s is open when the page comes", id)
	}
	return closed, menu
}

// TestTheFrameHasItsParts: a side, the main part with the line of a lost
// stream before the page, and a bar for the phone, in the theme Graphite.
func TestTheFrameHasItsParts(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, path := range framed {
		doc := parsed(t, s.get(t, path).body)
		root := firstNode(doc, isTag("html"))
		if attr(root, "data-theme") != "graphite" || attr(root, "data-context") != apitest.Context || hasAttr(root, "data-mode") {
			t.Errorf("%s: the root has the theme %q, the context %q and a mode %v", path, attr(root, "data-theme"), attr(root, "data-context"), hasAttr(root, "data-mode"))
		}
		if !checkParts(t, path, doc) {
			continue
		}
		if inner := descendants(doc, func(n *html.Node) bool { return isPart(n, "#region-banner") || isPart(n, "#main") }); attr(inner[0], "id") != "region-banner" {
			t.Errorf("%s: the banner does not stand before the page", path)
		}
		if side, bar := attr(partOf(doc, "#nav"), "aria-label"), attr(partOf(doc, "#nav-bar"), "aria-label"); side == "" || bar == "" || side == bar {
			t.Errorf("%s: the side is named %q and the bar %q, want two names that differ", path, side, bar)
		}
		if partOf(doc, ".masthead") != nil {
			t.Errorf("%s: the old header is still there", path)
		}
	}
}

// checkParts says whether the frame has each part where it belongs.
func checkParts(t *testing.T, path string, doc *html.Node) bool {
	t.Helper()
	all := true
	// Each part, and the part that holds it.
	for _, p := range [][2]string{{".side", ".shell"}, {".main", ".shell"}, {"#region-banner", ".main"}, {"#main", ".main"}, {"#nav", ".side"}, {"#nav-bar", ".bar"}} {
		part := partOf(doc, p[0])
		if part == nil || !insideOf(part, p[1]) {
			t.Errorf("%s: the frame has no %s in %s", path, p[0], p[1])
			all = false
		}
		// A refresh replaces what is inside the page.
		if part != nil && p[0] != "#main" && insideOf(part, "#main") {
			t.Errorf("%s: %s is inside the page", path, p[0])
		}
	}
	return all
}

// partOf is the first element for ".class" or "#id", or nil.
func partOf(doc *html.Node, name string) *html.Node {
	return firstNode(doc, func(n *html.Node) bool { return isPart(n, name) })
}

func isPart(n *html.Node, name string) bool {
	if id, ok := strings.CutPrefix(name, "#"); ok {
		return attr(n, "id") == id
	}
	return hasClass(n, strings.TrimPrefix(name, "."))
}

// insideOf says whether n is the named part, or stands in it.
func insideOf(n *html.Node, name string) bool {
	for ; n != nil; n = n.Parent {
		if isPart(n, name) {
			return true
		}
	}
	return false
}

// TestTheSideMarksTheOpenPage: the side and the bar lead to the same pages in
// the same order, and both mark the one that is open. The page of a catalog
// belongs to Catalogs, and an app to Installed.
func TestTheSideMarksTheOpenPage(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	pages := [][2]string{{"Home", "/"}, {"Installed", "/installed"}, {"Providers", "/providers"}, {"Catalogs", "/catalogs"}}
	for page, open := range map[string]string{
		"/": "Home", "/?eresource=platform": "Home",
		"/installed": "Installed", podinfoPage: "Installed", providerPage + "?tab=provider": "Installed",
		"/providers": "Providers", "/providers?pstatus=refused": "Providers",
		"/catalogs": "Catalogs", catalogPage(opmCatalog): "Catalogs", catalogPage(opmCatalog) + "&tab=users": "Catalogs",
	} {
		doc := parsed(t, s.get(t, page).body)
		for name, nav := range map[string]*html.Node{"side": findByID(doc, "nav"), "bar": findByID(doc, "nav-bar")} {
			var got [][2]string
			marked := ""
			for _, a := range descendants(nav, func(n *html.Node) bool { return n.Data == "a" && !insideOf(n, ".menu") }) {
				// A number can stand behind the name.
				label := strings.TrimSpace(strings.TrimSuffix(wordsOf(a), wordsOf(firstNode(a, withClass("count")))))
				if p := [2]string{label, attr(a, "href")}; slices.Contains(pages, p) {
					got = append(got, p)
				}
				if attr(a, "aria-current") == "page" {
					marked += label
				}
			}
			if !slices.Equal(got, pages) {
				t.Errorf("%s: the %s leads to %q, want %q", page, name, got, pages)
			}
			if marked != open {
				t.Errorf("%s: the %s marks %q, want %q", page, name, marked, open)
			}
		}
	}
	_, side := sideOf(t, s)
	if !strings.Contains(wordsOf(side)+namesOf(side), "OPM Portal") {
		t.Error("the side does not say the name of the portal")
	}
	if got := namesOf(partOf(side, ".logo")); strings.Contains(got, "Platform") {
		t.Errorf("the name of the portal leads to %q, want Home", got)
	}
}

// TestTheSideNamesTheClusterAndTheReader: on F1, without a menu open.
func TestTheSideNamesTheClusterAndTheReader(t *testing.T) {
	_, side := sideOf(t, newSite(t, apitest.F1(t), apitest.AllowAll))
	cluster, _ := menuOf(t, side, "cluster-menu")
	if got := wordsOf(cluster); !strings.Contains(got, apitest.Context) {
		t.Errorf("the menu of the cluster reads %q, want the context in it", got)
	}
	you, _ := menuOf(t, side, "you-menu")
	if got := wordsOf(you); !strings.Contains(got, "Reads as alice") {
		t.Errorf("the menu of the reader reads %q, want \"Reads as alice\" in it", got)
	}
}

// TestTheMenuOfTheCluster: each fact stands with its name. The cluster entry
// stands there only when its name says more than the context, and what no
// document carries reads "Not known".
func TestTheMenuOfTheCluster(t *testing.T) {
	const version = "Kubernetes v1.36.1"
	for name, tc := range map[string]struct {
		site      func(*testing.T) *site
		closed    string
		has, lack []string
	}{
		"F1": {
			func(t *testing.T) *site { return newSite(t, apitest.F1(t), apitest.AllowAll) },
			apitest.Context,
			[]string{"Context " + apitest.Context, version, "Controller v1.0.0-beta.9"},
			[]string{"Cluster ", "Not known"},
		},
		"an entry with another name": {
			func(t *testing.T) *site {
				return mount(t, apitest.NewWithCluster(t, apitest.F1(t), apitest.AllowAll, "admin@prod-east", "prod-east"))
			},
			"admin@prod-east",
			[]string{"Context admin@prod-east", "Cluster prod-east", version},
			[]string{"Not known"},
		},
		"no context": {
			func(t *testing.T) *site {
				return withCluster(t, http.StatusOK, clusterDoc(t, "", "prod-east"))
			},
			"Not known",
			[]string{"Context Not known", "Cluster prod-east", version},
			nil,
		},
		"in a Pod": {
			func(t *testing.T) *site { return newInClusterSite(t, apitest.F1(t), apitest.AllowAll) },
			"in cluster",
			[]string{"Controller v1.0.0-beta.9"},
			[]string{"Cluster ", apitest.Context},
		},
		"no version": {
			func(t *testing.T) *site {
				return withCluster(t, http.StatusOK, strings.Replace(clusterDoc(t, "dev", ""), `"kubernetesVersion":"v1.36.1",`, "", 1))
			},
			"dev",
			[]string{"Context dev", "Kubernetes Not known", "Controller v1.0.0-beta.9"},
			[]string{"v1.36.1"},
		},
		"the document fails": {
			func(t *testing.T) *site { return withCluster(t, http.StatusServiceUnavailable, failedCluster) },
			"Not known",
			[]string{"Kubernetes Not known"},
			[]string{"v1.36.1", apitest.Context},
		},
		"the Platform may not be read": {
			func(t *testing.T) *site { return newSite(t, apitest.F1(t), apitest.DenyResources("platforms")) },
			apitest.Context,
			[]string{"Context " + apitest.Context, version, "Controller Not known"},
			[]string{"v1.0.0-beta.9"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, side := sideOf(t, tc.site(t))
			closed, menu := menuOf(t, side, "cluster-menu")
			if got := wordsOf(closed); !strings.Contains(got, tc.closed) {
				t.Errorf("the side reads %q, want %q in it", got, tc.closed)
			}
			got := wordsOf(menu)
			for _, want := range tc.has {
				if !strings.Contains(got, want) {
					t.Errorf("the menu reads %q, want %q in it", got, want)
				}
			}
			for _, bad := range tc.lack {
				if strings.Contains(got+" ", bad) {
					t.Errorf("the menu reads %q, and %q should not be in it", got, bad)
				}
			}
		})
	}
}

// TestTheFrameWithoutTheClusterDocument: the page and its navigation still
// come, the reader reads "Not known", and the browser learns no context, so
// it remembers no filters.
func TestTheFrameWithoutTheClusterDocument(t *testing.T) {
	s := withCluster(t, http.StatusServiceUnavailable, failedCluster)
	doc, side := sideOf(t, s)
	if n := len(appRows(t, s.get(t, "/installed").body)); n != 7 {
		t.Errorf("the page lists %d apps, want all 7", n)
	}
	you, _ := menuOf(t, side, "you-menu")
	if got := wordsOf(you); !strings.Contains(got, "Reads as Not known") {
		t.Errorf("the reader reads %q", got)
	}
	if hasAttr(firstNode(doc, isTag("html")), "data-context") {
		t.Error("a page without the Cluster document names a context")
	}
	if firstNode(side, func(n *html.Node) bool { return attr(n, "href") == "/installed" }) == nil {
		t.Error("the side has no pages")
	}
}

// TestTheContextThatTheBrowserKeysItsFiltersBy: the one of the kubeconfig, one
// word for a portal in a cluster, and none where no context is known.
func TestTheContextThatTheBrowserKeysItsFiltersBy(t *testing.T) {
	for name, tc := range map[string]struct {
		s    *site
		want string
	}{
		"another cluster entry": {mount(t, apitest.NewWithCluster(t, apitest.F1(t), apitest.AllowAll, apitest.Context, "prod-east")), apitest.Context},
		"in a Pod":              {newInClusterSite(t, apitest.F1(t), apitest.AllowAll), "in-cluster"},
		"no context":            {withCluster(t, http.StatusOK, clusterDoc(t, "", "prod-east")), ""},
	} {
		for _, page := range []string{"/", "/installed"} {
			if got := attr(firstNode(parsed(t, tc.s.get(t, page).body), isTag("html")), "data-context"); got != tc.want {
				t.Errorf("%s: %s has the context %q, want %q", name, page, got, tc.want)
			}
		}
	}
}

// TestTheMenuOfTheReader: what the portal may do, the way to the read API,
// and the three choices of the mode, one of them pressed.
func TestTheMenuOfTheReader(t *testing.T) {
	_, side := sideOf(t, newSite(t, apitest.F1(t), apitest.AllowAll))
	_, menu := menuOf(t, side, "you-menu")
	got := wordsOf(menu)
	for _, want := range []string{"rights of alice", "changes nothing"} {
		if !strings.Contains(got, want) {
			t.Errorf("the menu reads %q, want %q in it", got, want)
		}
	}
	if firstNode(menu, func(n *html.Node) bool { return n.Data == "a" && strings.HasPrefix(attr(n, "href"), "/api/v1alpha1") }) == nil {
		t.Error("the menu does not lead to the read API")
	}
	buttons := descendants(menu, func(n *html.Node) bool { return hasAttr(n, "data-theme-choice") })
	choices, pressed := make([]string, 0, len(buttons)), make([]string, 0, 1)
	for _, b := range buttons {
		if b.Data != "button" || attr(b, "type") != "button" {
			t.Errorf("the choice %q is no button", wordsOf(b))
		}
		choices = append(choices, attr(b, "data-theme-choice")+" "+wordsOf(b))
		if attr(b, "aria-pressed") == "true" {
			pressed = append(pressed, attr(b, "data-theme-choice"))
		} else if attr(b, "aria-pressed") != "false" {
			t.Errorf("the choice %q does not say whether it is pressed", wordsOf(b))
		}
	}
	if want := []string{"light Light", "dark Dark", "system As the computer"}; !slices.Equal(choices, want) {
		t.Errorf("the choices are %q, want %q", choices, want)
	}
	if !slices.Equal(pressed, []string{"system"}) {
		t.Errorf("%q is pressed when the page comes, want system alone", pressed)
	}
}

// TestTheFrameEscapesNames: a name of a kubeconfig or of the cluster is text.
func TestTheFrameEscapesNames(t *testing.T) {
	const hostile = `<img src=x onerror=alert(1)>`
	doc := strings.Replace(clusterDoc(t, hostile, `"><script>x</script>`), `"alice"`, `"\u003cb\u003eeve"`, 1)
	s := withCluster(t, http.StatusOK, doc)
	page, side := sideOf(t, s)
	if firstNode(page, func(n *html.Node) bool { return attr(n, "src") == "x" || hasAttr(n, "onerror") }) != nil ||
		firstNode(side, func(n *html.Node) bool { return n.Data == "script" || n.Data == "b" && wordsOf(n) == "eve" }) != nil {
		t.Error("a name became markup")
	}
	closed, _ := menuOf(t, side, "cluster-menu")
	if !strings.Contains(wordsOf(closed), hostile) {
		t.Errorf("the side does not show the name as text: %q", wordsOf(closed))
	}
	checkNoInlineCode(t, "/installed", s.get(t, "/installed").body)
}

// TestTheLineOfALostStream: hidden when the page comes, no live region and
// no role, with a link that loads the page whole.
func TestTheLineOfALostStream(t *testing.T) {
	doc, _ := sideOf(t, newSite(t, apitest.F1(t), apitest.AllowAll))
	banner := findByID(doc, "region-banner")
	if banner == nil || !hasAttr(banner, "hidden") {
		t.Fatal("there is no hidden line for a lost stream")
	}
	for _, n := range append([]*html.Node{banner}, descendants(banner, func(*html.Node) bool { return true })...) {
		if live := attr(n, "aria-live"); hasAttr(n, "role") || (live != "" && live != "off") {
			t.Errorf("the line speaks: <%s> has the role %q and aria-live %q", n.Data, attr(n, "role"), live)
		}
	}
	if a := firstNode(banner, isTag("a")); a == nil || wordsOf(a) != "Reload" || attr(a, "hx-boost") != "false" {
		t.Error("the line has no Reload link that loads the whole page")
	}
}

// TestTheLiveMarkIsTheOneStatusRegion: outside the page, with a note of its
// own, and the page hears the heartbeat that it tells the time of.
func TestTheLiveMarkIsTheOneStatusRegion(t *testing.T) {
	doc, _ := sideOf(t, newSite(t, apitest.F1(t), apitest.AllowAll))
	status := descendants(doc, func(n *html.Node) bool { return attr(n, "role") == "status" })
	if len(status) != 1 || !strings.HasPrefix(wordsOf(status[0]), "Not live") {
		t.Fatalf("the frame has %d status regions, want the one of the live mark, which starts with \"Not live\"", len(status))
	}
	if main := findByID(doc, "main"); main != nil && firstNode(main, func(n *html.Node) bool { return attr(n, "role") == "status" }) != nil {
		t.Error("the live mark is inside the page, where a refresh would write it")
	}
	// A count that changed is read on its own, not with the words of the stream.
	if attr(status[0], "aria-live") != "polite" || attr(status[0], "aria-atomic") != "false" || firstNode(status[0], withClass("live-note")) == nil {
		t.Error("the live mark has no note of its own, or is read whole")
	}
	// The page notes the time of each heartbeat.
	if hook := findByID(doc, "stream-events"); !strings.Contains(attr(hook, "hx-trigger"), "sse:heartbeat") {
		t.Error("the page does not hear the heartbeat of the stream")
	}
}

// stylesheets are the stylesheets of a page in order.
func stylesheets(t *testing.T, body string) []string {
	t.Helper()
	links := descendants(parsed(t, body), func(n *html.Node) bool { return n.Data == "link" && attr(n, "rel") == "stylesheet" })
	out := make([]string, 0, len(links))
	for _, l := range links {
		out = append(out, attr(l, "href"))
	}
	return out
}

// TestEveryPageHasTheStylesheets: Loom's and then the portal's, after the
// script that sets the mode, and no page has another. The files are served.
func TestEveryPageHasTheStylesheets(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	loom := []string{"/static/vendor/loom/loom.css", "/static/portal.css"}
	for _, path := range framed {
		body := s.get(t, path).body
		if got := stylesheets(t, body); !slices.Equal(got, loom) {
			t.Errorf("%s loads %q, want %q", path, got, loom)
		}
		if prefs, css := strings.Index(body, `src="/static/prefs.js"`), strings.Index(body, `rel="stylesheet"`); prefs < 0 || prefs > css {
			t.Errorf("%s: the mode is not set before the stylesheets", path)
		}
	}
	for _, path := range loom {
		if res := s.get(t, path); res.status != http.StatusOK || !strings.HasPrefix(res.header.Get("Content-Type"), "text/css") {
			t.Errorf("GET %s = %d %s", path, res.status, res.header.Get("Content-Type"))
		}
	}
}

// boostedFrom is a press on a link of the page that stands at path, as the
// script of that page sends it.
func boostedFrom(t *testing.T, s *site, path string) func(*http.Request) {
	t.Helper()
	body := firstNode(parsed(t, s.get(t, path).body), isTag("body"))
	frame := attr(body, "data-frame")
	if frame == "" {
		t.Fatalf("the page at %s does not name its frame", path)
	}
	return func(r *http.Request) {
		r.Header.Set(frameHeader, frame)
		r.Header.Set("HX-Request", "true")
		r.Header.Set("HX-Boosted", "true")
		r.Header.Set("HX-Current-URL", "http://"+r.Host+path)
		r.Header.Set("HX-Target", "main")
	}
}

// TestAMoveStaysAMove: all pages stand in one frame, so a boosted link swaps
// the main part and the browser loads no page whole. That holds from Home and
// to it, and from the page for who is signed out.
func TestAMoveStaysAMove(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	pages := []string{"/", "/installed", "/providers", "/catalogs", catalogPage(opmCatalog) + "&tab=users", podinfoPage, podinfoPage + "?tab=graph", podinfoPage + "?node=" + url.QueryEscape(nodePod), "/nope"}
	for _, from := range pages {
		press := boostedFrom(t, s, from)
		for _, to := range pages {
			res := s.get(t, to, press)
			if got := res.header.Get("HX-Redirect"); got != "" || findByID(parsed(t, res.body), "main") == nil {
				t.Errorf("from %s to %s: HX-Redirect is %q, want the page", from, to, got)
			}
		}
	}
	out := mount(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"about:blank","title":"Unauthorized","status":401,"code":"unauthenticated"}`))
	}))
	for _, page := range []string{"/", "/installed"} {
		res := out.get(t, page, boostedFrom(t, s, page))
		if res.status != http.StatusUnauthorized || !strings.Contains(res.body, "You are not signed in") || res.header.Get("HX-Redirect") != "" {
			t.Errorf("signed out: GET %s = %d, HX-Redirect %q", page, res.status, res.header.Get("HX-Redirect"))
		}
		if got := s.get(t, page, boostedFrom(t, out, page)).header.Get("HX-Redirect"); got != "" {
			t.Errorf("signed in again: %s has HX-Redirect %q", page, got)
		}
	}
}

// TestNoPageSendsToThePlatform: there is no page with this name any more.
func TestNoPageSendsToThePlatform(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, body := range map[string]string{"/nope": s.get(t, "/nope").body, "the page for who is signed out": s.get(t, "/installed", anonymous).body} {
		a := firstNode(findByID(parsed(t, body), "main"), func(n *html.Node) bool { return n.Data == "a" && attr(n, "href") == "/" })
		if got := wordsOf(a); !strings.Contains(got, "Home") || strings.Contains(got, "Platform") {
			t.Errorf("%s: the way on reads %q, want one to Home", page, got)
		}
	}
}

// TestTheFrameIsAccessible: the same small checks as for every page.
func TestTheFrameIsAccessible(t *testing.T) {
	s := newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	for _, path := range framed {
		body := s.get(t, path).body
		if firstNode(parsed(t, body), withClass("shell")) == nil {
			t.Errorf("%s has no frame with a side", path)
		}
		checkAccessible(t, path, body)
		checkNoInlineCode(t, path, body)
	}
}
