package ui

import (
	"net/http"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/catalogs"
)

// The page Providers: each claim with the app that holds it, its state, what
// it brings and by how many apps that is used.

// providersFilters are the filters that links from before carry. They have no
// field and are not remembered.
var providersFilters = filterView{Key: "providers-page", Path: "/providers", Params: []filterParam{
	{Name: "pq", Label: "Search", Place: placeChip},
	{Name: "pstatus", Label: "State", Place: placeChip, Values: []string{"accepted", "active", "refused", slugInactive, "blocked", "pending"},
		Text: map[string]string{"accepted": "Accepted", "active": "Active", "refused": "Refused", slugInactive: "Accepted, not active", "blocked": textRemovalBlocked, "pending": "Waiting"}},
	{Name: "provides", Label: "Brings", Place: placeChip, Chip: contractName},
}}

type providersView struct {
	Problem *v1.Problem
	// PlatformLocked: the Platform may not be read; ClaimsLocked: the claims.
	PlatformLocked, ClaimsLocked bool
	Rows                         []providerLine
	Total                        int
	Filters                      filters
	Follow                       string
}

// Count says how many claims the page shows.
func (v *providersView) Count() string {
	switch {
	case v.Problem != nil || v.PlatformLocked || v.ClaimsLocked:
		return ""
	case len(v.Filters.Active) > 0:
		return itoa(int64(len(v.Rows))) + " of " + itoa(int64(v.Total))
	}
	return itoa(int64(v.Total))
}

// providerLine is one claim.
type providerLine struct {
	Registration string
	// Name and Namespace are of the first app that holds the claim; Href leads
	// to its tab Provider. Without one, Name is the registration and Href leads
	// to the catalog.
	Name, Namespace, Href string
	Held                  bool
	// Partial: the reader may not read every app that holds it.
	Partial  bool
	Others   []holderLink
	Standing standing
	// Why is the reason of a claim that is not in order, and Used by how many
	// apps it is used, empty where that is not known.
	Why, Used string
	Brings    []contract
	// Nothing is said in place of what it brings.
	Nothing              string
	Catalog, CatalogHref string
	Version              string
}

// claimOf is a registration as a claim that an app holds.
func claimOf(r *v1.Registration) v1.ProviderClaim {
	return v1.ProviderClaim{Registration: r.Name, Access: v1.AccessOK, Accepted: r.Accepted, Active: r.Active, Verdict: r.Verdict, Reason: r.Reason}
}

// bringsNothing says why a claim brings nothing so far, or nothing at all for
// one that does.
func bringsNothing(c v1.ProviderClaim) string {
	switch claimStanding(c) {
	case standingProviding, standingBlocked:
		return ""
	case standingInactive:
		return "Nothing, until it is active"
	case standingUnknown:
		return notKnown
	}
	return "Nothing, until it is accepted"
}

// whyOf is the reason of a claim that is not in order: why it is not active
// for one that is accepted.
func whyOf(r *v1.Registration) string {
	switch claimStanding(claimOf(r)) {
	case standingProviding:
		return ""
	case standingInactive:
		return firstOf(r.ActiveReason, r.Reason)
	}
	return r.Reason
}

func (h *Handler) providersPage(w http.ResponseWriter, r *http.Request) {
	var p v1.Platform
	v := &providersView{Problem: h.fetch(r, "/platform", nil, &p), Follow: platformTopic}
	if unauthenticated(v.Problem) {
		h.signIn(w, r)
		return
	}
	status := problemStatus(v.Problem)
	if v.Problem != nil && v.Problem.Code == v1.CodeForbidden {
		v.Problem, v.PlatformLocked = nil, true
	}
	topics := []string{platformTopic}
	f := parseFilters(&providersFilters, r.URL.Query())
	if v.Problem == nil && !v.PlatformLocked {
		v.ClaimsLocked = p.RegistrationsAccess != v1.AccessOK
		uses := h.readUses(r, nil)
		topics = append(topics, uses.topics...)
		in := catalogsInUse(&p)
		rows, total := providerRows(&p, f.Values)
		v.Total = total
		for i := range rows {
			v.Rows = append(v.Rows, providerLineOf(&rows[i], &uses, in))
		}
	}
	v.Follow = strings.Join(topics, " ")
	v.Filters = f
	h.render(w, r, status, "providers", page{Title: "Providers", Nav: "providers", Topics: topics, Main: v})
}

func providerLineOf(r *providerRow, uses *usesRead, in []catalogs.Use) providerLine {
	reg := &r.Registration
	c := claimOf(reg)
	l := providerLine{
		Registration: reg.Name, Name: reg.Name, Href: catalogHref(reg.Catalog), Partial: reg.HeldByPartial,
		Standing: claimNamed(c), Why: whyOf(reg), Nothing: bringsNothing(c),
		Catalog: reg.Catalog, CatalogHref: catalogHref(reg.Catalog), Version: reg.Version,
	}
	if len(reg.HeldBy) > 0 {
		first := reg.HeldBy[0]
		l.Name, l.Namespace, l.Href, l.Held = first.Name, first.Namespace, r.Holders[0].Href, true
		l.Others = r.Holders[1:]
	}
	if l.Nothing != "" {
		return l
	}
	l.Brings = contractsOf(reg.Provides, in)
	if len(l.Brings) == 0 {
		l.Nothing = "Nothing"
	}
	if n, ok := uses.count(reg.Provides...); ok && n > 0 {
		l.Used = "used by " + countOf(n, "app", "apps")
	} else if ok {
		l.Used = "no app uses it yet"
	}
	return l
}
