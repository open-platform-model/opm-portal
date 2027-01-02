package readmodel

import (
	"reflect"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

// versionsOf returns what the view of default/podinfo carries when the
// controller recorded revisions as its status.revisions, nil for none.
func versionsOf(t *testing.T, revisions any) []Revision {
	t.Helper()
	objs := loadF1(t)
	setField(t, find(t, objs, "ModuleInstance", "podinfo"), revisions, "status", "revisions")
	d := newEnv(t, objs, allowAll, allowAll).instance(t, "default", "podinfo")
	return d.Revisions
}

// TestInstanceCarriesItsEarlierVersions: every field of a version, the newest
// first, and no setting.
func TestInstanceCarriesItsEarlierVersions(t *testing.T) {
	// Scenario: Two earlier versions
	// Fails when: a version is missing, the oldest stands first, a field is lost, a version that was never healthy has a time, or a setting is carried.
	e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), allowAll, allowAll)
	got := e.instance(t, "default", "podinfo").Revisions
	const module = "testing.opmodel.dev/modules/controller/podinfo@v0"
	want := []Revision{
		{
			Revision: 2, Module: ModuleRef{Path: module, Version: "v0.1.11"},
			AppliedAt:    time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC),
			RestoredFrom: 1, Restore: "PackageFields",
			PackageFields: []string{`Deployment/podinfo-podinfo .spec.template.spec.containers[name="podinfo"].resources`},
		},
		{
			Revision: 1, Module: ModuleRef{Path: module, Version: "v0.1.10"},
			AppliedAt: time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC),
			HealthyAt: time.Date(2026, 10, 19, 9, 0, 31, 0, time.UTC),
			Restore:   "Exact",
		},
	}
	for i := range got {
		got[i].AppliedAt = got[i].AppliedAt.UTC()
		if !got[i].HealthyAt.IsZero() {
			got[i].HealthyAt = got[i].HealthyAt.UTC()
		}
		if len(got[i].PackageFields) == 0 {
			got[i].PackageFields = nil
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("revisions = %+v, want %+v", got, want)
	}
	wantNoSetting(t, "revisions", got)
}

// TestVersionsComeNewestFirst: the order is that of the numbers, whatever the
// order in the cluster, and an entry without a number is left out.
func TestVersionsComeNewestFirst(t *testing.T) {
	// Requirement: An instance carries its earlier versions without their settings.
	// Fails when: the order of the cluster is kept, or an entry without a usable number is carried or hides the others.
	entry := func(number any) map[string]any {
		e := map[string]any{"restore": "Exact", "module": map[string]any{"path": "m", "version": "v1.0.0"}}
		if number != nil {
			e["revision"] = number
		}
		return e
	}
	for _, tc := range []struct {
		name      string
		revisions any
		want      []int64
	}{
		{"oldest first in the cluster", []any{entry(int64(1)), entry(int64(2)), entry(int64(3))}, []int64{3, 2, 1}},
		{"newest first in the cluster", []any{entry(int64(3)), entry(int64(2)), entry(int64(1))}, []int64{3, 2, 1}},
		{"no order", []any{entry(int64(9)), entry(int64(11)), entry(int64(10))}, []int64{11, 10, 9}},
		{"no number", []any{entry(int64(4)), entry(nil), entry(int64(5))}, []int64{5, 4}},
		{"a number that is a word", []any{entry("6"), entry(int64(5))}, []int64{5}},
		{"only a number", []any{map[string]any{"revision": int64(7)}}, []int64{7}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []int64
			for _, r := range versionsOf(t, tc.revisions) {
				got = append(got, r.Revision)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("numbers = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestNoVersionsWithoutARecord: a controller that records none gives none, and
// neither does a list whose form the portal does not know.
func TestNoVersionsWithoutARecord(t *testing.T) {
	// Scenario: A controller that records none
	// Fails when: a version is made up, for example from the history or from what runs today.
	for name, revisions := range map[string]any{
		"none": nil, "an empty list": []any{}, "text": "1", "an entry without a number": []any{map[string]any{"restore": "Exact"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := versionsOf(t, revisions); len(got) != 0 {
				t.Errorf("revisions = %+v, want none", got)
			}
		})
	}
}

// TestSuspendedIsWhatTheObjectSays: the list and the detail say that an app is
// suspended only when its own spec says so.
func TestSuspendedIsWhatTheObjectSays(t *testing.T) {
	// Design: suspended is spec.suspend as written.
	// Fails when: a suspended app does not say so in the list or the detail, or one says so that has no such setting.
	for _, tc := range []struct {
		name   string
		change func(*testing.T, *unstructured.Unstructured)
		want   bool
	}{
		{"true", func(t *testing.T, u *unstructured.Unstructured) { setField(t, u, true, "spec", "suspend") }, true},
		{"false", func(t *testing.T, u *unstructured.Unstructured) { setField(t, u, false, "spec", "suspend") }, false},
		{"absent", func(t *testing.T, u *unstructured.Unstructured) { setField(t, u, nil, "spec", "suspend") }, false},
		{"only the condition says so", func(t *testing.T, u *unstructured.Unstructured) {
			setField(t, u, []any{map[string]any{"type": "Ready", "status": "False", "reason": "Suspended"}}, "status", "conditions")
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs := loadF1(t)
			tc.change(t, find(t, objs, "ModuleInstance", "podinfo"))
			tc.change(t, find(t, objs, "ModulePackage", "podinfo"))
			e := newEnv(t, objs, allowAll, allowAll)
			ctx := t.Context()

			instances, err := e.m.ListInstances(ctx, alice, e.grant(t, "list", moduleInstances, "", ""), "default")
			if err != nil {
				t.Fatal(err)
			}
			packages, err := e.m.ListPackages(ctx, alice, e.grant(t, "list", modulePackages, "", ""), "pkg")
			if err != nil {
				t.Fatal(err)
			}
			pd, err := e.m.Package(ctx, alice, e.grant(t, "get", modulePackages, "pkg", "podinfo"), "pkg", "podinfo")
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]bool{"instance": e.instance(t, "default", "podinfo").Suspended, "package": pd.Suspended}
			for i := range instances {
				if instances[i].Ref.Name == "podinfo" {
					got["instance in the list"] = instances[i].Suspended
				}
			}
			for i := range packages {
				if packages[i].Ref.Name == "podinfo" {
					got["package in the list"] = packages[i].Suspended
				}
			}
			if len(got) != 4 {
				t.Fatalf("the lists lack podinfo: %v", got)
			}
			for where, suspended := range got {
				if suspended != tc.want {
					t.Errorf("%s: suspended = %v, want %v", where, suspended, tc.want)
				}
			}
		})
	}
}
