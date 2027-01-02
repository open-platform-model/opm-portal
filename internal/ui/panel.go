package ui

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// panelContext is the page that the details stand on.
type panelContext struct {
	owner ownerKind
	base  string
	// self is the app that the page is about, for the facts of its own node.
	self *ownerView
	// bare leaves out the facts that need a read of the object.
	bare bool
}

// nodePanel is what the details say about one node: what the graph document
// has for it, and the facts of its object.
type nodePanel struct {
	Missing   bool
	ID        string
	Kind      string
	Ref       *v1.ObjectRef
	Locked    bool
	Health    *v1.GraphHealth
	Reconcile *v1.Reconcile
	Group     *v1.GraphGroup
	Replicas  *int64
	// Unread: the Pods below it could not be read.
	Unread     bool
	ScaledDown int
	// Bad says that the object is not well, and Message is why.
	Bad     bool
	Message string
	// Root is true for the node of the app itself.
	Root bool
	// Keep: OPM never deletes the object.
	Keep bool
	// Prunes says what the value of "Prunes" means for the app, empty without
	// one.
	Prunes string
	// Component is true for a component, which is no object of Kubernetes;
	// Renders names what it renders.
	Component bool
	Renders   []string
	// Facts are the facts of the object, or those of the app. FactsUnread says
	// that the object could not be read.
	Facts       []fact
	FactsUnread bool
	// Kinds are the kinds in a family of components, Reg the claim of a
	// registration and Src the source of a package.
	Kinds []v1.GraphKindCount
	Reg   *regPanel
	Src   *srcPanel
}

// regPanel is the claim of a registration: the words of the controller, which
// the read API serves in local mode only, and the catalog.
type regPanel struct {
	Reason      string
	Message     string
	ActiveBy    string
	CatalogText string
	CatalogHref string
	ProviderRef string
	Role        string
}

// srcPanel is a package source node's panel: the readiness the controller
// reads, and a sentence for the states that are not a reading.
type srcPanel struct {
	Reason   string
	Message  string
	Revision string
	Sentence string
}

// The words of the panel variants.
const (
	regRole      = "Claims a catalog for this provider; the controller decides whether it is accepted and active."
	srcNotServed = "The cluster does not serve this kind. Install Flux source-controller, or point the package at a source kind the cluster has."
	srcUnsupport = "The controller reads only OCIRepository, GitRepository and Bucket."
)

// notRecorded is the text of a fact the object does not record, on the panel and on the
// Catalog page.
const notRecorded = "not recorded"

// panel tells of the node id in g, or that it is not there.
func (h *Handler) panel(r *http.Request, g *v1.Graph, id string, ctx panelContext) *nodePanel {
	n := findNode(g, id)
	if n == nil {
		return &nodePanel{Missing: true, ID: id}
	}
	p := &nodePanel{
		ID: n.ID, Kind: firstOf(kindText[n.Kind], "Unknown kind"), Ref: n.Ref,
		Locked: n.Access != "" && n.Access != v1.AccessOK,
		Health: n.Health, Reconcile: n.Reconcile, Group: n.Group, Replicas: n.Replicas,
		Unread: n.ChildrenUnread, ScaledDown: n.HiddenScaledDown,
	}
	if p.Locked {
		return p
	}
	if n.Health != nil {
		p.Message, p.Bad = n.Health.Message, badHealth(n.Health.State)
	}
	p.Keep, p.Component = n.Keep, n.Kind == kindComponent
	if p.Component {
		p.Renders = rendersOf(g, n.ID)
	}
	p.Root = isOwnerNode(n, ctx)
	switch {
	case p.Root:
		p.Facts, p.Prunes = ownerFacts(ctx.self), prunesMeaning(ctx.self)
	case !ctx.bare:
		p.Facts, p.FactsUnread = h.objectFacts(r, n, ctx)
	}
	switch {
	case n.Group != nil && n.Group.Kind == groupConfiguration:
		p.Kinds = n.Group.ObjectKinds
	case n.Registration != nil:
		p.Reg = registrationPanel(n)
	case n.Kind == kindSource && n.SourceState != nil:
		p.Src = sourcePanel(n.SourceState)
	}
	return p
}

// isOwnerNode reports whether n is the node of the owner the page is about.
func isOwnerNode(n *v1.GraphNode, ctx panelContext) bool {
	return n.Ref != nil && (n.Kind == instanceKind.Topic || n.Kind == packageKind.Topic) &&
		ctx.base != "" && ctx.owner.base(n.Ref.Namespace, n.Ref.Name) == ctx.base
}

// rendersOf lists the kinds and names a component node renders: the targets
// of its outgoing edges that stand for an object.
func rendersOf(g *v1.Graph, id string) []string {
	var out []string
	for i := range g.Edges {
		e := &g.Edges[i]
		if e.From != id {
			continue
		}
		if t := findNode(g, e.To); t != nil && t.Ref != nil {
			out = append(out, t.Ref.Kind+" "+t.Ref.Name)
		}
	}
	return out
}

