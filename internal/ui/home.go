package ui

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// Home: what is wrong, how many apps are in each group, the Platform, and what
// the controller recorded last. It names causes and never judges on its own:
// the groups are those of Installed, and a cause is the one of the page of the
// app.

// homeView is Home.
type homeView struct {
	// Cluster is the name of the cluster.
	Cluster  string
	Wrong    faultsView
	Groups   groupsView
	Platform platformPart
	Lately   latelyView
	// ConditionsOpen and EventsOpen: the address asks for them.
	ConditionsOpen bool
	Conditions     *conditionTable
	EventsOpen     bool
	Lines          *eventList
	EventsFollow   string
}

// homePage shows Home, or leads to the page that took the place of a tab that
// stood here before.
func (h *Handler) homePage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if to := movedPlatformTab(q); to != "" {
		http.Redirect(w, r, to, http.StatusPermanentRedirect)
		return
	}
	o := h.readForHome(r, "")
	if o.signedOut() {
		h.signIn(w, r)
		return
	}
	rows := o.faults()
	h.findCauses(r, rows, o.plat)
	v := &homeView{
		Cluster: o.header.ClusterWord(), Wrong: o.faultsOf(rows), Groups: o.groupsOf(), Platform: o.platformPart(o.header.Version), Lately: o.lately(),
		ConditionsOpen: q.Get("open") == "conditions", EventsOpen: q.Get("eresource") != "",
	}
	topics := o.topics()
	if o.plat.Read {
		v.Conditions = &conditionTable{Of: conditionsOfPlatform, Rows: conditionRows(o.plat.Doc.Conditions)}
	}
	switch {
	case v.Platform.None:
	case v.Platform.Problem != nil:
		// The cluster did not answer for the Platform, so its events are not
		// asked for: that would be one more wait for the same answer.
		v.Lines, v.EventsFollow = &eventList{Problem: v.Platform.Problem}, platformTopic
	default:
		var follow []string
		v.Lines, follow = h.platformEvents(r, &o.plat.Doc, q)
		v.EventsFollow = strings.Join(follow, " ")
		topics = append(topics, follow...)
	}
	status := http.StatusOK
	for _, p := range []*v1.Problem{o.instProb, o.pkgProb, v.Platform.Problem} {
		status = max(status, problemStatus(p))
	}
	h.render(w, r, status, "home", page{Title: "Home", Nav: navHome, Topics: topics, Main: v, read: o})
}

// movedPlatformTab is where a tab of the page that stood here before leads now,
// or empty. The address alone says it, so nothing is read.
func movedPlatformTab(q url.Values) string {
	tab := q.Get("tab")
	for _, t := range []struct {
		tab string
		to  *filterView
	}{{"providers", &providersFilters}, {"catalogs", &catalogsFilters}} {
		out := url.Values{}
		for _, name := range t.to.paramNames() {
			if v := q.Get(name); v != "" {
				out.Set(name, v)
			}
		}
		switch {
		case tab != t.tab && (tab != "" || len(out) == 0):
			continue
		case len(out) == 0:
			return t.to.Path
		}
		return t.to.Path + "?" + out.Encode()
	}
	return ""
}

// --- The groups ---

// tally is one group with its number.
type tally struct {
	Group group
	// Circle is empty for the group that has a pencil.
	Circle string
	Word   string
	// Note says what the number leaves open.
	Note string
	N    int
	Href string
}

// groupsView is how many apps are in each group.
type groupsView struct {
	Tallies []tally
	Total   int
	// Known: at least one list was read, and Unread is what is missing in the
	// numbers.
	Known  bool
	Unread unreadLists
	Follow string
}

// groupCircles are the circles of the groups. "Changed by hand" is no state, so
// it has a pencil instead.
var groupCircles = map[group]string{
	groupWrong: circleError, groupUnknown: circleUnknown, groupWorking: circleWork, groupSuspended: circleStopped, groupFine: circleDone,
}

func (o *homeReads) groupsOf() groupsView {
	v := groupsView{Total: len(o.apps), Known: o.known(), Unread: o.unread(), Follow: strings.Join(o.topics(), " ")}
	for _, g := range groupWords {
		n := o.inGroup(g.Group)
		if g.Group == groupUnknown && n == 0 {
			continue
		}
		v.Tallies = append(v.Tallies, tally{
			Group: g.Group, Circle: groupCircles[g.Group], Word: g.Word, Note: o.without(g.Group), N: n,
			Href: installedFilters.Path + "?" + url.Values{"state": {string(g.Group)}}.Encode(),
		})
	}
	return v
}

