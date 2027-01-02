package ui

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds who uses a contract: the list "Used by", which a catalog and
// a provider share, and the way from an app to what it uses.

const consumerPage = "/instances/default/backup-consumer"

// usersPage is the tab "Used by" of a catalog.
func usersPage(path string) string { return catalogPage(path) + "&tab=users" }

// mainAt is all of the page at the address below its head and its side.
func mainAt(t *testing.T, s *site, address string) *html.Node {
	t.Helper()
	return findByID(parsed(t, s.get(t, address).body), "main")
}

// usersAt is the list of users at the address.
func usersAt(t *testing.T, s *site, address string) (n *html.Node, rows map[string]*html.Node) {
	t.Helper()
	n = sectionAt(t, s, address, "users")
	rows = map[string]*html.Node{}
	for _, tr := range descendants(n, func(e *html.Node) bool { return e.Data == "tr" && hasAttr(e, "data-key") }) {
		if !hasAttr(tr, "data-group") {
			t.Errorf("%s: the line %s has no group", address, attr(tr, "data-key"))
		}
		rows[attr(tr, "data-key")] = tr
	}
	return n, rows
}

// checkUsers: the list has exactly these apps.
func checkUsers(t *testing.T, s *site, address string, want ...string) *html.Node {
	t.Helper()
	n, rows := usersAt(t, s, address)
	for _, key := range want {
		if rows[key] == nil {
			t.Errorf("%s lacks %s", address, key)
		}
	}
	if len(rows) != len(want) {
		t.Errorf("%s lists %d apps, want %q", address, len(rows), want)
	}
	return n
}

// TestUsedByIsAListLikeInstalled: the name, the namespace, both states, what
// the app uses and when it was last applied, and a press leads to the app.
func TestUsedByIsAListLikeInstalled(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	checkUsers(t, s, usersPage(backupCatalog), "instance/default/backup-consumer")
	checkUsers(t, s, providerPage+"?tab=provider", "instance/default/backup-consumer")
	checkUsers(t, s, usersPage(opmCatalog), "instance/cert-manager/cert-manager", "instance/default/backup-consumer", "instance/default/backup-provider", "instance/default/podinfo")
	_, rows := usersAt(t, s, usersPage(backupCatalog))
	row := rows["instance/default/backup-consumer"]
	if row == nil {
		return
	}
	says(t, "the line", row, "backup-consumer", "default", "backup@v1alpha1")
	if opens(row) != consumerPage || attr(row, "data-group") != string(groupFine) {
		t.Errorf("the line leads to %q and is in the group %q", opens(row), attr(row, "data-group"))
	}
	for axis, want := range map[string]shownAs{"controller": {circle: "done", words: "Applied"}, "health": {circle: "done", words: "Healthy"}} {
		if got := shownState(row, axis); got.circle != want.circle || got.words != want.words {
			t.Errorf("the line has %s %+v, want %s", axis, got, want.words)
		}
	}
	checkTimes(t, "the line", row, "2026-10-21T16:04:49Z")
	// Of a provider it says what it uses of this one, and not all it uses.
	saysNot(t, "the line", row, "volumes@")
}

// TestTheStatesInUsedByAreThoseOfInstalled: what is wrong is in the group of
// what is wrong, with the same words.
func TestTheStatesInUsedByAreThoseOfInstalled(t *testing.T) {
	s := having(t, apitest.F1(t), func(_ *v1.Platform, is *v1.InstanceList) {
		for i := range is.Items {
			if is.Items[i].Ref.Name == "backup-consumer" {
				is.Items[i].Health.State, is.Items[i].Reconcile.State, is.Items[i].Suspended = "Degraded", "Suspended", true
			}
		}
	})
	_, rows := usersAt(t, s, usersPage(backupCatalog))
	row := rows["instance/default/backup-consumer"]
	if row == nil {
		t.Fatal("the app is not in the list")
	}
	if c, h := shownState(row, "controller"), shownState(row, "health"); c.words != "Suspended" || h.words != "Degraded" || h.circle != "error" || attr(row, "data-group") != string(groupWrong) {
		t.Errorf("the line reads %+v and %+v in the group %q", c, h, attr(row, "data-group"))
	}
}

