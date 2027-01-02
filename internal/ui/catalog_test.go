package ui

import (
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

// This file holds the page with the catalogs and the page of one catalog: what
// it holds, where the portal knows that from, and what it says when it does
// not know.

// catalogAt is a catalog that the Platform subscribes to and has.
func catalogAt(p *v1.Platform, path, version string) {
	yes := true
	p.Subscriptions = append(p.Subscriptions, v1.Subscription{Catalog: path, Version: version, Enable: &yes})
	p.Catalogs = append(p.Catalogs, v1.Catalog{Catalog: path, Version: version, Enabled: true, Source: "Subscription"})
}

// using is a Platform that uses these versions of OPM's catalog, beside the
// one of the backup provider, and these apps with the contracts they use.
func using(t *testing.T, catalogs [][2]string, uses map[string][]string) *site {
	t.Helper()
	return having(t, apitest.F1(t), func(p *v1.Platform, is *v1.InstanceList) {
		p.Subscriptions = nil
		p.Catalogs = slices.DeleteFunc(p.Catalogs, func(c v1.Catalog) bool { return c.Catalog == opmCatalog })
		for _, c := range catalogs {
			catalogAt(p, c[0], c[1])
		}
		is.Items = nil
		for name, contracts := range uses {
			is.Items = append(is.Items, *app("shop", name, "Applied", "Healthy", func(it *v1.InstanceSummary) { it.RenderContracts = contracts }).instance)
		}
	})
}

// opmName is the full name of a contract of OPM's catalog.
func opmName(name string) string { return "opmodel.dev/catalogs/opm/" + name }

var (
	oldContainer = opmName("resources/container@v1beta1")
	newContainer = opmName("resources/container@v1beta2")
	twoCatalogs  = [][2]string{{opmCatalog, "4.11.0"}, {opmFive, "5.0.0"}}
)

// --- the page Catalogs ---

// TestCatalogsOnF1: each catalog with its state in words, its version and
// where it comes from, and a press leads to its page.
func TestCatalogsOnF1(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	if got := wordsOf(firstNode(parsed(t, s.get(t, "/catalogs").body), isTag("h1"))); got != "Catalogs" {
		t.Errorf("the page is titled %q", got)
	}
	if got := listed(t, s, "/catalogs"); len(got) != 3 {
		t.Errorf("the page lists %q, want three catalogs", got)
	}
	for path, want := range map[string]struct {
		circle, word, version string
		from                  []string
	}{
		opmCatalog:     {"done", "In use", "4.6.0", []string{"Platform subscribes"}},
		backupCatalog:  {"done", "In use", "0.1.0", []string{"backup-provider"}},
		refusedCatalog: {"planned", "Not in use", "0.1.0", []string{refusedClaim}},
	} {
		row := lineOf(t, s, "/catalogs", "catalog/"+path)
		if circle, word := stateIn(row); word != want.word || circle != want.circle {
			t.Errorf("%s reads %q with the circle %q, want %q with %q", path, word, circle, want.word, want.circle)
		}
		says(t, path, row, append([]string{path, want.version}, want.from...)...)
		if u, err := url.Parse(opens(row)); err != nil || u.Path != "/catalog" || u.Query().Get("path") != path {
			t.Errorf("the line of %s leads to %q", path, opens(row))
		}
	}
}

// TestTheStateOfACatalog: what the Platform wants and does not have is not
// loaded, and what it switched off is not in use either.
func TestTheStateOfACatalog(t *testing.T) {
	off := false
	s := having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) {
		p.Subscriptions = append(p.Subscriptions,
			v1.Subscription{Catalog: "example.com/wanted@v1", Version: "1.0.0"}, v1.Subscription{Catalog: "example.com/off@v1", Version: "2.0.0", Enable: &off})
		p.Catalogs = append(p.Catalogs, v1.Catalog{Catalog: "example.com/stopped@v1", Version: "3.0.0", Enabled: false, Source: "Subscription"})
	})
	for path, want := range map[string]string{
		"example.com/wanted@v1": "Not loaded", "example.com/off@v1": "Switched off", "example.com/stopped@v1": "Switched off",
		opmCatalog: "In use", refusedCatalog: "Not in use",
	} {
		if circle, word := stateIn(lineOf(t, s, "/catalogs", "catalog/"+path)); word != want || circle == "" || (circle == "done") != (want == "In use") {
			t.Errorf("%s reads %q with the circle %q, want %q", path, word, circle, want)
		}
	}
}

// TestTwoVersionsOfACatalog: each has a line and a page of its own.
func TestTwoVersionsOfACatalog(t *testing.T) {
	s := using(t, twoCatalogs, nil)
	for _, c := range twoCatalogs {
		row := lineOf(t, s, "/catalogs", "catalog/"+c[0])
		says(t, c[0], row, "In use", c[1])
		head := findByID(parsed(t, s.get(t, catalogPage(c[0])).body), "catalog-head")
		if !strings.Contains(wordsOf(head), c[1]) || !strings.Contains(strings.ReplaceAll(wordsOf(head), " ", ""), c[0]) {
			t.Errorf("the page of %s says %q", c[0], wordsOf(head))
		}
	}
}

