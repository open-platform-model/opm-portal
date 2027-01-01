package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// trouble is one thing that is wrong with an app. Title is the sentence of a
// reason that the portal knows; without one Reason stands as the cluster
// wrote it, and Said where there is no reason at all.
type trouble struct {
	// By is the state that it is about: controller, health or claim.
	By     string
	Title  string
	Reason string
	Said   string
	// Next is what a person can do about it, where the portal knows that.
	Next string
	// Message is the message of the cluster, whole.
	Message string
	Notes   []string
	Since   *time.Time
	// Show opens the object that is the cause; its Text is empty for none.
	Show   link
	Events string
}

// claimRefused is the sentence of a refused claim.
const claimRefused = "The claim of a provider was refused"

// troubles lists what is wrong with an app: what the controller could not do,
// then what does not run, then each claim that was refused. It is empty for an
// app that is fine, on its way or not known.
func troubles(v *ownerView, g *v1.Graph, ln appLinks) []trouble {
	var out []trouble
	if r := v.Reconcile; r.State == stateFailed || r.State == stateStalled {
		out = append(out, controllerTrouble(v, g, ln))
	}
	if v.Health.State == healthDegraded || v.Health.State == healthMissing {
		out = append(out, healthTrouble(v, g, ln))
	}
	for _, c := range v.ProviderOf {
		if c.Access == v1.AccessOK && c.Verdict == verdictRefused {
			out = append(out, claimTrouble(v, g, c, ln))
		}
	}
	for i := range out {
		out[i].Events = ln.events()
	}
	return out
}

// controllerTrouble tells what the controller wrote about a run that failed.
func controllerTrouble(v *ownerView, g *v1.Graph, ln appLinks) trouble {
	r := v.Reconcile
	t := trouble{By: "controller", Reason: r.Reason, Message: r.Message, Since: r.Since}
	for i := range v.Conditions {
		if c := &v.Conditions[i]; r.Reason != "" && c.Reason == r.Reason && c.Title != "" {
			t.Title, t.Next = c.Title, c.NextStep
			break
		}
	}
	if r.Reason == "" {
		t.Said = "The controller could not apply it"
		t.Notes = append(t.Notes, "The controller gives no reason.")
	}
	if n := failedRun(v.History); n > 1 {
		t.Notes = append(t.Notes, "It failed on the last "+attempts(n)+".")
	}
	if r.Retrying {
		again := "The controller tries again"
		// Only a source that is not ready is tried again at the interval
		// of the package.
		if v.Package != nil && v.Package.Interval != "" && r.Reason == reasonSourceNotReady {
			again += " every " + humanInterval(v.Package.Interval)
		}
		t.Notes = append(t.Notes, again+".")
	}
	if src := sourceNode(g); src != nil && src.Ref != nil && r.Reason == reasonSourceNotReady {
		t.Show = link{Text: "Show the " + src.Ref.Kind, Href: ln.node(src.ID, "")}
	}
	return t
}

// reasonSourceNotReady is the reason of a package whose source has nothing.
const reasonSourceNotReady = "SourceNotReady"

// cause is an object whose health is not good.
type cause struct {
	ref       v1.ObjectRef
	component string
	health    v1.ObjectHealth
	// podsUnread: the Pods below it could not be read.
	podsUnread bool
	// siblings are the other Pods below the same object.
	siblings []v1.RuntimeChild
	depth    int
}

// before orders the causes: a Pod that is degraded first, because what stands
// above it is degraded only through it, then the lower of two objects, and
// what is missing last. Of two that are alike, one that the portal can put in
// words comes first.
func (c *cause) before(d *cause) int {
	rank := func(x *cause) int {
		switch {
		case x.health.State == healthMissing:
			return 9
		case isPod(x.ref):
			return 0
		}
		return 5 - min(x.depth, 3)
	}
	worded := func(x *cause) int {
		switch {
		case x.health.Title != "":
			return 0
		case x.health.Reason != "":
			return 1
		}
		return 2
	}
	if a, b := rank(c), rank(d); a != b {
		return a - b
	}
	return worded(c) - worded(d)
}

func badHealth(state string) bool { return state == healthDegraded || state == healthMissing }

