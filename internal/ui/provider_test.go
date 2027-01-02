package ui

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds what the portal says about a provider: the tab of the app
// that brings something, and the page with the claims of all.

const docsOfOPM = "https://open-platform-model.github.io/opmodel.dev/catalogs/opm/"

// --- what the tests build and read ---

// having serves objs with another Platform and other instances: edit changes
// what the read API has for them.
func having(t *testing.T, objs []*unstructured.Unstructured, edit func(p *v1.Platform, is *v1.InstanceList)) *site {
	t.Helper()
	api := apitest.New(t, objs, apitest.AllowAll)
	plain := mount(t, api)
	p, is := apiDoc[v1.Platform](t, plain, "/platform"), apiDoc[v1.InstanceList](t, plain, "/instances")
	edit(&p, &is)
	return mount(t, answering(t, api, map[string]any{"/platform": p, "/instances": is}))
}

// claimed serves objs with the accepted claim changed wherever it is told: in
// the list of the Platform, and with the app that holds it.
func claimed(t *testing.T, objs []*unstructured.Unstructured, change func(r *v1.Registration)) *site {
	t.Helper()
	api := apitest.New(t, objs, apitest.AllowAll)
	p := apiDoc[v1.Platform](t, mount(t, api), "/platform")
	var r *v1.Registration
	for i := range p.Registrations {
		if p.Registrations[i].Name == backupClaim {
			r = &p.Registrations[i]
		}
	}
	if r == nil {
		t.Fatalf("the capture has no claim %s", backupClaim)
	}
	change(r)
	docs := rewriting(t, api, func(_ string, doc map[string]any) {
		held, ok := doc["providerOf"].([]any)
		if !ok {
			return
		}
		for _, h := range held {
			if m, ok := h.(map[string]any); ok && m["registration"] == backupClaim {
				m["verdict"], m["accepted"], m["active"], m["reason"] = r.Verdict, r.Accepted, r.Active, r.Reason
			}
		}
	})
	return mount(t, answering(t, docs, map[string]any{"/platform": p}))
}

// claimAt is the part about one claim on the tab Provider, with what it
// provides and with the claim itself.
func claimAt(t *testing.T, s *site, page, name string) (claim, provides, about *html.Node) {
	t.Helper()
	n := sectionAt(t, s, page+"?tab=provider", "provider")
	claim = firstNode(n, func(e *html.Node) bool {
		return e.Data == "article" && hasClass(e, "claim") && attr(e, "data-registration") == name
	})
	if claim == nil {
		t.Fatalf("%s: there is no article.claim for %s: %s", page, name, wordsOf(n))
	}
	provides, about = firstNode(claim, withClass("provides")), firstNode(claim, withClass("claimed"))
	if provides == nil || about == nil {
		t.Fatalf("%s: the claim %s lacks .provides or .claimed", page, name)
	}
	return claim, provides, about
}

// contractIn is the line of a contract below n, or nil.
func contractIn(n *html.Node, contract string) *html.Node {
	return firstNode(n, func(e *html.Node) bool { return attr(e, "data-contract") == contract })
}

// stateIn is the circle and the word of the first state below n.
func stateIn(n *html.Node) (circle, word string) {
	if c := firstNode(n, isCircle); c != nil {
		circle = attr(c, "data-state")
	}
	return circle, wordsOf(firstNode(n, withClass("standing")))
}

// leadsToCatalog says whether a link below n opens the page of the catalog.
func leadsToCatalog(t *testing.T, n *html.Node, path string) bool {
	t.Helper()
	return firstNode(n, func(e *html.Node) bool {
		return e.Data == "a" && strings.HasPrefix(attr(e, "href"), "/catalog?") && query(t, e).Get("path") == path
	}) != nil
}

// docLink is the link to the documentation below n. It has to open a new tab
// that learns nothing of the page it came from.
func docLink(t *testing.T, n *html.Node) string {
	t.Helper()
	a := firstNode(n, func(e *html.Node) bool { return e.Data == "a" && hasAttr(e, "data-docs") })
	if a == nil {
		return ""
	}
	rel := strings.Fields(attr(a, "rel"))
	if attr(a, "target") != "_blank" || !slices.Contains(rel, "noopener") || !slices.Contains(rel, "noreferrer") {
		t.Errorf("the link to %s has the target %q and the rel %q", attr(a, "href"), attr(a, "target"), attr(a, "rel"))
	}
	if u, err := url.Parse(attr(a, "href")); err != nil || u.RawQuery != "" || u.Fragment != "" {
		t.Errorf("the link %s carries more than the address of the page", attr(a, "href"))
	}
	return attr(a, "href")
}

