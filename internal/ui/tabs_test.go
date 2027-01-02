package ui

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the tabs of an app beside its Overview and its Graph: which
// there are, where the old ones lead, and Events, Logs and Conditions. What
// the tab Provider says stands in provider_test.go.

const (
	backupCatalog  = "testing.opmodel.dev/catalogs/controller/backup@v0"
	refusedCatalog = "testing.opmodel.dev/catalogs/controller/refused-claim-fixture-absent@v0"
	opmCatalog     = "opmodel.dev/catalogs/opm@v4"
	opmFive        = "opmodel.dev/catalogs/opm@v5"
	backupTrait    = "opmodel.dev/catalogs/opm/traits/backup@v1alpha1"
	backupCommand  = "opmodel.dev/catalogs/opm/traits/backup-command@v1alpha1"
	refusedClaim   = "default.refused-claim-fixture"
	backupClaim    = "default.backup-provider"
)

// --- what the tests read ---

// sectionAt is the section with this id on the page at p, which has to be
// there and to follow a topic.
func sectionAt(t *testing.T, s *site, p, id string) *html.Node {
	t.Helper()
	res := s.get(t, p)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d", p, res.status)
	}
	n := findByID(findByID(parsed(t, res.body), "main"), id)
	if n == nil || n.Data != "section" {
		t.Fatalf("%s has no section #%s", p, id)
	}
	if !hasAttr(n, "data-follow") {
		t.Errorf("%s: #%s follows nothing", p, id)
	}
	return n
}

// stripOf are the tabs of the page, without those of the details.
func stripOf(t *testing.T, body string) (labels []string, open string, links map[string]*html.Node) {
	t.Helper()
	nav := firstNode(parsed(t, body), func(n *html.Node) bool { return n.Data == "nav" && hasClass(n, "tabs") && !insideOf(n, "#details") })
	if nav == nil {
		t.Fatal("the page has no nav.tabs")
	}
	links = map[string]*html.Node{}
	for _, a := range descendants(nav, isTag("a")) {
		// The count stands behind the label.
		label := strings.TrimRight(wordsOf(a), " 0123456789")
		labels = append(labels, label)
		links[label] = a
		if attr(a, "aria-current") == "page" {
			open += label
		}
	}
	return labels, open, links
}

// tabCount is the number behind the label of a tab, or "".
func tabCount(t *testing.T, body, label string) string {
	t.Helper()
	_, _, links := stripOf(t, body)
	if links[label] == nil {
		t.Fatalf("the page has no tab %s", label)
	}
	return strings.TrimSpace(strings.TrimPrefix(wordsOf(links[label]), label))
}

// says checks that n holds each of these words, whatever their case.
func says(t *testing.T, what string, n *html.Node, want ...string) {
	t.Helper()
	if n == nil {
		t.Errorf("%s is not there", what)
		return
	}
	got := strings.ToLower(wordsOf(n) + " " + namesOf(n))
	for _, w := range want {
		if !strings.Contains(got, strings.ToLower(w)) {
			t.Errorf("%s lacks %q: %s", what, w, wordsOf(n))
		}
	}
}

// saysNot checks that n holds none of these words, whatever their case.
func saysNot(t *testing.T, what string, n *html.Node, not ...string) {
	t.Helper()
	if n == nil {
		t.Errorf("%s is not there", what)
		return
	}
	got := strings.ToLower(wordsOf(n) + " " + namesOf(n))
	for _, w := range not {
		if strings.Contains(got, strings.ToLower(w)) {
			t.Errorf("%s has %q: %s", what, w, wordsOf(n))
		}
	}
}

// chipsOf are the filters that show as chips, by their words, with where a
// press leads.
func chipsOf(n *html.Node) map[string]*html.Node {
	out := map[string]*html.Node{}
	for _, a := range descendants(n, func(e *html.Node) bool { return e.Data == "a" && hasClass(e, "chip") }) {
		out[wordsOf(a)] = a
	}
	return out
}

// chipWith is the one chip with these words in it, or nil.
func chipWith(n *html.Node, words string) *html.Node {
	for text, a := range chipsOf(n) {
		if strings.Contains(text, words) {
			return a
		}
	}
	return nil
}

// --- the tabs ---

// TestTheTabsOfAnApp: in order, Provider last and only where a claim is held,
// also when the reader may not read the claim. Each is a link, the one that is
// open is marked, and a tab that there is not opens the Overview.
func TestTheTabsOfAnApp(t *testing.T) {
	five := []string{"Overview", "Graph", "Events", "Logs", "Conditions"}
	withProvider := slices.Concat(five, []string{"Provider"})
	f1, held := newSite(t, apitest.F1(t), apitest.AllowAll), newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	locked := newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations"))
	for _, tc := range []struct {
		name, page string
		site       *site
		want       []string
	}{
		{"an instance", podinfoPage, f1, five}, {"a package", packagePage, f1, five}, {"an app of the CLI", cliPage, f1, five},
		{"a provider", providerPage, f1, withProvider}, {"a package with a claim", refusedPage, held, withProvider},
		{"a claim that is locked", providerPage, locked, withProvider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, open := range tc.want {
				p := tc.page + "?tab=" + strings.ToLower(open)
				labels, current, links := stripOf(t, tc.site.get(t, p).body)
				if !slices.Equal(labels, tc.want) || current != open {
					t.Errorf("%s has the tabs %q with %q open, want %q with %s", p, labels, current, tc.want, open)
				}
				for label, a := range links {
					tab := strings.TrimPrefix(query(t, a).Get("tab"), "overview")
					if !strings.HasPrefix(attr(a, "href"), tc.page) || tab != strings.TrimPrefix(strings.ToLower(label), "overview") {
						t.Errorf("%s: the tab %s leads to %s", p, label, attr(a, "href"))
					}
				}
			}
		})
	}
	if _, open, _ := stripOf(t, f1.get(t, podinfoPage+"?tab=provider").body); open != "Overview" {
		t.Errorf("the tab Provider of an app without a claim opens %q, want the Overview", open)
	}
}

