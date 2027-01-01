package ui

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// This file holds the panel at the right of the Overview: the details of one
// object, its tabs, and what it shows when there is nothing to show. How it
// opens, closes and covers the window is held in a browser.

// detailsPage is the address of page with the details of node open at view.
func detailsPage(page, node, view string) string {
	q := url.Values{"node": {node}}
	if view != "" {
		q.Set("view", view)
	}
	return page + "?" + q.Encode()
}

// detailsAt is the open panel at the address of node and view.
func detailsAt(t *testing.T, s *site, page, node, view string) (overview, *html.Node) {
	t.Helper()
	o := overviewAt(t, s, detailsPage(page, node, view))
	if o.side == nil {
		t.Fatalf("the details of %s are not open", node)
	}
	if got := attr(o.side, "data-node"); got != node || o.side.Data != "aside" || !hasClass(o.side, "panel") {
		t.Fatalf("the details are a <%s class=%q> of %q, want aside.panel of %q", o.side.Data, attr(o.side, "class"), got, node)
	}
	return o, o.side
}

// viewsOf are the tabs of the panel by their word, and the open one.
func viewsOf(t *testing.T, side *html.Node) (views map[string]*html.Node, order []string, open string) {
	t.Helper()
	views = map[string]*html.Node{}
	nav := firstNode(side, func(n *html.Node) bool { return n.Data == "nav" && hasClass(n, "tabs") })
	if nav == nil {
		return views, nil, ""
	}
	for _, a := range descendants(nav, isTag("a")) {
		label := strings.Fields(wordsOf(a))[0]
		views[label] = a
		order = append(order, label)
		if attr(a, "aria-current") == "page" {
			open += label
		}
	}
	return views, order, open
}

// TestTheDetailsOfAnObject: the kind, the name, the state with its word, the
// three tabs as links that keep what is open, and a link that closes it all.
func TestTheDetailsOfAnObject(t *testing.T) {
	s := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	for node, want := range map[string]struct{ kind, name, circle, word string }{
		nodeDeployment: {"Deployment", "podinfo-podinfo", "error", "Degraded"},
		nodeService:    {"Service", "podinfo-podinfo", "done", "Healthy"},
		nodeReplicaSet: {"ReplicaSet", "podinfo-podinfo-d9585d794", "done", "Healthy"},
		nodeBrokenPod:  {"Pod", "podinfo-podinfo-794bd8c7fb-cc5ql", "error", "Degraded"},
	} {
		o, side := detailsAt(t, s, podinfoPage, node, "")
		if got := wordsOf(side); !strings.Contains(got, want.kind) || !strings.Contains(got, want.name) {
			t.Errorf("the details of %s name neither kind nor name: %s", node, got)
		}
		standing := firstNode(side, withClass("standing"))
		if c := firstNode(side, isCircle); c == nil || attr(c, "data-state") != want.circle || wordsOf(standing) != want.word {
			t.Errorf("the details of %s read %q, want %q with the circle %q", node, wordsOf(standing), want.word, want.circle)
		}
		views, order, open := viewsOf(t, side)
		if !slices.Equal(order, []string{"About", "Events", "YAML"}) || open != "About" {
			t.Errorf("the details of %s have the tabs %q with %q open, want About, Events and YAML with About open", node, order, open)
		}
		checkViews(t, views, node)
		// The page beside it is whole, and marks the line that is open.
		if len(o.lines()) == 0 || headingOf(o.trouble) != imageSentence {
			t.Errorf("the page beside the details of %s is not whole", node)
		}
		checkClose(t, side, podinfoPage)
	}
}

// checkViews: each tab of the details leads to itself, for the same object.
func checkViews(t *testing.T, views map[string]*html.Node, node string) {
	t.Helper()
	for label, a := range views {
		q := query(t, a)
		if v := q.Get("view"); q.Get("node") != node || (v != map[string]string{"About": "about", "Events": "events", "YAML": "yaml"}[label] && (label != "About" || v != "")) {
			t.Errorf("the tab %s of %s leads to %s", label, node, attr(a, "href"))
		}
	}
}