// --- the tab Provider ---

// TestAnAcceptedProvider: what it brings, with the sentence, the documentation
// and the number of apps, and beside it the claim.
func TestAnAcceptedProvider(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	_, provides, about := claimAt(t, s, providerPage, backupClaim)
	li := contractIn(provides, backupTrait)
	if li == nil {
		t.Fatalf("it does not provide the backup: %s", wordsOf(provides))
	}
	says(t, "the contract", li, "backup@v1alpha1", "Scheduled backup policy for a component's persistent state", "1 app")
	saysNot(t, "the contract", li, "1 apps")
	if got := docLink(t, li); got != docsOfOPM+"4.6/traits/backup/" {
		t.Errorf("the contract leads to %q", got)
	}
	if circle, word := stateIn(about); word != "Accepted" || circle != "done" {
		t.Errorf("the claim reads %q with the circle %q", word, circle)
	}
	says(t, "the claim", about, backupClaim, backupCatalog, "0.1.0", "Platform")
	if !leadsToCatalog(t, about, backupCatalog) {
		t.Error("the claim does not lead to its catalog")
	}
	// It names the app that holds it, so there is nothing to tell.
	for label := range factsIn(about) {
		if strings.Contains(label, "names") {
			t.Errorf("the claim says %q, and the provider is this app", label)
		}
	}
}

// TestARefusedProvider: OPM refused it, with the reason and the message, and
// nothing of it can be used. The provider it names is not this app.
func TestARefusedProvider(t *testing.T) {
	const message = "Claim names provider ModuleInstance pkg/provider, which does not exist, so the claim is not rendered output"
	for name, tc := range map[string]struct {
		site *site
		told bool
	}{
		"on the own computer": {newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), true},
		"in a cluster":        {newInClusterSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), false},
	} {
		c, provides, about := claimAt(t, tc.site, refusedPage, "pkg.provider")
		if circle, word := stateIn(about); word != "Refused" || circle != "error" {
			t.Errorf("%s: the claim reads %q with the circle %q", name, word, circle)
		}
		says(t, name, c, "OPM refused", "ProviderMismatch", "until")
		if strings.Contains(wordsOf(c), message) != tc.told {
			t.Errorf("%s: the message of the controller stands there: %t", name, !tc.told)
		}
		if contractIn(provides, backupTrait) != nil || regexp.MustCompile(`\d+ apps?\b`).MatchString(wordsOf(c)) {
			t.Errorf("%s: a refused claim provides something: %s", name, wordsOf(provides))
		}
		named := ""
		for label, v := range factsIn(about) {
			if strings.Contains(label, "names") {
				named = v
			}
		}
		if !strings.Contains(named, "pkg/provider") {
			t.Errorf("%s: the claim does not say which provider it names: %v", name, factsIn(about))
		}
	}
}

// TestTheStateOfAClaimIsTheVerdict of the controller, in words, and a verdict
// that nobody knows is not known.
func TestTheStateOfAClaimIsTheVerdict(t *testing.T) {
	for _, tc := range []struct {
		verdict, reason, message string
		accepted, active         bool
		circle, word             string
		provides                 bool
	}{
		{"RemovalBlocked", "DependentsRemain", "1 instance still uses backup@v1alpha1", true, true, "", "Removal blocked", true},
		{"Pending", "CatalogPending", "the catalog is not resolved yet", false, false, "work", "", false},
		{"Refused", "CatalogUnresolved", "module not found", false, false, "error", "Refused", false},
		{"Maybe", "Glowing", "", false, false, "unknown", "Not known", false},
	} {
		s := claimed(t, apitest.F1(t), func(r *v1.Registration) {
			r.Verdict, r.Reason, r.Message, r.Accepted, r.Active = tc.verdict, tc.reason, tc.message, tc.accepted, tc.active
		})
		c, provides, about := claimAt(t, s, providerPage, backupClaim)
		circle, word := stateIn(about)
		if (tc.word != "" && word != tc.word) || word == "" || word == "Accepted" || (tc.circle != "" && circle != tc.circle) {
			t.Errorf("%s reads %q with the circle %q, want %q with %q", tc.verdict, word, circle, tc.word, tc.circle)
		}
		says(t, tc.verdict, c, tc.reason, tc.message)
		if got := contractIn(provides, backupTrait) != nil && strings.Contains(wordsOf(provides), "1 app"); got != tc.provides {
			t.Errorf("%s: what it provides can be used: %t, want %t", tc.verdict, got, tc.provides)
		}
	}
}

