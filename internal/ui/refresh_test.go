package ui

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// The page script refreshes a region by replacing it with the region of
// the same id from one fresh render. These tests hold the markup to what
// that needs, without running the script.

var idAttr = regexp.MustCompile(`\sid="([^"]*)"`)

// TestElementIDsAreUnique: no rendered page repeats an element id, so a
// refresh, a Logs link and a kept-open fold each find the one element they
// name.
func TestElementIDsAreUnique(t *testing.T) {
	f1 := newSite(t, apitest.F1(t), apitest.AllowAll)
	broken := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	type page struct {
		s    *site
		path string
	}
	pages := make([]page, 0, 1+len(f1Pages)+len(tabPages))
	pages = append(pages, page{broken, "/instances/default/podinfo"})
	for _, p := range f1Pages {
		pages = append(pages, page{f1, p.path})
	}
	for _, p := range tabPages {
		pages = append(pages, page{f1, p})
	}
	for _, p := range pages {
		seen := map[string]bool{}
		for _, m := range idAttr.FindAllStringSubmatch(p.s.get(t, p.path).body, -1) {
			if seen[m[1]] {
				t.Errorf("GET %s repeats id %q", p.path, m[1])
			}
			seen[m[1]] = true
		}
	}
}

// TestPaneIDsKeepNamesApart: the pane id of Pod a-b's container c is not
// the pane id of Pod a's container b-c.
func TestPaneIDsKeepNamesApart(t *testing.T) {
	if logID("a-b", "c") == logID("a", "b-c") {
		t.Errorf("logID collides: %q", logID("a-b", "c"))
	}
	if logID("a.b", "c") == logID("a", "b.c") {
		t.Errorf("logID collides: %q", logID("a.b", "c"))
	}
}

// children returns n's element children that match.
func children(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	for k := range n.ChildNodes() {
		if k.Type == html.ElementNode && match(k) {
			out = append(out, k)
		}
	}
	return out
}

// descendants returns n's element descendants that match.
func descendants(n *html.Node, match func(*html.Node) bool) []*html.Node {
	if n == nil {
		return nil
	}
	var out []*html.Node
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && match(d) {
			out = append(out, d)
		}
	}
	return out
}

func findByID(n *html.Node, id string) *html.Node {
	if found := descendants(n, func(d *html.Node) bool { return attr(d, "id") == id }); len(found) > 0 {
		return found[0]
	}
	return nil
}

func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}

// withAnotherEvent adds a copy of an event about the named object, with a name
// and a reason of its own.
func withAnotherEvent(t *testing.T, objs []*unstructured.Unstructured, kind, name string) []*unstructured.Unstructured {
	t.Helper()
	for _, o := range objs {
		ref, _, _ := unstructured.NestedStringMap(o.Object, "regarding")
		if o.GetKind() != "Event" || ref["kind"] != kind || ref["name"] != name {
			continue
		}
		extra := o.DeepCopy()
		extra.SetName(name + ".new-event")
		extra.SetUID("00000000-0000-0000-0000-00000000e1e1")
		if err := unstructured.SetNestedField(extra.Object, "NewReason", "reason"); err != nil {
			t.Fatal(err)
		}
		return append(slices.Clone(objs), extra)
	}
	t.Fatalf("the cluster holds no event about the %s %s", kind, name)
	return nil
}

// TestANewEventChangesTheCountAndNoTab: a live update replaces only what has
// an id and data-follow, so a new event changes the number at the tab Events
// and leaves the tabs themselves, and the focus in them, alone.
func TestANewEventChangesTheCountAndNoTab(t *testing.T) {
	objs := apitest.F1(t)
	// An event of the app itself stands in the feed that the tab opens with.
	more := withAnotherEvent(t, objs, "ModuleInstance", "podinfo")
	for _, tc := range []struct{ page, topic string }{
		{podinfoPage + "?tab=conditions", "activity:instance:default/podinfo"},
		{podinfoPage + "?tab=events", "activity:instance:default/podinfo"},
	} {
		before, after := newSite(t, objs, apitest.AllowAll).get(t, tc.page).body, newSite(t, more, apitest.AllowAll).get(t, tc.page).body
		labels, open, _ := stripOf(t, before)
		if len(labels) != 5 || open == "" {
			t.Errorf("%s: the tabs are %q with %q open", tc.page, labels, open)
		}
		if b, a := tabCount(t, before, "Events"), tabCount(t, after, "Events"); b != "18" || a != "19" {
			t.Errorf("%s: the count went from %q to %q, want 18 to 19", tc.page, b, a)
		}
		count := findByID(parsed(t, before), "count-events")
		if count == nil || !slices.Contains(strings.Fields(attr(count, "data-follow")), tc.topic) {
			t.Errorf("%s: the count does not follow %s", tc.page, tc.topic)
		}
		nav := firstNode(findByID(parsed(t, before), "main"), func(n *html.Node) bool { return n.Data == "nav" && hasClass(n, "tabs") })
		if hasAttr(nav, "data-follow") || hasAttr(nav, "id") && hasAttr(nav.Parent, "data-follow") {
			t.Errorf("%s: a live update replaces the tabs as a whole", tc.page)
		}
	}
}

// TestALiveUpdateFindsEachPart: a live update fetches the address of the page,
// which carries the tab and the filters, so the fresh page holds each part that
// the open page follows, with the same id.
func TestALiveUpdateFindsEachPart(t *testing.T) {
	broken, good := newSite(t, apitest.F1Broken(t), apitest.AllowAll), newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, part := range map[string]string{
		"/":                                         "wrong",
		"/?open=conditions":                         "platform",
		"/?eresource=platform":                      "lately",
		podinfoPage + "?reason=ImagePullBackOff":    "tree",
		podinfoPage + "?tab=events&type=Warning":    "events",
		podinfoPage + "?tab=logs":                   "logs",
		podinfoPage + "?tab=conditions":             "conditions",
		providerPage + "?tab=provider":              "provider",
		"/providers":                                "list",
		"/catalogs":                                 "list",
		catalogPage(opmCatalog) + "&kind=trait":     "contents",
		catalogPage(opmCatalog) + "&tab=users":      "users",
		catalogPage(refusedCatalog) + "&tab=events": "events",
	} {
		followed := func(s *site) map[string]bool {
			out := map[string]bool{}
			for _, n := range descendants(findByID(parsed(t, s.get(t, page).body), "main"), func(n *html.Node) bool { return hasAttr(n, "data-follow") }) {
				if attr(n, "id") == "" {
					t.Errorf("%s: <%s> follows %q and has no id", page, n.Data, attr(n, "data-follow"))
				}
				out[attr(n, "id")] = true
			}
			return out
		}
		open, fresh := followed(good), followed(broken)
		if !open[part] {
			t.Errorf("%s: #%s follows nothing", page, part)
		}
		for id := range open {
			// A banner of a state can go and come, the parts of the page stay.
			if !fresh[id] && id != "trouble" && id != "missing" {
				t.Errorf("%s: the fresh page lacks #%s", page, id)
			}
		}
	}
}
