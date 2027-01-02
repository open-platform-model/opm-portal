package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
	"github.com/open-platform-model/opm-portal/internal/stream"
)

const (
	podinfoActivity     = "activity:instance:default/podinfo"
	podinfoPackActivity = "activity:package:pkg/podinfo"
)

// changesOnly lets a topic move only when something it shows changes: the next
// refresh is an hour away.
func changesOnly(cfg *Config) {
	fastStream(cfg)
	cfg.Refresh = time.Hour
}

// soonRefreshed makes the refresh come at once.
func soonRefreshed(cfg *Config) {
	fastStream(cfg)
	cfg.Refresh = 50 * time.Millisecond
}

// follow opens a stream on topics and returns it with the first message of
// each: its snapshot, or the closing of a topic that was refused.
func follow(t *testing.T, e *env, topics ...string) (c *client, first map[string]message) {
	t.Helper()
	c, res := openStream(t, newHTTPServer(t, e), strings.Join(topics, ","))
	if c == nil {
		t.Fatalf("stream refused: %d %s", res.status, res.body)
	}
	first = map[string]message{}
	for len(first) < len(topics) {
		m := c.next(t, func(ev sse, _ message) bool {
			return ev.event == stream.EventSnapshot || ev.event == stream.EventClosed
		})
		first[m.Topic] = m
	}
	return c, first
}

// document returns the one document of a topic's first message.
func document(t *testing.T, m message) json.RawMessage {
	t.Helper()
	if len(m.Items) != 1 {
		t.Fatalf("%s: %d documents (code %q), want one", m.Topic, len(m.Items), m.Code)
	}
	return m.Items[0]
}

// until repeats do until accept takes a message of an open stream.
func (c *client) until(t *testing.T, what string, do func(), accept func(sse, message) bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	again := time.NewTicker(200 * time.Millisecond)
	defer again.Stop()
	do()
	for {
		select {
		case ev, ok := <-c.events:
			if !ok {
				t.Fatalf("%s: the stream ended", what)
			}
			var m message
			if err := json.Unmarshal(ev.data, &m); err != nil {
				t.Fatalf("event %s: %v", ev.event, err)
			}
			if accept(ev, m) {
				return
			}
		case <-again.C:
			do()
		case <-deadline:
			t.Fatalf("%s: no matching message", what)
		}
	}
}

// quiet fails when the stream brings anything but a heartbeat for a while.
func (c *client) quiet(t *testing.T, when string) {
	t.Helper()
	over := time.After(400 * time.Millisecond)
	for {
		select {
		case ev, ok := <-c.events:
			if !ok {
				t.Fatalf("%s: the stream ended", when)
			}
			if ev.event != stream.EventHeartbeat {
				t.Errorf("%s: %s %s", when, ev.event, ev.data)
			}
		case <-over:
			return
		}
	}
}

// podinfoIn returns the package podinfo in a PackageList document.
func podinfoIn(t *testing.T, raw json.RawMessage) (v1.PackageSummary, bool) {
	t.Helper()
	var l v1.PackageList
	if err := json.Unmarshal(raw, &l); err != nil || l.Kind != v1.KindPackageList || l.Access != v1.AccessOK {
		t.Fatalf("no readable list of packages (%v): %s", err, raw)
	}
	i := slices.IndexFunc(l.Items, func(p v1.PackageSummary) bool { return p.Ref.Name == "podinfo" })
	if i < 0 {
		return v1.PackageSummary{}, false
	}
	return l.Items[i], true
}

// holdsPodinfo gives pkg/podinfo an inventory of podinfo's Deployment, whose
// Pods F1 holds.
func holdsPodinfo(t *testing.T, objs []*unstructured.Unstructured) []*unstructured.Unstructured {
	t.Helper()
	if err := unstructured.SetNestedField(readmodeltest.Find(t, objs, "ModulePackage", "podinfo").Object, map[string]any{
		"count": int64(1),
		"entries": []any{map[string]any{
			"component": "podinfo", "group": "apps", "kind": "Deployment", "namespace": "default", "name": "podinfo-podinfo", "v": "v1",
		}},
		"revision": int64(1),
	}, "status", "inventory"); err != nil {
		t.Fatal(err)
	}
	return objs
}

