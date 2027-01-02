package graph

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

const (
	shopRoot     = "mi:commerce/commerce"
	shopFamilies = "grp:configuration/mi/commerce/commerce/"
	shopRBAC     = shopFamilies + "rbac"
)

// shopComp is the id of a component of the very large app.
func shopComp(name string) string { return "comp:mi/commerce/commerce/" + name }

// xComp is the id of a component of an app that detail made.
func xComp(name string) string { return "comp:mi/ns/x/" + name }

// The columns of a graph by level, from the left.
const (
	levelRoot = iota
	levelComponent
	levelObject
	levelBetween
	levelPod
)

// inColumn returns the ids of the nodes of one column, from the top.
func inColumn(g Graph, col int) []string {
	var ns []*Node
	for i := range g.Nodes {
		if g.Nodes[i].Column == col {
			ns = append(ns, &g.Nodes[i])
		}
	}
	slices.SortStableFunc(ns, func(a, b *Node) int { return a.Y - b.Y })
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = n.ID
	}
	return out
}

// openComponents returns the ids of the components that show an object.
func openComponents(g Graph) []string {
	set := map[string]bool{}
	for i := range g.Edges {
		if e := &g.Edges[i]; e.Kind == EdgeOwns {
			set[e.From] = true
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// foldOf is what a node says about its folding. A node that says nothing
// fails the test.
func foldOf(t *testing.T, g Graph, id string) NodeFold {
	t.Helper()
	f := nodeByID(t, g, id).Fold
	if f == nil {
		t.Errorf("%s does not say what it folds", id)
		return NodeFold{}
	}
	return *f
}

// drawn counts the boxes of a graph: every node, but for a family that is
// open, because its components are counted.
func drawn(g Graph) int {
	n := 0
	for i := range g.Nodes {
		if f := g.Nodes[i].Fold; g.Nodes[i].Kind == KindGroup && f != nil && f.Open {
			continue
		}
		n++
	}
	return n
}

// checkCount compares what a graph says about its boxes with its nodes.
func checkCount(t *testing.T, g Graph, folds bool, shown, total int) {
	t.Helper()
	if g.Folding == nil {
		t.Errorf("the graph does not say how many boxes it draws, want %d of %d", shown, total)
		return
	}
	if want := (Folding{Folds: folds, Shown: shown, Total: total}); *g.Folding != want {
		t.Errorf("folding = %+v, want %+v", *g.Folding, want)
	}
	if got := drawn(g); got != shown {
		t.Errorf("%d boxes are drawn, want %d", got, shown)
	}
}

// running is a component with a Deployment of n Pods below one ReplicaSet and,
// for each name in more, a ConfigMap. It is 3 boxes and its Pods and its
// ConfigMaps.
func running(name string, n int, more ...string) readmodel.Component {
	dep, rs := ref("apps", "Deployment", name), ref("apps", "ReplicaSet", name+"-1")
	children := make([]readmodel.RuntimeChild, 0, 1+n)
	children = append(children, child(rs, dep))
	for i := range n {
		children = append(children, child(ref("", "Pod", fmt.Sprintf("%s-1-%02d", name, i)), rs))
	}
	objs := make([]readmodel.InventoryObject, 0, 1+len(more))
	objs = append(objs, object(dep, children...))
	for _, m := range more {
		objs = append(objs, cm(m))
	}
	return config(name, objs...)
}

// podOf is the id of a Pod of a component that running made.
func podOf(name string, i int) string {
	return fmt.Sprintf("obj:_/Pod/ns/%s-1-%02d", name, i)
}

// inState returns c with the health state, which its workload has too.
func inState(c readmodel.Component, state health.State) readmodel.Component {
	c.Health.State = state
	c.Objects[0].Health.State = state
	return c
}

// holding returns d with the standing of the claim that it holds by name.
func holding(d readmodel.InstanceDetail, name string, v health.Verdict) readmodel.InstanceDetail {
	matches := true
	d.ProviderOf = append(d.ProviderOf, readmodel.ProviderClaim{
		Registration: name, Access: health.AccessOK, ProviderRefMatches: &matches,
		Standing: health.Registration{Accepted: v == health.VerdictAccepted, Active: v == health.VerdictAccepted, Verdict: v},
	})
	return d
}

func TestPodinfoByLevel(t *testing.T) {
	d := newCluster(t, f1(t), readmodeltest.AllowAll).instance(t, "default", "podinfo")
	g := Instance(d, Options{Components: Fold})
	if want := []string{"ModuleInstance", "Component", "Object", "ReplicaSet", "Pod"}; !slices.Equal(titles(g), want) {
		t.Fatalf("columns = %v, want %v", titles(g), want)
	}
	if countKind(g, KindModule) != 0 {
		t.Error("a graph by level has a module node")
	}
	for col, want := range [][]string{
		levelRoot:      {"mi:default/podinfo"},
		levelComponent: {"comp:mi/default/podinfo/podinfo"},
		levelObject:    {"obj:apps/Deployment/default/podinfo-podinfo", "obj:_/Service/default/podinfo-podinfo"},
		levelBetween:   {"obj:apps/ReplicaSet/default/podinfo-podinfo-d9585d794"},
		levelPod:       {"obj:_/Pod/default/podinfo-podinfo-d9585d794-67j74", "obj:_/Pod/default/podinfo-podinfo-d9585d794-74b7v"},
	} {
		if got := inColumn(g, col); !slices.Equal(got, want) {
			t.Errorf("column %d holds %v, want %v", col, got, want)
		}
	}
	for i := range g.Nodes {
		if g.Nodes[i].Fold != nil {
			t.Errorf("%s says that it folds, in an app that is open completely", g.Nodes[i].ID)
		}
	}
	checkCount(t, g, false, 7, 7)
}

// TestThePodsStandInTheLastColumn: whatever makes them, and the column before
// them names the kinds between an object and its Pods.
func TestThePodsStandInTheLastColumn(t *testing.T) {
	sts, dep, rs := ref("apps", "StatefulSet", "db"), ref("apps", "Deployment", "web"), ref("apps", "ReplicaSet", "web-1")
	cron, job := ref("batch", "CronJob", "nightly"), ref("batch", "Job", "nightly-1")
	own := ref("batch", "Job", "once")
	pod := func(n string, owner readmodel.ObjectRef) readmodel.RuntimeChild {
		return child(ref("", "Pod", n), owner)
	}
	db := config("db", object(sts, pod("db-0", sts), pod("db-1", sts)))
	web := config("web", object(dep, child(rs, dep), pod("web-1-a", rs)))
	nightly := config("nightly", object(cron, child(job, cron), pod("nightly-1-a", job)))
	once := config("once", object(own, pod("once-a", own)))
	for _, tc := range []struct {
		name    string
		in      readmodel.InstanceDetail
		between string   // the title of the column before the Pods; "" for any
		made    []string // the ids in it
		pods    int
	}{
		{"StatefulSet", detail(db), "", nil, 2},
		{"Deployment", detail(web), "ReplicaSet", []string{"obj:apps/ReplicaSet/ns/web-1"}, 1},
		{"CronJob", detail(nightly), "Job", []string{"obj:batch/Job/ns/nightly-1"}, 1},
		{"Job of the app itself", detail(once), "", nil, 1},
		{"all of them", detail(db, web, nightly, once), "ReplicaSet, Job", []string{"obj:batch/Job/ns/nightly-1", "obj:apps/ReplicaSet/ns/web-1"}, 5},
		{"nothing that runs", detail(config("texts", cm("a"))), "", nil, 0},
		{"nothing at all", detail(), "", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := Instance(tc.in, Options{Components: Fold})
			if len(g.Layout.Columns) != 5 {
				t.Fatalf("columns = %v, want five", titles(g))
			}
			got := g.Layout.Columns[levelBetween].Title
			if got == "" || (tc.between != "" && got != tc.between) {
				t.Errorf("the column before the Pods is %q, want %q", got, tc.between)
			}
			if got := g.Layout.Columns[levelPod].Title; got != "Pod" {
				t.Errorf("the last column is %q, want Pod", got)
			}
			if got := inColumn(g, levelBetween); !slices.Equal(got, tc.made) {
				t.Errorf("the column before the Pods holds %v, want %v", got, tc.made)
			}
			pods := inColumn(g, levelPod)
			if len(pods) != tc.pods {
				t.Errorf("the last column holds %v, want %d Pods", pods, tc.pods)
			}
			for _, id := range pods {
				if !strings.HasPrefix(id, "obj:_/Pod/") {
					t.Errorf("the last column holds %s", id)
				}
			}
			checkLayout(t, g)
		})
	}
}

// TestNotAskedForByLevel guards the graph of before: what belongs to a graph
// by level does nothing without Components. The golden files hold the rest.
func TestNotAskedForByLevel(t *testing.T) {
	d := newCluster(t, f1(t), readmodeltest.AllowAll).instance(t, "cert-manager", "cert-manager")
	want := Instance(d, Options{})
	got := Instance(d, Options{
		Close: []string{"comp:mi/cert-manager/cert-manager/controller", "all"},
		First: []string{"comp:mi/cert-manager/cert-manager/webhook"},
		Show:  "obj:rbac.authorization.k8s.io/ClusterRole/_/cert-manager-view",
	})
	if !reflect.DeepEqual(got, want) {
		t.Error("close, first and show changed a graph that is not by level")
	}
	if want.Folding != nil || want.Layout.Frames != nil {
		t.Error("a graph that is not by level says how it folds")
	}
}

func TestASourceAndDependenciesStandFirst(t *testing.T) {
	d := readmodel.PackageDetail{Components: []readmodel.Component{running("a", 1), config("rules", role("r1"), role("r2"))}}
	d.Ref = readmodel.ObjectRef{Group: opmGroup, Version: "v1alpha1", Kind: "ModulePackage", Namespace: "ns", Name: "p"}
	d.Source = readmodel.SourceRef{Kind: "OCIRepository", Name: "zz-release"}
	d.DependsOn = []readmodel.ObjectRef{{Name: "zz-base"}}
	g := Package(d, nil, Options{Components: Folded})
	if got := g.Layout.Columns[0].Title; got != "ModulePackage" {
		t.Errorf("the first column is %q, want ModulePackage", got)
	}
	src := "src:source.toolkit.fluxcd.io/OCIRepository/ns/zz-release"
	want := []string{src, "mp:ns/zz-base", "comp:mp/ns/p/a", "grp:configuration/mp/ns/p/rbac"}
	if got := inColumn(g, levelComponent); !slices.Equal(got, want) {
		t.Errorf("column Component = %v, want %v", got, want)
	}
	for _, e := range []struct {
		kind EdgeKind
		to   string
	}{{EdgeSourcedFrom, src}, {EdgeDependsOn, "mp:ns/zz-base"}, {EdgeHasComponent, "comp:mp/ns/p/a"}} {
		if _, ok := edgeBetween(g, e.kind, "mp:ns/p", e.to); !ok {
			t.Errorf("no %s edge to %s", e.kind, e.to)
		}
	}
	// The package, its source, its dependency, a component and a family. Open,
	// the component of the family stands for it, and there are a Deployment, a
	// ReplicaSet, a Pod and two Roles more.
	checkCount(t, g, true, 5, 10)
	checkLayout(t, g)
}

// TestAPackageWithNothingApplied: the package and its source, and all five
// columns.
func TestAPackageWithNothingApplied(t *testing.T) {
	g := Package(newCluster(t, f1(t), readmodeltest.AllowAll).pkg(t), nil, Options{Components: Fold})
	if want := []string{"ModulePackage", "Component", "Object"}; len(g.Layout.Columns) != 5 || !slices.Equal(titles(g)[:3], want) {
		t.Fatalf("columns = %v, want five that begin with %v", titles(g), want)
	}
	checkCount(t, g, false, 2, 2)
	checkLayout(t, g)
}

// TestALargeAppIsFolded: only what is broken shows what it holds.
func TestALargeAppIsFolded(t *testing.T) {
	g := Instance(commerce(t, false), Options{Components: Fold})
	if got, want := openComponents(g), []string{shopComp("payments")}; !slices.Equal(got, want) {
		t.Errorf("open components = %v, want %v", got, want)
	}
	if n := countKind(g, KindComponent); n != 28 {
		t.Errorf("%d components, want 28: those of a family are one box", n)
	}
	for _, fam := range Families {
		f := foldOf(t, g, shopFamilies+string(fam))
		if f.Open {
			t.Errorf("the family %s is open", fam)
		}
	}
	if n := countKind(g, KindGroup); n != 4 {
		t.Errorf("%d groups, want the 4 families", n)
	}
	if countKind(g, KindObject) != 6 || countKind(g, KindRuntime) != 4 {
		t.Errorf("%d objects and %d that the cluster made, want the 6 and 4 of payments", countKind(g, KindObject), countKind(g, KindRuntime))
	}
	checkCount(t, g, true, 43, readmodeltest.CommerceBoxes)
}

// TestASmallAppIsOpen: an app of 12 boxes with two ConfigMaps in one
// component, and one with 8 Pods of one parent, have no group at all.
func TestASmallAppIsOpen(t *testing.T) {
	for _, tc := range []struct {
		name  string
		in    readmodel.InstanceDetail
		boxes int
	}{
		// 1, a component, a Deployment, a ReplicaSet, 4 Pods, a ConfigMap, and
		// a component with two ConfigMaps.
		{"12 boxes", detail(running("web", 4, "web-config"), config("texts", cm("en"), cm("sv"))), 12},
		{"8 Pods", detail(running("web", 8)), 12},
		{"only configuration", detail(config("a", role("r1"), role("r2")), config("b", crd("c1"), crd("c2"))), 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := Instance(tc.in, Options{Components: Fold})
			if n := countKind(g, KindGroup); n != 0 {
				t.Errorf("%d groups, want none", n)
			}
			checkCount(t, g, false, tc.boxes, tc.boxes)
			checkLayout(t, g)
		})
	}
}

// TestWhereAnAppBecomesLarge: 40 boxes are open, 41 fold.
func TestWhereAnAppBecomesLarge(t *testing.T) {
	// The app, and components of 3 boxes and their Pods.
	app := func(pods int) readmodel.InstanceDetail {
		return detail(running("a", 5), running("b", 5), running("c", 5), running("d", 5), running("e", pods))
	}
	for _, tc := range []struct {
		pods, boxes int
		folds       bool
	}{{3, 39, false}, {4, 40, false}, {5, 41, true}} {
		g := Instance(app(tc.pods), Options{Components: Fold})
		shown := tc.boxes
		if tc.folds {
			shown = 6
		}
		t.Run(fmt.Sprint(tc.boxes), func(t *testing.T) { checkCount(t, g, tc.folds, shown, tc.boxes) })
	}
}

// TestFoldedAndOpenWhateverTheSize: an app that shrank stays folded, and one
// that grew stays open.
func TestFoldedAndOpenWhateverTheSize(t *testing.T) {
	small := kiosk(t, false)
	g := Instance(small, Options{Components: Folded})
	checkCount(t, g, true, 6, readmodeltest.KioskBoxes)
	if got := openComponents(g); len(got) != 0 {
		t.Errorf("an app of 38 boxes that is asked for folded has %v open", got)
	}
	checkCount(t, Instance(small, Options{Components: Fold}), false, readmodeltest.KioskBoxes, readmodeltest.KioskBoxes)

	grew := readmodeltest.KioskBoxes + 5
	checkCount(t, Instance(kiosk(t, true), Options{Components: Open}), false, grew, grew)

	all := Instance(commerce(t, false), Options{Components: Open})
	checkCount(t, all, false, readmodeltest.CommerceBoxes, readmodeltest.CommerceBoxes)
	if n := countKind(all, KindGroup); n != 0 {
		t.Errorf("an app that is asked for open has %d groups", n)
	}
}

// TestManyPodsOfOneParentAreOneBox: in a large app, more than 5 of them, until
// expand names their group.
func TestManyPodsOfOneParentAreOneBox(t *testing.T) {
	d := detail(running("five", 5), running("six", 6))
	group := "grp:pods/obj/apps/ReplicaSet/ns/six-1"
	g := Instance(d, Options{Components: Folded, Expand: []string{xComp("five"), xComp("six")}})
	n := nodeByID(t, g, group)
	if n.Group == nil || n.Group.Kind != GroupPods || len(n.Group.Members) != 6 || n.Label != "6 Pods" || n.Column != levelPod {
		t.Errorf("the group of Pods = %+v, %q in column %d, want 6 Pods in column %d", n.Group, n.Label, n.Column, levelPod)
	}
	if !hasNode(g, podOf("five", 4)) || hasNode(g, podOf("six", 0)) {
		t.Error("5 Pods are to be boxes of their own, and 6 are not")
	}
	open := Instance(d, Options{Components: Folded, Expand: []string{xComp("six"), group}})
	if hasNode(open, group) {
		t.Error("the group is drawn beside its Pods")
	}
	for i := range 6 {
		if got := nodeByID(t, open, podOf("six", i)).MemberOf; got != group {
			t.Errorf("Pod %d is a member of %q, want %q", i, got, group)
		}
	}
	// The Pods of a DaemonSet have the DaemonSet itself as their parent.
	agent := Instance(commerce(t, false), Options{Components: Fold, Expand: []string{shopComp("log-agent")}})
	if n := nodeByID(t, agent, "grp:pods/obj/apps/DaemonSet/commerce/commerce-log-agent"); n.Column != levelPod || n.Health.State != health.Healthy {
		t.Errorf("the Pods of the DaemonSet stand in column %d and are %s", n.Column, n.Health.State)
	}
}

// TestComponentsStandByTheirState: broken, not known, on its way, well, and by
// name among those that are alike.
func TestComponentsStandByTheirState(t *testing.T) {
	d := detail(
		running("b-well", 1),
		inState(running("c-going", 1), health.Progressing),
		config("a-rules", role("r1"), role("r2")),
		inState(running("e-unknown", 1), health.Unknown),
		inState(running("z-broken", 1), health.Degraded),
		running("a-well", 1),
		inState(running("y-gone", 1), health.Missing),
	)
	want := []string{xComp("y-gone"), xComp("z-broken"), xComp("e-unknown"), xComp("c-going"), xComp("a-well"), xComp("b-well"), "grp:configuration/mi/ns/x/rbac"}
	g := Instance(d, Options{Components: Folded})
	if got := inColumn(g, levelComponent); !slices.Equal(got, want) {
		t.Errorf("components = %v, want %v", got, want)
	}
	if got, want := openComponents(g), []string{xComp("y-gone"), xComp("z-broken")}; !slices.Equal(got, want) {
		t.Errorf("open = %v, want the broken ones %v", got, want)
	}
	slices.Reverse(d.Components)
	if !reflect.DeepEqual(Instance(d, Options{Components: Folded}), g) {
		t.Error("the order of the inventory changed the graph")
	}
	shop := inColumn(Instance(commerce(t, false), Options{Components: Fold}), levelComponent)
	begin := []string{shopComp("payments"), shopComp("search"), shopComp("accounts"), shopComp("admin")}
	end := []string{shopFamilies + "crds", shopRBAC, shopFamilies + "webhooks", shopFamilies + "other"}
	if len(shop) != 32 || !slices.Equal(shop[:4], begin) || !slices.Equal(shop[28:], end) {
		t.Errorf("column Component of the large app = %v", shop)
	}
}

// TestABrokenComponentOfConfiguration stands open at the top when the page is
// loaded. On an open page nothing may jump: there the line of its family says
// that something in it is broken, and one that was repaired stays at its place.
func TestABrokenComponentOfConfiguration(t *testing.T) {
	const rbac = "grp:configuration/mi/ns/x/rbac"
	rules := func(state health.State) readmodel.InstanceDetail {
		b := inState(config("b-rules", role("r2")), state)
		b.Objects[0].Health.State = state
		return detail(running("a-web", 1), config("a-rules", role("r1")), b, config("c-rules", role("r3")))
	}
	bad, web := xComp("b-rules"), xComp("a-web")

	g := Instance(rules(health.Missing), Options{Components: Folded})
	if got, want := inColumn(g, levelComponent), []string{bad, web, rbac}; !slices.Equal(got, want) {
		t.Errorf("loaded, the components are %v, want %v", got, want)
	}
	if got := openComponents(g); !slices.Equal(got, []string{bad}) {
		t.Errorf("loaded, open = %v, want %v", got, bad)
	}
	if n := nodeByID(t, g, rbac); n.Health.State != health.Healthy || len(n.Group.Members) != 2 {
		t.Errorf("the family of the others = %+v, %+v", n.Health, n.Group)
	}

	for name, first := range map[string][]string{"with a workload": {web, rbac}, "with a family alone": {rbac}} {
		g := Instance(rules(health.Missing), Options{Components: Folded, First: first})
		if got, want := inColumn(g, levelComponent), []string{web, rbac}; !slices.Equal(got, want) {
			t.Errorf("%s: it broke on an open page, and the components are %v, want %v", name, got, want)
		}
		if n := nodeByID(t, g, rbac); n.Health.State != health.Missing || foldOf(t, g, rbac).ObjectsState != health.Missing {
			t.Errorf("%s: the family that holds something missing = %+v, %+v", name, n.Health, n.Fold)
		}
	}

	g = Instance(rules(health.Healthy), Options{Components: Folded, First: []string{bad, web, rbac}, Expand: []string{bad}})
	if got, want := inColumn(g, levelComponent), []string{bad, web, rbac}; !slices.Equal(got, want) {
		t.Errorf("it was repaired on an open page, and the components are %v, want %v", got, want)
	}

	// In a family that is open, the order stays too.
	a, c := xComp("a-rules"), xComp("c-rules")
	g = Instance(rules(health.Missing), Options{Components: Folded, First: []string{web, rbac, a, bad, c}, Expand: []string{rbac}})
	if got, want := inColumn(g, levelComponent), []string{web, rbac, a, bad, c}; !slices.Equal(got, want) {
		t.Errorf("it broke in an open family, and the components are %v, want %v", got, want)
	}
}

// TestFlapping: a Pod that crashes again and again marks everything above it up
// to the app, and nothing else.
func TestFlapping(t *testing.T) {
	flaps := health.ObjectHealth{State: health.Degraded, Reason: "CrashLoopBackOff"}
	bad := running("bad", 7)
	for i := range bad.Objects[0].Children {
		if c := &bad.Objects[0].Children[i]; c.Ref.Kind == kindPod {
			c.Health = flaps
			break
		}
	}
	bad.Objects[0].Health, bad.Health.State, bad.Health.Flapping = flaps, health.Degraded, true
	d := detail(bad, running("good", 1))
	d.Health.Flapping = true
	g := Instance(d, Options{Components: Open})
	marked := 0
	for i := range g.Nodes {
		if h := g.Nodes[i].Health; h != nil && h.Flapping {
			marked++
		}
	}
	// The app, the component, its workload and the box of the seven Pods.
	if marked != 4 || !nodeByID(t, g, xComp("bad")).Health.Flapping || nodeByID(t, g, xComp("good")).Health.Flapping {
		t.Errorf("%d nodes are marked as flapping, want the app, the component bad, its workload and its Pods", marked)
	}
}

// TestAnOpenComponentBeginsWithItsWorkload: then the other objects by kind and
// name.
func TestAnOpenComponentBeginsWithItsWorkload(t *testing.T) {
	g := Instance(commerce(t, false), Options{Components: Fold})
	obj := func(group, kind, name string) string {
		return "obj:" + group + "/" + kind + "/commerce/commerce-payments" + name
	}
	want := []string{obj("apps", "Deployment", ""), obj("_", "ConfigMap", "-config"), obj("networking.k8s.io", "NetworkPolicy", ""),
		obj("policy", "PodDisruptionBudget", ""), obj("_", "Service", ""), obj("_", "ServiceAccount", "")}
	if got := inColumn(g, levelObject); !slices.Equal(got, want) {
		t.Errorf("objects of payments = %v, want %v", got, want)
	}
	two := Instance(detail(config("web", cm("b"), cm("a"), running("web", 1).Objects[0])), Options{Components: Open})
	if got, want := inColumn(two, levelObject), []string{"obj:apps/Deployment/ns/web", "obj:_/ConfigMap/ns/a", "obj:_/ConfigMap/ns/b"}; !slices.Equal(got, want) {
		t.Errorf("objects = %v, want %v", got, want)
	}
}

// TestAClaimThatIsNotAccepted: refused is broken, whatever the health is. Any
// other standing but accepted is said, and the component stays folded.
func TestAClaimThatIsNotAccepted(t *testing.T) {
	base := detail(running("a", 1), config("claim", reg("p.q"), cm("m")), config("maps", cm("m1"), cm("m2")))
	for _, tc := range []struct {
		verdict health.Verdict
		open    bool
		says    health.Verdict
	}{
		{health.VerdictRefused, true, health.VerdictRefused},
		{health.VerdictPending, false, health.VerdictPending},
		{health.VerdictRemovalBlocked, false, health.VerdictRemovalBlocked},
		{health.VerdictUnknown, false, health.VerdictUnknown},
		{health.VerdictAccepted, false, ""},
	} {
		t.Run(string(tc.verdict), func(t *testing.T) {
			g := Instance(holding(base, "p.q", tc.verdict), Options{Components: Folded})
			f := foldOf(t, g, xComp("claim"))
			if f.Open != tc.open || f.Claim != tc.says || f.Objects != 2 {
				t.Errorf("the component with the claim = %+v, want open %t, claim %q and 2 objects", f, tc.open, tc.says)
			}
			if n := nodeByID(t, g, xComp("claim")); n.MemberOf != "" {
				t.Errorf("the component with the claim is in %s", n.MemberOf)
			}
			if fam := nodeByID(t, g, "grp:configuration/mi/ns/x/other"); slices.Contains(fam.Group.Members, "claim") {
				t.Error("the family names the component with the claim")
			}
			if col := inColumn(g, levelComponent); len(col) == 0 || (col[0] == xComp("claim")) != tc.open {
				t.Errorf("the components are %v, and the claim is %s", col, tc.verdict)
			}
			if foldOf(t, g, xComp("a")).Claim != "" {
				t.Error("a component without a claim says one")
			}
		})
	}
	// A claim that the reader may not read says nothing.
	g := Instance(base, Options{Components: Folded})
	if f := foldOf(t, g, xComp("claim")); f.Open || f.Claim != "" {
		t.Errorf("a claim that was not read = %+v", f)
	}
}

func TestAComponentInsideAnOpenFamily(t *testing.T) {
	d := commerce(t, false)
	g := Instance(d, Options{Components: Fold, Expand: []string{shopRBAC, shopComp("view-rbac")}})
	if got, want := openComponents(g), []string{shopComp("payments"), shopComp("view-rbac")}; !slices.Equal(got, want) {
		t.Errorf("open = %v, want %v", got, want)
	}
	fam := foldOf(t, g, shopRBAC)
	if !fam.Open || fam.Objects != 44 {
		t.Errorf("the open family = %+v, want open with 44 objects", fam)
	}
	members := 0
	for i := range g.Nodes {
		if n := &g.Nodes[i]; n.MemberOf == shopRBAC {
			members++
			if f := foldOf(t, g, n.ID); f.Objects != 2 || f.Open != (n.ID == shopComp("view-rbac")) {
				t.Errorf("%s = %+v", n.ID, f)
			}
		}
	}
	if members != 22 {
		t.Errorf("%d components are in the family, want 22", members)
	}
	if foldOf(t, g, shopFamilies+"crds").Open {
		t.Error("another family is open too")
	}
	// Its 22 components in place of its line, and the 2 objects of one.
	checkCount(t, g, true, 43-1+22+2, readmodeltest.CommerceBoxes)
	// A component whose family is folded is not seen.
	if hasNode(Instance(d, Options{Components: Fold, Expand: []string{shopComp("view-rbac")}}), shopComp("view-rbac")) {
		t.Error("a component of a family that is folded is drawn")
	}
}

// TestWhatIsOpenIsNamed: expand and close, one by one and for everything.
func TestWhatIsOpenIsNamed(t *testing.T) {
	d := commerce(t, false)
	// Open, cart draws 6 objects, a ReplicaSet and 4 Pods more, mail 5, 1 and 2.
	pay, cart := shopComp("payments"), shopComp("cart")
	total := readmodeltest.CommerceBoxes
	for _, tc := range []struct {
		name  string
		opts  Options
		open  []string
		shown int
	}{
		{"two at once", Options{Expand: []string{cart, shopComp("mail")}}, []string{cart, shopComp("mail"), pay}, 43 + 11 + 8},
		{"the same twice", Options{Expand: []string{cart, cart}}, []string{cart, pay}, 43 + 11},
		{"the broken one closed", Options{Close: []string{pay}}, nil, 33},
		{"expand wins over close", Options{Expand: []string{cart}, Close: []string{cart}}, []string{cart, pay}, 43 + 11},
		{"an id of nothing", Options{Expand: []string{shopComp("no-such"), "", "grp:configuration/mi/other/app/rbac"}, Close: []string{"obj:x"}}, []string{pay}, 43},
		{"close everything", Options{Close: []string{"all"}}, nil, 33},
		{"close everything but one", Options{Close: []string{"all"}, Expand: []string{cart}}, []string{cart}, 33 + 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Components = Fold
			g := Instance(d, tc.opts)
			if got := openComponents(g); !slices.Equal(got, tc.open) {
				t.Errorf("open = %v, want %v", got, tc.open)
			}
			checkCount(t, g, true, tc.shown, total)
			checkLayout(t, g)
		})
	}
	all := Instance(d, Options{Components: Fold, Expand: []string{"all"}})
	checkCount(t, all, true, total, total)
	if n := len(openComponents(all)); n != 28+33 {
		t.Errorf("%d components are open, want all 61", n)
	}
	but := Instance(d, Options{Components: Fold, Expand: []string{"all"}, Close: []string{pay, shopFamilies + "other"}})
	// payments without its 10, and 8 components with 16 ConfigMaps as one line.
	checkCount(t, but, true, total-10-24+1, total)
	if slices.Contains(openComponents(but), pay) {
		t.Error("close=payments did nothing beside expand=all")
	}
}

