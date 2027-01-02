package ui

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The page of an instance or a package: which tabs it has, where the tabs of
// before lead, and what every tab reads.

// The tabs of an app.
const (
	tabOverview   = "overview"
	tabGraph      = "graph"
	tabVersions   = "versions"
	tabEvents     = "events"
	tabLogs       = "logs"
	tabConditions = "conditions"
)

// The tabs of before, which old links still name.
const (
	tabResources = "resources"
	tabYAML      = "yaml"
)

// ownerTab is one tab of an app.
type ownerTab struct{ Name, Label string }

// ownerTabsFor is the tabs in order. Only an app that records earlier versions
// has the tab Versions, and only one that holds a claim the tab Provider.
func ownerTabsFor(versions, provider bool) []ownerTab {
	out := []ownerTab{{tabOverview, "Overview"}, {tabGraph, "Graph"}}
	if versions {
		out = append(out, ownerTab{tabVersions, "Versions"})
	}
	out = append(out, ownerTab{tabEvents, "Events"}, ownerTab{tabLogs, "Logs"}, ownerTab{tabConditions, "Conditions"})
	if provider {
		out = append(out, ownerTab{tabProvider, "Provider"})
	}
	return out
}

// selectionParams are the parameters that name the object that is open: node
// has its details, and focus is the spotlight of the graph. Every tab keeps
// both.
var selectionParams = []string{"node", "focus"}

// tabHref is the link to tab name on the page at base, keeping the
// selection of q (portal:D9).
func tabHref(base string, q url.Values, name string) string {
	out := url.Values{"tab": {name}}
	for _, k := range selectionParams {
		if v := q.Get(k); v != "" {
			out.Set(k, v)
		}
	}
	if name == tabOverview {
		out.Del("tab")
		// The Overview has no spotlight, so the object has its details there.
		if f := out.Get("focus"); f != "" && out.Get("node") == "" {
			out.Set("node", f)
		}
		out.Del("focus")
	}
	if name == tabOverview || name == tabGraph {
		for _, k := range []string{"expand", "close"} {
			if vs := q[k]; len(vs) > 0 {
				out[k] = vs
			}
		}
	}
	if len(out) == 0 {
		return base
	}
	return base + "?" + out.Encode()
}

// movedTab is where a tab of before leads now, or empty for any other address.
// The address alone says it, so nothing is read: the objects are in the tree of
// the Overview, and a YAML is a tab of the details of its object.
func movedTab(k ownerKind, ns, name string, q url.Values) string {
	tab := q.Get("tab")
	if tab != tabResources && tab != tabYAML {
		return ""
	}
	out := url.Values{}
	for _, p := range append([]string{"reason"}, selectionParams...) {
		if v := q.Get(p); v != "" {
			out.Set(p, v)
		}
	}
	if tab == tabYAML {
		if ref := parseResource(q.Get("object")); ref.Name != "" {
			out.Set("node", k.nodeOf(ns, name, ref))
		}
		if out.Get("node") == "" {
			out.Set("node", firstOf(out.Get("focus"), k.rootID(ns, name)))
		}
		out.Set("view", viewYAML)
	}
	if len(out) == 0 {
		return k.base(ns, name)
	}
	return k.base(ns, name) + "?" + out.Encode()
}

// nodeOf is the id that the graph gives ref, an object of the app or the app
// itself.
func (k ownerKind) nodeOf(ns, name string, ref v1.ObjectRef) string {
	if ref.Kind == k.objectKind() && ref.Namespace == ns && ref.Name == name {
		return k.rootID(ns, name)
	}
	return objectNodeID(ref)
}

// rootID is the id that the graph gives the app itself.
func (k ownerKind) rootID(ns, name string) string {
	if k == packageKind {
		return "mp:" + ns + "/" + name
	}
	return "mi:" + ns + "/" + name
}

// Event types the Events tab filters by.
const (
	eventNormal  = "Normal"
	eventWarning = "Warning"
)

