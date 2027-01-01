package ui

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// TestPackageCardsOnF1: the package's identity names its subtitle, interval,
// prune and an unrecorded revision; the Applied block reads Failed, retrying,
// names the cadence of a source failure, keeps the Reconciling mark as a note
// and draws three failed dots and no other (portal:D9:R1).
func TestPackageCardsOnF1(t *testing.T) {
	main := mainOf(newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/packages/pkg/podinfo").body)
	head := between(main, `id="owner-head"`, "</section>")
	for _, want := range []string{`<p class="subtitle mono">from OCIRepository pkg/<wbr>podinfo-release</p>`,
		`<dt>Interval</dt><dd>every 1 min</dd>`, `<dt>Revision</dt><dd><span class="muted">not recorded</span></dd>`,
		`<dt>Source</dt><dd class="mono">OCIRepository pkg/podinfo-release</dd>`, `aria-describedby="tip-owner">Owner</button>`, `aria-describedby="tip-applier">Applier</button>`} {
		if !strings.Contains(head, want) {
			t.Errorf("identity lacks %s", want)
		}
	}
	if got := pruneLine(t, head); got != "on" {
		t.Errorf("the prune line reads %q, want on: the controller of F1 reports no decision", got)
	}
	if strings.Contains(head, "<dt>Module</dt>") {
		t.Error("the identity keeps a Module row")
	}
	applied := between(main, `id="applied-card"`, "</section>")
	if !strings.Contains(main, `class="state-block hue-degraded" id="applied-card"`) {
		t.Error("the Applied block is not degraded")
	}
	for _, want := range []string{`<span class="sb-word">Failed, retrying</span>`,
		"Failed on the last 2 attempts, retrying every 1 min", `<p class="sb-note reconciling">Reconciling: Progressing, since `,
		"Warning events, last hour", "No reconcile errors", "At most ten attempts are kept", "Show history", "last 2 attempts"} {
		if !strings.Contains(applied, want) {
			t.Errorf("Applied block lacks %q:\n%s", want, applied)
		}
	}
	dots := regexp.MustCompile(`class="adot ([a-z-]+)"`).FindAllStringSubmatch(applied, -1)
	if len(dots) != 2 {
		t.Fatalf("%d dots; want two", len(dots))
	}
	for _, d := range dots {
		if d[1] != "dot-failed" {
			t.Errorf("dot %s; want failed", d[1])
		}
	}
}

// f1Conditions is F1 with the conditions of one object replaced, each given as
// type, status and reason.
func f1Conditions(t *testing.T, kind, name string, conds ...[3]string) []*unstructured.Unstructured {
	t.Helper()
	objs := apitest.F1(t)
	raw := make([]any, 0, len(conds))
	for _, c := range conds {
		raw = append(raw, map[string]any{"type": c[0], "status": c[1], "reason": c[2], "message": "says " + c[0],
			"lastTransitionTime": "2026-10-21T16:05:00Z", "observedGeneration": int64(1)})
	}
	for _, o := range objs {
		if o.GetKind() == kind && o.GetName() == name {
			if err := unstructured.SetNestedSlice(o.Object, raw, "status", "conditions"); err != nil {
				t.Fatal(err)
			}
			return objs
		}
	}
	t.Fatalf("the F1 capture has no %s %s", kind, name)
	return nil
}

// conditionItem returns the entry of one condition in the list of an owner
// page.
func conditionItem(t *testing.T, main, typ string) string {
	t.Helper()
	for _, li := range strings.Split(between(main, `<ol class="conditions">`, "</ol>"), "<li ")[1:] {
		if strings.Contains(li, `<span class="cond-type">`+typ+`</span>`) {
			return li
		}
	}
	t.Fatalf("the page lists no condition %s", typ)
	return ""
}

// TestPackageThatWaitsExplainsEachCondition: one reason at two conditions
// reads differently at each, and the Applied card takes the sentence of the
// wait.
func TestPackageThatWaitsExplainsEachCondition(t *testing.T) {
	// Scenario: One reason at two conditions
	// Fails when: Drifted and Reconciling do not each show a meaning of their own and a next step, or the
	// Applied card shows another meaning than the one of Reconciling.
	objs := f1Conditions(t, "ModulePackage", "podinfo", [3]string{"Drifted", "Unknown", "DependencyNotHealthy"},
		[3]string{"Ready", "True", "ReconciliationSucceeded"}, [3]string{"Reconciling", "True", "DependencyNotHealthy"})
	main := mainOf(newSite(t, objs, apitest.AllowAll).get(t, "/packages/pkg/podinfo").body)
	meaning := func(typ string) string {
		li := conditionItem(t, main, typ)
		if !strings.Contains(li, `<p class="cond-next">`) {
			t.Errorf("%s shows no next step:\n%s", typ, li)
		}
		return strings.TrimPrefix(between(li, `<p class="cond-meaning">`, "</p>"), `<p class="cond-meaning">`)
	}
	waits, compares := meaning("Reconciling"), meaning("Drifted")
	if waits == "" || compares == "" || waits == compares {
		t.Fatalf("want a meaning of its own at each condition:\nReconciling: %q\nDrifted:     %q", waits, compares)
	}
	applied := between(main, `id="applied-card"`, "</section>")
	if !strings.Contains(applied, `<span class="sb-word">Reconciling</span>`) {
		t.Errorf("the Applied card does not read Reconciling:\n%s", applied)
	}
	if !strings.Contains(applied, `<p class="sb-note">`+waits+`</p>`) || strings.Contains(applied, compares) {
		t.Errorf("the Applied card does not show the meaning of Reconciling alone:\n%s", applied)
	}
}

// TestInstanceShowsAMissingRightAsInformation: a controller that may not watch
// does not read like one that found nothing, and the instance stays Applied.
func TestInstanceShowsAMissingRightAsInformation(t *testing.T) {
	for _, c := range []struct {
		status, reason, tone string
		noted                bool
	}{
		{"False", "WatchForbidden", "tone-informational", true},
		{"Unknown", "DriftCheckForbidden", "tone-informational", true},
		{"True", "DriftDetected", "tone-informational", true},
		{"True", "DriftUndoGivenUp", "tone-informational", true},
		{"False", "InSync", "tone-normal", false},
	} {
		t.Run(c.reason, func(t *testing.T) {
			objs := f1Conditions(t, "ModuleInstance", "podinfo",
				[3]string{"Ready", "True", "ReconciliationSucceeded"}, [3]string{"Drifted", c.status, c.reason})
			main := mainOf(newSite(t, objs, apitest.AllowAll).get(t, "/instances/default/podinfo").body)
			li := conditionItem(t, main, "Drifted")
			if !strings.Contains(li, c.tone) {
				t.Errorf("want %s:\n%s", c.tone, li)
			}
			if !strings.Contains(li, `<p class="cond-meaning">`) || !strings.Contains(li, `<p class="cond-next">`) {
				t.Errorf("no meaning or no next step:\n%s", li)
			}
			applied := between(main, `id="applied-card"`, "</section>")
			if !strings.Contains(applied, `<span class="sb-word">Applied</span>`) {
				t.Errorf("the Applied card does not read Applied:\n%s", applied)
			}
			// Scenarios: The controller may not watch the objects; The account may not do the comparison; An object was
			// changed by hand; Nothing to note
			// Fails when: the card has no line with the reason and its meaning, or has one for InSync.
			meaning := strings.TrimPrefix(between(li, `<p class="cond-meaning">`, "</p>"), `<p class="cond-meaning">`)
			line := `<p class="sb-note">Drifted: ` + c.reason + ". " + meaning + "</p>"
			if strings.Contains(applied, line) != c.noted || strings.Contains(applied, "Drifted: ") != c.noted {
				t.Errorf("want a note of %s on the Applied card = %v:\n%s", c.reason, c.noted, applied)
			}
		})
	}
}

// TestBrokenRolloutHandsOffToResources: the image-break sample's Health
// card counts the Pod's waiting reason, and its link lists that Pod.
func TestBrokenRolloutHandsOffToResources(t *testing.T) {
	s := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	health := between(mainOf(s.get(t, "/instances/default/podinfo").body), `id="health-card"`, "</section>")
	if !strings.Contains(health, `<strong>1</strong> <span class="mono">ImagePullBackOff</span>`) {
		t.Errorf("the waiting reason is not counted once, at the Pod:\n%s", health)
	}
	m := regexp.MustCompile(`href="(/instances/default/podinfo\?reason=ImagePullBackOff&amp;tab=resources)"`).FindStringSubmatch(health)
	if m == nil {
		t.Fatalf("no ImagePullBackOff count:\n%s", health)
	}
	res := mainOf(s.get(t, strings.ReplaceAll(m[1], "&amp;", "&")).body)
	rows := between(res, `id="components"`, "</section>")
	if !strings.Contains(rows, "podinfo-podinfo-794bd8c7fb-cc5ql") || strings.Contains(rows, "Service default/") {
		t.Errorf("the reason filter does not list just the waiting Pod's branch:\n%s", rows)
	}
}

// TestProviderCardOnF1 (portal:D15:R2): backup-provider's Provider card
// reads Active, its pill shows, and a caller who may not list
// registrations sees a locked standing.
func TestProviderCardOnF1(t *testing.T) {
	main := mainOf(newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/instances/default/backup-provider").body)
	card := between(main, `id="provider-card"`, "</section>")
	if !strings.Contains(main, `class="state-block hue-healthy" id="provider-card"`) {
		t.Error("the Provider block is not healthy")
	}
	for _, want := range []string{`<span class="sb-word">Active</span>`, "Provides traits/backup@v1alpha1 for the platform",
		`active since <time`, "No registration problems", `href="/instances/default/backup-provider?tab=provider">Open the Provider tab</a>`} {
		if !strings.Contains(card, want) {
			t.Errorf("Provider card lacks %q:\n%s", want, card)
		}
	}
	// The kicker's pill is providerPill's tip: the standing in hidden text and
	// the registration's standing in the tip (TestProviderPillNamesEveryStanding).
	kicker := between(main, `id="owner-head"`, "</h1>")
	for _, want := range []string{`<span class="prov prov-active">`, `Provider</span><span class="vh">standing: active</span>`, `role="tooltip">Registration `} {
		if !strings.Contains(kicker, want) {
			t.Errorf("the Provider pill lacks %q:\n%s", want, kicker)
		}
	}
	locked := mainOf(newSite(t, apitest.F1(t), apitest.DenyResources("transformerregistrations")).get(t, "/instances/default/backup-provider").body)
	if card := between(locked, `id="provider-card"`, "</section>"); !strings.Contains(locked, `class="state-block hue-locked" id="provider-card"`) || !strings.Contains(card, "locked-panel") {
		t.Errorf("forbidden registrations: Provider card:\n%s", card)
	}
	if strings.Contains(mainOf(newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/instances/default/podinfo").body), `id="provider-card"`) {
		t.Error("an instance that holds no registration shows a Provider card")
	}
}

// TestTabsShowTheirOwnRegions (portal:D9): each tab renders the cards and
// its own regions only, and the details panel only on Graph and Resources.
func TestTabsShowTheirOwnRegions(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	regions := map[string][]string{
		"graph":     {`id="graph"`, `id="detail"`},
		"resources": {`id="components"`, `id="detail"`},
		"events":    {`id="events"`},
		"logs":      {`id="logs"`},
		"yaml":      {`id="yaml"`},
	}
	for tab, own := range regions {
		main := mainOf(s.get(t, "/instances/default/podinfo?tab="+tab).body)
		for _, card := range []string{`id="owner-head"`, `id="applied-card"`, `id="health-card"`, `id="conditions"`} {
			if !strings.Contains(main, card) {
				t.Errorf("tab %s lacks %s", tab, card)
			}
		}
		for other, ids := range regions {
			for _, id := range ids {
				has := strings.Contains(main, id)
				mine := false
				for _, o := range own {
					mine = mine || o == id
				}
				if has != mine {
					t.Errorf("tab %s: %s present %v (region of %s)", tab, id, has, other)
				}
			}
		}
		if !strings.Contains(main, `href="/instances/default/podinfo?tab=`+tab+`" aria-current="page"`) {
			t.Errorf("tab %s is not marked current", tab)
		}
	}
}

// TestYAMLTabListsASecretAsNeverRead (portal:D8:R1): the read API serves a
// core Secret with access "withheld", so the test uses that value. The Secret
// is a disabled option, the page fetches nothing for it and shows no content.
func TestYAMLTabListsASecretAsNeverRead(t *testing.T) {
	h := &Handler{}
	v := ownerView{Kind: instanceKind, Base: "/instances/default/app", Components: h.components("/instances/default/app", []v1.Component{{
		Name: "db", Objects: []v1.InventoryObject{{Ref: v1.ObjectRef{Version: "v1", Kind: "Secret", Namespace: "default", Name: "db"}, Access: v1.AccessWithheld}},
	}})}
	h.ownerYAMLTab(httptestRequest(t, "/instances/default/app?tab=yaml"), &v, &v1.Graph{})
	v.Tab = tabYAML
	out := between(renderMain(t, "owner", v), `id="yaml"`, "</section>")
	if !strings.Contains(out, "default/db (Secret data is never read)") || !strings.Contains(out, "disabled") || strings.Contains(out, "kind: ") || v.YAML.Has {
		t.Errorf("Secret in the YAML picker:\n%s", out)
	}
}

// TestYAMLTabSkipsAnObjectItCannotList: an object that is forbidden or not
// readable is not in the picker; only a withheld object is, and as never read.
func TestYAMLTabSkipsAnObjectItCannotList(t *testing.T) {
	obj := func(name, access string) v1.InventoryObject {
		return v1.InventoryObject{Ref: v1.ObjectRef{Version: "v1", Kind: "ConfigMap", Namespace: "default", Name: name}, Access: access}
	}
	v := ownerView{Kind: instanceKind, Base: "/instances/default/app", Components: (&Handler{}).components("/instances/default/app", []v1.Component{{
		Name: "app", Objects: []v1.InventoryObject{obj("ok", v1.AccessOK), obj("denied", v1.AccessForbidden), obj("down", v1.AccessNotReadable), obj("held", v1.AccessWithheld)},
	}})}
	got := map[string]bool{}
	for _, e := range yamlEntries(&v) {
		got[e.ref.Name] = e.secret
	}
	if len(got) != 2 || got["ok"] || !got["held"] {
		t.Errorf("entries = %v, want ok pickable and held listed as never read", got)
	}
}

// TestOwnerCardsEscapeClusterText: hostile controller text on the cards,
// the dots' titles and every tab is shown as text.
func TestOwnerCardsEscapeClusterText(t *testing.T) {
	s := newSite(t, hostileF1(t), apitest.AllowAll)
	for _, tab := range []string{"graph", "resources", "events", "yaml&object=apps/Deployment/default/podinfo-podinfo"} {
		main := mainOf(s.get(t, "/instances/default/podinfo?tab="+tab).body)
		if strings.Contains(main, "<script>alert") || strings.Contains(main, "<img src=x") {
			t.Errorf("tab %s renders cluster text as markup", tab)
		}
	}
	pkg := mainOf(s.get(t, "/packages/pkg/podinfo").body)
	dots := between(pkg, `<span class="adots">`, "</div>")
	if !strings.Contains(dots, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Errorf("the dots' titles do not carry the hostile message escaped:\n%s", dots)
	}
	// The hostile text reaches the controller's note, the tips and the history rows of the Applied block,
	// and the summary of the Provider block, and is escaped in each.
	reg := v1.Registration{Name: "default.x", Message: hostile, Reason: "CatalogUnresolved",
		Conditions: []v1.Condition{{Type: "Ready", Reason: "CatalogUnresolved", Meaning: hostile}}}
	pv := ownerView{Topic: "instance:default/x", Base: "/instances/default/x",
		ProviderOf: []v1.ProviderClaim{{Registration: "default.x", Access: v1.AccessOK, Verdict: "Refused", Reason: "CatalogUnresolved"}, {Registration: hostile, Access: v1.AccessOK, Verdict: "Pending"}},
		plat:       platformRead{Read: true, Doc: v1.Platform{Registrations: []v1.Registration{reg}}}}
	provider := renderPartialAt(t, "state-block", cardsHandler().providerBlock(&pv))
	for _, tc := range []struct{ page, from, to, what string }{
		{pkg, `id="applied-card"`, `class="sb-caption"`, "the Applied block's summary and notes"},
		{pkg, `<span class="adots">`, `<span class="hist-count">`, "the attempt tips"},
		{pkg, `<ol class="timeline">`, `</ol>`, "the history rows"},
		{provider, `class="sb-summary"`, `class="sb-reasons"`, "the Provider block's summary and notes"},
	} {
		part := between(tc.page, tc.from, tc.to)
		if !strings.Contains(part, "&lt;script&gt;alert(1)&lt;/script&gt;") || strings.Contains(part, "<script>") || strings.Contains(part, "<img src=x") {
			t.Errorf("%s: hostile text is not shown escaped:\n%s", tc.what, part)
		}
	}
}

func httptestRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
}

// TestFoldedObjectsFocusTheirOwnNode: every Graph link of cert-manager's
// folded configuration objects opens the group expanded and focuses a node
// the expanded graph draws.
func TestFoldedObjectsFocusTheirOwnNode(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	res := mainOf(s.get(t, "/instances/cert-manager/cert-manager?tab=resources").body)
	links := regexp.MustCompile(`<a class="row-link" href="(/instances/cert-manager/cert-manager\?expand=[^"]+)">`).FindAllStringSubmatch(res, -1)
	if len(links) == 0 {
		t.Fatal("no folded object links to the graph")
	}
	const group = "grp:configuration/mi/cert-manager/cert-manager/"
	expanded := mainOf(s.get(t, "/instances/cert-manager/cert-manager?tab=graph&expand="+group+"crds&expand="+group+"rbac&expand="+group+"webhooks").body)
	for _, l := range links {
		u, err := url.Parse(strings.ReplaceAll(l[1], "&amp;", "&"))
		if err != nil {
			t.Fatal(err)
		}
		focus := u.Query().Get("focus")
		if !strings.Contains(expanded, `data-node="`+html.EscapeString(focus)+`"`) {
			t.Errorf("focus %q names no node of the expanded graph", focus)
		}
	}
}

// TestPodPanelLogsOpenItsPane: a Pod's panel links to its first
// container's pane on the Logs tab, on the page and as a fragment.
func TestPodPanelLogsOpenItsPane(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	const pod = "obj:_/Pod/default/podinfo-podinfo-d9585d794-67j74"
	want := `href="/instances/default/podinfo?tab=logs&amp;log=log_podinfo-podinfo-d9585d794-67j74_podinfo"`
	if page := mainOf(s.get(t, "/instances/default/podinfo?tab=graph&focus="+url.QueryEscape(pod)).body); !strings.Contains(page, want) {
		t.Error("the page's Pod panel lacks its Logs link to the pane")
	}
	if frag := s.get(t, "/instances/default/podinfo/node?id="+url.QueryEscape(pod), htmxRequest).body; !strings.Contains(frag, want) {
		t.Error("the Pod panel fragment lacks its Logs link to the pane")
	}
}

// TestOwnerTabsCarryTheirCounts (portal:D19:R3): Resources counts the
// objects and the runtime children below them and a package's source row, Events the folded lines of
// the merged feed (the owner's and those of every object it reaches); both count the whole list when a filter narrows the tab.
// A tab whose source is a problem keeps an empty count span, so a live refresh
// can remove the old number; when the owner document itself is a problem the
// page draws no strip.
func TestOwnerTabsCarryTheirCounts(t *testing.T) {
	follow := `instance:default/podinfo events:instance:default/podinfo`
	count := func(name string, n int) string {
		return `<span class="tab-n" id="tab-n-` + name + `" data-follow="` + follow + `">` + strconv.Itoa(n) + `</span>`
	}
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	// The Service and the Deployment, the ReplicaSet and its two Pods.
	tabs := tabsOf(mainOf(s.get(t, "/instances/default/podinfo").body))
	for _, want := range []string{"Resources " + count("resources", 5), "Events " + count("events", 18), ">Graph</a>", ">Logs</a>", ">YAML</a>"} {
		if !strings.Contains(tabs, want) {
			t.Errorf("the instance tabs lack %s:\n%s", want, tabs)
		}
	}
	// A package with an empty inventory lists one row, its source, and counts it
	// (portal:D19:R4: a count covers everything the tab lists), also under a
	// reason filter that hides the row.
	for _, path := range []string{"/packages/pkg/podinfo", "/packages/pkg/podinfo?tab=resources", "/packages/pkg/podinfo?tab=resources&reason=X"} {
		pkg := tabsOf(mainOf(s.get(t, path).body))
		if !strings.Contains(pkg, `Resources <span class="tab-n" id="tab-n-resources" data-follow="package:pkg/podinfo events:package:pkg/podinfo">1</span>`) {
			t.Errorf("%s: the package tabs:\n%s", path, pkg)
		}
	}
	// A filter narrows the list, not the tab: the unfiltered counts stay.
	broken := newSite(t, apitest.F1Broken(t), apitest.AllowAll)
	unfiltered := tabsOf(mainOf(broken.get(t, "/instances/default/podinfo").body))
	for _, path := range []string{"/instances/default/podinfo?tab=events&type=Warning", "/instances/default/podinfo?tab=resources&reason=ImagePullBackOff"} {
		got := tabsOf(mainOf(broken.get(t, path).body))
		for _, name := range []string{"tab-n-resources", "tab-n-events"} {
			if between(got, `id="`+name+`"`, "</span>") != between(unfiltered, `id="`+name+`"`, "</span>") {
				t.Errorf("%s: %s changed under a filter:\n%s\nunfiltered:\n%s", path, name, got, unfiltered)
			}
		}
	}
	if !strings.Contains(unfiltered, count("resources", 7)) {
		t.Errorf("the broken rollout lists seven rows:\n%s", unfiltered)
	}
	// The owner document itself is a problem: the page draws no strip at all.
	denied := newSite(t, apitest.F1(t), apitest.DenyResources("moduleinstances")).get(t, "/instances/default/podinfo").body
	if strings.Contains(denied, "tab-n") {
		t.Error("a tab count shows while the owner document is a problem")
	}
	// The events read is a problem on an otherwise readable instance: the strip still
	// draws, with the Resources count and an Events span that is empty but present and
	// followed, so a refresh replaces the number the page showed before.
	noEvents := tabsOf(mainOf(newSite(t, apitest.F1(t), apitest.DenyResources("events")).get(t, "/instances/default/podinfo").body))
	if !strings.Contains(noEvents, "Resources "+count("resources", 5)) {
		t.Errorf("an unreadable feed takes the Resources count with it:\n%s", noEvents)
	}
	if want := `Events<span class="tab-n" id="tab-n-events" data-follow="` + follow + `"></span>`; !strings.Contains(noEvents, want) {
		t.Errorf("an unreadable events feed leaves no empty, followed Events count span (want %s):\n%s", want, noEvents)
	}
}

// TestATabOpensWithoutScript (portal:D19:R3): ?tab=resources renders the
// Resources tab as the current one, from the server alone, and the region it
// opens is named by a heading only a screen reader sees.
func TestATabOpensWithoutScript(t *testing.T) {
	main := mainOf(newSite(t, apitest.F1(t), apitest.AllowAll).get(t, "/instances/default/podinfo?tab=resources").body)
	if !strings.Contains(tabsOf(main), `<a href="/instances/default/podinfo?tab=resources" aria-current="page">Resources`) {
		t.Errorf("Resources is not the current tab:\n%s", tabsOf(main))
	}
	if strings.Contains(main, "<script") {
		t.Error("the main region carries a script; the tab opens without one")
	}
	if !strings.Contains(main, `<h2 class="vh" id="components-h">Resources`) || !strings.Contains(main, `aria-labelledby="components-h"`) {
		t.Error("the Resources region lost its hidden heading or its aria-labelledby")
	}
}

// TestTabRegionsKeepTheirHeadingForScreenReaders (portal:D19:R3): every
// region a tab opens keeps its h2 and its id, which the region names itself
// by, and hides the heading from sight.
func TestTabRegionsKeepTheirHeadingForScreenReaders(t *testing.T) {
	s := newSite(t, apitest.F1(t), apitest.AllowAll)
	for path, ids := range map[string][]string{
		"/instances/default/podinfo?tab=graph":                                       {"graph-h"},
		"/instances/default/podinfo?tab=resources":                                   {"components-h"},
		"/instances/default/podinfo?tab=events":                                      {"events-h"},
		"/instances/default/podinfo?tab=logs":                                        {"logs-h"},
		"/instances/default/podinfo?tab=yaml":                                        {"yaml-h"},
		"/instances/default/backup-provider?tab=provider":                            {"provider-tab-h"},
		"/catalog?path=testing.opmodel.dev/catalogs/controller/backup@v0":            {"claims-h"},
		"/catalog?path=testing.opmodel.dev/catalogs/controller/backup@v0&tab=events": {"events-h"},
	} {
		main := mainOf(s.get(t, path).body)
		for _, id := range ids {
			if !strings.Contains(main, `<h2 class="vh" id="`+id+`">`) || !strings.Contains(main, `aria-labelledby="`+id+`"`) {
				t.Errorf("%s: the region named by %s lost its hidden heading", path, id)
			}
		}
	}
}