// TestAnIDOfNothingChangesNothing: the graph is the same as without it.
func TestAnIDOfNothingChangesNothing(t *testing.T) {
	d := detail(running("a", 2), inState(running("b", 2), health.Degraded))
	want := Instance(d, Options{Components: Folded})
	checkCount(t, want, true, 7, 11)
	nothing := []string{xComp("gone"), "nonsense", ""}
	for name, opts := range map[string]Options{
		"expand": {Expand: nothing}, "close": {Close: nothing}, "first": {First: nothing}, "show": {Show: "obj:_/Pod/ns/gone"},
	} {
		opts.Components = Folded
		if !reflect.DeepEqual(Instance(d, opts), want) {
			t.Errorf("%s with ids of nothing changed the graph", name)
		}
	}
}

// TestWhatTheReaderSeesStays: after a rollout the order is the one of before,
// and nothing opens or folds because its health changed.
func TestWhatTheReaderSeesStays(t *testing.T) {
	pay, acc := shopComp("payments"), shopComp("accounts")
	d := commerce(t, true)
	g := Instance(d, Options{Components: Folded, First: []string{pay, acc}, Expand: []string{pay}})
	col := inColumn(g, levelComponent)
	if want := []string{pay, acc, shopComp("search"), shopComp("admin")}; len(col) != 32 || !slices.Equal(col[:4], want) {
		t.Errorf("the components are %v, want 32 that begin with %v: the two named, then by state and name", col, want)
	}
	if got := openComponents(g); !slices.Equal(got, []string{pay}) {
		t.Errorf("open = %v, want payments alone", got)
	}
	n := nodeByID(t, g, acc)
	if n.Health.State != health.Degraded || foldOf(t, g, acc).PodsState != health.Degraded {
		t.Errorf("accounts = %+v, %+v, want Degraded while it is folded", n.Health, n.Fold)
	}
	// Loaded again, without first, the broken one is first and open.
	again := Instance(d, Options{Components: Fold, Expand: []string{pay}})
	if got := inColumn(again, levelComponent); len(got) == 0 || got[0] != acc {
		t.Errorf("loaded again the components are %v, want accounts first", got)
	}
	if got := openComponents(again); !slices.Equal(got, []string{acc, pay}) {
		t.Errorf("loaded again has %v open, want accounts and payments", got)
	}
}

