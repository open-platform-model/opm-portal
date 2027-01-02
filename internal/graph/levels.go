package graph

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
)

// A graph by level has one column for each level of an app: the app itself,
// its components, their objects, what stands between an object and its Pods,
// and the Pods. In a large app a component is one box until it is opened, so
// the graph reads from top to bottom like a list. Options.Components asks for
// it; without that the graph is the one of inventory and layout.

// Components says how a graph by level treats the components of an app.
type Components string

// The ways to treat components. The empty value is no graph by level.
const (
	// Fold folds them when the app has more than FewBoxes boxes.
	Fold Components = "fold"
	// Folded and Open fold or open them whatever the size is, for a reader
	// whose page began as one of the two.
	Folded Components = "folded"
	Open   Components = "open"
)

// Valid reports whether c is a way that this version knows, or none.
func (c Components) Valid() bool {
	return c == "" || c == Fold || c == Folded || c == Open
}

const (
	// FewBoxes is the most boxes of an app that is open completely.
	FewBoxes = 40
	// LevelNodeCap is the most boxes of a graph by level.
	LevelNodeCap = 600
	// All, in Options.Expand or Options.Close, stands for every id.
	All = "all"
)

// The columns of a graph by level.
const (
	atOwner = iota
	atComponent
	atObject
	atBetween
	atPod
	levels
)

// ranks order the components: broken, not known, on its way, well.
const (
	rankBroken = iota
	rankUnknown
	rankWorking
	rankWell
)

// piece is one component of an app in a graph by level.
type piece struct {
	c    *readmodel.Component
	id   string
	rank int
	// place is where Options.First names it, or -1.
	place  int
	family Family
	// objects are in the order of the graph: workloads first.
	objects []pieceObject
	fold    NodeFold
}

type pieceObject struct {
	o     *readmodel.InventoryObject
	id    string
	tree  childTree
	shown []*readmodel.RuntimeChild
	// hidden counts the ReplicaSets at zero that are left out.
	hidden int
}

// leveler builds the part of a graph by level below its owner.
type leveler struct {
	*builder
	owner string
	parts []piece
	// folds: the app is large, so what nobody opened is folded.
	folds bool
	// way are the ids that hold the node of Options.Show.
	way   map[string]bool
	total int
}

// inventoryByLevel adds the components, their objects and the runtime
// children, folded as the options say.
func (b *builder) inventoryByLevel(owner string, components []readmodel.Component) {
	l := &leveler{builder: b, owner: owner, way: map[string]bool{}}
	l.read(components)
	switch b.opts.Components {
	case Folded:
		l.folds = true
	case Fold:
		l.folds = l.total > FewBoxes
	case Open:
	}
	l.sortIntoFamilies()
	l.findWay()
	for i := range l.parts {
		if l.parts[i].family == "" {
			l.addPart(&l.parts[i])
		}
	}
	for _, fam := range Families {
		l.addFamily(fam)
	}
	b.folding = &Folding{Folds: l.folds, Total: l.total}
	b.between = l.between()
}

// read puts the components into the order of the graph and counts the boxes
// that the app has with everything open.
func (l *leveler) read(components []readmodel.Component) {
	seen := map[string]bool{}
	for i := range l.nodes {
		seen[l.nodes[i].ID] = true
	}
	l.parts = make([]piece, len(components))
	for i := range components {
		c := &components[i]
		p := piece{c: c, id: componentID(l.owner, c.Name)}
		p.place = slices.Index(l.opts.First, p.id)
		seen[p.id] = true
		for j := range c.Objects {
			o := pieceObject{o: &c.Objects[j], id: objectID(c.Objects[j].Ref), tree: newChildTree(c.Objects[j].Children)}
			o.shown, o.hidden = o.tree.visible(l.opts.ShowScaledDown)
			seen[o.id] = true
			for _, ch := range o.shown {
				seen[objectID(ch.Ref)] = true
			}
			p.objects = append(p.objects, o)
		}
		slices.SortStableFunc(p.objects, func(x, y pieceObject) int {
			return cmp.Or(cmp.Compare(workloadRank(x.o.Ref), workloadRank(y.o.Ref)), strings.Compare(x.o.Ref.Kind, y.o.Ref.Kind), strings.Compare(x.id, y.id))
		})
		p.fold = l.foldingOf(&p)
		p.rank = rankOf(c.Health, p.fold.Claim)
		l.parts[i] = p
	}
	l.total = len(seen)
	slices.SortStableFunc(l.parts, func(x, y piece) int { return x.compare(&y) })
}

