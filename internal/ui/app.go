package ui

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The Overview of an instance or a package: what the controller says and what
// runs, what is wrong in a sentence, the tree of what it is made of, the facts
// about it and its recorded runs. The details of one object open at the right.

// appView is the Overview of one app.
type appView struct {
	*ownerView
	// Standings are Controller, Health and the claims the app holds.
	Standings []standing
	Troubles  []trouble
	Tree      treeView
	About     []appFact
	Runs      []run
	Details   *detailsView
}

// KindLine says what the app is and where, such as "Instance in default".
func (v *appView) KindLine() string { return v.Kind.Title + " in " + v.Namespace }

// Follow are the topics of the parts that show objects and their events.
func (v *appView) Follow() string { return v.countFollow() }

// HeadFollow are the topics of the head, which shows the claims too.
func (v *appView) HeadFollow() string {
	if len(v.ProviderOf) > 0 {
		return v.Topic + " " + platformTopic
	}
	return v.Topic
}

// NothingYet says that the app has applied nothing so far.
func (v *appView) NothingYet() bool {
	empty, _ := v.nothingApplied()
	return empty
}

// appOverview makes the Overview of the app that v holds.
func (h *Handler) appOverview(r *http.Request, v *ownerView) *appView {
	a := &appView{ownerView: v}
	if v.Problem != nil {
		return a
	}
	q := r.URL.Query()
	var g v1.Graph
	v.GraphProblem = h.fetchGraph(r, v.Base+"/graph", &g)
	if v.GraphProblem == nil {
		setCount(v.Tabs, tabResources, resourceCount(v, &g))
	}
	v.Events = h.events(r, v.Base+"/events", url.Values{"scope": {"all"}}, "")
	v.countEvents()
	if len(v.ProviderOf) > 0 {
		v.plat = h.readPlatform(r)
	}

	a.Standings = append(a.Standings, controllerStanding(v.Reconcile), healthStanding(v.Health))
	for _, c := range v.ProviderOf {
		a.Standings = append(a.Standings, claimNamed(c))
	}
	ln := appLinks{base: v.Base, query: q}
	a.Troubles = troubles(v, &g, ln)
	a.Tree = treeOf(&g, ln)
	a.About = aboutOf(v, g.Root, ln)
	a.Runs = pastRuns(v.History)
	if id := q.Get("node"); id != "" {
		a.Details = h.details(r, v, &g, id, ln)
	}
	return a
}

// claimNames are the words of a claim beside its name.
var claimNames = map[string]string{
	"provider":             "Accepted",
	"accepted, not active": "Accepted, not active",
	"removal blocked":      "Removal blocked",
	"claim waiting":        "Waiting",
	"claim refused":        "Refused",
	"claim locked":         "Locked",
}

// claimNamed is the standing of a claim where its name stands beside it.
func claimNamed(c v1.ProviderClaim) standing {
	s := claimState(c)
	s.Word = firstOf(claimNames[s.Word], notKnown)
	return s
}

// --- Links ---

// appLinks makes the links of one app's Overview. Each keeps what is open.
type appLinks struct {
	base  string
	query url.Values
}

// appViews are the tabs of the details, in order.
const (
	viewAbout  = "about"
	viewEvents = "events"
	viewYAML   = "yaml"
)

// with is the page with the parameters that change puts right.
func (l appLinks) with(change func(url.Values)) string {
	q := url.Values{}
	for _, k := range []string{"node", "view", "expand"} {
		if vs := l.query[k]; len(vs) > 0 {
			q[k] = append([]string(nil), vs...)
		}
	}
	change(q)
	if len(q) == 0 {
		return l.base
	}
	return l.base + "?" + q.Encode()
}

// node opens the details of a node. group is the group that it is folded
// into, which opens too, so that the graph has the node.
func (l appLinks) node(id, group string) string {
	return l.with(func(q url.Values) {
		q.Set("node", id)
		q.Del("view")
		if group != "" && !hasValue(q, "expand", group) {
			q.Add("expand", group)
		}
	})
}

// view is a tab of the details that are open.
func (l appLinks) view(name string) string {
	return l.with(func(q url.Values) {
		q.Set("view", name)
		if name == viewAbout {
			q.Del("view")
		}
	})
}

// closed is the page without the details.
func (l appLinks) closed() string {
	return l.with(func(q url.Values) { q.Del("node"); q.Del("view") })
}

// toggle opens the group id in the tree, or closes it.
func (l appLinks) toggle(id string) string {
	return l.with(func(q url.Values) {
		open := q["expand"]
		q.Del("expand")
		found := false
		for _, e := range open {
			if e == id {
				found = true
				continue
			}
			q.Add("expand", e)
		}
		if !found {
			q.Add("expand", id)
		}
	})
}

func (l appLinks) events() string { return l.base + "?tab=" + tabEvents }

func hasValue(q url.Values, name, value string) bool {
	for _, v := range q[name] {
		if v == value {
			return true
		}
	}
	return false
}

// nodeKey names the line of a node for the page script, which puts the focus
// there when the details close.
func nodeKey(id string) string { return "node:" + id }