// TestComponentsThatFirstDoesNotName: a new one stands below, also when it is
// broken, and one that is gone or named twice leaves no trace.
func TestComponentsThatFirstDoesNotName(t *testing.T) {
	d := detail(running("a", 1), running("b", 1), inState(running("new-bad", 1), health.Degraded), running("new", 1))
	g := Instance(d, Options{Components: Folded, First: []string{xComp("b"), xComp("gone"), xComp("a"), xComp("b")}})
	if got, want := inColumn(g, levelComponent), []string{xComp("b"), xComp("a"), xComp("new-bad"), xComp("new")}; !slices.Equal(got, want) {
		t.Errorf("components = %v, want %v", got, want)
	}
	if got := openComponents(g); !slices.Equal(got, []string{xComp("new-bad")}) {
		t.Errorf("open = %v, want the new one that is broken", got)
	}
}

func TestTheWayToANodeIsOpen(t *testing.T) {
	d := detail(running("a", 1), running("eight", 8), inState(running("bad", 1), health.Degraded), config("rules-a", role("r1")), config("rules-b", role("r2")))
	pods, family := "grp:pods/obj/apps/ReplicaSet/ns/eight-1", "grp:configuration/mi/ns/x/rbac"
	for _, tc := range []struct {
		name string
		opts Options
		sees string
		open []string // nil: not said
	}{
		{"a Pod", Options{Show: podOf("eight", 7)}, podOf("eight", 7), []string{xComp("bad"), xComp("eight")}},
		{"a Pod whose way is closed by name", Options{Show: podOf("eight", 7), Close: []string{xComp("eight"), pods, "all"}}, podOf("eight", 7), []string{xComp("eight")}},
		{"a ReplicaSet", Options{Show: "obj:apps/ReplicaSet/ns/eight-1"}, "obj:apps/ReplicaSet/ns/eight-1", []string{xComp("bad"), xComp("eight")}},
		{"an object of a family", Options{Show: "obj:rbac.authorization.k8s.io/Role/ns/r2"}, "obj:rbac.authorization.k8s.io/Role/ns/r2", []string{xComp("bad"), xComp("rules-b")}},
		{"a component of a family", Options{Show: xComp("rules-a")}, xComp("rules-a"), nil},
		{"a component that first names", Options{Show: podOf("a", 0), First: []string{xComp("eight"), xComp("a"), xComp("bad")}}, podOf("a", 0), []string{xComp("a")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Components = Folded
			g := Instance(d, tc.opts)
			if !hasNode(g, tc.sees) {
				t.Errorf("%s is not drawn", tc.sees)
			}
			if got := openComponents(g); tc.open != nil && !slices.Equal(got, tc.open) {
				t.Errorf("open = %v, want %v", got, tc.open)
			}
			if hasNode(g, podOf("eight", 7)) && !hasNode(g, podOf("eight", 0)) {
				t.Error("one Pod is drawn without the others beside it")
			}
			checkLayout(t, g)
		})
	}
	g := Instance(d, Options{Components: Folded, Show: "obj:rbac.authorization.k8s.io/Role/ns/r2"})
	if !foldOf(t, g, family).Open {
		t.Error("the family that holds the node is folded")
	}
}

