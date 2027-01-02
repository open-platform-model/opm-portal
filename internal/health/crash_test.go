package health

import (
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ended is a container state of a run that took length and ended five
// seconds before captureTime.
func ended(code int64, length time.Duration) map[string]any {
	end := captureTime.Add(-5 * time.Second)
	return map[string]any{"terminated": map[string]any{
		"exitCode": code, "reason": "Error",
		"startedAt": end.Add(-length).Format(time.RFC3339), "finishedAt": end.Format(time.RFC3339),
	}}
}

// running is a container state that began ago before captureTime.
func running(ago time.Duration) map[string]any {
	return map[string]any{"running": map[string]any{"startedAt": captureTime.Add(-ago).Format(time.RFC3339)}}
}

// crashingPod is a Pod of a Deployment that runs, with one container.
func crashingPod(field string, restarts int64, state, last map[string]any) *unstructured.Unstructured {
	cs := map[string]any{"name": "app", "restartCount": restarts, "state": state}
	if last != nil {
		cs["lastState"] = last
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": "p", "namespace": "ns"},
		"spec":     map[string]any{"restartPolicy": "Always"},
		"status": map[string]any{
			"phase":      "Running",
			"conditions": []any{map[string]any{"type": "Ready", "status": "True"}},
			field:        []any{cs},
		},
	}}
}

// TestObject_ACrashLoopStaysOne: the kubelet says CrashLoopBackOff only for a
// part of the time. In the rest the container stands as ended, or it runs for a
// few seconds, and the Pod is no better for it.
func TestObject_ACrashLoopStaysOne(t *testing.T) {
	const s = time.Second
	short := ended(3, 12*s)
	for _, tt := range []struct {
		name  string
		pod   *unstructured.Unstructured
		loops bool
	}{
		{"it has ended and waits", crashingPod("containerStatuses", 4, short, nil), true},
		{"it runs again for a moment", crashingPod("containerStatuses", 4, running(3*s), short), true},
		{"it is being started", crashingPod("containerStatuses", 4, map[string]any{"waiting": map[string]any{"reason": "ContainerCreating"}}, short), true},
		{"an init container", crashingPod("initContainerStatuses", 2, short, nil), true},
		{"almost ten minutes", crashingPod("containerStatuses", 4, running(steadyAfter-s), short), true},
		{"ten minutes", crashingPod("containerStatuses", 4, running(steadyAfter), short), false},
		{"it crashed once", crashingPod("containerStatuses", 1, running(3*s), short), false},
		{"it ran for a day before it crashed", crashingPod("containerStatuses", 9, running(3*s), ended(137, 24*time.Hour)), false},
		{"it ends well each time, and should not end", crashingPod("containerStatuses", 4, ended(0, 12*s), nil), true},
		{"an init container that got through", crashingPod("initContainerStatuses", 4, ended(0, 12*s), short), false},
		{"restarts without an end", crashingPod("containerStatuses", 4, running(3*s), nil), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Object(tt.pod, captureTime)
			if loops := got.State == Degraded && got.Reason == reasonCrashLoop; loops != tt.loops || got.Flapping() != tt.loops {
				t.Fatalf("got %s/%s (%s), want a crash loop: %v", got.State, got.Reason, got.Message, tt.loops)
			}
		})
	}

	got := Object(crashingPod("containerStatuses", 4, running(3*s), short), captureTime)
	if want := "Pod p container app runs since " + captureTime.Add(-3*s).UTC().Format(time.TimeOnly) + " UTC. It was started again 4 times, and the last time it ended with exit code 3 (Error)"; got.Message != want {
		t.Errorf("message %q, want %q", got.Message, want)
	}
	if got := Object(crashingPod("containerStatuses", 4, short, nil), captureTime); !strings.HasPrefix(got.Message, "Pod p container app does not run now. It was started again 4 times") {
		t.Errorf("message %q does not say that it is down", got.Message)
	}
	waits := map[string]any{"waiting": map[string]any{"reason": reasonCrashLoop, "message": "back-off 20s"}}
	if got := Object(crashingPod("containerStatuses", 1, waits, short), captureTime); got.Message != "Pod p container app is waiting: CrashLoopBackOff: back-off 20s. It was started again once, and the last time it ended with exit code 3 (Error)" {
		t.Errorf("message %q does not say how it ended", got.Message)
	}
	leaving := crashingPod("containerStatuses", 4, running(3*s), short)
	leaving.SetDeletionTimestamp(&metav1.Time{Time: captureTime})
	if got := Object(leaving, captureTime); got.Reason == reasonCrashLoop {
		t.Errorf("a Pod that is being deleted reads %s (%s)", got.State, got.Message)
	}
}

// unplacedPod waits since age for a node.
func unplacedPod(age time.Duration) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": "p", "namespace": "ns"},
		"status": map[string]any{
			"phase": "Pending",
			"conditions": []any{map[string]any{
				"type": "PodScheduled", "status": "False", "reason": "Unschedulable", "message": "0/3 nodes are available",
			}},
		},
	}}
	u.SetCreationTimestamp(metav1.NewTime(captureTime.Add(-age)))
	return u
}

// TestEvaluate_TheWorkloadOfABrokenPod: what makes a Pod degraded by the Pod
// rule makes its workload degraded too, with the same words, and the app.
func TestEvaluate_TheWorkloadOfABrokenPod(t *testing.T) {
	for _, tt := range []struct {
		name   string
		pod    *unstructured.Unstructured
		want   State
		reason string
		says   string
	}{
		{"between two crashes", crashingPod("containerStatuses", 4, running(3*time.Second), ended(3, time.Second)), Degraded, reasonCrashLoop, "exit code 3"},
		{"no node takes it", unplacedPod(time.Minute), Degraded, reasonUnschedulable, "0/3 nodes are available"},
		{"it just asked for a node", unplacedPod(unscheduledFor - time.Second), Healthy, "Current", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := inputFromCapture(t, "mi-podinfo-healthy.yaml", "objects-podinfo-phase3-healthy.yaml")
			var owner *unstructured.Unstructured
			for i := range in.Entries {
				if in.Entries[i].Ref.Kind == "Deployment" {
					owner = in.Entries[i].Object
				}
			}
			isController := true
			tt.pod.SetOwnerReferences([]metav1.OwnerReference{{Kind: "Deployment", Name: owner.GetName(), UID: owner.GetUID(), Controller: &isController}})
			in.Children = append(in.Children, tt.pod)

			got := Evaluate(in)
			if got.Instance.State != tt.want {
				t.Fatalf("the app is %s, want %s", got.Instance.State, tt.want)
			}
			for i := range got.Objects {
				if o := &got.Objects[i]; o.Ref.Kind == "Deployment" && (o.Health.Reason != tt.reason || !strings.Contains(o.Health.Message, tt.says)) {
					t.Errorf("the Deployment says %s: %q", o.Health.Reason, o.Health.Message)
				}
			}
		})
	}
}
