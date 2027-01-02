package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

const (
	cmGraph   = base + "/instances/cert-manager/cert-manager/graph"
	cmComp    = "comp:mi/cert-manager/cert-manager/"
	cmFamily  = "grp:configuration/mi/cert-manager/cert-manager/"
	shopGraph = base + "/instances/commerce/commerce/graph"
	shopComp  = "comp:mi/commerce/commerce/"
)

// graphAt reads the graph at path with the query q.
func graphAt(t *testing.T, e *env, path string, q url.Values) v1.Graph {
	t.Helper()
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	res := e.get(t, path)
	var g v1.Graph
	if err := json.Unmarshal(res.body, &g); err != nil || res.status != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, res.status, res.body)
	}
	return g
}

// graphNodeOf returns the node with an id; a graph without it fails the test.
func graphNodeOf(t *testing.T, g v1.Graph, id string) v1.GraphNode {
	t.Helper()
	for i := range g.Nodes {
		if g.Nodes[i].ID == id {
			return g.Nodes[i]
		}
	}
	t.Fatalf("no node %s", id)
	return v1.GraphNode{}
}

// openIn returns the components and the families that say they are open.
func openIn(g v1.Graph) []string {
	var out []string
	for i := range g.Nodes {
		if f := g.Nodes[i].Fold; f != nil && f.Open {
			out = append(out, g.Nodes[i].ID)
		}
	}
	slices.Sort(out)
	return out
}

func TestTheGraphIsFoldedOnRequest(t *testing.T) {
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll)
	g := graphAt(t, e, cmGraph, url.Values{"components": {"fold"}})
	if g.Folding == nil || !g.Folding.Folds || g.Folding.Shown != len(g.Nodes) || g.Folding.Total <= g.Folding.Shown {
		t.Errorf("folding = %+v with %d nodes, want it to fold, to draw the nodes, and to have more", g.Folding, len(g.Nodes))
	}
	components := 0
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if n.Kind == "component" {
			components++
			if n.Fold == nil {
				t.Errorf("the component %s does not say what it folds", n.Label)
			}
		}
		if n.Height <= 0 {
			t.Errorf("%s has no height", n.ID)
		}
	}
	if components == 0 {
		t.Error("the graph has no component")
	}
	if len(g.Layout.Columns) != 5 {
		t.Errorf("columns = %+v, want five", g.Layout.Columns)
	}
	for _, c := range g.Layout.Columns {
		if c.Width <= 0 {
			t.Errorf("column %s has no width", c.Title)
		}
	}
}

// TestAnOpenFamilyHasItsFrame: and its line says that it is open.
func TestAnOpenFamilyHasItsFrame(t *testing.T) {
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll)
	g := graphAt(t, e, cmGraph, url.Values{"components": {"fold"}, "expand": {cmFamily + "rbac"}})
	if len(g.Layout.Frames) != 1 || g.Layout.Frames[0].Group != cmFamily+"rbac" || g.Layout.Frames[0].Width <= 0 || g.Layout.Frames[0].Height <= 0 {
		t.Errorf("frames = %+v, want the one of the open family", g.Layout.Frames)
	}
	if f := graphNodeOf(t, g, cmFamily+"rbac").Fold; f == nil || !f.Open || f.Objects != 26 || f.ObjectsState != "Healthy" || f.Pods != 0 || f.PodsState != "" {
		t.Errorf("the open family says %+v, want 26 healthy objects and no Pod", f)
	}
}

