package ui

import (
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/net/html"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the addresses of the first version of the portal: links in
// bookmarks, tickets and chats, which all have to lead on.

// askedSite is F1 with a count of what the pages ask the read API.
func askedSite(t *testing.T) (*site, *atomic.Int64) {
	t.Helper()
	asked, api := new(atomic.Int64), apitest.New(t, apitest.F1(t), apitest.AllowAll)
	return mount(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		api.ServeHTTP(w, r)
	})), asked
}

// TestOldAddressesOfThePlatformPage: its two tabs are pages now. The address
// alone says where it leads, with the filters that the new page knows and
// nothing else.
func TestOldAddressesOfThePlatformPage(t *testing.T) {
	s, asked := askedSite(t)
	q := url.QueryEscape
	for old, want := range map[string]string{
		"/?tab=providers":                        "/providers",
		"/?tab=providers&pstatus=refused&cq=opm": "/providers?pstatus=refused",
		"/?tab=providers&pq=" + q("backup & more") + "&provides=" + q(backupTrait): "/providers?pq=" + q("backup & more") + "&provides=" + q(backupTrait),
		"/?tab=providers&eresource=platform&open=conditions&namespace=default":     "/providers",
		"/?pstatus=refused":            "/providers?pstatus=refused",
		"/?pq=backup":                  "/providers?pq=backup",
		"/?provides=" + q(backupTrait): "/providers?provides=" + q(backupTrait),
		"/?pstatus=refused&eresource=registration:" + refusedClaim: "/providers?pstatus=refused",
		"/?pstatus=glowing":                                "/providers?pstatus=glowing",
		"/?cq=opm&pstatus=active&csource=claim":            "/providers?pstatus=active",
		"/?tab=catalogs":                                   "/catalogs",
		"/?tab=catalogs&csource=claim":                     "/catalogs?csource=claim",
		"/?tab=catalogs&pstatus=refused&cq=opm&claimed=no": "/catalogs?claimed=no&cq=opm",
		"/?tab=catalogs&eresource=platform":                "/catalogs",
		"/?cq=opm":                                         "/catalogs?cq=opm",
		"/?csource=claim":                                  "/catalogs?csource=claim",
		"/?claimed=no&eresource=platform":                  "/catalogs?claimed=no",
		"/?tab=providers&pq=" + q("//evil.example") + "&next=" + q("https://evil.example"): "/providers?pq=" + q("//evil.example"),
		"/?tab=catalogs&cq=" + q(hostile):                                                  "/catalogs?cq=" + q(hostile),
		"/?pq=&pstatus=refused&provides=&tab=providers":                                    "/providers?pstatus=refused",
	} {
		for name, opts := range map[string][]func(*http.Request){"a reader": nil, "signed out": {anonymous}, "a press in an open page": {htmxRequest, func(r *http.Request) { r.Header.Set("HX-Boosted", "true") }}} {
			res := s.get(t, old, opts...)
			got, err := url.Parse(res.header.Get("Location"))
			if err != nil {
				t.Errorf("%s: %v", old, err)
				continue
			}
			// A field that was sent empty is no filter.
			to := got.Query()
			for k, v := range to {
				if strings.Join(v, "") == "" {
					delete(to, k)
				}
			}
			got.RawQuery = to.Encode()
			if res.status != http.StatusPermanentRedirect || got.String() != want {
				t.Errorf("%s: GET %s = %d to %q, want 308 to %q", name, old, res.status, got, want)
			}
		}
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the redirects asked the read API %d times, want never", n)
	}
}

// TestWhatStaysOnHome: an address without a word about the two pages shows
// Home, also one with a tab that there is not.
func TestWhatStaysOnHome(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, p := range []string{"/", "/?tab=overview", "/?tab=graph&pstatus=refused", "/?tab=Providers", "/?tab=events&cq=opm", "/?eresource=platform", "/?open=conditions", "/?q=backup", "/?namespace=default"} {
		if got := wordsOf(firstNode(homeAt(t, s, p).main, isTag("h1"))); got != "Home" {
			t.Errorf("%s is titled %q, want Home", p, got)
		}
	}
}