// TestEachTabHasItsPart: the tab draws one section with its id, which has a
// name that a screen reader reads, and nothing of another tab.
func TestEachTabHasItsPart(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	tabs := []string{"events", "logs", "conditions", "provider"}
	for _, tab := range tabs {
		n := sectionAt(t, s, providerPage+"?tab="+tab, tab)
		name := attr(n, "aria-label")
		if by := attr(n, "aria-labelledby"); by != "" {
			name = wordsOf(firstNode(n, func(e *html.Node) bool { return attr(e, "id") == by }))
		}
		if !strings.HasPrefix(strings.ToLower(name), tab) {
			t.Errorf("#%s is named %q, want a name that begins with the tab", tab, name)
		}
		// Of events the page learns on a topic of their own.
		if topic := "instance:default/backup-provider"; !follows(n, topic) && (tab != "events" || !follows(n, "activity:"+topic)) {
			t.Errorf("#%s does not follow the app: %q", tab, attr(n, "data-follow"))
		}
		doc := parsed(t, s.get(t, providerPage+"?tab="+tab).body)
		for _, other := range append([]string{"tree", "about", "history"}, tabs...) {
			if other != tab && findByID(doc, other) != nil {
				t.Errorf("the tab %s draws #%s too", tab, other)
			}
		}
		if head := findByID(doc, "owner-head"); head == nil || wordsOf(firstNode(head, isTag("h1"))) != "backup-provider" {
			t.Errorf("the tab %s has no head with the name of the app", tab)
		}
	}
}

// --- where the old tabs lead ---

// TestWhereTheOldTabsLead: the address alone says where, so it answers 308 and
// asks for nothing. What was selected and what was filtered by stays.
func TestWhereTheOldTabsLead(t *testing.T) {
	asked := 0
	s := mount(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		http.Error(w, "nobody may ask", http.StatusTeapot)
	}))
	deployment, service := "apps/Deployment/default/podinfo-podinfo", "/Service/default/podinfo-podinfo"
	for _, tc := range []struct {
		page string
		old  url.Values
		want url.Values
	}{
		{podinfoPage, url.Values{"tab": {"resources"}}, url.Values{}},
		{podinfoPage, url.Values{"tab": {"resources"}, "reason": {"ImagePullBackOff"}}, url.Values{"reason": {"ImagePullBackOff"}}},
		{podinfoPage, url.Values{"tab": {"resources"}, "node": {nodeService}, "focus": {nodeDeployment}}, url.Values{"node": {nodeService}, "focus": {nodeDeployment}}},
		{packagePage, url.Values{"tab": {"resources"}, "focus": {nodeSource}}, url.Values{"focus": {nodeSource}}},
		{podinfoPage, url.Values{"tab": {"yaml"}, "object": {deployment}}, url.Values{"node": {nodeDeployment}, "view": {"yaml"}}},
		{podinfoPage, url.Values{"tab": {"yaml"}, "object": {service}}, url.Values{"node": {nodeService}, "view": {"yaml"}}},
		{podinfoPage, url.Values{"tab": {"yaml"}, "object": {service}, "node": {nodeDeployment}, "focus": {nodePod}}, url.Values{"node": {nodeService}, "focus": {nodePod}, "view": {"yaml"}}},
		{cmPage, url.Values{"tab": {"yaml"}, "object": {"/Namespace//cert-manager"}}, url.Values{"node": {"obj:_/Namespace/_/cert-manager"}, "view": {"yaml"}}},
		{podinfoPage, url.Values{"tab": {"yaml"}, "node": {nodeService}}, url.Values{"node": {nodeService}, "view": {"yaml"}}},
		{podinfoPage, url.Values{"tab": {"yaml"}}, url.Values{"node": {nodePodinfo}, "view": {"yaml"}}},
		{packagePage, url.Values{"tab": {"yaml"}}, url.Values{"node": {"mp:pkg/podinfo"}, "view": {"yaml"}}},
		{podinfoPage, url.Values{"tab": {"yaml"}, "object": {"nonsense"}}, url.Values{"node": {nodePodinfo}, "view": {"yaml"}}},
	} {
		p := tc.page + "?" + tc.old.Encode()
		res := s.get(t, p)
		to, err := url.Parse(res.header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		got := to.Query()
		if got.Get("tab") == "overview" {
			got.Del("tab")
		}
		if res.status != http.StatusPermanentRedirect || to.Path != tc.page || to.Host != "" || got.Encode() != tc.want.Encode() {
			t.Errorf("%s answers %d to %q, want 308 to %s?%s", p, res.status, res.header.Get("Location"), tc.page, tc.want.Encode())
		}
	}
	if asked != 0 {
		t.Errorf("the redirects asked the read API %d times, want never", asked)
	}
}