// breakPod makes a container of podinfo's first Pod wait for its image.
func breakPod(t *testing.T, e *env) {
	t.Helper()
	updateObject(t, e, podsGVR, "default", podinfoPodA, func(pod *unstructured.Unstructured) {
		statuses, _, _ := unstructured.NestedSlice(pod.Object, "status", "containerStatuses")
		cs := statuses[0].(map[string]any)
		cs["ready"] = false
		cs["state"] = map[string]any{"waiting": map[string]any{"reason": "ErrImagePull", "message": "manifest unknown"}}
		if err := unstructured.SetNestedSlice(pod.Object, statuses, "status", "containerStatuses"); err != nil {
			t.Fatal(err)
		}
	})
}

// TestTheNewTopicsAreTheGETDocuments: the lists of packages and the merged
// events of an app are streamed as their resources give them, in both modes,
// with no text of the controller in-cluster.
func TestTheNewTopicsAreTheGETDocuments(t *testing.T) {
	// Requirements: The list of packages is a topic; The merged events of an app are a topic
	// Fails when: a topic carries another document than its resource gives to the same caller, or text of the controller reaches an in-cluster client.
	topics := map[string]string{
		"packages":          base + "/packages",
		"packages:pkg":      base + "/packages?namespace=pkg",
		"packages:default":  base + "/packages?namespace=default",
		podinfoActivity:     podinfoAll,
		podinfoPackActivity: podinfoPackAll,
	}
	for mode, opts := range modes {
		t.Run(mode, func(t *testing.T) {
			objs := append(loadF1(t),
				controllerEvent("by-the-controller", "ControllerSaid", "controller text one", "opm-controller"),
				controllerEvent("by-nobody-we-know", "SomebodySaid", "controller text two", ""))
			e := newEnv(t, objs, readmodeltest.AllowAll, append(slices.Clone(opts), changesOnly)...)
			_, first := follow(t, e, slices.Collect(maps.Keys(topics))...)
			for topic, path := range topics {
				m := first[topic]
				if len(m.Items) != 1 {
					t.Errorf("%s: %d documents (code %q), want one", topic, len(m.Items), m.Code)
					continue
				}
				want := compact(t, e.get(t, path).body)
				if got := compact(t, m.Items[0]); got != want {
					t.Errorf("snapshot of %s differs from GET %s:\n%s\n%s", topic, path, got, want)
				}
				if mode == "in-cluster" && bytes.Contains(m.Items[0], []byte("controller text")) {
					t.Errorf("%s holds text of the controller in-cluster: %s", topic, m.Items[0])
				}
			}
		})
	}
}

// TestThePackageListFollowsAPackage: a new state of a package, and its
// deletion, reach both lists that hold it, as the list as it now is.
func TestThePackageListFollowsAPackage(t *testing.T) {
	// Scenarios: A package changes; A package is deleted
	// Fails when: a list keeps the old state of a package or a package that is gone, or ends with its package.
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll, changesOnly)
	c, first := follow(t, e, "packages", "packages:pkg")
	for topic, m := range first {
		if p, ok := podinfoIn(t, document(t, m)); !ok || p.Reconcile.State != "Failed" {
			t.Fatalf("%s starts with podinfo %+v (%v), want it Failed", topic, p.Reconcile, ok)
		}
	}
	both := func(accept func(v1.PackageSummary, bool) bool) func(sse, message) bool {
		seen := map[string]bool{}
		return func(ev sse, m message) bool {
			if ev.event != stream.EventUpsert {
				t.Errorf("%s: event %s, want %s", m.Topic, ev.event, stream.EventUpsert)
				return false
			}
			if accept(podinfoIn(t, m.Item)) {
				seen[m.Topic] = true
			}
			return len(seen) == 2
		}
	}

	c.until(t, "a new Ready condition", func() {
		updateObject(t, e, packagesGVR, "pkg", "podinfo", func(u *unstructured.Unstructured) {
			if err := unstructured.SetNestedSlice(u.Object, []any{map[string]any{
				"type": "Ready", "status": "True", "reason": "ReconciliationSucceeded", "message": "applied", "lastTransitionTime": "2026-10-21T16:09:00Z",
			}}, "status", "conditions"); err != nil {
				t.Fatal(err)
			}
		})
	}, both(func(p v1.PackageSummary, ok bool) bool { return ok && p.Reconcile.State == "Applied" }))

	if err := e.client.Resource(packagesGVR).Namespace("pkg").Delete(t.Context(), "podinfo", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	c.until(t, "a deletion", func() {}, both(func(_ v1.PackageSummary, ok bool) bool { return !ok }))
}

