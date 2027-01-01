package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
	"github.com/open-platform-model/opm-portal/internal/stream"
)

// pruneTypo is the value a person wrote into the annotation. The controller
// repeats it in its message, so a document that holds the word carries text of
// the controller.
const (
	pruneTypo    = "ture-by-mistake"
	pruneMessage = `The value "` + pruneTypo + `" of the annotation opmodel.dev/prune on the namespace is not allowed: set "true" or "false". Until then nothing is deleted`
)

// prunedOwner is an object of F1 that sets spec.prune true.
type prunedOwner struct {
	kind, namespace string
	gvr             schema.GroupVersionResource
	list, topic     string
}

var prunedOwners = map[string]prunedOwner{
	"package":  {"ModulePackage", "pkg", packagesGVR, base + "/packages", "package:pkg/podinfo"},
	"instance": {"ModuleInstance", "default", instancesGVR, base + "/instances", "instance:default/podinfo"},
}

func (o prunedOwner) path() string { return o.list + "/" + o.namespace + "/podinfo" }

// modes are the options of a server in each mode.
var modes = map[string][]func(*Config){"local": nil, "in-cluster": {inCluster}}

// overruledObjects is the F1 capture with namespaces that overrule pkg/podinfo
// and default/podinfo, by a value that is not allowed.
func overruledObjects(t *testing.T) []*unstructured.Unstructured {
	t.Helper()
	objs := loadF1(t)
	for _, o := range prunedOwners {
		overrule(t, readmodeltest.Find(t, objs, o.kind, "podinfo"), pruneMessage)
	}
	return objs
}

// overrule sets status.prune to a no of the namespace, with message unless it
// is "".
func overrule(t *testing.T, u *unstructured.Unstructured, message string) {
	t.Helper()
	report := map[string]any{"value": false, "from": "Namespace"}
	if message != "" {
		report["message"] = message
	}
	if err := unstructured.SetNestedMap(u.Object, report, "status", "prune"); err != nil {
		t.Fatal(err)
	}
}

// ownerFields returns the JSON fields of namespace/name, from its document and
// from its item in list.
func ownerFields(t *testing.T, e *env, list, namespace, name string) map[string]map[string]json.RawMessage {
	t.Helper()
	out := map[string]map[string]json.RawMessage{
		"document": decode[map[string]json.RawMessage](t, e.get(t, list+"/"+namespace+"/"+name)),
	}
	items := decode[struct {
		Items []map[string]json.RawMessage `json:"items"`
	}](t, e.get(t, list)).Items
	for _, it := range items {
		var ref v1.ObjectRef
		if err := json.Unmarshal(it["ref"], &ref); err != nil {
			t.Fatal(err)
		}
		if ref.Namespace == namespace && ref.Name == name {
			out["list item"] = it
		}
	}
	if len(out) != 2 {
		t.Fatalf("%s lacks %s/%s", list, namespace, name)
	}
	return out
}

