package ui

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/catalogs"
)

// The page of an instance or a package. The Overview has what the controller
// says and what runs, what is wrong in a sentence, the tree of what it is made
// of, the facts about it and its recorded runs; the tab Graph has the graph. On
// both the details of one object open at the right. The other tabs are in
// ownertabs.go and claims.go.

// appView is the page of one app with the tab that is open.
type appView struct {
	*ownerView
	// Standings are Controller, Health and the claims the app holds.
	Standings []standing
	Troubles  []trouble
	Notices   []notice
	Tree      treeView
	Graph     graphView
	// Keep is what a live update of the tree asks for.
	Keep    string
	About   []appFact
	Runs    []run
	Details *detailsView
	// Of each other tab only the one that is open is set.
	Lines *eventList
	Logs  *logsTab
	// Versions is the tab Versions.
	Versions *versionsTab
	Tables   []conditionTable
	Claims   *claimsView
}

// KindLine says what the app is and where, such as "Instance in default".
func (v *appView) KindLine() string { return v.Kind.Title + " in " + v.Namespace }

// Follow are the topics of the parts that show objects and their events.
func (v *appView) Follow() string { return v.countFollow() }

// HeadFollow are the topics of the parts that show something of the Platform
// too: the claims, and the documentation of what the app uses.
func (v *appView) HeadFollow() string {
	if len(v.ProviderOf) > 0 || v.plat.Read {
		return v.Topic + " " + platformTopic
	}
	return v.Topic
}

// topics are the stream topics of the page.
func (v *appView) topics() []string {
	out := append([]string{}, strings.Fields(v.Follow())...)
	for _, t := range strings.Fields(v.HeadFollow()) {
		out = appendUnique(out, t)
	}
	if v.Claims != nil && v.Claims.Users != nil {
		for _, t := range strings.Fields(v.Claims.Users.Follow) {
			out = appendUnique(out, t)
		}
	}
	return out
}

// NothingYet says that the app has applied nothing so far.
func (v *appView) NothingYet() bool {
	empty, _ := v.nothingApplied()
	return empty
}

// appPage makes the tab of the app that v holds.
func (h *Handler) appPage(r *http.Request, v *ownerView) *appView {
	a := &appView{ownerView: v}
	if v.Problem != nil {
		return a
	}
	q := r.URL.Query()
	v.Events = h.events(r, v.Base+"/events", url.Values{"scope": {"all"}})
	v.countEvents()
	if len(v.ProviderOf) > 0 || v.Tab == tabOverview {
		v.plat = h.readPlatform(r)
	}
	a.Standings = v.standings()
	for _, c := range v.ProviderOf {
		a.Standings = append(a.Standings, claimNamed(c))
	}
	switch v.Tab {
	case tabEvents:
		a.Lines = eventLinesOf(v, q)
	case tabLogs:
		a.Logs = logsOf(v, q)
	case tabVersions:
		a.Versions = versionsOf(v)
	case tabConditions:
		a.Tables = conditionsOf(v)
	case tabProvider:
		a.Claims = h.claimsOf(r, v, q)
	default:
		h.objects(r, a, q)
	}
	return a
}

// objects makes the Overview or the Graph: the tabs that show the objects.
func (h *Handler) objects(r *http.Request, a *appView, q url.Values) {
	v := a.ownerView
	reason := ""
	if v.Tab == tabOverview {
		reason = strings.TrimSpace(q.Get("reason"))
	}
	var g v1.Graph
	v.GraphProblem = h.fetchLevels(r, v.Base+"/graph", &g)
	a.Keep = keepOf(q, &g)
	q = settled(q, &g)
	for i := range v.Tabs {
		// What is open in the tree is open in the graph.
		v.Tabs[i].Href = tabHref(v.Base, q, v.Tabs[i].Name)
	}
	ln := appLinks{base: v.Base, tab: v.Tab, query: q, g: &g}
	if v.Tab == tabGraph {
		a.Graph = graphOf(v, &g, ln, q, a.Keep)
	} else {
		a.Troubles, a.Notices = troubles(v, &g, ln), notices(v, ln)
		if reason == "" {
			a.Tree = treeOf(&g, ln)
		} else {
			a.Tree = h.treeWith(r, v, reason, ln)
		}
		if g.Folding != nil && g.Folding.Folds || reason != "" {
			a.Tree.Form = reasonForm(v, r.URL.Query(), reason)
		}
		a.About = aboutOf(v, g.Root, ln)
		a.Runs = pastRuns(v.History)
	}
	if open := q.Get("node"); open != "" {
		if held, old := v.hasObject(open); held && !old && v.Tab == tabOverview && v.GraphProblem == nil {
			// A line of the tree can be one that the graph has no box for.
			complete(&g, v, func(ref v1.ObjectRef, _ *v1.ObjectHealth) bool { return objectNodeID(ref) == open })
		}
		a.Details = h.details(r, v, &g, open, ln)
	}
}