// compare orders two components: those that the reader sees already, as they
// stand there, then by state and name.
func (p *piece) compare(q *piece) int {
	switch {
	case p.place >= 0 && q.place >= 0:
		return p.place - q.place
	case p.place >= 0:
		return -1
	case q.place >= 0:
		return 1
	}
	return cmp.Or(p.rank-q.rank, strings.Compare(p.c.Name, q.c.Name))
}

func workloadRank(r readmodel.ObjectRef) int {
	if workloadKinds[r.Group+"/"+r.Kind] {
		return 0
	}
	return 1
}

// foldingOf says what a component stands for while it is folded.
func (l *leveler) foldingOf(p *piece) NodeFold {
	f := NodeFold{Objects: len(p.objects)}
	worse := func(at *health.State, s health.State) {
		if *at == "" {
			*at = s
			return
		}
		*at = health.Worst(*at, s)
	}
	for i := range p.objects {
		o := p.objects[i].o
		f.PodsUnread = f.PodsUnread || o.ChildrenUnread
		if o.Access == health.AccessOK && o.Health.State != "" {
			worse(&f.ObjectsState, o.Health.State)
		}
		if o.Ref.Group == opmGroup && o.Ref.Kind == kindTransformer {
			f.Claim = worseClaim(f.Claim, l.verdict(o.Ref.Name))
		}
		for _, c := range p.objects[i].shown {
			if c.Ref.Kind == kindPod {
				f.Pods++
				worse(&f.PodsState, c.Health.State)
			}
		}
	}
	return f
}

// verdict is the verdict of a claim, empty for one that was accepted or that
// the reader may not read.
func (l *leveler) verdict(registration string) health.Verdict {
	r := l.registration(registration)
	if r == nil || r.Verdict == health.VerdictAccepted {
		return ""
	}
	return r.Verdict
}

// worseClaim is the one of two verdicts that matters more.
func worseClaim(a, b health.Verdict) health.Verdict {
	order := []health.Verdict{"", health.VerdictRemovalBlocked, health.VerdictPending, health.VerdictUnknown, health.VerdictRefused}
	if slices.Index(order, b) > slices.Index(order, a) {
		return b
	}
	return a
}

// rankOf orders by health, which is not known where an object could not be
// read. Only a refused claim counts beside it.
func rankOf(h health.Summary, claim health.Verdict) int {
	switch s := h.State; {
	case s == health.Degraded, s == health.Missing, claim == health.VerdictRefused:
		return rankBroken
	case h.Counts.Forbidden+h.Counts.NotReadable > 0:
		return rankUnknown
	case s == health.Progressing:
		return rankWorking
	case s == health.Healthy:
		return rankWell
	}
	return rankUnknown
}

// sortIntoFamilies gives the components without a workload their family, in an
// app whose components fold. A family of one object stays a component.
func (l *leveler) sortIntoFamilies() {
	if !l.folds {
		return
	}
	objects := map[Family]int{}
	for i := range l.parts {
		p := &l.parts[i]
		if isConfiguration(p.c) && !holdsClaim(p.c) && !l.alone(p) {
			p.family = familyOf(p.c)
			objects[p.family] += len(p.objects)
		}
	}
	for i := range l.parts {
		if p := &l.parts[i]; p.family != "" && objects[p.family] < 2 {
			p.family = ""
		}
	}
}

// alone says that a component of configuration is in no family: what is broken
// stands open among the broken ones. Who sees the graph already keeps it as it
// is, so that nothing jumps: there a component that breaks shows in the line of
// its family, and one that was repaired stays where it stands. What is named
// after its family stands in it.
func (l *leveler) alone(p *piece) bool {
	if len(l.opts.First) == 0 {
		return p.rank == rankBroken
	}
	family := slices.Index(l.opts.First, familyGroupID(l.owner, familyOf(p.c)))
	return p.place >= 0 && (family < 0 || p.place < family)
}

