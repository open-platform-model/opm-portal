package ui

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/catalogs"
)

// A contract is a resource, a trait or a blueprint of a catalog by its full
// name. An app records which ones it uses, a provider which ones it brings, and
// the portal knows what those of OPM's own catalogs are and where that is
// written down.

// contract is one contract as a page shows it.
type contract struct {
	// Full is the full name, and Short its last part: backup@v1alpha1.
	Full, Short string
	// Sentence and Page are empty for a contract that the portal does not
	// know. Page is the documentation in the version that the Platform uses.
	Sentence, Page string
}

// contractName is the last part of a full name.
func contractName(full string) string { return full[strings.LastIndex(full, "/")+1:] }

// contractOf finds full among the catalogs in use.
func contractOf(full string, in []catalogs.Use) contract {
	c := contract{Full: full, Short: contractName(full)}
	if m, ok := catalogs.Find(full, in); ok {
		c.Sentence, c.Page = m.Sentence, m.Page
	}
	return c
}

func contractsOf(full []string, in []catalogs.Use) []contract {
	out := make([]contract, 0, len(full))
	for _, f := range full {
		out = append(out, contractOf(f, in))
	}
	return out
}

// catalogsInUse are the catalogs that the Platform has taken in and not
// switched off.
func catalogsInUse(p *v1.Platform) []catalogs.Use {
	var out []catalogs.Use
	for i := range p.Catalogs {
		if c := &p.Catalogs[i]; c.Enabled {
			out = append(out, catalogs.Use{Path: c.Catalog, Version: c.Version})
		}
	}
	return out
}

// The message of the controller about contracts without a provider has a
// sentence, and then one line for each contract.
var missingLine = regexp.MustCompile(`^  ([^\s/]+/\S+/(?:resources|traits|blueprints)/[a-z0-9-]+@v[a-z0-9]+)(?: \(defined by \S+\))?$`)

// missingContracts are the contracts that message names. It is empty for a
// message of another form.
func missingContracts(message string) []string {
	lines := strings.Split(strings.TrimRight(message, "\n"), "\n")
	var out []string
	for _, l := range lines[1:] {
		m := missingLine.FindStringSubmatch(l)
		if m == nil {
			return nil
		}
		out = append(out, m[1])
	}
	return out
}

// --- Who uses them ---

// usesRead is the list of instances, read once for a page: the one source of
// every count and every list of who uses a contract.
type usesRead struct {
	items []v1.InstanceSummary
	// whole: the list has every instance. Without it nothing is counted.
	whole bool
	// locked: no list could be read at all.
	locked  bool
	problem *v1.Problem
	// kept says that the portal was told to keep to namespaces. Then read are
	// those whose instances were read, and not those that the reader may not list.
	kept      bool
	read, not []string
	// topics are the live topics of what was read.
	topics []string
}

// readUses lists every instance or, where the reader may not do that, those of
// each of the namespaces that it may list (portal:D7:R2, portal:D16:R3).
func (h *Handler) readUses(r *http.Request, namespaces []string) usesRead {
	var all v1.InstanceList
	prob := h.fetch(r, "/instances", nil, &all)
	switch {
	case prob == nil && all.Access == v1.AccessOK && len(h.cfg.Namespaces) == 0:
		return usesRead{items: all.Items, whole: true, topics: []string{topicInstances}}
	case prob != nil && prob.Code != v1.CodeForbidden:
		return usesRead{problem: prob}
	}
	out := usesRead{locked: true, kept: len(h.cfg.Namespaces) > 0}
	for _, ns := range h.cfg.Namespaces {
		namespaces = appendUnique(namespaces, ns)
	}
	for _, ns := range namespaces {
		var list v1.InstanceList
		if h.fetch(r, "/instances", nsQuery(ns), &list) == nil && list.Access == v1.AccessOK {
			out.locked = false
			out.items = append(out.items, list.Items...)
			out.topics = append(out.topics, topicInstances+":"+ns)
			out.read = append(out.read, ns)
		} else {
			out.not = append(out.not, ns)
		}
	}
	return out
}

// holderNamespaces are the namespaces of the apps that hold a claim.
func holderNamespaces(p *v1.Platform) []string {
	var out []string
	for i := range p.Registrations {
		for _, ref := range p.Registrations[i].HeldBy {
			out = appendUnique(out, ref.Namespace)
		}
	}
	return out
}

// who says whose sight ends the list that does not have every instance.
func (u *usesRead) who() string {
	if u.kept && len(u.not) == 0 {
		return "this portal reads"
	}
	return "you may read"
}

// notEvery says why the list does not have every instance.
func (u *usesRead) notEvery() string {
	switch {
	case u.problem != nil:
		return "the cluster did not answer when the module instances were read"
	case u.kept && len(u.not) == 0:
		return "this portal reads only the apps in " + inWords(u.read) + ", as --namespaces says"
	case u.kept:
		return "this portal reads only some namespaces, as --namespaces says, and you may not list the module instances in " + inWords(u.not)
	}
	return "you may not list the module instances of every namespace"
}

