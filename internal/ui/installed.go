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

// ownerController is the owner the pages name for every package, the read
// API's owner value for the controller (portal:D17:R2).
const ownerController = "controller"

// verdictAccepted is a registration's accepted verdict on the wire.
const verdictAccepted = "Accepted"

// kindProvider is the third choice of the filter Kind: an instance or a
// package that holds a registration.
const kindProvider = "provider"

// installedRow is one instance or package of the Installed list.
type installedRow struct {
	Kind      string // instance or package
	Href      string
	Namespace string
	Name      string
	// Module is the module path and version of an instance. Source is a
	// package's source as "<Kind> <namespace>/<name>", Path its path and
	// SourceArtifact the revision and digest the controller recorded.
	Module         v1.Module
	Source         string
	Path           string
	SourceArtifact *v1.SourceArtifact
	Reconcile      v1.Reconcile
	Health         v1.Health
	Objects        int64
	// LastApplied is when the controller last applied it; nil when nothing
	// recorded a time.
	LastApplied *time.Time
	// Suspended: the app itself asks for it.
	Suspended bool
	// Owner is controller or cli: an instance's is the read API's owner
	// value, and a package's is the controller.
	Owner      string
	ProviderOf []v1.ProviderClaim
	// RenderContracts are an instance's; a package records none.
	RenderContracts []string
	Group           group
}

// Key names the row for the page script, which keeps the order of the rows
// through a live refresh.
func (r *installedRow) Key() string { return r.Kind + "/" + r.Namespace + "/" + r.Name }

// KindWord is the kind in words.
func (r *installedRow) KindWord() string {
	if r.Kind == packageKind.Topic {
		return packageKind.Title
	}
	return instanceKind.Title
}

// Standings are the two states of the row, never made into one (portal:D3).
func (r *installedRow) Standings() []standing {
	return []standing{controllerStanding(r.Reconcile, r.Suspended), healthStanding(r.Health)}
}

// Changed says that somebody changed an object of the app by hand.
func (r *installedRow) Changed() bool { return changedByHand(r.Reconcile) }

// nothingYet says that nothing of the app was applied so far, because the
// controller still works on its first run or because the app is suspended.
func (r *installedRow) nothingYet() bool {
	waits := r.Reconcile.State == stateReconciling || r.Reconcile.State == stateSuspended
	return waits && r.Objects == 0 && r.LastApplied == nil
}

// Claims are the standings of the registrations the row holds.
func (r *installedRow) Claims() []standing {
	out := make([]standing, 0, len(r.ProviderOf))
	for _, c := range r.ProviderOf {
		out = append(out, claimState(c))
	}
	return out
}

// ModuleValue is what the module filter matches: an instance's module path
// or a package's source string.
func (r *installedRow) ModuleValue() string {
	if r.Kind == packageKind.Topic {
		return r.Source
	}
	return r.Module.Path
}

// ShowPath says whether the package's path is worth a word: not when it is
// empty or the source's root.
func (r *installedRow) ShowPath() bool { return r.Path != "" && r.Path != "." }

// Revision is the second line of a package's source cell: the digest as
// "sha256:" and its first eight hex characters, with the recorded revision
// in the title, or nothing recorded.
func (r *installedRow) Revision() revisionLine {
	a := r.SourceArtifact
	switch {
	case a != nil && a.Digest != "":
		return revisionLine{Text: digestShort(a.Digest), Title: a.Revision}
	case a != nil && a.Revision != "":
		return revisionLine{Text: a.Revision}
	}
	return revisionLine{Text: "no revision recorded"}
}

// revisionLine is the second line of a package's source cell.
type revisionLine struct{ Text, Title string }

// digestShort is a digest as "algorithm:" and its first eight characters.
func digestShort(d string) string {
	alg, hex, ok := strings.Cut(d, ":")
	if !ok {
		return d[:min(8, len(d))]
	}
	return alg + ":" + hex[:min(8, len(hex))]
}

