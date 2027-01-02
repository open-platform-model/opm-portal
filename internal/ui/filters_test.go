package ui

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

func TestParseFilters(t *testing.T) {
	q := url.Values{"health": {"Degraded"}, "kind": {"thing"}, "q": {" pod "}, "tab": {"x"}, "namespace": {""}}
	f := parseFilters(&installedFilters, q)
	if f.Values["health"] != "Degraded" || f.Values["q"] != "pod" || f.Values["kind"] != "" || f.Values["namespace"] != "" {
		t.Errorf("values = %v", f.Values)
	}
	if len(f.Ignored) != 1 || f.Ignored[0].Name != "kind" || f.Ignored[0].Remove != "/installed?health=Degraded&q=+pod+&tab=x" {
		t.Errorf("ignored = %+v", f.Ignored)
	}
	chips := make([]string, 0, len(f.Active))
	for _, c := range f.Active {
		chips = append(chips, c.Label+"="+c.Text+" -> "+c.Remove)
	}
	// A chip drops its own parameter and the ignored ones, and keeps tab.
	want := []string{"Search=pod -> /installed?health=Degraded&tab=x", "Health=Degraded -> /installed?q=+pod+&tab=x"}
	if strings.Join(chips, "|") != strings.Join(want, "|") {
		t.Errorf("chips = %q; want %q", chips, want)
	}
	if f.Clear != "/installed?tab=x" {
		t.Errorf("clear = %q; tab is not a filter and stays", f.Clear)
	}
}

// TestInstalledFilters filters the F1 list on the server, so each view is
// a plain link (portal:D14:R2, portal:D16:R2).
func TestInstalledFilters(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for query, want := range map[string][]string{
		"kind=package":                          {"package/pkg/podinfo"},
		"kind=instance&owner=cli":               {"instance/opm-system/opm-controller", "instance/web/web"},
		"provider=yes":                          {"instance/default/backup-provider"},
		"kind=provider":                         {"instance/default/backup-provider"},
		"applied=Failed":                        {"package/pkg/podinfo"},
		"module=opmodel.dev/modules/web_app@v1": {"instance/web/web"},
		"namespace=Not_A_Label":                 {},
		"uses=opmodel.dev/catalogs/opm/traits/backup@v1alpha1": {"instance/default/backup-consumer"},
	} {
		if got := listed(t, s, "/installed?"+query); !slices.Equal(got, want) {
			t.Errorf("/installed?%s lists %v; want %v", query, got, want)
		}
	}
	if main := mainOf(s.get(t, "/installed?uses=x").body); !strings.Contains(main, "Packages are not included") {
		t.Error("the uses filter does not say packages are left out")
	}
}

// TestInstalledPackagesForbidden: one kind locked, the other listed.
func TestInstalledPackagesForbidden(t *testing.T) {
	body := newSite(t, apitest.F1(t), apitest.DenyResources("modulepackages")).get(t, "/installed").body
	if list := wordsOf(findByID(parsed(t, body), "list")); !strings.Contains(list, "Module packages") || !strings.Contains(list, "locked") {
		t.Errorf("the list does not say that the packages are locked: %s", list)
	}
	if n := len(appRows(t, body)); n != 6 {
		t.Errorf("%d rows, want the six instances", n)
	}
}

// fieldOptions returns the option texts of the named select field, "" for a
// control that is not a select.
func fieldOptions(f filterForm, name string) []string {
	for i := range f.Fields {
		if fld := &f.Fields[i]; fld.Name == name {
			out := make([]string, 0, len(fld.Select))
			for _, o := range fld.Select {
				out = append(out, o.Text)
			}
			return out
		}
	}
	return nil
}

func fieldNamed(f filterForm, name string) *field {
	for i := range f.Fields {
		if f.Fields[i].Name == name {
			return &f.Fields[i]
		}
	}
	return nil
}

// TestFilterFieldsNameTheirEmptyChoice: each select's first option names the
// empty choice in words, and a field without choices is a text field.
func TestFilterFieldsNameTheirEmptyChoice(t *testing.T) {
	form := newChoiceForm(parseFilters(&installedFilters, nil), "x", nil, formInput{})
	for _, name := range []string{"uses", "namespace", "module"} {
		if fld := fieldNamed(form, name); fld == nil || fld.IsSelect {
			t.Errorf("%s is %+v; with no choices supplied it stays a text input", name, fld)
		}
	}
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	installed := installedFormOf(t, s.get(t, "/installed").body)
	for label, want := range map[string]string{"State": "Any state", "Namespace": "All namespaces"} {
		if f := fieldLabelled(installed, label); f == nil || len(f.options) < 2 || f.options[0].value != "" || f.options[0].text != want {
			t.Errorf("the field %s of Installed does not begin with %q: %+v", label, want, f)
		}
	}
}