// ownerFacts are the facts of the app itself: what it is made from, and who
// manages it.
func ownerFacts(v *ownerView) []fact {
	if v == nil {
		return nil
	}
	var out []fact
	account, managed := "", managedBy(ownerController)
	switch {
	case v.Instance != nil:
		out = appendFact(out, "Module", v.Instance.Module.Path, true)
		out = appendFact(out, "Version", v.Instance.Module.Version, false)
		out = append(out, inventoryFacts(v.Instance)...)
		account, managed = v.Instance.ServiceAccountName, managedBy(v.Instance.Owner)
	case v.Package != nil:
		out = appendFact(out, "Source", sourceText(v.Package), true)
		out = appendFact(out, "Path", v.Package.Path, true)
		out = appendFact(out, "Interval", intervalText(v.Package), false)
		rev := notRecorded
		if v.Package.SourceArtifact != nil && v.Package.SourceArtifact.Revision != "" {
			rev = v.Package.SourceArtifact.Revision
		}
		out = append(out, fact{Label: "Revision", Value: rev, Mono: v.Package.SourceArtifact != nil})
		account = v.Package.ServiceAccountName
	}
	out = append(out, fact{Label: "Managed by", Value: managed, Mono: true})
	return append(out, fact{Label: "Applied as", Value: firstOf(account, ownAccount), Mono: account != ""})
}

// prunesMeaning says what the value of "Prunes" means: whether the objects are
// deleted with the app, and what stays all the same. The mark that keeps one
// object is known only to a controller that reports its decision.
func prunesMeaning(v *ownerView) string {
	if v == nil {
		return ""
	}
	var spec *bool
	var decided *v1.EffectivePrune
	switch {
	case v.Instance != nil:
		decided = v.Instance.EffectivePrune
	case v.Package != nil:
		spec, decided = v.Package.Prune, v.Package.EffectivePrune
	}
	if decided != nil {
		spec = &decided.Value
	}
	if spec == nil {
		return ""
	}
	if !*spec {
		return "Prunes is no: when the app is deleted, its objects stay, and so do those that a new version no longer has."
	}
	out := "Prunes is yes: OPM deletes the objects of the app with it, and those that a new version no longer has."
	out += " Volumes stay unless spec.dataPolicy is Delete. Namespaces and CRDs always stay"
	if decided != nil {
		out += ", and so does an object with the annotation " + keepAnnotation
	}
	return out + "."
}

// keepAnnotation marks an object that OPM never deletes.
const keepAnnotation = "opmodel.dev/keep"

// ownAccount stands for an app that names no ServiceAccount.
const ownAccount = "the controller's own ServiceAccount"

// sourceText names the source of a package, in its own namespace when it
// names none.
func sourceText(p *v1.Package) string {
	return p.Source.Kind + " " + firstOf(p.Source.Namespace, p.Ref.Namespace) + "/" + p.Source.Name
}

// intervalText is how often the controller looks at the source, empty where
// the package does not say it.
func intervalText(p *v1.Package) string {
	if p.Interval == "" {
		return ""
	}
	return "every " + humanInterval(p.Interval)
}

// inventoryFacts are the two facts of an instance's inventory: its object
// count, shown when the count is above zero or a revision is served, and the
// revision the controller recorded, shown only when the API serves one.
// Nothing is drawn for an instance that recorded no inventory (portal:D17).
func inventoryFacts(in *v1.Instance) []fact {
	var out []fact
	if in.InventoryCount > 0 || in.InventoryRevision > 0 {
		n := int(in.InventoryCount)
		out = append(out, fact{Label: "Inventory", Value: fmt.Sprintf("%d %s", n, plural(n, "object", "objects"))})
	}
	if in.InventoryRevision > 0 {
		out = append(out, fact{Label: "Inventory revision", Value: strconv.FormatInt(in.InventoryRevision, 10)})
	}
	return out
}

// registrationPanel tells of a claim in the words of the controller, never in
// a verdict of the portal.
func registrationPanel(n *v1.GraphNode) *regPanel {
	r := n.Registration
	out := &regPanel{
		Reason: r.Reason, Message: r.Message, Role: regRole,
		CatalogText: strings.TrimSpace(r.Catalog + " " + r.Version), CatalogHref: catalogHref(r.Catalog),
		ProviderRef: "The controller has not judged spec.providerRef yet.",
	}
	switch {
	case r.Verdict == verdictAccepted:
		out.ProviderRef = "spec.providerRef names it: the controller accepted the claim."
		if !r.Active {
			out.ActiveBy = firstOf(r.ActiveMessage, r.ActiveReason)
		}
	case r.Verdict == verdictRefused && r.Reason == "ProviderMismatch":
		out.ProviderRef = "spec.providerRef does not name it: the controller refused the claim."
	}
	return out
}

// sourcePanel is a package source's panel: the Ready condition's reason and
// message and the artifact revision, cut when the read API served them.
func sourcePanel(s *v1.SourceState) *srcPanel {
	out := &srcPanel{Reason: s.Reason, Message: s.Message, Revision: s.Revision}
	switch s.State {
	case "kindNotServed":
		out.Sentence = srcNotServed
	case "unsupportedKind":
		out.Sentence = srcUnsupport
	case "noArtifact":
		out.Sentence = "The source is ready but has published no artifact yet."
	}
	return out
}

// sourceNode is the source of a package in its graph, when it names an object.
func sourceNode(g *v1.Graph) *v1.GraphNode {
	for i := range g.Nodes {
		if g.Nodes[i].Kind == kindSource {
			if g.Nodes[i].Ref == nil {
				return nil
			}
			return &g.Nodes[i]
		}
	}
	return nil
}
