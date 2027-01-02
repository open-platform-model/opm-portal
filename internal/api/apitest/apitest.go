// Package apitest serves the read API over a committed cluster capture, for
// the tests of packages that consume the API, such as the web UI, without
// importing the read model themselves.
package apitest

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api"
	"github.com/open-platform-model/opm-portal/internal/authz"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

// SessionCookie is the cookie a request carries to be Caller; its value is
// SessionValue. Anything else is unauthenticated.
const (
	SessionCookie = "opm-portal-test"
	SessionValue  = "session-alice"
)

// Context is the kubeconfig context, and the name of its cluster entry, a
// local-mode server says it reads with: the e2e fixture cluster's.
const Context = "kind-opm-portal-e2e"

var (
	// Caller is who an authenticated request reads as.
	Caller = authz.Identity{Username: "alice", Groups: []string{"system:authenticated"}}
	reader = authz.Identity{Username: "portal-reader", Groups: []string{"system:authenticated"}}
	// Now is the read model's clock, so evaluation times are stable.
	Now = time.Date(2026, 10, 21, 16, 10, 0, 0, time.UTC)
)

// Rule answers the caller's access reviews.
type Rule = readmodeltest.Rule

// AllowAll allows every review.
var AllowAll Rule = readmodeltest.AllowAll

// DenyResources denies every review of the named resources.
func DenyResources(resources ...string) Rule { return readmodeltest.DenyResources(resources...) }

// root is the repository root, found from this file so callers in any
// package resolve the same captures.
func root() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// F1 returns every object of the F1 capture.
func F1(t testing.TB) []*unstructured.Unstructured {
	t.Helper()
	return readmodeltest.LoadCapture(t, filepath.Join(root(), "testdata", "clusters", "f1"))
}

// SliceOption, Sentinels and the two options below are the options of
// readmodeltest.WithEndpointSlices, so that a test of the UI builds the slices
// without importing the read model.
type (
	SliceOption = readmodeltest.SliceOption
	Sentinels   = readmodeltest.Sentinels
)

// WithSentinels writes marker strings into every address, hostname, node name,
// zone, Pod name, port name and label value of the slices.
func WithSentinels(s Sentinels) SliceOption { return readmodeltest.WithSentinels(s) }

// WithNoReadyEndpoints sets ready false on every endpoint of the slices.
func WithNoReadyEndpoints() SliceOption { return readmodeltest.WithNoReadyEndpoints() }

// F1WithEndpointSlices is F1 plus the EndpointSlice of podinfo's Service,
// recorded from a live cluster, for the tests of the Service panel. The slice
// holds two ready endpoints.
func F1WithEndpointSlices(t testing.TB, opts ...SliceOption) []*unstructured.Unstructured {
	t.Helper()
	return readmodeltest.WithEndpointSlices(t, F1(t), opts...)
}

// F1Broken is F1 with default/podinfo and its objects replaced by the
// design evidence 01 image-break samples: Applied and Degraded.
func F1Broken(t testing.TB) []*unstructured.Unstructured {
	t.Helper()
	dir := filepath.Join(root(), "internal", "health", "testdata")
	replace := readmodeltest.LoadList(t, filepath.Join(dir, "mi-podinfo-image-broken.yaml"))
	replace = append(replace, readmodeltest.LoadList(t, filepath.Join(dir, "objects-podinfo-phase4-broken-1min.yaml"))...)
	drop := map[string]bool{}
	for _, o := range replace {
		drop[readmodeltest.Key(o)] = true
	}
	var out []*unstructured.Unstructured
	for _, o := range F1(t) {
		if drop[readmodeltest.Key(o)] {
			continue
		}
		if o.GetNamespace() == "default" && (o.GetKind() == "ReplicaSet" || o.GetKind() == "Pod") &&
			o.GetLabels()["module-instance.opmodel.dev/name"] == "podinfo" {
			continue
		}
		out = append(out, o)
	}
	return append(out, replace...)
}

// F1PackageHolder is F1 with a package holding a refused claim, as
// readmodeltest.WithPackageHolder constructs it (not captured).
func F1PackageHolder(t testing.TB) []*unstructured.Unstructured {
	t.Helper()
	return readmodeltest.WithPackageHolder(t, F1(t))
}

// The constructed apps that F1WithCommerce and F1WithKiosk add, and how many
// boxes the graph of each has.
const (
	CommerceNamespace = readmodeltest.CommerceNamespace
	CommerceName      = readmodeltest.CommerceName
	CommerceBoxes     = readmodeltest.CommerceBoxes
	KioskNamespace    = readmodeltest.KioskNamespace
	KioskName         = readmodeltest.KioskName
	KioskBoxes        = readmodeltest.KioskBoxes
)

// F1WithCommerce is F1 with a very large app that has one broken component,
// or with the same app after a rollout that healed it and broke another, as
// readmodeltest.WithApp constructs it (not captured).
func F1WithCommerce(t testing.TB, rolledOut bool) []*unstructured.Unstructured {
	t.Helper()
	a := readmodeltest.Commerce()
	if rolledOut {
		a = readmodeltest.CommerceRolledOut(t)
	}
	return readmodeltest.WithApp(t, F1(t), a)
}

