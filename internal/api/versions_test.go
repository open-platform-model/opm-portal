package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

const (
	podinfoDoc = base + "/instances/default/podinfo"
	serviceDoc = base + "/packages/" + readmodeltest.ServicePackageNamespace + "/" + readmodeltest.ServicePackageName
)

// fieldsNamed returns the JSON value of every field called name in a document,
// each after the kind and the name of the object that has it.
func fieldsNamed(t *testing.T, res response, name string) []string {
	t.Helper()
	if res.status != http.StatusOK {
		t.Fatalf("status %d: %s", res.status, res.body)
	}
	var doc any
	if err := json.Unmarshal(res.body, &doc); err != nil {
		t.Fatal(err)
	}
	out := []string{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if f, ok := x[name]; ok {
				js, err := json.Marshal(f)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, fmt.Sprintf("%v/%v %s", lookup(x, "ref", "kind"), lookup(x, "ref", "name"), js))
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(doc)
	slices.Sort(out)
	return out
}

// TestDocumentsSayWhatIsKept: the instance, its package and both graphs say of
// the marked Service, and of nothing else, that it stays in the cluster.
func TestDocumentsSayWhatIsKept(t *testing.T) {
	// Requirement: An object, an instance and a graph say what stays and what ran before.
	// Fails when: a document does not say it of a marked object, says it of another one, or has the field for an object that is not kept.
	marked := []string{"Service/" + readmodeltest.PodinfoServiceName + " true"}
	for _, tc := range []struct {
		name, value string
		rule        readmodeltest.Rule
		want        []string
	}{
		{"marked", "true", readmodeltest.AllowAll, marked},
		{"a value that is not allowed", "yes", readmodeltest.AllowAll, nil},
		{"marked, and the caller may not read it", "true", readmodeltest.DenyResources("services"), nil},
	} {
		for mode, opts := range modes {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				objs := readmodeltest.WithServicePackage(t, loadF1(t))
				readmodeltest.Find(t, objs, "Service", readmodeltest.PodinfoServiceName).SetAnnotations(map[string]string{"opmodel.dev/keep": tc.value})
				e := newEnv(t, objs, tc.rule, opts...)
				for _, path := range []string{
					podinfoDoc, podinfoDoc + "/graph", podinfoDoc + "/graph?components=open&expand=all",
					serviceDoc, serviceDoc + "/graph", serviceDoc + "/graph?components=open&expand=all",
				} {
					if got := fieldsNamed(t, e.get(t, path), "keep"); !slices.Equal(got, tc.want) {
						t.Errorf("GET %s: keep on %v, want %v", path, got, tc.want)
					}
				}
				for _, path := range []string{base + "/instances", base + "/packages"} {
					if got := fieldsNamed(t, e.get(t, path), "keep"); len(got) != 0 {
						t.Errorf("GET %s: a list item carries the mark: %v", path, got)
					}
				}
			})
		}
	}
}

// withThreeVersions is readmodeltest.WithRevisions with a third version whose
// word for going back the portal does not know.
func withThreeVersions(t *testing.T) []*unstructured.Unstructured {
	t.Helper()
	objs := readmodeltest.WithRevisions(t, loadF1(t))
	u := readmodeltest.Find(t, objs, "ModuleInstance", "podinfo")
	if err := unstructured.SetNestedSlice(u.Object, append(readmodeltest.Revisions(), map[string]any{
		"revision":  int64(3),
		"module":    map[string]any{"path": "testing.opmodel.dev/modules/controller/podinfo@v0", "version": "v0.1.12"},
		"values":    map[string]any{"password": readmodeltest.EarlierSetting + "3"},
		"appliedAt": "2026-10-21T09:00:00Z",
		"restore":   "AWordOfALaterController",
	}), "status", "revisions"); err != nil {
		t.Fatal(err)
	}
	return objs
}