// checkClose: the button that closes the details leads to the page without
// them, and has a name.
func checkClose(t *testing.T, side *html.Node, page string) {
	t.Helper()
	a := findByID(side, "details-close")
	if a == nil || a.Data != "a" {
		t.Error("the details have no a#details-close")
		return
	}
	q := query(t, a)
	if strings.SplitN(attr(a, "href"), "?", 2)[0] != page || q.Has("node") || q.Has("view") {
		t.Errorf("the details close to %s, want the page without them", attr(a, "href"))
	}
	if wordsOf(a)+namesOf(a) == "" {
		t.Error("the button that closes the details has no name")
	}
}

// TestTheDetailsKeepWhatIsOpen: to open, to change the tab and to close leave
// the components and groups of the tree as they are.
func TestTheDetailsKeepWhatIsOpen(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	const member = "comp:mi/cert-manager/cert-manager/controller-issuers-rbac"
	want := []string{member, cmRBAC}
	page := overviewAt(t, s, cmPage+"?"+url.Values{"expand": want}.Encode())
	at := slices.Index(page.lineIDs(), member)
	if at < 0 || at+1 == len(page.lineIDs()) || !strings.HasPrefix(page.lineIDs()[at+1], "obj:") {
		t.Fatalf("an open component shows no object below it: %q", page.lineIDs())
	}
	object := page.lineIDs()[at+1]
	a := page.line(t, object).opener(t)
	if a == nil {
		t.Fatalf("the line of %s does not open its details", object)
	}
	o := overviewAt(t, s, attr(a, "href"))
	if o.side == nil || attr(o.side, "data-node") != object {
		t.Fatalf("%s does not open the details of %s", attr(a, "href"), object)
	}
	if !slices.Contains(o.lineIDs(), object) {
		t.Error("the details closed the group of the tree")
	}
	for _, link := range append(descendants(firstNode(o.side, withClass("tabs")), isTag("a")), findByID(o.side, "details-close")) {
		if got := query(t, link)["expand"]; !slices.Equal(slices.Sorted(slices.Values(got)), want) {
			t.Errorf("the link %q forgets what is open: %s", wordsOf(link)+namesOf(link), attr(link, "href"))
		}
	}
}

// TestTheLineOfTheOpenObjectIsMarked: a reader sees which line the details
// belong to, and it is one.
func TestTheLineOfTheOpenObjectIsMarked(t *testing.T) {
	o, _ := detailsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage, nodePod, "")
	var marked []string
	for _, l := range o.lines() {
		if attr(l.li, "aria-current") == "true" || l.first(func(n *html.Node) bool { return attr(n, "aria-current") == "true" }) != nil {
			marked = append(marked, l.id)
		}
	}
	if !slices.Equal(marked, []string{nodePod}) {
		t.Errorf("the marked lines are %q, want the one that is open", marked)
	}
}

// TestTheFactsOfAnObject: what the panel of the graph shows today stands in
// About here too.
func TestTheFactsOfAnObject(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for node, want := range map[string][]string{
		nodeDeployment: {"2 ready of 2 desired", "ghcr.io/stefanprodan/podinfo:6.7.1", "RollingUpdate"},
		nodeReplicaSet: {"2 ready of 2 desired"}, nodeService: {"ClusterIP", "9898/TCP"}, nodePod: {"opm-portal-e2e-control-plane"},
	} {
		_, side := detailsAt(t, s, podinfoPage, node, "about")
		for _, w := range want {
			if !strings.Contains(wordsOf(side), w) {
				t.Errorf("About of %s lacks %q: %s", node, w, wordsOf(side))
			}
		}
	}
	// What is wrong with an object stands there in whole.
	broken := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	_, side := detailsAt(t, broken, podinfoPage, nodeBrokenPod, "")
	if !strings.Contains(wordsOf(side), brokenPodMessage(t, broken)) {
		t.Errorf("the details of the broken Pod lack its message: %s", wordsOf(side))
	}
}

// TestAPodLeadsToItsLog: a Pod has a link to its log, and nothing else has.
func TestAPodLeadsToItsLog(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	log := func(side *html.Node) *html.Node {
		return firstNode(side, func(n *html.Node) bool { return n.Data == "a" && query(t, n).Get("tab") == "logs" })
	}
	_, side := detailsAt(t, s, podinfoPage, nodePod, "")
	a := log(side)
	if a == nil {
		t.Fatal("the details of a Pod have no link to its log")
	}
	// The link names the Pod, and not only the tab with the logs of all.
	if href, err := url.QueryUnescape(attr(a, "href")); err != nil || !strings.HasPrefix(href, podinfoPage+"?") || !strings.Contains(href, "podinfo-podinfo-d9585d794-67j74") {
		t.Errorf("the link to the log of the Pod leads to %s", attr(a, "href"))
	}
	if res := s.get(t, attr(a, "href")); res.status != http.StatusOK {
		t.Errorf("the link to the log leads to a page with %d", res.status)
	}
	if _, side := detailsAt(t, s, podinfoPage, nodeDeployment, ""); log(side) != nil {
		t.Error("the details of a Deployment have a link to a log")
	}
}

