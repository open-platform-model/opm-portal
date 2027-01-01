package ui

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/catalogs"
)

// The page of one catalog: what it holds, who uses it, and what the cluster
// says about it (portal:D17:R3). The cluster records a catalog by path and
// version. What one of OPM's own catalogs holds is part of the portal; of any
// other only what its claims provide is known.

// The tabs of a catalog beside Events.
const (
	tabContents = "contents"
	tabUsers    = "users"
)

// Where a catalog comes from, beside sourceSubscription, as the filter csource
// names it.
const (
	sourceRegistration = "registration"
	sourceClaim        = "claim"
)

type catalogView struct {
	Path, Version string
	// Short is the title: the last part of the path without its version.
	Short    string
	Standing standing
	// Docs is the documentation of this version, its Text the version. Empty
	// for a catalog or a version that the portal does not know.
	Docs     link
	Tabs     []tabLink
	Troubles []trouble
	// Of the tabs only the one that is open is set.
	Contents *contentsView
	Users    *usersView
	Lines    *eventList
	// Follow are the topics of the tab, and HeadFollow those of the rest.
	Follow, HeadFollow string
}

// catalogRead is what the page of a catalog reads.
type catalogRead struct {
	p    *v1.Platform
	row  catalogRow
	in   []catalogs.Use
	uses usesRead
	// holds are the contents where the portal knows them, and regs the claims
	// for this catalog.
	holds catalogs.Catalog
	known bool
	regs  []*v1.Registration
	// all are the contracts that belong to it, as far as they are known.
	all []string
	// path is the address of the page, and q its parameters.
	path string
	q    url.Values
}

func (h *Handler) catalogPage(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	p, ok := h.platformOfCatalog(w, r)
	if !ok {
		return
	}
	rows, _ := catalogRows(p, nil)
	i := slices.IndexFunc(rows, func(c catalogRow) bool { return c.Path == path })
	if i < 0 {
		h.render(w, r, http.StatusNotFound, "message", page{Title: "Not found", Nav: "catalogs", Main: message{
			Heading: "No such catalog",
			Text:    "The Platform neither subscribes to a catalog of this path nor has one, and no claim that you may read names one.",
			Code:    v1.CodeNotFound,
		}})
		return
	}
	c := h.readCatalog(r, p, rows[i])
	v := catalogView{
		Path: path, Version: c.row.Version, Short: catalogShort(path), Standing: catalogStanding(&c.row, statusOf(p).Ready),
		Troubles: c.troubles(), HeadFollow: platformTopic, Follow: platformTopic,
	}
	if c.known {
		v.Docs = link{Text: c.holds.Minor, Href: c.holds.Docs}
	}
	tab := tabContents
	for _, t := range []struct{ Name, Label string }{{tabContents, "Contents"}, {tabUsers, "Used by"}, {tabEvents, "Events"}} {
		if c.q.Get("tab") == t.Name {
			tab = t.Name
		}
		v.Tabs = append(v.Tabs, tabLink{Name: t.Name, Label: t.Label, Href: c.tab(t.Name)})
	}
	for i := range v.Tabs {
		v.Tabs[i].Current = v.Tabs[i].Name == tab
	}
	switch tab {
	case tabUsers:
		what := "this catalog"
		if !c.known {
			what = "what it provides"
		}
		users := usersOf(&c.uses, c.all, c.in, what, c.path, c.q)
		v.Users = &users
		v.Follow = platformTopic + " " + users.Follow
	case tabEvents:
		v.Lines, v.Follow = h.catalogEvents(r, c)
	default:
		v.Contents = c.contents()
		v.Follow = strings.TrimSpace(platformTopic + " " + strings.Join(c.uses.topics, " "))
	}
	h.render(w, r, http.StatusOK, "catalog", page{Title: "Catalog " + path, Nav: "catalogs", Topics: strings.Fields(v.Follow), Main: &v,
		Canonical: catalogHref(path)})
}

// platformOfCatalog reads the Platform, or answers why there is no page
// without it. The answer is the same for every path, so it does not tell
// whether a catalog exists.
func (h *Handler) platformOfCatalog(w http.ResponseWriter, r *http.Request) (*v1.Platform, bool) {
	pr := h.readPlatform(r)
	switch {
	case unauthenticated(pr.Problem):
		h.signIn(w, r)
	case pr.Locked:
		h.render(w, r, http.StatusForbidden, "message", page{Title: "Catalog", Nav: "catalogs", Main: message{
			Heading: "Catalogs are locked", Text: "You may not read the Platform, which has the catalogs, so the portal shows none.", Code: v1.CodeForbidden,
		}})
	case pr.Problem != nil:
		h.render(w, r, problemStatus(pr.Problem), "message", page{Title: "Catalog", Nav: "catalogs", Main: message{
			Heading: "The catalog could not be read", Text: "The cluster did not answer when the Platform was read.", Code: pr.Problem.Code,
		}})
	default:
		return &pr.Doc, true
	}
	return nil, false
}

