package ui

import (
	"html"
	"regexp"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

var (
	factName = regexp.MustCompile(`(?s)<dt[^>]*>(.*?)</dt>`)
	factEnd  = regexp.MustCompile(`<dt[ >]|</dl>`)
	anyTag   = regexp.MustCompile(`<[^>]*>`)
	pruneDT  = regexp.MustCompile(`^(?:<[^>]*>)*Prune\b`)
)

// findPruneRow returns the markup of the name of the prune line of an identity
// card and of all that stands under that name, and whether there is one.
func findPruneRow(head string) (name, value string, found bool) {
	for _, m := range factName.FindAllStringSubmatchIndex(head, -1) {
		if name = head[m[2]:m[3]]; !pruneDT.MatchString(name) {
			continue
		}
		value = head[m[1]:]
		if end := factEnd.FindStringIndex(value); end != nil {
			value = value[:end[0]]
		}
		return name, value, true
	}
	return "", "", false
}

func pruneRow(t *testing.T, head string) (name, value string) {
	t.Helper()
	name, value, found := findPruneRow(head)
	if !found {
		t.Fatalf("the identity card has no prune line: %s", visible(head))
	}
	return name, value
}

// pruneLine returns what a reader sees under Prune, without markup: the line,
// and the controller's message when there is one.
func pruneLine(t *testing.T, head string) string {
	t.Helper()
	_, value := pruneRow(t, head)
	return visible(value)
}

func visible(markup string) string {
	return strings.Join(strings.Fields(html.UnescapeString(anyTag.ReplaceAllString(markup, " "))), " ")
}

// pruned is a package or an instance of F1 with the fields that its prune line
// depends on; nil leaves a field out.
type pruned struct {
	kind         string // ModulePackage or ModuleInstance
	owner        any    // spec.owner
	spec, report any    // spec.prune and status.prune
}

// head returns the identity card of the object, over a read API in local or
// in in-cluster mode.
func (p pruned) head(t *testing.T, inCluster bool) string {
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
	path := "/packages/pkg/podinfo"
	if p.kind == "ModuleInstance" {
		path = "/instances/default/podinfo"
	}
	head := between(mainOf(s.get(t, path).body), `id="owner-head"`, "</section>")
	if !strings.Contains(head, "<h1>podinfo</h1>") {
		t.Fatalf("GET %s shows no identity card of podinfo:\n%s", path, head)
	}
	return head
}

func packageHead(t *testing.T, spec, report any) string {
	t.Helper()
	return pruned{kind: "ModulePackage", spec: spec, report: report}.head(t, false)
}

func instanceHead(t *testing.T, spec, report any) string {
	t.Helper()
	return pruned{kind: "ModuleInstance", spec: spec, report: report}.head(t, false)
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
		{"the namespace decided", nil, decision(true, "Namespace"), "on · decided by the namespace pkg"},
		{"the namespace says the same as the package", false, decision(false, "Namespace"), "off · decided by the namespace pkg"},
		{"the namespace overrules the package", true, decision(false, "Namespace"), "off · decided by the namespace pkg, this package says on"},
		{"nobody said anything", nil, decision(false, "Default"), "off · the default of the controller"},
		{"nobody said anything, the default is on", nil, decision(true, "Default"), "on · the default of the controller"},
		{"the default, before the controller saw the package's word", true, decision(false, "Default"), "off · the default of the controller, this package now says on"},
		{"a yes of the namespace, before the controller saw the package's no", false, decision(true, "Namespace"), "on · decided by the namespace pkg, this package now says off"},
		{"the package decided on", true, decision(true, "Spec"), "on · decided by this package"},
		{"the package decided off", false, decision(false, "Spec"), "off · decided by this package"},
		{"the package changed to off", false, decision(true, "Spec"), "on · decided by this package, which now says off"},
		{"the package changed to on", true, decision(false, "Spec"), "off · decided by this package, which now says on"},
		{"the package no longer sets it", nil, decision(true, "Spec"), "on · decided by this package, which no longer sets it"},
		{"an unknown source", nil, decision(true, "Cluster"), "on · decided by Cluster (unknown)"},
		{"an unknown source against the package", true, decision(false, "Cluster"), "off · decided by Cluster (unknown), this package says on"},
		{"an older controller, on", true, nil, "on"},
		{"an older controller, off", false, nil, "off"},
		{"an older controller, not set", nil, nil, "not set"},
		{"half a report", true, map[string]any{"value": false}, "on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pruneLine(t, packageHead(t, tc.spec, tc.report)); got != tc.want {
				t.Errorf("the prune line reads %q, want %q", got, tc.want)
			}
		})
	}
}