// TestAFoldedBoxSaysWhatItStandsFor: how many objects and Pods, and the worst
// of each, open or not.
func TestAFoldedBoxSaysWhatItStandsFor(t *testing.T) {
	d := commerce(t, false)
	pay := shopComp("payments")
	closed, open := Instance(d, Options{Components: Fold, Close: []string{pay}}), Instance(d, Options{Components: Fold, Expand: []string{shopRBAC}})
	for _, tc := range []struct {
		g    Graph
		id   string
		want NodeFold
	}{
		{closed, pay, NodeFold{Objects: 6, ObjectsState: health.Degraded, Pods: 3, PodsState: health.Degraded}},
		{open, pay, NodeFold{Open: true, Objects: 6, ObjectsState: health.Degraded, Pods: 3, PodsState: health.Degraded}},
		{closed, shopComp("search"), NodeFold{Objects: 6, ObjectsState: health.Progressing, Pods: 3, PodsState: health.Progressing}},
		{closed, shopComp("storefront"), NodeFold{Objects: 8, ObjectsState: health.Healthy, Pods: 14, PodsState: health.Healthy}},
		{closed, shopComp("cleanup"), NodeFold{Objects: 3, ObjectsState: health.Healthy, Pods: 1, PodsState: health.Healthy}},
		{closed, shopFamilies + "crds", NodeFold{Objects: 12, ObjectsState: health.Healthy}},
		{closed, shopRBAC, NodeFold{Objects: 44, ObjectsState: health.Healthy}},
		{open, shopRBAC, NodeFold{Open: true, Objects: 44, ObjectsState: health.Healthy}},
		{closed, shopFamilies + "webhooks", NodeFold{Objects: 3, ObjectsState: health.Healthy}},
		{closed, shopFamilies + "other", NodeFold{Objects: 16, ObjectsState: health.Healthy}},
	} {
		if got := foldOf(t, tc.g, tc.id); got != tc.want {
			t.Errorf("%s says %+v, want %+v", tc.id, got, tc.want)
		}
	}
}