// tabLink is one tab. Count is shown after the label when set; nil means
// the page holds no count it may show (portal:D19:R3, portal:D7).
type tabLink struct {
	Name    string // the tab= value, for the count's id
	Label   string
	Href    string
	Current bool
	Count   *int
	// Follow is the topics the tab's count follows, so a live refresh swaps
	// it. A tab that can carry a count has it whether or not the page holds
	// one now: the count span is then empty, and a refresh can fill it or
	// empty it (portal:D19:R3). A tab that never carries a count has none.
	Follow string
}

// platformTopic is the live topic of the Platform and its registrations.
const platformTopic = "platform"

// topicInstances is the live topic of the list of instances; with ":" and a
// namespace, of the ones in it.
const topicInstances = "instances"

// topicPackages is the same for the packages.
const topicPackages = "packages"

// setCount sets the count of the tab called name. The strip keeps its links;
// only the count is a followed region. A tab with no count set keeps an empty
// span, so a refresh that finds the source unreadable removes the old number.
func setCount(tabs []tabLink, name string, n int) {
	for i := range tabs {
		if tabs[i].Name == name {
			tabs[i].Count = &n
		}
	}
}

// ownerView is an instance or package page.
type ownerView struct {
	Kind      ownerKind
	Namespace string
	Name      string
	Base      string // the page's path
	Problem   *v1.Problem
	Topic     string

	Instance *v1.Instance
	Package  *v1.Package

	Reconcile  v1.Reconcile
	Health     v1.Health
	Conditions []v1.Condition
	History    []v1.HistoryEntry
	ProviderOf []v1.ProviderClaim
	Components []v1.Component
	// Suspended: the app itself asks for it.
	Suspended bool

	Tab  string
	Tabs []tabLink

	// plat is the Platform, read where the tab shows something of it.
	plat         platformRead
	GraphProblem *v1.Problem
	// Events is the feed of the app and of all that it is made of.
	Events eventsView

	firstContainer func(string) string
}

// objectNodeID is the graph's id of an inventory object's or child's node,
// as internal/graph writes it: obj:<group>/<Kind>/<namespace>/<name>, each
// part path-escaped with ":" and "@" escaped too, an empty part written
// as "_" and a literal "_" as "%5F". TestFoldedObjectsFocusTheirOwnNode
// holds the two to the same ids.
func objectNodeID(r v1.ObjectRef) string {
	return "obj:" + idPart(r.Group) + "/" + idPart(r.Kind) + "/" + idPart(r.Namespace) + "/" + idPart(r.Name)
}

// componentNodeID is the graph's id of a component of the app with the id root.
func componentNodeID(root, name string) string {
	return "comp:" + strings.Replace(root, ":", "/", 1) + "/" + idPart(name)
}

func idPart(s string) string {
	switch s {
	case "":
		return "_"
	case "_":
		return "%5F"
	}
	return strings.NewReplacer(":", "%3A", "@", "%40").Replace(url.PathEscape(s))
}

// --- The page ---

// loadOwner reads the owner document of the page at ns/name and the lists
// the page derives from it. A document that failed is in Problem.
func (h *Handler) loadOwner(r *http.Request, k ownerKind, ns, name string) ownerView {
	v := ownerView{Kind: k, Namespace: ns, Name: name, Base: k.base(ns, name), Tab: tabOverview, Topic: k.Topic + ":" + ns + "/" + name}
	if k == instanceKind {
		var doc v1.Instance
		if v.Problem = h.fetch(r, v.Base, nil, &doc); v.Problem == nil {
			v.Instance, v.Suspended = &doc, doc.Suspended
			v.Reconcile, v.Health, v.Conditions, v.History = doc.Reconcile, doc.Health, doc.Conditions, doc.History
			v.ProviderOf, v.Components = doc.ProviderOf, doc.Components
		}
	} else {
		var doc v1.Package
		if v.Problem = h.fetch(r, v.Base, nil, &doc); v.Problem == nil {
			v.Package, v.Suspended = &doc, doc.Suspended
			v.Reconcile, v.Health, v.Conditions, v.History = doc.Reconcile, doc.Health, doc.Conditions, doc.History
			v.ProviderOf, v.Components = doc.ProviderOf, doc.Components
		}
	}
	if v.Problem == nil {
		v.firstContainer = containersOf(v.Components)
	}
	return v
}