// usesAny reports whether an instance uses one of the contracts.
func usesAny(it *v1.InstanceSummary, contracts []string) bool {
	return slices.ContainsFunc(it.RenderContracts, func(c string) bool { return slices.Contains(contracts, c) })
}

// count is how many apps use one of the contracts. ok is false where the list
// is not whole, so that no page shows a number that is too low.
func (u *usesRead) count(contracts ...string) (n int, ok bool) {
	for i := range u.items {
		if usesAny(&u.items[i], contracts) {
			n++
		}
	}
	return n, u.whole
}

// usedOf are the contracts of a catalog that the apps use, by the name alone,
// for a catalog whose contents are not known. What another catalog in use holds
// belongs to that one.
func (u *usesRead) usedOf(path string, in []catalogs.Use) []string {
	var out []string
	for i := range u.items {
		for _, c := range u.items[i].RenderContracts {
			if _, held := catalogs.Find(c, in); catalogs.Names(path, c) && !held {
				out = appendUnique(out, c)
			}
		}
	}
	slices.Sort(out)
	return out
}

// usersView is the list "Used by": the apps that use one of some contracts, in
// the form of Installed.
type usersView struct {
	// What is used, in words: "this catalog", "what it provides".
	What   string
	Rows   []userRow
	Total  int
	Form   filterForm
	Picked string
	// Choose: there is more than one contract to pick.
	Choose bool
	// Partial: some apps may be missing. Locked: no list may be read.
	Partial, Locked bool
	// Missing says why some may be missing, and Who whose sight ends the list:
	// "you may read".
	Missing, Who string
	Problem      *v1.Problem
	Follow       string
}

// userRow is an app with the contracts that it uses.
type userRow struct {
	installedRow
	Uses []contract
}

// Many says that the contracts are too many for the cell.
func (r *userRow) Many() bool { return len(r.Uses) > 2 }

// UsesTitle names all of them.
func (r *userRow) UsesTitle() string {
	out := make([]string, 0, len(r.Uses))
	for _, c := range r.Uses {
		out = append(out, c.Short)
	}
	return strings.Join(out, ", ")
}

// Count says how many apps the list shows.
func (v *usersView) Count() string {
	switch {
	case v.Locked || v.Problem != nil:
		return ""
	case v.Picked != "":
		return itoa(int64(len(v.Rows))) + " of " + itoa(int64(v.Total))
	case v.Partial:
		return itoa(int64(v.Total)) + " that " + v.Who
	}
	return countOf(v.Total, "app", "apps")
}

// usersFilter is the one filter of the list.
var usersFilter = filterParam{Name: "contract", Label: "Contract", Any: "Any contract", Option: contractName, Chip: contractName}

// usersOf lists the apps that use one of contracts. path and q are the page
// that the list stands on.
func usersOf(u *usesRead, contracts []string, in []catalogs.Use, what, path string, q url.Values) usersView {
	pick := usersFilter
	pick.Values = append([]string{}, contracts...)
	slices.Sort(pick.Values)
	view := filterView{Key: "users", Path: path, Params: []filterParam{pick}}
	f := parseFilters(&view, q)
	v := usersView{
		What: what, Picked: f.Values[usersFilter.Name],
		Partial: !u.whole, Locked: u.locked, Problem: u.problem, Follow: strings.Join(u.topics, " "),
		Missing: u.notEvery(), Who: u.who(),
	}
	wanted := contracts
	if v.Picked != "" {
		wanted = []string{v.Picked}
	}
	counts := map[string]int{}
	for i := range u.items {
		it := &u.items[i]
		if !usesAny(it, contracts) {
			continue
		}
		v.Total++
		row := userRow{installedRow: instanceRow(it)}
		for _, c := range it.RenderContracts {
			if !slices.Contains(contracts, c) {
				continue
			}
			counts[c]++
			if slices.Contains(wanted, c) {
				row.Uses = append(row.Uses, contractOf(c, in))
			}
		}
		if len(row.Uses) > 0 {
			v.Rows = append(v.Rows, row)
		}
	}
	slices.SortStableFunc(v.Rows, func(a, b userRow) int { return inOrder(&a.installedRow, &b.installedRow) })
	unused := map[string]bool{}
	for _, c := range contracts {
		unused[c] = counts[c] == 0
	}
	v.Choose = len(counts) > 1 || len(f.Active)+len(f.Ignored) > 0
	v.Form = newChoiceForm(f, "Filter who uses it", keepHidden(q, usersFilter.Name), formInput{
		Hide: map[string]map[string]bool{usersFilter.Name: unused}, Counts: map[string]map[string]int{usersFilter.Name: counts},
		NoCount: map[string]bool{usersFilter.Name: !u.whole}, ShownID: "users-shown", ClearText: "Clear",
	})
	return v
}

// contractShort names a contract by its last two path segments and its
// version, as the pages show it; the full name goes in a title.
func contractShort(c string) string {
	parts := strings.Split(c, "/")
	if len(parts) <= 2 {
		return c
	}
	return strings.Join(parts[len(parts)-2:], "/")
}
