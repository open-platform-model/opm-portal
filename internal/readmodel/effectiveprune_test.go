package readmodel

import (
	"fmt"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestPackageCarriesTheReportedPruneDecision: a package view carries
// status.prune as the controller wrote it, in the list and in the detail,
// beside spec.prune as written. A missing or malformed report is no
// decision, never one derived from spec.prune.
func TestPackageCarriesTheReportedPruneDecision(t *testing.T) {
	for _, tc := range []struct {
		name   string
		report any // status.prune; nil when the controller writes none
		want   *EffectivePrune
	}{
		{"the namespace overrules the package", map[string]any{"value": false, "from": "Namespace"}, &EffectivePrune{Value: false, From: "Namespace"}},
		{"the package decided", map[string]any{"value": true, "from": "Spec"}, &EffectivePrune{Value: true, From: "Spec"}},
		{"the default", map[string]any{"value": false, "from": "Default"}, &EffectivePrune{Value: false, From: "Default"}},
		{"an unknown source is kept as written", map[string]any{"value": true, "from": "Cluster"}, &EffectivePrune{Value: true, From: "Cluster"}},
		{"a message beside the decision", map[string]any{"value": false, "from": "Namespace", "message": "not allowed"}, &EffectivePrune{Value: false, From: "Namespace"}},
		{"an older controller", nil, nil},
		{"an empty report", map[string]any{}, nil},
		{"no value", map[string]any{"from": "Namespace"}, nil},
		{"no from", map[string]any{"value": true}, nil},
		{"an empty from", map[string]any{"value": true, "from": ""}, nil},
		{"a value that is a word", map[string]any{"value": "true", "from": "Spec"}, nil},
		{"a from that is a number", map[string]any{"value": true, "from": int64(1)}, nil},
		{"a report that is no object", "true", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs := loadF1(t)
			if tc.report != nil {
				pkg := find(t, objs, "ModulePackage", "podinfo")
				if err := unstructured.SetNestedField(pkg.Object, tc.report, "status", "prune"); err != nil {
					t.Fatal(err)
				}
			}
			e := newEnv(t, objs, allowAll, allowAll)
			list, err := e.m.ListPackages(t.Context(), alice, e.grant(t, "list", modulePackages, "", ""), "pkg")
			if err != nil || len(list) != 1 {
				t.Fatalf("ListPackages = %+v, %v; want one package", list, err)
			}
			detail, err := e.m.Package(t.Context(), alice, e.grant(t, "get", modulePackages, "pkg", "podinfo"), "pkg", "podinfo")
			if err != nil {
				t.Fatal(err)
			}
			for where, it := range map[string]PackageItem{"list": list[0], "detail": detail.PackageItem} {
				if got, want := decisionWords(it.EffectivePrune), decisionWords(tc.want); got != want {
					t.Errorf("%s: decision = %s, want %s", where, got, want)
				}
				if it.Prune == nil || !*it.Prune {
					t.Errorf("%s: prune = %v, want true as the package sets it", where, it.Prune)
				}
			}
		})
	}
}

func decisionWords(p *EffectivePrune) string {
	if p == nil {
		return "none"
	}
	return fmt.Sprintf("%t from %q", p.Value, p.From)
}
