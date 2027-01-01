package ui

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The tabs Events, Logs and Conditions of an app. What is picked in them stands
// in the address, so a pick is a plain link that works without script.

// --- Events ---

// eventList is a list of events with its filters: the tab Events of an app and
// of a catalog.
type eventList struct {
	Form    filterForm
	Problem *v1.Problem
	Rows    []eventLine
	// Total counts the lines without a filter.
	Total int
	// LeftOut says what could not be read, empty for nothing.
	LeftOut string
	// Back leads to the recorded runs, which go further back.
	Back string
}

// eventLine is one event with the link that shows only those of its object.
type eventLine struct {
	v1.Event
	Object string
	Href   string
}

// Warning says that the event tells of something wrong.
func (e *eventLine) Warning() bool { return e.Type == eventWarning }

// Count says how many lines the list shows.
func (v *eventList) Count() string {
	if len(v.Form.Filters.Active) > 0 {
		return fmt.Sprintf("%d of %d", len(v.Rows), v.Total)
	}
	return countOf(v.Total, "line", "lines")
}

// eventTypes are the types of an event, in the words of Kubernetes.
var eventTypes = []string{eventWarning, eventNormal}

// resourceValue names an object in the address: group/Kind/namespace/name.
func resourceValue(r v1.ObjectRef) string {
	return r.Group + "/" + r.Kind + "/" + r.Namespace + "/" + r.Name
}

func parseResource(s string) v1.ObjectRef {
	parts := strings.SplitN(s, "/", 4)
	if len(parts) != 4 {
		return v1.ObjectRef{}
	}
	return v1.ObjectRef{Group: parts[0], Kind: parts[1], Namespace: parts[2], Name: parts[3]}
}

// eventChoice is one object of the feed with the lines about it.
type eventChoice struct {
	ref v1.ObjectRef
	n   int
}

// eventChoices counts the lines of items by the object that they are about, the
// app first and always there, the rest by kind and name. Only objects in
// lines that the reader may read are listed (portal:D14:R7).
func eventChoices(owner v1.ObjectRef, items []v1.Event) []eventChoice {
	out := []eventChoice{{ref: owner}}
	at := map[string]int{resourceValue(owner): 0}
	for i := range items {
		ref := items[i].Regarding
		key := resourceValue(ref)
		if _, ok := at[key]; !ok {
			at[key] = len(out)
			out = append(out, eventChoice{ref: ref})
		}
		out[at[key]].n++
	}
	slices.SortFunc(out[1:], func(a, b eventChoice) int {
		return strings.Compare(a.ref.Kind+"/"+a.ref.Namespace+"/"+a.ref.Name, b.ref.Kind+"/"+b.ref.Namespace+"/"+b.ref.Name)
	})
	return out
}

// eventLinesOf is the tab Events of an app. It filters the feed that the page
// has read, with no second read.
//
// The stream tells of the events of the app itself and not of those of its
// objects, so a line about an object comes in when the page is read again next.
func eventLinesOf(v *ownerView, q url.Values) *eventList {
	items, owner := v.Events.Items, v.ownerRef()
	resource := filterParam{Name: "resource", Label: "Resource", Any: "All of them", Values: []string{}, Text: map[string]string{}}
	groups, counts := map[string]string{}, map[string]int{}
	for i, c := range eventChoices(owner, items) {
		val := resourceValue(c.ref)
		resource.Values = append(resource.Values, val)
		counts[val] = c.n
		resource.Text[val] = c.ref.Kind + " " + c.ref.Name
		groups[val] = c.ref.Kind
		if c.ref.Namespace != "" && c.ref.Namespace != v.Namespace {
			resource.Text[val] = c.ref.Kind + " " + c.ref.Namespace + "/" + c.ref.Name
		}
		if i == 0 {
			resource.Text[val], groups[val] = "This "+v.Kind.Topic, ""
		}
	}
	view := filterView{Key: "app-events", Path: v.Base, Params: []filterParam{
		resource,
		{Name: "type", Label: "Type", Any: "Any type", Values: eventTypes},
		{Name: "reason", Label: "Reason", Place: placeChip},
	}}
	out := &eventList{Problem: v.Events.Problem, Back: v.Base}
	if v.Events.Partial {
		out.LeftOut = "Some objects are not readable for you, so their events are left out."
	}
	out.filter(parseFilters(&view, q), items, keepHidden(q, view.paramNames()...), formInput{
		Omit:   map[string]bool{"reason": true},
		Counts: map[string]map[string]int{resource.Name: counts},
		Groups: map[string]map[string]string{resource.Name: groups},
	})
	for i := range out.Rows {
		e := &out.Rows[i]
		e.Object = resource.Text[resourceValue(e.Regarding)]
		if resourceValue(e.Regarding) == resourceValue(owner) {
			e.Object = owner.Kind + " " + owner.Name
		}
		e.Href = linkWith(v.Base, q, resource.Name, resourceValue(e.Regarding))
	}
	return out
}

// filter keeps the events that f lets through, and makes the form with the
// counts of every line.
func (v *eventList) filter(f filters, items []v1.Event, hidden []hiddenField, in formInput) {
	v.Total = len(items)
	types := map[string]int{eventWarning: 0, eventNormal: 0}
	for i := range items {
		e := &items[i]
		types[e.Type]++
		if fits(f, "resource", resourceValue(e.Regarding)) && fits(f, "eresource", eventResource(e.Regarding)) && fits(f, "type", e.Type) && fits(f, "reason", e.Reason) {
			v.Rows = append(v.Rows, eventLine{Event: *e, Object: strings.TrimSpace(e.Regarding.Kind + " " + e.Regarding.Name)})
		}
	}
	if in.Counts == nil {
		in.Counts = map[string]map[string]int{}
	}
	in.Counts["type"] = types
	in.ShownID, in.ClearText = "events-shown", "Clear"
	v.Form = newChoiceForm(f, "Filter events", hidden, in)
}