// TestCatalogsThatMayNotBeRead: without the Platform the page is locked and
// names none. Without the claims it has those of the Platform, and says that
// the rest is locked. None at all says so.
func TestCatalogsThatMayNotBeRead(t *testing.T) {
	res := newSite(t, apitest.F1(t), apitest.DenyResources("platforms")).get(t, "/catalogs")
	main := findByID(parsed(t, res.body), "main")
	says(t, "without the Platform", main, "Catalogs", "locked")
	saysNot(t, "without the Platform", main, opmCatalog, backupCatalog, refusedCatalog, "no catalog")

	s := newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations"))
	says(t, "without the claims", lineOf(t, s, "/catalogs", "catalog/"+opmCatalog), "In use")
	main = findByID(parsed(t, s.get(t, "/catalogs").body), "main")
	says(t, "without the claims", main, "locked")

	s = having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) {
		p.Subscriptions, p.Catalogs, p.Registrations = nil, []v1.Catalog{}, []v1.Registration{}
	})
	main = findByID(parsed(t, s.get(t, "/catalogs").body), "main")
	says(t, "no catalog at all", main, "no catalog")
}

// --- what no provider brings ---

// missingOf serves F1 with this status and message of ContractsFulfilled.
func missingOf(t *testing.T, status, message string) *html.Node {
	t.Helper()
	s := having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) {
		for i := range p.Conditions {
			if p.Conditions[i].Type == "ContractsFulfilled" {
				p.Conditions[i].Status, p.Conditions[i].Message = status, message
			}
		}
	})
	return findByID(parsed(t, s.get(t, "/catalogs").body), "missing")
}

// foldedIn is what stands in the folded parts of n.
func foldedIn(n *html.Node) string {
	out := ""
	for _, d := range descendants(n, func(e *html.Node) bool { return e.Data == "details" && !hasAttr(e, "open") }) {
		out += wordsOf(d) + " "
	}
	return out
}

// TestWhatNoProviderBrings: the name of each contract, as something that
// waits, with the message of the controller folded below.
func TestWhatNoProviderBrings(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	n := findByID(parsed(t, s.get(t, "/catalogs").body), "missing")
	if n == nil {
		t.Fatal("the page has no #missing")
	}
	if got := descendants(n, func(e *html.Node) bool { return hasAttr(e, "data-contract") }); len(got) != 1 || attr(got[0], "data-contract") != backupCommand || !strings.Contains(wordsOf(got[0]), "backup-command@v1alpha1") {
		t.Errorf("it names %d contracts, want backup-command: %s", len(got), wordsOf(n))
	}
	says(t, "the notice", n, "no provider", "yet")
	const message = "is defined by an enabled catalog and implemented by nothing on the platform"
	if !strings.Contains(foldedIn(n), message) || strings.Count(wordsOf(n), message) != 1 {
		t.Errorf("the message of the controller is not folded: %s", wordsOf(n))
	}
	// Without an id a live update closes it again.
	for _, e := range descendants(n, isTag("details")) {
		if attr(e, "id") == "" {
			t.Error("the message folds without an id")
		}
	}
	if hasAttr(n, "role") || firstNode(n, func(e *html.Node) bool { return isCircle(e) && attr(e, "data-state") == "error" }) != nil {
		t.Error("what waits is told as an error")
	}
	if list := findByID(parsed(t, s.get(t, "/catalogs").body), "list"); findByID(list, "missing") != nil {
		t.Error("the notice stands in the table and not below it")
	}
	two := missingOf(t, "False", "2 provider-fulfilled contracts are defined by an enabled catalog and implemented by nothing on the platform; a module demanding one will not resolve until a provider registers:\n"+
		"  "+backupCommand+" (defined by "+opmCatalog+")\n  "+opmName("traits/backup@v1alpha2")+" (defined by "+opmFive+")")
	contracts := descendants(two, func(e *html.Node) bool { return hasAttr(e, "data-contract") })
	got := make([]string, 0, len(contracts))
	for _, e := range contracts {
		got = append(got, attr(e, "data-contract"))
	}
	if !slices.Equal(got, []string{backupCommand, opmName("traits/backup@v1alpha2")}) {
		t.Errorf("of two contracts it names %q", got)
	}
}

// TestNothingIsMissing: no notice when every contract has a provider.
func TestNothingIsMissing(t *testing.T) {
	if n := missingOf(t, "True", "every provider-fulfilled contract is implemented"); n != nil {
		t.Errorf("nothing is missing, and the page says %q", wordsOf(n))
	}
}

