package stream

import (
	"errors"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestParseTopicAccepts(t *testing.T) {
	tests := []struct {
		in        string
		kind      Kind
		namespace string
		name      string
	}{
		{"platform", KindPlatform, "", ""},
		{"instances", KindInstances, "", ""},
		{"instances:team-a", KindInstances, "team-a", ""},
		{"packages", KindPackages, "", ""},
		{"packages:team-a", KindPackages, "team-a", ""},
		{"instance:apps/blog", KindInstance, "apps", "blog"},
		{"instance:apps/blog.v2", KindInstance, "apps", "blog.v2"},
		{"package:apps/stack", KindPackage, "apps", "stack"},
		{"registration:backup.k8up", KindRegistration, "", "backup.k8up"},
		{"events:instance:apps/blog", KindEvents, "", ""},
		{"events:platform", KindEvents, "", ""},
		{"activity:instance:apps/blog", KindActivity, "", ""},
		{"activity:instance:apps/blog.v2", KindActivity, "", ""},
		{"activity:package:apps/stack", KindActivity, "", ""},
		{"log:apps/blog-0/server", KindLog, "apps", "blog-0"},
		{"log:apps/blog-0/server/previous", KindLog, "apps", "blog-0"},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseTopic(tc.in)
			if err != nil {
				t.Fatalf("ParseTopic(%q) = %v", tc.in, err)
			}
			if got.Kind() != tc.kind || got.Namespace() != tc.namespace || got.Name() != tc.name {
				t.Errorf("ParseTopic(%q) = %+v", tc.in, got)
			}
			if got.String() != tc.in {
				t.Errorf("String() = %q, want %q", got.String(), tc.in)
			}
		})
	}
}

func TestParseTopicRefuses(t *testing.T) {
	for _, in := range []string{
		"",
		"platform:x",
		"pods:*",
		"instances:*",
		"instances:",
		"packages:*",
		"packages:",
		"packages:Apps",
		"packages:apps/stack",
		"instance:apps",
		"instance:apps/",
		"instance:/blog",
		"instance:Apps/blog",
		"instance:apps/blog/extra",
		"instance:apps/*",
		"registration:",
		"registration",
		"events",
		"events:",
		"events:instances",
		"events:packages",
		"events:packages:apps",
		"events:activity:instance:apps/blog",
		"events:events:platform",
		"events:log:apps/p/c",
		"activity",
		"activity:",
		"activity:platform",
		"activity:registration:backup.k8up",
		"activity:instances",
		"activity:instances:apps",
		"activity:packages",
		"activity:packages:apps",
		"activity:instance:apps",
		"activity:instance:apps/*",
		"activity:events:instance:apps/blog",
		"activity:activity:instance:apps/blog",
		"activity:log:apps/p/c",
		"log:apps/p",
		"log:apps/p/c/d",
		"log:apps/p/c/current",
		"log:apps/p/c/previous/x",
		"log:apps/p/Server",
		"Platform",
		" platform",
		"instance:" + strings.Repeat("a", 64) + "/blog",
		strings.Repeat("instances:", 100),
	} {
		t.Run(in, func(t *testing.T) {
			got, err := ParseTopic(in)
			if err == nil {
				t.Fatalf("ParseTopic(%q) = %v, want an error", in, got)
			}
			if _, ok := errors.AsType[*TopicError](err); !ok {
				t.Errorf("error %T is not a *TopicError", err)
			}
			if got != (Topic{}) {
				t.Errorf("a refused topic returned %+v", got)
			}
		})
	}
}

func TestTopicRef(t *testing.T) {
	ev, err := ParseTopic("events:instance:apps/blog")
	if err != nil {
		t.Fatal(err)
	}
	ref, ok := ev.Ref()
	if !ok || ref.Kind() != KindInstance || ref.Namespace() != "apps" || ref.Name() != "blog" {
		t.Errorf("Ref() = %+v, %v", ref, ok)
	}
	inst, _ := ParseTopic("instance:apps/blog")
	if _, ok := inst.Ref(); ok {
		t.Error("an instance topic has a ref")
	}
	logTopic, _ := ParseTopic("log:apps/blog-0/server")
	if logTopic.Container() != "server" || logTopic.Previous() {
		t.Errorf("Container() = %q, Previous() = %v", logTopic.Container(), logTopic.Previous())
	}
	prev, _ := ParseTopic("log:apps/blog-0/server/previous")
	if prev.Container() != "server" || !prev.Previous() || prev == logTopic {
		t.Errorf("previous topic = %+v, want container server, previous, distinct from the live topic", prev)
	}
}

// The merged events of an app name the app they are about, as its own events
// do, and the two are topics of their own.
func TestActivityTopicRef(t *testing.T) {
	// Scenario: A new event of a Pod
	// Fails when: a topic of merged events loses the kind, the namespace or the name of its app, or is the same topic as the app's own events.
	for in, want := range map[string]Kind{"instance:apps/blog": KindInstance, "package:apps/stack": KindPackage} {
		t.Run(in, func(t *testing.T) {
			activity, err := ParseTopic("activity:" + in)
			if err != nil {
				t.Fatal(err)
			}
			ref, ok := activity.Ref()
			if !ok || ref.Kind() != want || ref.String() != in {
				t.Errorf("Ref() = %v (%s), %v, want %s", ref, ref.Kind(), ok, in)
			}
			if own := mustTopic(t, "events:"+in); own == activity {
				t.Error("the merged events and the app's own events are one topic")
			}
		})
	}
}

// Only the two lists have a resource they list, each its own.
func TestListResource(t *testing.T) {
	// Requirement: The list of packages is a topic, under the list grant on ModulePackages alone.
	// Fails when: a list topic names another resource than the one it lists, or a topic that is no list names one.
	for k, want := range map[Kind]schema.GroupVersionResource{KindInstances: instancesGVR, KindPackages: packagesGVR} {
		if got, ok := ListResource(k); !ok || got != want {
			t.Errorf("ListResource(%s) = %v, %v, want %v", k, got, ok, want)
		}
	}
	for _, k := range []Kind{"", KindPlatform, KindInstance, KindPackage, KindRegistration, KindEvents, KindActivity, KindLog, "pods"} {
		if got, ok := ListResource(k); ok || !got.Empty() {
			t.Errorf("ListResource(%q) = %v, %v, want none", k, got, ok)
		}
	}
}

func TestTopicsAreComparable(t *testing.T) {
	a, _ := ParseTopic("instance:apps/blog")
	b, _ := ParseTopic("instance:apps/blog")
	set := map[Topic]int{a: 1}
	if set[b] != 1 {
		t.Error("equal topics are not equal map keys")
	}
}
