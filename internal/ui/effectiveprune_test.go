package ui

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// prunes is what stands beside "Prunes" in the "About" of an app, and whether
// there is such a line.
func prunes(o overview) (value string, found bool) {
	value, found = factsIn(o.about)["prunes"]
	return value, found
}

func prunesLine(t *testing.T, o overview) string {
	t.Helper()
	value, found := prunes(o)
	if !found {
		t.Fatalf("About does not say whether the app prunes: %v", factsIn(o.about))
	}
	return value
}

// pruned is a package or an instance of F1 with the fields that its prune line
// depends on; nil leaves a field out.
type pruned struct {
	kind         string // ModulePackage or ModuleInstance
	owner        any    // spec.owner
	spec, report any    // spec.prune and status.prune
}

// page returns the page of the object, over a read API in local or in
// in-cluster mode.
func (p pruned) page(t *testing.T, inCluster bool) overview {
	t.Helper()
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() != p.kind || o.GetName() != "podinfo" {
			continue
		}
		for _, f := range []struct {
			value any
			path  []string
		}{{p.owner, []string{"spec", "owner"}}, {p.spec, []string{"spec", "prune"}}, {p.report, []string{"status", "prune"}}} {
			unstructured.RemoveNestedField(o.Object, f.path...)
			if f.value == nil {
				continue
			}
			if err := unstructured.SetNestedField(o.Object, f.value, f.path...); err != nil {
				t.Fatal(err)
			}
		}
	}
	s := newSite(t, objs, apitest.AllowAll)
	if inCluster {
		s = newInClusterSite(t, objs, apitest.AllowAll)
	}
	path := packagePage
	if p.kind == "ModuleInstance" {
		path = podinfoPage
	}
	return overviewAt(t, s, path)
}

func packagePruned(t *testing.T, spec, report any) overview {
	t.Helper()
	return pruned{kind: "ModulePackage", spec: spec, report: report}.page(t, false)
}

func instancePruned(t *testing.T, spec, report any) overview {
	t.Helper()
	return pruned{kind: "ModuleInstance", spec: spec, report: report}.page(t, false)
}

func decision(value bool, from string) map[string]any {
	return map[string]any{"value": value, "from": from}
}

// TestPruneLine: the prune line of a package reads the value that counts and
// what decided it, and what the package says when that is the other value.
// Without a report it reads spec.prune alone.
func TestPruneLine(t *testing.T) {
	for _, tc := range []struct {
		name         string
		spec, report any
		want         string
	}{
		{"the namespace decided", nil, decision(true, "Namespace"), "yes decided by the namespace pkg"},
		{"the namespace says the same as the package", false, decision(false, "Namespace"), "no decided by the namespace pkg"},
		{"the namespace overrules the package", true, decision(false, "Namespace"), "no decided by the namespace pkg, this package says yes"},
		{"nobody said anything", nil, decision(false, "Default"), "no the default of the controller"},
		{"nobody said anything, the default is on", nil, decision(true, "Default"), "yes the default of the controller"},
		{"the default, before the controller saw the package's word", true, decision(false, "Default"), "no the default of the controller, this package now says yes"},
		{"a yes of the namespace, before the controller saw the package's no", false, decision(true, "Namespace"), "yes decided by the namespace pkg, this package now says no"},
		{"the package decided on", true, decision(true, "Spec"), "yes decided by this package"},
		{"the package decided off", false, decision(false, "Spec"), "no decided by this package"},
		{"the package changed to off", false, decision(true, "Spec"), "yes decided by this package, which now says no"},
		{"the package changed to on", true, decision(false, "Spec"), "no decided by this package, which now says yes"},
		{"the package no longer sets it", nil, decision(true, "Spec"), "yes decided by this package, which no longer sets it"},
		{"an unknown source", nil, decision(true, "Cluster"), "yes decided by Cluster (not known)"},
		{"an unknown source against the package", true, decision(false, "Cluster"), "no decided by Cluster (not known), this package says yes"},
		{"an older controller, on", true, nil, "yes"},
		{"an older controller, off", false, nil, "no"},
		{"an older controller, not set", nil, nil, "not recorded"},
		{"half a report", true, map[string]any{"value": false}, "yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := prunesLine(t, packagePruned(t, tc.spec, tc.report)); got != tc.want {
				t.Errorf("the prune line reads %q, want %q", got, tc.want)
			}
		})
	}
}

// TestPruneLineEscapesAnUnknownSource: the word is cluster text, shown as
// written and never as markup.
func TestPruneLineEscapesAnUnknownSource(t *testing.T) {
	o := packagePruned(t, nil, decision(true, hostile))
	if strings.Contains(o.body, hostile) {
		t.Errorf("the page renders the source as markup:\n%s", o.body)
	}
	if got, want := prunesLine(t, o), "yes decided by "+hostile+" (not known)"; got != want {
		t.Errorf("the prune line reads %q, want %q", got, want)
	}
}