// TestEveryFieldBeginsWithAnEmptyChoice: on each page with a form, and the
// empty choice is in words.
func TestEveryFieldBeginsWithAnEmptyChoice(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	selects := 0
	for _, page := range []string{"/", "/installed", podinfoPage + "?tab=events", catalogPage(opmCatalog), catalogPage(opmCatalog) + "&tab=users", catalogPage(opmCatalog) + "&tab=events"} {
		main := findByID(parsed(t, s.get(t, page).body), "main")
		for _, sel := range descendants(main, func(n *html.Node) bool { return n.Data == "select" && !insideOf(n, "#logs") }) {
			selects++
			if first := firstNode(sel, isTag("option")); first == nil || attr(first, "value") != "" || wordsOf(first) == "" {
				t.Errorf("%s: the field %s does not begin with an empty choice in words, but with %q", page, attr(sel, "name"), wordsOf(first))
			}
		}
	}
	if selects < 10 {
		t.Errorf("only %d fields were looked at", selects)
	}
}

// TestALockedListHasNoCount: an option has no number when its rows come from a
// list that the reader may not read, or that failed. A reader of some
// namespaces can type the name of one.
func TestALockedListHasNoCount(t *testing.T) {
	f1 := apitest.F1(t)
	for name, tc := range map[string]struct {
		s     *site
		kinds map[string]bool // the kinds of the field Kind, and whether each has a number
	}{
		"only in default":          {newSite(t, f1, onlyInDefault("moduleinstances", "modulepackages")), map[string]bool{"Instance": false, "Package": false}},
		"no packages":              {newSite(t, f1, apitest.DenyResources("modulepackages")), map[string]bool{"Instance": true, "Package": false}},
		"no instances":             {newSite(t, f1, apitest.DenyResources("moduleinstances")), map[string]bool{"Instance": false, "Package": true}},
		"the packages do not come": {mount(t, failing(apitest.New(t, f1, apitest.AllowAll), "/packages")), map[string]bool{"Instance": true, "Package": false}},
	} {
		form := installedFormOf(t, tc.s.get(t, "/installed").body)
		kind, state := fieldLabelled(form, "Kind"), fieldLabelled(form, "State")
		if kind == nil || state == nil {
			t.Fatalf("%s: the form has no Kind or no State", name)
		}
		for word, counted := range tc.kinds {
			for _, o := range kind.options {
				if strings.HasPrefix(o.text, word) && countRE.MatchString(o.text) != counted {
					t.Errorf("%s: Kind offers %q, want a number: %v", name, o.text, counted)
				}
			}
		}
		for _, o := range state.options {
			if countRE.MatchString(o.text) {
				t.Errorf("%s: State offers %q, although not all apps were read", name, o.text)
			}
		}
		if ns := fieldLabelled(form, "Namespace"); ns == nil || ns.node.Data != "input" {
			t.Errorf("%s: nobody can type a namespace", name)
		}
	}
}

