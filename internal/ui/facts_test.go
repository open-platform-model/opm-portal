package ui

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the facts about one object, above all what may never stand
// in them: a password in the name of an image, or an address behind a Service.

// requestCounter wraps an API handler and counts requests to the object
// resource, so a test can tell whether the panel read an object.
type requestCounter struct {
	h       http.Handler
	objects atomic.Int64
	fail    bool
}

func (c *requestCounter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/object") {
		c.objects.Add(1)
		if c.fail {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"upstream_unavailable","status":503}`))
			return
		}
	}
	c.h.ServeHTTP(w, r)
}

func countingSite(t *testing.T, objs []*unstructured.Unstructured, rule apitest.Rule, fail bool) (*site, *requestCounter) {
	t.Helper()
	c := &requestCounter{h: apitest.New(t, objs, rule), fail: fail}
	return mount(t, c), c
}

// withImage sets the image of the first container of the podinfo Deployment.
func withImage(t *testing.T, image string) []*unstructured.Unstructured {
	t.Helper()
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() == "Deployment" && o.GetName() == "podinfo-podinfo" {
			cs, found, err := unstructured.NestedSlice(o.Object, "spec", "template", "spec", "containers")
			if err != nil || !found || len(cs) == 0 {
				t.Fatalf("the Deployment has no containers: %v", err)
			}
			cs[0].(map[string]any)["image"] = image
			if err := unstructured.SetNestedSlice(o.Object, cs, "spec", "template", "spec", "containers"); err != nil {
				t.Fatal(err)
			}
		}
	}
	return objs
}

// TestImageText: the userinfo cut, case by case.
func TestImageText(t *testing.T) {
	const d256 = "sha256:0123456789abcdef"
	for _, tc := range []struct{ name, in, want string }{
		{"empty", "", ""},
		{"tag only", "app:1", "app:1"},
		{"repository and tag", "registry.example/app:1", "registry.example/app:1"},
		{"user and password", "user:secret@registry.example/app:1", "registry.example/app:1"},
		{"user only", "user@registry.example/app:1", "registry.example/app:1"},
		{"scheme kept", "https://user:secret@registry.example/app:1", "https://registry.example/app:1"},
		{"scheme without userinfo", "https://registry.example/app:1", "https://registry.example/app:1"},
		{"slash in the password", "user:ab/cd@registry.example/app:1", "registry.example/app:1"},
		{"at sign in the password", "user:a@b@registry.example/app:1", "registry.example/app:1"},
		{"slash and at sign in the password", "user:a/b@c/d@registry.example/app:1", "registry.example/app:1"},
		{"no slash after the userinfo", "user:secret@app:1", "app:1"},
		{"digest", "registry.example/app@" + d256, "registry.example/app@" + d256},
		{"digest without a repository host", "app@" + d256, "app@" + d256},
		{"digest with userinfo", "user:secret@registry.example/app@" + d256, "registry.example/app@" + d256},
		{"sha384", "registry.example/app@sha384:00ff", "registry.example/app@sha384:00ff"},
		{"sha512 with userinfo", "u:p@registry.example/app@sha512:00ff", "registry.example/app@sha512:00ff"},
		{"a git sha tag is not a digest", "user:pw@app:0123456789abcdef0123456789abcdef01234567", "app:0123456789abcdef0123456789abcdef01234567"},
		{"an unknown algorithm is not a digest, so its at sign cuts", "user:pw@app@md5:00ff", "md5:00ff"},
		{"colon before the scheme separator is not a scheme", "user:pw://x@registry.example/app:1", "registry.example/app:1"},
	} {
		if got := imageText(tc.in); got != tc.want {
			t.Errorf("%s: imageText(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

// TestEndpointFacts: the fact is a function of a Service node alone. A count of
// 0 reads "0 ready"; the unread mark never reads as a count; a node that is not
// a Service, or carries neither field, has no fact.
func TestEndpointFacts(t *testing.T) {
	n := func(kind string, ready int64, setReady, unread bool) *v1.GraphNode {
		node := &v1.GraphNode{Ref: &v1.ObjectRef{Kind: kind, Name: "x"}, EndpointsUnread: unread}
		if setReady {
			node.EndpointsReady = &ready
		}
		return node
	}
	for _, tc := range []struct {
		name string
		node *v1.GraphNode
		want []fact
	}{
		{"a count", n("Service", 2, true, false), []fact{{Label: "Endpoints", Value: "2 ready"}}},
		{"a count of zero", n("Service", 0, true, false), []fact{{Label: "Endpoints", Value: "0 ready"}}},
		{"one endpoint", n("Service", 1, true, false), []fact{{Label: "Endpoints", Value: "1 ready"}}},
		{"unread", n("Service", 0, false, true), []fact{{Label: "Endpoints", Value: "Could not be read"}}},
		{"neither", n("Service", 0, false, false), nil},
		{"a Pod that carries a count", n("Pod", 2, true, false), nil},
		{"a Pod that carries the mark", n("Pod", 0, false, true), nil},
		{"no reference", &v1.GraphNode{}, nil},
	} {
		got := endpointFacts(tc.node)
		if len(got) != len(tc.want) || (len(got) == 1 && got[0] != tc.want[0]) {
			t.Errorf("%s: endpointFacts = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// TestInventoryFacts: the two facts of one instance, by what the API serves.
func TestInventoryFacts(t *testing.T) {
	for _, tc := range []struct {
		name      string
		count     int64
		revision  int64
		inventory string
		rev       string
	}{
		{"2 objects, revision 1", 2, 1, "2 objects", "1"},
		{"1 object, revision 1", 1, 1, "1 object", "1"},
		{"0 objects, revision 2", 0, 2, "0 objects", "2"},
		{"0 objects, none recorded", 0, 0, "", ""},
		{"5 objects, no revision", 5, 0, "5 objects", ""},
		{"42 objects, revision 12", 42, 12, "42 objects", "12"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := map[string]string{}
			for _, f := range inventoryFacts(&v1.Instance{InstanceSummary: v1.InstanceSummary{InventoryCount: tc.count, InventoryRevision: tc.revision}}) {
				got[f.Label] = f.Value
			}
			if got["Inventory"] != tc.inventory || got["Inventory revision"] != tc.rev || len(got) != btoi(tc.inventory != "")+btoi(tc.rev != "") {
				t.Errorf("facts = %v, want Inventory %q and Inventory revision %q", got, tc.inventory, tc.rev)
			}
		})
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// aboutNode are the details of node on its view About, and the facts there.
func aboutNode(t *testing.T, s *site, page, node string) (body string, facts map[string]string) {
	t.Helper()
	o, side := detailsAt(t, s, page, node, "about")
	return o.body, factsIn(side)
}

// TestThePasswordInTheNameOfAnImage never reaches a page, and what stands
// there is the name without it.
func TestThePasswordInTheNameOfAnImage(t *testing.T) {
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for image, want := range map[string]string{
		"admin:hunter2@registry.example/app:1":           "registry.example/app:1",
		"admin:hu/n@ter2@registry.example/app:1":         "registry.example/app:1",
		"admin:hunter2@registry.example/app@" + digest:   "registry.example/app@" + digest,
		"registry.example/app@" + digest:                 "registry.example/app@" + digest,
		`<script>alert(1)</script><img src=x onerror=a>`: "<script>alert(1)</script><img src=x onerror=a>",
	} {
		body, facts := aboutNode(t, newSite(t, withImage(t, image), apitest.AllowAll), podinfoPage, nodeDeployment)
		if facts["image"] != want {
			t.Errorf("the image %q reads %q, want %q", image, facts["image"], want)
		}
		for _, secret := range []string{"admin", "hunter2", "ter2", "<script>alert(1)", "<img src=x"} {
			if strings.Contains(body, secret) {
				t.Errorf("the image %q: the page has %q", image, secret)
			}
		}
	}
}

// TestTheEndpointsOfAService: how many are ready, or that the portal could not
// read it, in words that name neither the slices nor who was refused. Nothing
// else of a slice reaches the page.
func TestTheEndpointsOfAService(t *testing.T) {
	sent := apitest.Sentinels{
		Address: "sentinel-address", Hostname: "sentinel-hostname", NodeName: "sentinel-node",
		Zone: "sentinel-zone", PodName: "sentinel-pod", PortName: "sentinel-port", LabelValue: "sentinel-label",
	}
	for name, tc := range map[string]struct {
		objs []*unstructured.Unstructured
		rule apitest.Rule
		want string
	}{
		"ready":    {apitest.F1WithEndpointSlices(t, apitest.WithSentinels(sent)), apitest.AllowAll, "2 ready"},
		"not one":  {apitest.F1WithEndpointSlices(t, apitest.WithNoReadyEndpoints()), apitest.AllowAll, "0 ready"},
		"unread":   {apitest.F1WithEndpointSlices(t), apitest.DenyResources("endpointslices"), "Could not be read"},
		"no slice": {apitest.F1(t), apitest.AllowAll, ""},
	} {
		s := newSite(t, tc.objs, tc.rule)
		body, facts := aboutNode(t, s, podinfoPage, nodeService)
		if facts["endpoints"] != tc.want {
			t.Errorf("%s: the endpoints read %q, want %q", name, facts["endpoints"], tc.want)
		}
		if strings.Contains(strings.ToLower(body), "endpointslice") {
			t.Errorf("%s: the page names the slices", name)
		}
		for _, page := range []string{detailsPage(podinfoPage, nodeService, "yaml"), podinfoPage + "?tab=events", podinfoPage + "?tab=graph"} {
			body += s.get(t, page).body
		}
		for _, marker := range sent.All() {
			if strings.Contains(body, marker) {
				t.Errorf("%s: a page has %q", name, marker)
			}
		}
	}
}

// TestAnObjectThatCannotBeReadKeepsItsState: the read of the object fails, so
// its facts are missing and the page says so. What the graph knows stays.
func TestAnObjectThatCannotBeReadKeepsItsState(t *testing.T) {
	s, _ := countingSite(t, apitest.F1(t), apitest.AllowAll, true)
	_, side := detailsAt(t, s, podinfoPage, nodeDeployment, "about")
	if words := wordsOf(side); !strings.Contains(words, "could not be read") || !strings.Contains(words, "Healthy") || strings.Contains(words, "ghcr.io") {
		t.Errorf("the details read %q", words)
	}
}

// TestTheDetailsOfAClaimAndOfASource: the standing in the words of the
// controller, which a cluster does not serve, and the state of a source.
func TestTheDetailsOfAClaimAndOfASource(t *testing.T) {
	const message = "Claim names provider ModuleInstance pkg/provider, which does not exist"
	_, side := detailsAt(t, newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), refusedPage, refusedReg, "about")
	says(t, "the details of a refused claim", side, "Refused", "ProviderMismatch", message)
	_, side = detailsAt(t, newInClusterSite(t, apitest.F1PackageHolder(t), apitest.AllowAll), refusedPage, refusedReg, "about")
	says(t, "the same in a cluster", side, "Refused", "ProviderMismatch")
	saysNot(t, "the same in a cluster", side, message)
	_, side = detailsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), providerPage, backupReg, "about")
	says(t, "the details of an accepted claim", side, "Accepted", "backup@v0")
	_, side = detailsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), packagePage, nodeSource, "about")
	says(t, "the details of a source", side, "OCIRepository", "podinfo-release")
}

// TestHumanInterval: the time between two attempts in words.
func TestHumanInterval(t *testing.T) {
	for in, want := range map[string]string{"1m": "1 min", "5m0s": "5 min", "30s": "30 s", "2h": "2 h", "90s": "90 s", "1m30s": "90 s", "nonsense": "nonsense", "": "", "0s": "0s"} {
		if got := humanInterval(in); got != want {
			t.Errorf("humanInterval(%q) = %q; want %q", in, got, want)
		}
	}
}