// causesOf lists the objects that the reader may read and that are not well,
// the one to tell of first. locked says that there are objects it may not read.
func causesOf(v *ownerView) (causes []cause, locked bool) {
	comps := v.allComponents()
	for i := range comps {
		for j := range comps[i].Objects {
			o := &comps[i].Objects[j]
			if o.Access != v1.AccessOK {
				// A Secret is withheld from everybody and has no health.
				locked = locked || o.Access != v1.AccessWithheld
				continue
			}
			if o.Health != nil && badHealth(o.Health.State) {
				causes = append(causes, cause{ref: o.Ref, component: comps[i].Name, health: *o.Health, podsUnread: o.ChildrenUnread})
			}
			locked = locked || o.ChildrenUnread
			for k := range o.InventoryObject.Children {
				ch := &o.InventoryObject.Children[k]
				if !badHealth(ch.Health.State) {
					continue
				}
				c := cause{ref: ch.Ref, component: comps[i].Name, health: ch.Health, depth: 1}
				for n := range o.InventoryObject.Children {
					if s := o.InventoryObject.Children[n]; n != k && isPod(s.Ref) {
						c.siblings = append(c.siblings, s)
					}
				}
				causes = append(causes, c)
			}
		}
	}
	slices.SortStableFunc(causes, func(a, b cause) int { return a.before(&b) })
	return causes, locked
}

// healthTrouble tells of the object that is the cause.
func healthTrouble(v *ownerView, g *v1.Graph, ln appLinks) trouble {
	t := trouble{By: "health", Said: "Health is " + v.Health.State}
	causes, locked := causesOf(v)
	if len(causes) == 0 {
		t.Notes = []string{"The portal found no reason."}
		if locked {
			t.Notes = []string{"An object that you may not read can be the cause."}
		}
		return t
	}
	c := &causes[0]
	t.Title, t.Reason, t.Next, t.Message = c.health.Title, c.health.Reason, c.health.NextStep, c.health.Message
	if c.health.Reason == "" {
		t.Notes = append(t.Notes, "The cluster gives no reason.")
	}
	if c.podsUnread {
		t.Notes = append(t.Notes, "Its Pods could not be read, and one of them can be the cause.")
	}
	if isPod(c.ref) {
		t.Notes = append(t.Notes, siblingNote(c)...)
	}
	if id, group := placeOf(g, c.ref, c.component); id != "" {
		t.Show = link{Text: "Show the " + c.ref.Kind, Href: ln.node(id, group)}
	}
	return t
}

// siblingNote says how the other Pods beside a broken one are.
func siblingNote(c *cause) []string {
	same, fine := 0, 0
	for i := range c.siblings {
		switch h := &c.siblings[i].Health; {
		case h.State == healthHealthy:
			fine++
		case h.Reason == c.health.Reason && badHealth(h.State):
			same++
		}
	}
	var out []string
	if same > 0 {
		out = append(out, fmt.Sprintf("%d more %s the same trouble.", same, plural(same, "Pod has", "Pods have")))
	}
	if fine > 0 {
		out = append(out, fmt.Sprintf("%d other %s healthy.", fine, plural(fine, "Pod is", "Pods are")))
	}
	return out
}

// placeOf is the node of an object, and the group that it is folded into.
func placeOf(g *v1.Graph, ref v1.ObjectRef, component string) (id, group string) {
	byRef, groups := focusIDs(g)
	if id := byRef[refKey(ref)]; id != "" {
		return id, ""
	}
	if group = firstOf(groups[ref.Name], groups[component]); group != "" {
		return objectNodeID(ref), group
	}
	return "", ""
}

// claimTrouble tells why the controller refused a claim. The words are in the
// registration, which the Platform has.
func claimTrouble(v *ownerView, g *v1.Graph, c v1.ProviderClaim, ln appLinks) trouble {
	t := trouble{By: "claim", Title: claimRefused, Reason: c.Reason}
	if reg := v.plat.registration(c.Registration); reg != nil {
		t.Reason, t.Message = firstOf(reg.Reason, c.Reason), reg.Message
		for i := range reg.Conditions {
			if reg.Conditions[i].Reason == t.Reason && t.Reason != "" {
				t.Next = reg.Conditions[i].NextStep
			}
		}
	}
	if v.Health.State == healthHealthy {
		t.Notes = append(t.Notes, "The app itself runs.")
	}
	for i := range g.Nodes {
		if n := &g.Nodes[i]; n.Ref != nil && n.Ref.Kind == kindRegistration && n.Ref.Name == c.Registration {
			t.Show = link{Text: "Show the claim", Href: ln.node(n.ID, "")}
		}
	}
	return t
}

// Heading is the sentence, the reason as the cluster wrote it, or what the
// portal can say without one.
func (t trouble) Heading() string { return firstOf(t.Title, firstOf(t.Reason, t.Said)) }

// Raw says that the heading is a word of the cluster.
func (t trouble) Raw() bool { return t.Title == "" && t.Reason != "" }

// Name is the name of the state that the trouble is about.
func (t trouble) Name() string { return strings.ToUpper(t.By[:1]) + t.By[1:] }
