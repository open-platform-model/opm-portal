//go:build e2e

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The milestone 1 e2e test (task e2e:m1) reads the F1 fixture cluster
// through the built binary in local mode, over the JSON API and the SSE
// stream, and checks what milestone 1 promises: the Platform shows the
// accepted and the refused claim, the instance list keeps Applied and
// Health apart, an image break turns Health Degraded within seconds while
// Applied stays, a CLI-owned instance reads By the CLI, and a
// namespace-scoped identity sees its namespace and locked items only.

const (
	acceptedClaim = "default.backup-provider"
	refusedClaim  = "default.refused-claim-fixture"
	backupCatalog = "testing.opmodel.dev/catalogs/controller/backup@v0"
	// brokenTag is an image tag the podinfo image does not have.
	brokenTag = "opm-portal-e2e-absent"
	// degradedLag is how long after the cluster first reports the broken
	// Pod the stream may take to say Degraded.
	degradedLag = 10 * time.Second
)

var instanceGVR = schema.GroupVersionResource{Group: "opmodel.dev", Version: "v1alpha1", Resource: "moduleinstances"}

// TestM1 reads the fixture cluster as the kubeconfig's user, who may read
// everything. The image break runs last and is reverted when it ends.
func TestM1(t *testing.T) {
	kubeconfig, kubeContext := fixtureCluster(t)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()
	p := startPortal(ctx, t, buildPortal(ctx, t), "serve", "--kubeconfig", kubeconfig, "--context", kubeContext, "--addr", "127.0.0.1:0")
	defer p.stop(t)
	browser, _ := launch(ctx, t, p.launch)
	s := m1Session{ctx: ctx, browser: browser, base: p.launch.Scheme + "://" + p.launch.Host}

	t.Run("platform shows the accepted and the refused claim", s.platformClaims)
	t.Run("instance list keeps applied and health apart", s.instanceAxes)
	t.Run("CLI-owned instance reads managed externally", s.cliOwned)
	t.Run("the cluster document and Installed name what is read", func(t *testing.T) { s.clusterAndInstalled(t, kubeContext) })
	t.Run("podinfo's Service reports its ready endpoints", func(t *testing.T) {
		s.serviceEndpoints(t, restConfig(t, kubeconfig, kubeContext))
	})
	t.Run("Providers and Catalogs list what the cluster holds", s.providersAndCatalogs)
	t.Run("a provider leads to the app that uses it and back", s.providerToAppAndBack)
	t.Run("the conditions of an app are those of the cluster", s.conditionsOfAnApp)
	t.Run("the log on the tab Logs carries the lines of the container", s.logOfAContainer)
	t.Run("image break turns health degraded while applied stays", func(t *testing.T) {
		s.imageBreak(t, restConfig(t, kubeconfig, kubeContext))
	})
}