// TestAMessageInAnotherForm: the notice says what it knows and shows the
// message whole. In a cluster there is no message at all.
func TestAMessageInAnotherForm(t *testing.T) {
	const message = "some contracts wait; see the log of the controller for their names"
	n := missingOf(t, "False", message)
	says(t, "a message in another form", n, "contracts", "no provider", message)
	if strings.Contains(foldedIn(n), message) {
		t.Error("the message is folded, and nothing else says what is missing")
	}
	if firstNode(n, func(e *html.Node) bool { return hasAttr(e, "data-contract") }) != nil {
		t.Errorf("the notice names a contract out of a message that it does not know: %s", wordsOf(n))
	}
	in := newInClusterSite(t, apitest.F1(t), apitest.AllowAll)
	n = findByID(parsed(t, in.get(t, "/catalogs").body), "missing")
	says(t, "in a cluster", n, "contracts", "no provider")
	saysNot(t, "in a cluster", n, "implemented by nothing", "backup-command")
}

// TestOldFiltersOfCatalogs: links from before still do what they did.
func TestOldFiltersOfCatalogs(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	all := listed(t, s, "/catalogs")
	opm, backup, refused := "catalog/"+opmCatalog, "catalog/"+backupCatalog, "catalog/"+refusedCatalog
	fit := func(want ...string) []string {
		out := []string{}
		for _, k := range all {
			if slices.Contains(want, k) {
				out = append(out, k)
			}
		}
		return out
	}
	checkOldFilters(t, s, "/catalogs", 3, []oldFilter{
		{"/catalogs?csource=subscription", fit(opm), "Subscription", "/catalogs"},
		{"/catalogs?csource=registration", fit(backup), "Source:", "/catalogs"},
		{"/catalogs?csource=claim", fit(refused), "Source:", "/catalogs"},
		{"/catalogs?claimed=yes", fit(backup, refused), "Claimed", "/catalogs"},
		{"/catalogs?claimed=no", fit(opm), "Claimed", "/catalogs"},
		{"/catalogs?cq=backup", fit(backup), "backup", "/catalogs"},
		{"/catalogs?cq=testing&claimed=yes", fit(backup, refused), "testing", "/catalogs?claimed=yes"},
	})
}

// --- the page of one catalog ---

// catalogOf is the page of a catalog, taken apart.
type catalogOf struct {
	body           string
	main, head     *html.Node
	trouble, about *html.Node
	contents       *html.Node
}

func catalogPageAt(t *testing.T, s *site, address string) catalogOf {
	t.Helper()
	res := s.get(t, address)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d", address, res.status)
	}
	c := catalogOf{body: res.body, main: findByID(parsed(t, res.body), "main")}
	c.head, c.trouble, c.about, c.contents = findByID(c.main, "catalog-head"), findByID(c.main, "trouble"), findByID(c.main, "about"), findByID(c.main, "contents")
	if c.head == nil || c.head.Data != "header" || !hasClass(c.head, "head") {
		t.Fatalf("%s has no header.head#catalog-head", address)
	}
	return c
}

// contentsAt is the page of a catalog with its contents, which have to be
// there, and "About" beside them.
func contentsAt(t *testing.T, s *site, address string) catalogOf {
	t.Helper()
	c := catalogPageAt(t, s, address)
	if c.contents == nil || c.about == nil {
		t.Fatalf("%s has no #contents or no #about", address)
	}
	return c
}

// members are the lines of the contents by the full name of their contract.
func (c catalogOf) members() map[string]*html.Node {
	out := map[string]*html.Node{}
	for _, li := range descendants(c.contents, func(e *html.Node) bool { return e.Data == "li" && hasAttr(e, "data-member") }) {
		out[attr(li, "data-member")] = li
	}
	return out
}

// TestTheHeadOfACatalog: back to all of them, its short name as the title, its
// whole path and version, and the documentation of this version.
func TestTheHeadOfACatalog(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for path, want := range map[string]struct{ title, version, docs string }{
		opmCatalog: {"opm", "4.6.0", docsOfOPM + "4.6/"}, backupCatalog: {"backup", "0.1.0", ""}, refusedCatalog: {"refused-claim-fixture-absent", "0.1.0", ""},
	} {
		c := catalogPageAt(t, s, catalogPage(path))
		if back := firstNode(c.head, withClass("back")); back == nil || attr(back, "href") != "/catalogs" || wordsOf(back)+namesOf(back) == "" {
			t.Errorf("%s: the head has no named link back to Catalogs", path)
		}
		if got := wordsOf(firstNode(c.head, isTag("h1"))); !strings.HasPrefix(got, want.title) {
			t.Errorf("%s is titled %q", path, got)
		}
		says(t, path, c.head, want.version)
		if !strings.Contains(strings.ReplaceAll(wordsOf(c.head), " ", ""), path) {
			t.Errorf("the head of %s lacks its path: %s", path, wordsOf(c.head))
		}
		if got := docLink(t, c.head); got != want.docs {
			t.Errorf("%s leads to the documentation at %q, want %q", path, got, want.docs)
		}
		labels, open, _ := stripOf(t, c.body)
		if !slices.Equal(labels, []string{"Contents", "Used by", "Events"}) || open != "Contents" {
			t.Errorf("%s has the tabs %q with %q open", path, labels, open)
		}
		for _, label := range labels {
			if got := tabCount(t, c.body, label); got != "" {
				t.Errorf("%s: the tab %s counts %q", path, label, got)
			}
		}
	}
}