// TestAFoldedBoxOfWhatMayNotBeRead: what the reader may not see is counted,
// because the inventory names it, and nothing says that it is well.
func TestAFoldedBoxOfWhatMayNotBeRead(t *testing.T) {
	a := readmodeltest.Commerce()
	c := newCluster(t, readmodeltest.WithApp(t, f1(t), a), readmodeltest.DenyResources("clusterroles", "clusterrolebindings"))
	g := Instance(c.instance(t, a.Namespace, a.Name), Options{Components: Fold})
	f := foldOf(t, g, shopRBAC)
	if f.Objects != 44 || f.ObjectsState == health.Healthy {
		t.Errorf("the family of 44 objects that may not be read = %+v, want 44 and not Healthy", f)
	}
	if h := nodeByID(t, g, shopRBAC).Health; h == nil || !h.Partial {
		t.Errorf("its health = %+v, want one that says that something is left out", h)
	}
}

// TestHiddenReplicaSetsAreNoBoxes: a ReplicaSet scaled to zero is counted only
// where it is shown.
func TestHiddenReplicaSetsAreNoBoxes(t *testing.T) {
	zero := int64(0)
	c := running("web", 2)
	old := child(ref("apps", "ReplicaSet", "web-0"), ref("apps", "Deployment", "web"))
	old.Replicas = &zero
	c.Objects[0].Children = append(c.Objects[0].Children, old)
	checkCount(t, Instance(detail(c), Options{Components: Fold}), false, 6, 6)
	checkCount(t, Instance(detail(c), Options{Components: Fold, ShowScaledDown: true}), false, 7, 7)
}

