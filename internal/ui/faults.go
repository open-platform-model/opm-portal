package ui

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// What is wrong in the whole cluster: one list for Home, whose length stands
// beside Home on every page.

// homeReads is the two lists, the Platform and the Cluster document, read once
// for a page.
type homeReads struct {
	installedReads
	header header
	plat   platformRead
	// apps are what the reader may read, in the order of Installed.
	apps []installedRow
}

// readForHome reads them. Where a kind is forbidden for every namespace, it is
// read in the namespace ns when that is not empty.
func (h *Handler) readForHome(r *http.Request, ns string) *homeReads {
	o := &homeReads{}
	atOnce(
		func() { o.installedReads = h.readInstalled(r, ns) },
		func() { o.plat = h.readPlatform(r) },
		func() { o.header = h.header(r) },
	)
	o.apps = o.rows("")
	return o
}

// signedOut says that the reader has no session.
func (o *homeReads) signedOut() bool {
	return unauthenticated(o.instProb) || unauthenticated(o.pkgProb) || unauthenticated(o.plat.Problem)
}

// instancesRead and packagesRead say that a list was read whole.
func (o *homeReads) instancesRead() bool {
	return o.instProb == nil && o.instances.Access == v1.AccessOK
}
func (o *homeReads) packagesRead() bool { return o.pkgProb == nil && o.packages.Access == v1.AccessOK }

// known says that at least one list was read. Without one nobody can tell
// whether something is wrong.
func (o *homeReads) known() bool { return o.instancesRead() || o.packagesRead() }

// topics are the stream topics of what was read. What the reader may not read
// has none, because the stream refuses it.
func (o *homeReads) topics() []string {
	out := o.listTopics()
	if !o.plat.Locked {
		out = append(out, platformTopic)
	}
	return out
}

// faultRow is one thing that is wrong, as a row of Home.
type faultRow struct {
	// Key names the row for the page script, which keeps the order.
	Key string
	// Title is the sentence, and Raw says that it is a word of the cluster.
	Title string
	Raw   bool
	// Said is the message of the cluster, or why the row has no cause.
	Said string
	// Whose it is, and Since when.
	Whose string
	Since *time.Time
	// More counts the further troubles of the same app.
	More      int
	Standings []standing
	Href      string
	// What is opened, for a screen reader.
	What string

	app *installedRow
}

// tell puts a trouble into the row.
func (f *faultRow) tell(t *trouble) {
	f.Title, f.Raw, f.Since, f.Said = t.Heading(), t.Raw(), t.Since, t.Message
}

// maxCauses is how many apps Home reads for their cause.
const maxCauses = 50

// faults lists everything that is wrong, without the cause of an app: the
// Platform, the apps in the order of Installed, and the refused claims that
// stand in no row of an app.
func (o *homeReads) faults() []faultRow {
	var out []faultRow
	if r := o.plat.Doc.Reconcile; o.plat.Read && (r.State == stateFailed || r.State == stateStalled) {
		out = append(out, platformFault(&o.plat.Doc))
	}
	told := map[string]bool{}
	for i := range o.apps {
		a := &o.apps[i]
		if a.Group != groupWrong {
			continue
		}
		out = append(out, appFault(a))
		for _, c := range a.ProviderOf {
			told[c.Registration] = true
		}
	}
	if !o.plat.Read {
		return out
	}
	for i := range o.plat.Doc.Registrations {
		reg := &o.plat.Doc.Registrations[i]
		if claimStanding(claimOf(reg)) == standingRefused && !told[reg.Name] {
			out = append(out, claimFault(reg))
		}
	}
	return out
}

// platformFault tells why the Platform could not be built.
func platformFault(p *v1.Platform) faultRow {
	t := trouble{By: "platform", Reason: p.Reconcile.Reason, Message: p.Reconcile.Message, Since: p.Reconcile.Since}
	t.explain(p.Conditions)
	if t.Reason == "" {
		t.Said = "The Platform could not be applied"
	}
	f := faultRow{
		Key: "platform", Whose: "the Platform", Standings: []standing{platformStanding(p.Reconcile)},
		Href: "/?open=conditions#platform-conditions", What: "the conditions of the Platform",
	}
	f.tell(&t)
	return f
}