// TestAnOldLinkToTheYAMLOfAnObject: what the old address showed stands there
// after the move.
func TestAnOldLinkToTheYAMLOfAnObject(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	res := s.get(t, podinfoPage+"?tab=yaml&object=apps/Deployment/default/podinfo-podinfo")
	if res.status != http.StatusPermanentRedirect {
		t.Fatalf("the old address answers %d", res.status)
	}
	o := overviewAt(t, s, res.header.Get("Location"))
	if o.side == nil || attr(o.side, "data-node") != nodeDeployment {
		t.Fatal("the details of the Deployment are not open")
	}
	if got := wordsOf(firstNode(o.side, isTag("pre"))); !strings.Contains(got, "kind: Deployment") {
		t.Errorf("its YAML is not there: %.120s", got)
	}
}

// --- Events ---

// eventLines are the rows of the table of events.
func eventLines(n *html.Node) []*html.Node {
	return descendants(n, func(e *html.Node) bool {
		return e.Data == "tr" && hasAttr(e, "data-type") && e.Parent != nil && e.Parent.Data == "tbody"
	})
}

// objectLink is the link of a row that filters by its object.
func objectLink(t *testing.T, row *html.Node) *html.Node {
	t.Helper()
	return firstNode(row, func(e *html.Node) bool { return e.Data == "a" && query(t, e).Has("resource") })
}

// eventsOf are the events that the read API has for an app, and the lines of
// its tab at the address with q.
func eventsOf(t *testing.T, s *site, page, q string) (doc v1.EventList, tab *html.Node, lines []*html.Node) {
	t.Helper()
	doc = apiDoc[v1.EventList](t, s, page+"/events?scope=all")
	tab = sectionAt(t, s, page+"?tab=events"+q, "events")
	return doc, tab, eventLines(tab)
}

// TestTheTabEventsIsATable: what happened, to which object, the message, how
// often and when last, the newest first, of every object of the app.
func TestTheTabEventsIsATable(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, page := range []string{podinfoPage, cliPage, packagePage} {
		doc, n, rows := eventsOf(t, s, page, "")
		if len(doc.Items) == 0 || len(rows) != len(doc.Items) {
			t.Fatalf("%s: the table has %d lines, want the %d events", page, len(rows), len(doc.Items))
		}
		if got := len(descendants(firstNode(n, isTag("thead")), isTag("th"))); got < 5 {
			t.Errorf("%s: the table has %d columns with a name, want five", page, got)
		}
		for i, row := range rows {
			e := doc.Items[i]
			words := wordsOf(row)
			if attr(row, "data-type") != e.Type || !strings.Contains(words, e.Reason) || !strings.Contains(words, strings.Join(strings.Fields(e.Note), " ")) {
				t.Errorf("%s: line %d reads %q, want %s %s with its message", page, i+1, words, e.Type, e.Reason)
			}
			if a := objectLink(t, row); a == nil || !strings.Contains(wordsOf(a), e.Regarding.Name) || !strings.Contains(wordsOf(a)+namesOf(a), e.Regarding.Kind) {
				t.Errorf("%s: line %d has no link with the name of %s %s", page, i+1, e.Regarding.Kind, e.Regarding.Name)
			}
			checkTimes(t, page, row, e.LastSeen.Format(time.RFC3339))
		}
		newest := func(a, b v1.Event) int { return b.LastSeen.Compare(*a.LastSeen) }
		if !slices.IsSortedFunc(doc.Items, newest) {
			t.Fatalf("%s: the read API does not give the newest first, so the test checks nothing", page)
		}
	}
	// Twice is told, in a cell of its own.
	_, _, rows := eventsOf(t, s, packagePage, "")
	if firstNode(rows[0], func(e *html.Node) bool { return e.Data == "td" && strings.Trim(wordsOf(e), "×x times") == "2" }) == nil {
		t.Errorf("an event that came twice does not say so: %s", wordsOf(rows[0]))
	}
}

// TestAWarningIsToldByASign: with a picture and a word or a name, which other
// lines do not have, so color alone never says it.
func TestAWarningIsToldByASign(t *testing.T) {
	_, _, rows := eventsOf(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage, "")
	warnings := 0
	for _, row := range rows {
		sign := firstNode(row, func(e *html.Node) bool { return e.Data == "svg" || e.Data == "img" })
		named := strings.Contains(wordsOf(row)+namesOf(row), eventWarning)
		if attr(row, "data-type") == eventWarning {
			warnings++
			if sign == nil || !named {
				t.Errorf("a warning has the sign %t and the word %t: %s", sign != nil, named, wordsOf(row))
			}
		} else if named {
			t.Errorf("a line that is no warning is named one: %s", wordsOf(row))
		}
	}
	if warnings != 2 {
		t.Errorf("%d lines are warnings, want the two of podinfo", warnings)
	}
}

// TestEventsSayWhatTheyAre: kept about an hour, and no state comes from them.
func TestEventsSayWhatTheyAre(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, page := range []string{podinfoPage, packagePage} {
		n := sectionAt(t, s, page+"?tab=events", "events")
		says(t, page, n, "hour", "state")
		if !regexp.MustCompile(`(?i)(states? never|no state)`).MatchString(wordsOf(n)) {
			t.Errorf("%s does not say that no state comes from events: %s", page, wordsOf(n))
		}
	}
}

