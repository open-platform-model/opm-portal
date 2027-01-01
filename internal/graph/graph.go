package graph

import (
	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
)

// Scope is what a graph is about.
type Scope string

// Scopes.
const (
	ScopeInstance Scope = "instance"
	ScopePackage  Scope = "package"
	ScopePlatform Scope = "platform"
)

// NodeKind is what a node stands for.
type NodeKind string

// Node kinds.
const (
	KindPlatform     NodeKind = "platform"
	KindCatalog      NodeKind = "catalog"
	KindRegistration NodeKind = "registration"
	KindInstance     NodeKind = "instance"
	KindPackage      NodeKind = "package"
	KindModule       NodeKind = "module"
	KindSource       NodeKind = "source"
	KindComponent    NodeKind = "component"
	KindObject       NodeKind = "object"
	KindRuntime      NodeKind = "runtime"
	KindGroup        NodeKind = "group"
)

// GroupKind is what a group node stands in for.
type GroupKind string

// Group kinds.
const (
	// GroupConfiguration: the components of one owner and one Family that
	// hold no workload.
	GroupConfiguration GroupKind = "configuration"
	// GroupPods: the Pods under one parent, when there are more than
	// podGroupThreshold.
	GroupPods GroupKind = "pods"
	// GroupMore: the nodes the node cap dropped.
	GroupMore GroupKind = "more"
)

// Family is the kind family of a configuration group: what its components'
// objects are, by API group.
type Family string

// Families. The set is extensible: a consumer that meets another reads the
// group's kind, members and health alone.
const (
	FamilyCRDs     Family = "crds"
	FamilyRBAC     Family = "rbac"
	FamilyWebhooks Family = "webhooks"
	FamilyOther    Family = "other"
)

// Families lists the families in the order a graph names them.
var Families = []Family{FamilyCRDs, FamilyRBAC, FamilyWebhooks, FamilyOther}

// Label is the family's name as a page prints it.
func (f Family) Label() string {
	switch f {
	case FamilyCRDs:
		return "CRDs"
	case FamilyRBAC:
		return "RBAC"
	case FamilyWebhooks:
		return "Webhook configuration"
	case FamilyOther:
		return "Other configuration"
	}
	return "Other configuration" // a family this version does not know
}

// EdgeKind is the relation an edge draws. Each kind has exactly one source
// of truth, which every edge of the kind names.
type EdgeKind string

// Edge kinds. No kind relates an instance to a contract: the contracts an
// instance's render used are not the provider contracts it demands, so they
// are text on the instance node (portal:D4).
const (
	EdgeResolves     EdgeKind = "resolves"
	EdgeContributes  EdgeKind = "contributes"
	EdgeProvidedBy   EdgeKind = "providedBy"
	EdgeInstantiates EdgeKind = "instantiates"
	EdgeSourcedFrom  EdgeKind = "sourcedFrom"
	EdgeDependsOn    EdgeKind = "dependsOn"
	EdgeHasComponent EdgeKind = "hasComponent"
	EdgeOwns         EdgeKind = "owns"
	EdgeControls     EdgeKind = "controls"
)

// Sources names the one field each edge kind is drawn from.
var Sources = map[EdgeKind]string{
	EdgeResolves:     "Platform status.registry",
	EdgeContributes:  "Platform status.registry entries with source Registration, joined on the spec.catalog and spec.version of an accepted, active TransformerRegistration",
	EdgeProvidedBy:   "TransformerRegistration spec.providerRef, checked against the provider's status.inventory",
	EdgeInstantiates: "ModuleInstance spec.module",
	EdgeSourcedFrom:  "ModulePackage spec.sourceRef",
	EdgeDependsOn:    "ModulePackage spec.dependsOn",
	EdgeHasComponent: "status.inventory entries, by component",
	EdgeOwns:         "status.inventory entries",
	EdgeControls:     "metadata.ownerReferences, controller only",
}

