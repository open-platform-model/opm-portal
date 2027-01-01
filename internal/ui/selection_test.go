package ui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

const (
	podinfoRoot = "mi:default/podinfo"
	backupReg   = "obj:opmodel.dev/TransformerRegistration/_/default.backup-provider"
	refusedReg  = "obj:opmodel.dev/TransformerRegistration/_/pkg.provider"
	podinfoSrc  = "src:source.toolkit.fluxcd.io/OCIRepository/pkg/podinfo-release"

	certManagerID = "mi/cert-manager/cert-manager"
	cmRBAC        = "grp:configuration/" + certManagerID + "/rbac"
	cmCRDs        = "grp:configuration/" + certManagerID + "/crds"
	cmWebhooks    = "grp:configuration/" + certManagerID + "/webhooks"
	cmPage        = "/instances/cert-manager/cert-manager"
)

func mustRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
}

func mustQuery(t *testing.T, href string) url.Values {
	t.Helper()
	u, err := url.Parse(href)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

// TestTheResourcesTabRests: with nothing selected its panel shows the owner's
// own node, or the claim that needs attention, without a way to clear a
// selection; with a node selected it offers that.
func TestTheResourcesTabRests(t *testing.T) {
	f1, held := newSite(t, apitest.F1(t), apitest.AllowAll), newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	locked := newSite(t, apitest.F1PackageHolder(t), apitest.DenyResources("transformerregistrations"))
	for _, tc := range []struct {
		name string
		site *site
		path string
		id   string
		pill bool
	}{
		{"the owner", f1, cmPage + "?tab=resources", "mi:cert-manager/cert-manager", false},
		{"a claim that was refused", held, "/packages/pkg/provider?tab=resources", refusedReg, false},
		{"a claim that may not be read", locked, "/packages/pkg/provider?tab=resources", "mp:pkg/provider", false},
		{"a selection", f1, podinfoPage + "?tab=resources&node=" + url.QueryEscape(nodeService), nodeService, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			detail := between(mainOf(tc.site.get(t, tc.path).body), `id="detail"`, "</aside>")
			base, _, _ := strings.Cut(tc.path, "?")
			frag := tc.site.get(t, base+"/node?id="+url.QueryEscape(tc.id), htmxRequest).body
			name := regexp.MustCompile(`<h2 class="frag-h mono">(.*?)</h2>`).FindString(frag)
			if name == "" || !strings.Contains(detail, name) {
				t.Errorf("the panel does not show %s, whose name is %q:\n%s", tc.id, name, detail)
			}
			if got := strings.Contains(detail, "clear-pill"); got != tc.pill {
				t.Errorf("the panel offers to clear the selection: %t, want %t", got, tc.pill)
			}
			if got := strings.Contains(frag, "data-clear-selection"); got != tc.pill {
				t.Errorf("its fragment offers to clear the selection: %t, want %t", got, tc.pill)
			}
		})
	}
}

// TestRestingNodeChoice: the first attention-needing claim by name wins, an
// active one never does, and a claim the caller may not read does not move
// the rest.
func TestRestingNodeChoice(t *testing.T) {
	reg := func(id, name, verdict string, active bool, access string) v1.GraphNode {
		return v1.GraphNode{ID: id, Kind: "object", Label: name, Access: access, Ref: &v1.ObjectRef{Name: name},
			Registration: &v1.GraphRegistration{Verdict: verdict, Accepted: verdict == "Accepted", Active: active}}
	}
	g := &v1.Graph{Root: "mi", Nodes: []v1.GraphNode{
		{ID: "mi", Kind: "instance", Label: "ns/i"},
		reg("r-b", "b", "Refused", false, "ok"),
		reg("r-a", "a", "Accepted", true, "ok"),
		reg("r-c", "c", "Pending", false, ""),
		reg("r-0", "0", "Refused", false, v1.AccessForbidden),
		reg("r-1", "1", verdictRemovalBlocked, false, "ok"),
	}}
	if got := restingNode(g); got == nil || got.ID != "r-1" {
		t.Errorf("rests on %v, want r-1 (first by name of the readable, attention-needing claims)", got)
	}
	g.Nodes = slices.DeleteFunc(g.Nodes, func(n v1.GraphNode) bool { return n.ID == "r-1" || n.ID == "r-b" || n.ID == "r-c" })
	if got := restingNode(g); got == nil || got.ID != "mi" {
		t.Errorf("with only an active and a forbidden claim it rests on %v, want the owner", got)
	}
	g.Nodes[2].Registration.Verdict, g.Nodes[2].Registration.Active = "Accepted", false
	g.Nodes[2].Access = "ok"
	if got := restingNode(g); got == nil || got.ID != "r-0" {
		t.Errorf("an accepted claim that is not active rests on %v, want r-0", got)
	}
}