// TestTheEventsOfOneObject: the events of this object, and a word where there
// are none.
func TestTheEventsOfOneObject(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	_, side := detailsAt(t, s, podinfoPage, nodePod, "events")
	if _, _, open := viewsOf(t, side); open != "Events" {
		t.Errorf("the open tab is %q, want Events", open)
	}
	words := wordsOf(side)
	for _, want := range []string{"Scheduled", "Pulled", "Started", "Unhealthy"} {
		if !strings.Contains(words, want) {
			t.Errorf("the events of the Pod lack %s: %s", want, words)
		}
	}
	if strings.Contains(words, "ScalingReplicaSet") {
		t.Error("the events of the Pod hold one of the Deployment")
	}
	_, side = detailsAt(t, s, podinfoPage, nodeService, "events")
	if got := strings.ToLower(wordsOf(side)); !strings.Contains(got, "no events") {
		t.Errorf("an object without events says %q", got)
	}
	denied := newSite(t, apitest.F1(t), apitest.DenyResources("events"))
	_, side = detailsAt(t, denied, podinfoPage, nodePod, "events")
	if got := wordsOf(side); !strings.Contains(got, "may not read") || strings.Contains(strings.ToLower(got), "no events") {
		t.Errorf("events that the reader may not read look like none: %q", got)
	}
}

// yamlOf is the document that the details show.
func yamlOf(t *testing.T, side *html.Node) string {
	t.Helper()
	if _, _, open := viewsOf(t, side); open != "YAML" {
		t.Errorf("the open tab is %q, want YAML", open)
	}
	pre := firstNode(side, isTag("pre"))
	if pre == nil {
		t.Fatalf("the details show no document: %s", wordsOf(side))
	}
	return text(pre)
}

// TestTheYAMLOfOneObject: its document, from the same read as the portal
// has for any object.
func TestTheYAMLOfOneObject(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	_, side := detailsAt(t, s, podinfoPage, nodeDeployment, "yaml")
	doc := yamlOf(t, side)
	for _, want := range []string{"kind: Deployment", "name: podinfo-podinfo", "ghcr.io/stefanprodan/podinfo:6.7.1"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the document of the Deployment lacks %q", want)
		}
	}
}

// withValues gives each instance and package a password in its values.
func withValues(t *testing.T, password string) []*unstructured.Unstructured {
	t.Helper()
	objs := apitest.F1(t)
	for _, o := range objs {
		if o.GetKind() == "ModuleInstance" || o.GetKind() == "ModulePackage" {
			if err := unstructured.SetNestedField(o.Object, map[string]any{"password": password}, "spec", "values"); err != nil {
				t.Fatal(err)
			}
		}
	}
	return objs
}

// TestTheYAMLOfTheAppItself: the name of the app in About opens its details,
// and their YAML is its document without the values.
func TestTheYAMLOfTheAppItself(t *testing.T) {
	const password = "correct-horse-battery-staple"
	s := newSite(t, withValues(t, password), apitest.AllowAll)
	for page, tc := range map[string]struct{ node, kind, name string }{
		podinfoPage: {nodePodinfo, "ModuleInstance", "podinfo"}, packagePage: {"mp:pkg/podinfo", "ModulePackage", "podinfo"},
	} {
		about := overviewAt(t, s, page).about
		a := firstNode(about, func(n *html.Node) bool { return n.Data == "a" && query(t, n).Get("node") == tc.node })
		if a == nil || !strings.Contains(wordsOf(a), tc.name) {
			t.Errorf("%s: no name in About opens the details of the app itself", page)
			continue
		}
		o := overviewAt(t, s, attr(a, "href"))
		if o.side == nil || !strings.Contains(wordsOf(o.side), tc.kind) {
			t.Errorf("%s: the details of the app itself are not open, or do not name the kind %s", page, tc.kind)
			continue
		}
		views, _, _ := viewsOf(t, o.side)
		if views["YAML"] == nil || views["Events"] == nil {
			t.Errorf("%s: the details of the app itself lack a tab", page)
			continue
		}
		opened := overviewAt(t, s, attr(views["YAML"], "href"))
		doc := yamlOf(t, opened.side)
		if !strings.Contains(doc, "kind: "+tc.kind) || !strings.Contains(doc, "name: "+tc.name) {
			t.Errorf("%s: the document is not the one of the app:\n%s", page, doc)
		}
		if strings.Contains(opened.body, password) || strings.Contains(doc, "values:") {
			t.Errorf("%s: the page shows the values of the app", page)
		}
	}
}