// TestAtMostSixHundredBoxes: one box at the end of the components counts the
// rest, with the worst of what it stands for.
func TestAtMostSixHundredBoxes(t *testing.T) {
	app := func(components int) readmodel.InstanceDetail {
		cs := make([]readmodel.Component, 0, components)
		for i := range components {
			name := fmt.Sprintf("c%03d", i)
			cs = append(cs, config(name, object(ref("apps", "Deployment", name)), cm(name)))
		}
		return detail(cs...)
	}
	d := app(233) // 1 and 233 times 3
	g := Instance(d, Options{Components: Fold, Expand: []string{"all"}})
	if len(g.Nodes) != LevelNodeCap {
		t.Fatalf("%d boxes are drawn, want %d", len(g.Nodes), LevelNodeCap)
	}
	checkCount(t, g, true, LevelNodeCap, 700)
	rest := func(g Graph) Node {
		col := inColumn(g, levelComponent)
		if len(col) == 0 {
			t.Fatal("the column Component is empty")
		}
		return nodeByID(t, g, col[len(col)-1])
	}
	last := rest(g)
	if last.Group == nil || last.Group.Kind != GroupMore || last.Label != "101 more nodes" {
		t.Errorf("the last box of the components = %q, %+v, want 101 more nodes", last.Label, last.Group)
	} else {
		hidden := 0
		for _, k := range last.Group.Hidden {
			hidden += k.Count
		}
		if hidden != 101 || len(last.Group.Hidden) < 2 {
			t.Errorf("the rest by kind = %v, want 101 of more than one kind", last.Group.Hidden)
		}
	}
	checkLayout(t, g)

	// What is broken stands first, so it is among the 600, and of several
	// hundred that are missing the rest still says so.
	for i := range d.Components {
		d.Components[i] = inState(d.Components[i], health.Missing)
	}
	g = Instance(d, Options{Components: Fold})
	if h := rest(g).Health; h == nil || h.State != health.Missing {
		t.Errorf("the health of the rest = %+v, want Missing", h)
	}
	// One box less needs no such box.
	exact := detail(append(app(199).Components, config("z", cm("z")))...) // 1, 597 and 2
	checkCount(t, Instance(exact, Options{Components: Open}), false, 600, 600)
}

