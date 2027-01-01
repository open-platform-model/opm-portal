package ui

import (
	"net/http"
	"net/url"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/catalogs"
)

// The tab Provider of an app that holds a claim: what each claim provides, the
// claim as the controller judged it, and the apps that use it (portal:D15,
// portal:D16:R3).

const tabProvider = "provider"

// claimsView is the tab Provider.
type claimsView struct {
	// Locked: the reader may not read the Platform, which has the catalog, the
	// version and the contracts of a claim. Problem: that read failed.
	Locked  bool
	Problem *v1.Problem
	Claims  []claimCard
	// Users are the apps that use what the claims name, nil where no claim is
	// known to name anything that is its own.
	Users *usersView
}

// claimCard is one claim of the app.
type claimCard struct {
	Registration string
	Standing     standing
	// Access says why the registration may not be read, empty where it may be.
	Access string
	// Reason and Message are the words of the controller for a claim that is
	// not in order, Meaning and Next those of the portal.
	Reason, Message, Meaning, Next string
	// Bad says that the claim was refused.
	Bad bool
	// Provides are the contracts, and Nothing says why there are none.
	Provides []provided
	Nothing  string
	// The rest is in the Platform; Known says that it has the registration.
	Known                         bool
	Catalog, CatalogHref, Version string
	// Taken says whether the Platform has the catalog from this claim.
	Taken string
	// Names is the provider that the claim names, when it is another app.
	Names string
}

// provided is one contract of a claim and how many apps use it.
type provided struct {
	contract
	// Used is empty where it is not known or nobody uses it.
	Used string
	Href string
}

// claimsOf reads the tab Provider of v.
func (h *Handler) claimsOf(r *http.Request, v *ownerView, q url.Values) *claimsView {
	out := &claimsView{Locked: v.plat.Locked, Problem: v.plat.Problem}
	p := &v.plat.Doc
	in := catalogsInUse(p)
	uses := h.readUses(r, appendUnique(holderNamespaces(p), v.Namespace))
	var all []string
	unknown := false
	for _, c := range v.ProviderOf {
		reg := v.plat.registration(c.Registration)
		card := claimCardOf(v, c, reg)
		switch s := claimStanding(c); {
		case c.Access != v1.AccessOK || s == standingUnknown || reg == nil:
			unknown = true
		case s == standingInactive:
			// It brings nothing now, and who uses it waits for it.
			all = appendUnique(all, reg.Provides...)
		}
		if reg != nil && card.Nothing == "" {
			for _, full := range reg.Provides {
				all = appendUnique(all, full)
				card.Provides = append(card.Provides, providedOf(full, in, &uses, v.Base, q))
			}
			if len(card.Provides) == 0 {
				card.Nothing = "The claim names no contract."
			}
		}
		out.Claims = append(out.Claims, card)
	}
	if v.plat.Read && len(all) > 0 {
		users := usersOf(&uses, all, in, "what it provides", v.Base, q)
		if unknown && !users.Partial {
			users.Partial, users.Missing = true, "what one of the claims provides is not known"
		}
		out.Users = &users
	}
	return out
}

func providedOf(full string, in []catalogs.Use, uses *usesRead, path string, q url.Values) provided {
	out := provided{contract: contractOf(full, in), Href: linkWith(path, q, usersFilter.Name, full) + "#users"}
	if n, ok := uses.count(full); ok && n > 0 {
		out.Used = countOf(n, "app", "apps")
	}
	return out
}

// claimCardOf tells a claim from its verdict and, where the reader may read it,
// from the registration in the Platform.
func claimCardOf(v *ownerView, c v1.ProviderClaim, reg *v1.Registration) claimCard {
	s := claimNamed(c)
	card := claimCard{Registration: c.Registration, Standing: s, Bad: s.Circle == circleError, Reason: c.Reason, Nothing: bringsNothing(c)}
	if c.Access != v1.AccessOK {
		card.Access = accessText(c.Access)
		return card
	}
	if reg != nil {
		card.Known = true
		card.Catalog, card.CatalogHref, card.Version = reg.Catalog, catalogHref(reg.Catalog), reg.Version
		card.Reason, card.Message = firstOf(whyOf(reg), c.Reason), reg.Message
		if claimStanding(c) == standingInactive {
			card.Message = firstOf(reg.ActiveMessage, reg.Message)
		}
		for i := range reg.Conditions {
			if cond := &reg.Conditions[i]; cond.Reason == card.Reason && card.Reason != "" {
				card.Meaning, card.Next = cond.Meaning, cond.NextStep
				break
			}
		}
		card.Taken = takenFrom(&v.plat.Doc, reg)
		if p := reg.Provider; p != nil && (p.Namespace != v.Namespace || p.Name != v.Name || v.Kind != instanceKind) {
			card.Names = p.Namespace + "/" + p.Name
		}
	}
	if claimStanding(c) == standingProviding {
		// Nothing is wrong, so there is nothing to explain.
		card.Reason, card.Message, card.Meaning, card.Next = "", "", "", ""
	}
	return card
}

// takenFrom says whether the Platform has the catalog of a claim, and whether
// it is from this claim.
func takenFrom(p *v1.Platform, reg *v1.Registration) string {
	for i := range p.Catalogs {
		switch c := &p.Catalogs[i]; {
		case c.Catalog != reg.Catalog:
			continue
		case c.ContributedBy == reg.Name:
			return "By the Platform, from this claim"
		case c.ContributedBy != "":
			return "By the Platform, from " + c.ContributedBy
		}
		return "By the Platform, not from this claim"
	}
	return "Not by the Platform"
}

// The verdicts of the controller on a claim, beside Accepted.
const (
	verdictRefused        = "Refused"
	verdictPending        = "Pending"
	verdictRemovalBlocked = "RemovalBlocked"
)

// The standings of a claim, as far as the pages tell them apart.
const (
	standingProviding = "providing"
	standingBlocked   = "removal blocked"
	standingInactive  = "accepted, not active"
	standingPending   = "pending"
	standingRefused   = "refused"
	standingUnknown   = "unknown"
)

// claimStanding sorts a claim by the verdict that the controller wrote. A
// verdict that the portal does not know is unknown, never one that provides.
func claimStanding(c v1.ProviderClaim) string {
	switch {
	case c.Verdict == verdictRemovalBlocked:
		return standingBlocked
	case c.Verdict == verdictAccepted && c.Active:
		return standingProviding
	case c.Verdict == verdictAccepted:
		return standingInactive
	case c.Verdict == verdictPending:
		return standingPending
	case c.Verdict == verdictRefused:
		return standingRefused
	}
	return standingUnknown
}

func catalogHref(path string) string { return "/catalog?" + url.Values{"path": {path}}.Encode() }

// readPlatform reads the Platform for a page that is about something else.
func (h *Handler) readPlatform(r *http.Request) platformRead {
	var pr platformRead
	prob := h.fetch(r, "/platform", nil, &pr.Doc)
	switch {
	case prob == nil:
		pr.Read = true
	case prob.Code == v1.CodeForbidden:
		pr.Locked = true
	default:
		pr.Problem = prob
	}
	return pr
}
