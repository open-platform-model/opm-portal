package ui

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The tree of the Overview is the graph document written as lines: the same
// nodes, the same groups, and what opens in one opens in the other.

// treeView is the tree of one app.
type treeView struct {
	Lines []treeRow
	// Form is the field Reason, for an app that folds or while a reason is set.
	Form *filterForm
	// Reason is the one that the tree is filtered by, With how many objects
	// have it, and All the whole tree.
	Reason string
	With   int
	All    string
	// Problem: the objects could not be read again for the filter.
	Problem *v1.Problem
}

// Heading says what the tree shows.
func (t *treeView) Heading() string {
	if t.Reason == "" || t.Problem != nil || t.With == 0 {
		return ""
	}
	return countOf(t.With, "object", "objects") + " with the reason " + t.Reason
}

// treeRow is one line: a node of the graph, or a group that is open.
type treeRow struct {
	ID    string
	Depth int
	Icon  string
	// Kind is the kind in words, empty where the name says it.
	Kind, Name, Small string
	// Keep: OPM never deletes the object.
	Keep bool
	// Component: the line is one, which only its icon says.
	Component bool
	// Locked says why the object may not be read; it has no state then.
	Locked string
	// State is absent for a node that the document gives none.
	State *standing
	Href  string
	// Group lines open in place: Open says whether it is.
	Group, Open bool
	Current     bool
}

// Key is the focus key of the line.
func (l treeRow) Key() string { return nodeKey(l.ID) }

// maxDepth is how far the lines move to the right.
const maxDepth = 5

// kindRegistration is the kind of a provider's claim.
const kindRegistration = "TransformerRegistration"

// treeBuilder writes the lines of one graph.
type treeBuilder struct {
	g        *v1.Graph
	ln       appLinks
	byID     map[string]*v1.GraphNode
	children map[string][]*v1.GraphNode
	members  map[string][]*v1.GraphNode
	opened   map[string]bool
	drawn    map[string]bool
	// keep are the nodes to show, nil for all.
	keep map[string]bool
	out  []treeRow
}

// treeOf writes the graph as lines: the source of a package, then each
// component with its objects and what the cluster made below them.
func treeOf(g *v1.Graph, ln appLinks) treeView {
	return treeView{Lines: treeLines(g, ln, nil)}
}

// treeLines writes the lines of g, or only those of the nodes in keep.
func treeLines(g *v1.Graph, ln appLinks, keep map[string]bool) []treeRow {
	b := &treeBuilder{
		g: g, ln: ln, keep: keep, byID: map[string]*v1.GraphNode{}, children: map[string][]*v1.GraphNode{},
		members: map[string][]*v1.GraphNode{}, opened: map[string]bool{}, drawn: map[string]bool{},
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		b.byID[n.ID] = n
		if n.MemberOf != "" {
			b.members[n.MemberOf] = append(b.members[n.MemberOf], n)
		}
	}
	for i := range g.Edges {
		e := &g.Edges[i]
		to := b.byID[e.To]
		if to == nil {
			continue
		}
		switch e.Kind {
		case "sourcedFrom", edgeHasComponent, edgeOwns, edgeControls:
			b.children[e.From] = append(b.children[e.From], to)
		}
	}
	for _, kids := range b.children {
		slices.SortStableFunc(kids, func(x, y *v1.GraphNode) int {
			return cmp.Or(cmp.Compare(x.Row, y.Row), strings.Compare(x.ID, y.ID))
		})
	}
	b.below(g.Root, 0)
	return b.out
}

// reasonOfNode is the reason of the health of an object. What stands above
// objects, such as a component, has the reason of one of them and none of its
// own.
func reasonOfNode(n *v1.GraphNode) string {
	if n.Health == nil || n.Ref == nil || n.Kind != kindObject && n.Kind != kindRuntime {
		return ""
	}
	return n.Health.Reason
}

// treeWith is the tree of the objects with one reason, below what they belong
// to. It reads the graph with everything open, because what has the reason can
// be folded away, and adds what the graph has no room for.
func (h *Handler) treeWith(r *http.Request, v *ownerView, reason string, ln appLinks) treeView {
	t := treeView{Reason: reason, With: healthReasons(v)[reason], All: ln.with(func(q url.Values) { q.Del("reason") })}
	var g v1.Graph
	q := graphQuery(url.Values{"expand": {allIDs}})
	if t.Problem = h.fetch(r, v.Base+"/graph", q, &g); t.Problem != nil {
		return t
	}
	complete(&g, v, func(_ v1.ObjectRef, h *v1.ObjectHealth) bool { return h.Reason == reason })
	made, keep := madeBy(&g), map[string]bool{}
	for i := range g.Edges {
		if e := &g.Edges[i]; e.Kind == edgeHasComponent {
			made[e.To] = e.From
		}
	}
	for i := range g.Nodes {
		if n := &g.Nodes[i]; reasonOfNode(n) == reason {
			for id := n.ID; id != "" && !keep[id]; id = made[id] {
				keep[id] = true
			}
		}
	}
	t.Lines = treeLines(&g, ln, keep)
	return t
}