// TestEveryAddressOfTheFirstVersionLeadsOn: each kind of address that the first
// version had ends at a page that shows what it stood for.
func TestEveryAddressOfTheFirstVersionLeadsOn(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	const deployment = "obj:apps/Deployment/default/podinfo-podinfo"
	for old, want := range map[string]struct {
		title string // what the page is titled
		holds string // an id or a data-key on it
	}{
		"/":                         {"Home", "wrong"},
		"/?tab=providers":           {"Providers", "claim/" + backupClaim},
		"/?tab=catalogs":            {"Catalogs", "catalog/" + opmCatalog},
		"/?pstatus=refused":         {"Providers", "claim/" + refusedClaim},
		"/?tab=catalogs&claimed=no": {"Catalogs", "catalog/" + opmCatalog},
		"/?eresource=registration:" + refusedClaim: {"Home", "platform-events"},
		"/installed":                            {"Installed", podinfoKey},
		"/installed?health=Healthy":             {"Installed", podinfoKey},
		"/installed?applied=Failed":             {"Installed", packageKey},
		"/installed?provider=yes":               {"Installed", "instance/default/backup-provider"},
		"/instances":                            {"Installed", podinfoKey},
		"/instances?namespace=default":          {"Installed", podinfoKey},
		"/packages":                             {"Installed", packageKey},
		catalogPage(opmCatalog):                 {opmCatalog, "contents"},
		catalogPage(opmCatalog) + "&tab=events": {opmCatalog, "events"},
		podinfoPage:                             {"podinfo", "tree"},
		podinfoPage + "?tab=graph":              {"podinfo", "graph"},
		podinfoPage + "?tab=graph&focus=" + url.QueryEscape(deployment):                           {"podinfo", "graph"},
		podinfoPage + "?tab=resources":                                                            {"podinfo", "tree"},
		podinfoPage + "?tab=events":                                                               {"podinfo", "events"},
		podinfoPage + "?tab=logs":                                                                 {"podinfo", "logs"},
		podinfoPage + "/node?id=" + url.QueryEscape(deployment):                                   {"podinfo", "details"},
		podinfoPage + "/object?group=apps&kind=Deployment&namespace=default&name=podinfo-podinfo": {"podinfo", "details"},
		podinfoPage + "/events?group=apps&kind=Deployment&namespace=default&name=podinfo-podinfo": {"podinfo", "details"},
		providerPage + "?tab=provider":                                                            {"backup-provider", "provider"},
		packagePage + "?tab=resources":                                                            {"podinfo", "tree"},
	} {
		at, res := old, s.get(t, old)
		for range 3 {
			if res.status != http.StatusPermanentRedirect {
				break
			}
			at = res.header.Get("Location")
			if !strings.HasPrefix(at, "/") || strings.HasPrefix(at, "//") {
				t.Fatalf("%s leads to %q, out of the portal", old, at)
			}
			at, _, _ = strings.Cut(at, "#")
			res = s.get(t, at)
		}
		if res.status != http.StatusOK {
			t.Errorf("%s ends at %s with %d", old, at, res.status)
			continue
		}
		main := findByID(parsed(t, res.body), "main")
		title := wordsOf(firstNode(main, isTag("h1")))
		if title != want.title && !strings.HasPrefix(want.title, title) || title == "" {
			t.Errorf("%s ends at %s, titled %q, want %q", old, at, title, want.title)
		}
		if firstNode(main, func(n *html.Node) bool { return attr(n, "id") == want.holds || attr(n, "data-key") == want.holds }) == nil {
			t.Errorf("%s ends at %s, which has no %s", old, at, want.holds)
		}
	}
}
