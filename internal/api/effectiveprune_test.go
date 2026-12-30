package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
	"github.com/open-platform-model/opm-portal/internal/stream"
)

const pruneMessage = "the annotation has a value that is not allowed"

// overruledObjects is the F1 capture with a namespace that overrules
// pkg/podinfo, which sets spec.prune true.
func overruledObjects(t *testing.T) []*unstructured.Unstructured {
	t.Helper()
	objs := loadF1(t)
	overrule(t, readmodeltest.Find(t, objs, "ModulePackage", "podinfo"))
	return objs
}

func overrule(t *testing.T, pkg *unstructured.Unstructured) {
	t.Helper()
	report := map[string]any{"value": false, "from": "Namespace", "message": pruneMessage}
	if err := unstructured.SetNestedMap(pkg.Object, report, "status", "prune"); err != nil {
		t.Fatal(err)
	}
}

// packageFields returns the JSON fields of pkg/podinfo, from its document
// and from its list item.
func packageFields(t *testing.T, e *env) map[string]map[string]json.RawMessage {
	t.Helper()
	doc := decode[map[string]json.RawMessage](t, e.get(t, base+"/packages/pkg/podinfo"))
	list := decode[struct {
		Items []map[string]json.RawMessage `json:"items"`
	}](t, e.get(t, base+"/packages"))
	if len(list.Items) != 1 {
		t.Fatalf("%d packages listed, want 1", len(list.Items))
	}
	return map[string]map[string]json.RawMessage{"document": doc, "list item": list.Items[0]}
}

// TestPackagesServeTheEffectivePrune: a package serves the decision the
// controller reports beside its own spec.prune, in its document and in the
// list, in both modes, and no more of the report than value and from.
func TestPackagesServeTheEffectivePrune(t *testing.T) {
	for name, opts := range map[string][]func(*Config){"local": nil, "in-cluster": {inCluster}} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, overruledObjects(t), readmodeltest.AllowAll, opts...)
			for where, fields := range packageFields(t, e) {
				if got := string(fields["prune"]); got != "true" {
					t.Errorf("%s: prune = %s, want true as the package sets it", where, got)
				}
				raw, ok := fields["effectivePrune"]
				if !ok {
					t.Errorf("%s: no effectivePrune", where)
					continue
				}
				var got map[string]any
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if len(got) != 2 || got["value"] != false || got["from"] != "Namespace" {
					t.Errorf("%s: effectivePrune = %s, want value false and from Namespace only", where, raw)
				}
			}
		})
	}
}

// TestPackagesServeNoEffectivePruneWithoutAReport: the controller of the F1
// capture reports no decision, so the field is absent and never derived.
func TestPackagesServeNoEffectivePruneWithoutAReport(t *testing.T) {
	for where, fields := range packageFields(t, newEnv(t, loadF1(t), readmodeltest.AllowAll)) {
		if raw, ok := fields["effectivePrune"]; ok {
			t.Errorf("%s: effectivePrune = %s, want no such field", where, raw)
		}
		if got := string(fields["prune"]); got != "true" {
			t.Errorf("%s: prune = %s, want true", where, got)
		}
	}
}

// TestForbiddenPackageNamesNoPruneDecision: a caller who may not read the
// package gets the same 403 with a decision as without one.
func TestForbiddenPackageNamesNoPruneDecision(t *testing.T) {
	const path = base + "/packages/pkg/podinfo"
	plain := newEnv(t, loadF1(t), denyAll).get(t, path)
	got := newEnv(t, overruledObjects(t), denyAll).get(t, path)
	if got.status != http.StatusForbidden || !bytes.Equal(got.body, plain.body) {
		t.Errorf("GET = %d %s, want the forbidden problem %s", got.status, got.body, plain.body)
	}
}

// TestPackageTopicFollowsThePruneDecision: an update that changes only
// status.prune reaches the package topic as an upsert that carries it.
func TestPackageTopicFollowsThePruneDecision(t *testing.T) {
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll, fastStream)
	c, res := openStream(t, newHTTPServer(t, e), "package:pkg/podinfo")
	if c == nil {
		t.Fatalf("stream refused: %d %s", res.status, res.body)
	}
	c.next(t, func(ev sse, _ message) bool { return ev.event == stream.EventSnapshot })
	updateObject(t, e, packagesGVR, "pkg", "podinfo", func(u *unstructured.Unstructured) { overrule(t, u) })
	m := c.next(t, func(ev sse, m message) bool {
		return ev.event == stream.EventUpsert && m.Topic == "package:pkg/podinfo"
	})
	var after v1.Package
	if err := json.Unmarshal(m.Item, &after); err != nil {
		t.Fatal(err)
	}
	if p := after.EffectivePrune; p == nil || p.Value || p.From != "Namespace" {
		t.Errorf("the upsert's effectivePrune = %+v, want false from Namespace", p)
	}
}