// TestTheTabsOfACatalog: the old tab of the claims, and one that there is not,
// open the contents. The path stays in each link.
func TestTheTabsOfACatalog(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for tab, want := range map[string]string{"": "Contents", "contents": "Contents", "claims": "Contents", "nonsense": "Contents", "users": "Used by", "events": "Events"} {
		c := catalogPageAt(t, s, catalogPage(opmCatalog)+"&tab="+tab)
		_, open, links := stripOf(t, c.body)
		if open != want {
			t.Errorf("tab=%s opens %q, want %q", tab, open, want)
		}
		for label, a := range links {
			if q := query(t, a); q.Get("path") != opmCatalog {
				t.Errorf("tab=%s: the tab %s leads to %s", tab, label, attr(a, "href"))
			}
		}
		parts := map[string]bool{"Contents": c.contents != nil, "Used by": findByID(c.main, "users") != nil, "Events": findByID(c.main, "events") != nil}
		for label, there := range parts {
			if there != (label == want) {
				t.Errorf("tab=%s: the part of %q is there: %t", tab, label, there)
			}
		}
	}
}

// TestTheContentsOfTwoVersions: each page has the members of its own version
// with their sentence and their page, in groups, without any request for them.
func TestTheContentsOfTwoVersions(t *testing.T) {
	s := using(t, twoCatalogs, nil)
	for _, tc := range []struct{ path, docs, has, lacks string }{
		{opmCatalog, docsOfOPM + "4.11/", oldContainer, newContainer}, {opmFive, docsOfOPM + "5.0/", newContainer, oldContainer},
	} {
		c := contentsAt(t, s, catalogPage(tc.path))
		members := c.members()
		if members[tc.has] == nil || members[tc.lacks] != nil || len(members) != 44 {
			t.Errorf("%s has %d members, %s: %t, %s: %t", tc.path, len(members), tc.has, members[tc.has] != nil, tc.lacks, members[tc.lacks] != nil)
			continue
		}
		says(t, tc.has, members[tc.has], "container", tc.has[strings.Index(tc.has, "@")+1:], "The main container of a workload: image, ports, environment, probes and resources")
		for name, li := range members {
			kindAndName, _, _ := strings.Cut(strings.TrimPrefix(name, opmName("")), "@")
			if got := docLink(t, li); got != tc.docs+kindAndName+"/" {
				t.Errorf("%s leads to %q, want %q", name, got, tc.docs+kindAndName+"/")
			}
		}
		checkGroups(t, c)
		if got := docLink(t, c.head); got != tc.docs {
			t.Errorf("%s: the button leads to %q, want %q", tc.path, got, tc.docs)
		}
	}
}

// checkGroups: 13 resources, 26 traits and 5 blueprints, each below a heading.
func checkGroups(t *testing.T, c catalogOf) {
	t.Helper()
	groups := map[string]int{}
	for _, sec := range descendants(c.contents, func(e *html.Node) bool { return e.Data == "section" && hasAttr(e, "data-kind") }) {
		groups[attr(sec, "data-kind")] = len(descendants(sec, func(e *html.Node) bool { return hasAttr(e, "data-member") }))
		if firstNode(sec, func(e *html.Node) bool { return e.Data == "h2" || e.Data == "h3" }) == nil {
			t.Errorf("the group %s has no heading", attr(sec, "data-kind"))
		}
	}
	if groups["resource"] != 13 || groups["trait"] != 26 || groups["blueprint"] != 5 || len(groups) != 3 {
		t.Errorf("the groups hold %v, want 13 resources, 26 traits and 5 blueprints", groups)
	}
}

// TestAContractThatAProviderBrings: which app does, or that none does here.
// Any other contract says nothing of a provider.
func TestAContractThatAProviderBrings(t *testing.T) {
	members := contentsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), catalogPage(opmCatalog)).members()
	for contract, want := range map[string]string{backupTrait: "provided by backup-provider", backupCommand: "no provider"} {
		if members[contract] == nil {
			t.Fatalf("the contents lack %s", contract)
		}
		says(t, contract, members[contract], want)
	}
	saysNot(t, "a contract of the catalog itself", members[oldContainer], "provide")
	// Without the claims nobody knows whether one brings it.
	members = contentsAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")), catalogPage(opmCatalog)).members()
	saysNot(t, "a contract of a provider without the claims", members[backupCommand], "no provider")
	// A claim that was refused, or that is not active, brings nothing.
	s := claimed(t, apitest.F1(t), func(r *v1.Registration) { r.Verdict, r.Accepted, r.Active = "Refused", false, false })
	saysNot(t, "a contract whose claim was refused", contentsAt(t, s, catalogPage(opmCatalog)).members()[backupTrait], "provided by")
}

