package ui

import (
	"os"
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

// TestContractsBannerIsNeutral: unfulfilled contracts on the Platform read
// as neutral information, in the banner as in the informational condition
// tone, never in a state color.
func TestContractsBannerIsNeutral(t *testing.T) {
	css, err := os.ReadFile("static/old.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := regexp.MustCompile(`(?m)^\.info \{[^}]*\}`).FindString(string(css))
	if !strings.Contains(rule, "var(--neutral)") || regexp.MustCompile(`--(healthy|degraded|progressing|unknown)`).MatchString(rule) {
		t.Errorf("the contracts banner is not neutral: %s", rule)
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

// TestTheCountIsAFollowedRegionAndTheLiveNoteIsNot (installed-06, PIC-L1): the
// live refresh replaces only elements that carry an id and data-follow, so
// "Showing n of M" in a filter form refreshes with its list and leaves the
// fields beside it alone, and the hidden count note in the header's status
// region has neither, so no refresh can write it. The header's region is the
// one status region on the page, not atomic, and holds the note beside the
// stream's text.
func TestTheCountIsAFollowedRegionAndTheLiveNoteIsNot(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	region := regexp.MustCompile(`<p class="shown" id="shown" data-follow="([^"]+)">`)
	for path, list := range map[string]string{
		"/":              `id="providers"`,
		"/?tab=catalogs": `id="catalogs"`,
	} {
		page := s.get(t, path).body
		m := region.FindStringSubmatch(mainOf(page))
		if m == nil {
			t.Errorf("%s: no followed count region", path)
			continue
		}
		after := between(mainOf(page), list, ">")
		if !strings.Contains(after, `data-follow="`+m[1]+`"`) {
			t.Errorf("%s: the count follows %q, the list %s", path, m[1], after)
		}
		if n := strings.Count(page, `role="status"`); n != 1 {
			t.Errorf("%s: %d status regions; the header's is the only one", path, n)
		}
		live := between(page, `<p class="live"`, "</p>")
		if !strings.Contains(live, `id="live" role="status" aria-live="polite" aria-atomic="false"`) ||
			!strings.Contains(live, `<span class="live-text">Not live</span><span class="live-note"></span>`) {
			t.Errorf("%s: the status region is not the atomic-free text and note: %s", path, live)
		}
	}
}

// TestANewPlatformEventReplacesTheEventsCount (platform-24): the Platform
// page's "Showing n of M" for Recent events is its own followed region,
// `#events-shown`, with the topics of the feed beside it, so a new event
// changes its text and the refresh that replaces it needs nothing else.
func TestANewPlatformEventReplacesTheEventsCount(t *testing.T) {
	objs := apitest.F1(t)
	more := slices.Clone(objs)
	for _, o := range objs {
		if kind, _, _ := unstructured.NestedString(o.Object, "regarding", "kind"); o.GetKind() != "Event" || kind != "Platform" {
			continue
		}
		extra := o.DeepCopy()
		extra.SetName("platform.new-event")
		extra.SetUID("00000000-0000-0000-0000-00000000e2e2")
		if err := unstructured.SetNestedField(extra.Object, "NewReason", "reason"); err != nil {
			t.Fatal(err)
		}
		more = append(more, extra)
		break
	}
	if len(more) == len(objs) {
		t.Fatal("F1 holds no event of the Platform to copy")
	}
	count := regexp.MustCompile(`(?s)<p class="shown" id="events-shown" data-follow="([^"]*)">(.*?)</p>`)
	before := count.FindStringSubmatch(mainOf(newSite(t, objs, apitest.AllowAll).get(t, "/").body))
	after := count.FindStringSubmatch(mainOf(newSite(t, more, apitest.AllowAll).get(t, "/").body))
	if before == nil || after == nil {
		t.Fatal("the Platform page has no followed #events-shown region")
	}
	if !slices.Contains(strings.Fields(before[1]), "events:platform") {
		t.Errorf("the count follows %q, not events:platform", before[1])
	}
	if before[2] == after[2] || !strings.Contains(after[2], "<strong>3</strong> of 3") {
		t.Errorf("the count did not follow the new event:\n%s\n%s", before[2], after[2])
	}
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
		{podinfoPage + "?tab=conditions", "events:instance:default/podinfo"},
		{podinfoPage + "?tab=events", "events:instance:default/podinfo"},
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
