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
	factRow = regexp.MustCompile(`(?s)<dt[^>]*>(.*?)</dt>\s*<dd[^>]*>(.*?)</dd>`)
	anyTag  = regexp.MustCompile(`<[^>]*>`)
	pruneDT = regexp.MustCompile(`^(?:<[^>]*>)*Prune\b`)
)

// pruneRow returns the markup of the name and of the value of the prune
// line of an identity card.
func pruneRow(t *testing.T, head string) (name, value string) {
	t.Helper()
	for _, m := range factRow.FindAllStringSubmatch(head, -1) {
		if pruneDT.MatchString(m[1]) {
			return m[1], m[2]
		}
	}
	t.Fatalf("the identity card has no prune line:\n%s", head)
	return "", ""
}

// pruneLine returns what a reader sees on the prune line, without markup.
func pruneLine(t *testing.T, head string) string {
	t.Helper()
	_, value := pruneRow(t, head)
	return strings.Join(strings.Fields(html.UnescapeString(anyTag.ReplaceAllString(value, ""))), " ")
}

// packageHead returns the identity card of pkg/podinfo with the given
// spec.prune and status.prune; nil leaves the field out.
func packageHead(t *testing.T, spec, report any) string {
	t.Helper()
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() != "ModulePackage" || o.GetName() != "podinfo" {
			continue
		}
		for _, f := range []struct {
			value any
			path  []string
		}{{spec, []string{"spec", "prune"}}, {report, []string{"status", "prune"}}} {
			unstructured.RemoveNestedField(o.Object, f.path...)
			if f.value == nil {
				continue
			}
			if err := unstructured.SetNestedField(o.Object, f.value, f.path...); err != nil {
				t.Fatal(err)
			}
		}
	}
	res := newSite(t, objs, apitest.AllowAll).get(t, "/packages/pkg/podinfo")
	return between(mainOf(res.body), `id="owner-head"`, "</section>")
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

// TestPruneIsExplained: "Prune" on a package's card is a button, so pointer
// and keyboard reach it, and the text it names as its description says what
// prune deletes and what stays, with a report and without one.
func TestPruneIsExplained(t *testing.T) {
	for name, report := range map[string]any{"reported": decision(true, "Spec"), "older controller": nil} {
		t.Run(name, func(t *testing.T) {
			markup, _ := pruneRow(t, packageHead(t, true, report))
			m := regexp.MustCompile(`<button type="button"[^>]* aria-describedby="([^"]+)"[^>]*>Prune</button>`).FindStringSubmatch(markup)
			if m == nil {
				t.Fatalf("Prune is not a button with a description: %s", markup)
			}
			box := html.UnescapeString(between(markup, ` id="`+m[1]+`"`, "</span>"))
			for _, want := range []string{"controller deletes", "package is deleted", "new version no longer has", "dataPolicy is Delete", "Namespaces", "CRDs", "always stay"} {
				if !strings.Contains(box, want) {
					t.Errorf("the explanation lacks %q: %s", want, box)
				}
			}
		})
	}
}