// TestHowManyAppsUseAContract: each says by how many, and leads to them. A
// blueprint has no number, because the cluster does not record it.
func TestHowManyAppsUseAContract(t *testing.T) {
	s := using(t, twoCatalogs, map[string][]string{"one": {oldContainer, newContainer}, "two": {oldContainer}})
	c := contentsAt(t, s, catalogPage(opmCatalog))
	li := c.members()[oldContainer]
	says(t, "a contract that two apps use", li, "2 apps")
	to := firstNode(li, func(e *html.Node) bool { return e.Data == "a" && query(t, e).Get("tab") == "users" })
	if to == nil || query(t, to).Get("contract") != oldContainer || query(t, to).Get("path") != opmCatalog {
		t.Errorf("the number does not lead to the apps with this contract: %s", attr(to, "href"))
	}
	says(t, "the contract of the other version", contentsAt(t, s, catalogPage(opmFive)).members()[newContainer], "1 app")
	for name, li := range c.members() {
		if name != oldContainer && strings.Contains(wordsOf(li), " app") && firstNode(li, func(e *html.Node) bool { return e.Data == "a" && query(t, e).Get("tab") == "users" }) != nil {
			t.Errorf("%s has a number, and no app uses it: %s", name, wordsOf(li))
		}
	}
	blueprints := firstNode(c.contents, func(e *html.Node) bool { return attr(e, "data-kind") == "blueprint" })
	says(t, "the group of the blueprints", blueprints, "records only the resources and traits")
	for name, rule := range map[string]apitest.Rule{"one namespace": onlyInDefault("moduleinstances"), "none": apitest.DenyResources("moduleinstances")} {
		c := contentsAt(t, newSite(t, apitest.F1(t), rule), catalogPage(opmCatalog))
		if a := firstNode(c.contents, func(e *html.Node) bool { return e.Data == "a" && query(t, e).Has("contract") }); a != nil {
			t.Errorf("%s: a contract says %q, and the list of apps is not whole", name, wordsOf(a))
		}
	}
}

// TestTheContentsAreFiltered: by a search in name and sentence, by kind, and
// by whether an app here uses them. The filters stand in the address.
func TestTheContentsAreFiltered(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	all := contentsAt(t, s, catalogPage(opmCatalog)).members()
	used := map[string]bool{}
	for _, it := range apiDoc[v1.InstanceList](t, s, "/instances").Items {
		for _, c := range it.RenderContracts {
			used[c] = true
		}
	}
	isKind := func(kind string) func(string) bool {
		return func(c string) bool { return strings.HasPrefix(c, opmName(kind+"s/")) }
	}
	for q, fits := range map[string]func(string) bool{
		"q=ROUTE":             func(c string) bool { return strings.Contains(strings.ToLower(wordsOf(all[c])), "route") },
		"q=persistent+state":  func(c string) bool { return strings.Contains(wordsOf(all[c]), "persistent state") },
		"kind=trait":          isKind("trait"),
		"kind=blueprint":      isKind("blueprint"),
		"used=yes":            func(c string) bool { return used[c] },
		"used=no":             func(c string) bool { return !used[c] && !isKind("blueprint")(c) },
		"kind=trait&used=yes": func(c string) bool { return used[c] && isKind("trait")(c) },
	} {
		c := contentsAt(t, s, catalogPage(opmCatalog)+"&"+q)
		got := c.members()
		checkMembers(t, q, got, all, fits)
		if strings.HasPrefix(q, "used=yes") {
			for name, li := range got {
				if firstNode(li, func(e *html.Node) bool { return e.Data == "a" && query(t, e).Get("tab") == "users" }) == nil {
					t.Errorf("%s is used and has no number", name)
				}
			}
		}
	}
	if got := len(contentsAt(t, s, catalogPage(opmCatalog)+"&kind=glowing").members()); got != len(all) {
		t.Errorf("a kind that there is not leaves %d members, want all", got)
	}
}

// checkMembers: of all members, got are exactly the ones that fit.
func checkMembers(t *testing.T, q string, got, all map[string]*html.Node, fits func(string) bool) {
	t.Helper()
	want := 0
	for name := range all {
		if fits(name) {
			want++
		}
		if (got[name] != nil) != fits(name) {
			t.Errorf("%s lists %s: %t, want %t", q, name, got[name] != nil, fits(name))
		}
	}
	if want == 0 || want == len(all) {
		t.Fatalf("%s fits %d of %d, so the test checks nothing", q, want, len(all))
	}
}