// --- About ---

// appFact is one line of "About": a text, a time, links or a list.
type appFact struct {
	Label string
	Text  string
	Mono  bool
	// Muted: the text stands for something that is not recorded.
	Muted bool
	Time  *time.Time
	Links []link
	// Key is the focus key of a single link.
	Key  string
	List []string
}

// textFact is a fact with its text, or with what stands for none.
func textFact(label, text, none string, mono bool) appFact {
	if text == "" {
		return appFact{Label: label, Text: none, Muted: true}
	}
	return appFact{Label: label, Text: text, Mono: mono}
}

// aboutOf lists what the cluster records about the app. root is the node of
// the app itself, whose details open at its name.
func aboutOf(v *ownerView, root string, ln appLinks) []appFact {
	id := identityOf(v)
	name := appFact{Label: "Name", Text: v.Name, Mono: true}
	if root != "" {
		name = appFact{Label: "Name", Links: []link{{Text: v.Name, Href: ln.node(root, "")}}, Key: nodeKey(root)}
	}
	out := []appFact{name}
	var account, managed string
	var applied *time.Time
	var uses []string
	switch {
	case v.Instance != nil:
		in := v.Instance
		out = append(out, textFact("Module", in.Module.Path, notRecorded, true), textFact("Version", in.Module.Version, notRecorded, true))
		account, applied, uses = in.ServiceAccountName, in.LastAppliedAt, in.RenderContracts
		managed = managedBy(in.Owner)
	case v.Package != nil:
		p := v.Package
		rev := ""
		if p.SourceArtifact != nil {
			rev = firstOf(p.SourceArtifact.Revision, p.SourceArtifact.Digest)
		}
		out = append(out,
			textFact("Source", strings.TrimPrefix(id.Subtitle, "from "), notRecorded, true),
			textFact("Path", p.Path, notRecorded, true),
			textFact("Interval", id.Interval, notRecorded, false),
			textFact("Prunes", yesNo(p.Prune), notRecorded, false),
			textFact("Revision", rev, notRecorded, true),
			dependsFact(v))
		account, applied = p.ServiceAccountName, p.LastAppliedAt
		managed = managedBy(ownerController)
	}
	as := textFact("Applied as", account, "the controller's own ServiceAccount", true)
	if v.Instance != nil && v.Instance.Owner == ownerCLI {
		as = appFact{Label: "Applied as", Text: "the person at the CLI", Muted: true}
	}
	last := appFact{Label: "Last applied", Time: applied}
	if applied == nil {
		last = appFact{Label: last.Label, Text: notRecorded, Muted: true}
	}
	used := appFact{Label: "Uses", List: uses}
	if len(uses) == 0 {
		used = appFact{Label: used.Label, Text: notRecorded, Muted: true}
	}
	return append(out,
		appFact{Label: "Namespace", Text: v.Namespace, Mono: true},
		appFact{Label: "Managed by", Text: managed, Mono: true},
		as,
		appFact{Label: "Objects", Text: itoa(v.inventoryCount())},
		last, used)
}

// managedBy is the name of an owner as the manifests have it. An owner that
// the portal does not know is shown as written.
func managedBy(owner string) string {
	switch owner {
	case ownerController:
		return "opm-controller"
	case ownerCLI:
		return "opm-cli"
	}
	return owner + " (not known)"
}

func yesNo(b *bool) string {
	switch {
	case b == nil:
		return ""
	case *b:
		return yesWord
	}
	return "no"
}

// dependsFact links the packages that a package waits for.
func dependsFact(v *ownerView) appFact {
	f := appFact{Label: "Depends on"}
	for _, d := range v.Package.DependsOn {
		ns := firstOf(d.Namespace, v.Namespace)
		f.Links = append(f.Links, link{Text: ns + "/" + d.Name, Href: packageKind.base(ns, d.Name)})
	}
	if len(f.Links) == 0 {
		f.Text, f.Muted = "nothing", true
	}
	return f
}

// --- History ---

// run is one recorded run of the controller.
type run struct {
	Circle, Word string
	Action       string
	Objects      string
	// At is when the run ended, else when it began; nil where the cluster
	// recorded neither.
	At      *time.Time
	Message string
}

// pastRuns are the recorded runs, the newest first as the API serves them.
func pastRuns(history []v1.HistoryEntry) []run {
	out := make([]run, 0, len(history))
	for i := range history {
		e := &history[i]
		rn := run{Circle: circleUnknown, Word: notKnown, Action: e.Action, At: e.FinishedAt, Message: e.Message}
		switch e.Outcome {
		case outcomeOK:
			rn.Circle, rn.Word = circleDone, outcomeOK
			rn.Objects = itoa(e.InventoryCount) + " " + plural(int(e.InventoryCount), "object", "objects")
		case outcomeFailed:
			rn.Circle, rn.Word = circleError, outcomeFailed
		}
		if rn.At == nil {
			rn.At = e.StartedAt
		}
		out = append(out, rn)
	}
	return out
}