// claimNames are the words of a claim beside its name.
var claimNames = map[string]string{
	"provider":             "Accepted",
	"accepted, not active": "Accepted, not active",
	"removal blocked":      "Removal blocked",
	"claim waiting":        "Waiting",
	"claim refused":        "Refused",
	"claim locked":         lockedWord,
}

// claimNamed is the standing of a claim where its name stands beside it.
func claimNamed(c v1.ProviderClaim) standing {
	s := claimState(c)
	s.Word = firstOf(claimNames[s.Word], notKnown)
	return s
}

// --- Links ---

// appLinks makes the links of one tab of an app. Each keeps what is open.
type appLinks struct {
	base string
	tab  string
	// query names all that is open in g (see settled).
	query url.Values
	g     *v1.Graph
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
	for _, k := range []string{"reason", "node", "view", "focus", "expand", "close", "showScaledDown"} {
		if vs := l.query[k]; len(vs) > 0 {
			q[k] = append([]string(nil), vs...)
		}
	}
	if l.tab == tabGraph {
		q.Set("tab", tabGraph)
	}
	change(q)
	if q.Get("tab") == tabGraph {
		q.Del("reason") // a filter of the tree
	}
	if len(q) == 0 {
		return l.base
	}
	return l.base + "?" + q.Encode()
}

// node opens the details of a node. What it is folded into opens too.
func (l appLinks) node(id string) string {
	return l.with(func(q url.Values) {
		q.Set("node", id)
		q.Del("view")
		q.Del("focus")
	})
}

// inGraph is the graph with the spotlight on a node, whose details stay open.
func (l appLinks) inGraph(id string) string {
	return l.with(func(q url.Values) {
		q.Set("tab", tabGraph)
		q.Set("focus", id)
		q.Set("node", id)
		q.Del("view")
	})
}

// unlit is the page without the spotlight. Details that are open stay open.
func (l appLinks) unlit() string {
	return l.with(func(q url.Values) { q.Del("focus") })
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
	return l.with(closeDetails)
}

// closeDetails ends the spotlight too, which is about the same node.
func closeDetails(q url.Values) {
	q.Del("node")
	q.Del("view")
	q.Del("focus")
}

// toggle folds id, which is a component, a family or the Pods of an object,
// when it is open, and opens it else. Details of something in it close.
func (l appLinks) toggle(id string, open bool) string {
	return l.with(func(q url.Values) {
		drop(q, "expand", id)
		drop(q, "close", id)
		if !open {
			q.Add("expand", id)
			return
		}
		q.Add("close", id)
		if holds(l.g, id, firstOf(q.Get("node"), q.Get("focus"))) {
			closeDetails(q)
		}
	})
}

// all opens everything (expand) or folds it (close).
func (l appLinks) all(how string) string {
	return l.with(func(q url.Values) {
		q.Del("expand")
		q.Del("close")
		q.Set(how, allIDs)
		n := findNode(l.g, firstOf(q.Get("node"), q.Get("focus")))
		if how == "close" && n != nil && (n.MemberOf != "" || n.Kind == kindObject || n.Kind == kindRuntime || n.Kind == "group") {
			closeDetails(q)
		}
	})
}

// drop removes one value of a parameter.
func drop(q url.Values, name, value string) {
	q[name] = slices.DeleteFunc(q[name], func(v string) bool { return v == value })
	if len(q[name]) == 0 {
		q.Del(name)
	}
}

func (l appLinks) events() string { return l.base + "?tab=" + tabEvents }

func hasValue(q url.Values, name, value string) bool { return slices.Contains(q[name], value) }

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
	Key string
	// Uses are the contracts that the app uses.
	Uses []usedContract
	// Note says more about the text, and Message is the controller's, below it.
	Note, Message string
}

