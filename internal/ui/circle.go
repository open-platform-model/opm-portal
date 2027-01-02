package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The circles are those of Loom's state.js: a ring, a line of seven points
// and a dot. The script writes its colors into style attributes, which the
// page policy forbids, so the server draws the same shapes and portal.css
// colors them by data-state.

// circleShape is one state of state.js: what it says, the seven points of
// its line, the widths, and the width of the gaps in its ring.
type circleShape struct {
	says      string
	line      [14]float64
	lineWidth float64
	dot       [3]float64 // the middle and the radius
	ringWidth float64
	ringGap   float64
}

// The states of a circle that the portal uses.
const (
	circleDone    = "done"
	circleWork    = "work"
	circleStopped = "stopped"
	circleError   = "error"
	circleUnknown = "unknown"
	circlePlanned = "planned"
)

var middle = [14]float64{12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12}

var circleShapes = map[string]circleShape{
	circlePlanned: {says: "Planned", line: middle, lineWidth: 0, dot: [3]float64{12, 12, 0}, ringWidth: 1.5},
	circleWork:    {says: "At work", line: middle, lineWidth: 7, dot: [3]float64{12, 12, 0}, ringWidth: 2},
	circleStopped: {says: "Stopped", line: [14]float64{8, 12, 9.3, 12, 10.6, 12, 12, 12, 13.3, 12, 14.6, 12, 16, 12}, lineWidth: 2.4, dot: [3]float64{12, 12, 0}, ringWidth: 2},
	circleDone:    {says: "Finished", line: [14]float64{7.8, 12.3, 8.8, 13.3, 9.8, 14.3, 10.8, 15.3, 12.6, 13.4, 14.4, 11.4, 16.2, 9.5}, lineWidth: 2, dot: [3]float64{12, 12, 0}, ringWidth: 2},
	circleError:   {says: "Something is wrong", line: [14]float64{12, 6.9, 12, 7.9, 12, 8.9, 12, 9.9, 12, 10.9, 12, 11.9, 12, 12.9}, lineWidth: 2.2, dot: [3]float64{12, 16.8, 1.25}, ringWidth: 2},
	circleUnknown: {says: "Not known", line: middle, lineWidth: 0, dot: [3]float64{12, 12, 0}, ringWidth: 1.8, ringGap: 3.08},
}

// circleView is one circle as the template "circle" draws it.
type circleView struct {
	State, Says string
	Size        int
	// Worded: a word beside it says the state, so a screen reader skips it.
	Worded            bool
	Line, LineWidth   string
	DotX, DotY, DotR  string
	RingWidth, Dashes string
}

