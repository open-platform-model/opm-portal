package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The tree of the Overview is the graph document written as lines: the same
// nodes, the same groups, and what opens in one opens in the other.

// treeView is the tree of one app.
type treeView struct {
	Lines []treeRow
}

// treeRow is one line: a node of the graph, or a group that is open.
type treeRow struct {
	ID    string
	Depth int
	Icon  string
	// Kind is the kind in words, empty where the name says it.
	Kind, Name, Small string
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
	out      []treeRow
}

// treeOf writes the graph as lines: the source of a package, then each
// component with its objects and what the cluster made below them.
func treeOf(g *v1.Graph, ln appLinks) treeView {
	b := &treeBuilder{
		g: g, ln: ln, byID: map[string]*v1.GraphNode{}, children: map[string][]*v1.GraphNode{},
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
		case "sourcedFrom", "hasComponent", edgeOwns, "controls":
			b.children[e.From] = append(b.children[e.From], to)
		}
	}
	for _, kids := range b.children {
		slices.SortStableFunc(kids, func(x, y *v1.GraphNode) int {
			return cmp.Or(strings.Compare(configGroupOf(x), configGroupOf(y)), cmp.Compare(x.Row, y.Row), strings.Compare(x.ID, y.ID))
		})
	}
	b.below(g.Root, 0)
	return treeView{Lines: b.out}
}

// configGroupOf is the configuration group that n stands for or belongs to, or
// empty. These groups stand last, open or closed, so that none moves when it
// opens.
func configGroupOf(n *v1.GraphNode) string {
	for _, id := range []string{n.ID, n.MemberOf} {
		if isConfigGroup(id) {
			return id
		}
	}
	return ""
}

// below writes what stands below the node id.
func (b *treeBuilder) below(id string, depth int) {
	for _, n := range b.children[id] {
		if n.MemberOf == "" || b.opened[n.MemberOf] {
			if n.MemberOf == "" {
				b.node(n, depth)
			}
			continue
		}
		// The members of an open group stand below its line.
		b.opened[n.MemberOf] = true
		b.out = append(b.out, b.openGroup(n.MemberOf, depth))
		for _, m := range b.children[id] {
			if m.MemberOf == n.MemberOf {
				b.node(m, depth+1)
			}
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
	l := treeRow{ID: n.ID, Depth: min(depth, maxDepth), Icon: nodeIcon(n), Name: n.Label, Href: b.ln.node(n.ID, ""), Current: b.ln.query.Get("node") == n.ID}
	if n.Ref != nil {
		l.Kind, l.Name = n.Ref.Kind, n.Ref.Name
	}
	switch {
	case n.Group != nil:
		l.Name, l.Small = groupName(n.Group, n.Label)
		if n.Group.Kind != groupMore {
			l.Group, l.Href = true, b.ln.toggle(n.ID)
		}
	case n.Kind == kindComponent:
		l.Component = true
		objects := len(b.children[n.ID])
		l.Small = countOf(objects, "object", "objects")
	case n.Replicas != nil && n.Access == v1.AccessOK:
		l.Small = countOf(int(*n.Replicas), "replica", "replicas")
	}
	if n.Access != "" && n.Access != v1.AccessOK {
		l.Locked, l.Small = accessText(n.Access), ""
		return l
	}
	if n.Health != nil && n.Health.Reason != "" && n.Health.State != healthHealthy {
		l.Small = n.Health.Reason
	}
	// What could not be read below a line is said beside its state.
	if n.Health != nil && n.Health.Partial {
		l.Small = strings.TrimPrefix(l.Small+", partial", ", ")
	}
	l.State = nodeStanding(n)
	return l
}

// openGroup is the line of a group whose members are shown. The document has
// no node for it any more, so the line says only what the members say.
func (b *treeBuilder) openGroup(id string, depth int) treeRow {
	l := treeRow{ID: id, Depth: min(depth, maxDepth), Icon: "chevron-down", Group: true, Open: true, Href: b.ln.toggle(id), Current: b.ln.query.Get("node") == id}
	ms := b.members[id]
	if !isConfigGroup(id) {
		l.Name = countOf(len(ms), "Pod", "Pods")
		return l
	}
	objects := 0
	for _, m := range ms {
		objects += len(b.children[m.ID])
	}
	l.Name = firstOf(familyText[id[strings.LastIndex(id, "/")+1:]], "Configuration")
	l.Small = countOf(len(ms), "component", "components") + ", " + countOf(objects, "object", "objects")
	return l
}

// The kinds of a node and of a group that the tree asks for.
const (
	kindComponent = "component"
	groupMore     = "more"
	// edgeOwns is the edge from a component to an object it renders.
	edgeOwns = "owns"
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
// the readiness of a source, or the health of anything else.
func nodeStanding(n *v1.GraphNode) *standing {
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
		if n.Health.Counts != nil {
			s = s.of(*n.Health.Counts)
		}
		return &s
	}
	return nil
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