// findWay marks what holds the node of Options.Show: its family, its component
// and, for a Pod, the Pods of its parent.
func (l *leveler) findWay() {
	id := l.opts.Show
	if id == "" {
		return
	}
	for i := range l.parts {
		p := &l.parts[i]
		in := p.id == id
		for j := range p.objects {
			o := &p.objects[j]
			held := o.id == id
			for _, c := range o.shown {
				if objectID(c.Ref) == id || groupID(GroupPods, objectID(c.Owner)) == id {
					held = true
					if c.Ref.Kind == kindPod && objectID(c.Ref) == id {
						l.way[groupID(GroupPods, objectID(c.Owner))] = true
					}
				}
			}
			if held {
				in, l.way[p.id] = true, true
			}
		}
		if in && p.family != "" {
			l.way[familyGroupID(l.owner, p.family)] = true
		}
	}
}

// open decides whether a component, a family or the Pods of a parent are
// open. byItself is what holds when nobody said anything about it.
func (l *leveler) open(id string, byItself bool) bool {
	switch o := &l.opts; {
	case slices.Contains(o.Expand, id), l.way[id]:
		return true
	case slices.Contains(o.Close, id):
		return false
	case slices.Contains(o.Expand, All):
		return true
	case slices.Contains(o.Close, All):
		return false
	}
	return byItself
}

// addPart adds a component, and what it holds when it is open.
func (l *leveler) addPart(p *piece) {
	n := Node{ID: p.id, Kind: KindComponent, Label: p.c.Name, Health: summaryHealth(p.c.Health)}
	if n.Label == "" {
		n.Label = "(no component)"
	}
	if p.family != "" {
		n.MemberOf = familyGroupID(l.owner, p.family)
	}
	open := true
	if l.folds {
		// What the reader sees already stays as it is: a component that broke
		// while the page is open does not open under the pointer.
		f := p.fold
		f.Open = l.open(p.id, p.rank == rankBroken && p.place < 0)
		n.Fold, open = &f, f.Open
	}
	l.add(n, atComponent)
	l.edge(EdgeHasComponent, l.owner, n.ID)
	if !open {
		return
	}
	for i := range p.objects {
		l.addObject(p.id, &p.objects[i])
	}
}

func (l *leveler) addObject(comp string, o *pieceObject) {
	n := l.objectNode(o.o)
	n.HiddenScaledDown = o.hidden
	l.add(n, atObject)
	l.edge(EdgeOwns, comp, n.ID)
	below := map[string][]*readmodel.RuntimeChild{}
	for _, c := range o.shown {
		owner := objectID(c.Owner)
		below[owner] = append(below[owner], c)
	}
	l.addChildren(o.id, below, map[string]bool{})
}

// addChildren adds what the cluster made below the node id, each before what
// it made itself. More than podGroupThreshold Pods of one parent are one box
// until they are opened.
func (l *leveler) addChildren(id string, below map[string][]*readmodel.RuntimeChild, done map[string]bool) {
	if done[id] {
		return
	}
	done[id] = true
	pods := slices.DeleteFunc(slices.Clone(below[id]), func(c *readmodel.RuntimeChild) bool { return c.Ref.Kind != kindPod })
	group := ""
	if len(pods) > podGroupThreshold {
		group = groupID(GroupPods, id)
		if !l.open(group, !l.folds) {
			l.add(podsNode(group, pods), atPod)
			l.edge(EdgeControls, id, group)
			pods = nil
		}
	}
	for _, c := range below[id] {
		pod := c.Ref.Kind == kindPod
		if pod && pods == nil {
			continue
		}
		n := runtimeNode(c)
		level := atBetween
		if pod {
			level, n.MemberOf = atPod, group
		}
		l.add(n, level)
		l.edge(EdgeControls, id, n.ID)
		l.addChildren(n.ID, below, done)
	}
}