// TestThePackageListFollowsWhatAPackageHolds: a package reads as broken in the
// list as soon as an object of its inventory, or a Pod below one, does.
func TestThePackageListFollowsWhatAPackageHolds(t *testing.T) {
	// Requirement: The list of packages is a topic. A change of an object of its inventory or of a runtime child reaches it.
	// Fails when: the list keeps the health of a package whose Deployment or Pod changed.
	scaleDown := func(t *testing.T, e *env) {
		updateObject(t, e, schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, "default", "podinfo-podinfo",
			func(u *unstructured.Unstructured) {
				if err := unstructured.SetNestedField(u.Object, int64(0), "status", "availableReplicas"); err != nil {
					t.Fatal(err)
				}
			})
	}
	for name, change := range map[string]func(*testing.T, *env){"its Deployment": scaleDown, "a Pod of it": breakPod} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, holdsPodinfo(t, loadF1(t)), readmodeltest.AllowAll, changesOnly)
			// The page of the instance is open too, which is what keeps an
			// eye on the Pods of the namespace.
			c, first := follow(t, e, "packages", "instance:default/podinfo")
			if p, ok := podinfoIn(t, document(t, first["packages"])); !ok || p.Health.State != "Healthy" {
				t.Fatalf("the list starts with podinfo %+v (%v), want it Healthy", p.Health, ok)
			}
			c.until(t, "a change", func() { change(t, e) }, func(_ sse, m message) bool {
				if m.Topic != "packages" {
					return false
				}
				p, ok := podinfoIn(t, m.Item)
				return ok && p.Health.State != "Healthy"
			})
		})
	}
}

// TestThePackageListNeedsOnlyItsListGrant: the right to list ModulePackages,
// in the namespace asked, is what the topic needs and all it needs.
func TestThePackageListNeedsOnlyItsListGrant(t *testing.T) {
	// Scenario: One namespace
	// Fails when: a list opens for somebody who may not list packages there, or stays closed for somebody who may and may read nothing else.
	for _, tc := range []struct {
		name string
		rule readmodeltest.Rule
		// closed says, for each topic, whether it closes as forbidden.
		closed map[string]bool
	}{
		{"packages in pkg only", func(_ string, ra authorizationv1.ResourceAttributes) bool {
			return ra.Resource == "modulepackages" && ra.Verb == "list" && ra.Namespace == "pkg"
		}, map[string]bool{"packages": true, "packages:pkg": false, "packages:default": true}},
		{"packages everywhere", func(_ string, ra authorizationv1.ResourceAttributes) bool {
			return ra.Resource == "modulepackages" && ra.Verb == "list"
		}, map[string]bool{"packages": false, "packages:pkg": false, "instances": true}},
		{"everything but packages", readmodeltest.DenyResources("modulepackages"),
			map[string]bool{"packages": true, "packages:pkg": true, "instances": false}},
		{"nothing", denyAll, map[string]bool{"packages": true, "packages:pkg": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, loadF1(t), tc.rule, changesOnly)
			_, first := follow(t, e, slices.Collect(maps.Keys(tc.closed))...)
			for topic, closed := range tc.closed {
				m := first[topic]
				if got := m.Code == v1.CodeForbidden && len(m.Items) == 0; got != closed {
					t.Errorf("%s: code %q with %d documents, want closed as forbidden: %v", topic, m.Code, len(m.Items), closed)
				}
			}
		})
	}
}

