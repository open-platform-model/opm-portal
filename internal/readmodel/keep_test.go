package readmodel

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

const keepMark = "opmodel.dev/keep"

// withMark returns F1 and pkg/withsvc, a package that holds podinfo's Service,
// with the keep mark of the given value and one other annotation on that
// Service.
func withMark(t *testing.T, value string) []*unstructured.Unstructured {
	t.Helper()
	objs := readmodeltest.WithServicePackage(t, loadF1(t))
	find(t, objs, "Service", podinfoSvc).SetAnnotations(map[string]string{
		keepMark:                 value,
		"example.com/sentinel":   "an annotation that is not the mark",
		"opmodel.dev/keep-until": "true",
	})
	return objs
}

// TestAKeptObjectSaysSo: an object says that it is kept when its annotation is
// exactly true, in an instance and in a package, and no other object does.
func TestAKeptObjectSaysSo(t *testing.T) {
	// Scenarios: A marked object; A value that is not allowed
	// Fails when: a marked object does not say that it is kept, any value but true says so, or the object beside it says so too.
	for _, tc := range []struct {
		value string
		want  bool
	}{{"true", true}, {"yes", false}, {"True", false}, {" true", false}, {"1", false}, {"false", false}, {"", false}} {
		t.Run(fmt.Sprintf("%q", tc.value), func(t *testing.T) {
			e := newEnv(t, withMark(t, tc.value), allowAll, allowAll)
			d := e.instance(t, "default", "podinfo")
			if got := objectNamed(t, &d, "Service", podinfoSvc).Keep; got != tc.want {
				t.Errorf("the Service of the instance says kept: %v, want %v", got, tc.want)
			}
			if objectNamed(t, &d, "Deployment", "podinfo-podinfo").Keep {
				t.Error("the Deployment, which has no mark, says that it is kept")
			}
			ns, name := readmodeltest.ServicePackageNamespace, readmodeltest.ServicePackageName
			pd, err := e.m.Package(t.Context(), alice, e.grant(t, "get", modulePackages, ns, name), ns, name)
			if err != nil {
				t.Fatal(err)
			}
			objs := packageObjects(&pd)
			if len(objs) != 1 || objs[0].Keep != tc.want {
				t.Errorf("the objects of the package = %+v, want one that says kept: %v", objs, tc.want)
			}
		})
	}
}

// TestAMarkIsReadOnlyFromAnObjectThatWasRead: nothing is said of an object the
// caller may not read, or the portal may not, and a polled object says it as a
// watched one does.
func TestAMarkIsReadOnlyFromAnObjectThatWasRead(t *testing.T) {
	// Requirement: An inventory object carries the keep mark.
	// Fails when: an object that could not be read says that it is kept, or a polled one does not.
	servicesGetOnly := func(_ string, ra authorizationv1.ResourceAttributes) bool {
		return ra.Resource != "services" || ra.Verb == "get"
	}
	for _, tc := range []struct {
		name           string
		caller, reader rule
		access         health.Access
		want           bool
	}{
		{"the caller may not read it", denyResources("services"), allowAll, health.AccessForbidden, false},
		{"the portal may not read it", allowAll, denyResources("services"), health.AccessNotReadable, false},
		{"polled", allowAll, servicesGetOnly, health.AccessOK, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, withMark(t, "true"), tc.caller, tc.reader, func(c *Config) { c.PollInterval = time.Minute })
			d := e.instance(t, "default", "podinfo")
			svc := objectNamed(t, &d, "Service", podinfoSvc)
			if svc.Access != tc.access {
				t.Fatalf("access = %s, want %s", svc.Access, tc.access)
			}
			if svc.Keep != tc.want {
				t.Errorf("says kept: %v, want %v", svc.Keep, tc.want)
			}
		})
	}
}

// TestNoOtherAnnotationIsCarried: the view holds the mark and no text of any
// annotation.
func TestNoOtherAnnotationIsCarried(t *testing.T) {
	// Requirement: An inventory object carries the keep mark. No other annotation is carried.
	// Fails when: a view carries the name or the value of an annotation.
	e := newEnv(t, withMark(t, "true"), allowAll, allowAll)
	js, err := json.Marshal(e.instance(t, "default", "podinfo"))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"an annotation that is not the mark", "example.com/sentinel", keepMark} {
		if strings.Contains(string(js), leak) {
			t.Errorf("the instance view holds %q", leak)
		}
	}
}