// checkDecision fails unless raw is exactly a no of the namespace, with
// message unless it is "".
func checkDecision(t *testing.T, where string, raw json.RawMessage, message string) {
	t.Helper()
	if raw == nil {
		t.Errorf("%s: no prune decision", where)
		return
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	fields := 2
	if message != "" {
		fields = 3
		if got["message"] != message {
			t.Errorf("%s: message = %v, want %q", where, got["message"], message)
		}
	}
	if len(got) != fields || got["value"] != false || got["from"] != "Namespace" {
		t.Errorf("%s: decision = %s, want value false, from Namespace and message %q only", where, raw, message)
	}
}

// TestOwnersServeTheEffectivePrune: a package and an instance serve the
// decision the controller reports beside their own spec.prune, in the document
// and in the list, in both modes. The message goes with it in local mode only,
// and there is no such field when the controller wrote none.
func TestOwnersServeTheEffectivePrune(t *testing.T) {
	for kind, o := range prunedOwners {
		for mode, opts := range modes {
			for name, message := range map[string]string{"a value that is not allowed": pruneMessage, "no message": ""} {
				t.Run(kind+"/"+mode+"/"+name, func(t *testing.T) {
					objs := loadF1(t)
					overrule(t, readmodeltest.Find(t, objs, o.kind, "podinfo"), message)
					want := message
					if mode == "in-cluster" {
						want = ""
					}
					for where, fields := range ownerFields(t, newEnv(t, objs, readmodeltest.AllowAll, opts...), o.list, o.namespace, "podinfo") {
						if got := string(fields["prune"]); got != "true" {
							t.Errorf("%s: prune = %q, want true as the object sets it", where, got)
						}
						checkDecision(t, where, fields["effectivePrune"], want)
					}
				})
			}
		}
	}
}

// TestOwnersServeNoEffectivePruneWithoutAReport: the controller of the F1
// capture reports no decision, so the field is absent and never derived.
func TestOwnersServeNoEffectivePruneWithoutAReport(t *testing.T) {
	for kind, o := range prunedOwners {
		t.Run(kind, func(t *testing.T) {
			for where, fields := range ownerFields(t, newEnv(t, loadF1(t), readmodeltest.AllowAll), o.list, o.namespace, "podinfo") {
				if raw, ok := fields["effectivePrune"]; ok {
					t.Errorf("%s: effectivePrune = %s, want no such field", where, raw)
				}
				if got := string(fields["prune"]); got != "true" {
					t.Errorf("%s: prune = %q, want true", where, got)
				}
			}
		})
	}
}

// TestInstanceOfTheCLIServesNoEffectivePrune: web/web belongs to the CLI. A
// status.prune left over from the controller is not served, and prune is there
// only when the instance sets it.
func TestInstanceOfTheCLIServesNoEffectivePrune(t *testing.T) {
	for name, tc := range map[string]struct {
		set  bool
		want string
	}{"it sets prune": {true, "true"}, "it does not set prune": {false, ""}} {
		t.Run(name, func(t *testing.T) {
			objs := loadF1(t)
			web := readmodeltest.Find(t, objs, "ModuleInstance", "web")
			overrule(t, web, pruneMessage)
			if tc.set {
				if err := unstructured.SetNestedField(web.Object, true, "spec", "prune"); err != nil {
					t.Fatal(err)
				}
			}
			for where, fields := range ownerFields(t, newEnv(t, objs, readmodeltest.AllowAll), base+"/instances", "web", "web") {
				if got := string(fields["owner"]); got != `"cli"` {
					t.Fatalf("%s: owner = %s, want cli: the test proves nothing", where, got)
				}
				if raw, ok := fields["effectivePrune"]; ok {
					t.Errorf("%s: effectivePrune = %s, want no such field", where, raw)
				}
				if got := string(fields["prune"]); got != tc.want {
					t.Errorf("%s: prune = %q, want %q", where, got, tc.want)
				}
			}
		})
	}
}

// TestRawObjectOmitsThePruneMessageInCluster: a package or an instance that an
// inventory holds can be read as a raw object. In local mode its status.prune
// is as the controller wrote it; in-cluster the message is gone and the
// decision stays.
func TestRawObjectOmitsThePruneMessageInCluster(t *testing.T) {
	objs := overruledObjects(t)
	entries := make([]any, 0, len(prunedOwners))
	for _, o := range prunedOwners {
		entries = append(entries, map[string]any{
			"component": "apps", "group": opmGroup, "v": opmVersion, "kind": o.kind, "namespace": o.namespace, "name": "podinfo",
		})
	}
	holder := readmodeltest.Find(t, objs, "ModuleInstance", "backup-consumer")
	if err := unstructured.SetNestedSlice(holder.Object, entries, "status", "inventory", "entries"); err != nil {
		t.Fatal(err)
	}
	for kind, o := range prunedOwners {
		for mode, opts := range modes {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				e := newEnv(t, objs, readmodeltest.AllowAll, opts...)
				res := e.get(t, base+"/instances/default/backup-consumer/object?group="+opmGroup+"&kind="+o.kind+"&namespace="+o.namespace+"&name=podinfo")
				if res.status != http.StatusOK {
					t.Fatalf("GET the raw object = %d %s", res.status, res.body)
				}
				raw, err := json.Marshal(lookup(decode[v1.Object](t, res).Object, "status", "prune"))
				if err != nil {
					t.Fatal(err)
				}
				want := pruneMessage
				if mode == "in-cluster" {
					want = ""
				}
				checkDecision(t, "status.prune", raw, want)
			})
		}
	}
}