// TestWhetherThePlatformTookTheCatalogIn: from this claim, or from another one
// with the same catalog.
func TestWhetherThePlatformTookTheCatalogIn(t *testing.T) {
	_, _, from := claimAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), providerPage, backupClaim)
	_, _, other := claimAt(t, newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), refusedPage, "pkg.provider")
	told := func(n *html.Node) string {
		for _, e := range descendants(n, func(e *html.Node) bool { return e.Data == "dd" || e.Data == "p" }) {
			if strings.Contains(wordsOf(e), "Platform") {
				return wordsOf(e)
			}
		}
		return ""
	}
	if a, b := told(from), told(other); a == "" || b == "" || a == b {
		t.Errorf("a catalog that came from this claim reads %q, and one that came from another %q", a, b)
	}
}

// TestAClaimThatNamesAnotherApp: who the claim names stands beside who holds
// it, when the two are not the same (portal:D15).
func TestAClaimThatNamesAnotherApp(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	says(t, "a refused claim that no app holds", lineOf(t, s, "/providers", claimOfNobody), "no app holds this claim", "It names default/refused-claim-fixture as its provider")
	says(t, "its catalog", findByID(parsed(t, s.get(t, catalogPage(refusedCatalog)).body), "about"), "It names default/refused-claim-fixture as its provider")
	saysNot(t, "a claim held by the app that it names", lineOf(t, s, "/providers", "claim/"+backupClaim), "names")
	saysNot(t, "its catalog", findByID(parsed(t, s.get(t, catalogPage(backupCatalog)).body), "about"), "names")
}

// TestAProviderWithTwoClaims: each has its own part.
func TestAProviderWithTwoClaims(t *testing.T) {
	api := apitest.New(t, apitest.F1(t), apitest.AllowAll)
	s := mount(t, rewriting(t, api, func(p string, doc map[string]any) {
		if p == providerPage {
			held := doc["providerOf"].([]any)
			doc["providerOf"] = append(held, map[string]any{"registration": refusedClaim, "access": "ok", "verdict": "Refused", "reason": "CatalogUnresolved"})
		}
	}))
	_, _, first := claimAt(t, s, providerPage, backupClaim)
	_, _, second := claimAt(t, s, providerPage, refusedClaim)
	_, a := stateIn(first)
	_, b := stateIn(second)
	if a != "Accepted" || b != "Refused" {
		t.Errorf("the claims read %q and %q", a, b)
	}
}

// TestAProviderThatMayNotBeReadWhole: what is locked says so, and the rest
// stays.
func TestAProviderThatMayNotBeReadWhole(t *testing.T) {
	_, _, about := claimAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("platforms")), providerPage, backupClaim)
	if _, word := stateIn(about); word != "Accepted" {
		t.Errorf("without the Platform the claim reads %q, want Accepted", word)
	}
	facts := factsIn(about)
	if !strings.Contains(strings.ToLower(facts["catalog"]), "locked") || !strings.Contains(strings.ToLower(facts["version"]), "locked") {
		t.Errorf("without the Platform the catalog reads %q and the version %q, want both locked", facts["catalog"], facts["version"])
	}
	if firstNode(about, func(e *html.Node) bool { return e.Data == "a" && strings.HasPrefix(attr(e, "href"), "/catalog?") }) != nil {
		t.Error("without the Platform the claim leads to a catalog")
	}

	c, _, about := claimAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")), providerPage, backupClaim)
	says(t, "a claim that may not be read", c, backupClaim, "locked")
	if circle, word := stateIn(about); word == "Accepted" || circle == "done" {
		t.Errorf("a claim that may not be read reads %q with the circle %q", word, circle)
	}
}

// --- the page Providers ---

// lineOf is the row with this key in the table of Providers or Catalogs.
func lineOf(t *testing.T, s *site, page, key string) *html.Node {
	t.Helper()
	res := s.get(t, page)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d", page, res.status)
	}
	rows := appRows(t, res.body)
	for _, r := range rows {
		if r.key == key {
			return r.node
		}
	}
	t.Fatalf("%s has no line %s, only %q", page, key, keysOf(rows))
	return nil
}

// opens is where a press on a line leads: its first link.
func opens(n *html.Node) string { return attr(firstNode(n, isTag("a")), "href") }

