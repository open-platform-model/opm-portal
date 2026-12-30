package readmodeltest

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// EarlierSetting starts every setting that WithRevisions writes: today's, and
// those of the earlier versions. A test looks for it in what the portal gives
// out.
const EarlierSetting = "s3cr3t-of-version-"

// RevisionsPackageNamespace and RevisionsPackageName name the ModulePackage
// WithRevisions adds.
const (
	RevisionsPackageNamespace = "pkg"
	RevisionsPackageName      = "installer"
)

// Revisions returns two entries of status.revisions, each with its version's
// settings.
//
// CONSTRUCTED, not captured: no released controller writes the list yet. The
// fields are those of the approved interface of the way back to an earlier
// version (https://github.com/open-platform-model/.github/issues/60).
func Revisions() []any {
	return []any{
		map[string]any{
			"revision":     int64(1),
			"module":       map[string]any{"path": "testing.opmodel.dev/modules/controller/podinfo@v0", "version": "v0.1.10"},
			"values":       map[string]any{"db": map[string]any{"password": EarlierSetting + "1"}},
			"appliedAt":    "2026-10-19T09:00:00Z",
			"healthyAt":    "2026-10-19T09:00:31Z",
			"renderDigest": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
			"catalogs":     []any{map[string]any{"path": "opmodel.dev/catalogs/opm@v4", "version": "v4.11.0"}},
			"restore":      "Exact",
		},
		map[string]any{
			"revision":      int64(2),
			"module":        map[string]any{"path": "testing.opmodel.dev/modules/controller/podinfo@v0", "version": "v0.1.11"},
			"values":        map[string]any{"tokens": []any{EarlierSetting + "2"}},
			"appliedAt":     "2026-10-20T09:00:00Z",
			"renderDigest":  "sha256:2222222222222222222222222222222222222222222222222222222222222222",
			"restoredFrom":  int64(1),
			"restore":       "PackageFields",
			"packageFields": []any{`Deployment/podinfo-podinfo .spec.template.spec.containers[name="podinfo"].resources`},
		},
	}
}

// RevisionsWithoutValues returns what the portal may show of Revisions: the
// same entries without their settings.
func RevisionsWithoutValues() []any {
	entries := Revisions()
	for _, e := range entries {
		if m, ok := e.(map[string]any); ok {
			delete(m, "values")
		}
	}
	return entries
}

// WithRevisions returns objs, a capture holding F1's default/podinfo and
// pkg/podinfo, with Revisions recorded on the ModuleInstance default/podinfo
// and a ModulePackage pkg/installer whose inventory holds that instance, so
// its YAML view can be reached. The instance also holds settings of today, and
// the copy of itself that a client-side apply leaves in an annotation.
func WithRevisions(t testing.TB, objs []*unstructured.Unstructured) []*unstructured.Unstructured {
	t.Helper()
	podinfo := Find(t, objs, "ModuleInstance", "podinfo")
	if err := unstructured.SetNestedField(podinfo.Object, map[string]any{"password": EarlierSetting + "3"}, "spec", "values"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedSlice(podinfo.Object, Revisions(), "status", "revisions"); err != nil {
		t.Fatal(err)
	}
	copied, err := podinfo.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	podinfo.SetAnnotations(map[string]string{"kubectl.kubernetes.io/last-applied-configuration": string(copied)})

	pkg := Find(t, objs, "ModulePackage", "podinfo").DeepCopy()
	pkg.SetName(RevisionsPackageName)
	pkg.SetUID("00000000-0000-4000-8000-000000005e77")
	pkg.SetAnnotations(map[string]string{ConstructedAnnotation: "true"})
	if err := unstructured.SetNestedField(pkg.Object, map[string]any{
		"count": int64(1),
		"entries": []any{map[string]any{
			"component": "podinfo", "group": opmGroup, "kind": "ModuleInstance",
			"namespace": "default", "name": "podinfo", "v": "v1alpha1",
		}},
		"revision": int64(1),
	}, "status", "inventory"); err != nil {
		t.Fatal(err)
	}
	return append(objs, pkg)
}