// Reasons an edge from a registration to its provider is unverified.
const (
	ReasonProviderNotFound       = "ProviderNotFound"
	ReasonProviderUnreadable     = "ProviderUnreadable"
	ReasonNotInProviderInventory = "NotInProviderInventory"
	// ReasonProviderNotLookedUp: the caller passed no lookup for the
	// provider, so nothing is known about it.
	ReasonProviderNotLookedUp = "ProviderNotLookedUp"
)

// ReasonForeignNamespace: a dependsOn entry names a package in another
// namespace, which the controller refuses.
const ReasonForeignNamespace = "ForeignNamespace"

// Graph is one graph with its layout.
type Graph struct {
	Scope Scope `json:"scope"`
	// Root is the id of the node the graph is about.
	Root   string `json:"root"`
	Layout Layout `json:"layout"`
	// Nodes are sorted by column, then row.
	Nodes []Node `json:"nodes"`
	// Edges are sorted by id.
	Edges []Edge `json:"edges"`
	// Folding says how much of the app a graph by level draws; nil on any
	// other graph.
	Folding *Folding `json:"folding,omitempty"`
}

// Folding is what a graph by level says about its boxes.
type Folding struct {
	// Folds: the components of the app fold.
	Folds bool `json:"folds"`
	// Shown counts the boxes that are drawn, Total those of the app with
	// everything open. A family that is open does not count, because its
	// components do.
	Shown int `json:"shown"`
	Total int `json:"total"`
}

// Layout is the size of a laid-out graph and its columns.
type Layout struct {
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	NodeWidth  int      `json:"nodeWidth"`
	NodeHeight int      `json:"nodeHeight"`
	Columns    []Column `json:"columns"`
	// Frames are drawn around the open families of a graph by level.
	Frames []Frame `json:"frames,omitempty"`
}

// Column is one column of a layout. Columns that hold no node are left out,
// but for a graph by level, which always has all of its columns.
type Column struct {
	Title string `json:"title"`
	X     int    `json:"x"`
	// Width is the width of the boxes of this column in a graph by level;
	// 0 is NodeWidth.
	Width int `json:"width,omitempty"`
}