// TestProvidersOnF1: each claim with its app, its state, what it brings, its
// catalog with the version, and by how many apps it is used.
func TestProvidersOnF1(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	if got := listed(t, s, "/providers"); len(got) != 2 {
		t.Errorf("the page lists %q, want the two claims", got)
	}
	if got := wordsOf(firstNode(parsed(t, s.get(t, "/providers").body), isTag("h1"))); got != "Providers" {
		t.Errorf("the page is titled %q", got)
	}
	row := lineOf(t, s, "/providers", "claim/"+backupClaim)
	says(t, "the line of the provider", row, "backup-provider", "backup@v1alpha1", "used by 1 app", backupCatalog, "0.1.0")
	if circle, word := stateIn(row); word != "Accepted" || circle != "done" {
		t.Errorf("the provider reads %q with the circle %q", word, circle)
	}
	if got := opens(row); got != providerPage+"?tab=provider" {
		t.Errorf("the line of the provider leads to %q", got)
	}
	// A claim whose app is not there, or may not be read.
	row = lineOf(t, s, "/providers", "claim/"+refusedClaim)
	says(t, "the refused claim", row, refusedClaim, "CatalogUnresolved", refusedCatalog, "0.1.0", "no app", "nothing")
	saysNot(t, "the refused claim", row, "used by")
	if circle, word := stateIn(row); word != "Refused" || circle != "error" {
		t.Errorf("the refused claim reads %q with the circle %q", word, circle)
	}
	if got, err := url.Parse(opens(row)); err != nil || got.Path != "/catalog" || got.Query().Get("path") != refusedCatalog {
		t.Errorf("the claim without an app leads to %q, want its catalog", opens(row))
	}
	// A package holds a claim as an instance does.
	held := newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	row = lineOf(t, held, "/providers", "claim/pkg.provider")
	says(t, "the claim of a package", row, "provider", "Refused", "ProviderMismatch")
	if got := opens(row); got != refusedPage+"?tab=provider" {
		t.Errorf("the line of the package leads to %q", got)
	}
}

// TestAClaimThatIsNotActive shows its reason, and that it brings nothing so
// far. Only what can be used has a number of apps.
func TestAClaimThatIsNotActive(t *testing.T) {
	s := claimed(t, apitest.F1(t), func(r *v1.Registration) {
		r.Active, r.ActiveReason, r.ActiveMessage = false, "ProviderNotReady", "Provider ModuleInstance default/backup-provider is not Ready"
	})
	row := lineOf(t, s, "/providers", "claim/"+backupClaim)
	says(t, "a claim that is not active", row, "ProviderNotReady", "nothing")
	saysNot(t, "a claim that is not active", row, "used by")
	if _, word := stateIn(row); word == "Accepted" || word == "" {
		t.Errorf("a claim that is not active reads %q, as one that can be used", word)
	}
	s = claimed(t, apitest.F1(t), func(r *v1.Registration) { r.Verdict, r.Reason = "RemovalBlocked", "DependentsRemain" })
	row = lineOf(t, s, "/providers", "claim/"+backupClaim)
	says(t, "a removal that is blocked", row, "Removal blocked", "used by 1 app")
}

// TestHowManyAppsUseAProvider: each app once, whatever it uses of it, and no
// number anywhere when the list of apps is not whole.
func TestHowManyAppsUseAProvider(t *testing.T) {
	s := having(t, apitest.F1(t), func(p *v1.Platform, is *v1.InstanceList) {
		for i := range p.Registrations {
			if p.Registrations[i].Name == backupClaim {
				p.Registrations[i].Provides = append(p.Registrations[i].Provides, backupCommand)
			}
		}
		for i := range is.Items {
			if is.Items[i].Ref.Name == "backup-consumer" {
				is.Items[i].RenderContracts = append(is.Items[i].RenderContracts, backupCommand)
			}
			if is.Items[i].Ref.Name == "podinfo" {
				is.Items[i].RenderContracts = append(is.Items[i].RenderContracts, backupCommand)
			}
		}
	})
	says(t, "the provider of two contracts", lineOf(t, s, "/providers", "claim/"+backupClaim), "used by 2 apps")
	for name, rule := range map[string]apitest.Rule{"one namespace": onlyInDefault("moduleinstances"), "none": apitest.DenyResources("moduleinstances")} {
		row := lineOf(t, newSite(t, apitest.F1(t), rule), "/providers", "claim/"+backupClaim)
		saysNot(t, name, row, "used by", "1 app", "0 apps", "no app uses")
		if _, word := stateIn(row); word != "Accepted" {
			t.Errorf("%s: the provider reads %q", name, word)
		}
	}
}

// TestProvidersThatMayNotBeRead are locked and never none. None at all says so.
func TestProvidersThatMayNotBeRead(t *testing.T) {
	for _, kind := range []string{"transformerregistrations", "platforms"} {
		s := newSite(t, apitest.F1(t), apitest.DenyResources(kind))
		res := s.get(t, "/providers")
		if res.status != http.StatusOK && res.status != http.StatusForbidden {
			t.Fatalf("without %s: GET /providers = %d", kind, res.status)
		}
		main := findByID(parsed(t, res.body), "main")
		says(t, "without "+kind, main, "Providers", "locked")
		saysNot(t, "without "+kind, main, "no provider", "0 of 0", refusedClaim)
	}
	s := having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) { p.Registrations = []v1.Registration{} })
	main := findByID(parsed(t, s.get(t, "/providers").body), "main")
	says(t, "no claim at all", main, "no provider")
	saysNot(t, "no claim at all", main, "locked")
}