// box is the rectangle of a node. Its width is that of its column.
func box(g *Graph, n *Node) rect {
	return rect{id: n.ID, x0: n.X, y0: n.Y, x1: n.X + g.Layout.Columns[n.Column].Width, y1: n.Y + n.Height}
}

// within says that r is inside o.
func (r rect) within(o rect) bool {
	return r.x0 >= o.x0 && r.y0 >= o.y0 && r.x1 <= o.x1 && r.y1 <= o.y1
}

// checkLayout: every box has a size and its place in its column, no two meet,
// and the lines and the frames are as checkLines and checkFrames say.
func checkLayout(t *testing.T, g Graph) {
	t.Helper()
	page := rect{x1: g.Layout.Width, y1: g.Layout.Height}
	boxes := make([]rect, 0, len(g.Nodes))
	at := map[string]rect{}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if n.Column >= len(g.Layout.Columns) || g.Layout.Columns[n.Column].Width <= 0 || n.Height <= 0 {
			t.Fatalf("%s has no size: column %d, height %d", n.ID, n.Column, n.Height)
		}
		b := box(&g, n)
		if n.X != g.Layout.Columns[n.Column].X {
			t.Errorf("%s stands at %d, its column at %d", n.ID, n.X, g.Layout.Columns[n.Column].X)
		}
		if !b.within(page) {
			t.Errorf("%s is outside of the drawing: %+v of %+v", n.ID, b, page)
		}
		boxes, at[n.ID] = append(boxes, b), b
	}
	checkApart(t, boxes)
	for k := 1; k < len(g.Layout.Columns); k++ {
		if a, b := g.Layout.Columns[k-1], g.Layout.Columns[k]; a.X+a.Width >= b.X {
			t.Errorf("column %s reaches into %s", a.Title, b.Title)
		}
	}
	checkLines(t, g, at)
	checkFrames(t, g, at, page)
}