// complete adds the wanted objects that g leaves out, with what stands above
// them. A graph has at most so many boxes, and the document of the app
// has every object.
func complete(g *v1.Graph, v *ownerView, wanted wantedObject) {
	has := map[string]bool{}
	for i := range g.Nodes {
		has[g.Nodes[i].ID] = true
	}
	add := func(from, edge string, n v1.GraphNode) {
		if !has[n.ID] {
			has[n.ID] = true
			n.Row = math.MaxInt // after those that the graph has
			g.Nodes = append(g.Nodes, n)
			g.Edges = append(g.Edges, v1.GraphEdge{Kind: edge, From: from, To: n.ID})
		}
	}
	for i := range v.Components {
		c := &v.Components[i]
		comp := componentNodeID(g.Root, c.Name)
		for j := range c.Objects {
			o := &c.Objects[j]
			if o.Access != v1.AccessOK || o.Health == nil {
				continue
			}
			below := chainsTo(o.Children, wanted)
			if !wanted(o.Ref, o.Health) && len(below) == 0 {
				continue
			}
			add(g.Root, edgeHasComponent, v1.GraphNode{ID: comp, Kind: kindComponent, Label: firstOf(c.Name, "(no component)"), Health: &v1.GraphHealth{State: c.Health.State, Partial: c.Health.Partial, Flapping: c.Health.Flapping}})
			add(comp, edgeOwns, v1.GraphNode{
				ID: objectNodeID(o.Ref), Kind: kindObject, Label: o.Ref.Name, Ref: &o.Ref, Access: o.Access, Missing: o.Health.State == healthMissing,
				Health: graphHealthOf(o.Health), ChildrenUnread: o.ChildrenUnread, Keep: o.Keep,
			})
			for _, k := range below {
				add(objectNodeID(k.Owner), edgeControls, v1.GraphNode{
					ID: objectNodeID(k.Ref), Kind: kindRuntime, Label: k.Ref.Name, Ref: &k.Ref, Access: v1.AccessOK, Health: graphHealthOf(&k.Health), Replicas: k.Replicas,
				})
			}
		}
	}
}

// wantedObject tells whether an object is one that complete adds.
type wantedObject func(ref v1.ObjectRef, h *v1.ObjectHealth) bool

// chainsTo are the wanted children and those that made them.
func chainsTo(children []v1.RuntimeChild, wanted wantedObject) []*v1.RuntimeChild {
	byID, keep := map[string]*v1.RuntimeChild{}, map[string]bool{}
	for i := range children {
		byID[objectNodeID(children[i].Ref)] = &children[i]
	}
	for i := range children {
		if !wanted(children[i].Ref, &children[i].Health) {
			continue
		}
		for c := &children[i]; c != nil && !keep[objectNodeID(c.Ref)]; c = byID[objectNodeID(c.Owner)] {
			keep[objectNodeID(c.Ref)] = true
		}
	}
	var out []*v1.RuntimeChild
	for i := range children {
		if keep[objectNodeID(children[i].Ref)] {
			out = append(out, &children[i])
		}
	}
	return out
}

func graphHealthOf(h *v1.ObjectHealth) *v1.GraphHealth {
	return &v1.GraphHealth{State: h.State, Reason: h.Reason, Message: h.Message, Flapping: h.Flapping}
}

// healthReasons counts the objects of the app by the reason of their health.
func healthReasons(v *ownerView) map[string]int {
	out := map[string]int{}
	add := func(h *v1.ObjectHealth) {
		if h != nil && h.Reason != "" {
			out[h.Reason]++
		}
	}
	for i := range v.Components {
		for j := range v.Components[i].Objects {
			o := &v.Components[i].Objects[j]
			if o.Access != v1.AccessOK {
				continue
			}
			add(o.Health)
			for k := range o.Children {
				add(&o.Children[k].Health)
			}
		}
	}
	return out
}