// TestFilterOptionsReadTextAndCount: an option reads "Text (n)" when its
// count is known, and plain when it is not, never with a zero in place of
// an unknown count (portal:D7:R2); a parameter in NoCount shows none; a
// contract shows by its short name with the full value; a value in the URL
// among no choice is an extra selected option.
func TestFilterOptionsReadTextAndCount(t *testing.T) {
	const backup = "opmodel.dev/catalogs/opm/traits/backup@v1alpha1"
	q := url.Values{"namespace": {"team-z"}, "uses": {backup}, "kind": {"package"}}
	form := newChoiceForm(parseFilters(&installedFilters, q), "x", nil, formInput{
		Choices: map[string][]string{"namespace": {"cert-manager", "default"}, "uses": {backup, "opmodel.dev/catalogs/opm/crds/x@v1"}},
		Counts: map[string]map[string]int{
			"namespace": {"cert-manager": 1, "default": 3},
			"kind":      {"instance": 5}, // package: its list is locked, so no count
			"owner":     {"controller": 4},
		},
		NoCount: map[string]bool{"owner": true},
	})
	if got := fieldOptions(form, "namespace"); strings.Join(got, "|") != "All namespaces|cert-manager (1)|default (3)|team-z" {
		t.Errorf("namespace options = %q", got)
	}
	if fld := fieldNamed(form, "namespace"); !fld.IsSelect || !fld.Select[3].Selected || fld.Select[3].Value != "team-z" {
		t.Errorf("the URL value is not the selected extra option: %+v", fld.Select)
	}
	uses := fieldNamed(form, "uses")
	if uses.Select[1].Value != backup || uses.Select[1].Text != "traits/backup@v1alpha1" || !uses.Select[1].Selected {
		t.Errorf("uses option = %+v; want the full value, the short text, selected", uses.Select[1])
	}
	if got := fieldOptions(form, "kind"); strings.Join(got, "|") != "Any kind|Instance (5)|Package|Provider" {
		t.Errorf("kind options = %q; the option without a count must carry none", got)
	}
	for _, o := range fieldOptions(form, "owner") {
		if strings.Contains(o, "(") {
			t.Errorf("owner option %q carries a count although its parameter is in NoCount", o)
		}
	}
}

// TestFilterChipsReadLabelAndKeepTheFullValue (installed-05): the chip text
// is the value's words, a contract and a module path shortened, and the
// chip keeps the full value.
func TestFilterChipsReadLabelAndKeepTheFullValue(t *testing.T) {
	const backup = "opmodel.dev/catalogs/opm/traits/backup@v1alpha1"
	f := parseFilters(&installedFilters, url.Values{"uses": {backup}, "module": {"opmodel.dev/modules/web_app@v1"}, "applied": {"Failed"}})
	got := map[string][2]string{}
	for _, c := range f.Active {
		got[c.Label] = [2]string{c.Text, c.Value}
	}
	want := map[string][2]string{
		"Uses":       {"traits/backup@v1alpha1", backup},
		"Module":     {"web_app@v1", "opmodel.dev/modules/web_app@v1"},
		"Controller": {"Failed", "Failed"},
	}
	for label, w := range want {
		if got[label] != w {
			t.Errorf("chip %s = %v; want %v", label, got[label], w)
		}
	}
	if c := moduleChip("OCIRepository pkg/podinfo-release"); c != "OCIRepository pkg/podinfo-release" {
		t.Errorf("a package's source string is shortened to %q", c)
	}
}

// TestFilterSpecListsFixedValuesOnly: the remembered-filter spec names the
// fixed values of the enumerated parameters, and leaves every parameter drawn
// from the rows as free text.
func TestFilterSpecListsFixedValuesOnly(t *testing.T) {
	var spec map[string]struct {
		Params map[string][]string `json:"params"`
	}
	if err := json.Unmarshal([]byte(filterSpec()), &spec); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"uses", "namespace", "module", "q"} {
		if v, ok := spec["installed"].Params[p]; !ok || v != nil {
			t.Errorf("installed %s = %v (present %v); want free text", p, v, ok)
		}
	}
	// The browser drops a remembered state that is none of these.
	for _, want := range []string{"wrong", "unknown", "working", "changed", "suspended", "fine", "controller:Failed", "health:Degraded"} {
		if got := spec["installed"].Params["state"]; !slices.Contains(got, want) {
			t.Errorf("installed state = %v; want %s among the fixed values", got, want)
		}
	}
}

// TestInactiveProviderStatus: Inactive is accepted and not active.
func TestInactiveProviderStatus(t *testing.T) {
	accepted := providerRow{Registration: v1.Registration{Accepted: true, Active: false}}
	active := providerRow{Registration: v1.Registration{Accepted: true, Active: true}}
	refused := providerRow{Registration: v1.Registration{Accepted: false, Verdict: verdictRefused}}
	f := map[string]string{"pstatus": "inactive"}
	if !matchesProvider(&accepted, f) || matchesProvider(&active, f) || matchesProvider(&refused, f) {
		t.Error("pstatus=inactive must match an accepted, not active registration only")
	}
}

// TestFilterFormsReplaceTheirAddress: a form applies by replacing its history
// entry and aborting an older request (installed-22).
func TestFilterFormsReplaceTheirAddress(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	const form = `data-filters="installed" hx-sync="this:replace" hx-replace-url="true"`
	if all := mainOf(s.get(t, "/installed").body); !strings.Contains(all, form) {
		t.Errorf("/installed lacks %s", form)
	}
}
