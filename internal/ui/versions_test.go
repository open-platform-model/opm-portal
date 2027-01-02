package ui

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the tab Versions of an instance: what ran before, and the way
// back. That no page shows a setting stands in revisions_test.go.

const versionsPage = podinfoPage + "?tab=versions"

// rollsBack is how the command of the page begins.
const rollsBack = "opm instance rollback"

// version is one earlier version: when it was applied, whether it was seen
// healthy, and the word of the controller for a restore.
func version(n int64, module string, daysAgo int, healthy bool, restore string, fields ...string) v1.Revision {
	at := apitest.Now.Add(-time.Duration(daysAgo) * 24 * time.Hour)
	r := v1.Revision{
		Revision: n, Module: v1.Module{Path: "testing.opmodel.dev/modules/controller/podinfo@v0", Version: module},
		AppliedAt: &at, Restore: restore, PackageFields: fields,
	}
	if healthy {
		seen := at.Add(30 * time.Second)
		r.HealthyAt = &seen
	}
	return r
}

// withVersions serves F1 whose podinfo records these, the newest first as the
// read API has them.
func withVersions(t *testing.T, versions ...v1.Revision) *site {
	t.Helper()
	return podinfoAs(t, apitest.F1(t), map[string]any{"revisions": versions})
}

const oneField = `Deployment/podinfo-podinfo .spec.template.spec.containers[name="podinfo"].resources`

// fourVersions are four versions of podinfo: 4 runs, 3 was never seen healthy,
// 2 can be brought back, and of 1 a part would be missing.
func fourVersions() []v1.Revision {
	return []v1.Revision{
		version(4, "v0.1.12", 1, true, v1.RestoreExact),
		version(3, "v0.1.11", 2, false, v1.RestoreExact),
		version(2, "v0.1.11", 6, true, v1.RestoreExact),
		version(1, "v0.1.10", 17, true, v1.RestorePackageFields, oneField),
	}
}

// versionsAt are the tab and its rows, by their number and in order.
func versionsAt(t *testing.T, s *site) (tab *html.Node, order []string, rows map[string]*html.Node) {
	t.Helper()
	tab = sectionAt(t, s, versionsPage, tabOfVersions)
	rows = map[string]*html.Node{}
	for _, tr := range descendants(tab, func(n *html.Node) bool {
		return n.Data == "tr" && hasAttr(n, "data-revision") && n.Parent != nil && n.Parent.Data == "tbody"
	}) {
		n := attr(tr, "data-revision")
		order, rows[n] = append(order, n), tr
	}
	return tab, order, rows
}

// tabOfVersions is the value of tab= and the id of the part.
const tabOfVersions = "versions"

// commandOf is the command below the table, or "".
func commandOf(tab *html.Node) string {
	return wordsOf(firstNode(findByID(tab, "rollback"), isTag("code")))
}

// TestTheTabVersionsStandsAfterGraph: with the number of versions, on every tab
// of the app, and Provider stays last.
func TestTheTabVersionsStandsAfterGraph(t *testing.T) {
	want := []string{"Overview", "Graph", "Versions", "Events", "Logs", "Conditions"}
	s := withVersions(t, fourVersions()...)
	for _, tab := range []string{"", "?tab=graph", "?tab=versions", "?tab=events", "?tab=conditions"} {
		body := s.get(t, podinfoPage+tab).body
		labels, open, links := stripOf(t, body)
		if !slices.Equal(labels, want) {
			t.Errorf("%s: the tabs are %q, want %q", tab, labels, want)
			continue
		}
		if got := tabCount(t, body, "Versions"); got != "4" {
			t.Errorf("%s: the tab Versions counts %q, want 4", tab, got)
		}
		if got := tabCount(t, body, "Events"); got != "18" {
			t.Errorf("%s: the tab Events counts %q, want 18 as before", tab, got)
		}
		if q := query(t, links["Versions"]); q.Get("tab") != tabOfVersions || (open == "Versions") != (tab == "?tab=versions") {
			t.Errorf("%s: %q is open, and Versions leads to %s", tab, open, attr(links["Versions"], "href"))
		}
		if !follows(findByID(parsed(t, body), "count-versions"), "instance:default/podinfo") {
			t.Errorf("%s: the number of versions does not follow the app", tab)
		}
	}
	provider := ownerAs(t, apitest.F1(t), "/instances/default/backup-provider", map[string]any{"revisions": fourVersions()})
	if labels, _, _ := stripOf(t, provider.get(t, providerPage).body); !slices.Equal(labels, append(slices.Clone(want), "Provider")) {
		t.Errorf("the tabs of a provider are %q", labels)
	}
}