// TestM1NamespaceReader reads as a ServiceAccount that may read the OPM
// kinds only in default, with --namespaces default: it sees default's
// instances and nothing else, and every object it may not read is locked.
func TestM1NamespaceReader(t *testing.T) {
	kubeconfig, kubeContext := fixtureCluster(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	scoped := namespaceReader(ctx, t, kubeconfig, kubeContext)
	p := startPortal(ctx, t, buildPortal(ctx, t), "serve", "--kubeconfig", scoped, "--namespaces", "default", "--addr", "127.0.0.1:0")
	defer p.stop(t)
	browser, _ := launch(ctx, t, p.launch)
	s := m1Session{ctx: ctx, browser: browser, base: p.launch.Scheme + "://" + p.launch.Host}

	t.Run("sees its namespace only", s.onlyDefault)
	t.Run("everything else is forbidden", s.restForbidden)
	t.Run("objects it may not read are locked", s.lockedObjects)
	t.Run("the stream follows its namespace only", s.streamScoped)
}

// m1Session is one signed-in browser session on a running portal.
type m1Session struct {
	ctx     context.Context
	browser *http.Client
	base    string
}

func (s m1Session) api(path string) string { return s.base + "/api/v1alpha1/clusters/default" + path }

func (s m1Session) platformClaims(t *testing.T) {
	var pf v1.Platform
	getJSON(s.ctx, t, s.browser, s.api("/platform"), &pf)
	if pf.RegistrationsAccess != v1.AccessOK {
		t.Fatalf("registrationsAccess = %q; want ok", pf.RegistrationsAccess)
	}
	checkClaims(t, pf.Registrations)
	var contributed bool
	for _, c := range pf.Catalogs {
		contributed = contributed || (c.Catalog == backupCatalog && c.Source == "Registration" && c.ContributedBy == acceptedClaim)
	}
	if !contributed {
		t.Errorf("no catalog %s contributed by %s in %+v", backupCatalog, acceptedClaim, pf.Catalogs)
	}
	// The landing page shows both claims with their verdicts.
	page := get(s.ctx, t, s.browser, s.base+"/", nil)
	for _, want := range []string{acceptedClaim, refusedClaim, "Refused", "CatalogUnresolved"} {
		if !strings.Contains(page.body, want) {
			t.Errorf("the Platform page does not show %q", want)
		}
	}
}

// lineWith is the line of a table whose data-key is key, or nothing.
func lineWith(body, key string) string {
	return between(body, `data-key="`+html.EscapeString(key)+`"`, "</tr>")
}

// providersAndCatalogs: the page Providers lists both claims with their
// verdicts, and the page Catalogs each catalog of the Platform; the one that
// only the refused claim names is not in use.
func (s m1Session) providersAndCatalogs(t *testing.T) {
	var pf v1.Platform
	getJSON(s.ctx, t, s.browser, s.api("/platform"), &pf)
	providers := get(s.ctx, t, s.browser, s.base+"/providers", nil)
	for claim, word := range map[string]string{acceptedClaim: "Accepted", refusedClaim: "Refused"} {
		if line := lineWith(providers.body, "claim/"+claim); providers.status != http.StatusOK || !strings.Contains(line, word) {
			t.Errorf("/providers: %d, the line of %s does not say %s:\n%s", providers.status, claim, word, line)
		}
	}
	catalogs := get(s.ctx, t, s.browser, s.base+"/catalogs", nil)
	if len(pf.Catalogs) == 0 {
		t.Error("the Platform names no catalog, so this checks nothing")
	}
	for i := range pf.Catalogs {
		if line := lineWith(catalogs.body, "catalog/"+pf.Catalogs[i].Catalog); catalogs.status != http.StatusOK || !strings.Contains(line, "In use") {
			t.Errorf("/catalogs: %d, the line of %s does not say In use:\n%s", catalogs.status, pf.Catalogs[i].Catalog, line)
		}
	}
	if !strings.Contains(catalogs.body, "Not in use") {
		t.Error("/catalogs does not show the catalog of the refused claim as not in use")
	}
}

// providerToAppAndBack: the tab Provider lists the consumer under "Used by",
// what the consumer uses leads to the catalog, and that page to the provider.
func (s m1Session) providerToAppAndBack(t *testing.T) {
	const provider, consumer = "/instances/default/backup-provider", "/instances/default/backup-consumer"
	page := get(s.ctx, t, s.browser, s.base+provider+"?tab=provider", nil)
	if claim := between(page.body, `data-registration="`+acceptedClaim+`"`, "</article>"); page.status != http.StatusOK || !strings.Contains(claim, "Accepted") || !strings.Contains(claim, `data-contract="`) {
		t.Errorf("the tab Provider: %d, the claim does not say that it is accepted and what it provides:\n%s", page.status, claim)
	}
	if line := lineWith(page.body, "instance/default/backup-consumer"); !strings.Contains(line, `href="`+consumer+`"`) {
		t.Errorf("the tab Provider does not lead to its consumer:\n%s", line)
	}
	if strings.Contains(page.body, `data-key="instance/default/podinfo"`) {
		t.Error("the tab Provider lists podinfo, which uses nothing of it")
	}
	app := get(s.ctx, t, s.browser, s.base+consumer, nil)
	about := between(app.body, `id="about"`, "</section>")
	var to string
	for _, m := range regexp.MustCompile(`href="(/catalog\?[^"]+)"`).FindAllStringSubmatch(about, -1) {
		if u, err := url.Parse(html.UnescapeString(m[1])); err == nil && u.Query().Get("path") == backupCatalog {
			to = u.String()
		}
	}
	if to == "" {
		t.Fatalf("the consumer: %d, what it uses does not lead to %s:\n%s", app.status, backupCatalog, about)
	}
	if back := get(s.ctx, t, s.browser, s.base+to, nil); back.status != http.StatusOK || !strings.Contains(between(back.body, `id="main"`, "</main>"), `href="`+provider) {
		t.Errorf("%s: %d, it does not lead back to the provider", to, back.status)
	}
}

// conditionsOfAnApp: each condition that the read API serves is a line, with
// the word and the reason of the cluster.
func (s m1Session) conditionsOfAnApp(t *testing.T) {
	var mi v1.Instance
	getJSON(s.ctx, t, s.browser, s.api("/instances/default/podinfo"), &mi)
	if len(mi.Conditions) == 0 {
		t.Fatal("podinfo has no conditions, so this checks nothing")
	}
	page := get(s.ctx, t, s.browser, s.base+"/instances/default/podinfo?tab=conditions", nil)
	for i := range mi.Conditions {
		c := &mi.Conditions[i]
		line := between(page.body, `data-condition="`+html.EscapeString(c.Type)+`"`, "</tr>")
		if page.status != http.StatusOK || !strings.Contains(line, c.Status) || !strings.Contains(line, html.EscapeString(c.Reason)) {
			t.Errorf("the tab Conditions: %d, the line of %s lacks %s or %q:\n%s", page.status, c.Type, c.Status, c.Reason, line)
		}
	}
}

// logOfAContainer: the topic that the tab Logs names carries the lines that
// the container wrote.
func (s m1Session) logOfAContainer(t *testing.T) {
	page := get(s.ctx, t, s.browser, s.base+"/instances/default/podinfo?tab=logs", nil)
	m := regexp.MustCompile(`data-log-topic="([^"]+)"`).FindStringSubmatch(between(page.body, `id="logs"`, "</section>"))
	if m == nil {
		t.Fatalf("the tab Logs: %d, it names no log to follow", page.status)
	}
	events := openStream(s.ctx, t, s.browser, s.base, html.UnescapeString(m[1]))
	for deadline := time.Now().Add(30 * time.Second); ; {
		e := events.next(t, time.Until(deadline))
		if e.name == "closed" {
			t.Fatalf("%s was closed: %s", m[1], e.data)
		}
		if e.name == "log" && strings.Contains(e.data, `"type":"line"`) {
			return
		}
	}
}

// checkClaims: the backup provider's claim is accepted and active, and the
// deliberate refusal fixture is refused with its reason and message.
func checkClaims(t *testing.T, registrations []v1.Registration) {
	t.Helper()
	regs := map[string]*v1.Registration{}
	for i := range registrations {
		regs[registrations[i].Name] = &registrations[i]
	}
	if r := regs[acceptedClaim]; r == nil || r.Verdict != "Accepted" || !r.Accepted || !r.Active {
		t.Errorf("%s: %+v; want verdict Accepted, accepted and active", acceptedClaim, r)
	}
	if r := regs[refusedClaim]; r == nil || r.Verdict != "Refused" || r.Accepted || r.Active || r.Reason != "CatalogUnresolved" || r.Message == "" {
		t.Errorf("%s: %+v; want verdict Refused, reason CatalogUnresolved with a message, neither accepted nor active", refusedClaim, r)
	}
}

func (s m1Session) instanceAxes(t *testing.T) {
	var list v1.InstanceList
	getJSON(s.ctx, t, s.browser, s.api("/instances"), &list)
	if list.Access != v1.AccessOK {
		t.Fatalf("access = %q; want ok", list.Access)
	}
	want := map[string]struct{ owner, applied, health string }{
		"cert-manager/cert-manager": {"controller", "Applied", "Healthy"},
		"default/podinfo":           {"controller", "Applied", "Healthy"},
		"default/backup-provider":   {"controller", "Applied", "Healthy"},
		"default/backup-consumer":   {"controller", "Applied", "Healthy"},
		"web/web":                   {"cli", "ManagedExternally", "Healthy"},
	}
	got := map[string]*v1.InstanceSummary{}
	for i := range list.Items {
		it := &list.Items[i]
		got[it.Ref.Namespace+"/"+it.Ref.Name] = it
	}
	for key, w := range want {
		it, ok := got[key]
		if !ok {
			t.Errorf("%s is not listed", key)
			continue
		}
		if it.Owner != w.owner || it.Reconcile.State != w.applied || it.Health.State != w.health {
			t.Errorf("%s: owner %q, applied %q, health %q; want %q, %q, %q",
				key, it.Owner, it.Reconcile.State, it.Health.State, w.owner, w.applied, w.health)
		}
	}
}

// serviceEndpoints (show-service-endpoints): podinfo's Service node in the
// instance graph reports endpointsReady equal to the number of podinfo Pods that
// are ready, counted from the cluster with the Service's own selector. The
// cluster and the portal's ten second cache lag a Pod's change, so the check
// polls for the numbers to meet; a count that never meets the Pods fails with
// both numbers.
func (s m1Session) serviceEndpoints(t *testing.T, cfg *rest.Config) {
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var ready int64
	var node *v1.GraphNode
	for deadline := time.Now().Add(40 * time.Second); ; time.Sleep(2 * time.Second) {
		ready = s.readyPodinfoPods(t, cs)
		node = s.serviceNode(t)
		if ready > 0 && node.EndpointsReady != nil && *node.EndpointsReady == ready && !node.EndpointsUnread {
			t.Logf("podinfo's Service node reports endpointsReady %d, the cluster has %d ready podinfo Pods", *node.EndpointsReady, ready)
			return
		}
		if time.Now().After(deadline) {
			break
		}
	}
	got := "absent"
	switch {
	case node.EndpointsReady != nil:
		got = strconv.FormatInt(*node.EndpointsReady, 10)
	case node.EndpointsUnread:
		got = "unread"
	}
	t.Fatalf("podinfo's Service node reports endpointsReady %s; the cluster has %d ready podinfo Pods (access %q)", got, ready, node.Access)
}

// readyPodinfoPods counts the ready Pods podinfo's Service selects, read from
// the cluster with the Service's own selector.
func (s m1Session) readyPodinfoPods(t *testing.T, cs kubernetes.Interface) int64 {
	t.Helper()
	svc, err := cs.CoreV1().Services("default").Get(s.ctx, "podinfo-podinfo", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("reading podinfo's Service: %v", err)
	}
	if len(svc.Spec.Selector) == 0 {
		t.Fatal("podinfo's Service has no selector, so it has no endpoints to count")
	}
	selector := metav1.FormatLabelSelector(&metav1.LabelSelector{MatchLabels: svc.Spec.Selector})
	pods, err := cs.CoreV1().Pods("default").List(s.ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		t.Fatalf("listing podinfo's Pods: %v", err)
	}
	var ready int64
	for i := range pods.Items {
		if podReady(&pods.Items[i]) {
			ready++
		}
	}
	return ready
}

// serviceNode reads podinfo's instance graph and returns its Service node.
func (s m1Session) serviceNode(t *testing.T) *v1.GraphNode {
	t.Helper()
	const nodeID = "obj:_/Service/default/podinfo-podinfo"
	var g v1.Graph
	getJSON(s.ctx, t, s.browser, s.api("/instances/default/podinfo/graph"), &g)
	for i := range g.Nodes {
		if g.Nodes[i].ID == nodeID {
			return &g.Nodes[i]
		}
	}
	t.Fatalf("the graph has no node %s", nodeID)
	return nil
}

// podReady reports whether pod is running, not terminating and has the Ready
// condition true.
func podReady(pod *corev1.Pod) bool {
	if pod.DeletionTimestamp != nil {
		return false
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

func (s m1Session) cliOwned(t *testing.T) {
	var mi v1.Instance
	getJSON(s.ctx, t, s.browser, s.api("/instances/web/web"), &mi)
	if mi.Owner != "cli" || mi.Reconcile.State != "ManagedExternally" {
		t.Errorf("web/web: owner %q, applied %q; want cli, ManagedExternally", mi.Owner, mi.Reconcile.State)
	}
	if mi.Health.State != "Healthy" || len(mi.Components) == 0 {
		t.Errorf("web/web: health %q over %d components; want a computed Healthy", mi.Health.State, len(mi.Components))
	}
	page := get(s.ctx, t, s.browser, s.base+"/instances/web/web", nil)
	for _, want := range []string{"By the CLI", "opm-cli"} {
		if page.status != http.StatusOK || !strings.Contains(page.body, want) {
			t.Errorf("the web/web page: %d, does not read %s", page.status, want)
		}
	}
}

// clusterAndInstalled: the Cluster document names the fixture's context,
// the kubeconfig's user and a Kubernetes version (portal:D18), and
// Installed lists instances and packages together, names the claim of
// backup-provider and the state of each app (portal:D17:R1).
func (s m1Session) clusterAndInstalled(t *testing.T, kubeContext string) {
	var c v1.Cluster
	getJSON(s.ctx, t, s.browser, s.api(""), &c)
	if c.Source != v1.SourceKubeconfig || c.Context != kubeContext || c.ClusterEntry == "" || c.ReadingAs.Username == "" ||
		!strings.HasPrefix(c.KubernetesVersion, "v1.") {
		t.Errorf("cluster document = %+v; want source kubeconfig, context %s, a cluster entry, a user and a v1.x version", c, kubeContext)
	}
	page := get(s.ctx, t, s.browser, s.base+"/installed", nil)
	for _, want := range []string{`href="/instances/default/podinfo"`, `href="/packages/pkg/podinfo"`, `href="/instances/web/web"`,
		`data-key="instance/default/backup-provider"`, `data-key="package/pkg/podinfo"`, `<svg class="state" data-state="`, "By the CLI",
		c.KubernetesVersion, c.Context} {
		if !strings.Contains(page.body, want) {
			t.Errorf("/installed lacks %s", want)
		}
	}
	// The old list redirects to Installed filtered by kind and namespace;
	// the session's client does not follow redirects, so it reads the 308.
	if res := get(s.ctx, t, s.browser, s.base+"/instances?namespace=default", nil); res.status != http.StatusPermanentRedirect {
		t.Errorf("/instances?namespace=default: %d; want 308 to Installed", res.status)
	}
	filtered := get(s.ctx, t, s.browser, s.base+"/installed?kind=instance&namespace=default", nil)
	if !strings.Contains(filtered.body, `data-key="instance/default/podinfo"`) || strings.Contains(filtered.body, `data-key="package/`) ||
		strings.Contains(filtered.body, `data-key="instance/web/`) {
		t.Errorf("/installed?kind=instance&namespace=default is not filtered")
	}
}

func (s m1Session) onlyDefault(t *testing.T) {
	var list v1.InstanceList
	getJSON(s.ctx, t, s.browser, s.api("/instances?namespace=default"), &list)
	names := map[string]bool{}
	for i := range list.Items {
		ref := list.Items[i].Ref
		if ref.Namespace != "default" {
			t.Errorf("the default list holds %s/%s", ref.Namespace, ref.Name)
		}
		names[ref.Name] = true
	}
	if list.Access != v1.AccessOK || !names["podinfo"] || !names["backup-provider"] || !names["backup-consumer"] {
		t.Errorf("default list: access %q, items %v; want ok with podinfo, backup-provider and backup-consumer", list.Access, names)
	}
}

// restForbidden: lists and objects outside default are forbidden, never
// empty or failed, and the cluster-wide list page is a locked list.
func (s m1Session) restForbidden(t *testing.T) {
	for _, path := range []string{"/instances", "/instances?namespace=web", "/instances?namespace=cert-manager"} {
		var other v1.InstanceList
		getJSON(s.ctx, t, s.browser, s.api(path), &other)
		if other.Access != v1.AccessForbidden || len(other.Items) != 0 {
			t.Errorf("%s: access %q with %d items; want forbidden with none", path, other.Access, len(other.Items))
		}
	}
	for _, path := range []string{"/instances/web/web", "/instances/cert-manager/cert-manager", "/platform"} {
		res := get(s.ctx, t, s.browser, s.api(path), nil)
		if res.status != http.StatusForbidden || !strings.Contains(res.body, `"code":"forbidden"`) {
			t.Errorf("%s: %d %.200s; want 403 forbidden", path, res.status, res.body)
		}
	}
	if page := get(s.ctx, t, s.browser, s.base+"/installed", nil); !strings.Contains(page.body, `data-locked="instances"`) {
		t.Errorf("the cluster-wide Installed list does not lock its instances")
	}
}

// lockedObjects: podinfo is readable, but the reader may not read its
// Deployment or Service, so they are listed by reference only, locked.
func (s m1Session) lockedObjects(t *testing.T) {
	var mi v1.Instance
	getJSON(s.ctx, t, s.browser, s.api("/instances/default/podinfo"), &mi)
	var objects int
	for i := range mi.Components {
		for j := range mi.Components[i].Objects {
			o := &mi.Components[i].Objects[j]
			objects++
			if o.Access != v1.AccessForbidden || o.Health != nil {
				t.Errorf("%s %s: access %q, health %v; want forbidden with no health", o.Ref.Kind, o.Ref.Name, o.Access, o.Health)
			}
		}
	}
	if objects == 0 || !mi.Health.Partial {
		t.Errorf("podinfo: %d objects, partial %t; want its objects listed and its health partial", objects, mi.Health.Partial)
	}
	// The tree of the Overview holds each object with a lock, and no state.
	overview := get(s.ctx, t, s.browser, s.base+"/instances/default/podinfo", nil)
	if locked := lockedLines(overview.body); overview.status != http.StatusOK || locked != objects {
		t.Errorf("podinfo's Overview: %d with %d locked objects in its tree; want 200 with %d", overview.status, locked, objects)
	}
	graph := get(s.ctx, t, s.browser, s.base+"/instances/default/podinfo?tab=graph", nil)
	if boxes := lockedBoxes(graph.body); graph.status != http.StatusOK || boxes != objects {
		t.Errorf("podinfo's Graph tab: %d with %d locked boxes of objects; want 200 with %d", graph.status, boxes, objects)
	}
	// The pages of the Platform say that it may not be read, and name nothing.
	for _, path := range []string{"/providers", "/catalogs"} {
		page := get(s.ctx, t, s.browser, s.base+path, nil)
		if main := between(page.body, `id="main"`, "</main>"); !strings.Contains(strings.ToLower(main), "locked") || strings.Contains(main, `data-key="`) {
			t.Errorf("%s: %d; want a page that says locked and lists nothing:\n%s", path, page.status, main)
		}
	}
}

// lockedBoxes counts the boxes of objects in a graph that say locked.
func lockedBoxes(body string) int {
	n := 0
	for _, box := range regexp.MustCompile(`<a\b[^>]*\bdata-node="obj:[^>]*>`).FindAllString(body, -1) {
		if strings.Contains(box, `data-state="locked"`) {
			n++
		}
	}
	return n
}

// lockedLines counts the objects in the tree of an Overview that are locked
// and show no state.
func lockedLines(body string) int {
	n := 0
	for _, after := range regexp.MustCompile(`<li[^>]* data-node="obj:`).Split(body, -1)[1:] {
		if line, _, _ := strings.Cut(after, "</li>"); strings.Contains(line, "Locked") && !strings.Contains(line, "Healthy") {
			n++
		}
	}
	return n
}

// streamScoped: on the stream, default's list is followed and the
// cluster-wide list is closed as forbidden.
func (s m1Session) streamScoped(t *testing.T) {
	events := openStream(s.ctx, t, s.browser, s.base, "instances:default,instances")
	seen := map[string]string{}
	for len(seen) < 2 {
		e := events.next(t, 30*time.Second)
		var env struct {
			Topic string `json:"topic"`
			Code  string `json:"code"`
		}
		if json.Unmarshal([]byte(e.data), &env) != nil || env.Topic == "" {
			continue
		}
		switch e.name {
		case "snapshot":
			seen[env.Topic] = "snapshot"
		case "closed":
			seen[env.Topic] = "closed " + env.Code
		}
	}
	if seen["instances:default"] != "snapshot" || seen["instances"] != "closed "+v1.CodeForbidden {
		t.Errorf("stream topics: %v; want a snapshot of instances:default and instances closed forbidden", seen)
	}
}

// imageBreak patches podinfo's image tag to one that does not exist and
// follows podinfo on the stream: the new Pod cannot pull, so health must
// turn Degraded within degradedLag of the cluster reporting it, while the
// controller's applied state stays Applied. The patch is reverted, and the
// rollout waited for, when the test ends.
func (s m1Session) imageBreak(t *testing.T, cfg *rest.Config) {
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	events := openStream(s.ctx, t, s.browser, s.base, "instance:default/podinfo")
	first := events.instance(t, 30*time.Second)
	if first.Reconcile.State != "Applied" || first.Health.State != "Healthy" {
		t.Fatalf("podinfo before the break: applied %q, health %q; want Applied and Healthy (is the fixture settled?)", first.Reconcile.State, first.Health.State)
	}

	mis := dyn.Resource(instanceGVR).Namespace("default")
	revert := podinfoImageRevert(s.ctx, t, mis)
	t.Cleanup(func() { restorePodinfo(context.WithoutCancel(s.ctx), t, mis, cs, revert) })
	patched := time.Now()
	if _, err := mis.Patch(s.ctx, "podinfo", types.MergePatchType,
		[]byte(`{"spec":{"values":{"image":{"tag":"`+brokenTag+`"}}}}`), metav1.PatchOptions{}); err != nil {
		t.Fatalf("patching podinfo's image tag: %v", err)
	}
	broken := brokenPodSeen(s.ctx, cs)
	degraded := events.untilDegraded(t, patched)

	var clusterAt time.Time
	select {
	case clusterAt = <-broken:
	case <-time.After(30 * time.Second):
		t.Fatal("the stream said Degraded, but the cluster never reported a Pod failing to pull")
	}
	lag := degraded.Sub(clusterAt)
	t.Logf("the cluster reported the broken Pod %s after the patch; the stream said Degraded %s after it (%s after the cluster)",
		clusterAt.Sub(patched).Round(time.Millisecond), degraded.Sub(patched).Round(time.Millisecond), lag.Round(time.Millisecond))
	if lag > degradedLag {
		t.Errorf("the stream said Degraded %s after the cluster reported the broken Pod; want within %s", lag.Round(time.Millisecond), degradedLag)
	}

	// Applied stays: the controller neither fails nor stalls on a workload it
	// applied, and Degraded stays while the Pod cannot pull.
	events.holdApplied(t, 5*time.Second)
	s.podPullWarningsShow(t)
	s.overviewSaysWhatIsWrong(t)
	var list v1.InstanceList
	getJSON(s.ctx, t, s.browser, s.api("/instances?namespace=default"), &list)
	for i := range list.Items {
		it := &list.Items[i]
		if it.Ref.Name == "podinfo" && (it.Reconcile.State != "Applied" || it.Health.State != "Degraded") {
			t.Errorf("podinfo in the list: applied %q, health %q; want Applied and Degraded", it.Reconcile.State, it.Health.State)
		}
	}
}

// overviewSaysWhatIsWrong: while the image is broken, the page of podinfo
// begins with the sentence, and "Show the Pod" opens the details of the Pod
// that cannot pull it, with the message of the cluster.
func (s m1Session) overviewSaysWhatIsWrong(t *testing.T) {
	t.Helper()
	page := get(s.ctx, t, s.browser, s.base+"/instances/default/podinfo", nil)
	trouble := between(page.body, `data-by="health"`, "</article>")
	for _, want := range []string{"A container image cannot be pulled", brokenTag} {
		if page.status != http.StatusOK || !strings.Contains(trouble, want) {
			t.Errorf("podinfo's Overview: %d, the part for the health lacks %q:\n%s", page.status, want, trouble)
		}
	}
	m := regexp.MustCompile(`href="([^"]+)"[^>]*>\s*Show the Pod\s*<`).FindStringSubmatch(trouble)
	if m == nil {
		t.Error("podinfo's Overview has no link \"Show the Pod\"")
		return
	}
	details := between(get(s.ctx, t, s.browser, s.base+html.UnescapeString(m[1]), nil).body, `id="details"`, "</aside>")
	if !strings.Contains(details, "Pod") || !strings.Contains(details, brokenTag) {
		t.Errorf("%s does not open the details of the Pod that cannot pull its image:\n%s", m[1], details)
	}
}

// between is what stands in body from the first from to the next to after it,
// or nothing.
func between(body, from, to string) string {
	_, after, found := strings.Cut(body, from)
	if !found {
		return ""
	}
	part, _, _ := strings.Cut(after, to)
	return part
}

// podPullWarningsShow: while the image is broken, the merged feed of podinfo
// and its Events tab list a Warning about a Pod with no resource filter set. The Pod's own events reach podinfo only
// through the merged read, so a missing line means the merge dropped them.
func (s m1Session) podPullWarningsShow(t *testing.T) {
	t.Helper()
	var pod string
	deadline := time.Now().Add(90 * time.Second)
	for pod == "" {
		var list v1.EventList
		getJSON(s.ctx, t, s.browser, s.api("/instances/default/podinfo/events?scope=all"), &list)
		for i := range list.Items {
			if e := &list.Items[i]; e.Type == "Warning" && e.Regarding.Kind == "Pod" {
				pod = e.Regarding.Name
				t.Logf("the merged feed lists %q about Pod %s", e.Reason, pod)
				break
			}
		}
		if pod == "" {
			if time.Now().After(deadline) {
				t.Fatal("the merged feed holds no Warning about a Pod 90 s into the image break")
			}
			time.Sleep(2 * time.Second)
		}
	}
	page := get(s.ctx, t, s.browser, s.base+"/instances/default/podinfo?tab=events", nil)
	for _, line := range strings.Split(between(page.body, `id="events"`, "</section>"), "<tr")[1:] {
		if strings.Contains(line, `data-type="Warning"`) && strings.Contains(line, pod) {
			return
		}
	}
	t.Errorf("podinfo's Events tab, with no resource filter, does not show the Warning about Pod %s: %d", pod, page.status)
}

type sseEvent struct{ name, data string }

type sseStream struct{ events <-chan sseEvent }

// untilDegraded reads Instance documents until one says Degraded, and
// returns when it arrived. That document must still say Applied; a passing
// Reconciling while the controller applies the patch is logged, not failed.
func (s *sseStream) untilDegraded(t *testing.T, patched time.Time) time.Time {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for {
		mi := s.instance(t, time.Until(deadline))
		if mi.Health.State != "Degraded" {
			if mi.Reconcile.State != "Applied" {
				t.Logf("%s after the patch: applied %q, health %q", time.Since(patched).Round(time.Millisecond), mi.Reconcile.State, mi.Health.State)
			}
			continue
		}
		if mi.Reconcile.State != "Applied" {
			t.Errorf("health turned Degraded with applied %q; want Applied", mi.Reconcile.State)
		}
		return time.Now()
	}
}

// holdApplied reads the Instance documents the stream carries for d: none
// may say Failed or Stalled, or leave Degraded.
func (s *sseStream) holdApplied(t *testing.T, d time.Duration) {
	t.Helper()
	until := time.After(d)
	for {
		select {
		case <-until:
			return
		case e, ok := <-s.events:
			if !ok {
				t.Fatal("the stream ended")
			}
			if e.name == "closed" {
				t.Fatalf("the topic was closed: %s", e.data)
			}
			if e.name != "upsert" {
				continue
			}
			var m struct {
				Item v1.Instance `json:"item"`
			}
			if err := json.Unmarshal([]byte(e.data), &m); err != nil {
				t.Fatalf("upsert: %v", err)
			}
			if st := m.Item.Reconcile.State; st == "Failed" || st == "Stalled" || m.Item.Health.State != "Degraded" {
				t.Errorf("after the break: applied %q, health %q; want Applied to stay and Degraded", st, m.Item.Health.State)
			}
		}
	}
}

// brokenPodSeen polls podinfo's Pods and sends the time it first sees a
// container waiting on an image it cannot pull.
func brokenPodSeen(ctx context.Context, cs kubernetes.Interface) <-chan time.Time {
	out := make(chan time.Time, 1)
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			pods, err := cs.CoreV1().Pods("default").List(ctx, metav1.ListOptions{LabelSelector: "module-instance.opmodel.dev/name=podinfo"})
			if err == nil && anyPullFailure(pods.Items) {
				out <- time.Now()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return out
}

func anyPullFailure(pods []corev1.Pod) bool {
	for i := range pods {
		for j := range pods[i].Status.ContainerStatuses {
			if w := pods[i].Status.ContainerStatuses[j].State.Waiting; w != nil && (w.Reason == "ErrImagePull" || w.Reason == "ImagePullBackOff") {
				return true
			}
		}
	}
	return false
}

// podinfoImageRevert returns the JSON patch that puts podinfo's
// spec.values.image back as it is now: the same value when the fixture
// sets one, removed when it does not.
func podinfoImageRevert(ctx context.Context, t *testing.T, mis dynamic.ResourceInterface) []byte {
	t.Helper()
	mi, err := mis.Get(ctx, "podinfo", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("reading podinfo before the break: %v", err)
	}
	image, found, err := unstructured.NestedFieldCopy(mi.Object, "spec", "values", "image")
	if err != nil {
		t.Fatalf("reading podinfo's spec.values.image: %v", err)
	}
	op := map[string]any{"op": "remove", "path": "/spec/values/image"}
	if found {
		op = map[string]any{"op": "replace", "path": "/spec/values/image", "value": image}
	}
	revert, err := json.Marshal([]any{op})
	if err != nil {
		t.Fatal(err)
	}
	return revert
}

// restorePodinfo applies revert, which puts podinfo's image value back, and
// waits until podinfo's Deployment has rolled back and only ready Pods
// remain, so the tests that follow read a settled fixture.
func restorePodinfo(ctx context.Context, t *testing.T, mis dynamic.ResourceInterface, cs kubernetes.Interface, revert []byte) {
	if _, err := mis.Patch(ctx, "podinfo", types.JSONPatchType, revert, metav1.PatchOptions{}); err != nil {
		t.Errorf("reverting podinfo's image tag: %v", err)
		return
	}
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		if podinfoSettled(ctx, cs) {
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Errorf("podinfo did not settle within 5 minutes of reverting the image tag")
}

func podinfoSettled(ctx context.Context, cs kubernetes.Interface) bool {
	sel := metav1.ListOptions{LabelSelector: "module-instance.opmodel.dev/name=podinfo"}
	deps, err := cs.AppsV1().Deployments("default").List(ctx, sel)
	if err != nil || len(deps.Items) == 0 {
		return false
	}
	for i := range deps.Items {
		if !rolledOut(&deps.Items[i]) {
			return false
		}
	}
	pods, err := cs.CoreV1().Pods("default").List(ctx, sel)
	if err != nil || len(pods.Items) == 0 {
		return false
	}
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.DeletionTimestamp != nil || p.Status.Phase != corev1.PodRunning || anyPullFailure(pods.Items[i:i+1]) {
			return false
		}
	}
	return true
}

func rolledOut(d *appsv1.Deployment) bool {
	want := int32(1)
	if d.Spec.Replicas != nil {
		want = *d.Spec.Replicas
	}
	s := d.Status
	return s.ObservedGeneration >= d.Generation && s.UpdatedReplicas == want && s.Replicas == want && s.AvailableReplicas == want
}

// getJSON reads a 200 JSON document into v.
func getJSON(ctx context.Context, t *testing.T, c *http.Client, target string, v any) {
	t.Helper()
	res := get(ctx, t, c, target, nil)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s: %d %.300s; want 200", target, res.status, res.body)
	}
	if err := json.Unmarshal([]byte(res.body), v); err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
}

// openStream opens a stream on topics and delivers its events until the
// test ends.
func openStream(ctx context.Context, t *testing.T, browser *http.Client, base, topics string) *sseStream {
	t.Helper()
	sctx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(sctx, http.MethodGet, base+"/api/v1alpha1/clusters/default/stream?topics="+url.QueryEscape(topics), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&http.Client{Jar: browser.Jar}).Do(req) //nolint:bodyclose // the reader goroutine closes it
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		t.Fatalf("stream %s: %d", topics, res.StatusCode)
	}
	out := make(chan sseEvent, 64)
	go func() {
		defer close(out)
		defer func() { _ = res.Body.Close() }()
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		var name string
		for sc.Scan() {
			line := sc.Text()
			if n, ok := strings.CutPrefix(line, "event: "); ok {
				name = n
				continue
			}
			if d, ok := strings.CutPrefix(line, "data: "); ok {
				select {
				case out <- sseEvent{name: name, data: d}:
				case <-sctx.Done():
					return
				}
			}
		}
	}()
	return &sseStream{events: out}
}

// next returns the stream's next event, failing the test after wait.
func (s *sseStream) next(t *testing.T, wait time.Duration) sseEvent {
	t.Helper()
	select {
	case e, ok := <-s.events:
		if !ok {
			t.Fatal("the stream ended")
		}
		return e
	case <-time.After(wait):
		t.Fatalf("no stream event within %s", wait)
	}
	return sseEvent{}
}

// instance returns the next Instance document the stream carries, from a
// snapshot or an upsert, failing the test on a closed topic or after wait.
func (s *sseStream) instance(t *testing.T, wait time.Duration) v1.Instance {
	t.Helper()
	deadline := time.Now().Add(wait)
	for {
		e := s.next(t, time.Until(deadline))
		switch e.name {
		case "closed":
			t.Fatalf("the topic was closed: %s", e.data)
		case "snapshot":
			var m struct {
				Items []v1.Instance `json:"items"`
			}
			if err := json.Unmarshal([]byte(e.data), &m); err != nil || len(m.Items) != 1 || m.Items[0].Kind != v1.KindInstance {
				t.Fatalf("snapshot: %v %.300s; want one Instance", err, e.data)
			}
			return m.Items[0]
		case "upsert":
			var m struct {
				Item v1.Instance `json:"item"`
			}
			if err := json.Unmarshal([]byte(e.data), &m); err != nil || m.Item.Kind != v1.KindInstance {
				t.Fatalf("upsert: %v %.300s; want an Instance", err, e.data)
			}
			return m.Item
		}
	}
}