// TestProvidersFollowWhatTheyShow: the Platform with its claims, and for the
// providers the apps that they are counted from. The catalogs count no app.
func TestProvidersFollowWhatTheyShow(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, instances := range map[string]bool{"/providers": true, "/catalogs": false} {
		list := findByID(parsed(t, s.get(t, page).body), "list")
		if list == nil || !follows(list, "platform") || follows(list, "instances") != instances {
			t.Errorf("%s: the list does not follow the Platform, or follows the instances, which should be %v", page, instances)
		}
	}
}

// oldFilter is one address with filters of the time before.
type oldFilter struct {
	address string
	want    []string
	chip    string // its words
	left    string // where a press on it leads
}

// checkOldFilters: each shows as a chip that a press takes away, has no field,
// and the head says how many lines are left of how many.
func checkOldFilters(t *testing.T, s *site, page string, all int, filters []oldFilter) {
	t.Helper()
	for _, tc := range filters {
		body := s.get(t, tc.address).body
		if got := keysOf(appRows(t, body)); !slices.Equal(got, tc.want) {
			t.Errorf("%s lists %q, want %q", tc.address, got, tc.want)
		}
		if got, want := headCount(t, body), fmt.Sprintf("%d of %d", len(tc.want), all); !strings.HasPrefix(got, want) {
			t.Errorf("%s says %q, want %q", tc.address, got, want)
		}
		main := findByID(parsed(t, body), "main")
		chip := chipWith(main, tc.chip)
		if chip == nil {
			t.Errorf("%s has no chip %q, only %v", tc.address, tc.chip, slices.Collect(maps.Keys(chipsOf(main))))
			continue
		}
		if got := attr(chip, "href"); got != tc.left {
			t.Errorf("%s: the chip leads to %q, want %q", tc.address, got, tc.left)
		}
		if firstNode(main, func(e *html.Node) bool {
			return e.Data == "select" || (e.Data == "input" && attr(e, "type") != "hidden")
		}) != nil {
			t.Errorf("%s has a field for an old filter", tc.address)
		}
		// Only what the browser keeps names a view.
		if firstNode(main, func(e *html.Node) bool { return hasAttr(e, "data-filters") || hasAttr(e, "data-clear-filters") }) != nil {
			t.Errorf("%s lets the browser keep its filters", tc.address)
		}
	}
	bad := s.get(t, page).body
	if got := len(appRows(t, bad)); got != all {
		t.Errorf("%s lists %d, want %d", page, got, all)
	}
}

// TestOldFiltersOfProviders: links from before still do what they did.
func TestOldFiltersOfProviders(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	accepted, refused := "claim/"+backupClaim, "claim/"+refusedClaim
	checkOldFilters(t, s, "/providers", 2, []oldFilter{
		{"/providers?pstatus=refused", []string{refused}, "State: Refused", "/providers"},
		{"/providers?pstatus=accepted", []string{accepted}, "State: Accepted", "/providers"},
		{"/providers?pstatus=active", []string{accepted}, "State: Active", "/providers"},
		{"/providers?pstatus=blocked", []string{}, "State: Removal blocked", "/providers"},
		{"/providers?pq=refused-claim", []string{refused}, "refused-claim", "/providers"},
		{"/providers?provides=" + url.QueryEscape(backupTrait), []string{accepted}, "backup@v1alpha1", "/providers"},
		{"/providers?pq=backup&pstatus=refused", []string{}, "State: Refused", "/providers?pq=backup"},
	})
	ignored := s.get(t, "/providers?pstatus=glowing").body
	if got := len(appRows(t, ignored)); got != 2 {
		t.Errorf("a state that there is not leaves %d lines, want both", got)
	}
	says(t, "a state that there is not", findByID(parsed(t, ignored), "main"), "ignored", "glowing")
	// Nothing fits: the page says so and leads to all of them.
	none := findByID(parsed(t, s.get(t, "/providers?pstatus=blocked").body), "list")
	if firstNode(none, func(e *html.Node) bool { return e.Data == "a" && attr(e, "href") == "/providers" }) == nil {
		t.Errorf("a list without a match does not lead to all: %s", wordsOf(none))
	}
}