// installedView is the Installed list: instances and packages in one
// table, each kind locked on its own (portal:D17:R1, portal:D7:R2).
type installedView struct {
	Filters filters
	// Query is the page's query, whose other parameters the form keeps.
	Query url.Values
	// InstancesProblem and PackagesProblem are a list that failed;
	// InstancesLocked and PackagesLocked a list the caller may not read.
	InstancesProblem *v1.Problem
	PackagesProblem  *v1.Problem
	InstancesLocked  bool
	PackagesLocked   bool
	Rows             []installedRow
	// Total is the number of rows before the filters, over the rows the
	// caller may read, or within Namespace when a kind was read there, and
	// Namespaces how many namespaces they are in.
	Total, Namespaces int
	// UsesSet: the uses filter leaves out what does not record it, and the
	// page says so.
	UsesSet bool
	// Scope says what the total counts when it is not every row: "in
	// default", "you may read".
	Scope string
	// Given names the namespaces that the portal keeps to, and InstancesNot and
	// PackagesNot those of them in which the caller may not list the kind.
	Given                     string
	InstancesNot, PackagesNot string
	// Follow are the stream topics of the list and of its count.
	Follow string
	// input is what the page supplies to its filter form: the choices and
	// the counts of the rows the caller may read.
	input formInput
}

// Unread says that neither list could be read, so there is nothing to count.
func (v *installedView) Unread() bool {
	return (v.InstancesLocked || v.InstancesProblem != nil) && (v.PackagesLocked || v.PackagesProblem != nil)
}

// Partly says that something of a list could not be read: then no app in sight
// does not mean that there is none.
func (v *installedView) Partly() bool {
	return v.InstancesLocked || v.PackagesLocked || v.InstancesProblem != nil || v.PackagesProblem != nil || v.InstancesNot+v.PackagesNot != ""
}

// Count says how many apps the page shows, for the head of the page.
func (v *installedView) Count() string {
	if v.Unread() || v.Total == 0 && v.Partly() {
		return ""
	}
	var s string
	switch {
	case len(v.Filters.Active) > 0:
		s = fmt.Sprintf("%d of %d", len(v.Rows), v.Total)
	case v.Total == 0:
		s = "none"
	default:
		s = fmt.Sprintf("%d in %d %s", v.Total, v.Namespaces, plural(v.Namespaces, "namespace", "namespaces"))
	}
	if v.Scope != "" {
		s += " " + v.Scope
	}
	return s
}

// Where says where there is nothing, when that is not the whole cluster.
func (v *installedView) Where() string {
	switch {
	case v.Given != "":
		return "in " + v.Given
	case strings.HasPrefix(v.Scope, "you"):
		return "that " + v.Scope
	}
	return v.Scope
}

// Namespace is the namespace the page is filtered by.
func (v *installedView) Namespace() string { return v.Filters.Values["namespace"] }

// Form is the filter form of the page.
func (v *installedView) Form() *filterForm {
	f := newChoiceForm(v.Filters, "Filter what is installed", v.hidden(), v.input)
	return &f
}

// hidden is what the form carries along unchanged: every parameter without a
// field, the filters of old links among them.
func (v *installedView) hidden() []hiddenField {
	var fields []string
	for _, p := range installedFilters.Params {
		if p.Place != placeChip || v.Filters.Values[p.Name] == "" {
			fields = append(fields, p.Name)
		}
	}
	return keepHidden(v.Query, fields...)
}

// listForbidden says the caller may not list a kind in the scope asked.
func listForbidden(p *v1.Problem, access string) bool {
	if p != nil {
		return p.Code == v1.CodeForbidden
	}
	return access == v1.AccessForbidden
}

// installedReads are the two lists as the page read them.
type installedReads struct {
	instances v1.InstanceList
	packages  v1.PackageList
	instProb  *v1.Problem
	pkgProb   *v1.Problem
	// only is the namespace that the rows are kept to when scoped.
	only string
	// wide: both lists were read for every namespace that the portal reads.
	// scoped: at least one kind was read in the filtered namespace instead.
	wide, scoped bool
	// given are the namespaces that the portal keeps to, when it was told to.
	// Of each kind it says in which of them the reader may not list it.
	given            []string
	instNot, pkgsNot []string
}