// TestFromAnEventToAllEventsOfItsObject: the object of a line leads to its
// events alone, the field names it, and another filter stays.
func TestFromAnEventToAllEventsOfItsObject(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	_, _, rows := eventsOf(t, s, podinfoPage, "&type=Normal")
	var to string
	for _, row := range rows {
		if a := objectLink(t, row); a != nil && query(t, a).Get("resource") == "apps/Deployment/default/podinfo-podinfo" {
			to = attr(a, "href")
			if q := query(t, a); q.Get("type") != "Normal" || q.Get("tab") != "events" {
				t.Errorf("the link forgets the type or the tab: %s", to)
			}
		}
	}
	if to == "" {
		t.Fatal("no line leads to the events of the Deployment")
	}
	n := sectionAt(t, s, to, "events")
	rows = eventLines(n)
	if len(rows) != 1 || !strings.Contains(wordsOf(rows[0]), "ScalingReplicaSet") {
		t.Errorf("there are %d lines, want the one of the Deployment: %s", len(rows), wordsOf(n))
	}
	f := fieldLabelled(n, "Resource")
	if f == nil {
		t.Fatal("there is no field Resource")
	}
	if f.name != "resource" || !strings.Contains(f.chosen(), "podinfo-podinfo") {
		t.Errorf("the field %s reads %q, want the Deployment", f.name, f.chosen())
	}
}

// TestTheFieldsOfEvents: Resource offers what has events, and the app in any
// case; Type both types. Each option says how many, the first one is the empty
// choice in words, and a value that there is not is named and not applied.
func TestTheFieldsOfEvents(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	doc, n, _ := eventsOf(t, s, podinfoPage, "")
	count := map[string]int{"Normal": 0, "Warning": 0, "opmodel.dev/ModuleInstance/default/podinfo": 0}
	for _, e := range doc.Items {
		count[e.Type]++
		count[resourceOf(e.Regarding)]++
	}
	for label, name := range map[string]string{"Resource": "resource", "Type": "type"} {
		f := fieldLabelled(n, label)
		if f == nil || f.name != name || f.node.Data != "select" {
			t.Errorf("there is no select %s with the name %s", label, name)
			continue
		}
		if len(f.options) < 2 || f.options[0].value != "" || f.options[0].text == "" {
			t.Errorf("%s does not begin with an empty choice in words: %+v", label, f.options)
			continue
		}
		for _, o := range f.options[1:] {
			if want := " (" + strconv.Itoa(count[o.value]) + ")"; !strings.HasSuffix(o.text, want) {
				t.Errorf("%s offers %q for %q, want %q at its end", label, o.text, o.value, want)
			}
		}
	}
	if f := fieldLabelled(n, "Resource"); f != nil && len(f.options) != 1+5 {
		t.Errorf("Resource offers %d objects, want the app, the Deployment, the ReplicaSet and two Pods: %+v", len(f.options)-1, f.options)
	}
}

// TestTheTypeOfEvents: a type leaves the lines of this type, and a value that
// there is not leaves all of them and is named.
func TestTheTypeOfEvents(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	_, _, rows := eventsOf(t, s, podinfoPage, "")
	for _, row := range eventLines(sectionAt(t, s, podinfoPage+"?tab=events&type=Warning", "events")) {
		if attr(row, "data-type") != eventWarning {
			t.Errorf("type=Warning lists %s", wordsOf(row))
		}
	}
	bad := sectionAt(t, s, podinfoPage+"?tab=events&type=Loud&resource=/Pod/default/nope", "events")
	if got := len(eventLines(bad)); got != len(rows) {
		t.Errorf("values that there are not leave %d lines, want all %d", got, len(rows))
	}
	says(t, "the tab with values that there are not", bad, "ignored", "Loud", "nope")
}

// resourceOf is the value of an object in the field Resource, as old links
// carry it.
func resourceOf(r v1.ObjectRef) string {
	return r.Group + "/" + r.Kind + "/" + r.Namespace + "/" + r.Name
}

// TestAReasonOfEventsIsAChip: it filters, has no field, and a press takes it
// away and nothing else.
func TestAReasonOfEventsIsAChip(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	n := sectionAt(t, s, podinfoPage+"?tab=events&type=Warning&reason=Unhealthy", "events")
	rows := eventLines(n)
	if len(rows) != 2 || !strings.Contains(wordsOf(rows[0]), "Unhealthy") {
		t.Errorf("there are %d lines, want the two with this reason", len(rows))
	}
	chip := chipWith(n, "Unhealthy")
	if chip == nil {
		t.Fatalf("there is no chip for the reason, only %v", chipsOf(n))
	}
	if q := query(t, chip); q.Has("reason") || q.Get("type") != "Warning" || q.Get("tab") != "events" {
		t.Errorf("the chip leads to %s, want the same without the reason", attr(chip, "href"))
	}
	if fieldLabelled(n, "Reason") != nil {
		t.Error("the reason has a field too")
	}
	none := sectionAt(t, s, podinfoPage+"?tab=events&reason=NoSuchReason", "events")
	saysNot(t, "a reason that no event has", none, "in the last hour.")
	if len(eventLines(none)) != 0 || chipWith(none, "NoSuchReason") == nil {
		t.Errorf("a reason that no event has: %s", wordsOf(none))
	}
}

// TestNoEventInTheLastHour: it says so, and that the history goes further
// back, with the way there.
func TestNoEventInTheLastHour(t *testing.T) {
	s := ownerAs(t, apitest.F1(t), "/instances/default/podinfo/events", map[string]any{"items": []v1.Event{}})
	n := sectionAt(t, s, podinfoPage+"?tab=events", "events")
	says(t, "the empty tab", n, "last hour", "history")
	back := firstNode(n, func(e *html.Node) bool {
		return e.Data == "a" && strings.HasPrefix(attr(e, "href"), podinfoPage) && !query(t, e).Has("resource") && strings.TrimPrefix(query(t, e).Get("tab"), "overview") == ""
	})
	if back == nil {
		t.Error("the empty tab does not lead to the Overview")
	}
	if len(eventLines(n)) != 0 {
		t.Error("the empty tab has lines")
	}
	if got := tabCount(t, s.get(t, podinfoPage).body, "Events"); got != "0" && got != "" {
		t.Errorf("the tab counts %q", got)
	}
}

