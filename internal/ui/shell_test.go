package ui

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// clusterAs answers the Cluster document with status and body, and passes
// every other request to the read API.
func clusterAs(api http.Handler, status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == defaultAPIBase {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
			return
		}
		api.ServeHTTP(w, r)
	})
}

// TestThePrefsScriptRunsBeforeTheStylesheet: the theme is applied before
// first paint by a script in the head without defer, ahead of the
// stylesheet, and after the filter definitions it reads (portal:D14:R4).
func TestThePrefsScriptRunsBeforeTheStylesheet(t *testing.T) {
	head := between(newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/").body, "<head>", "</head>")
	spec := strings.Index(head, `<meta name="opm-portal-filters"`)
	prefs := strings.Index(head, `<script src="/static/prefs.js"></script>`)
	css := strings.Index(head, `<link rel="stylesheet"`)
	if spec < 0 || prefs < 0 || css < 0 || spec > prefs || prefs > css {
		t.Errorf("head order: filters %d, prefs.js %d, stylesheet %d; want them in that order:\n%s", spec, prefs, css, head)
	}
}

// TestTheBrowserStoresOnlyPreferences (portal:D14:R1): the page scripts
// write browser storage only through prefs.js, and prefs.js writes only the
// theme key and the per-context filter key of a remembered view.
func TestTheBrowserStoresOnlyPreferences(t *testing.T) {
	portal, err := os.ReadFile("static/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`localStorage|sessionStorage|indexedDB|document\.cookie`).Match(portal) {
		t.Error("portal.js touches browser storage itself; only prefs.js may")
	}
	prefs, err := os.ReadFile("static/prefs.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(prefs)
	if n := strings.Count(src, "localStorage."); n != 3 {
		t.Errorf("prefs.js uses localStorage %d times; want read, set and remove, once each in read and write", n)
	}
	if !strings.Contains(src, `var THEME_KEY = "opm-portal.theme";`) ||
		!strings.Contains(src, `return "opm-portal.filters." + view + ":" + context();`) {
		t.Error("prefs.js does not name the theme key and the per-context filter key as expected")
	}
	for _, call := range regexp.MustCompile(`(function )?\bwrite\(((?:[^,()]|\([^)]*\))*)`).FindAllStringSubmatch(src, -1) {
		if call[1] != "" {
			continue // the definition
		}
		if arg := strings.TrimSpace(call[2]); arg != "THEME_KEY" && arg != "filterKey(view)" {
			t.Errorf("prefs.js writes storage under %s, which is neither the theme key nor a filter key", arg)
		}
	}
}

// TestTheBrowserRemembersInstalledAlone (portal:D14:R1): the only remembered
// view is Installed, so what an earlier version stored for another page is
// never read again, and no name of a tab or of a selection is stored.
func TestTheBrowserRemembersInstalledAlone(t *testing.T) {
	var spec map[string]struct {
		Path   string              `json:"path"`
		Params map[string][]string `json:"params"`
	}
	if err := json.Unmarshal([]byte(filterSpec()), &spec); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(spec))
	for k := range spec {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"installed"}) || spec["installed"].Path != "/installed" {
		t.Errorf("remembered views %v; want installed alone", keys)
	}
	for _, view := range spec {
		for _, never := range []string{"tab", "focus", "node", "pstatus", "pq", "provides", "cq", "csource", "claimed", "eresource"} {
			if _, ok := view.Params[never]; ok {
				t.Errorf("the browser stores %s of %s", never, view.Path)
			}
		}
	}
}

// TestOldListsRedirectToInstalled (portal:D17:R1).
func TestOldListsRedirectToInstalled(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for path, want := range map[string]string{
		"/instances?namespace=team-a": "/installed?kind=instance&namespace=team-a",
		"/instances":                  "/installed?kind=instance",
		"/packages?namespace=pkg":     "/installed?kind=package&namespace=pkg",
		"/packages":                   "/installed?kind=package",
	} {
		res := s.get(t, path)
		if res.status != http.StatusPermanentRedirect || res.header.Get("Location") != want {
			t.Errorf("GET %s = %d to %q; want 308 to %q", path, res.status, res.header.Get("Location"), want)
		}
	}
	if res := s.get(t, "/instances/default/podinfo"); res.status != http.StatusOK {
		t.Errorf("an instance page answers %d; only the lists redirect", res.status)
	}
}

// TestTheLiveMarkIsWorded (portal:D19:R3): the mark starts as "Not live", the
// script words every state with a capital, and the dot does not pulse.
func TestTheLiveMarkIsWorded(t *testing.T) {
	body := newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/").body
	live := between(body, `id="live"`, "</p>")
	if !strings.Contains(live, `<span class="live-text">Not live</span>`) {
		t.Errorf("the live mark does not start as Not live:\n%s", live)
	}
	script, err := os.ReadFile("static/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	calls := regexp.MustCompile(`(?:setLive\((?:true|false|ok)|setStream\("[a-z]+"), "([^"]*)"\)`).FindAllStringSubmatch(string(script), -1)
	want := []string{"Live", "Not live", "Reconnecting", "Offline", "Signed out", "Topics refused", "Session expired, reload", "Not there any more"}
	seen := map[string]bool{}
	for _, c := range calls {
		seen[c[1]] = true
		if !slices.Contains(want, c[1]) {
			t.Errorf("portal.js sets the live mark to %q, which is not one of the worded states", c[1])
		}
	}
	for _, w := range []string{"Live", "Reconnecting", "Offline", "Signed out", "Topics refused", "Session expired, reload", "Not there any more"} {
		if !seen[w] {
			t.Errorf("portal.js never sets the live mark to %q", w)
		}
	}
	if strings.Contains(string(script), "pulse") || strings.Contains(body, "pulse") {
		t.Error("the script or the page still names pulse")
	}
}

// clusterDoc is a Cluster document with context and entry; an empty
// value is left out.
func clusterDoc(t *testing.T, context, entry string) string {
	t.Helper()
	doc := map[string]any{
		"apiVersion": "portal.opmodel.dev/v1alpha1", "kind": "Cluster", "name": "default", "mode": "local",
		"source": "kubeconfig", "readingAs": map[string]string{"username": "alice"}, "kubernetesVersion": "v1.36.1",
	}
	if context != "" {
		doc["context"] = context
	}
	if entry != "" {
		doc["clusterEntry"] = entry
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