// readInstalled reads both lists for every namespace. Where a kind is
// forbidden for every namespace and the filter names one, that kind is read
// in the namespace, which is the read the page made before (installed-23).
func (h *Handler) readInstalled(r *http.Request, ns string) installedReads {
	if len(h.cfg.Namespaces) > 0 {
		return h.readGiven(r)
	}
	var rd installedReads
	atOnce(
		func() { rd.instProb = h.fetch(r, "/instances", nil, &rd.instances) },
		func() { rd.pkgProb = h.fetch(r, "/packages", nil, &rd.packages) },
	)
	rd.wide = rd.instProb == nil && rd.instances.Access == v1.AccessOK &&
		rd.pkgProb == nil && rd.packages.Access == v1.AccessOK
	if ns == "" || !dnsLabel(ns) {
		return rd
	}
	if listForbidden(rd.instProb, rd.instances.Access) {
		rd.instances, rd.only, rd.scoped = v1.InstanceList{}, ns, true
		rd.instProb = h.fetch(r, "/instances", nsQuery(ns), &rd.instances)
	}
	if listForbidden(rd.pkgProb, rd.packages.Access) {
		rd.packages, rd.only, rd.scoped = v1.PackageList{}, ns, true
		rd.pkgProb = h.fetch(r, "/packages", nsQuery(ns), &rd.packages)
	}
	return rd
}

// readGiven reads both lists in each of the namespaces that the portal keeps to.
// A reader with rights in only these may not list a kind for every namespace.
func (h *Handler) readGiven(r *http.Request) installedReads {
	given := h.cfg.Namespaces
	insts, pkgs := make([]v1.InstanceList, len(given)), make([]v1.PackageList, len(given))
	instProbs, pkgProbs := make([]*v1.Problem, len(given)), make([]*v1.Problem, len(given))
	reads := make([]func(), 0, 2*len(given))
	for i, ns := range given {
		reads = append(reads,
			func() { instProbs[i] = h.fetch(r, "/instances", nsQuery(ns), &insts[i]) },
			func() { pkgProbs[i] = h.fetch(r, "/packages", nsQuery(ns), &pkgs[i]) },
		)
	}
	atOnce(reads...)

	rd := installedReads{given: given}
	for i, ns := range given {
		switch locked, prob := lockedList(instProbs[i], insts[i].Access); {
		case prob != nil:
			rd.instProb = prob
		case locked:
			rd.instNot = append(rd.instNot, ns)
		default:
			rd.instances.Items = append(rd.instances.Items, insts[i].Items...)
		}
		switch locked, prob := lockedList(pkgProbs[i], pkgs[i].Access); {
		case prob != nil:
			rd.pkgProb = prob
		case locked:
			rd.pkgsNot = append(rd.pkgsNot, ns)
		default:
			rd.packages.Items = append(rd.packages.Items, pkgs[i].Items...)
		}
	}
	rd.instances.Access, rd.packages.Access = accessOf(given, rd.instNot), accessOf(given, rd.pkgsNot)
	// A list with a hole in it that nobody expects is no list.
	if rd.instProb != nil {
		rd.instances = v1.InstanceList{}
	}
	if rd.pkgProb != nil {
		rd.packages = v1.PackageList{}
	}
	rd.wide = rd.instProb == nil && rd.pkgProb == nil && len(rd.instNot)+len(rd.pkgsNot) == 0
	return rd
}

// accessOf is the access to a kind that may not be listed in the namespaces not.
func accessOf(given, not []string) string {
	if len(not) == len(given) {
		return v1.AccessForbidden
	}
	return v1.AccessOK
}

