package ui

import (
	"net/http"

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