// TestTheFieldsOfTheContents: a field for each filter, in a form that stays at
// this catalog.
func TestTheFieldsOfTheContents(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	form := firstNode(contentsAt(t, s, catalogPage(opmCatalog)+"&used=yes&kind=trait&q=backup").main, isTag("form"))
	if form == nil {
		t.Fatal("the contents have no form")
	}
	for _, name := range []string{"q", "kind", "used"} {
		if firstNode(form, func(e *html.Node) bool {
			return (e.Data == "input" || e.Data == "select") && attr(e, "type") != "hidden" && attr(e, "name") == name
		}) == nil {
			t.Errorf("there is no field %s", name)
		}
	}
	if kept := firstNode(form, func(e *html.Node) bool { return attr(e, "name") == "path" }); kept == nil || attr(kept, "value") != opmCatalog {
		t.Error("the form forgets which catalog it is")
	}
}

// TestUsedHereNeedsTheWholeList: who may not read all apps cannot be told which
// contracts no app uses, so that filter is not offered and has no effect.
func TestUsedHereNeedsTheWholeList(t *testing.T) {
	for name, rule := range map[string]apitest.Rule{"one namespace": onlyInDefault("moduleinstances"), "none": apitest.DenyResources("moduleinstances")} {
		s := newSite(t, apitest.F1(t), rule)
		all := len(contentsAt(t, s, catalogPage(opmCatalog)).members())
		for _, used := range []string{"yes", "no"} {
			c := contentsAt(t, s, catalogPage(opmCatalog)+"&used="+used)
			if got := len(c.members()); got != all || all == 0 {
				t.Errorf("%s: used=%s leaves %d of %d contracts, and the portal cannot know", name, used, got, all)
			}
			if firstNode(c.main, func(e *html.Node) bool { return e.Data == "select" && attr(e, "name") == "used" }) != nil {
				t.Errorf("%s: the field Used here is offered", name)
			}
		}
	}
}

// TestNothingInTheContentsFits: the page says so and offers to clear the
// filters.
func TestNothingInTheContentsFits(t *testing.T) {
	c := contentsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), catalogPage(opmCatalog)+"&q=zzz&kind=trait")
	if n := len(c.members()); n != 0 {
		t.Errorf("a search for zzz finds %d", n)
	}
	says(t, "the empty contents", c.contents, "nothing", "clear")
	clearing := firstNode(c.contents, func(e *html.Node) bool {
		return e.Data == "a" && strings.Contains(strings.ToLower(wordsOf(e)+namesOf(e)), "clear")
	})
	if clearing == nil || query(t, clearing).Get("path") != opmCatalog || query(t, clearing).Has("q") || query(t, clearing).Has("kind") {
		t.Errorf("to clear leads to %q", attr(clearing, "href"))
	}
}

// TestAVersionThatThePortalDoesNotKnow: it says so, lists what the apps here
// use, and leads to the overview of all versions. Nothing of another version
// stands there.
func TestAVersionThatThePortalDoesNotKnow(t *testing.T) {
	for _, version := range []string{"5.99.0", "5.1.0-rc.1", ""} {
		s := using(t, [][2]string{{opmFive, version}}, map[string][]string{"one": {newContainer}, "two": {opmName("traits/brand-new@v1beta2"), oldContainer}})
		c := contentsAt(t, s, catalogPage(opmFive))
		says(t, "version "+version, c.contents, "does not know")
		members := c.members()
		if members[newContainer] == nil || members[opmName("traits/brand-new@v1beta2")] == nil || len(members) > 3 {
			t.Errorf("%s: it lists %d contracts, want what the apps here use", version, len(members))
		}
		for name, li := range members {
			if strings.Contains(wordsOf(li), "The main container of a workload") {
				t.Errorf("%s: %s has the sentence of another version", version, name)
			}
			if got := docLink(t, li); got != "" {
				t.Errorf("%s: %s leads to %q", version, name, got)
			}
		}
		if got := docLink(t, c.main); got != docsOfOPM {
			t.Errorf("%s: the page leads to %q, want the overview %s", version, got, docsOfOPM)
		}
		if version != "" && !strings.Contains(wordsOf(c.head), version) {
			t.Errorf("the head lacks the version %s", version)
		}
	}
	// Who may not see the apps learns that, and not that none uses it.
	c := contentsAt(t, mountUnknown(t, apitest.DenyResources("moduleinstances")), catalogPage(opmFive))
	says(t, "an unknown version without the apps", c.contents, "does not know", "locked")
	saysNot(t, "an unknown version without the apps", c.contents, "no app uses")
	// One who sees some of them sees no number, and that there may be more.
	c = contentsAt(t, mountUnknown(t, onlyInDefault("moduleinstances")), catalogPage(opmFive))
	head := wordsOf(firstNode(c.contents, isTag("h2")))
	if len(c.members()) == 0 || strings.ContainsAny(head, "0123456789") {
		t.Errorf("of a list that is not whole the page shows %d contracts below %q, want some and no number", len(c.members()), head)
	}
	says(t, "an unknown version with some of the apps", c.contents, "there may be more")
	// No answer is no lock.
	c = contentsAt(t, mountUnknown(t, nil), catalogPage(opmFive))
	saysNot(t, "an unknown version while the cluster does not answer", c.main, "you may not", "locked", "no module instance records")
}