// TestUsedByOneContract: the field names the contract, the list has only the
// apps that use it, and a contract that there is not is no contract.
func TestUsedByOneContract(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	volumes := opmName("resources/volumes@v1beta1")
	n := checkUsers(t, s, usersPage(opmCatalog)+"&contract="+url.QueryEscape(volumes), "instance/default/backup-consumer")
	f := fieldLabelled(n, "Contract")
	if f == nil || f.name != "contract" {
		t.Fatal("there is no field Contract")
	}
	if !strings.Contains(f.chosen(), "volumes@v1beta1") {
		t.Errorf("the field reads %q, want the contract", f.chosen())
	}
	if len(f.options) < 3 || f.options[0].value != "" || f.options[0].text == "" {
		t.Errorf("the field offers %+v, want an empty choice in words and each contract", f.options)
	}
	n, rows := usersAt(t, s, usersPage(opmCatalog)+"&contract=nonsense")
	if len(rows) != 4 || !strings.Contains(strings.ToLower(wordsOf(n)), "ignored") {
		t.Errorf("a contract that there is not leaves %d apps, want all with a note", len(rows))
	}
	if n := checkUsers(t, s, usersPage(opmCatalog)+"&contract="+url.QueryEscape(backupCommand)); strings.Contains(strings.ToLower(wordsOf(n)), "locked") {
		t.Error("a contract that nobody uses reads as locked")
	}
}

// TestWhatAnAppUsesBelongsToOneCatalog in use: the one that holds it, and of
// two that do the higher version.
func TestWhatAnAppUsesBelongsToOneCatalog(t *testing.T) {
	s := using(t, twoCatalogs, map[string][]string{"old": {oldContainer}, "new": {newContainer}, "both": {oldContainer, newContainer}, "none": {opmName("traits/gone@v1")}})
	checkUsers(t, s, usersPage(opmCatalog), "instance/shop/old", "instance/shop/both")
	checkUsers(t, s, usersPage(opmFive), "instance/shop/new", "instance/shop/both")
}

// TestUsedBySaysWhoCannotStandInIt: always that packages and the apps of the
// CLI record nothing; that it may be incomplete, or that it is locked, where
// that is so. No app uses it only where every list was read.
func TestUsedBySaysWhoCannotStandInIt(t *testing.T) {
	note := func(n *html.Node) *html.Node {
		got := firstNode(n, withClass("users-note"))
		if got == nil {
			t.Errorf("there is no .users-note: %s", wordsOf(n))
		}
		return got
	}
	f1 := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, address := range []string{providerPage + "?tab=provider", usersPage(opmCatalog), usersPage(refusedCatalog)} {
		n, _ := usersAt(t, f1, address)
		if line := note(n); line != nil {
			says(t, address, line, "packages", "CLI", "record")
			saysNot(t, address, line, "incomplete", "locked")
		}
	}

	one := newSite(t, apitest.F1(t), onlyInDefault("moduleinstances"))
	n := checkUsers(t, one, providerPage+"?tab=provider", "instance/default/backup-consumer")
	says(t, "a reader of one namespace", n, "may be incomplete")
	main := findByID(parsed(t, one.get(t, providerPage+"?tab=provider").body), "main")
	saysNot(t, "a reader of one namespace", main, "1 app")

	no := newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances"))
	n, rows := usersAt(t, no, usersPage(opmCatalog))
	says(t, "a reader without instances", n, "locked")
	saysNot(t, "a reader without instances", n, "no app uses", "may be incomplete")
	if len(rows) != 0 {
		t.Errorf("a reader without instances sees %d", len(rows))
	}

	none, _ := usersAt(t, using(t, twoCatalogs, map[string][]string{"old": {oldContainer}}), usersPage(opmFive))
	says(t, "a catalog that nobody uses", none, "no app uses it yet")
	// A refused claim provides nothing, so nobody is counted for it.
	refused := mainAt(t, newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), refusedPage+"?tab=provider")
	saysNot(t, "a claim that was refused", refused, "used by", "no app uses", "locked", "may be incomplete")
}

