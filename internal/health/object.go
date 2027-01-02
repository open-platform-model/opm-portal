// Package health derives the two status axes the portal shows side by side
// (portal:D3): workload health, computed from live objects, and applied state,
// read from the controller's conditions. Every function is pure: it evaluates
// the objects it is handed and reads nothing from a cluster.
package health

import (
	"fmt"
	"time"

	"github.com/fluxcd/cli-utils/pkg/kstatus/status"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// State is the workload health of an object, a component or an instance.
type State string

// Health states. The roll-up orders them Degraded, Missing, Progressing,
// Unknown, Healthy, worst first.
const (
	Healthy     State = "Healthy"
	Progressing State = "Progressing"
	Degraded    State = "Degraded"
	Missing     State = "Missing"
	Unknown     State = "Unknown"
)

// rank orders states for the worst-of roll-up: a higher rank is worse.
func (s State) rank() int {
	switch s {
	case Degraded:
		return 4
	case Missing:
		return 3
	case Progressing:
		return 2
	case Unknown:
		return 1
	case Healthy:
		return 0
	default:
		return 1
	}
}

// worse reports whether s is worse than other.
func (s State) worse(other State) bool {
	return s.rank() > other.rank()
}

// Worst returns the worse of two states in the roll-up order, so callers
// grouping summaries roll them up the same way.
func Worst(a, b State) State {
	if b.worse(a) {
		return b
	}
	return a
}

// ObjectHealth is one object's health and what decided it.
type ObjectHealth struct {
	State State
	// Reason is a short machine-readable cause: a kstatus status or a
	// container waiting reason.
	Reason  string
	Message string
}

// Flapping says that the state comes from a container that crashes again and
// again: it can be up at this moment, and will probably fall again.
func (h ObjectHealth) Flapping() bool { return h.State == Degraded && h.Reason == reasonCrashLoop }

// brokenWaitingReasons are the container waiting reasons that mark a Pod
// Degraded at once. The capture showed an image-pull failure stays
// InProgress under kstatus until the progress deadline, about ten minutes,
// so these reasons are read directly (portal:D3:R2).
var brokenWaitingReasons = map[string]bool{
	"ErrImagePull":               true,
	"ImagePullBackOff":           true,
	"CrashLoopBackOff":           true,
	"CreateContainerConfigError": true,
	"InvalidImageName":           true,
}

// What the Pod rule gives as the reason where the kubelet names none. The
// first is its own word for a container that it starts again and again, which
// it does not say all the time; the second is the scheduler's.
const (
	reasonCrashLoop     = "CrashLoopBackOff"
	reasonUnschedulable = "Unschedulable"
)

const (
	// crashLoopRestarts is how often a container has to be started again before
	// its crashes count as a loop. One crash can be a dependency that came late.
	crashLoopRestarts = 2
	// steadyAfter is how long a container has to run before its crashes are
	// over. The kubelet forgets its back-off after the same time.
	steadyAfter = 10 * time.Minute
	// unscheduledFor is how long a Pod may wait for a node before it counts as
	// broken, the same time as in kstatus.
	unscheduledFor = 15 * time.Second
)

// Object computes one object's health at the time now: the Pod rule for a Pod
// that cannot run, and the standard Kubernetes status rules (kstatus) otherwise.
func Object(u *unstructured.Unstructured, now time.Time) ObjectHealth {
	if u == nil {
		return ObjectHealth{State: Missing, Reason: string(status.NotFoundStatus), Message: "object not found"}
	}
	if broken, ok := brokenPod(u, now); ok {
		return broken
	}
	res, err := status.Compute(u)
	if err != nil {
		return ObjectHealth{State: Unknown, Reason: string(status.UnknownStatus), Message: fmt.Sprintf("computing status: %v", err)}
	}
	return ObjectHealth{State: fromKstatus(res.Status), Reason: string(res.Status), Message: res.Message}
}

func fromKstatus(s status.Status) State {
	switch s {
	case status.CurrentStatus:
		return Healthy
	case status.InProgressStatus, status.TerminatingStatus:
		return Progressing
	case status.FailedStatus:
		return Degraded
	case status.NotFoundStatus:
		return Missing
	case status.UnknownStatus:
		return Unknown
	default:
		return Unknown
	}
}

// brokenPod applies the Pod rule. It returns false for anything that is not a
// Pod with a container (or init container) that waits on a broken reason or
// crashes again and again, or a Pod that no node takes.
func brokenPod(u *unstructured.Unstructured, now time.Time) (ObjectHealth, bool) {
	if u.GetAPIVersion() != "v1" || u.GetKind() != "Pod" {
		return ObjectHealth{}, false
	}
	containers := containerStatuses(u)
	for _, c := range containers {
		cs := c.status
		reason := stringAt(cs, "state", "waiting", "reason")
		if !brokenWaitingReasons[reason] {
			continue
		}
		message := fmt.Sprintf("Pod %s container %s is waiting: %s", u.GetName(), stringAt(cs, "name"), reason)
		if msg := stringAt(cs, "state", "waiting", "message"); msg != "" {
			message += ": " + msg
		}
		if reason == reasonCrashLoop {
			if end, ok := lastCrash(c); ok {
				message += ". It " + end.String()
			}
		}
		return ObjectHealth{State: Degraded, Reason: reason, Message: message}, true
	}
	if u.GetDeletionTimestamp() != nil {
		// What ends now was told to end.
		return ObjectHealth{}, false
	}
	for _, c := range containers {
		if end, ok := crashLoop(c, now); ok {
			return ObjectHealth{State: Degraded, Reason: reasonCrashLoop, Message: fmt.Sprintf("Pod %s container %s %s. It %s", u.GetName(), stringAt(c.status, "name"), runsSince(c.status), end)}, true
		}
	}
	return unschedulable(u, now)
}

// containerStatus is the status of one container.
type containerStatus struct {
	status map[string]any
	// stays: it is meant to run on, so that every end of it is a crash, also
	// one with exit code 0, as after a failed liveness probe.
	stays bool
}

// containerStatuses returns the status of each init container, then of each
// container. A malformed one is skipped.
func containerStatuses(u *unstructured.Unstructured) []containerStatus {
	always := stringAt(u.Object, "spec", "restartPolicy") == "Always"
	var out []containerStatus
	for _, field := range []string{"initContainerStatuses", "containerStatuses"} {
		statuses, _, err := unstructured.NestedSlice(u.Object, "status", field)
		if err != nil {
			continue
		}
		for _, raw := range statuses {
			if cs, ok := raw.(map[string]any); ok {
				out = append(out, containerStatus{status: cs, stays: always && field == "containerStatuses"})
			}
		}
	}
	return out
}

// crash is how a container ended that crashes again and again.
type crash struct {
	restarts, code int64
	reason, text   string
}

// crashLoop reports a container that crashes again and again, and how it ended
// the last time. The kubelet says CrashLoopBackOff only for a part of the time:
// between two starts the container can stand as ended, and while it runs it
// looks well. So the restarts and the last end are read too. It is over once the
// container has run for steadyAfter, and a crash after such a run begins anew.
func crashLoop(c containerStatus, now time.Time) (crash, bool) {
	last, ok := lastCrash(c)
	if !ok || last.restarts < crashLoopRestarts {
		return crash{}, false
	}
	if since, runs := timeAt(c.status, "state", "running", "startedAt"); runs && now.Sub(since) >= steadyAfter {
		return crash{}, false
	}
	end := lastEnd(c.status)
	began, hasBegin := timeAt(end, "startedAt")
	ended, hasEnd := timeAt(end, "finishedAt")
	if hasBegin && hasEnd && ended.Sub(began) >= steadyAfter {
		return crash{}, false
	}
	return last, true
}

// lastCrash is how the container ended the last time, when that was a crash.
func lastCrash(c containerStatus) (crash, bool) {
	restarts, _, err := unstructured.NestedInt64(c.status, "restartCount")
	if err != nil || restarts < 1 {
		return crash{}, false
	}
	end := lastEnd(c.status)
	code, found, err := unstructured.NestedInt64(end, "exitCode")
	if err != nil || !found || code == 0 && !c.stays {
		return crash{}, false
	}
	return crash{restarts: restarts, code: code, reason: stringAt(end, "reason"), text: stringAt(end, "message")}, true
}

// runsSince says whether the container is up at this moment. The time of day is
// enough, because nothing that ran longer than steadyAfter is told like this.
func runsSince(cs map[string]any) string {
	if since, runs := timeAt(cs, "state", "running", "startedAt"); runs {
		return "runs since " + since.UTC().Format(time.TimeOnly) + " UTC"
	}
	return "does not run now"
}

// lastEnd is how the container ended: now, when it does not run, else the time
// before. It is nil for one that never ended.
func lastEnd(cs map[string]any) map[string]any {
	for _, field := range []string{"state", "lastState"} {
		if end, found, err := unstructured.NestedMap(cs, field, "terminated"); err == nil && found {
			return end
		}
	}
	return nil
}

// String says how often the container was started again and how it ended.
func (c crash) String() string {
	s := fmt.Sprintf("was started again %s, and the last time it ended with exit code %d", times(c.restarts), c.code)
	if c.reason != "" {
		s += " (" + c.reason + ")"
	}
	if c.text != "" {
		s += ": " + c.text
	}
	return s
}

func times(n int64) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// unschedulable reports a Pod that no node takes, with the words of the
// scheduler. Nothing runs of it, and the workload above it says only that it
// waits, until its progress deadline.
func unschedulable(u *unstructured.Unstructured, now time.Time) (ObjectHealth, bool) {
	c, ok := conditions(u)["PodScheduled"]
	if !ok || c.Status != metav1.ConditionFalse || c.Reason != reasonUnschedulable || now.Sub(u.GetCreationTimestamp().Time) < unscheduledFor {
		return ObjectHealth{}, false
	}
	return ObjectHealth{State: Degraded, Reason: reasonUnschedulable, Message: fmt.Sprintf("Pod %s has no node: %s", u.GetName(), c.Message)}, true
}

// timeAt returns the time at the field path; ok is false when there is none.
func timeAt(obj map[string]any, fields ...string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, stringAt(obj, fields...))
	return t, err == nil
}

// stringAt returns the string at the field path, or "" when the path is
// absent or holds something other than a string.
func stringAt(obj map[string]any, fields ...string) string {
	v, found, err := unstructured.NestedString(obj, fields...)
	if err != nil || !found {
		return ""
	}
	return v
}