// circle is the circle of state. A state it does not know is drawn as not
// known, never as fine.
func circle(state string, size int, worded bool) circleView {
	s, ok := circleShapes[state]
	if !ok {
		state, s = circleUnknown, circleShapes[circleUnknown]
	}
	v := circleView{
		State: state, Says: s.says, Size: size, Worded: worded,
		LineWidth: num(s.lineWidth), DotX: num(s.dot[0]), DotY: num(s.dot[1]), DotR: num(s.dot[2]), RingWidth: num(s.ringWidth),
	}
	if s.ringGap > 0 {
		// The ring has ten gaps, so a dash and a gap are a tenth of it.
		v.Dashes = fmt.Sprintf("%.3f %.3f", 2*math.Pi-s.ringGap, s.ringGap)
	}
	p := make([]string, len(s.line))
	for i, n := range s.line {
		p[i] = num(n)
	}
	v.Line = "M" + strings.Join(p[:2], " ") + "C" + strings.Join(p[2:8], " ") + "C" + strings.Join(p[8:], " ")
	return v
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// standing is one state in the words of the pages: its circle, its word, the
// value of the cluster as the title, and what else holds for it.
type standing struct {
	// Axis is controller or health, and Name the word of it.
	Axis, Name string
	Circle     string
	Word       string
	Title      string
	Notes      string
	// Flaps: a container crashes again and again, so it can be up now.
	Flaps bool
}

// axisWord is what one value of an axis is called and drawn as.
type axisWord struct {
	Value, Word, Circle string
}

// notKnown is the word for whatever the portal could not find out.
const notKnown = "Not known"

// controllerWords and healthWords are the values of the two axes in the order
// the pages list them. The controller says what it applied, health what runs,
// and the two are never made into one (portal:D3).
var (
	controllerWords = []axisWord{
		{stateFailed, stateFailed, circleError},
		{stateStalled, "Stuck", circleError},
		{saysUndoFailed, "Undo failed", circleError},
		{wordUnknown, notKnown, circleUnknown},
		{stateReconciling, "Applying", circleWork},
		{saysWaiting, "Waiting", circleWork},
		{saysDeleting, "Being deleted", circleWork},
		{stateSuspended, stateSuspended, circleStopped},
		{saysByNamespace, "Suspended by the namespace", circleStopped},
		{stateManaged, "By the CLI", circleDone},
		{stateApplied, stateApplied, circleDone},
	}
	healthWords = []axisWord{
		{healthDegraded, healthDegraded, circleError},
		{healthMissing, healthMissing, circleError},
		{wordUnknown, notKnown, circleUnknown},
		{healthProgressing, healthProgressing, circleWork},
		{healthHealthy, healthHealthy, circleDone},
	}
)

// What the controller says where its state alone would hide the cause. The
// pages have a word for each, and the read API has none of these values.
const (
	saysUndoFailed  = "UndoFailed"
	saysWaiting     = "Waiting"
	saysDeleting    = "Deleting"
	saysByNamespace = "SuspendedByNamespace"
)

// controllerSays is the value of controllerWords for a state. asked says that
// the object itself asks for its suspension: without that its namespace does.
func controllerSays(r v1.Reconcile, asked bool) string {
	switch {
	case r.State == stateFailed || r.State == stateStalled:
		return r.State
	case givenUp(r):
		return saysUndoFailed
	case waits(r):
		return saysWaiting
	case goesAway(r):
		return saysDeleting
	case r.State == stateSuspended && !asked:
		return saysByNamespace
	}
	return r.State
}

// wordOf is the word of value, or "Not known" with the value in its title.
func wordOf(words []axisWord, value string) (w axisWord, title string) {
	for _, w := range words {
		if w.Value == value {
			return w, value
		}
	}
	title = "The portal could not find it out"
	if value != "" {
		title = "The portal does not know the value " + value
	}
	return axisWord{Value: value, Word: notKnown, Circle: circleUnknown}, title
}

// controllerStanding is what the controller says it did with an app. asked is
// as for controllerSays.
func controllerStanding(r v1.Reconcile, asked bool) standing {
	says := controllerSays(r, asked)
	w, title := wordOf(controllerWords, says)
	switch {
	case says == saysUndoFailed:
		title = r.State + ", " + reasonUndoGivenUp
	case says != r.State:
		title = strings.TrimSuffix(r.State+", "+r.Reason, ", ")
	case r.State == stateFailed && r.Retrying:
		w.Word = "Failed, tries again"
	}
	return standing{Axis: "controller", Name: "Controller", Circle: w.Circle, Word: w.Word, Title: title}
}

// platformStanding is what the controller says it did with the Platform. That
// is in no namespace, so only itself can suspend it.
func platformStanding(r v1.Reconcile) standing { return controllerStanding(r, true) }

// healthStanding is what the portal sees running.
func healthStanding(h v1.Health) standing {
	w, title := wordOf(healthWords, h.State)
	var notes []string
	if h.Partial {
		notes = append(notes, "partial")
	}
	// Where nothing was counted nothing was polled, so there is nothing to
	// warn about.
	if !h.Live && h.State != "" && healthTotal(h.Counts) > 0 {
		notes = append(notes, "not live")
	}
	s := standing{Axis: "health", Name: "Health", Circle: w.Circle, Word: w.Word, Title: title, Notes: strings.Join(notes, ", ")}
	s.Flaps = flaps(h.State, h.Flapping)
	return s.of(h.Counts)
}

// flaps says whether the mark stands beside the state. It belongs to Degraded:
// beside Missing it would say something about what is not there.
func flaps(state string, flapping bool) bool { return flapping && state == healthDegraded }

// said is the word with what it leaves out, for a name that only a screen
// reader gets: the circle says it to the eye.
func (s standing) said() string {
	if s.Circle == circleUnknown && s.Word != notKnown {
		return s.Word + ", partial"
	}
	if s.Flaps {
		return s.Word + ", flapping"
	}
	return s.Word
}

// of is a health as far as the objects that it counts could be read: what was
// read is healthy, and what was not read can be anything.
func (s standing) of(c v1.HealthCounts) standing {
	if s.Circle == circleDone && leftOut(c) {
		s.Circle, s.Title = circleUnknown, "Some objects could not be read"
	}
	return s
}