// listTopics are the stream topics of the two lists, of the one namespace when
// the rows are kept to it. A list that the reader may not read has none, because
// the stream refuses it.
func (rd *installedReads) listTopics() []string {
	var out []string
	add := func(topic string, not []string) {
		switch {
		case len(rd.given) > 0:
			for _, ns := range rd.given {
				if !slices.Contains(not, ns) {
					out = append(out, topic+":"+ns)
				}
			}
		case rd.scoped:
			out = append(out, topic+":"+rd.only)
		default:
			out = append(out, topic)
		}
	}
	if !listForbidden(rd.instProb, rd.instances.Access) {
		add(topicInstances, rd.instNot)
	}
	if !listForbidden(rd.pkgProb, rd.packages.Access) {
		add(topicPackages, rd.pkgsNot)
	}
	return out
}

// rows returns every row the caller may read: what is wrong first, each group
// by namespace and name. A kind read for one
// namespace beside a kind read for every namespace would count a mixed
// number, so both are kept to the namespace then.
func (rd *installedReads) rows(ns string) []installedRow {
	all := make([]installedRow, 0, len(rd.instances.Items)+len(rd.packages.Items))
	for i := range rd.instances.Items {
		all = append(all, instanceRow(&rd.instances.Items[i]))
	}
	for i := range rd.packages.Items {
		all = append(all, packageRow(&rd.packages.Items[i]))
	}
	if rd.scoped {
		all = slices.DeleteFunc(all, func(row installedRow) bool { return row.Namespace != ns })
	}
	slices.SortStableFunc(all, func(a, b installedRow) int { return inOrder(&a, &b) })
	return all
}

// inOrder puts what is wrong first, and each group by namespace and name.
func inOrder(a, b *installedRow) int {
	return cmp.Or(
		cmp.Compare(a.Group.rank(), b.Group.rank()),
		strings.Compare(a.Namespace, b.Namespace),
		strings.Compare(a.Name, b.Name),
		strings.Compare(a.Kind, b.Kind),
	)
}

func (h *Handler) installedPage(w http.ResponseWriter, r *http.Request) {
	v := installedView{Filters: parseFilters(&installedFilters, r.URL.Query()), Query: r.URL.Query()}
	fv := v.Filters.Values
	ns := fv["namespace"]

	o := h.readForHome(r, ns)
	rd := &o.installedReads
	if unauthenticated(rd.instProb) || unauthenticated(rd.pkgProb) {
		h.signIn(w, r)
		return
	}
	v.InstancesProblem, v.PackagesProblem = rd.instProb, rd.pkgProb
	v.InstancesLocked = rd.instProb == nil && rd.instances.Access != v1.AccessOK
	v.PackagesLocked = rd.pkgProb == nil && rd.packages.Access != v1.AccessOK

	all := rd.rows(ns)
	v.Total = len(all)
	namespaces := map[string]bool{}
	for i := range all {
		namespaces[all[i].Namespace] = true
		if matchesInstalled(&all[i], fv) {
			v.Rows = append(v.Rows, all[i])
		}
	}
	v.Namespaces = len(namespaces)
	v.UsesSet = fv["uses"] != ""
	v.Scope, v.Given = v.scope(rd.scoped, ns), inWords(rd.given)
	v.InstancesNot, v.PackagesNot = inWords(rd.instNot), inWords(rd.pkgsNot)
	v.input = installedInput(all, installedReadable{
		instances: v.InstancesProblem == nil && !v.InstancesLocked && len(rd.instNot) == 0,
		packages:  v.PackagesProblem == nil && !v.PackagesLocked && len(rd.pkgsNot) == 0,
		instNote:  unreadableWord(v.InstancesProblem),
		pkgNote:   unreadableWord(v.PackagesProblem),
		wide:      rd.wide,
	})

	topics := rd.listTopics()
	v.Follow = strings.Join(topics, " ")
	status := max(problemStatus(v.InstancesProblem), problemStatus(v.PackagesProblem))
	if rd.scoped {
		// The side counts every namespace, and these lists hold one.
		o = nil
	}
	h.render(w, r, status, "installed", page{Title: "Installed", Nav: "installed", Topics: topics, Main: &v, read: o})
}

