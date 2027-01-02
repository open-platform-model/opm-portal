package api

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

// This file holds two things that the page of an app reads: the document of
// the app itself, and the short sentence of a reason.

// objectPath is the object read of kind namespace/name under an owner.
func objectPath(owner, group, kind, namespace, name string) string {
	return base + owner + "/object?" + url.Values{"group": {group}, "kind": {kind}, "namespace": {namespace}, "name": {name}}.Encode()
}

// withSecretText puts values into the spec of every instance and package.
func withSecretText(t *testing.T, objs []*unstructured.Unstructured, text string) []*unstructured.Unstructured {
	t.Helper()
	for _, o := range objs {
		if o.GetKind() != "ModuleInstance" && o.GetKind() != "ModulePackage" {
			continue
		}
		if err := unstructured.SetNestedMap(o.Object, map[string]any{"password": text}, "spec", "values"); err != nil {
			t.Fatal(err)
		}
	}
	return objs
}

// TestObjectServesTheOwnerItself: the object read answers for the app itself
// too, without its values, and asks for the right to read it first.
func TestObjectServesTheOwnerItself(t *testing.T) {
	const text = "correct-horse-battery-staple"
	for _, tc := range []struct{ owner, kind, resource, namespace, name string }{
		{"/instances/default/podinfo", "ModuleInstance", "moduleinstances", "default", "podinfo"},
		{"/packages/pkg/podinfo", "ModulePackage", "modulepackages", "pkg", "podinfo"},
	} {
		e := newEnv(t, withSecretText(t, loadF1(t), text), readmodeltest.AllowAll)
		res := e.get(t, objectPath(tc.owner, "opmodel.dev", tc.kind, tc.namespace, tc.name))
		if res.status != http.StatusOK {
			t.Errorf("the document of %s itself = %d %s", tc.owner, res.status, res.body)
			continue
		}
		doc := decode[v1.Object](t, res)
		if doc.Ref.Kind != tc.kind || doc.Ref.Name != tc.name || doc.Object["kind"] != tc.kind {
			t.Errorf("%s: the document is of %+v", tc.owner, doc.Ref)
		}
		if got, _, _ := unstructured.NestedString(doc.Object, "metadata", "name"); got != tc.name {
			t.Errorf("%s: the document is the one of %q", tc.owner, got)
		}
		spec, _ := doc.Object["spec"].(map[string]any)
		if _, has := spec["values"]; has || len(spec) == 0 || bytes.Contains(res.body, []byte(text)) {
			t.Errorf("%s: the document has the spec %v, want one without values", tc.owner, spec)
		}
		want := "get " + tc.resource + " " + tc.namespace + "/" + tc.name
		asked := e.az.callerAsked()
		for _, a := range asked {
			if got := a.Verb + " " + a.Resource.Resource + " " + a.Namespace + "/" + a.Name; got != want {
				t.Errorf("%s: the caller was reviewed for %s, want %s", tc.owner, got, want)
			}
		}
		if len(asked) == 0 {
			t.Errorf("%s: the document was served without a review", tc.owner)
		}
	}
}

// TestObjectRefusesAnotherOwner: under one app there is the document of this
// app and of no other, whatever the caller may read, and each refusal reads
// the same.
func TestObjectRefusesAnotherOwner(t *testing.T) {
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll)
	refused := e.get(t, objectPath("/instances/default/podinfo", "apps", "Deployment", "cert-manager", "cert-manager-webhook")).body
	for name, path := range map[string]string{
		"another instance":              objectPath("/instances/default/podinfo", "opmodel.dev", "ModuleInstance", "web", "web"),
		"one of the same name":          objectPath("/instances/default/podinfo", "opmodel.dev", "ModuleInstance", "web", "podinfo"),
		"a package of the same name":    objectPath("/instances/default/podinfo", "opmodel.dev", "ModulePackage", "pkg", "podinfo"),
		"an instance under a package":   objectPath("/packages/pkg/podinfo", "opmodel.dev", "ModuleInstance", "default", "podinfo"),
		"the kind of another API group": objectPath("/instances/default/podinfo", "example.com", "ModuleInstance", "default", "podinfo"),
	} {
		if res := e.get(t, path); res.status != http.StatusForbidden || !bytes.Equal(res.body, refused) {
			t.Errorf("%s = %d %s, want the refusal of an object out of reach", name, res.status, res.body)
		}
	}
	for _, line := range readmodeltest.Actions(e.client) {
		if strings.HasPrefix(line, "get moduleinstances web/") {
			t.Errorf("another app was read: %s", line)
		}
	}
	denied := newEnv(t, loadF1(t), readmodeltest.DenyResources("moduleinstances"))
	expectProblem(t, denied.get(t, objectPath("/instances/default/podinfo", "opmodel.dev", "ModuleInstance", "default", "podinfo")), http.StatusForbidden, v1.CodeForbidden)
}

// TestAKnownFailureIsServedWithItsTitle: the sentence stands beside the
// reason on the health of an object and on a condition.
func TestAKnownFailureIsServedWithItsTitle(t *testing.T) {
	const image = "A container image cannot be pulled"
	doc := decode[v1.Instance](t, newEnv(t, f1Broken(t), readmodeltest.AllowAll).get(t, base+"/instances/default/podinfo"))
	seen := 0
	check := func(what string, h v1.ObjectHealth) {
		want := ""
		if h.Reason == "ImagePullBackOff" {
			seen++
			want = image
		}
		if h.Title != want {
			t.Errorf("the health of %s has the reason %q and the title %q, want %q", what, h.Reason, h.Title, want)
		}
	}
	for _, c := range doc.Components {
		for _, o := range c.Objects {
			check(o.Ref.Kind+" "+o.Ref.Name, *o.Health)
			for _, k := range o.Children {
				check(k.Ref.Kind+" "+k.Ref.Name, k.Health)
			}
		}
	}
	// The Pod, and the Deployment that stands for it.
	if seen != 2 {
		t.Errorf("%d objects have the reason ImagePullBackOff, want two", seen)
	}
	for _, c := range doc.Conditions {
		if c.Title != "" {
			t.Errorf("the condition %s is fine and has the title %q", c.Type, c.Title)
		}
	}

	pkg := decode[v1.Package](t, newEnv(t, loadF1(t), readmodeltest.AllowAll).get(t, base+"/packages/pkg/podinfo"))
	titles := map[string]string{}
	for _, c := range pkg.Conditions {
		titles[c.Type+" "+c.Reason] = c.Title
	}
	if got := titles["Ready SourceNotReady"]; got != "The source of the package is not ready" {
		t.Errorf("the condition of a source that is not ready has the title %q", got)
	}
	if got := titles["Reconciling Progressing"]; got != "" {
		t.Errorf("the condition of work that goes on has the title %q", got)
	}
}

// TestATitleIsAbsentWhereThereIsNone: a client of before reads the document
// as before.
func TestATitleIsAbsentWhereThereIsNone(t *testing.T) {
	body := newEnv(t, loadF1(t), readmodeltest.AllowAll).get(t, base+"/instances/default/podinfo").body
	if bytes.Contains(body, []byte(`"title"`)) {
		t.Error("the document of a healthy app carries a title")
	}
}