// TestEventsThatCouldNotBeRead: the tab says that some are left out, offers
// none of them, and neither the tab nor a field counts as if it were all.
func TestEventsThatCouldNotBeRead(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.DenyResources("pods"))
	n := sectionAt(t, s, podinfoPage+"?tab=events", "events")
	says(t, "the tab", n, "left out", "readable")
	if strings.Contains(wordsOf(n), "d9585d794-74b7v to") || strings.Contains(wordsOf(n), "Pulled") {
		t.Errorf("the tab has an event of a Pod: %s", wordsOf(n))
	}
	if f := fieldLabelled(n, "Resource"); f == nil || slices.ContainsFunc(f.options, func(o filterOption) bool { return strings.HasPrefix(o.value, "/Pod/") }) {
		t.Error("there is no field Resource, or it offers a Pod")
	}
	for _, p := range []string{podinfoPage, podinfoPage + "?tab=events", podinfoPage + "?tab=graph"} {
		if got := tabCount(t, s.get(t, p).body, "Events"); got != "" {
			t.Errorf("%s: the tab counts %q of a list that is not whole", p, got)
		}
	}
}

// TestTheTabEventsCarriesACount: how many lines it has without a filter, on
// every tab, and no other tab has a number. The count is a part that a live
// update can change, also where it is empty.
func TestTheTabEventsCarriesACount(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, want := range map[string]string{podinfoPage: "18", providerPage: "3"} {
		for _, q := range []string{"", "?tab=graph", "?tab=events", "?tab=events&type=Warning", "?tab=logs", "?tab=conditions"} {
			body := s.get(t, page+q).body
			labels, _, _ := stripOf(t, body)
			for _, label := range labels {
				if got := tabCount(t, body, label); (label == "Events" && got != want) || (label != "Events" && got != "") {
					t.Errorf("%s%s: the tab %s counts %q", page, q, label, got)
				}
			}
			n := findByID(parsed(t, body), "count-events")
			if n == nil || !strings.Contains(attr(n, "data-follow"), "activity:") {
				t.Errorf("%s%s: the count follows no events", page, q)
			}
		}
	}
	warnings := eventLines(sectionAt(t, s, podinfoPage+"?tab=events&type=Warning", "events"))
	if len(warnings) != 2 {
		t.Errorf("the list shows %d warnings beside the count, want 2", len(warnings))
	}
}

// TestInClusterEventsHaveNoWordOfTheController: neither of an event of the
// controller, nor of one without a name about an object of OPM. What the
// cluster itself writes stays.
func TestInClusterEventsHaveNoWordOfTheController(t *testing.T) {
	const (
		byController = "Applied 2 resources (2 created, 0 updated, 0 unchanged)"
		anonymousOP  = "A note with no reporter, about an OPM object."
	)
	objs := withAnonymousOPMEvent(t, apitest.F1(t), anonymousOP)
	for name, tc := range map[string]struct {
		site  *site
		notes bool
	}{"on the own computer": {newSite(t, objs, apitest.AllowAll), true}, "in the cluster": {newInClusterSite(t, objs, apitest.AllowAll), false}} {
		words := wordsOf(sectionAt(t, tc.site, podinfoPage+"?tab=events", "events"))
		for _, note := range []string{byController, anonymousOP} {
			if strings.Contains(words, note) != tc.notes {
				t.Errorf("%s: the message %q stands there: %t", name, note, !tc.notes)
			}
		}
		for _, want := range []string{"ReconciliationSucceeded", "ScalingReplicaSet", "Scaled up replica set"} {
			if !strings.Contains(words, want) {
				t.Errorf("%s: the tab lacks %q", name, want)
			}
		}
	}
}

// withAnonymousOPMEvent adds an event with no reporter about podinfo itself,
// made from one of the controller.
func withAnonymousOPMEvent(t *testing.T, objs []*unstructured.Unstructured, note string) []*unstructured.Unstructured {
	t.Helper()
	for _, o := range slices.Clone(objs) {
		about, _, _ := unstructured.NestedString(o.Object, "regarding", "name")
		if o.GetKind() == "Event" && o.GetNamespace() == "default" && about == "podinfo" && o.Object["reportingController"] == "opm-controller" {
			twin := o.DeepCopy()
			twin.SetName("anonymous-opm-event")
			twin.SetUID("00000000-0000-4000-8000-000000000001")
			delete(twin.Object, "reportingController")
			delete(twin.Object, "reportingInstance")
			twin.Object["note"] = note
			return append(objs, twin)
		}
	}
	t.Fatal("F1 holds no controller event of podinfo to copy")
	return nil
}

// --- Logs ---

// logOf is the one log of the tab, which names what it follows.
func logOf(t *testing.T, n *html.Node) *html.Node {
	t.Helper()
	logs := descendants(n, func(e *html.Node) bool { return hasAttr(e, "data-log-topic") })
	if len(logs) != 1 {
		t.Fatalf("the tab has %d logs, want one: %s", len(logs), wordsOf(n))
	}
	return logs[0]
}

// The first containers of the two Pods of podinfo, as topics of their logs.
const (
	firstLog  = "log:default/podinfo-podinfo-d9585d794-67j74/podinfo"
	secondLog = "log:default/podinfo-podinfo-d9585d794-74b7v/podinfo"
)