// TestWhatIsNoObjectHasAboutOnly: a component and a group have no events and
// no document, also when the address asks for one.
func TestWhatIsNoObjectHasAboutOnly(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, tc := range []struct{ page, node, says string }{{podinfoPage, nodeComponent, "podinfo"}, {cmPage, cmRBAC, "RBAC"}} {
		for _, view := range []string{"", "events", "yaml"} {
			_, side := detailsAt(t, s, tc.page, tc.node, view)
			if _, order, open := viewsOf(t, side); !slices.Equal(order, []string{"About"}) || open != "About" {
				t.Errorf("%s at view=%q has the tabs %q with %q open, want About alone", tc.node, view, order, open)
			}
			if !strings.Contains(wordsOf(side), tc.says) || firstNode(side, isTag("pre")) != nil {
				t.Errorf("%s at view=%q shows %s", tc.node, view, wordsOf(side))
			}
		}
	}
}

// TestAViewThatThereIsNot opens About.
func TestAViewThatThereIsNot(t *testing.T) {
	_, side := detailsAt(t, newSite(t, apitest.F1(t), apitest.AllowAll), podinfoPage, nodeDeployment, "nonsense")
	if _, _, open := viewsOf(t, side); open != "About" {
		t.Errorf("the open tab is %q, want About", open)
	}
}

// TestDetailsOfAnObjectThatIsGone: a link may be older than the object. The
// panel says so, and the page beside it is whole.
func TestDetailsOfAnObjectThatIsGone(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for _, node := range []string{"obj:_/Pod/default/podinfo-podinfo-gone", "nonsense", hostile} {
		for _, view := range []string{"", "yaml"} {
			o, side := detailsAt(t, s, podinfoPage, node, view)
			if got := strings.ToLower(wordsOf(side)); !strings.Contains(got, "not there any more") {
				t.Errorf("the details of %q say %q", node, got)
			}
			if firstNode(side, isCircle) != nil || firstNode(side, isTag("pre")) != nil {
				t.Errorf("the details of %q show a state or a document", node)
			}
			checkClose(t, side, podinfoPage)
			if len(o.lines()) < 6 || wordsOf(o.about) == "" {
				t.Errorf("the page beside the details of %q is not whole", node)
			}
			if strings.Contains(o.body, "<img src=x") || strings.Contains(o.body, "<script>alert") {
				t.Errorf("the address %q became markup", node)
			}
		}
	}
}

// TestDetailsOfALockedObject: a lock and why. No facts, no events, no YAML,
// and nobody asks the cluster for the object.
func TestDetailsOfALockedObject(t *testing.T) {
	s, c := countingSite(t, apitest.F1(t), apitest.DenyResources("deployments"), false)
	for _, view := range []string{"", "events", "yaml"} {
		_, side := detailsAt(t, s, podinfoPage, nodeDeployment, view)
		words := wordsOf(side)
		if !strings.Contains(words, "podinfo-podinfo") || !strings.Contains(words, "Locked") || !strings.Contains(words, "may not read") {
			t.Errorf("view %q: the locked details do not say what is locked and why: %s", view, words)
		}
		if firstNode(side, func(n *html.Node) bool { return n.Data == "svg" && !isCircle(n) }) == nil {
			t.Errorf("view %q: there is no lock", view)
		}
		if firstNode(side, isCircle) != nil || firstNode(side, isTag("pre")) != nil || firstNode(side, func(n *html.Node) bool { return n.Data == "table" }) != nil {
			t.Errorf("view %q: the locked details show a state, events or a document", view)
		}
		if views, _, _ := viewsOf(t, side); views["Events"] != nil || views["YAML"] != nil {
			t.Errorf("view %q: the locked details have tabs for events or YAML", view)
		}
		for _, leak := range []string{"ghcr.io", "ready of", "RollingUpdate", "ScalingReplicaSet"} {
			if strings.Contains(words, leak) {
				t.Errorf("view %q: the locked details show %q", view, leak)
			}
		}
		checkClose(t, side, podinfoPage)
	}
	if n := c.objects.Load(); n != 0 {
		t.Errorf("the page asked %d times for an object that the reader may not read", n)
	}
}

