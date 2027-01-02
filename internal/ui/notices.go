package ui

import (
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// notice is a calm part of the Overview: something that a person should know
// about an app and that is no fault.
type notice struct {
	// About is what it tells of, and Circle its sign: empty for the two that
	// have a picture of their own.
	About, Circle string
	Title         string
	// Message is the message of the cluster, whole, and Says what it means.
	Message, Says string
	Next          string
	Reason        string
	Since         *time.Time
	// Show opens the object or the package that it is about; its Text is empty
	// for none.
	Show   link
	Events string
}

// What a notice can be about.
const (
	aboutChanged     = "changed"
	aboutSeenLate    = "seen-late"
	aboutNotCompared = "not-compared"
	aboutSuspended   = "suspended"
	aboutWaits       = "waits"
	aboutGoesAway    = "goes-away"
)

// suspendMark is the annotation with which a namespace suspends its apps.
const suspendMark = "opmodel.dev/suspend"

// notices lists what is no fault: why the controller does nothing now, then
// what it says about changes by hand. An app of the CLI has none, because the
// controller only records it, and of one that is being deleted only that counts.
func notices(v *ownerView, ln appLinks) []notice {
	var out []notice
	switch r := v.Reconcile; {
	case r.State == stateManaged:
		return nil
	case goesAway(r):
		return []notice{goesAwayNotice(v, ln)}
	case r.State == stateSuspended:
		out = append(out, suspendedNotice(v))
	case waits(r):
		out = append(out, waitsNotice(v))
	}
	if n, ok := driftNotice(v, ln); ok {
		out = append(out, n)
	}
	for i := range out {
		out[i].Events = ln.events()
	}
	return out
}

// suspendedNotice says who suspends the app, and so what has to go before it
// goes on.
func suspendedNotice(v *ownerView) notice {
	r := v.Reconcile
	n := notice{
		About: aboutSuspended, Circle: circleStopped, Title: "This app is suspended",
		Says: "The controller applies nothing and puts nothing back. What runs goes on running.",
		Next: "To resume, set spec.suspend to false.",
	}
	// Until the controller has looked, its last word is about something else.
	if r.Reason == stateSuspended {
		n.Message, n.Reason, n.Since = r.Message, r.Reason, r.Since
	}
	switch {
	case !v.Suspended:
		n.Title = "The namespace " + v.Namespace + " suspends this app"
		n.Next = "To resume, take the annotation " + suspendMark + " off the namespace " + v.Namespace + "."
	case strings.Contains(r.Message, suspendMark):
		n.Next = "To resume, both have to go: set spec.suspend to false, and take the annotation " + suspendMark + " off the namespace " + v.Namespace + "."
	case r.Message == "":
		// In-cluster the message is left out, and only it names both.
		n.Next = "To resume, set spec.suspend to false. Where the namespace " + v.Namespace + " has the annotation " + suspendMark + ", take that off too."
	}
	return n
}

// goesAwayNotice says that the app is being deleted, and so why objects of it
// are missing.
func goesAwayNotice(v *ownerView, ln appLinks) notice {
	r := v.Reconcile
	return notice{
		About: aboutGoesAway, Circle: circleWork, Title: "This app is being deleted", Message: r.Message, Reason: r.Reason, Since: r.Since,
		Says:   "The controller deletes its objects and waits until they are gone. An object that is missing now is no fault.",
		Next:   "Nothing, unless it takes long. Then look at the objects that are still there: a finalizer can hold one.",
		Events: ln.events(),
	}
}

// waitsNotice names the package that this one waits for, when the message
// names one of those that it depends on.
func waitsNotice(v *ownerView) notice {
	r := v.Reconcile
	n := notice{
		About: aboutWaits, Circle: circleWork, Title: "It waits for another package", Message: r.Message, Reason: r.Reason, Since: r.Since,
		Says: "It goes on by itself as soon as that package is ready. What is installed already goes on running.",
		Next: "Look at the packages that it depends on. When one of them is not there, install it or correct its name in spec.dependsOn.",
	}
	if v.Package == nil {
		return n
	}
	first := len(r.Message)
	for _, d := range v.Package.DependsOn {
		ns := firstOf(d.Namespace, v.Namespace)
		at := placeOf(r.Message, ns+"/"+d.Name)
		if at < 0 || at >= first {
			continue
		}
		first = at
		n.Title = "It waits for the package " + d.Name
		n.Next = "Look at that package. When it is not there, install it or correct its name in spec.dependsOn."
		n.Show = link{Text: "Open " + d.Name, Href: packageKind.base(ns, d.Name)}
	}
	return n
}

// driftNotice tells what the controller says about changes by hand, when it
// says something and did not give up: that is a trouble.
func driftNotice(v *ownerView, ln appLinks) (n notice, ok bool) {
	c := driftOf(v.Reconcile)
	if c == nil || givenUp(v.Reconcile) {
		return n, false
	}
	n = notice{Message: c.Message, Next: c.NextStep, Reason: c.Reason, Since: c.LastTransitionTime}
	switch c.Status {
	case conditionTrue:
		n.About, n.Title = aboutChanged, "An object was changed by hand"
		n.Next = "To keep the change, set it in the app, because a later apply can put it back. " +
			"With spec.rollout.driftCorrection set to Undo, the controller puts such changes back by itself."
		if v.Reconcile.State == stateSuspended {
			n.Next += " While the app is suspended, it puts nothing back."
		}
		n.Show = shownObject(v, c.Message, ln)
	case conditionFalse:
		n.About, n.Title = aboutSeenLate, "Changes by hand are seen late"
	default:
		n.About, n.Circle, n.Title = aboutNotCompared, circleUnknown, "It is not known whether an object was changed"
	}
	return n, true
}

// The values of the status of a condition.
const (
	conditionTrue  = "True"
	conditionFalse = "False"
)

// reasonUndoGivenUp is the reason of a change by hand that the controller
// could not put back.
const reasonUndoGivenUp = "DriftUndoGivenUp"

// driftOf is what the controller says about changes by hand, or nil. For an
// app of the CLI an old word of the controller does not hold.
func driftOf(r v1.Reconcile) *v1.Condition {
	if r.State == stateManaged {
		return nil
	}
	for i := range r.Notes {
		if r.Notes[i].Type == "Drifted" {
			return &r.Notes[i]
		}
	}
	return nil
}

// changedByHand says that an object differs from what the controller applied.
func changedByHand(r v1.Reconcile) bool {
	c := driftOf(r)
	return c != nil && c.Status == conditionTrue
}

// notCompared says that the controller could not find out whether an object
// differs from what it applied.
func notCompared(r v1.Reconcile) bool {
	c := driftOf(r)
	return c != nil && c.Status != conditionTrue && c.Status != conditionFalse
}

// givenUp says that the controller does not put such a change back any more.
func givenUp(r v1.Reconcile) bool { return changedByHand(r) && driftOf(r).Reason == reasonUndoGivenUp }

// waits says that a package waits for another one.
func waits(r v1.Reconcile) bool {
	return r.State == stateReconciling && (r.Reason == "DependenciesNotReady" || r.Reason == "DependencyNotHealthy")
}

// goesAway says that an app is being deleted and that nothing holds that up. A
// deletion that does not end is Stalled.
func goesAway(r v1.Reconcile) bool {
	return r.State == stateReconciling && r.Reason == "DeletionInProgress"
}

// shownObject opens the first object of the app that message names, as `Kind
// namespace/name`. The message is never taken apart: its words can change.
func shownObject(v *ownerView, message string, ln appLinks) link {
	var out link
	first := len(message)
	for i := range v.Components {
		for j := range v.Components[i].Objects {
			ref := v.Components[i].Objects[j].Ref
			name := ref.Name
			if ref.Namespace != "" {
				name = ref.Namespace + "/" + name
			}
			if at := placeOf(message, ref.Kind+" "+name); at >= 0 && at < first {
				first, out = at, link{Text: "Show the " + ref.Kind, Href: ln.node(objectNodeID(ref))}
			}
		}
	}
	return out
}

// placeOf is where text names the object name whole, or -1: a longer name that
// holds it is another object.
func placeOf(text, name string) int {
	for from := 0; ; {
		at := strings.Index(text[from:], name)
		if at < 0 {
			return -1
		}
		at += from
		rest := text[at+len(name):]
		// A dot can be a part of a name, or end the sentence.
		rest = strings.TrimLeft(rest, ".")
		if (at == 0 || !inName(text[at-1])) && (rest == "" || !inName(rest[0])) {
			return at
		}
		from = at + 1
	}
}

// inName says that b can stand in the name of an object.
func inName(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '.' || b == '/' || b == '_'
}
