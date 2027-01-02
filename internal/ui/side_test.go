package ui

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the number beside Home in the side: how many things are
// wrong, on every page.

// besideHome is the number beside Home in the side, or nil.
func besideHome(t *testing.T, doc *html.Node) *html.Node {
	t.Helper()
	nav := findByID(doc, "nav-home")
	if nav == nil || !insideOf(nav, "#nav-pages") {
		t.Fatal("the side has no #nav-home")
	}
	return firstNode(nav, withClass("count"))
}

var digits = regexp.MustCompile(`\d+`)

// TestTheSideSaysHowMuchIsWrong: the number of the heading of Home, on every
// page, with what it means for who cannot see where it stands.
func TestTheSideSaysHowMuchIsWrong(t *testing.T) {
	for name, tc := range map[string]struct {
		s    *site
		want int
	}{
		"F1":                   {newSite(t, apitest.F1(t), apitest.AllowAll), 2},
		"an app that broke":    {newSite(t, apitest.F1Broken(t), apitest.AllowAll), 3},
		"a Platform that fell": {newSite(t, f1PlatformReady(t, "False", "CoreMajorMismatch", "no"), apitest.AllowAll), 3},
		"without the claims":   {newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")), 1},
		"without the packages": {newSite(t, apitest.F1(t), apitest.DenyResources("modulepackages")), 1},
		"nothing is wrong":     {newSite(t, calmF1(t), apitest.AllowAll), 0},
	} {
		if got := attr(homeAt(t, tc.s, "/").wrong, "data-count"); got != strconv.Itoa(tc.want) {
			t.Errorf("%s: Home counts %q, want %d", name, got, tc.want)
		}
		for _, page := range []string{"/", "/installed", "/providers", "/catalogs", catalogPage(opmCatalog), podinfoPage, podinfoPage + "?tab=graph", packagePage, "/nope"} {
			n := besideHome(t, parsed(t, tc.s.get(t, page).body))
			if tc.want == 0 {
				if n != nil && wordsOf(n) != "" {
					t.Errorf("%s: %s has %q beside Home, want nothing", name, page, wordsOf(n))
				}
				continue
			}
			if n == nil {
				t.Errorf("%s: %s has no number beside Home", name, page)
				continue
			}
			if got := digits.FindAllString(wordsOf(n), -1); !slices.Equal(got, []string{strconv.Itoa(tc.want)}) {
				t.Errorf("%s: %s has %q beside Home, want %d", name, page, wordsOf(n), tc.want)
			}
			if got := strings.ToLower(wordsOf(n) + " " + namesOf(n)); !strings.Contains(got, "wrong") {
				t.Errorf("%s: %s does not say what the number means: %q", name, page, got)
			}
		}
	}
}

// TestNoNumberForWhatIsNotKnown: without either list there is none, never a
// zero, and the page comes as before.
func TestNoNumberForWhatIsNotKnown(t *testing.T) {
	api := apitest.New(t, apitest.F1(t), apitest.AllowAll)
	for name, s := range map[string]*site{
		"neither list may be read":  newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances", "modulepackages")),
		"a reader of one namespace": newSite(t, apitest.F1(t), onlyInDefault("moduleinstances", "modulepackages")),
		"neither list answers":      mount(t, failing(api, "/instances", "/packages")),
	} {
		for _, page := range []string{"/", "/installed", "/installed?namespace=default", "/catalogs"} {
			if n := besideHome(t, parsed(t, s.get(t, page).body)); n != nil && wordsOf(n) != "" {
				t.Errorf("%s: %s has %q beside Home", name, page, wordsOf(n))
			}
		}
	}
}

// TestTheNumberFollowsLive: the pages in the side follow the apps and the
// Platform, and the stream of the page has what they follow.
func TestTheNumberFollowsLive(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, page := range framed {
		doc := parsed(t, s.get(t, page).body)
		pages := findByID(doc, "nav-pages")
		followed := strings.Fields(attr(pages, "data-follow"))
		topics := strings.Fields(attr(findByID(doc, "main"), "data-topics"))
		for _, topic := range []string{"instances", "packages", platformTopic} {
			if !slices.Contains(followed, topic) {
				t.Errorf("%s: the pages in the side do not follow %s, only %q", page, topic, followed)
			}
			if !slices.Contains(topics, topic) {
				t.Errorf("%s: the stream has no %s, only %q", page, topic, topics)
			}
		}
	}
}