// TestTheDetailsFollowTheApp: a live update renews them, and a fresh render
// of the same address holds them again, so it cannot close them.
func TestTheDetailsFollowTheApp(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for page, tc := range map[string][2]string{
		podinfoPage: {nodeDeployment, "instance:default/podinfo"}, packagePage: {nodeSource, "package:pkg/podinfo"},
	} {
		_, side := detailsAt(t, s, page, tc[0], "")
		if !follows(side, tc[1]) {
			t.Errorf("%s: the details do not follow %s", page, tc[1])
		}
		res := s.get(t, detailsPage(page, tc[0], ""), htmxRequest, func(r *http.Request) { r.Header.Set("HX-Target", "main") })
		if d := openDetails(parsed(t, res.body)); d == nil || attr(d, "data-node") != tc[0] {
			t.Errorf("%s: a fresh render of the address has not the details of %s", page, tc[0])
		}
	}
}

// TestTheDetailsAreSound: with each tab open the page is accessible, has no
// code written into it and writes cluster text as text.
func TestTheDetailsAreSound(t *testing.T) {
	fine, hostileSite := newSite(t, apitest.F1(t), apitest.AllowAll), newSite(t, hostileF1(t), apitest.AllowAll)
	shown := 0
	for _, node := range []string{nodeDeployment, nodePod, nodePodinfo, nodeComponent} {
		for _, view := range []string{"about", "events", "yaml"} {
			p := detailsPage(podinfoPage, node, view)
			o, side := detailsAt(t, fine, podinfoPage, node, view)
			checkAccessible(t, p, o.body)
			checkNoInlineCode(t, p, o.body)
			if attr(side, "aria-label") == "" && attr(side, "aria-labelledby") == "" {
				t.Errorf("%s: the details have no name for a screen reader", p)
			}
			h := bodyOf(t, hostileSite, p)
			if strings.Contains(h, "<script>alert") || strings.Contains(h, "<img src=x") {
				t.Errorf("%s writes cluster text as markup", p)
			}
			shown += strings.Count(h, "&lt;script&gt;alert(1)&lt;/script&gt;")
		}
	}
	if shown == 0 {
		t.Error("no details show the hostile text at all, so the test checks nothing")
	}
}

// bodyOf is the body of a page that has to answer.
func bodyOf(t *testing.T, s *site, p string) string {
	t.Helper()
	res := s.get(t, p)
	if res.status != http.StatusOK {
		t.Fatalf("GET %s = %d", p, res.status)
	}
	return res.body
}

// TestTheDetailsAskForWhatTheyShow: the document and the events of an object
// are read when their tab is open, and a reader without the right to one
// object sees the page of the app all the same.
func TestTheDetailsAskForWhatTheyShow(t *testing.T) {
	s, c := countingSite(t, apitest.F1(t), apitest.AllowAll, false)
	overviewAt(t, s, podinfoPage)
	if n := c.objects.Load(); n != 0 {
		t.Errorf("the page without details read %d objects", n)
	}
	detailsAt(t, s, podinfoPage, nodeDeployment, "yaml")
	if n := c.objects.Load(); n != 1 {
		t.Errorf("the document of one object took %d reads, want one", n)
	}
	// The Pod may be listed below its owner and not be read on its own.
	rule := func(_ string, a authorizationv1.ResourceAttributes) bool {
		return a.Resource != "pods" || a.Verb != "get"
	}
	o := overviewAt(t, newSite(t, apitest.F1(t), rule), detailsPage(podinfoPage, nodePod, "yaml"))
	if o.side == nil || firstNode(o.side, isTag("pre")) != nil || !strings.Contains(wordsOf(o.side), "may not read") {
		t.Error("a document that is refused is not told in the panel")
	}
}