// TestNoDocumentInClusterCarriesThePruneMessage: no document about a package
// or an instance holds the word the message repeats, while local mode serves
// it, so the search proves something.
func TestNoDocumentInClusterCarriesThePruneMessage(t *testing.T) {
	objs := overruledObjects(t)
	local := newEnv(t, objs, readmodeltest.AllowAll)
	in := newEnv(t, objs, readmodeltest.AllowAll, inCluster)
	for kind, o := range prunedOwners {
		t.Run(kind, func(t *testing.T) {
			for _, path := range []string{o.path(), o.list, o.path() + "/graph", o.path() + "/events?scope=all"} {
				res := in.get(t, path)
				if res.status != http.StatusOK {
					t.Fatalf("GET %s = %d %s", path, res.status, res.body)
				}
				if bytes.Contains(res.body, []byte(pruneTypo)) {
					t.Errorf("in-cluster GET %s carries the controller's message", path)
				}
			}
			for _, path := range []string{o.path(), o.list} {
				if !bytes.Contains(local.get(t, path).body, []byte(pruneTypo)) {
					t.Errorf("local GET %s does not carry the message", path)
				}
			}
		})
	}
}

// TestForbiddenOwnerNamesNoPruneDecision: a caller who may not read the object
// gets the same 403 with a decision as without one.
func TestForbiddenOwnerNamesNoPruneDecision(t *testing.T) {
	for kind, o := range prunedOwners {
		t.Run(kind, func(t *testing.T) {
			plain := newEnv(t, loadF1(t), denyAll).get(t, o.path())
			got := newEnv(t, overruledObjects(t), denyAll).get(t, o.path())
			if got.status != http.StatusForbidden || !bytes.Equal(got.body, plain.body) {
				t.Errorf("GET = %d %s, want the forbidden problem %s", got.status, got.body, plain.body)
			}
		})
	}
}

// TestOwnerTopicFollowsThePruneDecision: an update that changes only
// status.prune reaches the topic as an upsert that carries it, with the message
// in local mode only.
func TestOwnerTopicFollowsThePruneDecision(t *testing.T) {
	for kind, o := range prunedOwners {
		for mode, opts := range modes {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				e := newEnv(t, loadF1(t), readmodeltest.AllowAll, append([]func(*Config){fastStream}, opts...)...)
				c, res := openStream(t, newHTTPServer(t, e), o.topic)
				if c == nil {
					t.Fatalf("stream refused: %d %s", res.status, res.body)
				}
				c.next(t, func(ev sse, _ message) bool { return ev.event == stream.EventSnapshot })
				updateObject(t, e, o.gvr, o.namespace, "podinfo", func(u *unstructured.Unstructured) { overrule(t, u, pruneMessage) })
				m := c.next(t, func(ev sse, m message) bool {
					return ev.event == stream.EventUpsert && m.Topic == o.topic
				})
				var after map[string]json.RawMessage
				if err := json.Unmarshal(m.Item, &after); err != nil {
					t.Fatal(err)
				}
				want := pruneMessage
				if mode == "in-cluster" {
					want = ""
				}
				checkDecision(t, "the upsert", after["effectivePrune"], want)
			})
		}
	}
}

// TestOpenAPISaysThePruneMessageIsAbsentInCluster: a client reads in the
// document that the field, and the message in the raw object, are not served
// in-cluster.
func TestOpenAPISaysThePruneMessageIsAbsentInCluster(t *testing.T) {
	schemas := loadOpenAPI(t).Components.Schemas
	if d := schemas["EffectivePrune"].Properties["message"].Desc; !strings.Contains(d, "Absent in-cluster") {
		t.Errorf("EffectivePrune.message does not say that it is absent in-cluster: %q", d)
	}
	if d := schemas["Object"].Properties["object"].Desc; !strings.Contains(d, "In-cluster") || !strings.Contains(d, "status.prune") {
		t.Errorf("Object.object does not say that status.prune has no message in-cluster: %q", d)
	}
}