// reasonForm is the field above the tree.
func reasonForm(v *ownerView, q url.Values, reason string) *filterForm {
	counts := healthReasons(v)
	choices := make([]string, 0, len(counts))
	for r := range counts {
		choices = append(choices, r)
	}
	slices.Sort(choices)
	view := filterView{Key: "app-tree", Path: v.Base, Params: []filterParam{{Name: "reason", Label: "Reason", Any: "Any reason", Choices: true}}}
	f := newChoiceForm(parseFilters(&view, url.Values{"reason": {reason}}), "Filter the objects", keepHidden(q, "reason", "node", "view", "focus"), formInput{
		Choices: map[string][]string{"reason": choices}, Counts: map[string]map[string]int{"reason": counts},
		ShownID: "tree-shown", ClearText: "Clear",
	})
	f.Filters.Clear = linkWithout(v.Base, q, "reason")
	return &f
}

// below writes what stands below the node id.
func (b *treeBuilder) below(id string, depth int) {
	if b.keep != nil {
		// Each line stands by itself, with nothing to open.
		for _, n := range b.children[id] {
			if b.keep[n.ID] {
				b.node(n, depth)
			}
		}
		return
	}
	for _, n := range b.children[id] {
		if n.MemberOf == "" || b.opened[n.MemberOf] {
			if n.MemberOf == "" {
				b.node(n, depth)
				b.family(id, n, depth)
			}
			continue
		}
		if isConfigGroup(n.MemberOf) {
			continue // its family writes it
		}
		// The Pods of an open group stand below its line.
		b.opened[n.MemberOf] = true
		b.out = append(b.out, b.openGroup(n.MemberOf, depth))
		for _, m := range b.children[id] {
			if m.MemberOf == n.MemberOf {
				b.node(m, depth+1)
			}
		}
	}
}

// family writes the components of an open family below its line.
func (b *treeBuilder) family(parent string, n *v1.GraphNode, depth int) {
	if n.Group == nil {
		return
	}
	for _, m := range b.children[parent] {
		if m.MemberOf == n.ID {
			b.node(m, depth+1)
		}
	}
}

func (b *treeBuilder) node(n *v1.GraphNode, depth int) {
	if b.drawn[n.ID] {
		return
	}
	b.drawn[n.ID] = true
	b.out = append(b.out, b.line(n, depth))
	b.below(n.ID, depth+1)
}

func (b *treeBuilder) line(n *v1.GraphNode, depth int) treeRow {
	l := treeRow{ID: n.ID, Depth: min(depth, maxDepth), Icon: nodeIcon(n), Name: n.Label, Href: b.ln.node(n.ID), Current: b.ln.query.Get("node") == n.ID}
	if n.Ref != nil {
		l.Kind, l.Name = n.Ref.Kind, n.Ref.Name
	}
	switch {
	case n.Group != nil:
		l.Name, l.Small = groupName(n.Group, n.Label)
		if n.Group.Kind != groupMore {
			b.folds(&l, n.Fold != nil && n.Fold.Open)
		}
	case n.Kind == kindComponent:
		l.Component = true
		l.Small = countOf(len(b.children[n.ID]), "object", "objects")
		if f := n.Fold; f != nil {
			l.Small = heldIn(f)
			b.folds(&l, f.Open)
		}
	case n.Replicas != nil && n.Access == v1.AccessOK:
		l.Small = countOf(int(*n.Replicas), "replica", "replicas")
	}
	l.tell(n)
	return l
}

// tell sets the state of the line and the reason for it.
func (l *treeRow) tell(n *v1.GraphNode) {
	if n.Access != "" && n.Access != v1.AccessOK {
		l.Locked, l.Small = accessText(n.Access), ""
		return
	}
	if n.Health != nil && n.Health.Reason != "" && n.Health.State != healthHealthy {
		l.Small = n.Health.Reason
	}
	if n.ChildrenUnread {
		l.Small = strings.TrimPrefix(l.Small+", "+podsNotRead, ", ")
	}
	// What could not be read below a line is said beside its state.
	if n.Health != nil && n.Health.Partial {
		l.Small = strings.TrimPrefix(l.Small+", partial", ", ")
	}
	l.State, l.Keep = nodeStanding(n), n.Keep
}

// folds makes the line one that opens in place. In a filtered tree nothing
// does, and a line opens the details.
func (b *treeBuilder) folds(l *treeRow, open bool) {
	if b.keep != nil {
		return
	}
	l.folds(open, b.ln)
}

func (l *treeRow) folds(open bool, ln appLinks) {
	l.Group, l.Open, l.Icon, l.Href = true, open, "chevron-right", ln.toggle(l.ID, open)
	if open {
		l.Icon = "chevron-down"
	}
}