// Frame is the rectangle around an open family: its components and what they
// hold.
type Frame struct {
	// Group is the id of the family.
	Group  string `json:"group"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Ref names the Kubernetes object a node stands for.
type Ref struct {
	Group     string `json:"group,omitempty"`
	Version   string `json:"version,omitempty"`
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

// Health is a node's workload health as internal/health computed it.
type Health struct {
	State   health.State `json:"state"`
	Reason  string       `json:"reason,omitempty"`
	Message string       `json:"message,omitempty"`
	// Partial: something below was left out because it could not be read.
	Partial bool `json:"partial,omitempty"`
	// NotLive: something below is refreshed by polling.
	NotLive bool    `json:"notLive,omitempty"`
	Counts  *Counts `json:"counts,omitempty"`
}

// Counts tallies what a summary counted, by health state and by access.
type Counts struct {
	Healthy     int `json:"healthy,omitempty"`
	Progressing int `json:"progressing,omitempty"`
	Degraded    int `json:"degraded,omitempty"`
	Missing     int `json:"missing,omitempty"`
	Unknown     int `json:"unknown,omitempty"`
	Forbidden   int `json:"forbidden,omitempty"`
	NotReadable int `json:"notReadable,omitempty"`
	Withheld    int `json:"withheld,omitempty"`
}

// Applied is a controller object's applied state, never merged with health
// (portal:D3).
type Applied struct {
	State    health.AppliedState `json:"state"`
	Reason   string              `json:"reason,omitempty"`
	Message  string              `json:"message,omitempty"`
	Retrying bool                `json:"retrying,omitempty"`
}

// Registration is a TransformerRegistration's claim and standing:
// acceptance and activation as two values, read from the status fields.
type Registration struct {
	Catalog       string         `json:"catalog"`
	Version       string         `json:"version,omitempty"`
	Provides      []string       `json:"provides,omitempty"`
	Accepted      bool           `json:"accepted"`
	Active        bool           `json:"active"`
	Verdict       health.Verdict `json:"verdict"`
	Reason        string         `json:"reason,omitempty"`
	Message       string         `json:"message,omitempty"`
	ActiveReason  string         `json:"activeReason,omitempty"`
	ActiveMessage string         `json:"activeMessage,omitempty"`
}

// SourceState is a package source node's state as the caller read it: the
// read model's SourceState, already cut for serving.
type SourceState struct {
	// Access says how reading the source went; empty readiness when it
	// was refused or could not be read.
	Access  health.Access             `json:"access"`
	State   readmodel.SourceReadiness `json:"state,omitempty"`
	Reason  string                    `json:"reason,omitempty"`
	Message string                    `json:"message,omitempty"`
	// Revision is status.artifact.revision.
	Revision string `json:"revision,omitempty"`
}

// Catalog is one entry of the Platform's resolved registry.
type Catalog struct {
	Version string `json:"version,omitempty"`
	Enabled bool   `json:"enabled"`
	Source  string `json:"source,omitempty"`
}

// PlatformFacts is what the platform node says beyond its applied state.
type PlatformFacts struct {
	Type              string `json:"type,omitempty"`
	ControllerVersion string `json:"controllerVersion,omitempty"`
	// RegistrationsAccess says whether the registrations shown are all of
	// them.
	RegistrationsAccess health.Access `json:"registrationsAccess"`
}

// Group is what a group node stands in for.
type Group struct {
	Kind GroupKind `json:"kind"`
	// Family is a configuration group's kind family.
	Family Family `json:"family,omitempty"`
	// Members are the labels of what the group holds, sorted.
	Members []string `json:"members,omitempty"`
	// ObjectKinds counts the inventory objects a configuration group's
	// members hold, by kind, sorted by kind: the group's "N objects: K
	// kinds".
	ObjectKinds []KindCount `json:"objectKinds,omitempty"`
	// Hidden counts, for the node-cap summary, the dropped nodes by kind.
	// The summary's Health counts them by state.
	Hidden []KindCount `json:"hidden,omitempty"`
}

// KindCount is a number of nodes of one kind.
type KindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// Node is one node of a graph. Fields that do not apply to its kind are
// empty.
type Node struct {
	ID    string   `json:"id"`
	Kind  NodeKind `json:"kind"`
	Label string   `json:"label"`
	Ref   *Ref     `json:"ref,omitempty"`
	// Access says how reading the object went; empty for nodes that stand
	// for no read (a catalog, a module, a group).
	Access health.Access `json:"access,omitempty"`
	// Missing: the object was read and does not exist.
	Missing bool     `json:"missing,omitempty"`
	Health  *Health  `json:"health,omitempty"`
	Applied *Applied `json:"applied,omitempty"`

	// Owner is an instance's owner: controller, cli, or the spec.owner value
	// as written when the portal does not know it.
	Owner string `json:"owner,omitempty"`
	// RenderContracts are every contract an instance's render used, most
	// fulfilled by the catalog itself: not the provider contracts it
	// demands, so no edge is drawn to them (portal:D4:R3).
	RenderContracts []string `json:"renderContracts,omitempty"`
	// Version is a module's version.
	Version string `json:"version,omitempty"`
	// Path is a package's path inside its source.
	Path         string        `json:"path,omitempty"`
	Registration *Registration `json:"registration,omitempty"`
	// SourceState is a package source node's state; nil on other nodes and
	// when the source was not looked up.
	SourceState *SourceState   `json:"sourceState,omitempty"`
	Catalog     *Catalog       `json:"catalog,omitempty"`
	Platform    *PlatformFacts `json:"platform,omitempty"`
	Group       *Group         `json:"group,omitempty"`
	// MemberOf is the id of the group an expanded member belongs to, so a
	// consumer can collapse it again.
	MemberOf string `json:"memberOf,omitempty"`
	// Fold says what a component or a family that can fold stands for, in a
	// graph by level; nil on every other node.
	Fold *NodeFold `json:"fold,omitempty"`

	// Replicas is a ReplicaSet's desired replica count.
	Replicas *int64 `json:"replicas,omitempty"`
	// ChildrenUnread: the runtime children below this workload could not be
	// read, so its health is the status rules alone.
	ChildrenUnread bool `json:"childrenUnread,omitempty"`
	// EndpointsReady is the ready endpoints the cluster records for a Service,
	// 0 included; nil when the read was not made or failed, or when no slice
	// is recorded. Only a Service node carries it, and never with
	// EndpointsUnread.
	EndpointsReady *int64 `json:"endpointsReady,omitempty"`
	// EndpointsUnread: the ready endpoints of a Service could not be read.
	EndpointsUnread bool `json:"endpointsUnread,omitempty"`
	// HiddenScaledDown counts the ReplicaSets scaled to zero hidden below
	// this node.
	HiddenScaledDown int `json:"hiddenScaledDown,omitempty"`

	Column int `json:"column"`
	Row    int `json:"row"`
	X      int `json:"x"`
	Y      int `json:"y"`
	// Height is the height of this box in a graph by level; 0 is NodeHeight.
	Height int `json:"height,omitempty"`
}

// NodeFold is what a component or a family that can fold says about itself,
// open or not.
type NodeFold struct {
	Open bool `json:"open"`
	// Objects and Pods count what it holds; the two states are the worst
	// health among each, empty when there are none.
	Objects      int          `json:"objects"`
	ObjectsState health.State `json:"objectsState,omitempty"`
	Pods         int          `json:"pods"`
	PodsState    health.State `json:"podsState,omitempty"`
	// Claim is the verdict of a claim it holds that is not accepted.
	Claim health.Verdict `json:"claim,omitempty"`
}

// Edge is one edge of a graph.
type Edge struct {
	ID   string   `json:"id"`
	Kind EdgeKind `json:"kind"`
	From string   `json:"from"`
	To   string   `json:"to"`
	// Source is the field the edge was drawn from (Sources).
	Source string `json:"source"`
	// Verified is set on edges a second source can confirm: true when it
	// does, false with Reason when it does not (portal:D4:R2).
	Verified *bool  `json:"verified,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// Route is an elbow: the start, the two corners at the middle of the
	// gutter, and the end. It is drawn as a horizontal run to the first
	// corner's x, a vertical run to the end's y and a horizontal run to the
	// end.
	Route []Point `json:"route"`
}