// claimFault tells of a refused claim that stands in no row of an app.
func claimFault(reg *v1.Registration) faultRow {
	t := trouble{By: "claim", Title: claimRefused, Reason: reg.Reason, Message: reg.Message}
	whose := reg.Name + ", no app holds it"
	switch {
	case len(reg.HeldBy) > 0:
		whose = reg.Name + ", held by " + reg.HeldBy[0].Namespace + "/" + reg.HeldBy[0].Name
	case reg.HeldByPartial:
		whose = reg.Name + ", no app that you may read holds it"
	}
	for i := range reg.Conditions {
		if c := &reg.Conditions[i]; c.Reason == reg.Reason && reg.Reason != "" {
			t.Since = c.LastTransitionTime
		}
	}
	f := faultRow{
		Key: "claim/" + reg.Name, Whose: whose, Standings: []standing{claimNamed(claimOf(reg))}, Href: catalogHref(reg.Catalog), What: "the catalog " + reg.Catalog,
	}
	f.tell(&t)
	return f
}

// appFault is the row of an app as far as the list tells it.
func appFault(a *installedRow) faultRow {
	f := faultRow{Key: a.Key(), Whose: a.Name + " in " + a.Namespace, Href: a.Href, What: a.Name, Standings: a.Standings(), app: a}
	for _, c := range a.ProviderOf {
		f.Standings = append(f.Standings, claimNamed(c))
	}
	r := a.Reconcile
	switch {
	case r.State == stateFailed || r.State == stateStalled:
		f.Title, f.Raw, f.Since = firstOf(r.Reason, controllerCouldNot), r.Reason != "", r.Since
	case givenUp(r):
		c := driftOf(r)
		f.Title, f.Raw, f.Since = firstOf(c.Title, c.Reason), c.Title == "", c.LastTransitionTime
	case badHealth(a.Health.State):
		f.Title = "Health is " + a.Health.State
	default:
		f.Title = claimRefused
	}
	f.Said = "The cause stands on the page of the app."
	return f
}

// findCauses reads the apps of rows and puts the first trouble of the page of
// each into its row: the same function, so Home and that page say the same.
func (h *Handler) findCauses(r *http.Request, rows []faultRow, plat platformRead) {
	var reads []func()
	for i := range rows {
		if f := &rows[i]; f.app != nil && len(reads) < maxCauses {
			reads = append(reads, func() { h.findCause(r, f, plat) })
		}
	}
	atOnce(reads...)
}

func (h *Handler) findCause(r *http.Request, f *faultRow, plat platformRead) {
	k := instanceKind
	if f.app.Kind == packageKind.Topic {
		k = packageKind
	}
	v := h.loadOwner(r, k, f.app.Namespace, f.app.Name)
	if v.Problem != nil {
		f.Said = "It could not be read, so its cause is not known."
		return
	}
	v.plat = plat
	all := troubles(&v, &v1.Graph{}, appLinks{base: v.Base})
	if len(all) == 0 {
		// It is well by now: the document is newer than the list.
		return
	}
	f.tell(&all[0])
	f.More = len(all) - 1
}

// faultsView is the first part of Home.
type faultsView struct {
	Rows []faultRow
	// Known: at least one list was read.
	Known bool
	// Title is the heading, and Beside what stands beside it.
	Title, Beside string
	Unread        unreadLists
	// PlatformLocked and ClaimsLocked: a fault of them would not show here.
	// NoPlatform: neither would a refused claim that no app holds, because the
	// claims are read with the Platform.
	PlatformLocked, ClaimsLocked, NoPlatform bool
	PlatformProblem                          *v1.Problem
	// Partial is how many apps are in another group although a part of them,
	// such as their Pods, could not be read.
	Partial int
	Follow  string
}