// TestWhatAChangeReaches: which of the followed topics one change of the feed
// touches. A package moves its lists, its events and its merged events; a
// joined change moves what shows the joined part; an instance moves no list of
// packages.
func TestWhatAChangeReaches(t *testing.T) {
	// Requirements: The list of packages is a topic; The merged events of an app are a topic
	// Fails when: a change of a package leaves one of its topics as it was, touches those of another namespace, or a list goes away with one of its packages.
	p := newProducer(&Server{})
	for _, name := range []string{
		"packages", "packages:pkg", "packages:default", "package:pkg/podinfo", "events:package:pkg/podinfo", podinfoPackActivity,
		"instances", "instances:default", "instances:pkg", "instance:default/podinfo", "events:instance:default/podinfo", podinfoActivity,
		"activity:instance:pkg/podinfo", "activity:package:default/podinfo", "platform",
	} {
		p.active[mustTopic(t, name)] = 1
	}
	marked := func() (dirty, deleted []string) {
		for tp := range p.dirty {
			dirty = append(dirty, tp.String())
		}
		for tp, ref := range p.deleted {
			deleted = append(deleted, tp.String()+" "+ref.Kind)
		}
		slices.Sort(dirty)
		slices.Sort(deleted)
		p.dirty, p.deleted = map[stream.Topic]bool{}, map[stream.Topic]readmodel.ObjectRef{}
		return dirty, deleted
	}
	pkg := readmodel.Change{Kind: readmodel.ChangePackage, Namespace: "pkg", Name: "podinfo"}
	inst := readmodel.Change{Kind: readmodel.ChangeInstance, Namespace: "default", Name: "podinfo"}
	joined, gone, instGone := pkg, pkg, inst
	joined.Joined, gone.Deleted, instGone.Deleted = true, true, true
	for _, tc := range []struct {
		name           string
		change         readmodel.Change
		dirty, deleted []string
	}{
		{"a package", pkg, []string{podinfoPackActivity, "events:package:pkg/podinfo", "package:pkg/podinfo", "packages", "packages:pkg"}, nil},
		{"a package, joined", joined, []string{"package:pkg/podinfo", "packages", "packages:pkg"}, nil},
		{"a package is gone", gone, []string{"packages", "packages:pkg"},
			[]string{podinfoPackActivity + " ModulePackage", "events:package:pkg/podinfo ModulePackage", "package:pkg/podinfo ModulePackage"}},
		{"an instance", inst, []string{podinfoActivity, "events:instance:default/podinfo", "instance:default/podinfo", "instances", "instances:default"}, nil},
		{"an instance is gone", instGone, []string{"instances", "instances:default"},
			[]string{podinfoActivity + " ModuleInstance", "events:instance:default/podinfo ModuleInstance", "instance:default/podinfo ModuleInstance"}},
	} {
		p.changed(tc.change)
		dirty, deleted := marked()
		if !slices.Equal(dirty, tc.dirty) {
			t.Errorf("%s: read again %v, want %v", tc.name, dirty, tc.dirty)
		}
		if !slices.Equal(deleted, tc.deleted) {
			t.Errorf("%s: said to be gone %v, want %v", tc.name, deleted, tc.deleted)
		}
	}
}

// podEvent is an event of the kubelet about podinfo's first Pod.
func podEvent(name, note string) *unstructured.Unstructured {
	return longEvent(name, "Pod", "v1", podinfoPodA, "kubelet", note, "1")
}