// addFamily adds the line of a family, and its components when it is open.
func (l *leveler) addFamily(fam Family) {
	id := familyGroupID(l.owner, fam)
	var g *Node
	var f NodeFold
	for i := range l.parts {
		p := &l.parts[i]
		if p.family != fam {
			continue
		}
		g = addToGroup(g, id, fam, p.c)
		f.add(&p.fold)
	}
	if g == nil {
		return
	}
	slices.Sort(g.Group.Members)
	g.Group.ObjectKinds = sortedKindCounts(g.Group.ObjectKinds)
	g.Label = fam.Label() + " · " + plural(len(g.Group.Members), "component", "components")
	f.Open = l.open(id, false)
	g.Fold = &f
	l.add(*g, atComponent)
	l.edge(EdgeHasComponent, l.owner, id)
	if !f.Open {
		return
	}
	for i := range l.parts {
		if l.parts[i].family == fam {
			l.addPart(&l.parts[i])
		}
	}
}

// add counts what another component holds.
func (f *NodeFold) add(o *NodeFold) {
	sum := func(at *health.State, s health.State) {
		switch {
		case s == "":
		case *at == "":
			*at = s
		default:
			*at = health.Worst(*at, s)
		}
	}
	f.Objects += o.Objects
	f.Pods += o.Pods
	f.PodsUnread = f.PodsUnread || o.PodsUnread
	sum(&f.ObjectsState, o.ObjectsState)
	sum(&f.PodsState, o.PodsState)
}