// scope says what the total counts when it is not every row (installed-23):
// within the namespace a kind was read in, or only what the caller may read.
func (v *installedView) scope(scoped bool, ns string) string {
	partial := v.InstancesLocked || v.PackagesLocked || v.InstancesProblem != nil || v.PackagesProblem != nil
	switch {
	case scoped && partial:
		return "you may read in " + ns
	case scoped:
		return "in " + ns
	case partial:
		return "you may read"
	}
	return ""
}

// unreadableWord is the word an option takes where its count would stand
// for a list that is locked or failed.
func unreadableWord(p *v1.Problem) string {
	if p != nil && p.Code != v1.CodeForbidden {
		return "unavailable"
	}
	return wordLocked
}

// installedReadable says which kinds the caller may read in the scope the
// page asked, and whether both were read for every namespace.
type installedReadable struct {
	instances, packages bool
	instNote, pkgNote   string
	wide                bool
}

// countInstalled counts the rows that each choice of a filter stands for.
func countInstalled(rows []installedRow) map[string]map[string]int {
	counts := map[string]map[string]int{}
	for _, p := range installedFilters.Params {
		counts[p.Name] = map[string]int{}
	}
	bump := func(param, value string) {
		if value != "" {
			counts[param][value]++
		}
	}
	for i := range rows {
		row := &rows[i]
		bump("kind", row.Kind)
		if len(row.ProviderOf) > 0 {
			bump("kind", kindProvider)
		}
		for _, c := range row.RenderContracts {
			bump("uses", c)
		}
		bump("namespace", row.Namespace)
		for _, val := range row.stateValues() {
			bump("state", val)
		}
		bump("owner", row.Owner)
		bump("module", row.ModuleValue())
	}
	return counts
}