// TestPruneLineEscapesAnUnknownSource: the word is cluster text, shown as
// written and never as markup.
func TestPruneLineEscapesAnUnknownSource(t *testing.T) {
	head := packageHead(t, nil, decision(true, hostile))
	if strings.Contains(head, hostile) {
		t.Errorf("the identity card renders the source as markup:\n%s", head)
	}
	if got, want := pruneLine(t, head), "on · decided by "+hostile+" (unknown)"; got != want {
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
		{"the instance decided on", true, decision(true, "Spec"), "on · decided by this instance"},
		{"the instance decided off", false, decision(false, "Spec"), "off · decided by this instance"},
		{"the namespace decided", nil, decision(true, "Namespace"), "on · decided by the namespace default"},
		{"the namespace overrules the instance", true, decision(false, "Namespace"), "off · decided by the namespace default, this instance says on"},
		{"nobody said anything", nil, decision(false, "Default"), "off · the default of the controller"},
		{"the default, before the controller saw the instance's word", true, decision(false, "Default"), "off · the default of the controller, this instance now says on"},
		{"a yes of the namespace, before the controller saw the instance's no", false, decision(true, "Namespace"), "on · decided by the namespace default, this instance now says off"},
		{"the instance changed to off", false, decision(true, "Spec"), "on · decided by this instance, which now says off"},
		{"the instance no longer sets it", nil, decision(true, "Spec"), "on · decided by this instance, which no longer sets it"},
		{"an unknown source", nil, decision(true, "Cluster"), "on · decided by Cluster (unknown)"},
		{"an unknown source against the instance", true, decision(false, "Cluster"), "off · decided by Cluster (unknown), this instance says on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pruneLine(t, instanceHead(t, tc.spec, tc.report)); got != tc.want {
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
			head := p.head(t, false)
			if _, value, found := findPruneRow(head); found {
				t.Errorf("the identity card has a prune line: %q", visible(value))
			}
			if strings.Contains(head, "Prune") || strings.Contains(visible(head), typoMessage) {
				t.Errorf("the identity card speaks of prune:\n%s", head)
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

// ownLine matches an element that starts a line of its own.
var ownLine = regexp.MustCompile(`<(?:p|div|dd|br)[ />]`)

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
		{"a package", "ModulePackage", typoMessage, nil, decision(false, "Namespace"), "off · decided by the namespace pkg"},
		{"an instance", "ModuleInstance", typoMessage, nil, decision(false, "Namespace"), "off · decided by the namespace default"},
		{"a package that says on", "ModulePackage", typoMessage, true, decision(false, "Namespace"), "off · decided by the namespace pkg, this package says on"},
		{"an instance that decided itself", "ModuleInstance", typoMessage, false, decision(false, "Spec"), "off · decided by this instance"},
		{"markup in the message of a package", "ModulePackage", "The value " + hostile + " is not allowed", nil, decision(false, "Namespace"), "off · decided by the namespace pkg"},
		{"markup in the message of an instance", "ModuleInstance", "The value " + hostile + " is not allowed", nil, decision(false, "Namespace"), "off · decided by the namespace default"},
	} {
		p := pruned{kind: tc.kind, spec: tc.spec, report: withMessage(tc.report, tc.message)}
		t.Run(tc.name, func(t *testing.T) {
			head := p.head(t, false)
			if strings.Contains(head, hostile) {
				t.Fatalf("the identity card renders the message as markup:\n%s", head)
			}
			_, value := pruneRow(t, head)
			if got, want := visible(value), tc.line+" "+tc.message; got != want {
				t.Fatalf("under Prune stands %q, want %q", got, want)
			}
			before, _, _ := strings.Cut(value, "The value ")
			afterLine := before[strings.LastIndex(before, "decided by"):]
			if !ownLine.MatchString(afterLine) {
				t.Errorf("the message does not start a line of its own: %s", value)
			}
		})
		t.Run(tc.name+", in-cluster", func(t *testing.T) {
			if got := pruneLine(t, p.head(t, true)); got != tc.line {
				t.Errorf("in-cluster under Prune stands %q, want %q", got, tc.line)
			}
		})
	}
}

// TestPruneIsExplained: "Prune" on the card of a package, and of an instance
// with a decision, is a button, so pointer and keyboard reach it, and the
// text it names as its description says what prune deletes and what stays. An
// object with the keep annotation is named only beside a decision: a controller
// that reports none can be one that deletes such an object.
func TestPruneIsExplained(t *testing.T) {
	for name, tc := range map[string]struct {
		p    pruned
		noun string
	}{
		"package, reported":         {pruned{kind: "ModulePackage", spec: true, report: decision(true, "Spec")}, "package"},
		"package, older controller": {pruned{kind: "ModulePackage", spec: true}, "package"},
		"instance, reported":        {pruned{kind: "ModuleInstance", spec: true, report: decision(true, "Spec")}, "instance"},
	} {
		t.Run(name, func(t *testing.T) {
			markup, _ := pruneRow(t, tc.p.head(t, false))
			m := regexp.MustCompile(`<button type="button"[^>]* aria-describedby="([^"]+)"[^>]*>Prune</button>`).FindStringSubmatch(markup)
			if m == nil {
				t.Fatalf("Prune is not a button with a description: %s", markup)
			}
			box := html.UnescapeString(between(markup, ` id="`+m[1]+`"`, "</span>"))
			for _, want := range []string{"controller deletes", tc.noun + " is deleted", "new version no longer has", "dataPolicy is Delete", "Namespaces", "CRDs", "always stay"} {
				if !strings.Contains(box, want) {
					t.Errorf("the explanation lacks %q: %s", want, box)
				}
			}
			if got, want := strings.Contains(box, "opmodel.dev/keep"), tc.p.report != nil; got != want {
				t.Errorf("the explanation names the keep annotation: %t, want %t: %s", got, want, box)
			}
		})
	}
}
