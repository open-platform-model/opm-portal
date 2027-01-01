package graph

import (
	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
)

// Columns of the platform scope.
const (
	colPlatform = iota
	colCatalog
	colRegistration
	colProvider
)

var platformTitles = []string{"Platform", "Catalogs", "Registrations", "Providers"}

const (
	opmGroup        = "opmodel.dev"
	sourceRegistry  = "Registration"
	kindTransformer = "TransformerRegistration"
)

// PlatformInput is what the platform graph is built from: the platform view
// and the provider instance each registration names, as the caller could
// read it. The caller authorizes and reads each provider; the graph reads
// nothing.
type PlatformInput struct {
	Platform  readmodel.PlatformView
	Providers []ProviderLookup
}

// ProviderLookup is one provider instance as the caller read it.
type ProviderLookup struct {
	Ref readmodel.ObjectRef
	// Access says how the read went. AccessOK with Instance nil means the
	// instance was read and does not exist.
	Access   health.Access
	Instance *readmodel.InstanceDetail
}

// Platform returns the platform graph: the Platform, the catalogs its
// registry resolved, the registrations and the provider instances they
// name. There is no column of consumer instances: no recorded field says
// which provider contract an instance demands (portal:D4:R3).
func Platform(in PlatformInput, opts Options) Graph {
	// Only an app has levels.
	opts.Components = ""
	b := newBuilder(ScopePlatform, platformTitles, opts)
	p := in.Platform
	plat := Node{
		ID:      platformID(p.Name),
		Kind:    KindPlatform,
		Label:   p.Name,
		Ref:     &Ref{Group: opmGroup, Version: "v1alpha1", Kind: "Platform", Name: p.Name},
		Access:  health.AccessOK,
		Applied: appliedOf(p.Applied),
		Platform: &PlatformFacts{
			Type:                p.Type,
			ControllerVersion:   p.ControllerVersion,
			RegistrationsAccess: p.RegistrationsAccess,
		},
	}
	b.root = plat.ID
	b.add(plat, colPlatform)

	for _, c := range p.Catalogs {
		n := Node{
			ID:      catalogID(c.Catalog),
			Kind:    KindCatalog,
			Label:   c.Catalog,
			Catalog: &Catalog{Version: c.Version, Enabled: c.Enabled, Source: c.Source},
		}
		b.add(n, colCatalog)
		b.edge(EdgeResolves, plat.ID, n.ID)
		if reg := Contributor(c, p.Registrations); reg != "" {
			b.edge(EdgeContributes, registrationID(reg), n.ID)
		}
	}

	lookups := make(map[string]*ProviderLookup, len(in.Providers))
	for i := range in.Providers {
		l := &in.Providers[i]
		lookups[instanceID(l.Ref.Namespace, l.Ref.Name)] = l
	}
	for i := range p.Registrations {
		r := &p.Registrations[i]
		n := Node{
			ID:      registrationID(r.Name),
			Kind:    KindRegistration,
			Label:   r.Name,
			Ref:     &Ref{Group: opmGroup, Version: "v1alpha1", Kind: kindTransformer, Name: r.Name},
			Access:  health.AccessOK,
			Applied: appliedOf(r.Applied),
			Registration: &Registration{
				Catalog:       r.Catalog,
				Version:       r.Version,
				Provides:      r.Provides,
				Accepted:      r.Standing.Accepted,
				Active:        r.Standing.Active,
				Verdict:       r.Standing.Verdict,
				Reason:        r.Standing.Reason,
				Message:       r.Standing.Message,
				ActiveReason:  r.Standing.ActiveReason,
				ActiveMessage: r.Standing.ActiveMessage,
			},
		}
		b.add(n, colRegistration)
		if r.Provider.Name != "" {
			b.provider(n.ID, r, lookups[instanceID(r.Provider.Namespace, r.Provider.Name)])
		}
	}
	return b.finish()
}

// Contributor returns the name of the registration the Platform's registry
// records as contributing c, or "" when none does. The registry entry does
// not name its registration, so the claim must be one the controller folds
// into the registry: accepted and active (opm-controller
// platform_controller.go:335), on c's catalog, at the version the entry
// resolved, and c's source must be Registration. A refused, duplicate or
// pending claim contributed nothing (portal:D4). The platform graph's
// contributes edge and the read API's catalogs both use it, so they cannot
// disagree.
func Contributor(c readmodel.Catalog, regs []readmodel.RegistrationView) string {
	if c.Source != sourceRegistry {
		return ""
	}
	for i := range regs {
		r := &regs[i]
		if r.Catalog != c.Catalog || !r.Standing.Accepted || !r.Standing.Active {
			continue
		}
		if c.Version == "" || r.Version == "" || c.Version == r.Version {
			return r.Name
		}
	}
	return ""
}

// provider adds the instance a registration names and the edge to it,
// verified only when the instance's inventory holds the registration
// (portal:D4:R2).
func (b *builder) provider(reg string, r *readmodel.RegistrationView, l *ProviderLookup) {
	var n Node
	switch {
	case l != nil && l.Access == health.AccessOK && l.Instance != nil:
		n = instanceNode(l.Instance.InstanceItem)
	default:
		n = Node{
			ID:    instanceID(r.Provider.Namespace, r.Provider.Name),
			Kind:  KindInstance,
			Label: r.Provider.Namespace + "/" + r.Provider.Name,
			Ref:   refOf(r.Provider),
		}
		switch {
		case l == nil:
			// Not looked up: no access to state, and none guessed.
		case l.Access == health.AccessOK:
			n.Access = health.AccessOK
			n.Missing = true
		default:
			n.Access = l.Access
		}
	}
	b.add(n, colProvider)
	e := b.edge(EdgeProvidedBy, reg, n.ID)
	verified, reason := verifyProvider(r.Name, l)
	e.Verified = &verified
	e.Reason = reason
}

func verifyProvider(registration string, l *ProviderLookup) (verified bool, reason string) {
	switch {
	case l == nil:
		return false, ReasonProviderNotLookedUp
	case l.Access != health.AccessOK:
		return false, ReasonProviderUnreadable
	case l.Instance == nil:
		return false, ReasonProviderNotFound
	}
	for i := range l.Instance.Components {
		for j := range l.Instance.Components[i].Objects {
			if o := &l.Instance.Components[i].Objects[j]; o.Ref.Group == opmGroup && o.Ref.Kind == kindTransformer && o.Ref.Name == registration {
				return true, ""
			}
		}
	}
	return false, ReasonNotInProviderInventory
}