// TestNobodyIsCountedForAnUnknownClaim: while it is not known what a claim
// provides, the page does not say that no app uses it. Who uses a claim that
// is not active stays in the list, because they wait for it.
func TestNobodyIsCountedForAnUnknownClaim(t *testing.T) {
	locked := mainAt(t, newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")), providerPage+"?tab=provider")
	saysNot(t, "a claim that may not be read", locked, "0 apps", "no app uses")
	strange := mainAt(t, claimed(t, apitest.F1(t), func(r *v1.Registration) { r.Verdict = "Pondering" }), providerPage+"?tab=provider")
	saysNot(t, "a verdict that the portal does not know", strange, "0 apps", "no app uses")
	waits := claimed(t, apitest.F1(t), func(r *v1.Registration) { r.Active = false })
	checkUsers(t, waits, providerPage+"?tab=provider", "instance/default/backup-consumer")
	// Of two claims one is not known: the list says that it is not whole, and why.
	two := mount(t, rewriting(t, apitest.New(t, apitest.F1(t), apitest.AllowAll), func(_ string, doc map[string]any) {
		if held, ok := doc["providerOf"].([]any); ok {
			doc["providerOf"] = append(held, map[string]any{"registration": "other", "access": v1.AccessForbidden})
		}
	}))
	says(t, "one claim of two", checkUsers(t, two, providerPage+"?tab=provider", "instance/default/backup-consumer"), "1 that you may read", "what one of the claims provides is not known")
}

// TestFromAProviderToAnAppAndBack: through the contract and through its
// catalog.
func TestFromAProviderToAnAppAndBack(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	_, rows := usersAt(t, s, providerPage+"?tab=provider")
	if rows["instance/default/backup-consumer"] == nil {
		t.Fatal("the provider does not list the app")
	}
	o := overviewAt(t, s, opens(rows["instance/default/backup-consumer"]))
	says(t, "About the app", o.about, "backup@v1alpha1")
	to := ""
	for _, a := range descendants(o.about, isTag("a")) {
		if u, err := url.Parse(attr(a, "href")); err == nil && u.Path == "/catalog" {
			to = attr(a, "href")
		}
	}
	if to == "" {
		t.Fatal("About the app leads to no catalog")
	}
	// The page of the catalog names the provider of the backup.
	main := findByID(parsed(t, s.get(t, to).body), "main")
	if firstNode(main, func(e *html.Node) bool { return e.Data == "a" && strings.HasPrefix(attr(e, "href"), providerPage) }) == nil {
		t.Errorf("%s does not lead back to the provider", to)
	}
}

// --- what an app uses ---

// usesOf are the contracts beside "Uses" on the Overview, by their words, with
// where each leads.
func usesOf(t *testing.T, s *site, page string) (words string, docs []string) {
	t.Helper()
	about := overviewAt(t, s, page).about
	for _, dt := range descendants(about, isTag("dt")) {
		if strings.EqualFold(wordsOf(dt), "uses") {
			for dd := dt.NextSibling; dd != nil && dd.Data != "dt"; dd = dd.NextSibling {
				if dd.Type != html.ElementNode {
					continue
				}
				words += wordsOf(dd)
				for _, a := range descendants(dd, func(e *html.Node) bool { return hasAttr(e, "data-docs") }) {
					docs = append(docs, docLink(t, a.Parent))
				}
			}
		}
	}
	return words, docs
}

// TestWhatAnAppUsesLeadsToItsDocumentation: in the version that the Platform
// uses and that holds it, and plain text where nobody knows the page.
func TestWhatAnAppUsesLeadsToItsDocumentation(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	words, docs := usesOf(t, s, consumerPage)
	slices.Sort(docs)
	if want := []string{docsOfOPM + "4.6/resources/volumes/", docsOfOPM + "4.6/traits/backup/"}; !slices.Equal(docs, want) {
		t.Errorf("what the app uses leads to %q, want %q", docs, want)
	}
	for _, want := range []string{"volumes@v1beta1", "backup@v1alpha1"} {
		if !strings.Contains(words, want) {
			t.Errorf("Uses lacks %s: %s", want, words)
		}
	}
}

// TestTheDocumentationOfTheVersionInUse: with two versions in use each
// contract leads to its own, and what is in neither is plain text.
func TestTheDocumentationOfTheVersionInUse(t *testing.T) {
	for name, tc := range map[string]struct {
		catalogs [][2]string
		uses     string
		want     []string
	}{
		"held by the older":     {twoCatalogs, oldContainer, []string{docsOfOPM + "4.11/resources/container/"}},
		"held by the newer":     {twoCatalogs, newContainer, []string{docsOfOPM + "5.0/resources/container/"}},
		"only the newer in use": {twoCatalogs[1:], oldContainer, nil},
		"a version not known":   {[][2]string{{opmFive, "5.99.0"}}, newContainer, nil},
		"somebody else's":       {twoCatalogs, "example.com/catalog/traits/shiny@v1", nil},
		"no catalog in use":     {nil, oldContainer, nil},
	} {
		t.Run(name, func(t *testing.T) {
			api := apitest.New(t, apitest.F1(t), apitest.AllowAll)
			p := apiDoc[v1.Platform](t, mount(t, api), "/platform")
			p.Subscriptions, p.Catalogs = nil, nil
			for _, c := range tc.catalogs {
				catalogAt(&p, c[0], c[1])
			}
			docs := rewriting(t, api, func(at string, doc map[string]any) {
				if at == podinfoPage {
					doc["renderContracts"] = []string{tc.uses}
				}
			})
			words, got := usesOf(t, mount(t, answering(t, docs, map[string]any{"/platform": p})), podinfoPage)
			if !slices.Equal(got, tc.want) {
				t.Errorf("it leads to %q, want %q", got, tc.want)
			}
			if short := tc.uses[strings.LastIndex(tc.uses, "/")+1:]; !strings.Contains(words, short) {
				t.Errorf("Uses lacks %s: %s", short, words)
			}
		})
	}
	// A catalog that is switched off is not in use.
	s := having(t, apitest.F1(t), func(p *v1.Platform, _ *v1.InstanceList) {
		for i := range p.Catalogs {
			p.Catalogs[i].Enabled = false
		}
		for i := range p.Subscriptions {
			off := false
			p.Subscriptions[i].Enable = &off
		}
	})
	if _, docs := usesOf(t, s, podinfoPage); len(docs) != 0 {
		t.Errorf("a catalog that is switched off gives %q", docs)
	}
	locked := newSite(t, apitest.F1(t), apitest.DenyResources("platforms"))
	words, docs := usesOf(t, locked, podinfoPage)
	if len(docs) != 0 || !strings.Contains(words, "container@v1beta1") {
		t.Errorf("without the Platform Uses reads %q and leads to %q, want plain text", words, docs)
	}
}

// TestWhoUsesItInAPortalThatKeepsToNamespaces: a reader with every right is not
// told that rights are missing where the portal itself was told to read less.
func TestWhoUsesItInAPortalThatKeepsToNamespaces(t *testing.T) {
	const why = "this portal reads only the apps in default and web, as --namespaces says"
	s := mountGiven(t, apitest.New(t, apitest.F1(t), apitest.AllowAll), "default", "web")
	pages := []string{usersPage(opmCatalog), catalogPage(opmCatalog), providerPage + "?tab=provider"}
	for _, page := range pages {
		main := mainAt(t, s, page)
		says(t, page, main, why)
		saysNot(t, page, main, "you may not", "you may read")
	}
	says(t, "the count", mainAt(t, s, pages[0]), "that this portal reads")

	// The rights of the reader end it too.
	s = mountGiven(t, apitest.New(t, apitest.F1(t), onlyInDefault("moduleinstances")), "default", "web")
	says(t, "a locked namespace", mainAt(t, s, pages[0]), "that you may read", "as --namespaces says, and you may not list the module instances in web")
}