// TestGroupPanel: a group's panel keeps its health, says it is a display
// group, counts its objects per kind and offers Expand, or Collapse where
// the page has it open.
func TestGroupPanel(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	const rbac = "grp:configuration/" + certManagerID + "/rbac"
	frag := s.get(t, "/instances/cert-manager/cert-manager/node?id="+url.QueryEscape(rbac), htmxRequest).body
	for _, want := range []string{
		"A display group, not a Kubernetes object. It folds 13 configuration components so the workloads stay readable.",
		"<dt>ClusterRole</dt>", "Expand group", `class="health health-`,
	} {
		if !strings.Contains(frag, want) {
			t.Errorf("the group panel lacks %q:\n%s", want, frag)
		}
	}
	if strings.Contains(frag, "Collapse group") {
		t.Error("a closed group offers Collapse")
	}
	if strings.Contains(frag, "Edges") && strings.Contains(frag, "Stands for") {
		t.Error("a configuration group still says Stands for")
	}
	r := mustRequest(t, "/instances/cert-manager/cert-manager?tab=graph&expand="+url.QueryEscape(rbac))
	group := &v1.GraphNode{ID: rbac, Kind: "group", Group: &v1.GraphGroup{Kind: groupConfiguration, Family: "rbac", Members: []string{"a"}}}
	links := panelLinks(r, group, panelContext{base: "/instances/cert-manager/cert-manager"})
	if len(links) != 1 || links[0].Text != "Collapse group" || !strings.Contains(links[0].Href, "node=") || strings.Contains(links[0].Href, "expand=") {
		t.Errorf("an open group's links are %+v: want one Collapse group link that selects the group and drops it from expand", links)
	}
}

// TestRegistrationPanel: the standing, the controller's words in local mode
// only, the role, the catalog and the provider.
func TestRegistrationPanel(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	frag := s.get(t, "/instances/default/backup-provider/node?id="+url.QueryEscape(backupReg), htmxRequest).body
	for _, want := range []string{
		`<span class="prov prov-active">Accepted · active</span>`,
		"Claims a catalog for this provider; the controller decides whether it is accepted and active.",
		`href="/catalog?path=testing.opmodel.dev%2fcatalogs%2fcontroller%2fbackup%40v0"`,
		"default/backup-provider", "spec.providerRef names it",
	} {
		if !strings.Contains(strings.ToLower(frag), strings.ToLower(want)) {
			t.Errorf("the registration panel lacks %q:\n%s", want, frag)
		}
	}
	hold := newSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	local := hold.get(t, "/packages/pkg/provider/node?id="+url.QueryEscape(refusedReg), htmxRequest).body
	if !strings.Contains(local, "prov-refused") || !strings.Contains(local, "ProviderMismatch") || !strings.Contains(local, `class="tone-box"`) || !strings.Contains(local, "spec.providerRef does not name it") {
		t.Errorf("the refused claim's panel lacks its reason or the controller's message:\n%s", local)
	}
	cluster := newInClusterSite(t, apitest.F1PackageHolder(t), apitest.AllowAll)
	in := cluster.get(t, "/packages/pkg/provider/node?id="+url.QueryEscape(refusedReg), htmxRequest).body
	if !strings.Contains(in, "prov-refused") || strings.Contains(in, "tone-box") {
		t.Errorf("an in-cluster registration panel must show the standing and no controller message:\n%s", in)
	}
	// Locked: a caller who may not read registrations sees the lock.
	deny := newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations"))
	locked := deny.get(t, "/instances/default/backup-provider/node?id="+url.QueryEscape(backupReg), htmxRequest).body
	if !strings.Contains(locked, "Locked") || strings.Contains(locked, "prov-") {
		t.Errorf("a denied registration panel is not locked:\n%s", locked)
	}
}

// TestSourcePanel: the source's readiness words, the sentences for the
// states that are not readings, and the lock.
func TestSourcePanel(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	frag := s.get(t, "/packages/pkg/podinfo/node?id="+url.QueryEscape(podinfoSrc), htmxRequest).body
	if !strings.Contains(frag, "Kind not installed") || !strings.Contains(frag, "The cluster does not serve this kind. Install Flux source-controller, or point the package at a source kind the cluster has.") {
		t.Errorf("the not-installed source panel:\n%s", frag)
	}
	for _, c := range []struct{ state, want string }{
		{"unsupportedKind", "The controller reads only OCIRepository, GitRepository and Bucket."},
		{"noArtifact", "No artifact yet"},
		{"ready", "Artifact ready"},
		{"notReady", "ImagePullFailed"},
	} {
		p := sourcePanel(&v1.SourceState{Access: "ok", State: c.state, Reason: "ImagePullFailed", Message: "m", Revision: "sha256:0123456789abcdef"})
		if !strings.Contains(p.Status+p.Sentence, c.want) {
			t.Errorf("state %s reads %+v, want %q", c.state, p, c.want)
		}
	}
	// A source the caller may not read is a locked panel with no reading.
	h := &Handler{}
	g := &v1.Graph{Root: "p", Nodes: []v1.GraphNode{
		{ID: "p", Kind: "package", Label: "pkg/p"},
		{ID: "s", Kind: "source", Label: "OCIRepository s", Access: v1.AccessForbidden, SourceState: &v1.SourceState{Access: v1.AccessForbidden}},
	}}
	if lp := h.panel(mustRequest(t, "/"), g, "s", panelContext{base: "/b"}); !lp.Locked || lp.Src != nil || len(lp.Links) != 0 {
		t.Errorf("a forbidden source's panel %+v is not just locked", lp)
	}
}