// usedContract is a contract that the app uses, with the apps that bring it
// where a provider does.
type usedContract struct {
	contract
	By []link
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
	name := appFact{Label: "Name", Text: v.Name, Mono: true}
	if root != "" {
		name = appFact{Label: "Name", Links: []link{{Text: v.Name, Href: ln.node(root)}}, Key: nodeKey(root)}
	}
	out := []appFact{name}
	var account, managed string
	var applied *time.Time
	var uses []string
	switch {
	case v.Instance != nil:
		in := v.Instance
		out = append(out, textFact("Module", in.Module.Path, notRecorded, true), textFact("Version", in.Module.Version, notRecorded, true))
		if e := in.EffectivePrune; e != nil {
			out = append(out, prunesFact("instance", v.Namespace, in.Prune, e))
		}
		account, applied, uses = in.ServiceAccountName, in.LastAppliedAt, in.RenderContracts
		managed = managedBy(in.Owner)
	case v.Package != nil:
		p := v.Package
		rev := ""
		if p.SourceArtifact != nil {
			rev = firstOf(p.SourceArtifact.Revision, p.SourceArtifact.Digest)
		}
		out = append(out,
			textFact("Source", sourceText(p), notRecorded, true),
			textFact("Path", p.Path, notRecorded, true),
			textFact("Interval", intervalText(p), notRecorded, false),
			prunesFact("package", v.Namespace, p.Prune, p.EffectivePrune),
			textFact("Revision", rev, notRecorded, true),
			dependsFact(v))
		account, applied = p.ServiceAccountName, p.LastAppliedAt
		managed = managedBy(ownerController)
	}
	as := textFact("Applied as", account, ownAccount, true)
	if v.Instance != nil && v.Instance.Owner == ownerCLI {
		as = appFact{Label: "Applied as", Text: "the person at the CLI", Muted: true}
	}
	last := appFact{Label: "Last applied", Time: applied}
	if applied == nil {
		last = appFact{Label: last.Label, Text: notRecorded, Muted: true}
	}
	used := appFact{Label: "Uses", Uses: usedContracts(uses, &v.plat)}
	if len(uses) == 0 {
		used = appFact{Label: used.Label, Text: notRecorded, Muted: true}
	}
	out = append(out,
		appFact{Label: "Namespace", Text: v.Namespace, Mono: true},
		appFact{Label: "Managed by", Text: managed, Mono: true},
		as,
		appFact{Label: "Objects", Text: itoa(v.inventoryCount())},
		last, used)
	if from := catalogsOf(uses, &v.plat); len(from) > 0 {
		out = append(out, appFact{Label: plural(len(from), "Catalog", "Catalogs"), Links: from})
	}
	return out
}

// usedContracts are the contracts with their documentation and with the
// providers that bring them, as far as the Platform may be read.
func usedContracts(uses []string, plat *platformRead) []usedContract {
	in := catalogsInUse(&plat.Doc)
	out := make([]usedContract, 0, len(uses))
	for _, c := range contractsOf(uses, in) {
		out = append(out, usedContract{contract: c, By: broughtBy(&plat.Doc, c.Full)})
	}
	return out
}

// broughtBy are the apps whose claim provides a contract now. A claim stands
// by its own name where the reader sees no app that holds it, because it
// provides the contract all the same.
func broughtBy(p *v1.Platform, full string) []link {
	var out []link
	for i := range p.Registrations {
		reg := &p.Registrations[i]
		if bringsNothing(claimOf(reg)) != "" || !slices.Contains(reg.Provides, full) {
			continue
		}
		for _, ref := range reg.HeldBy {
			out = append(out, link{Text: ref.Name, Href: holderOf(ref).Href})
		}
		if len(reg.HeldBy) == 0 {
			out = append(out, link{Text: reg.Name})
		}
	}
	return out
}

// catalogsOf links the catalogs in use that hold what the app uses.
func catalogsOf(uses []string, plat *platformRead) []link {
	in := catalogsInUse(&plat.Doc)
	var out []link
	for _, full := range uses {
		if u, ok := catalogs.Holder(full, in); ok {
			if l := (link{Text: u.Path, Href: catalogHref(u.Path)}); !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	return out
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

// prunesFact says whether the objects of an app are deleted with it: the value
// that counts, and what decided it. Without a decision of the controller it is
// spec.prune alone.
func prunesFact(kind, namespace string, spec *bool, decided *v1.EffectivePrune) appFact {
	if decided == nil {
		if spec == nil {
			return textFact("Prunes", "", notRecorded, false)
		}
		return textFact("Prunes", yesNo(*spec), "", false)
	}
	return appFact{Label: "Prunes", Text: yesNo(decided.Value), Note: decidedBy(kind, namespace, spec, decided), Message: decided.Message}
}

// decidedBy names what decided whether an app prunes, and adds what the app
// itself says where that is the other value, since that is what surprises.
//
// Of the sources the portal knows, only a no of the namespace overrules what
// an app says. Any other difference means that the app was changed and the
// controller has not looked yet, and the note says "now".
func decidedBy(kind, namespace string, spec *bool, decided *v1.EffectivePrune) string {
	note, says := "", ", this "+kind+" now says "
	switch decided.From {
	case v1.PruneFromSpec:
		note = "decided by this " + kind
		if spec == nil {
			note += ", which no longer sets it"
		}
		says = ", which now says "
	case v1.PruneFromNamespace:
		note = "decided by the namespace " + namespace
		if !decided.Value {
			says = ", this " + kind + " says "
		}
	case v1.PruneFromDefault:
		note = "the default of the controller"
	default:
		note = "decided by " + decided.From + " (not known)"
		says = ", this " + kind + " says "
	}
	if spec != nil && *spec != decided.Value {
		note += says + yesNo(*spec)
	}
	return note
}

func yesNo(b bool) string {
	if b {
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
	Number       int64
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
		rn := run{Circle: circleUnknown, Word: notKnown, Action: e.Action, Number: e.Sequence, At: e.FinishedAt, Message: e.Message}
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