// record writes ev into the fake cluster.
func record(t *testing.T, e *env, ev *unstructured.Unstructured) {
	t.Helper()
	events := schema.GroupVersionResource{Group: "events.k8s.io", Version: "v1", Resource: "events"}
	if _, err := e.client.Resource(events).Namespace(ev.GetNamespace()).Create(t.Context(), ev, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

// saysOn accepts a message that is the merged events of topic with note in one
// of them.
func saysOn(t *testing.T, topic, note string) func(sse, message) bool {
	t.Helper()
	return func(ev sse, m message) bool {
		if m.Topic != topic || m.Item == nil {
			return false
		}
		var l v1.EventList
		if err := json.Unmarshal(m.Item, &l); err != nil || l.Kind != v1.KindEventList || l.Scope != v1.EventScopeAll {
			t.Errorf("%s on %s is no list of merged events (%v): %s", ev.event, topic, err, m.Item)
			return false
		}
		return slices.ContainsFunc(l.Items, func(e v1.Event) bool { return e.Note == note })
	}
}

// TestANewEventOfAPodArrivesAtTheNextRefresh: and nothing arrives while no
// event is new, however often the events are read.
func TestANewEventOfAPodArrivesAtTheNextRefresh(t *testing.T) {
	// Scenario: A new event of a Pod
	// Fails when: an event of a Pod does not reach somebody who follows its app, or the same events are sent again at each refresh.
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll, soonRefreshed)
	c, first := follow(t, e, podinfoActivity)
	var start v1.EventList
	if err := json.Unmarshal(document(t, first[podinfoActivity]), &start); err != nil || kindsOf(start)["Pod"] == 0 {
		t.Fatalf("the first document holds no event of a Pod (%v): %+v", err, start)
	}
	c.quiet(t, "before a new event")
	record(t, e, podEvent("pulling", "the image is being pulled"))
	c.until(t, "a new event", func() {}, saysOn(t, podinfoActivity, "the image is being pulled"))
	c.quiet(t, "after the new event")
}

// TestTheActivityOfAnAppFollowsItsObjects: a change of the app, of an object of
// its inventory or of a Pod below one reads the events again, without waiting
// for a refresh.
func TestTheActivityOfAnAppFollowsItsObjects(t *testing.T) {
	// Requirement: The merged events of an app are a topic, read again when the app or an object below it changes.
	// Fails when: one of these changes leaves the events as they were until the next refresh.
	deployments := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	for _, tc := range []struct {
		name, topic     string
		gvr             schema.GroupVersionResource
		namespace, what string
	}{
		{"the instance", podinfoActivity, instancesGVR, "default", "podinfo"},
		{"a Deployment of the instance", podinfoActivity, deployments, "default", "podinfo-podinfo"},
		{"a Pod of the instance", podinfoActivity, podsGVR, "default", podinfoPodA},
		{"the package", podinfoPackActivity, packagesGVR, "pkg", "podinfo"},
		{"a Deployment of the package", podinfoPackActivity, deployments, "default", "podinfo-podinfo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, holdsPodinfo(t, loadF1(t)), readmodeltest.AllowAll, changesOnly)
			c, _ := follow(t, e, tc.topic)
			c.quiet(t, "while the portal starts to look at the objects")
			record(t, e, podEvent("pulling", "the image is being pulled"))
			c.quiet(t, "before a change")
			n := 0
			c.until(t, "a change", func() {
				n++
				updateObject(t, e, tc.gvr, tc.namespace, tc.what, func(u *unstructured.Unstructured) {
					a := u.GetAnnotations()
					if a == nil {
						a = map[string]string{}
					}
					a["example.com/touched"] = fmt.Sprint(n)
					u.SetAnnotations(a)
				})
			}, saysOn(t, tc.topic, "the image is being pulled"))
		})
	}
}

// eventReadings counts the lists of events about Pods that the cluster served:
// one for each reading of the merged events of podinfo.
func eventReadings(e *env) int {
	n := 0
	for _, a := range e.client.Actions() {
		if l, ok := a.(k8stesting.ListAction); ok && a.GetResource().Resource == "events" {
			if kind, _ := l.GetListRestrictions().Fields.RequiresExactMatch("regarding.kind"); kind == "Pod" {
				n++
			}
		}
	}
	return n
}