// catalogShort is the last part of a path without its version.
func catalogShort(path string) string {
	name, _, _ := strings.Cut(contractName(path), "@")
	return name
}

func (h *Handler) readCatalog(r *http.Request, p *v1.Platform, row catalogRow) *catalogRead {
	c := &catalogRead{p: p, row: row, in: catalogsInUse(p), uses: h.readUses(r, holderNamespaces(p)), path: "/catalog", q: r.URL.Query()}
	c.holds, c.known = catalogs.Contents(row.Path, row.Version)
	for i := range p.Registrations {
		if p.Registrations[i].Catalog == row.Path {
			c.regs = append(c.regs, &p.Registrations[i])
		}
	}
	switch {
	case c.known:
		for _, m := range c.holds.Members {
			c.all = append(c.all, m.Contract)
		}
		// Of two catalogs in use that hold a contract it belongs to one.
		c.all = slices.DeleteFunc(c.all, func(full string) bool {
			u, ok := catalogs.Holder(full, c.in)
			return ok && u.Path != row.Path
		})
	case catalogs.Overview(row.Path) != "":
		c.all = c.uses.usedOf(row.Path, c.in)
	default:
		c.all = c.provided()
	}
	return c
}

// provided are the contracts that the claims for the catalog provide now.
func (c *catalogRead) provided() []string {
	var out []string
	for _, reg := range c.regs {
		if bringsNothing(claimOf(reg)) != "" {
			continue
		}
		for _, full := range reg.Provides {
			out = appendUnique(out, full)
		}
	}
	return out
}

// tab is the address of a tab of this catalog.
func (c *catalogRead) tab(name string) string {
	href := catalogHref(c.row.Path)
	if name == tabContents {
		return href
	}
	return href + "&tab=" + name
}

// claimsLocked says that the claims for the catalog are not all known.
func (c *catalogRead) claimsLocked() bool { return c.p.RegistrationsAccess != v1.AccessOK }

// --- What is wrong ---

// troubles lists why the catalog is not there: each claim for it that was
// refused, and what the Platform says where it could not load it.
func (c *catalogRead) troubles() []trouble {
	var out []trouble
	for _, reg := range c.regs {
		if claimStanding(claimOf(reg)) != standingRefused {
			continue
		}
		t := trouble{By: "claim", Reason: reg.Reason, Message: reg.Message, Notes: []string{"OPM refused the claim " + reg.Name + "."}}
		t.explain(reg.Conditions)
		out = append(out, t)
	}
	ready := statusOf(c.p).Ready
	if !c.row.Resolved && c.row.Source == sourceSubscription && ready != nil && ready.Status == condFalse {
		t := trouble{By: "platform", Reason: ready.Reason, Message: ready.Message, Notes: []string{"The Platform could not load it."}, Since: ready.LastTransitionTime}
		t.explain([]v1.Condition{*ready})
		out = append(out, t)
	}
	for i := range out {
		t := &out[i]
		if t.Reason == "" {
			t.Said = "The controller gives no reason"
		}
		t.Events = c.tab(tabEvents)
		if t.Reason != "" {
			t.Events += "&" + url.Values{"reason": {t.Reason}}.Encode()
		}
	}
	return out
}

// explain puts the reason of t in the words of the portal, from the condition
// that has it.
func (t *trouble) explain(conds []v1.Condition) {
	for i := range conds {
		if c := &conds[i]; c.Reason == t.Reason && t.Reason != "" {
			t.Title, t.Next = c.Title, c.NextStep
			if t.Since == nil {
				t.Since = c.LastTransitionTime
			}
		}
	}
}

// --- The contents ---

// contentsView is the tab Contents with "About" beside it.
type contentsView struct {
	// Known: these are all of its contents. Else Own says whether it is a
	// catalog of OPM in a version that the portal does not know.
	Known, Own bool
	Overview   string
	Form       filterForm
	Groups     []memberGroup
	// Total counts what the catalog holds.
	Total int
	// Locked says that what the apps use cannot be told, Problem that the
	// cluster did not answer, and Missing either of them in words.
	Locked  bool
	Problem *v1.Problem
	Missing string
	About   catalogAbout
}