// TestTheTabLogsShowsOneContainer: the first of the first Pod, unless the
// address names another.
func TestTheTabLogsShowsOneContainer(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	n := sectionAt(t, s, podinfoPage+"?tab=logs", "logs")
	f := fieldLabelled(n, "Container")
	if f == nil || f.name != "log" || f.node.Data != "select" {
		t.Fatal("there is no select Container with the name log")
	}
	groups := descendants(f.node, isTag("optgroup"))
	if len(f.options) != 2 || len(groups) != 2 || !strings.Contains(attr(groups[0], "label"), "podinfo-podinfo-d9585d794-67j74") {
		t.Errorf("the field offers %+v in %d groups, want the container of each of the two Pods below its name", f.options, len(groups))
	}
	for _, tc := range []struct{ value, want string }{{"", firstLog}, {f.options[len(f.options)-1].value, secondLog}, {"log_nope_nope", firstLog}} {
		log := logOf(t, sectionAt(t, s, podinfoPage+"?tab=logs&log="+url.QueryEscape(tc.value), "logs"))
		if got := attr(log, "data-log-topic"); got != tc.want {
			t.Errorf("log=%s follows %q, want %s", tc.value, got, tc.want)
		}
	}
}

// TestTheLogHasItsPlace: the lines come over the stream, so the page has their
// place and the state.
func TestTheLogHasItsPlace(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	log := logOf(t, sectionAt(t, s, podinfoPage+"?tab=logs", "logs"))
	if got, before := attr(log, "data-log-topic"), attr(log, "data-log-previous"); got != firstLog || before == got || !strings.HasPrefix(before, firstLog) {
		t.Errorf("the log follows %q, and %q before the restart, want %s", got, before, firstLog)
	}
	lines := firstNode(log, func(e *html.Node) bool { return e.Data == "pre" && hasClass(e, "code") && hasClass(e, "log-lines") })
	if lines == nil || wordsOf(lines) != "" {
		t.Error("there is no empty pre.code.log-lines for the lines")
	}
	state := firstNode(log, withClass("log-state"))
	if firstNode(state, isCircle) == nil || wordsOf(firstNode(state, withClass("standing"))) == "" {
		t.Error("the state of the log is no circle with a word")
	}
}

// TestTheButtonsOfTheLog say in words what they do and that they are not
// pressed.
func TestTheButtonsOfTheLog(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	log := logOf(t, sectionAt(t, s, podinfoPage+"?tab=logs", "logs"))
	for name, label := range map[string]string{"data-log-before": "restart", "data-log-wrap": "wrap"} {
		b := firstNode(log, func(e *html.Node) bool { return e.Data == "button" && hasAttr(e, name) })
		if b == nil {
			t.Errorf("there is no button[%s]", name)
			continue
		}
		if attr(b, "aria-pressed") != "false" || attr(b, "type") != "button" || !strings.Contains(strings.ToLower(wordsOf(b)+namesOf(b)), label) {
			t.Errorf("button[%s] reads %q and is pressed %q", name, wordsOf(b), attr(b, "aria-pressed"))
		}
	}
}

// TestAContainerWithoutALogYet: one that never started has no log, and the tab
// leads to the events of its Pod. One that starts again and again has the log
// from before the restart.
func TestAContainerWithoutALogYet(t *testing.T) {
	broken := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	logAt := func(s *site, page, pod string) *html.Node {
		f := fieldLabelled(sectionAt(t, s, page+"?tab=logs", "logs"), "Container")
		if f == nil {
			t.Fatal("there is no field Container")
		}
		for _, o := range f.options {
			if strings.Contains(o.value, pod) {
				return sectionAt(t, s, page+"?tab=logs&log="+url.QueryEscape(o.value), "logs")
			}
		}
		t.Fatalf("the field does not offer a container of %s: %+v", pod, f.options)
		return nil
	}
	events := func(n *html.Node, pod string) *html.Node {
		return firstNode(n, func(e *html.Node) bool {
			return e.Data == "a" && query(t, e).Get("tab") == "events" && strings.HasPrefix(query(t, e).Get("resource"), "/Pod/") && strings.Contains(query(t, e).Get("resource"), pod)
		})
	}
	waiting := logAt(broken, podinfoPage, "794bd8c7fb-cc5ql")
	says(t, "a container that never started", waiting, "not started")
	if events(waiting, "794bd8c7fb-cc5ql") == nil {
		t.Error("a container that never started does not lead to the events of its Pod")
	}
	saysNot(t, "a container that runs", logAt(broken, podinfoPage, "d9585d794"), "not started", "restarting")

	commerce := newSite(t, apitest.F1WithCommerce(t, false), apitest.AllowAll)
	crashing := logAt(commerce, shopPage, "commerce-payments-7d9f8b6c5-9wzrt")
	says(t, "a container that crashes", crashing, "restart")
	saysNot(t, "a container that crashes", crashing, "not started")
}

// TestAnAppWithoutAPod: logs come from Pods, and nobody asks for one.
func TestAnAppWithoutAPod(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, want := range map[string]string{packagePage: "no pod yet", providerPage: "logs come from pods"} {
		n := sectionAt(t, s, page+"?tab=logs", "logs")
		says(t, page, n, "logs come from pods", want)
		if firstNode(n, func(e *html.Node) bool { return hasAttr(e, "data-log-topic") || e.Data == "pre" || e.Data == "select" }) != nil {
			t.Errorf("%s has a log, or a field to pick one", page)
		}
	}
	// Nobody may say that there is none where the reader may not see them.
	saysNot(t, "Pods that may not be read", sectionAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("pods")), podinfoPage+"?tab=logs", "logs"), "no pod yet")
}