// TestAProviderWithoutAnApp: a claim that is accepted and active brings its
// contract, also where the reader sees no app that holds it.
func TestAProviderWithoutAnApp(t *testing.T) {
	for name, s := range map[string]*site{
		"the app may not be read": newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances")),
		"no app holds it":         claimed(t, apitest.F1(t), func(r *v1.Registration) { r.HeldBy = nil }),
	} {
		li := contentsAt(t, s, catalogPage(opmCatalog)).members()[backupTrait]
		if li == nil {
			t.Fatalf("%s: the catalog lacks %s", name, backupTrait)
		}
		says(t, name, li, "provided by", backupClaim)
		saysNot(t, name, li, "no provider")
	}
}

// mountUnknown is a Platform with a version that nobody knows, for a reader
// with these rights. Without a rule the list of instances fails.
func mountUnknown(t *testing.T, rule apitest.Rule) *site {
	t.Helper()
	fails := rule == nil
	if fails {
		rule = apitest.AllowAll
	}
	api := apitest.New(t, apitest.F1(t), rule)
	p := apiDoc[v1.Platform](t, mount(t, api), "/platform")
	p.Subscriptions, p.Catalogs = nil, nil
	catalogAt(&p, opmFive, "5.99.0")
	docs := answering(t, api, map[string]any{"/platform": p})
	return mount(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fails && strings.HasSuffix(r.URL.Path, "/instances") {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(failedCluster))
			return
		}
		docs.ServeHTTP(w, r)
	}))
}

// TestACatalogOfSomebodyElse: what its claims provide, and that the cluster
// does not tell the rest.
func TestACatalogOfSomebodyElse(t *testing.T) {
	c := contentsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), catalogPage(backupCatalog))
	if members := c.members(); members[backupTrait] == nil || len(members) != 1 {
		t.Errorf("it lists %d contracts, want the one of its claim", len(members))
	}
	says(t, "the contents", c.contents, "backup@v1alpha1", "the cluster does not tell")
	saysNot(t, "the contents", c.contents, "does not know the version")
}

// TestAboutACatalog: its version, where it comes from, each claim with its
// state and its app, how much it holds, and by how many apps it is used.
func TestAboutACatalog(t *testing.T) {
	s := newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	about := contentsAt(t, s, catalogPage(opmCatalog)).about
	says(t, "About opm", about, "4.6.0", "Platform subscribes", "13 resources", "28 traits", "5 blueprints")
	if got := factNamed(t, about, "used by"); !strings.HasPrefix(got, "4 apps") {
		t.Errorf("opm is used by %q, want 4 apps", got)
	}
	about = contentsAt(t, s, catalogPage(backupCatalog)).about
	says(t, "About the backup", about, "0.1.0", "backup-provider", "Accepted", "pkg/provider", "Refused")
	if got := factNamed(t, about, "used by"); !strings.HasPrefix(got, "1 app") || strings.HasPrefix(got, "1 apps") {
		t.Errorf("the backup is used by %q, want 1 app", got)
	}
	for _, to := range []string{providerPage, refusedPage} {
		if firstNode(about, func(e *html.Node) bool { return e.Data == "a" && strings.HasPrefix(attr(e, "href"), to) }) == nil {
			t.Errorf("About the backup does not lead to %s", to)
		}
	}
	// The claims are locked, and the rest stays.
	c := contentsAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")), catalogPage(opmCatalog))
	says(t, "About opm without the claims", c.about, "4.6.0", "claim", "locked", "Platform subscribes")
	if _, word := stateIn(c.head); word != "In use" && !strings.Contains(wordsOf(c.about), "In use") {
		t.Errorf("without the claims the state of the catalog is not shown: %s", wordsOf(c.head))
	}
	// Without the whole list of apps nobody counts.
	c = contentsAt(t, newSite(t, apitest.F1(t), onlyInDefault("moduleinstances")), catalogPage(opmCatalog))
	for label, v := range factsIn(c.about) {
		if strings.Contains(label, "used by") && strings.ContainsAny(v, "0123456789") {
			t.Errorf("About says %q beside %q of a list that is not whole", v, label)
		}
	}
}

// TestACatalogThatWasRefused: the page begins with the reason, the message,
// since when and what to do, and leads to the events with this reason.
func TestACatalogThatWasRefused(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	c := catalogPageAt(t, s, catalogPage(refusedCatalog))
	if c.trouble == nil {
		t.Fatal("the page does not begin with what is wrong")
	}
	says(t, "what is wrong", c.trouble, "CatalogUnresolved", "could not be resolved: fetching catalog", "Check the catalog path and version")
	checkTimes(t, "what is wrong", c.trouble, "2026-10-21T16:04:50Z")
	to := firstNode(c.trouble, func(e *html.Node) bool { return e.Data == "a" && query(t, e).Get("tab") == "events" })
	if to == nil || query(t, to).Get("reason") != "CatalogUnresolved" || query(t, to).Get("path") != refusedCatalog {
		t.Errorf("it leads to %q, want the events with this reason", attr(to, "href"))
	}
	for _, path := range []string{opmCatalog, backupCatalog} {
		if c := catalogPageAt(t, s, catalogPage(path)); c.trouble != nil && wordsOf(c.trouble) != "" {
			t.Errorf("%s is in use and begins with %q", path, wordsOf(c.trouble))
		}
	}
	in := newInClusterSite(t, apitest.F1(t), apitest.AllowAll)
	c = catalogPageAt(t, in, catalogPage(refusedCatalog))
	says(t, "what is wrong in a cluster", c.trouble, "CatalogUnresolved", "Check the catalog path and version")
	saysNot(t, "what is wrong in a cluster", c.trouble, "could not be resolved: fetching")
}