// unreadLists is why a list is missing.
type unreadLists struct {
	InstancesLocked, PackagesLocked   bool
	InstancesProblem, PackagesProblem *v1.Problem
	// Given names the namespaces that the portal keeps to, and InstancesNot and
	// PackagesNot those of them in which the reader may not list the kind.
	Given                     string
	InstancesNot, PackagesNot string
}

// Any says that a list is missing.
func (u unreadLists) Any() bool {
	return u.InstancesLocked || u.PackagesLocked || u.InstancesProblem != nil || u.PackagesProblem != nil || u.InstancesNot+u.PackagesNot != ""
}

// BothLocked says that the reader may list neither kind in all namespaces. It
// can still be allowed to in one, unless the portal keeps to some that it was
// given.
func (u unreadLists) BothLocked() bool { return u.InstancesLocked && u.PackagesLocked && u.Given == "" }

func (o *homeReads) unread() unreadLists {
	u := unreadLists{Given: inWords(o.given), InstancesNot: inWords(o.instNot), PackagesNot: inWords(o.pkgsNot)}
	u.InstancesLocked, u.InstancesProblem = lockedList(o.instProb, o.instances.Access)
	u.PackagesLocked, u.PackagesProblem = lockedList(o.pkgProb, o.packages.Access)
	return u
}

// lockedList tells a list that the reader may not read from one that failed.
func lockedList(p *v1.Problem, access string) (bool, *v1.Problem) {
	if p != nil && p.Code != v1.CodeForbidden {
		return false, p
	}
	return p != nil || access != v1.AccessOK, nil
}

// inWords joins names to a list, such as "a, b and c".
func inWords(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// noPlatform says that the cluster has no Platform, which is no fault.
func noPlatform(p *v1.Problem) bool { return p != nil && p.Code == v1.CodeNotFound }

// faultsOf makes the heading and the rows.
func (o *homeReads) faultsOf(rows []faultRow) faultsView {
	v := faultsView{
		Rows: rows, Known: o.known(), Unread: o.unread(), Follow: strings.Join(o.topics(), " "),
		PlatformLocked: o.plat.Locked, ClaimsLocked: o.plat.Read && o.plat.Doc.RegistrationsAccess != v1.AccessOK,
	}
	if v.NoPlatform = noPlatform(o.plat.Problem); !v.NoPlatform {
		v.PlatformProblem = o.plat.Problem
	}
	for i := range o.apps {
		if a := &o.apps[i]; a.Health.Partial && a.Group != groupWrong {
			v.Partial++
		}
	}
	part := v.part()
	switch {
	case !v.Known:
		v.Title = "What is wrong is not known"
		return v
	case len(rows) > 0:
		v.Title = fmt.Sprintf("%d %s wrong", len(rows), plural(len(rows), "thing is", "things are"))
		v.Beside = part
	default:
		v.Title = strings.TrimSpace("Nothing is wrong " + part)
	}
	for _, g := range []struct {
		group     group
		one, many string
	}{{groupWorking, "is on its way", "are on their way"}, {groupUnknown, "is not known", "are not known"}} {
		if n := o.inGroup(g.group); n > 0 {
			v.Beside = strings.TrimPrefix(v.Beside+", ", ", ") + fmt.Sprintf("%d %s %s", n, plural(n, "app", "apps"), plural(n, g.one, g.many))
		}
	}
	return v
}

// part is what the heading holds for when not everything was read, or empty.
func (v *faultsView) part() string {
	switch {
	case v.Unread.InstancesProblem != nil || v.Unread.PackagesProblem != nil || v.PlatformProblem != nil:
		return "in what could be read"
	case v.Unread.Any() || v.PlatformLocked || v.ClaimsLocked:
		return "in what you may read"
	case v.Partial > 0:
		return "in what could be read"
	case v.Unread.Given != "":
		return "in the namespaces that the portal reads"
	}
	return ""
}

// inGroup counts the apps of a group.
func (o *homeReads) inGroup(g group) int {
	return len(slices.DeleteFunc(slices.Clone(o.apps), func(a installedRow) bool { return a.Group != g }))
}