// Count says how many members the page shows.
func (v *contentsView) Count() string {
	n := 0
	for i := range v.Groups {
		n += len(v.Groups[i].Members)
	}
	if len(v.Form.Filters.Active) > 0 {
		return fmt.Sprintf("%d of %d parts", n, v.Total)
	}
	return countOf(n, "part", "parts")
}

// memberGroup is the members of one kind.
type memberGroup struct {
	// Kind is resource, trait or blueprint, empty for what is not grouped.
	Kind, Heading, Note string
	// Partial: there may be more members than the reader may know.
	Partial bool
	Members []memberLine
}

// memberLine is one member of a catalog.
type memberLine struct {
	contract
	// ByProvider: a provider has to bring it. By are the apps that do, and
	// None says that none does.
	ByProvider, None bool
	By               []link
	// Used is by how many apps it is used, and Href leads to them.
	Used, Href string
}

// memberKinds are the kinds in the order of the page.
var memberKinds = []struct{ Kind, One, Many string }{
	{catalogs.Resource, "Resource", "Resources"}, {catalogs.Trait, "Trait", "Traits"}, {catalogs.Blueprint, "Blueprint", "Blueprints"},
}

// contentsFilters are the filters of the contents. They belong to one catalog,
// so they are not remembered.
var contentsFilters = filterView{Key: "contents", Path: "/catalog", Params: []filterParam{
	{Name: "q", Label: "Search"},
	{Name: "kind", Label: "Kind", Any: "Any kind", Values: []string{catalogs.Resource, catalogs.Trait, catalogs.Blueprint},
		Text: map[string]string{catalogs.Resource: "Resource", catalogs.Trait: "Trait", catalogs.Blueprint: "Blueprint"}},
	{Name: "used", Label: "Used here", Any: "Either", Values: []string{yesWord, "no"}, Text: map[string]string{yesWord: "Yes", "no": "No"}},
}}

func (c *catalogRead) contents() *contentsView {
	v := &contentsView{Known: c.known, Overview: catalogs.Overview(c.row.Path), About: c.about()}
	v.Own, v.Missing = v.Overview != "", "you may not list every module instance"
	if c.uses.problem != nil {
		v.Missing = "the cluster did not answer when the module instances were read"
	}
	if !c.known {
		g := memberGroup{Heading: "What it provides"}
		if v.Own {
			g.Heading, g.Partial = "What the apps here use from it", !c.uses.whole
			v.Locked, v.Problem = !c.uses.whole, c.uses.problem
		}
		for _, full := range c.all {
			m := memberLine{contract: contractOf(full, c.in)}
			c.counted(&m)
			g.Members = append(g.Members, m)
		}
		v.Groups = []memberGroup{g}
		return v
	}
	v.Total = len(c.holds.Members)
	f := parseFilters(&contentsFilters, c.q)
	if !c.uses.whole {
		// Whether an app uses it is not known then, and not "no".
		f = withoutFilter(f, "used")
	}
	for _, k := range memberKinds {
		g := memberGroup{Kind: k.Kind, Heading: k.Many}
		if k.Kind == catalogs.Blueprint {
			g.Note = "The cluster records only the resources and traits in them."
		}
		for i := range c.holds.Members {
			m := &c.holds.Members[i]
			if line := c.memberOf(m); m.Kind == k.Kind && contentsFit(f, m, line.Used != "") {
				g.Members = append(g.Members, line)
			}
		}
		if len(g.Members) > 0 {
			v.Groups = append(v.Groups, g)
		}
	}
	v.Form = newChoiceForm(f, "Filter the contents", keepHidden(c.q, contentsFilters.paramNames()...), formInput{
		Omit: map[string]bool{"used": !c.uses.whole}, Placeholders: map[string]string{"q": "Name or what it does"}, Total: -1,
		ShownID: "contents-shown", ClearText: "Clear",
	})
	return v
}

// contentsFit holds a member against the filters.
func contentsFit(f filters, m *catalogs.Member, used bool) bool {
	if q := strings.ToLower(f.Values["q"]); q != "" && !strings.Contains(strings.ToLower(m.Name+"@"+m.Version+" "+m.Sentence), q) {
		return false
	}
	switch f.Values["used"] {
	case yesWord:
		if !used {
			return false
		}
	case "no":
		// Of a blueprint nobody knows it.
		if used || m.Kind == catalogs.Blueprint {
			return false
		}
	}
	return fits(f, "kind", m.Kind)
}