// Point is a position in the layout.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Options adjust what a graph shows.
type Options struct {
	// Expand holds the ids of group nodes to show expanded.
	Expand []string
	// ShowScaledDown shows ReplicaSets scaled to zero instead of hiding
	// them behind a count.
	ShowScaledDown bool
	// NodeCap is the most nodes a graph holds; 0 means DefaultNodeCap,
	// and a cap below MinNodeCap is MinNodeCap, room for the root and the
	// summary.
	NodeCap int

	// Components asks for the graph by level and says how its components
	// fold; empty is the graph without levels, where Close, First and Show do
	// nothing.
	Components Components
	// Close holds the ids of components, families and groups of Pods to fold.
	Close []string
	// First holds the ids of components in the order the reader sees them.
	First []string
	// Show is the id of a node whose way is open.
	Show string
}

// Components is how the components of a graph by level fold.
type Components string

// The ways components fold.
const (
	// Fold: an app of more than FewBoxes folds, a smaller one is open.
	Fold Components = "fold"
	// Folded: they fold whatever the size is.
	Folded Components = "folded"
	// Open: they are open whatever the size is.
	Open Components = "open"
)

// FewBoxes is the most boxes an app has that is open completely.
const FewBoxes = 40

// LevelNodeCap is the most boxes a graph by level holds.
const LevelNodeCap = 600

// DefaultNodeCap is the node cap when Options leaves it at zero.
const DefaultNodeCap = 150

// MinNodeCap is the smallest node cap: the root and the summary node.
const MinNodeCap = 2