// installedInput builds the choices and the counts of the Installed filter
// form from the rows the caller may read, before any filter. A value whose
// rows come only from a list the caller may not read carries a word where
// its count would stand, never a zero (portal:D14:R7, portal:D7:R2).
func installedInput(rows []installedRow, rd installedReadable) formInput {
	counts := countInstalled(rows)
	notes := map[string]map[string]string{"kind": {}, "owner": {}}
	if !rd.instances {
		notes["kind"][instanceKind.Topic] = rd.instNote
		// Only instances are owned by the cli.
		notes["owner"]["cli"] = rd.instNote
	}
	if !rd.packages {
		notes["kind"][packageKind.Topic] = rd.pkgNote
	}
	if !rd.instances && !rd.packages {
		notes["kind"][kindProvider] = rd.instNote
	}
	// A fixed value with no rows among the rows the caller may read counts
	// zero, unless its rows could only have come from an unread list.
	for _, p := range installedFilters.Params {
		for _, val := range p.Values {
			if _, ok := counts[p.Name][val]; !ok && notes[p.Name][val] == "" {
				counts[p.Name][val] = 0
			}
		}
	}
	// With a list unread, a count leaves out rows that the portal knows nothing
	// of: "Something is wrong (0)" would say that all is well, when it does not
	// know (portal:D14:R7).
	noCount := map[string]bool{
		"state": !rd.instances || !rd.packages,
		"owner": !rd.instances && !rd.packages,
	}
	keys := func(param string) []string {
		out := make([]string, 0, len(counts[param]))
		for k := range counts[param] {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	in := formInput{
		Choices: map[string][]string{"uses": keys("uses"), "module": keys("module")},
		Counts:  counts,
		NoCount: noCount,
		Notes:   notes,
		Suggest: map[string][]string{},
		Placeholders: map[string]string{
			"q": "Name, namespace, module or source", "namespace": "All",
		},
		ShownID: "shown", ClearText: "Clear",
		Omit: map[string]bool{"applied": true, "health": true, "provider": true},
	}
	// A word of one state is offered where an app has it; the groups always
	// are.
	in.Hide = map[string]map[string]bool{"state": {}}
	for _, val := range stateValues[len(groupWords):] {
		if counts["state"][val] == 0 {
			in.Hide["state"][val] = true
		}
	}
	if rd.wide {
		in.Choices["namespace"] = keys("namespace")
	} else {
		// A kind that is locked for every namespace leaves the namespace a
		// field to type into: a reader who may list some namespaces can
		// still name one (portal:D14:R7). The datalist offers what is read.
		in.Suggest["namespace"] = keys("namespace")
		delete(counts, "namespace")
	}
	return in
}

func instanceRow(it *v1.InstanceSummary) installedRow {
	row := installedRow{
		Kind: instanceKind.Topic, Href: instanceKind.base(it.Ref.Namespace, it.Ref.Name),
		Namespace: it.Ref.Namespace, Name: it.Ref.Name, Module: it.Module,
		Reconcile: it.Reconcile, Health: it.Health, Objects: it.InventoryCount, LastApplied: it.LastAppliedAt, Owner: it.Owner,
		Suspended: it.Suspended, ProviderOf: it.ProviderOf, RenderContracts: it.RenderContracts,
	}
	row.Group = groupOf(&row)
	return row
}

func packageRow(it *v1.PackageSummary) installedRow {
	row := installedRow{
		Kind: packageKind.Topic, Href: packageKind.base(it.Ref.Namespace, it.Ref.Name),
		Namespace: it.Ref.Namespace, Name: it.Ref.Name, Source: packageSource(it), Path: it.Path,
		SourceArtifact: it.SourceArtifact,
		Reconcile:      it.Reconcile, Health: it.Health, Objects: it.InventoryCount, LastApplied: it.LastAppliedAt, Owner: ownerController,
		Suspended: it.Suspended, ProviderOf: it.ProviderOf,
	}
	row.Group = groupOf(&row)
	return row
}

// packageSource is a package's source as "<Kind> <namespace>/<name>", the
// namespace defaulting to the package's own (installed-26).
func packageSource(it *v1.PackageSummary) string {
	ns := it.Source.Namespace
	if ns == "" {
		ns = it.Ref.Namespace
	}
	return it.Source.Kind + " " + ns + "/" + it.Source.Name
}

// stateValues are the values of the filter State that fit the row: its group,
// and the word of each of its two states.
func (r *installedRow) stateValues() [3]string {
	return [3]string{
		string(r.Group),
		"controller:" + knownValue(controllerWords, controllerSays(r.Reconcile, r.Suspended)),
		"health:" + knownValue(healthWords, r.Health.State),
	}
}

// knownValue is value, or Unknown when the pages have no word for it.
func knownValue(words []axisWord, value string) string {
	if slices.ContainsFunc(words, func(w axisWord) bool { return w.Value == value }) {
		return value
	}
	return wordUnknown
}

// matchesInstalled applies the Installed filters to one row. Free text
// and names are matched as given. uses names what an instance's render
// used, which a package does not record (portal:D16:R2), so a package
// matches no uses value. module is an instance's module path or a
// package's source string.
func matchesInstalled(row *installedRow, f map[string]string) bool {
	if q := strings.ToLower(f["q"]); q != "" {
		hay := strings.ToLower(strings.Join([]string{row.Kind, row.Namespace, row.Name, row.Module.Path, row.Source, row.Path}, " "))
		if !strings.Contains(hay, q) {
			return false
		}
	}
	checks := []struct {
		param string
		ok    func(string) bool
	}{
		{"state", func(want string) bool { vs := row.stateValues(); return slices.Contains(vs[:], want) }},
		{"kind", func(want string) bool {
			return row.Kind == want || want == kindProvider && len(row.ProviderOf) > 0
		}},
		{"provider", func(want string) bool { return (len(row.ProviderOf) > 0) == (want == yesWord) }},
		{"uses", func(want string) bool { return slices.Contains(row.RenderContracts, want) }},
		{"namespace", func(want string) bool { return row.Namespace == want }},
		{"health", func(want string) bool { return row.Health.State == want }},
		{"applied", func(want string) bool { return row.Reconcile.State == want }},
		{"owner", func(want string) bool { return row.Owner == want }},
		{"module", func(want string) bool { return row.ModuleValue() == want }},
	}
	for _, c := range checks {
		if want := f[c.param]; want != "" && !c.ok(want) {
			return false
		}
	}
	return true
}