// TestFourVersions: a table with the newest first. Each has its number, the
// version of the module, when it was applied, and whether it was healthy.
func TestFourVersions(t *testing.T) {
	versions := fourVersions()
	tab, order, rows := versionsAt(t, withVersions(t, versions...))
	if !slices.Equal(order, []string{"4", "3", "2", "1"}) {
		t.Fatalf("the rows are %q, want the four versions with the newest first", order)
	}
	for _, v := range versions {
		n := strconv.FormatInt(v.Revision, 10)
		row := rows[n]
		if !strings.HasPrefix(wordsOf(row), n+" ") {
			t.Errorf("the row of version %s begins with %q", n, wordsOf(row))
		}
		health, not := "Was healthy", "Never seen healthy"
		if v.HealthyAt == nil {
			health, not = not, health
		}
		says(t, "version "+n, row, v.Module.Version, health)
		saysNot(t, "version "+n, row, not)
		if first := firstNode(row, isTag("time")); first == nil || attr(first, "datetime") != v.AppliedAt.Format(time.RFC3339) {
			t.Errorf("version %s has the time %q, want the one of its apply", n, attr(first, "datetime"))
		}
	}
	says(t, "the version that runs", rows["4"], "It runs now")
	saysNot(t, "the version that runs", rows["4"], "possible")
	for _, n := range []string{"3", "2", "1"} {
		saysNot(t, "version "+n, rows[n], "It runs now")
	}
	says(t, "the tab", tab, "settings", "passwords")
}

// TestAVersionThatWasBroughtBackNamesItsSource: and no other row speaks of one.
func TestAVersionThatWasBroughtBackNamesItsSource(t *testing.T) {
	versions := fourVersions()
	versions[1].RestoredFrom = 1
	_, _, rows := versionsAt(t, withVersions(t, versions...))
	from := regexp.MustCompile(`\bfrom (version )?1\b`)
	for n, row := range rows {
		if got := from.MatchString(wordsOf(row)); got != (n == "3") {
			t.Errorf("the row of version %s says that it came from version 1: %v: %q", n, got, wordsOf(row))
		}
	}
	if len(rows) != 4 {
		t.Errorf("there are %d rows, want four", len(rows))
	}
}

// TestWhetherOneCanGoBack: the word of the controller in the words of the page,
// with why not. What it did not say, or what the portal does not know, is not
// known and never possible.
func TestWhetherOneCanGoBack(t *testing.T) {
	for name, tc := range map[string]struct {
		earlier   v1.Revision
		says, not []string
	}{
		"exact":             {version(1, "v1", 2, true, v1.RestoreExact), []string{"Possible"}, []string{"Not possible", "Not known"}},
		"one field":         {version(1, "v1", 2, true, v1.RestorePackageFields, oneField), []string{"Not possible", "files of the app", "1 more field", oneField}, []string{"fields", "Not known"}},
		"two fields":        {version(1, "v1", 2, true, v1.RestorePackageFields, oneField, "Service/podinfo-podinfo .spec.ports"), []string{"Not possible", "files of the app", "2 more fields", oneField, "Service/podinfo-podinfo .spec.ports"}, []string{"Not known"}},
		"fields, not named": {version(1, "v1", 2, true, v1.RestorePackageFields), []string{"Not possible", "files of the app", "fields"}, []string{"0 more", "Not known"}},
		"a local module":    {version(1, "v1", 2, true, v1.RestoreLocalModule), []string{"Not possible", "module", "files"}, []string{"Not known", "fields"}},
		"too large":         {version(1, "v1", 2, true, v1.RestoreTooLarge), []string{"Not possible", "settings", "too large"}, []string{"Not known"}},
		"nothing said":      {version(1, "v1", 2, true, ""), []string{"Not known"}, []string{"possible"}},
		"a new word":        {version(1, "v1", 2, true, "Sideways"), []string{"Not known", "Sideways"}, []string{"possible"}},
	} {
		t.Run(name, func(t *testing.T) {
			tab, _, rows := versionsAt(t, withVersions(t, version(2, "v2", 1, true, v1.RestoreExact), tc.earlier))
			if rows["1"] == nil {
				t.Fatal("version 1 has no row")
			}
			says(t, "version 1", rows["1"], tc.says...)
			saysNot(t, "version 1", rows["1"], tc.not...)
			if got, want := commandOf(tab) != "", tc.earlier.Restore == v1.RestoreExact; got != want {
				t.Errorf("the page shows a command: %v, want %v", got, want)
			}
		})
	}
}

// broughtBack is r as the way back to the version with the number from.
func broughtBack(r v1.Revision, from int64) v1.Revision {
	r.RestoredFrom = from
	return r
}