// TestAReaderOfBefore guards the document without components: no new field,
// and close, first and show do nothing.
func TestAReaderOfBefore(t *testing.T) {
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll)
	plain := e.get(t, cmGraph)
	q := url.Values{"close": {cmComp + "controller", "all"}, "first": {cmComp + "webhook"}, "show": {"obj:apps/Deployment/cert-manager/cert-manager-webhook"}}
	other := e.get(t, cmGraph+"?"+q.Encode())
	if plain.status != http.StatusOK || other.status != http.StatusOK || !bytes.Equal(plain.body, other.body) {
		t.Errorf("close, first and show changed a graph without components: %d and %d, %d and %d bytes", plain.status, other.status, len(plain.body), len(other.body))
	}
	for _, field := range []string{`"folding"`, `"fold"`, `"frames"`} {
		if strings.Contains(string(plain.body), field) {
			t.Errorf("the graph without components has the field %s", field)
		}
	}
	g := graphAt(t, e, cmGraph, nil)
	for i := range g.Nodes {
		if g.Nodes[i].Height != 0 {
			t.Errorf("%s has a height in a graph without components", g.Nodes[i].ID)
		}
	}
	for _, c := range g.Layout.Columns {
		if c.Width != 0 {
			t.Errorf("column %s has a width in a graph without components", c.Title)
		}
	}
}

// TestComponentsTakesThreeWords: any other is refused, before anybody is asked
// for rights.
func TestComponentsTakesThreeWords(t *testing.T) {
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll)
	for _, path := range []string{cmGraph, base + "/packages/pkg/podinfo/graph"} {
		for _, word := range []string{"some", "FOLD", "true", "fold,open"} {
			before := e.az.callerChecks()
			expectProblem(t, e.get(t, path+"?components="+url.QueryEscape(word)), http.StatusBadRequest, v1.CodeBadRequest)
			if e.az.callerChecks() != before {
				t.Errorf("%s with components=%s: a review was sent", path, word)
			}
		}
	}
	for word, folds := range map[string]bool{"fold": true, "folded": true, "open": false} {
		g := graphAt(t, e, cmGraph, url.Values{"components": {word}})
		if g.Folding == nil || g.Folding.Folds != folds {
			t.Errorf("components=%s gives %+v, want folds %t", word, g.Folding, folds)
		}
	}
}

// TestTheOptionsOfAGraphByLevel: expand, close and first are repeatable, and
// each option reaches the graph.
func TestTheOptionsOfAGraphByLevel(t *testing.T) {
	e := newEnv(t, readmodeltest.WithApp(t, loadF1(t), readmodeltest.Commerce()), readmodeltest.AllowAll)
	pay, cart, mail := shopComp+"payments", shopComp+"cart", shopComp+"mail"
	pod := "obj:_/Pod/commerce/commerce-storefront-7d9f8b6c5-x2kqp"
	for _, tc := range []struct {
		name string
		q    url.Values
		open []string
	}{
		{"alone", nil, []string{pay}},
		{"expand twice", url.Values{"expand": {cart, mail}}, []string{cart, mail, pay}},
		{"close twice", url.Values{"expand": {"all"}, "close": {pay, cart}}, nil},
		{"first twice", url.Values{"first": {mail, pay}}, nil},
		{"show", url.Values{"show": {pod}}, []string{pay, shopComp + "storefront"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := url.Values{"components": {"fold"}}
			for k, v := range tc.q {
				q[k] = v
			}
			g := graphAt(t, e, shopGraph, q)
			if g.Folding == nil || g.Folding.Total != readmodeltest.CommerceBoxes {
				t.Fatalf("folding = %+v, want %d boxes in all", g.Folding, readmodeltest.CommerceBoxes)
			}
			got := openIn(g)
			switch tc.name {
			case "close twice":
				if slices.Contains(got, pay) || slices.Contains(got, cart) || !slices.Contains(got, mail) {
					t.Errorf("open = %v, want all but payments and cart", got)
				}
				return
			case "first twice":
				if len(got) != 0 || graphNodeOf(t, g, mail).Y >= graphNodeOf(t, g, pay).Y {
					t.Errorf("open = %v, want nothing, and mail above payments", got)
				}
				return
			case "show":
				graphNodeOf(t, g, pod)
			}
			if !slices.Equal(got, tc.open) {
				t.Errorf("open = %v, want %v", got, tc.open)
			}
		})
	}
}