// TestAnInstanceServesItsEarlierVersions: every field of each version, the
// newest first, a field that says nothing absent, and the names of the fields
// that the controller wrote only in local mode.
func TestAnInstanceServesItsEarlierVersions(t *testing.T) {
	// Scenarios: Two earlier versions; In-cluster
	// Fails when: a version, a field or the order is wrong, a word of the controller is changed or left out, or the names of the fields leave an in-cluster server.
	const module = `"testing.opmodel.dev/modules/controller/podinfo@v0"`
	for mode, fields := range map[string]string{
		"local":      `, "packageFields": ["Deployment/podinfo-podinfo .spec.template.spec.containers[name=\"podinfo\"].resources"]`,
		"in-cluster": "",
	} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t, withThreeVersions(t), readmodeltest.AllowAll, modes[mode]...)
			raw := decode[map[string]json.RawMessage](t, e.get(t, podinfoDoc))["revisions"]
			want := `[
				{"revision": 3, "module": {"path": ` + module + `, "version": "v0.1.12"}, "appliedAt": "2026-10-21T09:00:00Z", "restore": "AWordOfALaterController"},
				{"revision": 2, "module": {"path": ` + module + `, "version": "v0.1.11"}, "appliedAt": "2026-10-20T09:00:00Z", "restoredFrom": 1, "restore": "PackageFields"` + fields + `},
				{"revision": 1, "module": {"path": ` + module + `, "version": "v0.1.10"}, "appliedAt": "2026-10-19T09:00:00Z", "healthyAt": "2026-10-19T09:00:31Z", "restore": "Exact"}
			]`
			if raw == nil {
				t.Fatal("the instance carries no versions")
			}
			var got, expected any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(want), &expected); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("revisions = %s, want %s", raw, compact(t, []byte(want)))
			}
		})
	}
}

// TestTheObjectHoldsNoFieldNamesInCluster: the YAML view of an instance leaves
// out in-cluster what its document leaves out, and keeps the rest.
func TestTheObjectHoldsNoFieldNamesInCluster(t *testing.T) {
	// Scenario: In-cluster
	// Fails when: an in-cluster client reads in the YAML view the names that the document of the instance hides, or the view loses the version.
	for mode, want := range map[string]int{"local": 1, "in-cluster": 0} {
		t.Run(mode, func(t *testing.T) {
			res := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), readmodeltest.AllowAll, modes[mode]...).get(t, installedObject)
			if got := fieldsNamed(t, res, "packageFields"); len(got) != want {
				t.Errorf("packageFields = %v, want %d", got, want)
			}
			if got := fieldsNamed(t, res, "restore"); len(got) != 2 {
				t.Errorf("restore = %v, want that of both versions", got)
			}
		})
	}
}

// TestOnlyTheInstanceCarriesVersions: no list, graph or package has the field,
// and neither has an instance whose controller records none.
func TestOnlyTheInstanceCarriesVersions(t *testing.T) {
	// Scenario: A controller that records none
	// Requirement: An object, an instance and a graph say what stays and what ran before. A list item carries neither.
	// Fails when: a list item, a graph or a package carries versions, or an instance without any has the field.
	for mode, opts := range modes {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), readmodeltest.AllowAll, opts...)
			for path, want := range map[string]int{
				podinfoDoc:            1,
				podinfoDoc + "/graph": 0,
				base + "/instances":   0,
				base + "/packages":    0,
				installer:             0,
				installer + "/graph":  0,
				base + "/instances/cert-manager/cert-manager": 0,
			} {
				if got := fieldsNamed(t, e.get(t, path), "revisions"); len(got) != want {
					t.Errorf("GET %s: %d fields called revisions, want %d: %v", path, len(got), want, got)
				}
			}
		})
	}
}

// TestOwnersSayThatTheyAreSuspended: an instance and a package say so, in the
// document and in the list, only when their own spec does.
func TestOwnersSayThatTheyAreSuspended(t *testing.T) {
	// Design: suspended is spec.suspend as written, true or absent.
	// Fails when: a suspended app does not say so, or one has the field whose spec does not ask for it.
	for kind, o := range prunedOwners {
		for name, tc := range map[string]struct {
			suspend any
			want    string
		}{"true": {true, "true"}, "false": {false, ""}, "absent": {nil, ""}} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				objs := loadF1(t)
				u := readmodeltest.Find(t, objs, o.kind, "podinfo")
				unstructured.RemoveNestedField(u.Object, "spec", "suspend")
				if tc.suspend != nil {
					if err := unstructured.SetNestedField(u.Object, tc.suspend, "spec", "suspend"); err != nil {
						t.Fatal(err)
					}
				}
				for where, fields := range ownerFields(t, newEnv(t, objs, readmodeltest.AllowAll), o.list, o.namespace, "podinfo") {
					if got := string(fields["suspended"]); got != tc.want {
						t.Errorf("%s: suspended = %q, want %q", where, got, tc.want)
					}
				}
			})
		}
	}
}