// between names the column between the objects and the Pods after the kinds
// that the app has there, folded or not, so that the title stays when
// something opens.
func (l *leveler) between() string {
	kinds := map[string]bool{}
	for i := range l.parts {
		for j := range l.parts[i].objects {
			for _, c := range l.parts[i].objects[j].shown {
				if c.Ref.Kind != kindPod {
					kinds[c.Ref.Kind] = true
				}
			}
		}
	}
	if len(kinds) == 0 {
		return kindReplicaSet
	}
	names := slices.Collect(maps.Keys(kinds))
	slices.SortFunc(names, func(a, b string) int {
		// The ReplicaSet first, because nearly every app has one.
		if (a == kindReplicaSet) != (b == kindReplicaSet) {
			if a == kindReplicaSet {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	return strings.Join(names, ", ")
}

// --- Layout ---

// The geometry of a graph by level, in user units. The titles of the columns
// are not in the height: a page keeps them in sight above the graph.
const (
	levelLeft   = 12
	levelTop    = 8
	levelGutter = 26
	levelTall   = 42 // an open box, with two lines
	levelLow    = 34 // a folded one, with one
	levelGap    = 8
	// levelTurn is how far before a box its line turns.
	levelTurn = 13
	// A frame stands out this far around the boxes of a family.
	frameLeft, frameRight, frameTop = 8, 6, 4
)

var levelWidths = [levels]int{120, 190, 220, 146, 160}

// finishByLevel applies the cap, gives every box its place and sorts the
// graph.
func (b *builder) finishByLevel() Graph {
	b.capNodes()
	g := Graph{Scope: b.scope, Root: b.root, Nodes: b.nodes, Edges: b.edges, Folding: b.folding}
	for i := range g.Nodes {
		if n := &g.Nodes[i]; n.Fold == nil || n.Kind != KindGroup || !n.Fold.Open {
			g.Folding.Shown++
		}
	}
	titles := [levels]string{"ModuleInstance", "Component", "Object", b.between, kindPod}
	if b.scope == ScopePackage {
		titles[atOwner] = "ModulePackage"
	}
	x := levelLeft
	for k, w := range levelWidths {
		g.Layout.Columns = append(g.Layout.Columns, Column{Title: titles[k], X: x, Width: w})
		g.Layout.NodeWidth = max(g.Layout.NodeWidth, w)
		x += w + levelGutter
	}
	g.Layout.NodeHeight = levelTall
	g.Layout.Width = x - levelGutter + levelLeft
	newPlacer(&g).place()
	sortNodes(&g)
	slices.SortFunc(g.Edges, func(a, b Edge) int { return strings.Compare(a.ID, b.ID) })
	return g
}

// placer gives the boxes their places, from top to bottom in the order in
// which they were added.
type placer struct {
	g     *Graph
	byID  map[string]*Node
	below map[string][]*Node
	y     int
	rows  [levels]int
}

func newPlacer(g *Graph) *placer {
	p := &placer{g: g, byID: map[string]*Node{}, below: map[string][]*Node{}, y: levelTop}
	parent := map[string]string{}
	for i := range g.Edges {
		if e := &g.Edges[i]; e.Kind == EdgeOwns || e.Kind == EdgeControls {
			if _, ok := parent[e.To]; !ok {
				parent[e.To] = e.From
			}
		}
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		p.byID[n.ID] = n
		if from := parent[n.ID]; from != "" {
			p.below[from] = append(p.below[from], n)
		}
	}
	return p
}

func (p *placer) place() {
	p.put(p.byID[p.g.Root], levelTop)
	var rest *Node
	frame := -1
	for i := range p.g.Nodes {
		n := &p.g.Nodes[i]
		if n.Group != nil && n.Group.Kind == GroupMore {
			rest = n
			continue
		}
		if n.Column != atComponent {
			continue
		}
		if frame >= 0 && p.g.Layout.Frames[frame].Group != n.MemberOf {
			p.closeFrame(frame)
			frame = -1
		}
		p.row(n)
		if n.Kind == KindGroup && n.Fold.Open {
			frame = p.openFrame(n.ID)
		}
	}
	if frame >= 0 {
		p.closeFrame(frame)
	}
	if rest != nil {
		rest.Column = atComponent
		p.row(rest)
	}
	p.g.Layout.Height = max(p.y, levelTop+levelTall) + levelTop
	for i := range p.g.Edges {
		p.g.Edges[i].Route = levelRoute(p.g, p.byID[p.g.Edges[i].From], p.byID[p.g.Edges[i].To])
	}
}

// row places a box of the column Component, with what stands beside it.
func (p *placer) row(n *Node) {
	switch {
	case n.Fold != nil && !n.Fold.Open:
		p.put(n, p.y)
		p.y += levelLow + levelGap + 2
	case n.Kind == KindSource, n.Kind == KindPackage:
		p.put(n, p.y)
		p.y += levelTall + 2*levelGap
	case n.Kind == KindGroup:
		p.put(n, p.y)
		p.y += levelTall + levelGap
	default:
		p.component(n)
	}
}

// put places one box at the height y.
func (p *placer) put(n *Node, y int) {
	n.X, n.Y, n.Height = p.g.Layout.Columns[n.Column].X, y, levelTall
	if n.Fold != nil && !n.Fold.Open {
		n.Height = levelLow
	}
	n.Row = p.rows[n.Column]
	p.rows[n.Column]++
}

// component places an open component. Its objects stand close together, and
// what the cluster made goes down in its own columns beside them.
func (p *placer) component(n *Node) {
	p.put(n, p.y)
	own, side := p.y, p.y
	for _, o := range p.below[n.ID] {
		at := own
		if len(p.below[o.ID]) > 0 {
			at = max(own, side)
			side = p.children(o, at)
		}
		p.put(o, at)
		own = at + levelTall + levelGap
	}
	p.y = max(own, side, p.y+levelTall+levelGap) + levelGap
}

// children places what stands below n from the height y on, and returns where
// the next thing beside it can begin.
func (p *placer) children(n *Node, y int) int {
	for _, c := range p.below[n.ID] {
		p.put(c, y)
		y = max(y+levelTall+levelGap, p.children(c, y))
	}
	return y
}

func (p *placer) openFrame(group string) int {
	cols := p.g.Layout.Columns
	last := cols[atPod]
	p.g.Layout.Frames = append(p.g.Layout.Frames, Frame{
		Group: group,
		X:     cols[atComponent].X - frameLeft,
		Y:     p.y - frameTop,
		Width: last.X + last.Width + frameRight - cols[atComponent].X + frameLeft,
	})
	return len(p.g.Layout.Frames) - 1
}

func (p *placer) closeFrame(i int) {
	f := &p.g.Layout.Frames[i]
	f.Height = p.y - f.Y
	p.y += levelGap + 2
}

// levelRoute runs to the right from the middle of one box, and turns just
// before the other.
func levelRoute(g *Graph, from, to *Node) []Point {
	if from == nil || to == nil {
		return []Point{}
	}
	sx, sy := from.X+g.Layout.Columns[from.Column].Width, from.Y+from.Height/2
	ex, ey := to.X, to.Y+to.Height/2
	turn := ex - levelTurn
	return []Point{{sx, sy}, {turn, sy}, {turn, ey}, {ex, ey}}
}
