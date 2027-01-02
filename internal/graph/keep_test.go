package graph

import (
	"slices"
	"testing"

	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
)

// keptNodes returns the ids of the nodes that say they are kept, sorted.
func keptNodes(g Graph) []string {
	out := []string{}
	for i := range g.Nodes {
		if g.Nodes[i].Keep {
			out = append(out, g.Nodes[i].ID)
		}
	}
	slices.Sort(out)
	return out
}

// kept is an inventory object with the keep mark.
func kept(o readmodel.InventoryObject) readmodel.InventoryObject {
	o.Keep = true
	return o
}

// TestANodeSaysThatItsObjectIsKept: in the graph of an instance and of a
// package, drawn in both ways, the node of a marked object says so, and no
// node beside it, above it or below it does.
func TestANodeSaysThatItsObjectIsKept(t *testing.T) {
	// Requirement: An object, an instance and a graph say what stays and what ran before.
	// Fails when: the node of a marked object does not say that it is kept, or its component, its Pods, its app or another object says so.
	web := running("web", 2)
	web.Objects[0] = kept(web.Objects[0])
	web.Objects = append(web.Objects, kept(object(ref("", "PersistentVolumeClaim", "data"))), object(ref("", "Service", "web")))
	parts := []readmodel.Component{web}
	want := []string{"obj:_/PersistentVolumeClaim/ns/data", "obj:apps/Deployment/ns/web"}

	pkg := readmodel.PackageDetail{PackageItem: readmodel.PackageItem{Ref: ref("opmodel.dev", "ModulePackage", "x")}, Components: parts}
	for name, opts := range map[string]Options{
		"every object": {Expand: []string{All}},
		"by level":     {Components: Open, Expand: []string{All}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := keptNodes(Instance(detail(parts...), opts)); !slices.Equal(got, want) {
				t.Errorf("the graph of the instance says that %v are kept, want %v", got, want)
			}
			if got := keptNodes(Package(pkg, nil, opts)); !slices.Equal(got, want) {
				t.Errorf("the graph of the package says that %v are kept, want %v", got, want)
			}
		})
	}
}

// TestALockedNodeDoesNotSayThatItIsKept: the node of an object that could not
// be read repeats nothing of it, whatever the view holds.
func TestALockedNodeDoesNotSayThatItIsKept(t *testing.T) {
	// Requirement: An inventory object carries the keep mark, and one that could not be read does not say so.
	// Fails when: a locked node says that its object is kept.
	for _, access := range []health.Access{health.AccessForbidden, health.AccessNotReadable} {
		o := kept(object(ref("", "Service", "db")))
		o.Access = access
		if got := keptNodes(Instance(detail(config("db", o)), Options{Expand: []string{All}})); len(got) != 0 {
			t.Errorf("%s: %v say that they are kept", access, got)
		}
	}
}