func (h *Handler) ownerPage(k ownerKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ns, name := r.PathValue("namespace"), r.PathValue("name")
		q := r.URL.Query()
		if to := movedTab(k, ns, name, q); to != "" {
			http.Redirect(w, r, to, http.StatusPermanentRedirect) //nolint:gosec // it begins with the path of this app
			return
		}
		v := h.loadOwner(r, k, ns, name)
		if unauthenticated(v.Problem) {
			h.signIn(w, r)
			return
		}
		versions := v.versions()
		tabs := ownerTabsFor(versions > 0, len(v.ProviderOf) > 0)
		for _, t := range tabs {
			if q.Get("tab") == t.Name {
				v.Tab = t.Name
			}
		}
		for _, t := range tabs {
			tab := tabLink{Name: t.Name, Label: t.Label, Href: tabHref(v.Base, q, t.Name), Current: t.Name == v.Tab}
			switch t.Name {
			case tabEvents:
				tab.Follow = v.countFollow()
			case tabVersions:
				tab.Follow, tab.Count = v.Topic, &versions
			}
			v.Tabs = append(v.Tabs, tab)
		}
		a := h.appPage(r, &v)
		h.render(w, r, problemStatus(v.Problem), "app", page{
			Title: k.Title + " " + ns + "/" + name, Nav: "installed", Topics: a.topics(), Main: a,
		})
	}
}

// movedPart leads an old address of one part of a page to the details, which
// have that part now. view is the tab of the details, empty for the first.
func movedPart(k ownerKind, view string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ns, name := r.PathValue("namespace"), r.PathValue("name")
		q := r.URL.Query()
		node := q.Get("id")
		if ref := (v1.ObjectRef{Group: q.Get("group"), Kind: q.Get("kind"), Namespace: q.Get("namespace"), Name: q.Get("name")}); ref.Name != "" {
			node = k.nodeOf(ns, name, ref)
		}
		out := url.Values{"node": {firstOf(node, k.rootID(ns, name))}}
		if view != "" {
			out.Set("view", view)
		}
		http.Redirect(w, r, k.base(ns, name)+"?"+out.Encode(), http.StatusPermanentRedirect) //nolint:gosec // it begins with the path of this app
	}
}

// nothingApplied reports whether the owner has applied nothing: no
// inventory and no apply time. fetched is whether a package ever fetched
// its source; an instance has no source, so it counts as fetched.
func (v *ownerView) nothingApplied() (empty, fetched bool) {
	switch {
	case v.Instance != nil:
		return v.Instance.InventoryCount == 0 && v.Instance.LastAppliedAt == nil, true
	case v.Package != nil:
		return v.Package.InventoryCount == 0 && v.Package.LastAppliedAt == nil, v.Package.SourceArtifact != nil
	}
	return false, true
}

// versions is how many versions the app records, this one among them.
func (v *ownerView) versions() int {
	if v.Instance == nil {
		return 0
	}
	return len(v.Instance.Revisions)
}

// countFollow is the topics of the events of an app: its own, and the one that
// carries the events of every object below it.
func (v *ownerView) countFollow() string { return v.Topic + " activity:" + v.Topic }

// standings are the two states of the app.
func (v *ownerView) standings() []standing {
	return []standing{controllerStanding(v.Reconcile, v.Suspended), healthStanding(v.Health)}
}

// countEvents counts the Events tab: the folded lines of the feed it opens
// with, and no count when that feed is a problem or left objects out, because
// the caller could not read the whole list (portal:D19:R3).
func (v *ownerView) countEvents() {
	if v.Events.Problem == nil && !v.Events.Partial {
		setCount(v.Tabs, tabEvents, len(v.Events.Items))
	}
}

// The Kubernetes kinds of the two owners.
const (
	kindModuleInstance = "ModuleInstance"
	kindModulePackage  = "ModulePackage"
)

// objectKind is the owner's Kubernetes kind.
func (k ownerKind) objectKind() string {
	if k == packageKind {
		return kindModulePackage
	}
	return kindModuleInstance
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