// TestALatePodGetsALog: a Pod that appears while the page is open is offered
// by the next render, and the tab follows the app, so a refresh brings it.
func TestALatePodGetsALog(t *testing.T) {
	const late = "podinfo-podinfo-794bd8c7fb-cc5ql"
	offered := func(objs []*unstructured.Unstructured) string {
		n := sectionAt(t, newSite(t, objs, apitest.AllowAll), podinfoPage+"?tab=logs", "logs")
		if !follows(n, "instance:default/podinfo") {
			t.Errorf("the tab follows %q, want the app", attr(n, "data-follow"))
		}
		f := fieldLabelled(n, "Container")
		if f == nil {
			t.Fatal("there is no field Container")
		}
		out := ""
		for _, o := range f.options {
			out += o.value + " "
		}
		return out
	}
	if got := offered(apitest.F1(t)); strings.Contains(got, late) {
		t.Fatalf("the Pod is there before it came: %s", got)
	}
	if got := offered(apitest.F1Broken(t)); !strings.Contains(got, late) {
		t.Errorf("the Pod that came later is not offered: %s", got)
	}
}

// --- Conditions ---

// conditionLines are the lines of the table of the app, or of a claim.
func conditionLines(n *html.Node, of string) map[string]*html.Node {
	table := firstNode(n, func(e *html.Node) bool { return e.Data == "table" && attr(e, "data-of") == of })
	out := map[string]*html.Node{}
	for _, tr := range descendants(table, func(e *html.Node) bool { return e.Data == "tr" && hasAttr(e, "data-condition") }) {
		out[attr(tr, "data-condition")] = tr
	}
	return out
}

// checkConditions: each condition has a line with its status in the word of
// the cluster, its reason with what it means, its message and its time.
func checkConditions(t *testing.T, what string, lines map[string]*html.Node, want []v1.Condition) {
	t.Helper()
	if len(lines) != len(want) {
		t.Errorf("%s: %d lines, want %d", what, len(lines), len(want))
	}
	for i := range want {
		c := &want[i]
		row := lines[c.Type]
		if row == nil {
			t.Errorf("%s: %s has no line", what, c.Type)
			continue
		}
		if got := wordsOf(firstNode(row, withClass("standing"))); got != c.Status {
			t.Errorf("%s: %s reads %q, want the word of the cluster %q", what, c.Type, got, c.Status)
		}
		circle := attr(firstNode(row, isCircle), "data-state")
		if (c.Tone == "normal" && circle != "done") || (c.Tone == "abnormal" && circle != "error") || circle == "" {
			t.Errorf("%s: %s is %s and has the circle %q", what, c.Type, c.Tone, circle)
		}
		for _, text := range []string{c.Type, c.Reason, c.Meaning, c.Message} {
			if !strings.Contains(wordsOf(row), strings.Join(strings.Fields(text), " ")) {
				t.Errorf("%s: the line of %s lacks %q: %s", what, c.Type, text, wordsOf(row))
			}
		}
		if c.LastTransitionTime != nil {
			checkTimes(t, what+" "+c.Type, row, c.LastTransitionTime.Format(time.RFC3339))
		}
	}
}

// TestTheTabConditions: each condition of an app, as the controller wrote it.
func TestTheTabConditions(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	app := apiDoc[v1.Instance](t, s, podinfoPage).Conditions
	if len(app) < 3 {
		t.Fatalf("podinfo has %d conditions, so the test checks little", len(app))
	}
	n := sectionAt(t, s, podinfoPage+"?tab=conditions", "conditions")
	checkConditions(t, "podinfo", conditionLines(n, "app"), app)
	if got := len(descendants(n, isTag("table"))); got != 1 {
		t.Errorf("an app without a claim has %d tables, want one", got)
	}
	checkConditions(t, "the package", conditionLines(sectionAt(t, s, packagePage+"?tab=conditions", "conditions"), "app"), apiDoc[v1.Package](t, s, packagePage).Conditions)
	// In a cluster the controller's message is not served, and the rest is.
	in := newInClusterSite(t, apitest.F1(t), apitest.AllowAll)
	served := apiDoc[v1.Package](t, in, packagePage).Conditions
	checkConditions(t, "the package in a cluster", conditionLines(sectionAt(t, in, packagePage+"?tab=conditions", "conditions"), "app"), served)

	none := sectionAt(t, podinfoAs(t, apitest.F1(t), map[string]any{"conditions": []v1.Condition{}}), podinfoPage+"?tab=conditions", "conditions")
	if len(conditionLines(none, "app")) != 0 || !strings.Contains(strings.ToLower(wordsOf(none)), "no condition") {
		t.Errorf("an app without a condition does not say so: %s", wordsOf(none))
	}
}

// TestTheConditionsOfAClaim: a table of its own for each claim, below the one
// of the app. What the reader may not read says so.
func TestTheConditionsOfAClaim(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	var claimed []v1.Condition
	for _, r := range apiDoc[v1.Platform](t, s, "/platform").Registrations {
		if r.Name == backupClaim {
			claimed = r.Conditions
		}
	}
	n := sectionAt(t, s, providerPage+"?tab=conditions", "conditions")
	checkConditions(t, "the claim", conditionLines(n, backupClaim), claimed)
	tables := descendants(n, isTag("table"))
	order := make([]string, 0, len(tables))
	for _, table := range tables {
		order = append(order, attr(table, "data-of"))
	}
	if !slices.Equal(order, []string{"app", backupClaim}) {
		t.Errorf("the tables are of %q, want the app and then its claim", order)
	}
	for _, kind := range []string{"platforms", "transformerregistrations"} {
		n := sectionAt(t, newSite(t, apitest.F1(t), apitest.DenyResources(kind)), providerPage+"?tab=conditions", "conditions")
		if len(conditionLines(n, "app")) == 0 {
			t.Errorf("without %s the conditions of the app are gone too", kind)
		}
		if len(conditionLines(n, backupClaim)) != 0 {
			t.Errorf("without %s the claim has conditions", kind)
		}
		says(t, "the tab without "+kind, n, "locked", backupClaim)
	}
}

