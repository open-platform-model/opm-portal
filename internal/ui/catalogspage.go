package ui

import (
	"net/http"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The page Catalogs: what modules can be built from here, where each catalog
// comes from, and which contracts wait for a provider.

// catalogsFilters are the filters that links from before carry. They have no
// field and are not remembered.
var catalogsFilters = filterView{Key: "catalogs-page", Path: "/catalogs", Params: []filterParam{
	{Name: "cq", Label: "Search", Place: placeChip},
	{Name: "csource", Label: "Source", Place: placeChip, Values: []string{sourceSubscription, sourceRegistration, sourceClaim},
		Text: map[string]string{sourceSubscription: "Subscription", sourceRegistration: "A provider", sourceClaim: "Only a claim"}},
	{Name: "claimed", Label: "Claimed", Place: placeChip, Values: []string{yesWord, "no"}, Text: map[string]string{yesWord: "Yes", "no": "No"}},
}}

// The sources of a catalog, as the filter csource names them.
const (
	sourceSubscription = "subscription"
	sourceRegistration = "registration"
	sourceClaim        = "claim"
)

// The conditions of the Platform that say something of its catalogs.
const (
	conditionReady     = "Ready"
	conditionContracts = "ContractsFulfilled"
	condFalse          = "False"
)

type catalogsView struct {
	Problem *v1.Problem
	Locked  bool
	// ClaimsLocked: catalogs that only a claim names may be missing.
	ClaimsLocked bool
	Rows         []catalogLine
	Total        int
	Filters      filters
	// Waiting says that some contracts have no provider, Missing which ones
	// where the message of the controller has the form that the portal knows,
	// and Message is that message, whole.
	Waiting bool
	Missing []contract
	Message string
	Follow  string
}

// Count says how many catalogs the page shows.
func (v *catalogsView) Count() string {
	switch {
	case v.Problem != nil || v.Locked:
		return ""
	case len(v.Filters.Active) > 0:
		return itoa(int64(len(v.Rows))) + " of " + itoa(int64(v.Total))
	}
	return itoa(int64(v.Total))
}

// catalogLine is one catalog.
type catalogLine struct {
	Path, Href string
	Standing   standing
	Version    string
	From       comesFrom
}

// comesFrom says where a catalog comes from: words, and the apps or the
// registrations that they name.
type comesFrom struct {
	Words string
	Apps  []link
}

// catalogStanding is whether the apps here can use the catalog.
func catalogStanding(row *catalogRow, ready *v1.Condition) standing {
	s := standing{Axis: "catalog", Name: "State"}
	off := row.Enabled != nil && !*row.Enabled
	switch {
	case off:
		s.Circle, s.Word, s.Title = circleStopped, "Switched off", "The Platform has switched it off"
	case row.Resolved:
		s.Circle, s.Word, s.Title = circleDone, "In use", "The Platform has taken it in"
	case row.Source == sourceSubscription && ready != nil && ready.Status == condFalse:
		s.Circle, s.Word, s.Title = circleError, "Not loaded", "The Platform wants it and could not load it"
	case row.Source == sourceSubscription:
		s.Circle, s.Word, s.Title = circleWork, "Not loaded", "The Platform wants it and has not loaded it yet"
	default:
		s.Circle, s.Word, s.Title = circlePlanned, "Not in use", "Only a claim names it"
	}
	return s
}

// fromOf says where the catalog comes from. regs are the claims for it.
func fromOf(row *catalogRow) comesFrom {
	apps := func(only string) []link {
		var out []link
		for _, c := range row.Claimants {
			if only != "" && c.Name != only {
				continue
			}
			if len(c.Holders) == 0 {
				out = append(out, link{Text: c.Name})
			}
			for _, a := range c.Holders {
				out = append(out, link{Text: a.Text, Href: a.Href})
			}
		}
		if len(out) == 0 && only != "" {
			out = append(out, link{Text: only})
		}
		return out
	}
	switch row.Source {
	case sourceSubscription:
		return comesFrom{Words: "The Platform subscribes to it"}
	case sourceRegistration:
		return comesFrom{Words: "Brought by", Apps: apps(row.ContributedBy)}
	case sourceClaim:
		return comesFrom{Words: "Claimed by", Apps: apps("")}
	}
	return comesFrom{Words: row.SourceText}
}

func (h *Handler) catalogsPage(w http.ResponseWriter, r *http.Request) {
	var p v1.Platform
	v := &catalogsView{Problem: h.fetch(r, "/platform", nil, &p), Follow: platformTopic}
	if unauthenticated(v.Problem) {
		h.signIn(w, r)
		return
	}
	status := problemStatus(v.Problem)
	if v.Problem != nil && v.Problem.Code == v1.CodeForbidden {
		v.Problem, v.Locked = nil, true
	}
	f := parseFilters(&catalogsFilters, r.URL.Query())
	if v.Problem == nil && !v.Locked {
		v.ClaimsLocked = p.RegistrationsAccess != v1.AccessOK
		if v.ClaimsLocked {
			// Whether a catalog is claimed is not known then, and not "no".
			f = withoutFilter(f, "claimed")
		}
		rows, total := catalogRows(&p, f.Values)
		st := statusOf(&p)
		v.Total = total
		for i := range rows {
			v.Rows = append(v.Rows, catalogLine{
				Path: rows[i].Path, Href: catalogHref(rows[i].Path), Version: rows[i].Version,
				Standing: catalogStanding(&rows[i], st.Ready), From: fromOf(&rows[i]),
			})
		}
		if c := st.Contracts; c != nil && c.Status == condFalse {
			v.Waiting, v.Message = true, c.Message
			v.Missing = contractsOf(missingContracts(c.Message), catalogsInUse(&p))
		}
	}
	v.Filters = f
	h.render(w, r, status, "catalogs", page{Title: "Catalogs", Nav: "catalogs", Topics: []string{platformTopic}, Main: v})
}

// --- The catalogs of the Platform ---

// platformStatus is the conditions of the Platform that say something of its
// catalogs.
type platformStatus struct {
	Ready     *v1.Condition
	Contracts *v1.Condition
}

func statusOf(p *v1.Platform) platformStatus {
	var st platformStatus
	for i := range p.Conditions {
		switch c := &p.Conditions[i]; c.Type {
		case conditionReady:
			st.Ready = c
		case conditionContracts:
			st.Contracts = c
		}
	}
	return st
}

// claimant is a registration claiming a catalog, with its holders.
type claimant struct {
	Name    string
	Holders []holderLink
}

// catalogRow is one catalog the Platform subscribes to, holds in its
// resolved registry, or a readable registration claims.
type catalogRow struct {
	Path    string
	Version string
	// Source is subscription, registration or claim, as the csource
	// filter names it; SourceText says it in words.
	Source        string
	SourceText    string
	ContributedBy string
	Resolved      bool
	// Enabled is nil when the Platform says nothing about it.
	Enabled   *bool
	Claimants []claimant
}

func catalogRows(p *v1.Platform, f map[string]string) (rows []catalogRow, total int) {
	claims := map[string][]claimant{}
	for i := range p.Registrations {
		r := &p.Registrations[i]
		c := claimant{Name: r.Name}
		for _, ref := range r.HeldBy {
			c.Holders = append(c.Holders, holderOf(ref))
		}
		claims[r.Catalog] = append(claims[r.Catalog], c)
	}
	seen := map[string]bool{}
	var all []catalogRow
	for i := range p.Catalogs {
		c := &p.Catalogs[i]
		enabled := c.Enabled
		row := catalogRow{Path: c.Catalog, Version: c.Version, Resolved: true, Enabled: &enabled,
			ContributedBy: c.ContributedBy, Claimants: claims[c.Catalog]}
		switch c.Source {
		case "Subscription":
			row.Source, row.SourceText = sourceSubscription, "subscription"
		case "Registration":
			row.Source, row.SourceText = "registration", "contributed"
		default:
			row.Source, row.SourceText = strings.ToLower(c.Source), c.Source
		}
		seen[c.Catalog] = true
		all = append(all, row)
	}
	for _, s := range p.Subscriptions {
		if seen[s.Catalog] {
			continue
		}
		seen[s.Catalog] = true
		all = append(all, catalogRow{Path: s.Catalog, Version: s.Version, Source: sourceSubscription, SourceText: "subscription",
			Enabled: s.Enable, Claimants: claims[s.Catalog]})
	}
	for i := range p.Registrations {
		r := &p.Registrations[i]
		if seen[r.Catalog] {
			continue
		}
		seen[r.Catalog] = true
		all = append(all, catalogRow{Path: r.Catalog, Version: r.Version, Source: "claim", SourceText: "claimed only",
			Claimants: claims[r.Catalog]})
	}
	for i := range all {
		if matchesCatalog(&all[i], f) {
			rows = append(rows, all[i])
		}
	}
	return rows, len(all)
}

func matchesCatalog(c *catalogRow, f map[string]string) bool {
	if q := strings.ToLower(f["cq"]); q != "" {
		hay := make([]string, 0, 2+len(c.Claimants))
		hay = append(hay, c.Path, c.ContributedBy)
		for _, cl := range c.Claimants {
			hay = append(hay, cl.Name)
		}
		if !strings.Contains(strings.ToLower(strings.Join(hay, " ")), q) {
			return false
		}
	}
	if want := f["csource"]; want != "" && c.Source != want {
		return false
	}
	if want := f["claimed"]; want != "" && (len(c.Claimants) > 0) != (want == "yes") {
		return false
	}
	return true
}
