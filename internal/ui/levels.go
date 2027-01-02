package ui

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The tab Graph draws the graph by level of the read API: a column for each
// level, a box for each thing, and one line for each component that is folded.
// Where a box stands, and what is folded, is in the document.

// graphView is the graph of one app as SVG.
type graphView struct {
	// ID names the graph for the page script, which keeps its zoom and place.
	ID string
	// Keep is what a live update asks for, so that nothing changes but states.
	Keep         string
	Shown, Total int
	// OpenAll and FoldAll are empty where nothing folds, ShowAll without a
	// spotlight. Spotlight is the node that has one.
	OpenAll, FoldAll, ShowAll string
	Spotlight                 string
	Name                      string
	Width, Height             int
	Columns                   []v1.GraphColumn
	Frames                    []v1.GraphFrame
	Wires                     []wire
	Boxes                     []graphBox
	// AppliedBy is the name of who manages the app.
	AppliedBy string
	// Nothing is applied yet; Unfetched: the package never had its source.
	Nothing, Unfetched bool
}

// headHeight is the height of the titles above the graph.
const headHeight = 34

// Shows is the count above the graph.
func (v graphView) Shows() string { return countOf(v.Shown, "box", "boxes") }

// Few reports whether every box is drawn.
func (v graphView) Few() bool { return v.Shown == v.Total }

// HeadHeight is headHeight for the template.
func (graphView) HeadHeight() int { return headHeight }

// wire is a line from one box to what it made.
type wire struct {
	From, To, D string
	Faint       bool
}

// graphBox is one box, or one of the two beside a folded component.
type graphBox struct {
	ID         string
	Href, Then string
	Class      string
	X, Y, W, H int
	// State is the circle; Locked and Icon stand in its place.
	State  string
	Locked bool
	Icon   string
	// Name and More are the two lines; a folded box has the first only.
	Name, More string
	Bad        bool
	// Aria is the accessible name, and Title the whole label with its message.
	Aria, Title string
	Made, Stack bool
	// Folds: a press opens or folds it, and Open says which it is now.
	Folds, Open    bool
	Current, Faint bool
	// Sum is objects or pods for a box beside the component SumOf.
	Sum, SumOf string
	// FoldPods folds the Pods of this box, which are open.
	FoldPods string
}

// The places inside a box.
func (b graphBox) StackX() int      { return b.X + 4 }
func (b graphBox) StackY() int      { return b.Y + 4 }
func (b graphBox) IconX() int       { return b.X + 10 }
func (b graphBox) IconY() int       { return b.Y + b.H/2 - 8 }
func (b graphBox) TextX() int       { return b.X + 34 }
func (b graphBox) TurnX() int       { return b.X + b.W - 24 }
func (b graphBox) TurnY() int       { return b.Y + b.H/2 - 9 }
func (b graphBox) MoreY() int       { return b.Y + 34 }
func (b graphBox) FoldName() string { return "Fold the Pods of " + b.Name }

// NameY is the height of the name: in the middle when it stands alone.
func (b graphBox) NameY() int {
	if b.More == "" {
		return b.Y + b.H/2 + 5
	}
	return b.Y + 18
}

// The width of a letter in the two sizes of the text, a little more than the
// mean, so that a clipped name stays inside its box.
const (
	nameLetter = 7.7
	moreLetter = 6.2
)

func room(width int, letter float64) int { return int(float64(width-44) / letter) }

// graphQuery passes what a page's address says about the graph to the read
// API. A page that is open sends first and folds too (see keepOf).
func graphQuery(q url.Values) url.Values {
	out := url.Values{"components": {"fold"}}
	switch q.Get("folds") {
	case "1":
		out.Set("components", "folded")
	case "0":
		out.Set("components", "open")
	}
	for _, k := range []string{"expand", "close", "first", "showScaledDown"} {
		if vs := q[k]; len(vs) > 0 {
			out[k] = vs
		}
	}
	// What the page is about is in sight.
	if id := firstOf(q.Get("node"), q.Get("focus")); id != "" {
		out.Set("show", id)
	}
	return out
}

// fetchLevels reads the graph by level that the page's address asks for.
func (h *Handler) fetchLevels(r *http.Request, path string, g *v1.Graph) *v1.Problem {
	return h.fetch(r, path, graphQuery(r.URL.Query()), g)
}

// --- What is open ---

// allIDs stands for every id in expand and close.
const allIDs = "all"