// TestTheCommandToGoBack: for the newest version before the one that runs that
// was healthy and that one can go back to. Without one there is no command. A
// version that somebody went back from is none, and neither is the one that
// runs again.
func TestTheCommandToGoBack(t *testing.T) {
	runs := version(4, "v4", 1, true, v1.RestoreExact)
	for name, tc := range map[string]struct {
		versions []v1.Revision
		want     string
	}{
		"3 was never healthy":    {fourVersions(), "opm instance rollback podinfo 2 -n default"},
		"3 would do":             {[]v1.Revision{runs, version(3, "v3", 2, true, v1.RestoreExact), version(2, "v2", 3, true, v1.RestoreExact)}, "opm instance rollback podinfo 3 -n default"},
		"3 would lack a part":    {[]v1.Revision{runs, version(3, "v3", 2, true, v1.RestorePackageFields, oneField), version(2, "v2", 3, true, v1.RestoreExact)}, "opm instance rollback podinfo 2 -n default"},
		"none was healthy":       {[]v1.Revision{runs, version(3, "v3", 2, false, v1.RestoreExact)}, ""},
		"none can be restored":   {[]v1.Revision{runs, version(3, "v3", 2, true, v1.RestoreTooLarge), version(2, "v2", 3, true, "")}, ""},
		"only the one that runs": {[]v1.Revision{runs}, ""},
		"3 was left for 1, 2 would do": {[]v1.Revision{broughtBack(runs, 1), version(3, "v3", 2, true, v1.RestoreExact),
			version(2, "v2", 3, true, v1.RestoreExact), version(1, "v1", 4, true, v1.RestoreExact)}, "opm instance rollback podinfo 2 -n default"},
		"3 was left for 2, which runs": {[]v1.Revision{broughtBack(runs, 2), version(3, "v3", 2, true, v1.RestoreExact),
			version(2, "v2", 3, true, v1.RestoreExact)}, ""},
		"3 is 1 again, and 2 was left": {[]v1.Revision{runs, broughtBack(version(3, "v1", 2, true, v1.RestoreTooLarge), 1),
			version(2, "v2", 3, true, v1.RestoreExact), version(1, "v1", 4, true, v1.RestoreExact)}, "opm instance rollback podinfo 1 -n default"},
		"2 was left, and brought again after that": {[]v1.Revision{version(5, "v5", 1, true, v1.RestoreExact), broughtBack(version(4, "v2", 2, false, v1.RestoreExact), 2),
			broughtBack(version(3, "v1", 3, false, v1.RestoreExact), 1), version(2, "v2", 4, true, v1.RestoreExact), version(1, "v1", 5, false, v1.RestoreExact)}, "opm instance rollback podinfo 2 -n default"},
		"nobody knows what came after 2": {[]v1.Revision{broughtBack(runs, 1), version(2, "v2", 3, true, v1.RestoreExact)}, "opm instance rollback podinfo 2 -n default"},
	} {
		t.Run(name, func(t *testing.T) {
			s := withVersions(t, tc.versions...)
			tab, order, _ := versionsAt(t, s)
			if len(order) != len(tc.versions) {
				t.Errorf("there are %d rows, want %d", len(order), len(tc.versions))
			}
			if got := commandOf(tab); got != tc.want {
				t.Errorf("the command reads %q, want %q", got, tc.want)
			}
			if tc.want == "" && strings.Contains(s.get(t, versionsPage).body, rollsBack) {
				t.Error("the page names the command, although there is no way back")
			}
		})
	}
}

// TestInClusterTheFieldsHaveNoNames: the page still says why one cannot go
// back, and carries no text of the controller.
func TestInClusterTheFieldsHaveNoNames(t *testing.T) {
	s := newInClusterSite(t, apitest.F1WithRevisions(t), apitest.AllowAll)
	_, order, rows := versionsAt(t, s)
	if !slices.Equal(order, []string{"2", "1"}) {
		t.Fatalf("the rows are %q, want the two versions", order)
	}
	says(t, "version 2", rows["2"], "It runs now", "Never seen healthy", "from")
	says(t, "version 1", rows["1"], "Possible", "Was healthy")
	if strings.Contains(s.get(t, versionsPage).body, "containers[name=") {
		t.Error("the page carries the name of a field")
	}
}

// TestWithoutVersionsThereIsNoTab: an instance that records none, and any
// package. The address of the tab shows the Overview.
func TestWithoutVersionsThereIsNoTab(t *testing.T) {
	f1, recorded := newSite(t, apitest.F1(t), apitest.AllowAll), newSite(t, apitest.F1WithRevisions(t), apitest.AllowAll)
	for _, tc := range []struct {
		name, page string
		s          *site
		want       bool
	}{
		{"an instance with versions", podinfoPage, recorded, true},
		{"an instance without", podinfoPage, f1, false},
		{"a package", packagePage, f1, false},
		{"a package that installs one with versions", "/packages/pkg/installer", recorded, false},
	} {
		body := tc.s.get(t, tc.page+"?tab=versions").body
		labels, open, _ := stripOf(t, body)
		if got := slices.Contains(labels, "Versions"); got != tc.want {
			t.Errorf("%s has the tab Versions: %v, want %v", tc.name, got, tc.want)
		}
		if !tc.want && (open != "Overview" || findByID(parsed(t, body), "tree") == nil) {
			t.Errorf("%s: the address of the tab opens %q, want the Overview", tc.name, open)
		}
	}
}

// TestTheTabVersionsIsSound: for a screen reader, without code in the page, and
// with what the cluster wrote as text.
func TestTheTabVersionsIsSound(t *testing.T) {
	versions := fourVersions()
	versions[3].PackageFields = []string{hostile}
	versions[3].Module.Version = hostile
	s := withVersions(t, versions...)
	versionsAt(t, s)
	body := s.get(t, versionsPage).body
	checkNoInlineCode(t, versionsPage, body)
	checkAccessible(t, versionsPage, body)
	if strings.Contains(body, hostile) {
		t.Error("the page carries a text of the cluster as markup")
	}
}