// TestAPackageFoldsToo: the package holds a claim that was refused, so its
// component is broken, and close folds it.
func TestAPackageFoldsToo(t *testing.T) {
	e := newEnv(t, readmodeltest.WithPackageHolder(t, loadF1(t)), readmodeltest.AllowAll)
	holder := base + "/packages/" + readmodeltest.PackageHolderNamespace + "/" + readmodeltest.PackageHolderName + "/graph"
	claim := "comp:mp/pkg/provider/registration"
	g := graphAt(t, e, holder, url.Values{"components": {"folded"}})
	if f := graphNodeOf(t, g, claim).Fold; f == nil || !f.Open || f.Claim != "Refused" {
		t.Errorf("the component with the refused claim says %+v, want open and Refused", f)
	}
	g = graphAt(t, e, holder, url.Values{"components": {"folded"}, "close": {claim}})
	if f := graphNodeOf(t, g, claim).Fold; f == nil || f.Open || f.Claim != "Refused" {
		t.Errorf("closed, it says %+v, want folded and Refused", f)
	}
}

// TestTheDocumentDeclaresTheOptionsOfTheGraph: both graphs of an app declare
// them, those that repeat as arrays, and components with its three words.
func TestTheDocumentDeclaresTheOptionsOfTheGraph(t *testing.T) {
	doc := loadOpenAPI(t)
	for _, path := range []string{"/clusters/{cluster}/instances/{namespace}/{name}/graph", "/clusters/{cluster}/packages/{namespace}/{name}/graph"} {
		var names []string
		params, _ := lookup(doc.Paths[path]["get"], "parameters").([]any)
		for _, p := range params {
			ref, _ := lookup(p, "$ref").(string)
			if pd, ok := doc.Components.Parameters[strings.TrimPrefix(ref, "#/components/parameters/")]; ok && pd.In == "query" {
				names = append(names, pd.Name)
			}
		}
		slices.Sort(names)
		if want := []string{"close", "components", "expand", "first", "show", "showScaledDown"}; !slices.Equal(names, want) {
			t.Errorf("%s declares %v, want %v", path, names, want)
		}
	}
}

// TestTheGraphByLevelTellsNoMoreThanTheReaderMaySee: what a reader may not
// read has no health, no reason and no state, also in the sums.
func TestTheGraphByLevelTellsNoMoreThanTheReaderMaySee(t *testing.T) {
	e := newEnv(t, f1Broken(t), readmodeltest.DenyResources("services", "pods"))
	g := graphAt(t, e, base+"/instances/default/podinfo/graph", url.Values{"components": {"fold"}})
	if len(g.Layout.Columns) != 5 || g.Folding == nil {
		t.Fatalf("columns %+v, folding %+v: no graph by level", g.Layout.Columns, g.Folding)
	}
	svc := graphNodeOf(t, g, podinfoServiceID)
	if svc.Access != v1.AccessForbidden || svc.Health != nil {
		t.Errorf("the Service that may not be read = %+v", svc)
	}
	for i := range g.Nodes {
		if r := g.Nodes[i].Ref; r != nil && r.Kind == "Pod" {
			t.Errorf("the graph names the Pod %s, which the reader may not read", r.Name)
		}
	}
}

// TestPodsUnread: a fold says when the Pods of an object in it were not read.
func TestPodsUnread(t *testing.T) {
	cluster := readmodeltest.WithApp(t, loadF1(t), readmodeltest.Commerce())
	for _, c := range []struct {
		name string
		rule readmodeltest.Rule
		want bool
	}{{"may read Pods", readmodeltest.AllowAll, false}, {"may not", readmodeltest.DenyResources("pods"), true}} {
		g := graphAt(t, newEnv(t, cluster, c.rule), shopGraph, url.Values{"components": {"fold"}})
		if f := graphNodeOf(t, g, shopComp+"cart").Fold; f == nil || f.PodsUnread != c.want || (f.Pods == 0) != c.want {
			t.Errorf("%s: the fold of cart = %+v, want podsUnread %t", c.name, f, c.want)
		}
	}
}