// without says what is not known of the apps that are well: how many were judged
// without their Pods, and how many the controller could not compare with what it
// applied. Nobody would be well for a reader without the right to Pods if they
// counted as not known, so the number says it instead.
func (o *homeReads) without(g group) string {
	if g != groupFine {
		return ""
	}
	pods, compared := 0, 0
	for i := range o.apps {
		a := &o.apps[i]
		if a.Group != g {
			continue
		}
		if a.Health.Partial {
			pods++
		}
		if notCompared(a.Reconcile) {
			compared++
		}
	}
	var out []string
	if pods > 0 {
		out = append(out, fmt.Sprintf("%d of them without %s Pods, which could not be read", pods, plural(pods, "its", "their")))
	}
	if compared > 0 {
		out = append(out, fmt.Sprintf("%d of them not compared, so a change by hand would not show", compared))
	}
	return strings.Join(out, "; ")
}

// --- The Platform ---

// platformPart is what Home tells of the Platform.
type platformPart struct {
	// Locked: the reader may not read it. None: the cluster has none.
	Locked, None bool
	Problem      *v1.Problem
	State        standing
	Type         string
	Controller   string
	Kubernetes   string
	Catalogs     string
	// Providers says how the claims stand, empty when ClaimsLocked.
	Providers    string
	ClaimsLocked bool
}

func (o *homeReads) platformPart(kubernetes string) platformPart {
	p := &o.plat.Doc
	v := platformPart{Locked: o.plat.Locked, None: noPlatform(o.plat.Problem), Kubernetes: kubernetes}
	if !v.None {
		v.Problem = o.plat.Problem
	}
	if !o.plat.Read {
		return v
	}
	v.State, v.Type, v.Controller = platformStanding(p.Reconcile), p.Type, p.ControllerVersion
	v.Catalogs = fmt.Sprintf("%d in use", len(catalogsInUse(p)))
	v.ClaimsLocked = p.RegistrationsAccess != v1.AccessOK
	if !v.ClaimsLocked {
		v.Providers = claimsInWords(p.Registrations)
	}
	return v
}

// claimsInWords counts the claims by their standing, such as "1 accepted, 1
// refused".
func claimsInWords(regs []v1.Registration) string {
	n := map[string]int{}
	for i := range regs {
		n[claimStanding(claimOf(&regs[i]))]++
	}
	n[standingProviding] += n[standingInactive]
	var out []string
	for _, s := range []struct{ standing, word string }{
		{standingProviding, "accepted"}, {standingRefused, "refused"}, {standingPending, "waiting"},
		{standingBlocked, "blocked"}, {standingUnknown, "not known"},
	} {
		if n[s.standing] > 0 {
			out = append(out, fmt.Sprintf("%d %s", n[s.standing], s.word))
		}
	}
	return firstOf(strings.Join(out, ", "), "none")
}

// conditionsOfPlatform names the table of the Platform.
const conditionsOfPlatform = "platform"

// --- Lately ---

// maxLately is how many apps "Lately" lists.
const maxLately = 8

// latelyLine is one record of the controller: what it did with an app and when.
type latelyLine struct {
	Key, Name, Namespace, Href string
	// Kind is the kind in words.
	Kind   string
	Circle string
	Word   string
	At     time.Time
}

type latelyView struct {
	Lines []latelyLine
	// Known: at least one list was read.
	Known  bool
	Follow string
}

// latest is the newest record of an app: its state since it holds, or the last
// time it was applied. Health is no record, because nobody writes down when it
// changed.
func latest(a *installedRow) (latelyLine, bool) {
	l := latelyLine{Key: a.Key(), Name: a.Name, Namespace: a.Namespace, Href: a.Href, Kind: a.KindWord()}
	since, applied := a.Reconcile.Since, a.LastApplied
	switch {
	case since != nil && (applied == nil || !since.Before(*applied)):
		r := a.Reconcile
		if givenUp(r) {
			// The time is the one of the state, and not of the failed undo.
			r.Notes = nil
		}
		s := controllerStanding(r, a.Suspended)
		l.Circle, l.Word, l.At = s.Circle, s.Word, *since
	case applied != nil:
		l.Circle, l.Word, l.At = circleDone, "Applied", *applied
	default:
		return l, false
	}
	return l, true
}

