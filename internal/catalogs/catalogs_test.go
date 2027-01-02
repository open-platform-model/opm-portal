package catalogs

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

const (
	opm4      = "opmodel.dev/catalogs/opm@v4"
	opm5      = "opmodel.dev/catalogs/opm@v5"
	backup    = "testing.opmodel.dev/catalogs/controller/backup@v0"
	prefix    = "opmodel.dev/catalogs/opm/"
	docsOfOPM = "https://open-platform-model.github.io/opmodel.dev/catalogs/opm/"
)

// known is the catalog at path in version, which has to be known.
func known(t *testing.T, path, version string) Catalog {
	t.Helper()
	c, ok := Contents(path, version)
	if !ok {
		t.Fatalf("%s %s is not known", path, version)
	}
	return c
}

func memberOf(c Catalog, contract string) *Member {
	for i := range c.Members {
		if c.Members[i].Contract == contract {
			return &c.Members[i]
		}
	}
	return nil
}

// TestEachVersionOfTheDocumentationIsThere: from 4.5 on, with as many members
// as the published documentation of this version has.
func TestEachVersionOfTheDocumentationIsThere(t *testing.T) {
	for _, tc := range []struct {
		path, version, minor          string
		resources, traits, blueprints int
	}{
		{opm4, "4.5.2", "4.5", 13, 28, 5},
		{opm4, "4.6.0", "4.6", 13, 28, 5},
		{opm4, "4.7.0", "4.7", 13, 26, 5},
		{opm4, "4.8.0", "4.8", 13, 26, 5},
		{opm4, "4.9.2", "4.9", 13, 26, 5},
		{opm4, "4.10.1", "4.10", 13, 26, 5},
		{opm4, "4.11.0", "4.11", 13, 26, 5},
		{opm5, "5.0.0", "5.0", 13, 26, 5},
	} {
		t.Run(tc.version, func(t *testing.T) {
			c := known(t, tc.path, tc.version)
			n := map[string]int{}
			for _, m := range c.Members {
				n[m.Kind]++
			}
			if n["resource"] != tc.resources || n["trait"] != tc.traits || n["blueprint"] != tc.blueprints || len(n) != 3 {
				t.Errorf("it holds %v, want %d resources, %d traits and %d blueprints", n, tc.resources, tc.traits, tc.blueprints)
			}
			if want := docsOfOPM + tc.minor + "/"; c.Docs != want {
				t.Errorf("its documentation is at %q, want %q", c.Docs, want)
			}
		})
	}
}

// TestEveryMemberIsWhole: nothing of a member is empty, its parts say the same
// as its full name, and no contract is there twice.
func TestEveryMemberIsWhole(t *testing.T) {
	for _, u := range []Use{{opm4, "4.5.2"}, {opm4, "4.11.0"}, {opm5, "5.0.0"}} {
		c := known(t, u.Path, u.Version)
		seen := map[string]bool{}
		for _, m := range c.Members {
			if seen[m.Contract] {
				t.Errorf("%s: %s is there twice", u.Version, m.Contract)
			}
			seen[m.Contract] = true
			if want := prefix + m.Kind + "s/" + m.Name + "@" + m.Version; m.Contract != want {
				t.Errorf("%s: the contract %q does not say its parts: %q", u.Version, m.Contract, want)
			}
			if strings.TrimSpace(m.Sentence) == "" {
				t.Errorf("%s: %s has no sentence", u.Version, m.Contract)
			}
			if want := c.Docs + m.Kind + "s/" + m.Name + "/"; m.Page != want {
				t.Errorf("%s: the page of %s is %q, want %q", u.Version, m.Contract, m.Page, want)
			}
		}
	}
}

// TestWhatAMemberSays: one of each version as the documentation has it, and
// what a provider has to bring.
func TestWhatAMemberSays(t *testing.T) {
	m := memberOf(known(t, opm4, "4.11.0"), prefix+"resources/container@v1beta1")
	if m == nil {
		t.Fatal("4.11 has no container@v1beta1")
	}
	want := Member{
		Kind: "resource", Name: "container", Version: "v1beta1", Contract: prefix + "resources/container@v1beta1",
		Sentence: "The main container of a workload: image, ports, environment, probes and resources",
		Page:     docsOfOPM + "4.11/resources/container/",
	}
	if *m != want {
		t.Errorf("container is\n%+v, want\n%+v", *m, want)
	}
	for version, contracts := range map[string][]string{
		"4.11.0": {prefix + "traits/backup@v1alpha1", prefix + "traits/backup-command@v1alpha1"},
		"5.0.0":  {prefix + "traits/backup@v1alpha2", prefix + "traits/backup-command@v1alpha2"},
	} {
		path := opm4
		if strings.HasPrefix(version, "5") {
			path = opm5
		}
		var got []string
		for _, m := range known(t, path, version).Members {
			if m.ByProvider {
				got = append(got, m.Contract)
			}
		}
		if len(got) != len(contracts) || !strings.Contains(strings.Join(got, " "), contracts[0]) || !strings.Contains(strings.Join(got, " "), contracts[1]) {
			t.Errorf("%s: a provider has to bring %q, want %q", version, got, contracts)
		}
	}
}