// TestTheEventsOfABusyAppAreReadSeldom: three people follow an app that changes
// all the time. Its events are read once in a pause for all of them, and what
// came last still arrives.
func TestTheEventsOfABusyAppAreReadSeldom(t *testing.T) {
	// Scenario: An app that changes all the time
	// Fails when: each change or each person costs a reading, or the last change within a pause is lost.
	const pause = 800 * time.Millisecond
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll, changesOnly, func(cfg *Config) { cfg.ActivityPause = pause })
	clients := make([]*client, 0, 3)
	for i := range 3 {
		e.principal = Principal{Identity: bob, Session: fmt.Sprintf("session-%d", i)}
		c, _ := follow(t, e, podinfoActivity)
		clients = append(clients, c)
	}
	for _, c := range clients {
		c.quiet(t, "while the portal starts to look at the objects")
	}
	before, start := eventReadings(e), time.Now()
	for n := range 20 {
		record(t, e, podEvent(fmt.Sprintf("pulling-%d", n), fmt.Sprintf("pull number %d", n)))
		updateObject(t, e, instancesGVR, "default", "podinfo", func(u *unstructured.Unstructured) {
			u.SetAnnotations(map[string]string{"example.com/touched": fmt.Sprint(n)})
		})
		time.Sleep(50 * time.Millisecond)
	}
	for i, c := range clients {
		c.until(t, fmt.Sprintf("the last event for client %d", i), func() {}, saysOn(t, podinfoActivity, "pull number 19"))
	}
	if got, most := eventReadings(e)-before, int(time.Since(start)/pause)+1; got > most {
		t.Errorf("the events were read %d times, want at most %d", got, most)
	}
}

// TestTheActivityOfAnAppNeedsItsReads: the merged events close as forbidden for
// somebody who may not read the app, or may not list events where it stands.
func TestTheActivityOfAnAppNeedsItsReads(t *testing.T) {
	// Scenario: A caller who may not list events
	// Fails when: the merged events open without one of the two rights, or need a third one.
	for name, tc := range map[string]struct {
		rule   readmodeltest.Rule
		closed bool
	}{
		"no events":    {readmodeltest.DenyResources("events"), true},
		"not the apps": {readmodeltest.DenyResources("moduleinstances", "modulepackages"), true},
		"both, and nothing else": {func(_ string, ra authorizationv1.ResourceAttributes) bool {
			switch ra.Resource {
			case "moduleinstances", "modulepackages":
				return ra.Verb == "get"
			case "events":
				return ra.Verb == "list"
			}
			return false
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, loadF1(t), tc.rule, changesOnly)
			_, first := follow(t, e, podinfoActivity, podinfoPackActivity)
			for topic, m := range first {
				if got := m.Code == v1.CodeForbidden && len(m.Items) == 0; got != tc.closed {
					t.Errorf("%s: code %q with %d documents, want closed as forbidden: %v", topic, m.Code, len(m.Items), tc.closed)
				}
			}
		})
	}
}

// TestEachFollowerGetsTheEventsTheyMayRead: two people follow the same app at
// the same time, and only the one who may read its Pods gets their events, at
// the start and when a new one comes.
func TestEachFollowerGetsTheEventsTheyMayRead(t *testing.T) {
	// Requirement: The merged events of an app are a topic, made for each subscriber.
	// Fails when: the document of one person is given to another.
	e := newEnv(t, loadF1(t), func(who string, ra authorizationv1.ResourceAttributes) bool {
		return who != alice.Username || ra.Resource != "pods"
	}, soonRefreshed)
	a, firstA := follow(t, e, podinfoActivity)
	e.principal = Principal{Identity: bob, Session: "session-bob"}
	b, firstB := follow(t, e, podinfoActivity)
	for who, m := range map[string]message{"alice": firstA[podinfoActivity], "bob": firstB[podinfoActivity]} {
		if got, want := bytes.Contains(document(t, m), []byte(podinfoPodA)), who == "bob"; got != want {
			t.Errorf("%s: the events name the Pod: %v, want %v", who, got, want)
		}
	}
	record(t, e, podEvent("pulling", "the image is being pulled"))
	b.until(t, "bob's new event", func() {}, saysOn(t, podinfoActivity, "the image is being pulled"))
	a.quiet(t, "alice, who may not read the Pods")
}