func (o *homeReads) lately() latelyView {
	v := latelyView{Known: o.known(), Follow: strings.Join(o.topics(), " ")}
	for i := range o.apps {
		if l, ok := latest(&o.apps[i]); ok {
			v.Lines = append(v.Lines, l)
		}
	}
	slices.SortFunc(v.Lines, func(a, b latelyLine) int { return cmp.Or(b.At.Compare(a.At), strings.Compare(a.Key, b.Key)) })
	v.Lines = v.Lines[:min(maxLately, len(v.Lines))]
	return v
}

// --- The events of the Platform ---

// kindPlatform is the Kubernetes kind of the Platform.
const kindPlatform = "Platform"

// eventPlatform is the value of the field Resource for the Platform itself; a
// claim is registrationEvents and its name.
const (
	eventPlatform      = "platform"
	registrationEvents = "registration:"
)

// eventResource is the value of the object that an event is about, empty for
// any other object.
func eventResource(ref v1.ObjectRef) string {
	switch ref.Kind {
	case kindPlatform:
		return eventPlatform
	case kindRegistration:
		return registrationEvents + ref.Name
	}
	return ""
}

// platformFeeds reads the events of the Platform, and after them those of each
// of the claims.
func (h *Handler) platformFeeds(r *http.Request, claims []string) []eventsView {
	out := make([]eventsView, 1+len(claims))
	reads := make([]func(), len(out))
	for i := range out {
		path := "/platform/events"
		if i > 0 {
			path = "/platform/registrations/" + url.PathEscape(claims[i-1]) + "/events"
		}
		reads[i] = func() { out[i] = h.events(r, path, nil) }
	}
	atOnce(reads...)
	return out
}

// platformEvents is the feed of the Platform and of each claim that may be
// read, and the topics that it follows.
func (h *Handler) platformEvents(r *http.Request, p *v1.Platform, q url.Values) (lines *eventList, follow []string) {
	out := &eventList{}
	follow = append(make([]string, 0, 1+len(p.Registrations)), "events:platform")
	resource := filterParam{Name: "eresource", Label: "Resource", Any: "All of them", Values: []string{eventPlatform},
		Text: map[string]string{eventPlatform: "The Platform"}}
	counts, groups := map[string]int{}, map[string]string{}
	var items []v1.Event
	var unread []string
	vals := append(make([]string, 0, 1+len(p.Registrations)), eventPlatform)
	names := append(make([]string, 0, 1+len(p.Registrations)), "the Platform")
	for i := range p.Registrations {
		name := p.Registrations[i].Name
		val := registrationEvents + name
		resource.Values = append(resource.Values, val)
		resource.Text[val], groups[val] = name, "Claims"
		follow = append(follow, "events:"+val)
		vals, names = append(vals, val), append(names, name)
	}
	for i, feed := range h.platformFeeds(r, names[1:]) {
		// Of a feed that could not be read no number stands in the field.
		if feed.Problem != nil {
			unread = append(unread, names[i])
			out.Problem = feed.Problem
			continue
		}
		counts[vals[i]] = len(feed.Items)
		items = append(items, feed.Items...)
	}
	if len(counts) > 0 {
		// What was read is told, and the rest is named.
		out.Problem = nil
	}
	if len(unread) > 0 {
		out.LeftOut = "The events of " + strings.Join(unread, ", ") + " could not be read and are left out."
	}
	slices.SortStableFunc(items, func(a, b v1.Event) int { return newestFirst(a.LastSeen, b.LastSeen) })
	view := filterView{Key: "platform-events", Path: "/", Params: []filterParam{resource}}
	out.filter(parseFilters(&view, q), items, keepHidden(q, resource.Name), formInput{
		Counts: map[string]map[string]int{resource.Name: counts}, Groups: map[string]map[string]string{resource.Name: groups},
	})
	for i := range out.Rows {
		e := &out.Rows[i]
		if val := eventResource(e.Regarding); val != "" {
			e.Href = linkWith("/", q, resource.Name, val)
		}
	}
	return out, follow
}
