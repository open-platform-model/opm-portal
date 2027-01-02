package ui

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/yaml"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// detailsView is the panel at the right of the page of an app: one node of the
// graph, with what is known about it, its events and its YAML.
type detailsView struct {
	*nodePanel
	Icon string
	// KindWord and Title name the object.
	KindWord, Title string
	// LockedText says why it may not be read.
	LockedText string
	Standings  []standing
	View       string
	Tabs       []tabLink
	// Close is the page without the panel, and After the focus key of the
	// line that gets the focus then.
	Close, After string
	// Log is the log of a Pod.
	Log    string
	Events eventsView
	YAML   objectYAML
	// InGraph shows the node in the graph, and Part is the component of an
	// object.
	InGraph string
	Part    link
	// Page is the page of another app that stands in the graph of this one.
	Page   link
	Follow string
	// Reread is when something that is not followed live was read.
	Reread *reread
	// LeftOut: the app has the object, and the graph has more boxes than it
	// draws.
	LeftOut bool
	// OldRevision: the node is a ReplicaSet at zero, which has no box.
	OldRevision bool
	// Problem: the graph could not be read, so nothing is known.
	Problem *v1.Problem
}

// details makes the panel of the node id.
func (h *Handler) details(r *http.Request, v *ownerView, g *v1.Graph, id string, ln appLinks) *detailsView {
	d := &detailsView{Close: ln.closed(), After: nodeKey(id), View: viewAbout, Icon: "file-text", Follow: v.countFollow()}
	if v.GraphProblem != nil {
		d.Problem, d.nodePanel = v.GraphProblem, &nodePanel{ID: id}
		return d
	}
	asked := r.URL.Query().Get("view")
	d.nodePanel = h.panel(r, g, id, panelContext{
		owner: v.Kind, base: v.Base, self: v,
		bare: asked == viewEvents || asked == viewYAML,
	})
	n := findNode(g, id)
	if n == nil {
		d.withoutBox(v, g, id)
		return d
	}
	d.name(n)
	if ln.tab != tabGraph || ln.query.Get("focus") != id {
		d.InGraph = ln.inGraph(id)
	}
	if c := componentOf(g, n); c != nil {
		d.Part = link{Text: c.Label, Href: ln.node(c.ID)}
	}
	if d.Locked {
		d.LockedText = accessText(n.Access)
		return d
	}
	d.Standings = d.standings(v, n)
	d.leadOn(v, n)
	d.Reread = v.rereadOf(g, n)
	d.tabs(d.ofItsOwn(n), asked, ln)
	switch d.View {
	case viewEvents:
		var q url.Values
		if !d.Root {
			q = refQuery(*n.Ref)
		}
		d.Events = h.events(r, v.Base+"/events", q)
	case viewYAML:
		d.YAML = h.yamlOf(r, v.Base, *n.Ref)
	}
	return d
}

// reread is when the portal itself read something that it does not follow live.
// This is the one time on a page, beside the one of a lost stream, that the
// cluster did not record: without it nobody sees that the reading got stuck
// (portal:D3:R5).
type reread struct {
	At *time.Time
	// One: it is the time of this object. Else it is the oldest of several.
	One bool
}

// rereadOf is nil where all that the node stands for is followed live.
func (v *ownerView) rereadOf(g *v1.Graph, n *v1.GraphNode) *reread {
	var out *reread
	for i := range v.Components {
		c := &v.Components[i]
		whole := n.ID == g.Root || n.ID == componentNodeID(g.Root, c.Name)
		for j := range c.Objects {
			o := &c.Objects[j]
			one := objectNodeID(o.Ref) == n.ID
			if !whole && !one || o.Live || o.Access != v1.AccessOK || o.EvaluatedAt == nil {
				continue
			}
			if out == nil || o.EvaluatedAt.Before(*out.At) {
				out = &reread{At: o.EvaluatedAt, One: one}
			}
		}
	}
	return out
}

// leadOn sets where an object that is there leads: a package that this app waits
// for to its page, and a Pod to its log.
func (d *detailsView) leadOn(v *ownerView, n *v1.GraphNode) {
	switch {
	case n.Ref == nil || n.Missing:
	case n.Kind == packageKind.Topic && !d.Root:
		d.Page = link{Text: n.Ref.Name, Href: packageKind.base(n.Ref.Namespace, n.Ref.Name)}
	case isPod(*n.Ref):
		d.Log = logHref(v, n.Ref.Name)
	}
}