// TestACatalogThatIsNotLoaded: what the Platform says about why.
func TestACatalogThatIsNotLoaded(t *testing.T) {
	s := having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) {
		p.Catalogs = slices.DeleteFunc(p.Catalogs, func(c v1.Catalog) bool { return c.Catalog == opmCatalog })
		at := time.Date(2026, 10, 21, 16, 1, 0, 0, time.UTC)
		for i := range p.Conditions {
			if p.Conditions[i].Type == "Ready" {
				p.Conditions[i] = v1.Condition{Type: "Ready", Status: "False", Reason: "GenerateFailed", Message: "module opmodel.dev/catalogs/opm@v4.6.0: not found", LastTransitionTime: &at, Tone: "abnormal"}
			}
		}
	})
	c := catalogPageAt(t, s, catalogPage(opmCatalog))
	if c.trouble == nil {
		t.Fatal("the page does not begin with what is wrong")
	}
	says(t, "what is wrong", c.trouble, "GenerateFailed", "module opmodel.dev/catalogs/opm@v4.6.0: not found")
	checkTimes(t, "what is wrong", c.trouble, "2026-10-21T16:01:00Z")
}

// TestTheEventsOfACatalog: those of the Platform and of its claims, with the
// fields Type and Reason.
func TestTheEventsOfACatalog(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	n := sectionAt(t, s, catalogPage(opmCatalog)+"&tab=events", "events")
	says(t, "the events of opm", n, "Generated", "hour")
	n = sectionAt(t, s, catalogPage(refusedCatalog)+"&tab=events", "events")
	rows := eventLines(n)
	says(t, "the events of the refused catalog", n, "Generated", "CatalogUnresolved")
	types := fieldLabelled(n, "Type")
	reasons := fieldLabelled(n, "Reason")
	if types == nil || reasons == nil || types.name != "type" || reasons.name != "reason" {
		t.Fatal("there is no field Type or no field Reason")
	}
	n = sectionAt(t, s, catalogPage(refusedCatalog)+"&tab=events&reason=CatalogUnresolved", "events")
	left := eventLines(n)
	if len(left) == 0 || len(left) >= len(rows) {
		t.Errorf("the reason leaves %d of %d events", len(left), len(rows))
	}
	for _, row := range left {
		says(t, "an event with this reason", row, "CatalogUnresolved")
	}
	if f := fieldLabelled(n, "Reason"); f == nil || (f.chosen() != "CatalogUnresolved" && attr(f.node, "value") != "CatalogUnresolved") {
		t.Error("the field Reason does not name the reason")
	}
	for _, row := range eventLines(sectionAt(t, s, catalogPage(refusedCatalog)+"&tab=events&type=Warning", "events")) {
		if attr(row, "data-type") != eventWarning {
			t.Errorf("type=Warning lists %s", wordsOf(row))
		}
	}
	none := sectionAt(t, s, catalogPage(refusedCatalog)+"&tab=events&reason=CatalogUnresolved&type=Normal", "events")
	if len(eventLines(none)) != 0 {
		t.Errorf("a type and a reason that no event has list %s", wordsOf(none))
	}
	// Without the claims the events of the Platform stay, and the tab says so.
	n = sectionAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")), catalogPage(opmCatalog)+"&tab=events", "events")
	says(t, "the events without the claims", n, "Generated")
}

// TestCatalogsOfALockedPlatform: each path answers the same, so nobody learns
// from it which there are.
func TestCatalogsOfALockedPlatform(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.DenyResources("platforms"))
	there, not := s.get(t, catalogPage(backupCatalog)), s.get(t, catalogPage("example.com/nothing@v0"))
	if there.status != http.StatusForbidden || not.status != http.StatusForbidden || mainOf(there.body) != mainOf(not.body) {
		t.Errorf("a catalog answers %d and one that there is not %d, alike: %t, want the same 403", there.status, not.status, mainOf(there.body) == mainOf(not.body))
	}
	if got := wordsOf(findByID(parsed(t, there.body), "main")); !strings.Contains(strings.ToLower(got), "locked") && !strings.Contains(got, "may not read") {
		t.Errorf("the page does not say that it is locked: %s", got)
	}
}