// TestPruneLineOfAnInstance: the prune line of an instance reads as that of a
// package, and calls it "this instance".
func TestPruneLineOfAnInstance(t *testing.T) {
	for _, tc := range []struct {
		name         string
		spec, report any
		want         string
	}{
		{"the instance decided on", true, decision(true, "Spec"), "yes decided by this instance"},
		{"the instance decided off", false, decision(false, "Spec"), "no decided by this instance"},
		{"the namespace decided", nil, decision(true, "Namespace"), "yes decided by the namespace default"},
		{"the namespace overrules the instance", true, decision(false, "Namespace"), "no decided by the namespace default, this instance says yes"},
		{"nobody said anything", nil, decision(false, "Default"), "no the default of the controller"},
		{"the default, before the controller saw the instance's word", true, decision(false, "Default"), "no the default of the controller, this instance now says yes"},
		{"a yes of the namespace, before the controller saw the instance's no", false, decision(true, "Namespace"), "yes decided by the namespace default, this instance now says no"},
		{"the instance changed to off", false, decision(true, "Spec"), "yes decided by this instance, which now says no"},
		{"the instance no longer sets it", nil, decision(true, "Spec"), "yes decided by this instance, which no longer sets it"},
		{"an unknown source", nil, decision(true, "Cluster"), "yes decided by Cluster (not known)"},
		{"an unknown source against the instance", true, decision(false, "Cluster"), "no decided by Cluster (not known), this instance says yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := prunesLine(t, instancePruned(t, tc.spec, tc.report)); got != tc.want {
				t.Errorf("the prune line reads %q, want %q", got, tc.want)
			}
		})
	}
}

// TestInstanceWithoutADecisionHasNoPruneLine: neither the instance of an older
// controller nor one that the CLI owns has a prune line, whatever it sets and
// whatever report is left over in its status.
func TestInstanceWithoutADecisionHasNoPruneLine(t *testing.T) {
	for name, p := range map[string]pruned{
		"an older controller":               {spec: true},
		"an older controller, off":          {spec: false},
		"an older controller, not set":      {},
		"half a report":                     {spec: true, report: map[string]any{"value": false}},
		"the CLI":                           {owner: "cli", spec: true},
		"the CLI, with a report left over":  {owner: "cli", spec: true, report: decision(true, "Spec")},
		"the CLI, with a message left over": {owner: "cli", report: withMessage(decision(false, "Namespace"), typoMessage)},
	} {
		t.Run(name, func(t *testing.T) {
			p.kind = "ModuleInstance"
			o := p.page(t, false)
			if value, found := prunes(o); found {
				t.Errorf("About says that it prunes: %q", value)
			}
			if got := strings.ToLower(wordsOf(o.about)); strings.Contains(got, "prune") || strings.Contains(wordsOf(o.main), typoMessage) {
				t.Errorf("the page speaks of prune: %s", got)
			}
		})
	}
}

// typoMessage is the controller's sentence about a value that is not allowed.
const typoMessage = `The value "ture" of the annotation opmodel.dev/prune on the namespace is not allowed: set "true" or "false". Until then nothing is deleted`

func withMessage(report map[string]any, message string) map[string]any {
	report["message"] = message
	return report
}

// TestPruneMessageStandsBelowTheLine: both pages show the controller's
// sentence as written, in an element of its own after the line, also when
// the object itself decided. In-cluster the line is there without it.
func TestPruneMessageStandsBelowTheLine(t *testing.T) {
	for _, tc := range []struct {
		name, kind, message string
		spec                any
		report              map[string]any
		line                string
	}{
		{"a package", "ModulePackage", typoMessage, nil, decision(false, "Namespace"), "no decided by the namespace pkg"},
		{"an instance", "ModuleInstance", typoMessage, nil, decision(false, "Namespace"), "no decided by the namespace default"},
		{"a package that says on", "ModulePackage", typoMessage, true, decision(false, "Namespace"), "no decided by the namespace pkg, this package says yes"},
		{"an instance that decided itself", "ModuleInstance", typoMessage, false, decision(false, "Spec"), "no decided by this instance"},
		{"markup in the message of a package", "ModulePackage", "The value " + hostile + " is not allowed", nil, decision(false, "Namespace"), "no decided by the namespace pkg"},
		{"markup in the message of an instance", "ModuleInstance", "The value " + hostile + " is not allowed", nil, decision(false, "Namespace"), "no decided by the namespace default"},
	} {
		p := pruned{kind: tc.kind, spec: tc.spec, report: withMessage(tc.report, tc.message)}
		t.Run(tc.name, func(t *testing.T) {
			o := p.page(t, false)
			if strings.Contains(o.body, hostile) {
				t.Fatalf("the page renders the message as markup:\n%s", o.body)
			}
			if got, want := prunesLine(t, o), tc.line+" "+tc.message; got != want {
				t.Fatalf("beside Prunes stands %q, want %q", got, want)
			}
			lines := descendants(o.about, func(n *html.Node) bool { return n.Data == "small" && wordsOf(n) == tc.message })
			if len(lines) != 1 {
				t.Errorf("the message stands in %d elements of its own, want one", len(lines))
			}
		})
		t.Run(tc.name+", in-cluster", func(t *testing.T) {
			if got := prunesLine(t, p.page(t, true)); got != tc.line {
				t.Errorf("in-cluster beside Prunes stands %q, want %q", got, tc.line)
			}
		})
	}
}