// standings are the two states of the app itself, and the one of anything else.
func (d *detailsView) standings(v *ownerView, n *v1.GraphNode) []standing {
	if d.Root {
		return v.standings()
	}
	if s := nodeStanding(n); s != nil {
		return []standing{*s}
	}
	return nil
}

// withoutBox says why the object has no box. Without a word it is gone.
func (d *detailsView) withoutBox(v *ownerView, g *v1.Graph, id string) {
	held, old := v.hasObject(id)
	d.OldRevision, d.LeftOut = old, held && !old && leavesOut(g)
}

// componentOf is the component that an object or a Pod belongs to.
func componentOf(g *v1.Graph, n *v1.GraphNode) *v1.GraphNode {
	if n.Kind != kindObject && n.Kind != kindRuntime {
		return nil
	}
	made, id := madeBy(g), n.ID
	for range g.Nodes {
		id = made[id]
		if c := findNode(g, id); c == nil || c.Kind == kindComponent {
			return c
		}
	}
	return nil
}

// name sets the icon, the kind and the name of the node.
func (d *detailsView) name(n *v1.GraphNode) {
	d.Icon, d.KindWord, d.Title = nodeIcon(n), d.Kind, n.Label
	switch {
	case n.Ref != nil:
		d.KindWord, d.Title = n.Ref.Kind, n.Ref.Name
	case n.Group != nil:
		d.Icon = "boxes"
		d.Title, _ = groupName(n.Group, n.Label)
	}
}

// ofItsOwn reports whether the node has events and YAML of its own: an object
// that is there. A Secret is never read.
func (d *detailsView) ofItsOwn(n *v1.GraphNode) bool {
	return n.Ref != nil && !n.Missing && !isSecret(*n.Ref) && (d.Root || n.Kind == kindObject || n.Kind == kindRuntime)
}

// tabs sets the tabs, and opens the one that was asked for when there is one.
func (d *detailsView) tabs(object bool, asked string, ln appLinks) {
	tabs := []ownerTab{{viewAbout, "About"}}
	if object {
		tabs = append(tabs, ownerTab{viewEvents, "Events"}, ownerTab{viewYAML, "YAML"})
	}
	for _, t := range tabs {
		if asked == t.Name {
			d.View = t.Name
		}
	}
	for _, t := range tabs {
		d.Tabs = append(d.Tabs, tabLink{Name: t.Name, Label: t.Label, Href: ln.view(t.Name), Current: t.Name == d.View})
	}
}

// logHref opens the log of a Pod's first container.
func logHref(v *ownerView, pod string) string {
	if c := v.firstContainer(pod); c != "" {
		return logLink(v.Base, logID(pod, c))
	}
	return v.Base + "?tab=" + tabLogs
}

// yamlOf reads the document of one object.
func (h *Handler) yamlOf(r *http.Request, base string, ref v1.ObjectRef) objectYAML {
	out := objectYAML{Ref: ref, Text: refText(ref)}
	var doc v1.Object
	if out.Problem = h.fetch(r, base+"/object", refQuery(ref), &doc); out.Problem != nil {
		return out
	}
	b, err := yaml.Marshal(doc.Object)
	if err != nil {
		out.Problem = unavailable()
		return out
	}
	out.YAML = string(b)
	return out
}

// Lines are the lines of the document, without the empty one at its end.
func (o objectYAML) Lines() []string {
	return strings.Split(strings.TrimSuffix(o.YAML, "\n"), "\n")
}

// hasObject says whether the app has the object of the node id, also without a
// box, and whether it is an old revision.
func (v *ownerView) hasObject(id string) (held, old bool) {
	for i := range v.Components {
		for j := range v.Components[i].Objects {
			o := &v.Components[i].Objects[j]
			if objectNodeID(o.Ref) == id {
				return true, false
			}
			for k := range o.Children {
				if c := &o.Children[k]; objectNodeID(c.Ref) == id {
					return true, c.Ref.Kind == kindReplicaSet && c.Replicas != nil && *c.Replicas == 0
				}
			}
		}
	}
	return false, false
}

// leavesOut says that the graph has more boxes than it draws.
func leavesOut(g *v1.Graph) bool {
	return slices.ContainsFunc(g.Nodes, func(n v1.GraphNode) bool { return n.Group != nil && n.Group.Kind == groupMore })
}