// fits reports whether value is what the filter name asks for, or nothing is
// asked.
func fits(f filters, name, value string) bool {
	want := f.Values[name]
	return want == "" || want == value
}

// --- Logs ---

// logsTab is the tab Logs: the field that picks a container, and the log of the
// one that is picked.
type logsTab struct {
	Form filterForm
	// Pane is the picked container, nil when the app has no Pod.
	Pane *logPane
	Hint logHint
	// States are the states of a log; the page script shows the one that
	// holds.
	States []logStanding
}

// logStanding is one state of a log, by the name that the page script uses.
type logStanding struct {
	Is, Circle, Word string
}

var logStandings = []logStanding{
	{"connecting", circleWork, "Connecting"},
	{"live", circleWork, "Live"},
	{"ended", circleDone, "Ended"},
	{"lost", circleUnknown, "Not live"},
	{"gone", circleStopped, "The Pod is gone"},
	{"none", circlePlanned, "No log"},
}

// logHint says why the picked container has no log yet.
type logHint struct {
	Text string
	Href string
}

// noLogReasons are the reasons under which a container has not started, so
// there is no log yet.
var noLogReasons = []string{"ContainerCreating", "ErrImagePull", "ImagePullBackOff", "InvalidImageName", "CreateContainerConfigError", "Pending"}

const (
	crashLoop = "CrashLoopBackOff"

	hintNotStarted = "The container has not started, so there is no log yet."
	hintRestarting = "The container starts again and again. The log of its last run is under \"Before the restart\"."
)

// logsOf picks the container that the address names, else the first one of the
// first Pod, and lists every container below its Pod.
func logsOf(v *ownerView, q url.Values) *logsTab {
	panes := logPanes(v.Components)
	if len(panes) == 0 {
		return &logsTab{}
	}
	t := &logsTab{Pane: &panes[0], States: logStandings}
	pick := filterParam{Name: "log", Label: "Container", Values: []string{}, Text: map[string]string{}}
	groups := map[string]string{}
	for i := range panes {
		p := &panes[i]
		if p.ID == q.Get("log") {
			t.Pane = p
		}
		pick.Values = append(pick.Values, p.ID)
		pick.Text[p.ID], groups[p.ID] = p.Container+" in "+p.Pod, p.Pod
	}
	view := filterView{Key: "app-log", Path: v.Base, Params: []filterParam{pick}}
	f := parseFilters(&view, url.Values{"log": {t.Pane.ID}})
	t.Form = newChoiceForm(f, "Pick a container", keepHidden(q, "log"), formInput{
		Groups: map[string]map[string]string{"log": groups}, Required: map[string]bool{"log": true},
	})
	t.Hint = hintOf(t.Pane, v)
	return t
}

// hintOf is the line above a log that cannot be there yet. The reason is the
// one of the Pod, because a container has none of its own in the read API.
func hintOf(p *logPane, v *ownerView) logHint {
	events := v.Base + "?" + url.Values{"tab": {tabEvents}, "resource": {p.PodValue}}.Encode()
	switch {
	case p.Reason == crashLoop:
		return logHint{Text: hintRestarting, Href: events}
	case slices.Contains(noLogReasons, p.Reason):
		return logHint{Text: hintNotStarted, Href: events}
	}
	return logHint{}
}

// --- Conditions ---

// conditionTable is the conditions of the app or of one claim that it holds.
type conditionTable struct {
	// Of is app, or the name of the registration.
	Of   string
	Rows []conditionRow
	// Locked says why the conditions of a claim may not be read.
	Locked string
	// Problem: the Platform, which has the conditions of a claim, failed.
	Problem *v1.Problem
}

// Claim says that the table is about a claim.
func (t *conditionTable) Claim() bool { return t.Of != conditionsOfApp }

// conditionsOfApp names the table of the app itself.
const conditionsOfApp = "app"

// conditionRow is one condition with its sign.
type conditionRow struct {
	v1.Condition
	Circle string
}

// Next says what a person can do, where the condition is not as it should be.
func (c *conditionRow) Next() string {
	if c.Circle == circleDone {
		return ""
	}
	return c.NextStep
}

// toneCircles are the circles of the tones that the read API gives a
// condition. The status alone says nothing: Stalled=True is a fault.
var toneCircles = map[string]string{
	"normal": circleDone, "abnormal": circleError, "progressing": circleWork, "informational": circlePlanned,
}

func conditionRows(conds []v1.Condition) []conditionRow {
	out := make([]conditionRow, 0, len(conds))
	for i := range conds {
		out = append(out, conditionRow{Condition: conds[i], Circle: firstOf(toneCircles[conds[i].Tone], circleUnknown)})
	}
	return out
}

// conditionsOf lists the conditions of the app, then those of each claim.
func conditionsOf(v *ownerView) []conditionTable {
	out := make([]conditionTable, 0, 1+len(v.ProviderOf))
	out = append(out, conditionTable{Of: conditionsOfApp, Rows: conditionRows(v.Conditions)})
	for _, c := range v.ProviderOf {
		t := conditionTable{Of: c.Registration, Problem: v.plat.Problem}
		reg := v.plat.registration(c.Registration)
		switch {
		case c.Access != v1.AccessOK:
			t.Locked, t.Problem = accessText(c.Access), nil
		case v.plat.Locked:
			t.Locked = "Locked: you may not read the Platform, which has the conditions of a claim."
		case reg != nil:
			t.Rows = conditionRows(reg.Conditions)
		}
		out = append(out, t)
	}
	return out
}
