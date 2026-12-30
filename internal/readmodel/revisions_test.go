package readmodel

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

// wantNoSetting fails when v, as JSON, holds a setting of any version.
func wantNoSetting(t *testing.T, name string, v any) {
	t.Helper()
	js, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{readmodeltest.EarlierSetting, `"values"`} {
		if strings.Contains(string(js), leak) {
			t.Errorf("%s holds %q: %s", name, leak, js)
		}
	}
}

// wantEntriesWithoutValues fails unless obj keeps both earlier versions with
// every field but their settings.
func wantEntriesWithoutValues(t *testing.T, name string, obj map[string]any) {
	t.Helper()
	got, _, err := unstructured.NestedSlice(obj, "status", "revisions")
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if want := readmodeltest.RevisionsWithoutValues(); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: status.revisions = %v, want %v", name, got, want)
	}
}

// TestHeldInstanceKeepsEarlierVersionsWithoutSettings: the held object keeps
// what ran before and none of its settings, and no view holds one (portal:D8).
func TestHeldInstanceKeepsEarlierVersionsWithoutSettings(t *testing.T) {
	e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), allowAll, allowAll)

	held, err := e.m.getHeld(t.Context(), moduleInstances, "default", "podinfo")
	if err != nil {
		t.Fatal(err)
	}
	wantNoSetting(t, "held object", held.Object)
	wantEntriesWithoutValues(t, "held object", held.Object)

	wantNoSetting(t, "detail view", e.instance(t, "default", "podinfo"))
	list, err := e.m.ListInstances(t.Context(), alice, e.grant(t, "list", moduleInstances, "default", ""), "default")
	if err != nil {
		t.Fatal(err)
	}
	wantNoSetting(t, "list view", list)
}

// TestObjectReadOnDemandHidesEarlierSettings: the read for a YAML view does
// not take the held copy, so it is stripped on its own (portal:D8).
func TestObjectReadOnDemandHidesEarlierSettings(t *testing.T) {
	e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), allowAll, allowAll)
	obj, err := e.m.Object(t.Context(), alice, e.grant(t, "get", moduleInstances, "default", "podinfo"),
		ResolvedKind{Resource: moduleInstances, Namespaced: true},
		ObjectRef{Group: opmGroup, Kind: "ModuleInstance", Namespace: "default", Name: "podinfo"})
	if err != nil {
		t.Fatalf("Object: %v", err)
	}
	wantNoSetting(t, "object", obj)
	wantEntriesWithoutValues(t, "object", obj)
}

// TestStripEarlierVersions: status before and after stripping, for both kinds
// the rule covers. A part whose form the portal does not know goes whole,
// because it cannot tell where the settings are in it.
func TestStripEarlierVersions(t *testing.T) {
	entry := func() map[string]any { return map[string]any{"revision": int64(3), "restore": "TooLarge"} }
	withValues := func(values any) map[string]any {
		e := entry()
		e["values"] = values
		return e
	}
	hidden := map[string]any{"password": "x"}
	for _, tc := range []struct {
		name         string
		status, want map[string]any
	}{
		{"every entry loses its settings",
			map[string]any{"revisions": readmodeltest.Revisions(), "phase": "p"},
			map[string]any{"revisions": readmodeltest.RevisionsWithoutValues(), "phase": "p"}},
		{"settings that are not an object",
			map[string]any{"revisions": []any{withValues("x"), withValues([]any{"x"})}},
			map[string]any{"revisions": []any{entry(), entry()}}},
		{"an object in place of the list",
			map[string]any{"revisions": map[string]any{"1": withValues(hidden)}, "phase": "p"},
			map[string]any{"phase": "p"}},
		{"text in place of the list",
			map[string]any{"revisions": `[{"values":{"password":"x"}}]`, "phase": "p"},
			map[string]any{"phase": "p"}},
		{"entries that are not objects",
			map[string]any{"revisions": []any{`{"values":{"password":"x"}}`, withValues(hidden), []any{withValues(hidden)}}},
			map[string]any{"revisions": []any{entry()}}},
		{"an entry without settings",
			map[string]any{"revisions": []any{entry()}},
			map[string]any{"revisions": []any{entry()}}},
		{"no list", map[string]any{"phase": "p"}, map[string]any{"phase": "p"}},
		{"no status", nil, nil},
	} {
		for _, kind := range []string{"ModuleInstance", "ModulePackage"} {
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				object := func(status map[string]any) *unstructured.Unstructured {
					u := &unstructured.Unstructured{Object: map[string]any{
						"apiVersion": "opmodel.dev/v1alpha1", "kind": kind,
						"metadata": map[string]any{"name": "x", "namespace": "y"},
						"spec":     map[string]any{"prune": true},
					}}
					if status != nil {
						u.Object["status"] = status
					}
					return u.DeepCopy()
				}
				got, want := object(tc.status), object(tc.want)
				strip(got)
				if !reflect.DeepEqual(got.Object, want.Object) {
					t.Errorf("stripped to %v, want %v", got.Object, want.Object)
				}
			})
		}
	}
}

// TestStripKeepsRevisionsOfOtherKinds: a list of the same name elsewhere shows
// as kubectl shows it, also on a kind that only shares its name with OPM's.
func TestStripKeepsRevisionsOfOtherKinds(t *testing.T) {
	for _, gvk := range [][2]string{{"example.com/v1", "Thing"}, {"example.com/v1", "ModuleInstance"}} {
		u := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": gvk[0], "kind": gvk[1],
			"metadata": map[string]any{"name": "x"},
			"status":   map[string]any{"revisions": readmodeltest.Revisions()},
		}}
		want := u.DeepCopy()
		strip(u)
		if !reflect.DeepEqual(u.Object, want.Object) {
			t.Errorf("%s %s stripped to %v, want it unchanged", gvk[0], gvk[1], u.Object)
		}
	}
}