// openGroup is the line of the Pods of an object that are shown one by one.
// The document has no node for them, so the line has no state.
func (b *treeBuilder) openGroup(id string, depth int) treeRow {
	l := treeRow{ID: id, Depth: min(depth, maxDepth), Name: countOf(len(b.members[id]), "Pod", "Pods"), Current: b.ln.query.Get("node") == id}
	l.folds(true, b.ln)
	return l
}

// The kinds of a node and of a group that the tree asks for.
const (
	kindComponent = "component"
	groupMore     = "more"
	groupPods     = "pods"
	// edgeOwns is the edge from a component to an object it renders.
	edgeOwns = "owns"
	// edgeHasComponent is the edge from the app to a component.
	edgeHasComponent = "hasComponent"
	// edgeControls is the edge from an object to what the cluster made for it.
	edgeControls = "controls"
)

// groupName is the name of a group and what it counts.
func groupName(g *v1.GraphGroup, label string) (name, small string) {
	if g.Kind != groupConfiguration {
		return label, ""
	}
	objects := 0
	for _, k := range g.ObjectKinds {
		objects += k.Count
	}
	return firstOf(familyText[g.Family], "Configuration"),
		countOf(len(g.Members), "component", "components") + ", " + countOf(objects, "object", "objects")
}

func countOf(n int, one, many string) string { return fmt.Sprintf("%d %s", n, plural(n, one, many)) }

// nodeStanding is the state of a node in words: the claim of a registration,
// the readiness of a source, or the health of anything else. A component that
// is folded does not look well while it holds a claim that is not accepted.
func nodeStanding(n *v1.GraphNode) *standing {
	if f := n.Fold; f != nil && !f.Open && f.Claim != "" {
		s := claimNamed(v1.ProviderClaim{Access: v1.AccessOK, Verdict: f.Claim})
		if n.Health == nil || badness(s.Circle) > badness(objectStanding(n.Health.State).Circle) {
			return &s
		}
	}
	switch {
	case n.Registration != nil:
		r := n.Registration
		s := claimNamed(v1.ProviderClaim{Access: v1.AccessOK, Accepted: r.Accepted, Active: r.Active, Verdict: r.Verdict, Reason: r.Reason})
		return &s
	case n.Kind == kindSource:
		return sourceStanding(n.SourceState)
	case n.Missing:
		s := objectStanding(healthMissing)
		return &s
	case n.Health != nil:
		s := objectStanding(n.Health.State)
		s.Flaps = flaps(n.Health.State, n.Health.Flapping)
		if n.Health.Counts != nil {
			s = s.of(*n.Health.Counts)
		}
		return &s
	}
	return nil
}

// badness orders the circles of two states of one thing.
func badness(circle string) int {
	return slices.Index([]string{circleDone, circleStopped, circleWork, circleUnknown, circleError}, circle)
}

// objectStanding is the health of one object.
func objectStanding(state string) standing {
	w, title := wordOf(healthWords, state)
	return standing{Axis: "health", Name: "Health", Circle: w.Circle, Word: w.Word, Title: title}
}

// sourceWords are the states of a package's source.
var sourceWords = []axisWord{
	{"ready", "Ready", circleDone},
	{"notReady", "Not ready", circleError},
	{"noArtifact", "No artifact yet", circleWork},
	{"notFound", healthMissing, circleError},
	{"kindNotServed", "Kind not installed", circleError},
}

func sourceStanding(s *v1.SourceState) *standing {
	if s == nil {
		return nil
	}
	w, title := wordOf(sourceWords, s.State)
	return &standing{Axis: "source", Name: "Source", Circle: w.Circle, Word: w.Word, Title: title}
}

// nodeIcons are the icons of the kinds. Any other kind has the one of a file.
var nodeIcons = map[string]string{
	kindDeployment: "layers", kindStatefulSet: "layers", kindDaemonSet: "layers", "CronJob": "layers", "Job": "layers",
	kindReplicaSet: "copy", kindPod: "container", kindService: "network", "HTTPRoute": "waypoints", "Ingress": "waypoints",
	"NetworkPolicy": "waypoints", kindRegistration: "plug", "PersistentVolumeClaim": "folder", "Namespace": "folder",
	"ServiceAccount": "user-round",
}

func nodeIcon(n *v1.GraphNode) string {
	switch {
	case n.Group != nil && n.Group.Kind != groupMore:
		return "chevron-right"
	case n.Kind == kindComponent, n.Kind == instanceKind.Topic:
		return "box"
	case n.Kind == kindSource, n.Kind == packageKind.Topic:
		return "package"
	case n.Ref != nil && nodeIcons[n.Ref.Kind] != "":
		return nodeIcons[n.Ref.Kind]
	}
	return "file-text"
}