// checkLines: what the cluster made is beside or below its owner, and every
// line runs from the edge of one box to the edge of another.
func checkLines(t *testing.T, g Graph, at map[string]rect) {
	t.Helper()
	for i := range g.Edges {
		e := &g.Edges[i]
		from, to := at[e.From], at[e.To]
		if e.Kind == EdgeControls && to.y0 < from.y0 {
			t.Errorf("%s stands above its owner %s", e.To, e.From)
		}
		r := e.Route
		if len(r) != 4 || r[0].X != from.x1 || r[0].Y < from.y0 || r[0].Y > from.y1 || r[3].X != to.x0 || r[3].Y < to.y0 || r[3].Y > to.y1 {
			t.Errorf("the line %s runs %v, from %+v to %+v", e.ID, r, from, to)
		}
	}
}

// checkFrames: each open family has a frame around its components and what they
// hold, and around nothing else.
func checkFrames(t *testing.T, g Graph, at map[string]rect, page rect) {
	t.Helper()
	members := bandMembers(g)
	framed := map[string]bool{}
	frames := make([]rect, 0, len(g.Layout.Frames))
	for _, f := range g.Layout.Frames {
		r := rect{id: f.Group, x0: f.X, y0: f.Y, x1: f.X + f.Width, y1: f.Y + f.Height}
		if framed[f.Group] || len(members[f.Group]) == 0 || !r.within(page) {
			t.Errorf("frame %+v: twice, around nothing, or outside of the drawing", f)
		}
		framed[f.Group] = true
		frames = append(frames, r)
		for id, b := range at {
			switch {
			case id == f.Group: // the line of the family may stand in it or above it
			case members[f.Group][id]:
				if !b.within(r) {
					t.Errorf("%s is not inside the frame of %s", id, f.Group)
				}
			case b.meets(r):
				t.Errorf("%s is no member, and the frame of %s touches it", id, f.Group)
			}
		}
	}
	for id := range members {
		if strings.HasPrefix(id, "grp:configuration/") && !framed[id] {
			t.Errorf("the open family %s has no frame", id)
		}
	}
	checkApart(t, frames)
}

// checkApart: no two of rects meet.
func checkApart(t *testing.T, rects []rect) {
	t.Helper()
	for i, a := range rects {
		for _, b := range rects[i+1:] {
			if a.meets(b) {
				t.Errorf("%+v and %+v meet", a, b)
			}
		}
	}
}

func TestTheBoxesOfALevelNeverOverlap(t *testing.T) {
	d := commerce(t, false)
	web := shopComp("storefront")
	for name, tc := range map[string]struct {
		opts   Options
		frames int
	}{
		"folded":             {Options{}, 0},
		"two open":           {Options{Expand: []string{web, shopComp("log-agent")}}, 0},
		"many Pods":          {Options{Expand: []string{web, "grp:pods/obj/apps/ReplicaSet/commerce/commerce-storefront-7d9f8b6c5"}}, 0},
		"a family":           {Options{Expand: []string{shopRBAC}}, 1},
		"one of a family":    {Options{Expand: []string{shopRBAC, shopComp("view-rbac"), shopComp("admin-rbac")}}, 1},
		"two families":       {Options{Expand: []string{shopRBAC, shopFamilies + "other"}}, 2},
		"everything":         {Options{Expand: []string{"all"}}, 4},
		"everything by size": {Options{Components: Open}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.opts.Components == "" {
				tc.opts.Components = Fold
			}
			g := Instance(d, tc.opts)
			checkLayout(t, g)
			if len(g.Layout.Frames) != tc.frames {
				t.Errorf("%d frames, want %d", len(g.Layout.Frames), tc.frames)
			}
			if !reflect.DeepEqual(Instance(d, tc.opts), g) {
				t.Error("the same input gave another layout")
			}
		})
	}
}

// TestOnlyTheGraphByLevelIsLarge: who does not ask for the components keeps
// the limit of before.
func TestOnlyTheGraphByLevelIsLarge(t *testing.T) {
	cs := make([]readmodel.Component, 0, 100)
	for i := range 100 {
		name := fmt.Sprintf("c%03d", i)
		cs = append(cs, config(name, object(ref("apps", "Deployment", name)), cm(name)))
	}
	if g := Instance(detail(cs...), Options{}); len(g.Nodes) != 150 {
		t.Errorf("%d boxes are drawn, want 150", len(g.Nodes))
	}
	if g := Instance(detail(cs...), Options{Components: Open}); len(g.Nodes) != 301 {
		t.Errorf("by level %d boxes are drawn, want 301", len(g.Nodes))
	}
}