// memberOf is the line of a member, with who brings it and who uses it.
func (c *catalogRead) memberOf(m *catalogs.Member) memberLine {
	out := memberLine{contract: contract{Full: m.Contract, Short: contractName(m.Contract), Sentence: m.Sentence, Page: m.Page}, ByProvider: m.ByProvider}
	if m.ByProvider {
		out.By = broughtBy(c.p, m.Contract)
		out.None = len(out.By) == 0 && !c.claimsLocked()
	}
	if m.Kind != catalogs.Blueprint && slices.Contains(c.all, m.Contract) {
		c.counted(&out)
	}
	return out
}

// counted says by how many apps m is used, where that is known and not none.
func (c *catalogRead) counted(m *memberLine) {
	if n, ok := c.uses.count(m.Full); ok && n > 0 {
		m.Used = countOf(n, "app", "apps")
		m.Href = c.tab(tabUsers) + "&" + url.Values{usersFilter.Name: {m.Full}}.Encode()
	}
}

// --- About ---

// catalogAbout is what the cluster says about the catalog itself.
type catalogAbout struct {
	Version string
	From    comesFrom
	// Claims are the claims for it, and Locked says why they are not known.
	Claims []catalogClaim
	Locked bool
	// Holds is how much it holds, one line for each kind.
	Holds []string
	// Used is by how many apps it is used, empty where nobody knows.
	Used, UsedHref string
}

// catalogClaim is a claim for the catalog with the app that holds it.
type catalogClaim struct {
	Name     string
	Href     string
	Standing standing
	// Partial: an app that holds it may be missing.
	Partial bool
}

func (c *catalogRead) about() catalogAbout {
	a := catalogAbout{Version: c.row.Version, From: fromOf(&c.row), Locked: c.claimsLocked(), UsedHref: c.tab(tabUsers)}
	for _, reg := range c.regs {
		cl := catalogClaim{Name: reg.Name, Standing: claimNamed(claimOf(reg)), Partial: reg.HeldByPartial}
		if len(reg.HeldBy) > 0 {
			h := holderOf(reg.HeldBy[0])
			cl.Name, cl.Href = h.Text, h.Href
		}
		a.Claims = append(a.Claims, cl)
	}
	if c.known {
		for _, k := range memberKinds {
			n := 0
			for i := range c.holds.Members {
				if c.holds.Members[i].Kind == k.Kind {
					n++
				}
			}
			a.Holds = append(a.Holds, countOf(n, strings.ToLower(k.One), strings.ToLower(k.Many)))
		}
	}
	if n, ok := c.uses.count(c.all...); ok {
		a.Used = countOf(n, "app", "apps")
	}
	return a
}

// --- Events ---

// catalogEvents is the tab Events: the events of the Platform and of the
// claims for the catalog, the newest first.
func (h *Handler) catalogEvents(r *http.Request, c *catalogRead) (lines *eventList, follow string) {
	feed := h.events(r, "/platform/events", nil)
	items := feed.Items
	topics := []string{platformTopic, "events:platform"}
	out := &eventList{Problem: feed.Problem}
	var unread []string
	for _, reg := range c.regs {
		topics = append(topics, "events:registration:"+reg.Name)
		of := h.events(r, "/platform/registrations/"+url.PathEscape(reg.Name)+"/events", nil)
		if of.Problem != nil {
			unread = append(unread, reg.Name)
			continue
		}
		items = append(items, of.Items...)
	}
	if len(unread) > 0 {
		out.LeftOut = "The events of " + strings.Join(unread, ", ") + " are not readable for you and are left out."
	}
	slices.SortStableFunc(items, func(a, b v1.Event) int { return newestFirst(a.LastSeen, b.LastSeen) })
	var reasons []string
	counts := map[string]int{}
	for i := range items {
		counts[items[i].Reason]++
		reasons = appendUnique(reasons, items[i].Reason)
	}
	slices.Sort(reasons)
	view := filterView{Key: "catalog-events", Path: c.path, Params: []filterParam{
		{Name: "type", Label: "Type", Any: "Any type", Values: eventTypes},
		{Name: "reason", Label: "Reason", Any: "Any reason", Choices: true},
	}}
	out.filter(parseFilters(&view, c.q), items, keepHidden(c.q, view.paramNames()...), formInput{
		Choices: map[string][]string{"reason": reasons}, Counts: map[string]map[string]int{"reason": counts},
	})
	return out, strings.Join(topics, " ")
}