// TestWhatVersionIsKnown: the minor version decides, whatever the patch is. No
// other version is ever taken in its place, and a path belongs to its major.
func TestWhatVersionIsKnown(t *testing.T) {
	for _, tc := range []struct {
		name, path, version string
		want                bool
	}{
		{"the version of the data", opm4, "4.6.0", true},
		{"another patch", opm4, "4.6.3", true},
		{"a newer minor", opm5, "5.99.0", false},
		{"an older minor", opm4, "4.4.0", false},
		{"a prerelease", opm5, "5.0.0-rc.1", false},
		{"a prerelease of a known minor", opm4, "4.11.1-rc.1", false},
		{"no version", opm4, "", false},
		{"only a minor", opm4, "4.11", false},
		{"no number", opm4, "latest", false},
		{"more than a version", opm4, "4.11.0.1", false},
		{"the version of the other major", opm4, "5.0.0", false},
		{"and the other way round", opm5, "4.11.0", false},
		{"somebody else's catalog", backup, "4.11.0", false},
		{"a path that only begins like OPM's", "opmodel.dev/catalogs/opm-more@v4", "4.11.0", false},
		{"no path", "", "4.11.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, ok := Contents(tc.path, tc.version)
			if ok != tc.want {
				t.Fatalf("Contents(%q, %q) says known=%t, want %t", tc.path, tc.version, ok, tc.want)
			}
			if !ok && (len(c.Members) > 0 || c.Docs != "") {
				t.Errorf("a version that is not known has contents: %d members, %q", len(c.Members), c.Docs)
			}
		})
	}
}

// TestTheOverviewOfAllVersions: for each major of OPM's catalog, also one that
// nobody has seen yet, and for no other catalog.
func TestTheOverviewOfAllVersions(t *testing.T) {
	for path, want := range map[string]string{
		opm4: docsOfOPM, opm5: docsOfOPM, "opmodel.dev/catalogs/opm@v6": docsOfOPM,
		backup: "", "opmodel.dev/catalogs/opm-more@v4": "", "example.com/opmodel.dev/catalogs/opm@v4": "", "": "",
	} {
		if got := Overview(path); got != want {
			t.Errorf("Overview(%q) = %q, want %q", path, got, want)
		}
	}
}

// TestAContractIsOneMember: among the catalogs in use, in whatever order they
// are named, and never one of a catalog that is not in use.
func TestAContractIsOneMember(t *testing.T) {
	both := []Use{{opm4, "4.11.0"}, {opm5, "5.0.0"}}
	for _, tc := range []struct {
		name, contract string
		uses           []Use
		page           string // below the documentation of OPM, "" when there is no member
	}{
		{"the older of two", prefix + "resources/container@v1beta1", both, "4.11/resources/container/"},
		{"the newer of two", prefix + "resources/container@v1beta2", both, "5.0/resources/container/"},
		{"the other order", prefix + "resources/container@v1beta1", []Use{both[1], both[0]}, "4.11/resources/container/"},
		{"both hold it", prefix + "resources/container@v1beta1", []Use{{opm4, "4.9.2"}, {opm4, "4.11.0"}}, "4.11/resources/container/"},
		{"both hold it, the other order", prefix + "resources/container@v1beta1", []Use{{opm4, "4.11.0"}, {opm4, "4.9.2"}}, "4.11/resources/container/"},
		{"only in the lower one", prefix + "traits/sizing@v1beta1", []Use{{opm4, "4.6.0"}, {opm4, "4.11.0"}}, "4.6/traits/sizing/"},
		{"in none of them", prefix + "resources/container@v1beta2", both[:1], ""},
		{"no such contract", prefix + "resources/nothing@v1", both, ""},
		{"nothing in use", prefix + "resources/container@v1beta1", nil, ""},
		{"a version that is not known", prefix + "resources/container@v1beta2", []Use{{opm5, "5.99.0"}}, ""},
		{"somebody else's", "testing.opmodel.dev/catalogs/x/traits/y@v1", []Use{{backup, "0.1.0"}}, ""},
		{"no contract", "", both, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := Find(tc.contract, tc.uses)
			if ok != (tc.page != "") {
				t.Fatalf("found=%t, want %t: %+v", ok, tc.page != "", m)
			}
			if !ok && m != (Member{}) {
				t.Errorf("no member was found, and it gives %+v", m)
			}
			if ok && (m.Page != docsOfOPM+tc.page || m.Contract != tc.contract) {
				t.Errorf("it is %s at %s, want %s", m.Contract, m.Page, docsOfOPM+tc.page)
			}
		})
	}
}

// TestNothingOfTheModuleIsImported: the package stands below all others, and
// nothing in it can reach the network.
func TestNothingOfTheModuleIsImported(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(path, "opm-portal") || path == "net" || strings.HasPrefix(path, "net/http") {
				t.Errorf("%s imports %s", f.Name(), path)
			}
		}
	}
}