// --- every tab ---

// tabPages are the pages of this part of the portal that a browser can open.
var tabPages = []string{
	podinfoPage + "?tab=events", podinfoPage + "?tab=events&type=Warning&reason=Unhealthy", podinfoPage + "?tab=logs", podinfoPage + "?tab=conditions",
	providerPage + "?tab=provider", providerPage + "?tab=conditions", packagePage + "?tab=events", packagePage + "?tab=logs",
	"/providers", "/providers?pstatus=refused", "/catalogs", "/catalogs?csource=claim",
	catalogPage(opmCatalog), catalogPage(opmCatalog) + "&used=yes", catalogPage(opmCatalog) + "&tab=users", catalogPage(opmCatalog) + "&tab=events",
	catalogPage(backupCatalog), catalogPage(refusedCatalog),
}

// catalogPage is the address of the page of one catalog.
func catalogPage(path string) string { return "/catalog?path=" + url.QueryEscape(path) }

// TestEveryNewPageIsSound: in the new frame, readable by a screen reader, with
// no code in it, each id once, and a word or a name for each circle.
func TestEveryNewPageIsSound(t *testing.T) {
	s, in := newSite(t, apitest.F1(t), apitest.AllowAll), newInClusterSite(t, apitest.F1(t), apitest.AllowAll)
	for _, page := range tabPages {
		for _, site := range []*site{s, in} {
			res := site.get(t, page)
			if res.status != http.StatusOK {
				t.Errorf("GET %s = %d", page, res.status)
				continue
			}
			doc := parsed(t, res.body)
			if firstNode(doc, withClass("shell")) == nil {
				t.Errorf("%s does not stand in the new frame", page)
			}
			if got := res.header.Get("Content-Security-Policy"); got != PagePolicy {
				t.Errorf("%s has the policy %q", page, got)
			}
			checkAccessible(t, page, res.body)
			checkNoInlineCode(t, page, res.body)
			for _, c := range descendants(findByID(doc, "main"), isCircle) {
				if attr(c, "role") != "img" && !insideOf(c, ".standing") {
					t.Errorf("%s: a circle %q has neither a word nor a name", page, attr(c, "data-state"))
				}
			}
		}
	}
}

// TestNewPagesWriteClusterTextAsText: what the cluster holds never becomes
// markup, and it is shown.
func TestNewPagesWriteClusterTextAsText(t *testing.T) {
	s := newSite(t, hostileF1(t), apitest.AllowAll)
	shown := map[string]bool{}
	for _, page := range tabPages {
		res := s.get(t, page)
		if strings.Contains(res.body, "<script>alert") || strings.Contains(res.body, "<img src=x") {
			t.Errorf("%s writes cluster text as markup", page)
		}
		if strings.Contains(wordsOf(findByID(parsed(t, res.body), "main")), "<script>alert(1)</script>") {
			shown[strings.SplitN(page, "&reason", 2)[0]] = true
		}
	}
	for _, page := range []string{podinfoPage + "?tab=events", podinfoPage + "?tab=conditions", providerPage + "?tab=conditions", catalogPage(refusedCatalog)} {
		if !shown[page] {
			t.Errorf("%s does not show the text of the cluster at all, so the test checks nothing there", page)
		}
	}
	for _, page := range []string{"/catalog?path=" + url.QueryEscape(`"><script>alert(1)</script>`), "/providers?pq=" + url.QueryEscape(`"><script>alert(1)</script>`), "/catalogs?cq=" + url.QueryEscape(`"><img src=x onerror=alert(1)>`), catalogPage(opmCatalog) + "&q=" + url.QueryEscape(`"><script>alert(1)</script>`)} {
		if body := s.get(t, page).body; strings.Contains(body, "<script>alert") || strings.Contains(body, "<img src=x") {
			t.Errorf("%s writes its own address as markup", page)
		}
	}
}

// TestSignedOutAndUnknown: without a session each page is the sign-in page, and
// an app or a catalog that there is not is not found.
func TestSignedOutAndUnknown(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, page := range tabPages {
		if res := s.get(t, page, anonymous); res.status != http.StatusUnauthorized || !strings.Contains(res.body, "You are not signed in") {
			t.Errorf("GET %s without a session = %d", page, res.status)
		}
	}
	for _, page := range []string{"/instances/default/nope?tab=events", "/instances/default/nope?tab=conditions", catalogPage("example.com/nothing@v1"), "/catalog"} {
		if res := s.get(t, page); res.status != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", page, res.status)
		}
	}
}

// TestALogBehindALockedKind: a reader who may not list Jobs sees no Pod of the
// app, and the page does not say that the Pods may not be read.
func TestALogBehindALockedKind(t *testing.T) {
	n := sectionAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("jobs")), podinfoPage+"?tab=logs", "logs")
	if firstNode(n, func(e *html.Node) bool { return hasAttr(e, "data-log-topic") }) != nil {
		t.Skip("the Pods are there, so there is nothing to say")
	}
	says(t, "the tab", n, "no pod could be read", "some objects of this app could not be read")
	saysNot(t, "the tab", n, "you may read", "runs none")
}
