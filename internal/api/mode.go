package api

import (
	"fmt"
	"maps"
	"slices"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// Mode is where the portal runs. It decides what a document may carry, not
// what is read or for whom.
type Mode string

const (
	// ModeLocal serves one user with their own kubeconfig: controller text is
	// served as written, since the user's kubeconfig reads it with kubectl.
	ModeLocal Mode = "local"
	// ModeInCluster serves many users from one process: controller text is
	// omitted (omitControllerText).
	ModeInCluster Mode = "in-cluster"
)

func (m Mode) valid() bool { return m == ModeLocal || m == ModeInCluster }

// omitControllerText returns doc without the text the controller wrote: the
// message of every condition (a registration's included), reconcile state,
// history entry, prune decision and registration, the note of every event the controller
// reported (folding the events that leaves alike), the health message of an
// OPM object (kstatus copies its Ready message into it), and the condition,
// history and prune messages in the raw status of an OPM object. The names of
// the fields that keep an app from going back to an earlier version are left out
// too, in the document and in the raw status: the controller wrote them, and a
// key of a map can stand in one. Reasons, states,
// tone, meaning, next step, history outcomes and provider standings stay.
// The controller's kernel does not redact secret values it copies into that
// text, and the portal cannot tell a secret from other text, so in-cluster
// it serves none of it.
//
// Text other writers wrote stays (supervisor ruling on the scope of
// portal:D8:R5): the notes of events the kubelet or another controller
// reported, and the health message of a rendered workload, which kstatus
// takes from the API server's and the kubelet's state. They are not kernel
// diagnostics, and they carry the remediation a user needs (an image that
// cannot be pulled).
//
// It errors on a document type it does not know, so a new document cannot
// leave an in-cluster server with text this function never saw.
func omitControllerText(doc any) (any, error) {
	switch d := doc.(type) {
	case v1.InstanceList:
		for i := range d.Items {
			omitReconcile(&d.Items[i].Reconcile)
			omitPrune(d.Items[i].EffectivePrune)
		}
		return d, nil
	case v1.Instance:
		omitDetail(&d.Reconcile, d.Conditions, d.History, d.Components)
		omitPrune(d.EffectivePrune)
		omitPackageFields(d.Revisions)
		return d, nil
	case v1.PackageList:
		for i := range d.Items {
			omitReconcile(&d.Items[i].Reconcile)
			omitPrune(d.Items[i].EffectivePrune)
		}
		return d, nil
	case v1.Package:
		omitDetail(&d.Reconcile, d.Conditions, d.History, d.Components)
		omitPrune(d.EffectivePrune)
		return d, nil
	case v1.Platform:
		omitPlatform(&d)
		return d, nil
	case v1.EventList:
		d.Items = foldWithoutNotes(d.Items)
		return d, nil
	case v1.Graph:
		for i := range d.Nodes {
			omitGraphNode(&d.Nodes[i])
		}
		return d, nil
	case v1.Object:
		if d.Ref.Group == opmGroup {
			d.Object = withoutStatusMessages(d.Object)
		}
		return d, nil
	case v1.Removed:
		return d, nil
	case v1.Cluster:
		// The connection's names, the caller's username and the server
		// version: no text the controller wrote.
		return d, nil
	}
	return nil, fmt.Errorf("omitting controller text: unknown document type %T", doc)
}

// foldWithoutNotes drops the note of every event the controller reported
// (controllerReported) and folds the events left alike into one line, summing
// their counts and keeping the latest time seen. The read model folds on the
// note too (portal:D9:R3), so without the second fold a note that differs
// between events (the controller's Applied note counts resources) would leave
// rows that look the same, and their number would tell how many distinct
// notes were hidden. Another writer's events keep their notes, and fold
// only with events of the same note, as the read model folded them. Events
// stay newest first.
func foldWithoutNotes(items []v1.Event) []v1.Event {
	type key struct {
		typ, reason, note, controller, fieldPath string
		regarding                                v1.ObjectRef
	}
	at := map[key]int{}
	out := make([]v1.Event, 0, len(items))
	for i := range items {
		ev := items[i]
		if controllerReported(ev) {
			ev.Note = ""
		}
		k := key{ev.Type, ev.Reason, ev.Note, ev.ReportingController, ev.FieldPath, ev.Regarding}
		j, seen := at[k]
		if !seen {
			at[k] = len(out)
			out = append(out, ev)
			continue
		}
		out[j].Count += ev.Count
		if ev.LastSeen != nil && (out[j].LastSeen == nil || ev.LastSeen.After(*out[j].LastSeen)) {
			out[j].LastSeen = ev.LastSeen
		}
	}
	slices.SortStableFunc(out, func(x, y v1.Event) int { return newestFirst(x.LastSeen, y.LastSeen) })
	return out
}

// opmController is the reportingController the controller's event
// recorders write.
const opmController = "opm-controller"

// controllerReported reports whether the controller may have written ev's note:
// its reportingController is the controller's, or it names none and regards
// an OPM object, so its writer cannot be told and it is treated as the
// controller's.
func controllerReported(ev v1.Event) bool {
	switch ev.ReportingController {
	case opmController:
		return true
	case "":
		return ev.Regarding.Group == opmGroup
	}
	return false
}

// newestFirst orders two event times newest first, an event with no time
// last.
func newestFirst(x, y *time.Time) int {
	switch {
	case x == nil && y == nil:
		return 0
	case x == nil:
		return 1
	case y == nil:
		return -1
	}
	return y.Compare(*x)
}

// omitDetail omits the controller text of an instance's or package's record.
func omitDetail(r *v1.Reconcile, cs []v1.Condition, hs []v1.HistoryEntry, comps []v1.Component) {
	omitReconcile(r)
	omitConditions(cs)
	omitHistory(hs)
	omitComponents(comps)
}

func omitPlatform(p *v1.Platform) {
	omitReconcile(&p.Reconcile)
	omitConditions(p.Conditions)
	for i := range p.Registrations {
		r := &p.Registrations[i]
		r.Message, r.ActiveMessage = "", ""
		omitReconcile(&r.Reconcile)
		omitConditions(r.Conditions)
	}
}

func omitConditions(cs []v1.Condition) {
	for i := range cs {
		cs[i].Message = ""
	}
}

// omitReconcile drops the reconcile message whole: it is the deciding
// condition's message, or a sentence of the portal's whose meaning the
// state already carries.
func omitReconcile(r *v1.Reconcile) {
	r.Message = ""
	omitConditions(r.Notes)
}

// omitPrune drops the message about a wrong value of the prune annotation. The
// decision itself stays.
func omitPrune(e *v1.EffectivePrune) {
	if e != nil {
		e.Message = ""
	}
}

func omitPackageFields(rs []v1.Revision) {
	for i := range rs {
		rs[i].PackageFields = nil
	}
}

func omitHistory(hs []v1.HistoryEntry) {
	for i := range hs {
		hs[i].Message = ""
	}
}

// omitComponents drops the health message of every OPM inventory object. A
// workload's health message (a Pod waiting on an image) is the API server's
// and the kubelet's text, not the controller's, and stays.
func omitComponents(cs []v1.Component) {
	for i := range cs {
		for j := range cs[i].Objects {
			o := &cs[i].Objects[j]
			if o.Ref.Group == opmGroup && o.Health != nil {
				h := *o.Health
				h.Message = ""
				o.Health = &h
			}
		}
	}
}

func omitGraphNode(n *v1.GraphNode) {
	if r := n.Reconcile; r != nil {
		c := *r
		omitReconcile(&c)
		n.Reconcile = &c
	}
	if r := n.Registration; r != nil {
		c := *r
		c.Message, c.ActiveMessage = "", ""
		n.Registration = &c
	}
	if h := n.Health; h != nil && n.Ref != nil && n.Ref.Group == opmGroup {
		c := *h
		c.Message = ""
		n.Health = &c
	}
}

// withoutStatusMessages returns obj with the message of every entry of
// status.conditions and status.history and of status.prune, and the
// packageFields of every entry of status.revisions, removed, copying
// what it changes so the object it was given is left as it was.
func withoutStatusMessages(obj map[string]any) map[string]any {
	status, ok := obj["status"].(map[string]any)
	if !ok {
		return obj
	}
	status = maps.Clone(status)
	for list, field := range map[string]string{"conditions": "message", "history": "message", "revisions": "packageFields"} {
		if entries, ok := status[list].([]any); ok {
			status[list] = withoutField(entries, field)
		}
	}
	if prune, ok := status["prune"].(map[string]any); ok {
		prune = maps.Clone(prune)
		delete(prune, "message")
		status["prune"] = prune
	}
	obj = maps.Clone(obj)
	obj["status"] = status
	return obj
}

// withoutField returns a copy of entries in which no map has field.
func withoutField(entries []any, field string) []any {
	out := make([]any, len(entries))
	for i, e := range entries {
		if m, ok := e.(map[string]any); ok {
			m = maps.Clone(m)
			delete(m, field)
			e = m
		}
		out[i] = e
	}
	return out
}
