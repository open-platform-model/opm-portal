package ui

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds what the pages follow live: the packages beside the
// instances, and the events of every object of an app. What a page does with a
// change is held in a browser.

// topicsOf are the topics of the stream that the page opens.
func topicsOf(doc *html.Node) []string {
	return strings.Fields(attr(findByID(doc, "main"), "data-topics"))
}

// TestThePagesFollowThePackages: each part that shows the instances shows the
// packages too, so it follows both.
func TestThePagesFollowThePackages(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, parts := range map[string][]string{
		"/": {"wrong", "groups", "lately", "nav-pages"}, "/installed": {"list", "shown", "nav-pages"},
		"/installed?state=wrong": {"list", "shown", "nav-pages"}, podinfoPage: {"nav-pages"}, "/catalogs": {"nav-pages"},
	} {
		doc := parsed(t, s.get(t, page).body)
		for _, id := range parts {
			part := findByID(doc, id)
			if part == nil {
				t.Errorf("%s has no #%s", page, id)
				continue
			}
			followed := strings.Fields(attr(part, "data-follow"))
			for _, topic := range []string{"instances", "packages"} {
				if !slices.Contains(followed, topic) {
					t.Errorf("%s: #%s does not follow %s, only %q", page, id, topic, followed)
				}
			}
		}
		for _, topic := range []string{"instances", "packages"} {
			if n := len(slices.DeleteFunc(topicsOf(doc), func(x string) bool { return x != topic })); n != 1 {
				t.Errorf("%s: the stream has %s %d times, want once", page, topic, n)
			}
		}
	}
}

// TestAListIsFollowedOnlyWhereItMayBeRead: the stream refuses the topic of a
// list that the reader may not read, so no page asks for it.
func TestAListIsFollowedOnlyWhereItMayBeRead(t *testing.T) {
	for name, tc := range map[string]struct {
		rule      apitest.Rule
		has, lack []string
	}{
		"no packages":  {apitest.DenyResources("modulepackages"), []string{"instances"}, []string{"packages"}},
		"no instances": {apitest.DenyResources("moduleinstances"), []string{"packages"}, []string{"instances"}},
		"neither":      {apitest.DenyResources("moduleinstances", "modulepackages"), nil, []string{"instances", "packages"}},
	} {
		s := newSite(t, apitest.F1(t), tc.rule)
		for _, page := range []string{"/", "/installed"} {
			doc := parsed(t, s.get(t, page).body)
			asked := topicsOf(doc)
			for _, n := range descendants(doc, func(n *html.Node) bool { return hasAttr(n, "data-follow") }) {
				asked = append(asked, strings.Fields(attr(n, "data-follow"))...)
			}
			for _, topic := range tc.has {
				if !slices.Contains(asked, topic) {
					t.Errorf("%s: %s does not follow %s", name, page, topic)
				}
			}
			for _, topic := range tc.lack {
				if slices.Contains(asked, topic) {
					t.Errorf("%s: %s follows %s, which the reader may not read", name, page, topic)
				}
			}
		}
	}
}

// TestTheEventsOfEveryObjectAreFollowed: the tab Events shows the events of the
// Pods too, so it and its count follow the topic that carries them.
func TestTheEventsOfEveryObjectAreFollowed(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, topic := range map[string]string{podinfoPage: "activity:instance:default/podinfo", packagePage: "activity:package:pkg/podinfo"} {
		for _, q := range []string{"?tab=events", "?tab=events&type=Warning"} {
			doc := parsed(t, s.get(t, page+q).body)
			for _, id := range []string{"events", "count-events"} {
				if got := strings.Fields(attr(findByID(doc, id), "data-follow")); !slices.Contains(got, topic) {
					t.Errorf("%s%s: #%s does not follow %s, only %q", page, q, id, topic, got)
				}
			}
			if !slices.Contains(topicsOf(doc), topic) {
				t.Errorf("%s%s: the stream has no %s, only %q", page, q, topic, topicsOf(doc))
			}
		}
		// The count stands on every tab.
		doc := parsed(t, s.get(t, page).body)
		if got := strings.Fields(attr(findByID(doc, "count-events"), "data-follow")); !slices.Contains(got, topic) || !slices.Contains(topicsOf(doc), topic) {
			t.Errorf("%s: the count follows %q, and the stream has %q, want %s", page, got, topicsOf(doc), topic)
		}
	}
}

// TestAnEventOfAPodIsInTheFreshPage: what a live update fetches has the event in
// the table and in the count.
func TestAnEventOfAPodIsInTheFreshPage(t *testing.T) {
	const pod = "podinfo-podinfo-d9585d794-67j74"
	s := newSite(t, withAnotherEvent(t, apitest.F1(t), "Pod", pod), apitest.AllowAll)
	_, tab, rows := eventsOf(t, s, podinfoPage, "")
	if len(rows) != 19 || tabCount(t, s.get(t, podinfoPage+"?tab=events").body, "Events") != "19" {
		t.Errorf("the table has %d lines, want 19 in it and in the count", len(rows))
	}
	says(t, "the table", tab, "NewReason", pod)
}
