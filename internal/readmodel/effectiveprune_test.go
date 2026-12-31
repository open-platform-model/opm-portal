package readmodel

import (
	"fmt"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const pruneMessage = `The value "ture" of the annotation opmodel.dev/prune on the namespace is not allowed: set "true" or "false". Until then nothing is deleted`

// pruneView is what a view carries about prune.
type pruneView struct {
	prune    *bool
	decision *EffectivePrune
}

// pruneViews returns what the list and the detail of F1's package pkg/podinfo
// or instance default/podinfo carry about prune, after change.
func pruneViews(t *testing.T, kind string, change func(*unstructured.Unstructured)) map[string]pruneView {
	t.Helper()
	objs := loadF1(t)
	change(find(t, objs, kind, "podinfo"))
	e := newEnv(t, objs, allowAll, allowAll)
	if kind == "ModulePackage" {
		list, err := e.m.ListPackages(t.Context(), alice, e.grant(t, "list", modulePackages, "", ""), "pkg")
		if err != nil || len(list) != 1 {
			t.Fatalf("ListPackages = %+v, %v; want one package", list, err)
		}
		d, err := e.m.Package(t.Context(), alice, e.grant(t, "get", modulePackages, "pkg", "podinfo"), "pkg", "podinfo")
		if err != nil {
			t.Fatal(err)
		}
		return map[string]pruneView{"list": {list[0].Prune, list[0].EffectivePrune}, "detail": {d.Prune, d.EffectivePrune}}
	}
	list, err := e.m.ListInstances(t.Context(), alice, e.grant(t, "list", moduleInstances, "", ""), "default")
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.m.Instance(t.Context(), alice, e.grant(t, "get", moduleInstances, "default", "podinfo"), "default", "podinfo")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]pruneView{"detail": {d.Prune, d.EffectivePrune}}
	for i := range list {
		if list[i].Ref.Name == "podinfo" {
			out["list"] = pruneView{list[i].Prune, list[i].EffectivePrune}
		}
	}
	if len(out) != 2 {
		t.Fatal("ListInstances lacks default/podinfo")
	}
	return out
}

// setField sets a field of u, or removes it when value is nil.
func setField(t *testing.T, u *unstructured.Unstructured, value any, path ...string) {
	t.Helper()
	unstructured.RemoveNestedField(u.Object, path...)
	if value == nil {
		return
	}
	if err := unstructured.SetNestedField(u.Object, value, path...); err != nil {
		t.Fatal(err)
	}
}

// TestViewsCarryTheReportedPruneDecision: a package view and an instance view
// carry status.prune as the controller wrote it, in the list and in the
// detail, beside spec.prune as written. A missing or malformed report is no
// decision, never one derived from spec.prune.
func TestViewsCarryTheReportedPruneDecision(t *testing.T) {
	for _, tc := range []struct {
		name   string
		report any // status.prune; nil when the controller writes none
		want   *EffectivePrune
	}{
		{"the namespace overrules the object", map[string]any{"value": false, "from": "Namespace"}, &EffectivePrune{Value: false, From: "Namespace"}},
		{"the object decided", map[string]any{"value": true, "from": "Spec"}, &EffectivePrune{Value: true, From: "Spec"}},
		{"the default", map[string]any{"value": false, "from": "Default"}, &EffectivePrune{Value: false, From: "Default"}},
		{"an unknown source is kept as written", map[string]any{"value": true, "from": "Cluster"}, &EffectivePrune{Value: true, From: "Cluster"}},
		{"a value that is not allowed", map[string]any{"value": false, "from": "Namespace", "message": pruneMessage}, &EffectivePrune{Value: false, From: "Namespace", Message: pruneMessage}},
		{"an older controller", nil, nil},
		{"an empty report", map[string]any{}, nil},
		{"no value", map[string]any{"from": "Namespace"}, nil},
		{"no from", map[string]any{"value": true}, nil},
		{"a message without a decision", map[string]any{"message": pruneMessage}, nil},
		{"an empty from", map[string]any{"value": true, "from": ""}, nil},
		{"a value that is a word", map[string]any{"value": "true", "from": "Spec"}, nil},
		{"a from that is a number", map[string]any{"value": true, "from": int64(1)}, nil},
		{"a report that is no object", "true", nil},
	} {
		for _, kind := range []string{"ModulePackage", "ModuleInstance"} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				views := pruneViews(t, kind, func(u *unstructured.Unstructured) { setField(t, u, tc.report, "status", "prune") })
				for where, v := range views {
					if got, want := decisionWords(v.decision), decisionWords(tc.want); got != want {
						t.Errorf("%s: decision = %s, want %s", where, got, want)
					}
					if got := settingWords(v.prune); got != "true" {
						t.Errorf("%s: prune = %s, want true as the object sets it", where, got)
					}
				}
			})
		}
	}
}

// TestInstancePruneIsSpecPruneAsWritten: an instance view carries spec.prune
// as the instance sets it, and none when it does not, whatever the controller
// decided.
func TestInstancePruneIsSpecPruneAsWritten(t *testing.T) {
	for name, tc := range map[string]struct {
		spec, report any
		want         string
	}{
		"on":                          {true, nil, "true"},
		"off":                         {false, nil, "false"},
		"not set":                     {nil, nil, "none"},
		"not set, the decision is on": {nil, map[string]any{"value": true, "from": "Namespace"}, "none"},
		"off, the decision is on":     {false, map[string]any{"value": true, "from": "Spec"}, "false"},
	} {
		t.Run(name, func(t *testing.T) {
			views := pruneViews(t, "ModuleInstance", func(u *unstructured.Unstructured) {
				setField(t, u, tc.spec, "spec", "prune")
				setField(t, u, tc.report, "status", "prune")
			})
			for where, v := range views {
				if got := settingWords(v.prune); got != tc.want {
					t.Errorf("%s: prune = %s, want %s", where, got, tc.want)
				}
			}
		})
	}
}

// TestInstanceOwnerAndThePruneDecision: a status.prune left over on an
// instance the CLI owns is no decision, because the controller does not delete
// its objects. Under every other owner the report counts.
func TestInstanceOwnerAndThePruneDecision(t *testing.T) {
	reported := &EffectivePrune{Value: true, From: "Spec"}
	for name, tc := range map[string]struct {
		owner any
		want  *EffectivePrune
	}{
		"cli":              {"cli", nil},
		"controller":       {"controller", reported},
		"absent":           {nil, reported},
		"an unknown owner": {"operator", reported},
	} {
		t.Run(name, func(t *testing.T) {
			views := pruneViews(t, "ModuleInstance", func(u *unstructured.Unstructured) {
				setField(t, u, tc.owner, "spec", "owner")
				setField(t, u, map[string]any{"value": true, "from": "Spec"}, "status", "prune")
			})
			for where, v := range views {
				if got, want := decisionWords(v.decision), decisionWords(tc.want); got != want {
					t.Errorf("%s: decision = %s, want %s", where, got, want)
				}
				if got := settingWords(v.prune); got != "true" {
					t.Errorf("%s: prune = %s, want true as the instance sets it", where, got)
				}
			}
		})
	}
}

func decisionWords(p *EffectivePrune) string {
	if p == nil {
		return "none"
	}
	return fmt.Sprintf("%t from %q, message %q", p.Value, p.From, p.Message)
}

func settingWords(p *bool) string {
	if p == nil {
		return "none"
	}
	return fmt.Sprint(*p)
}