// TestTheActivityOfAnAppThatIsGone: an app that is not there reads as removed,
// and one that goes is said to be gone once.
func TestTheActivityOfAnAppThatIsGone(t *testing.T) {
	// Requirement: The merged events of an app are a topic.
	// Fails when: the topic of a missing app ends in an error, keeps the events of a deleted one, or repeats the news at each refresh.
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll, soonRefreshed)
	c, first := follow(t, e, podinfoActivity, "activity:package:pkg/nothing")
	removedRef := func(raw json.RawMessage) v1.ObjectRef {
		var r v1.Removed
		if err := json.Unmarshal(raw, &r); err != nil || r.Kind != v1.KindRemoved {
			t.Errorf("%s is no Removed document (%v)", raw, err)
		}
		return r.Ref
	}
	if m := first["activity:package:pkg/nothing"]; len(m.Items) != 1 {
		t.Errorf("a missing package: %d documents (code %q), want one", len(m.Items), m.Code)
	} else if ref := removedRef(m.Items[0]); ref.Kind != "ModulePackage" || ref.Name != "nothing" {
		t.Errorf("a missing package is named %+v", ref)
	}
	if err := e.client.Resource(instancesGVR).Namespace("default").Delete(t.Context(), "podinfo", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	m := c.next(t, func(ev sse, _ message) bool { return ev.event == stream.EventDelete })
	if ref := removedRef(m.Item); m.Topic != podinfoActivity || ref.Kind != kindModuleInstance || ref.Name != "podinfo" {
		t.Errorf("%s says that %+v is gone", m.Topic, ref)
	}
	c.quiet(t, "after the app is gone")
}

// TestOnlyAnAppHasAnActivityTopic: the names of the merged events of anything
// else are refused, as a name that is no topic.
func TestOnlyAnAppHasAnActivityTopic(t *testing.T) {
	// Scenario: Another object
	// Fails when: the stream opens for the merged events of something that is no app.
	ts := newHTTPServer(t, newEnv(t, loadF1(t), readmodeltest.AllowAll, changesOnly))
	for _, topic := range []string{
		"activity:platform", "activity:registration:default.backup-provider", "activity:instances", "activity:packages:pkg", "activity:" + podinfoActivity,
	} {
		_, res := openStream(t, ts, topic)
		if res == nil {
			t.Errorf("%s: the stream opened", topic)
			continue
		}
		expectProblem(t, *res, http.StatusBadRequest, v1.CodeBadRequest)
	}
}

// TestTheContractNamesTheNewTopics: the description of the stream names every
// form of topic that it serves.
func TestTheContractNamesTheNewTopics(t *testing.T) {
	// Requirements: The list of packages is a topic; The merged events of an app are a topic
	// Fails when: somebody who reads the contract does not learn that a topic exists.
	text, _ := lookup(loadOpenAPI(t).Paths["/clusters/{cluster}/stream"], "get", "description").(string)
	for _, want := range []string{"packages:<namespace>", "activity:"} {
		if !strings.Contains(text, want) {
			t.Errorf("the description of the stream does not name %q", want)
		}
	}
}

// TestTheTimesThatAreNotGiven: the contract and the documentation of the read API
// promise these.
func TestTheTimesThatAreNotGiven(t *testing.T) {
	var cfg Config
	cfg.defaultTimes()
	if cfg.Coalesce != 250*time.Millisecond || cfg.Refresh != 30*time.Second || cfg.ActivityPause != 5*time.Second {
		t.Errorf("the times are %v, %v and %v, want 250ms, 30s and 5s", cfg.Coalesce, cfg.Refresh, cfg.ActivityPause)
	}
	cfg = Config{Coalesce: 1, Refresh: 2, ActivityPause: 3}
	cfg.defaultTimes()
	if cfg.Coalesce != 1 || cfg.Refresh != 2 || cfg.ActivityPause != 3 {
		t.Errorf("times that are given were changed: %+v", cfg)
	}
}
