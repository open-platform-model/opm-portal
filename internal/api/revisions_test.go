package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
	"github.com/open-platform-model/opm-portal/internal/stream"
)

// installer is the package whose inventory holds the instance with earlier
// versions, and installedObject that instance's object document.
const (
	installer       = base + "/packages/" + readmodeltest.RevisionsPackageNamespace + "/" + readmodeltest.RevisionsPackageName
	installedObject = installer + "/object?group=opmodel.dev&kind=ModuleInstance&namespace=default&name=podinfo"
)

// TestObjectOfAnInstanceHidesEarlierSettings: the Object document keeps the
// earlier versions and serves none of their settings (portal:D8).
func TestObjectOfAnInstanceHidesEarlierSettings(t *testing.T) {
	e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), readmodeltest.AllowAll)
	res := e.get(t, installedObject)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d %s", installedObject, res.status, res.body)
	}
	assertNothingWithheldIsServed(t, res.body)

	// Decoded the way client-go does, so whole numbers compare as int64.
	var u unstructured.Unstructured
	doc := decode[struct {
		Object rawObject `json:"object"`
	}](t, res)
	if err := u.UnmarshalJSON(doc.Object); err != nil {
		t.Fatal(err)
	}
	got, _, err := unstructured.NestedSlice(u.Object, "status", "revisions")
	if err != nil {
		t.Fatal(err)
	}
	if want := readmodeltest.RevisionsWithoutValues(); !reflect.DeepEqual(got, want) {
		t.Errorf("status.revisions = %v, want %v", got, want)
	}
}

// rawObject keeps a document's object undecoded.
type rawObject []byte

func (r *rawObject) UnmarshalJSON(b []byte) error {
	*r = bytes.Clone(b)
	return nil
}

// lockedBuffer takes log lines from the read model's goroutines while a test
// reads them.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestNoDocumentHoldsAnEarlierSetting: no resource that shows the instance,
// and no log line the API or the read model writes meanwhile, holds a setting,
// in both modes. The read model logs through slog's default logger.
func TestNoDocumentHoldsAnEarlierSetting(t *testing.T) {
	modes := map[string][]func(*Config){"local": nil, "in-cluster": {inCluster}}
	for name, opts := range modes {
		t.Run(name, func(t *testing.T) {
			var logged lockedBuffer
			logger := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
			before := slog.Default()
			slog.SetDefault(logger)
			t.Cleanup(func() { slog.SetDefault(before) })
			opts = append(opts, func(c *Config) { c.Logger = logger })
			e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), readmodeltest.AllowAll, opts...)
			for _, path := range []string{
				base,
				base + "/instances",
				base + "/instances/default/podinfo",
				base + "/instances/default/podinfo/graph",
				base + "/instances/default/podinfo/events?scope=all",
				base + "/packages",
				installer,
				installer + "/graph",
				installer + "/events?scope=all",
				base + "/platform",
				base + "/platform/graph",
				base + "/platform/events",
				installedObject,
			} {
				res := e.get(t, path)
				if res.status != http.StatusOK {
					t.Errorf("GET %s = %d %s", path, res.status, res.body)
				}
				if bytes.Contains(res.body, []byte(readmodeltest.EarlierSetting)) {
					t.Errorf("GET %s serves a setting: %s", path, res.body)
				}
			}
			if strings.Contains(logged.String(), readmodeltest.EarlierSetting) {
				t.Errorf("a log line holds a setting: %s", logged.String())
			}
		})
	}
}

// TestStreamHoldsNoEarlierSetting: the snapshots of the topics that show the
// instance carry none either.
func TestStreamHoldsNoEarlierSetting(t *testing.T) {
	e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), readmodeltest.AllowAll, fastStream)
	ts := newHTTPServer(t, e)
	topics := []string{
		"instances:default", "instance:default/podinfo", "events:instance:default/podinfo",
		"package:" + readmodeltest.RevisionsPackageNamespace + "/" + readmodeltest.RevisionsPackageName,
		"packages", "packages:" + readmodeltest.RevisionsPackageNamespace, podinfoActivity,
		"activity:package:" + readmodeltest.RevisionsPackageNamespace + "/" + readmodeltest.RevisionsPackageName,
	}
	c, res := openStream(t, ts, strings.Join(topics, ","))
	if c == nil {
		t.Fatalf("stream refused: %d %s", res.status, res.body)
	}
	seen := map[string]bool{}
	c.next(t, func(ev sse, m message) bool {
		if bytes.Contains(ev.data, []byte(readmodeltest.EarlierSetting)) {
			t.Errorf("topic %s streams a setting: %s", m.Topic, ev.data)
		}
		if ev.event == stream.EventSnapshot {
			seen[m.Topic] = true
		}
		return len(seen) == len(topics)
	})
}

// TestDeniedObjectReadNamesNoEarlierSetting: a caller who may read the package
// and not the instance gets the refusal alone.
func TestDeniedObjectReadNamesNoEarlierSetting(t *testing.T) {
	e := newEnv(t, readmodeltest.WithRevisions(t, loadF1(t)), readmodeltest.DenyResources("moduleinstances"))
	res := e.get(t, installedObject)
	expectProblem(t, res, http.StatusForbidden, v1.CodeForbidden)
	if bytes.Contains(res.body, []byte(readmodeltest.EarlierSetting)) {
		t.Errorf("the refusal holds a setting: %s", res.body)
	}
}