// openIDs are the ids of what is open in g: what a link of the page names, so
// that it stays open. pods adds the Pods that stand one by one because they
// are few, for a live update that finds more of them.
func openIDs(g *v1.Graph, pods bool) []string {
	var out []string
	add := func(id string) {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for i := range g.Nodes {
		if n := &g.Nodes[i]; n.Fold != nil && n.Fold.Open {
			add(n.ID)
		}
	}
	made := madeBy(g)
	for i := range g.Nodes {
		n := &g.Nodes[i]
		switch {
		case strings.HasPrefix(n.MemberOf, podGroupPrefix):
			add(n.MemberOf)
		case pods && n.Kind == kindRuntime && n.Ref != nil && n.Ref.Kind == kindPod && made[n.ID] != "":
			add(podGroupPrefix + strings.Replace(made[n.ID], ":", "/", 1))
		}
	}
	return out
}

// madeBy maps each object and runtime node to what it hangs from.
func madeBy(g *v1.Graph) map[string]string {
	out := map[string]string{}
	for i := range g.Edges {
		if e := &g.Edges[i]; e.Kind == edgeOwns || e.Kind == edgeControls {
			out[e.To] = e.From
		}
	}
	return out
}

// settled is the query with what is open in g named one by one, so that a link
// made from it changes nothing else.
func settled(q url.Values, g *v1.Graph) url.Values {
	out := url.Values{}
	for k, vs := range q {
		out[k] = slices.Clone(vs)
	}
	if g.Folding == nil {
		return out
	}
	if !hasValue(q, "expand", allIDs) {
		out["expand"] = openIDs(g, false)
	}
	out["close"] = slices.DeleteFunc(out["close"], func(id string) bool { return slices.Contains(out["expand"], id) })
	return out
}

// keepOf is the query of a live update: what is open, what was closed, the
// components and families in their order, and whether the app folds. What stands
// in an open family comes after it, and that is how the graph knows it.
func keepOf(q url.Values, g *v1.Graph) string {
	if g.Folding == nil {
		return ""
	}
	out := url.Values{"expand": openIDs(g, true), "folds": {"0"}}
	if g.Folding.Folds {
		out.Set("folds", "1")
	}
	if hasValue(q, "expand", allIDs) {
		out["expand"] = []string{allIDs}
	}
	if c := q["close"]; len(c) > 0 {
		out["close"] = c
	}
	for i := range g.Nodes {
		if n := &g.Nodes[i]; n.Kind == kindComponent || isConfigGroup(n.ID) {
			out.Add("first", n.ID)
		}
	}
	return out.Encode()
}

// holds reports whether the node id stands in what the fold holds: a component,
// a family or the Pods of a parent.
func holds(g *v1.Graph, fold, id string) bool {
	if id == "" || id == fold {
		return false
	}
	made := madeBy(g)
	for hops := 0; id != "" && hops <= len(g.Nodes); hops++ {
		if n := findNode(g, id); id == fold || (n != nil && n.MemberOf == fold) {
			return true
		}
		id = made[id]
	}
	return false
}

// --- Drawing ---

// graphOf draws g. ln makes the links of the page, and q is its address.
func graphOf(v *ownerView, g *v1.Graph, ln appLinks, q url.Values, keep string) graphView {
	out := graphView{
		ID: v.Topic, Keep: keep, Name: v.Name,
		Width: g.Layout.Width, Height: g.Layout.Height, Columns: g.Layout.Columns, Frames: g.Layout.Frames,
		AppliedBy: managedBy(ownerController),
	}
	if v.Instance != nil {
		out.AppliedBy = managedBy(v.Instance.Owner)
	}
	empty, fetched := v.nothingApplied()
	out.Nothing, out.Unfetched = empty, !fetched
	if f := g.Folding; f != nil {
		out.Shown, out.Total = f.Shown, f.Total
		if f.Folds {
			out.OpenAll, out.FoldAll = ln.all("expand"), ln.all("close")
		}
	}
	var lit map[string]bool
	if f := q.Get("focus"); f != "" && findNode(g, f) != nil {
		lit, out.Spotlight, out.ShowAll = chain(g.Edges, f), f, ln.unlit()
	}
	d := &levelDrawing{g: g, ln: ln, lit: lit, current: q.Get("node"), version: appVersion(v), made: madeBy(g)}
	d.pods = map[string]string{}
	nodes := make([]*v1.GraphNode, len(g.Nodes))
	for i := range g.Nodes {
		n := &g.Nodes[i]
		nodes[i] = n
		if strings.HasPrefix(n.MemberOf, podGroupPrefix) {
			d.pods[d.made[n.ID]] = n.MemberOf
		}
	}
	// From top to bottom, each box before what it holds: the order of the
	// keyboard.
	slices.SortStableFunc(nodes, func(a, b *v1.GraphNode) int { return cmp.Or(a.Y-b.Y, a.Column-b.Column) })
	for _, n := range nodes {
		out.Boxes = append(out.Boxes, d.box(n))
		sums, wires := d.sums(n)
		out.Boxes, out.Wires = append(out.Boxes, sums...), append(out.Wires, wires...)
	}
	for i := range g.Edges {
		if w, ok := d.wire(&g.Edges[i]); ok {
			out.Wires = append(out.Wires, w)
		}
	}
	return out
}

// appVersion is the small line of the box of the app: the version of its
// module, or the revision of its source.
func appVersion(v *ownerView) string {
	switch {
	case v.Instance != nil:
		return v.Instance.Module.Version
	case v.Package != nil && v.Package.SourceArtifact != nil:
		return nodeRevision(v.Package.SourceArtifact.Revision)
	}
	return ""
}

// levelDrawing is what the boxes of one graph share while they are drawn.
type levelDrawing struct {
	g       *v1.Graph
	ln      appLinks
	lit     map[string]bool
	current string
	version string
	made    map[string]string
	// pods maps an object to the group of its Pods, when that is open.
	pods map[string]string
}

func (d *levelDrawing) width(column int) int {
	if column < len(d.g.Layout.Columns) {
		return d.g.Layout.Columns[column].Width
	}
	return d.g.Layout.NodeWidth
}

// box draws one node.
func (d *levelDrawing) box(n *v1.GraphNode) graphBox {
	b := graphBox{
		ID: n.ID, Href: d.ln.node(n.ID), Then: detailsKey,
		X: n.X, Y: n.Y, W: d.width(n.Column), H: n.Height,
		Locked:  n.Access != "" && n.Access != v1.AccessOK,
		Current: n.ID == d.current, Faint: d.lit != nil && !d.lit[n.ID],
	}
	l := label{kind: kindWordOf(n), name: n.Label}
	if s := nodeStanding(n); s != nil && !b.Locked {
		b.State, l.word = s.Circle, s.said()
	}
	if n.Ref != nil {
		l.name = n.Ref.Name
	}
	d.lines(n, &b, &l)
	if b.Locked {
		b.More, l.word = lockedWord, lockedWord
	} else if b.State == "" {
		b.Icon = nodeIcon(n)
	}
	if group := d.pods[n.ID]; group != "" {
		b.FoldPods = d.ln.toggle(group, true)
	}
	b.Bad = b.State == circleError
	b.say(n, &l)
	return b
}

// lines sets the two lines of a box, what a press does, and who made it.
func (d *levelDrawing) lines(n *v1.GraphNode, b *graphBox, l *label) {
	switch {
	case n.ID == d.g.Root:
		b.Name, b.More = l.name, d.version
	case n.Group != nil && n.Group.Kind != groupConfiguration:
		d.group(n, b, l)
	case n.Group != nil || n.Kind == kindComponent:
		d.component(n, b, l)
	case n.Kind == kindObject || n.Kind == kindRuntime:
		d.object(n, b, l)
		if n.ChildrenUnread {
			l.holds = podsNotRead
		}
	default: // a source, or a package that this one depends on
		b.Name, b.More, b.Made = l.name, l.kind, n.Kind == kindSource
		if b.Made && b.State != circleDone && l.word != "" {
			b.More = firstOf(nodeReason(n), l.word)
		}
	}
}

// label is what the accessible name of a box is made of. holds is how much a
// component or a family holds.
type label struct{ kind, name, holds, word string }

// detailsKey is the focus key of the details.
const detailsKey = "details"

// group fills the box of the Pods of an object, or of what the cap left out.
func (d *levelDrawing) group(n *v1.GraphNode, b *graphBox, l *label) {
	b.Name, b.Stack, l.kind = n.Label, true, ""
	if n.Group.Kind != groupPods {
		b.Href, b.Then = "", ""
		return
	}
	b.More, b.Made, b.Folds = readyPods(n), true, true
	b.Href, b.Then = d.ln.toggle(n.ID, false), nodeKey(d.made[n.ID])
	l.holds = b.More
}

// object fills the box of an object, or of what the cluster made for it.
func (d *levelDrawing) object(n *v1.GraphNode, b *graphBox, l *label) {
	reason := nodeReason(n)
	if n.Kind == kindRuntime {
		b.Made = true
		b.Name, b.More = d.shortName(n), firstOf(reason, replicasOf(n, l.word))
		return
	}
	b.Name, b.More = l.kind, l.name
	if reason != "" && len([]rune(l.name+reason))+2 <= room(b.W, moreLetter) {
		b.More += ", " + reason
	}
}

// say sets the names of a box: the accessible one, and the title with the
// message of the cluster. Then it cuts the lines to the room that they have.
func (b *graphBox) say(n *v1.GraphNode, l *label) {
	said := []string{strings.TrimSpace(l.kind + " " + l.name), l.holds, l.word}
	if r := nodeReason(n); r != l.word && !b.Locked {
		said = append(said, r)
	}
	b.Aria = strings.Join(slices.DeleteFunc(said, func(s string) bool { return s == "" }), ", ")
	b.Title = b.Aria
	if n.Health != nil && n.Health.Message != "" && !b.Locked {
		b.Title += ": " + clipEnd(n.Health.Message, maxMessage)
	}
	width := b.W
	if b.Folds {
		width -= 20
	}
	if n.Kind == kindComponent || n.Kind == kindRuntime {
		// The end of these names tells them apart as often as the beginning.
		b.Name = clipMiddle(b.Name, room(width, nameLetter))
	}
	b.Name = clipEnd(b.Name, room(width, nameLetter))
	b.More = clipMiddle(b.More, room(width, moreLetter))
}

// maxMessage is the most of a message in the title of a box.
const maxMessage = 200

// component fills the box of a component or of a family.
func (d *levelDrawing) component(n *v1.GraphNode, b *graphBox, l *label) {
	b.Name = n.Label
	if n.Group != nil {
		b.Name, _ = groupName(n.Group, n.Label)
		l.name, l.kind = b.Name, ""
	}
	if f := n.Fold; f != nil {
		b.Folds, b.Open, b.Then = true, f.Open, ""
		b.Stack = n.Group != nil && !f.Open
		b.Href = d.ln.toggle(n.ID, f.Open)
		l.holds = heldIn(f)
		if f.Open {
			b.More = inSight(*f)
		}
		if n.Group != nil {
			l.holds = countOf(len(n.Group.Members), "component", "components") + ", " + l.holds
		}
		return
	}
	var f v1.GraphFold
	for i := range d.g.Nodes {
		if m := &d.g.Nodes[i]; m.Kind == kindObject && d.made[m.ID] == n.ID {
			f.Objects++
			f.PodsUnread = f.PodsUnread || m.ChildrenUnread
		} else if m.Ref != nil && m.Ref.Kind == kindPod && m.Kind == kindRuntime && holds(d.g, n.ID, m.ID) {
			f.Pods++
		}
	}
	l.holds, b.More = heldIn(&f), inSight(f)
}

// heldIn says how much a component holds, such as "6 objects, 3 Pods".
func heldIn(f *v1.GraphFold) string {
	s := countOf(f.Objects, "object", "objects")
	if f.Pods > 0 {
		s += ", " + countOf(f.Pods, "Pod", "Pods")
	}
	if f.PodsUnread {
		s += ", " + podsNotRead
	}
	return s
}

// inSight is heldIn without the Pods that could not be read: the eye sees them
// locked, beside the object that made them.
func inSight(f v1.GraphFold) string {
	f.PodsUnread = false
	return heldIn(&f)
}

// podsNotRead is said of an object whose Pods the reader may not read, and of
// what holds one. Without it the missing Pods would look like none.
const podsNotRead = "Pods not read"

// sums are the two boxes beside a folded component or family, and their lines.
// Beside an object whose Pods could not be read stands one, with a lock. They
// repeat what its box says, so only the eye gets them.
func (d *levelDrawing) sums(n *v1.GraphNode) (boxes []graphBox, wires []wire) {
	f := n.Fold
	if len(d.g.Layout.Columns) == 0 {
		return nil, nil
	}
	if n.ChildrenUnread && (n.Access == "" || n.Access == v1.AccessOK) {
		b, w := d.lockedPods(n, n.X+d.width(n.Column), d.ln.node(n.ID), detailsKey)
		return []graphBox{b}, []wire{w}
	}
	if f == nil || f.Open {
		return nil, nil
	}
	mid, from := n.Y+n.Height/2, n.X+d.width(n.Column)
	faint := d.lit != nil && !d.lit[n.ID]
	add := func(sum string, column, count int, words, state string) {
		if count == 0 {
			return
		}
		c := d.g.Layout.Columns[column]
		s := sumStanding(n, sum == groupPods, state)
		boxes = append(boxes, graphBox{
			Href: d.ln.toggle(n.ID, false), Then: nodeKey(n.ID), Sum: sum, SumOf: n.ID,
			X: c.X, Y: n.Y, W: c.Width, H: n.Height, State: s.Circle, Bad: s.Circle == circleError,
			Name: words, Title: words + ", " + s.said(), Stack: count > 1, Made: sum == groupPods, Faint: faint,
		})
		wires = append(wires, wire{From: n.ID, To: n.ID, D: fmt.Sprintf("M%d %dH%d", from, mid, c.X), Faint: faint})
		from = c.X + c.Width
	}
	add("objects", 2, f.Objects, countOf(f.Objects, "object", "objects"), f.ObjectsState)
	add(groupPods, len(d.g.Layout.Columns)-1, f.Pods, countOf(f.Pods, "Pod", "Pods"), f.PodsState)
	if f.Pods == 0 && f.PodsUnread {
		b, w := d.lockedPods(n, from, d.ln.toggle(n.ID, false), nodeKey(n.ID))
		boxes, wires = append(boxes, b), append(wires, w)
	}
	return boxes, wires
}

// sumStanding is the standing of a box that sums up the objects or the Pods of
// n. What could not be read is never part of something that is well.
func sumStanding(n *v1.GraphNode, pods bool, state string) standing {
	s := objectStanding(state)
	if !pods && n.Health != nil && n.Health.Counts != nil {
		return s.of(*n.Health.Counts)
	}
	return s
}

// lockedPods is the box for Pods that the reader may not read. from is where
// its line begins.
func (d *levelDrawing) lockedPods(n *v1.GraphNode, from int, href, then string) (graphBox, wire) {
	c := d.g.Layout.Columns[len(d.g.Layout.Columns)-1]
	faint := d.lit != nil && !d.lit[n.ID]
	const said = "Pods, " + lockedWord
	return graphBox{
		Href: href, Then: then, Sum: groupPods, SumOf: n.ID, X: c.X, Y: n.Y, W: c.Width, H: n.Height,
		Name: said, Title: said, Locked: true, Made: true, Faint: faint,
	}, wire{From: n.ID, To: n.ID, D: fmt.Sprintf("M%d %dH%d", from, n.Y+n.Height/2, c.X), Faint: faint}
}

// wire is the line of an edge. The components of an open family have a frame
// around them in its place.
func (d *levelDrawing) wire(e *v1.GraphEdge) (wire, bool) {
	p := e.Route
	if to := findNode(d.g, e.To); len(p) != 4 || (to != nil && isConfigGroup(to.MemberOf)) {
		return wire{}, false
	}
	w := wire{From: e.From, To: e.To, D: fmt.Sprintf("M%d %dH%dV%dH%d", p[0].X, p[0].Y, p[1].X, p[3].Y, p[3].X)}
	w.Faint = d.lit != nil && (!d.lit[e.From] || !d.lit[e.To])
	return w, true
}

// shortName is the part of a name that tells it apart from the others beside
// it: what follows the name of its owner. A bare number, as the Pods of a
// StatefulSet have, says too little and keeps the whole name.
func (d *levelDrawing) shortName(n *v1.GraphNode) string {
	if owner := findNode(d.g, d.made[n.ID]); owner != nil && owner.Ref != nil {
		if rest, ok := strings.CutPrefix(n.Label, owner.Ref.Name+"-"); ok && strings.Trim(rest, "0123456789") != "" {
			return rest
		}
	}
	return n.Label
}

// nodeReason is why a node is not well, as the cluster wrote it.
func nodeReason(n *v1.GraphNode) string {
	if n.Registration == nil && n.Health != nil && n.Health.State != healthHealthy {
		return n.Health.Reason
	}
	return ""
}

func replicasOf(n *v1.GraphNode, word string) string {
	if n.Replicas != nil {
		return countOf(int(*n.Replicas), "replica", "replicas")
	}
	return word
}

// readyPods says how many of a group of Pods are well.
func readyPods(n *v1.GraphNode) string {
	well := 0
	if n.Health != nil && n.Health.Counts != nil {
		well = n.Health.Counts.Healthy
	}
	return fmt.Sprintf("%d healthy", well)
}

// kindWordOf is the kind of a node in words.
func kindWordOf(n *v1.GraphNode) string {
	if n.Ref != nil {
		return n.Ref.Kind
	}
	return kindText[n.Kind]
}