// F1WithKiosk is F1 with an app that is just small enough to be open
// completely, or with the same app and 5 more Pods, as readmodeltest.WithApp
// constructs it (not captured).
func F1WithKiosk(t testing.TB, grew bool) []*unstructured.Unstructured {
	t.Helper()
	return readmodeltest.WithApp(t, F1(t), readmodeltest.Kiosk(grew))
}

// F1WithHugeApp is F1 with an app of 110 components with two Pods each, which
// has more boxes than the graph draws (not captured). BoxOfHugeApp is one that
// it leaves out with everything open.
func F1WithHugeApp(t testing.TB) []*unstructured.Unstructured {
	t.Helper()
	a := readmodeltest.App{Namespace: "commerce", Name: "commerce"}
	for i := range 110 {
		a.Components = append(a.Components, a.Workload(fmt.Sprintf("c%03d", i), "Deployment", "7d9f8b6c5", 2))
	}
	return readmodeltest.WithApp(t, F1(t), a)
}

// BoxOfHugeApp is a Pod of the last component of F1WithHugeApp.
const BoxOfHugeApp = "obj:_/Pod/commerce/commerce-c109-7d9f8b6c5-x2kqp"

// EarlierSetting starts every setting in F1WithRevisions.
const EarlierSetting = readmodeltest.EarlierSetting

// F1WithRevisions is F1 with earlier versions and their settings recorded on
// default/podinfo, and a package pkg/installer whose inventory holds that
// instance, as readmodeltest.WithRevisions constructs them (not captured).
func F1WithRevisions(t testing.TB) []*unstructured.Unstructured {
	t.Helper()
	return readmodeltest.WithRevisions(t, F1(t))
}

// New serves the read API in local mode over objs. Reviews for Caller
// follow rule; the reader may read everything. A request is Caller's when
// it carries SessionCookie with SessionValue.
func New(t testing.TB, objs []*unstructured.Unstructured, rule Rule) *api.Server {
	t.Helper()
	return newServer(t, objs, rule, api.ModeLocal)
}

// NewWithReaderRule is New with the portal's own reader reviewed by readerRule
// instead of allowed everything, for the tests of a read the reader may not
// make.
func NewWithReaderRule(t testing.TB, objs []*unstructured.Unstructured, rule, readerRule Rule) *api.Server {
	t.Helper()
	return newServerWith(t, objs, rule, readerRule, api.ModeLocal, Context, Context)
}

// NewInCluster is New in in-cluster mode: no document carries text the
// controller wrote.
func NewInCluster(t testing.TB, objs []*unstructured.Unstructured, rule Rule) *api.Server {
	t.Helper()
	return newServer(t, objs, rule, api.ModeInCluster)
}

// NewWithCluster is New over a kubeconfig whose context is named context and
// whose cluster entry is named entry. The other constructors name both
// Context, so the API goldens keep one name.
func NewWithCluster(t testing.TB, objs []*unstructured.Unstructured, rule Rule, context, entry string) *api.Server {
	t.Helper()
	return newServerAs(t, objs, rule, api.ModeLocal, context, entry)
}

func newServer(t testing.TB, objs []*unstructured.Unstructured, rule Rule, mode api.Mode) *api.Server {
	t.Helper()
	return newServerAs(t, objs, rule, mode, Context, Context)
}

func newServerAs(t testing.TB, objs []*unstructured.Unstructured, rule Rule, mode api.Mode, context, entry string) *api.Server {
	t.Helper()
	return newServerWith(t, objs, rule, readmodeltest.AllowAll, mode, context, entry)
}

func newServerWith(t testing.TB, objs []*unstructured.Unstructured, rule, readerRule Rule, mode api.Mode, context, entry string) *api.Server {
	t.Helper()
	caller, _ := readmodeltest.NewChecker(t, Caller, rule, authz.Options{})
	readerChecker, _ := readmodeltest.NewChecker(t, reader, readerRule, authz.Options{})
	az := readmodeltest.ByIdentity{Caller.Username: caller, reader.Username: readerChecker}
	m, err := readmodel.New(readmodel.Config{
		Dynamic:     readmodeltest.Dynamic(objs...),
		Discovery:   readmodeltest.Discovery(readmodeltest.Kinds...),
		Authorizer:  az,
		Reader:      reader,
		SyncTimeout: 5 * time.Second,
		Now:         func() time.Time { return Now },
	})
	if err != nil {
		t.Fatalf("readmodel.New: %v", err)
	}
	if err := m.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(m.Stop)
	conn := api.Connection{Source: v1.SourceKubeconfig, Context: context, ClusterEntry: entry}
	if mode == api.ModeInCluster {
		conn = api.Connection{Source: v1.SourceInCluster}
	}
	srv, err := api.New(api.Config{
		Mode:       mode,
		Model:      m,
		Authorizer: az,
		Reader:     reader,
		Connection: conn,
		Authenticate: func(r *http.Request) (api.Principal, error) {
			c, err := r.Cookie(SessionCookie)
			if err != nil || c.Value != SessionValue {
				return api.Principal{}, errors.New("no session")
			}
			return api.Principal{Identity: Caller, Session: SessionValue}, nil
		},
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	t.Cleanup(srv.Close)
	return srv
}
