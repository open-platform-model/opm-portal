package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const schema = "docs.opmodel.dev/data/cue-catalog/v1"

// bundle is the data of one version, as the documentation bundles hold them,
// with one member that a provider has to bring and one blueprint.
func bundle(schema, version string) string {
	major, _, _ := strings.Cut(version, ".")
	member := func(kind, name, api, sentence, by string) string {
		return fmt.Sprintf(`{"kind":%q,"name":%q,"apiVersion":%q,"fqn":"opmodel.dev/catalogs/opm/%ss/%s@%s","title":"A title",`+
			`"page":"%ss/%s","description":%q,"fulfilment":%s,"spec":{"key":"a","cue":"#Only: \"a schema\""}}`, //nolint:misspell // the name of the field in the data
			kind, name, api, kind, name, api, kind, name, sentence, by)
	}
	return fmt.Sprintf(`{"schema":%q,"modulePath":"opmodel.dev/catalogs/opm@v%s","version":%q,"members":[%s],"transformers":[],"docNotes":[]}`,
		schema, major, version, strings.Join([]string{
			member("resource", "container", "v1beta1", "The container of "+version, `"catalog"`),
			member("trait", "backup", "v1alpha1", "The backup of "+version, `"provider"`),
			member("blueprint", "stateless-workload", "v1beta1", "The workload of "+version, `null`),
		}, ","))
}

// pulled is a folder as `opm-docs pull` leaves it, with these data by minor
// version.
func pulled(t *testing.T, data map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for minor, doc := range data {
		at := filepath.Join(dir, "catalog-opm", minor, "data")
		if err := os.MkdirAll(at, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(at, "catalog.json"), []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// before is a file with the data of an earlier run.
func before(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "catalogs.json")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func read(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestTheDataAreWritten: every released version, with what the portal shows and
// nothing of the rest. The build of the main branch is no version.
func TestTheDataAreWritten(t *testing.T) {
	dir := pulled(t, map[string]string{"4.9": bundle(schema, "4.9.2"), "4.10": bundle(schema, "4.10.1"), "5.0": bundle(schema, "5.0.0"), "edge": bundle(schema, "6.6.6")})
	file := before(t, "old")
	if err := update(dir, file); err != nil {
		t.Fatal(err)
	}
	got := read(t, file)
	for _, want := range []string{
		"4.9", "4.10", "5.0", "opmodel.dev/catalogs/opm@v4", "opmodel.dev/catalogs/opm@v5", "The container of 4.9.2", "The backup of 4.10.1", "The workload of 5.0.0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the file lacks %q", want)
		}
	}
	for _, not := range []string{"old", "6.6.6", "edge", "a schema"} {
		if strings.Contains(got, not) {
			t.Errorf("the file has %q", not)
		}
	}
	// The weekly look takes any change of the file for a new version.
	if err := update(dir, file); err != nil {
		t.Fatal(err)
	}
	if again := read(t, file); again != got {
		t.Error("the same bundles give another file the second time")
	}
}

// TestWhatCannotBeReadChangesNothing: the run fails, says what it was, and the
// file is as it was.
func TestWhatCannotBeReadChangesNothing(t *testing.T) {
	good := bundle(schema, "4.11.0")
	// with is the version 5.0.0 with one thing in it that is not as it should be.
	with := func(right, wrong string) string {
		doc := bundle(schema, "5.0.0")
		if !strings.Contains(doc, right) {
			t.Fatalf("the data hold no %s", right)
		}
		return strings.ReplaceAll(doc, right, wrong)
	}
	for name, tc := range map[string]struct {
		data map[string]string
		says string
	}{
		"another schema":      {map[string]string{"4.11": good, "5.0": bundle("docs.opmodel.dev/data/cue-catalog/v2", "5.0.0")}, "docs.opmodel.dev/data/cue-catalog/v2"},
		"no schema":           {map[string]string{"4.11": good, "5.0": bundle("", "5.0.0")}, "5.0"},
		"no JSON":             {map[string]string{"4.11": good, "5.0": "<html>"}, "5.0"},
		"no member":           {map[string]string{"4.11": good, "5.0": `{"schema":"` + schema + `","modulePath":"opmodel.dev/catalogs/opm@v5","version":"5.0.0","members":[]}`}, "5.0"},
		"a page elsewhere":    {map[string]string{"4.11": good, "5.0": with(`"page":"traits/backup"`, `"page":"//example.com/backup"`)}, "//example.com/backup"},
		"a page above":        {map[string]string{"4.11": good, "5.0": with(`"page":"traits/backup"`, `"page":"../../backup"`)}, "../../backup"},
		"another kind":        {map[string]string{"4.11": good, "5.0": with(`"kind":"trait"`, `"kind":"policy"`)}, "policy"},
		"no sentence":         {map[string]string{"4.11": good, "5.0": with("The backup of 5.0.0", " ")}, "traits/backup"},
		"brought by nobody":   {map[string]string{"4.11": good, "5.0": with(`"provider"`, `"nobody"`)}, "nobody"},
		"another minor in it": {map[string]string{"4.11": good, "5.0": bundle(schema, "5.1.0")}, "5.0"},
		"only the main build": {map[string]string{"edge": good}, ""},
		"nothing pulled":      {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			file := before(t, "the data of before")
			err := update(pulled(t, tc.data), file)
			if err == nil {
				t.Error("the run does not fail")
			} else if !strings.Contains(err.Error(), tc.says) {
				t.Errorf("it says %q, want it to name %q", err, tc.says)
			}
			if got := read(t, file); got != "the data of before" {
				t.Errorf("the file changed to %q", got)
			}
			left, err := os.ReadDir(filepath.Dir(file))
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != 1 {
				t.Errorf("it left %d files behind, want the one", len(left))
			}
		})
	}
}
