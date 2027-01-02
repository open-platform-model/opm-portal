package v1alpha1

import "time"

// APIVersion is the apiVersion every document carries.
const APIVersion = "portal.opmodel.dev/v1alpha1"

// Document kinds.
const (
	KindInstanceList = "InstanceList"
	KindInstance     = "Instance"
	KindPackageList  = "PackageList"
	KindPackage      = "Package"
	KindPlatform     = "Platform"
	KindEventList    = "EventList"
	KindGraph        = "Graph"
	KindRemoved      = "Removed"
	KindObject       = "Object"
	KindCluster      = "Cluster"
)

// Access values: how reading an object or a list went for the caller.
const (
	AccessOK          = "ok"
	AccessForbidden   = "forbidden"
	AccessNotReadable = "notReadable"
	AccessWithheld    = "withheld"
)

// Cluster sources: where the reader's client configuration came from.
const (
	SourceKubeconfig = "kubeconfig"
	SourceInCluster  = "in-cluster"
)

// TypeMeta names a document's version and kind.
type TypeMeta struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
}

// ObjectRef names one Kubernetes object.
type ObjectRef struct {
	Group     string `json:"group,omitempty"`
	Version   string `json:"version,omitempty"`
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

// Module is the module an instance was rendered from.
type Module struct {
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
}

// Condition is one status condition as the controller wrote it. Its message is
// the controller's text, unchanged.
type Condition struct {
	Type               string     `json:"type"`
	Status             string     `json:"status"`
	Reason             string     `json:"reason,omitempty"`
	Message            string     `json:"message,omitempty"`
	LastTransitionTime *time.Time `json:"lastTransitionTime,omitempty"`
	ObservedGeneration int64      `json:"observedGeneration,omitempty"`
	// Tone is how the condition reads for its type: normal, abnormal,
	// progressing, informational or unknown. Status alone does not say it:
	// Stalled=True is a fault and ContractsFulfilled=False is information.
	Tone string `json:"tone"`
	// Title, Meaning and NextStep are the portal's explanation of Reason,
	// absent for a reason the portal does not know. Title is the failure in a
	// few words, and a reason that is no failure has none.
	Title    string `json:"title,omitempty"`
	Meaning  string `json:"meaning,omitempty"`
	NextStep string `json:"nextStep,omitempty"`
}

// Reconcile is what the controller says it applied: Applied, Reconciling,
// Failed, Stalled, Suspended, ManagedExternally or Unknown. Applied means
// every apply succeeded, never that the workload is healthy; Health is the
// other axis.
type Reconcile struct {
	State   string     `json:"state"`
	Reason  string     `json:"reason,omitempty"`
	Message string     `json:"message,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	// Retrying is set on a Failed state the controller is still retrying.
	Retrying bool `json:"retrying,omitempty"`
	// Notes are informational conditions shown beside the state; they never
	// change it.
	Notes []Condition `json:"notes,omitempty"`
}

// HealthCounts tallies the objects a health summary counted, by state and by
// access.
type HealthCounts struct {
	Healthy     int `json:"healthy"`
	Progressing int `json:"progressing"`
	Degraded    int `json:"degraded"`
	Missing     int `json:"missing"`
	Unknown     int `json:"unknown"`
	Forbidden   int `json:"forbidden"`
	NotReadable int `json:"notReadable"`
	Withheld    int `json:"withheld"`
}

// Health is the portal's workload health of an instance, package or
// component: Healthy, Progressing, Degraded, Missing or Unknown.
type Health struct {
	State  string       `json:"state"`
	Counts HealthCounts `json:"counts"`
	// Partial: an object could not be read and was left out.
	Partial bool `json:"partial"`
	// EvaluatedAt is the oldest evaluation among the counted objects.
	EvaluatedAt *time.Time `json:"evaluatedAt,omitempty"`
	// Live is false when a counted object is refreshed by polling.
	Live bool `json:"live"`
	// Flapping: a counted object has a container that crashes again and
	// again. It can be up at this moment. Absent otherwise.
	Flapping bool `json:"flapping,omitempty"`
}

// ObjectHealth is one object's health and why.
type ObjectHealth struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Title is the reason in a few words, absent for one the portal does not
	// know.
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
	// NextStep is what a person can do about the reason, absent where the
	// portal knows nothing to do.
	NextStep string `json:"nextStep,omitempty"`
	// Flapping: a container of it crashes again and again, and can be up at
	// this moment. Absent otherwise.
	Flapping bool `json:"flapping,omitempty"`
}

// Digests are the digests of one apply.
type Digests struct {
	Source string `json:"source,omitempty"`
	Config string `json:"config,omitempty"`
	Render string `json:"render,omitempty"`
}

// HistoryEntry is one entry of the controller's status history, newest
// first.
type HistoryEntry struct {
	Action string `json:"action"`
	Phase  string `json:"phase,omitempty"`
	// Outcome is Succeeded for an entry the controller wrote with phase
	// complete, Failed for one with no phase and a message, and Unknown
	// otherwise. It is decided before any omission of the message.
	Outcome         string     `json:"outcome"`
	Sequence        int64      `json:"sequence"`
	StartedAt       *time.Time `json:"startedAt,omitempty"`
	FinishedAt      *time.Time `json:"finishedAt,omitempty"`
	Message         string     `json:"message,omitempty"`
	InventoryCount  int64      `json:"inventoryCount"`
	InventoryDigest string     `json:"inventoryDigest,omitempty"`
	Digests         Digests    `json:"digests"`
}

// Component is one component of an inventory with its objects.
type Component struct {
	Name    string            `json:"name"`
	Health  Health            `json:"health"`
	Objects []InventoryObject `json:"objects"`
}

// InventoryObject is one inventory entry as the caller may see it. One the
// caller may not read carries its reference and access only.
type InventoryObject struct {
	Ref    ObjectRef     `json:"ref"`
	Access string        `json:"access"`
	Health *ObjectHealth `json:"health,omitempty"`
	// Keep: the object stays in the cluster when its app goes; absent
	// otherwise.
	Keep bool `json:"keep,omitempty"`
	// ChildrenUnread: the Pods below this workload could not be read, so its
	// health is the status rules alone.
	ChildrenUnread bool       `json:"childrenUnread,omitempty"`
	EvaluatedAt    *time.Time `json:"evaluatedAt,omitempty"`
	// Live is false when the object is polled rather than watched.
	Live bool `json:"live"`
	// Children are the ReplicaSets, Pods and Jobs below the object.
	Children []RuntimeChild `json:"children,omitempty"`
}

// RuntimeChild is a ReplicaSet, Pod or Job below an inventory object.
type RuntimeChild struct {
	Ref ObjectRef `json:"ref"`
	// Owner is the child's controller.
	Owner  ObjectRef    `json:"owner"`
	Health ObjectHealth `json:"health"`
	// Replicas is a ReplicaSet's desired replica count.
	Replicas *int64 `json:"replicas,omitempty"`
	// Containers are a Pod's init containers, then its containers, by name:
	// the names its log topics take.
	Containers []string `json:"containers,omitempty"`
}

// InstanceSummary is one ModuleInstance in a list.
type InstanceSummary struct {
	Ref    ObjectRef `json:"ref"`
	UID    string    `json:"uid,omitempty"`
	Module Module    `json:"module"`
	// Owner is controller or cli; a cli instance's reconcile state is
	// ManagedExternally. A spec.owner value the portal does not know is
	// served as written.
	Owner string `json:"owner"`
	// Prune is spec.prune as written; absent when the instance does not set
	// it, never a default.
	Prune *bool `json:"prune,omitempty"`
	// EffectivePrune is the prune decision the controller reports; absent
	// when it reports none, and for an instance the CLI owns.
	EffectivePrune *EffectivePrune `json:"effectivePrune,omitempty"`
	// Suspended is spec.suspend as written: true, or absent.
	Suspended      bool      `json:"suspended,omitempty"`
	Reconcile      Reconcile `json:"reconcile"`
	Health         Health    `json:"health"`
	InventoryCount int64     `json:"inventoryCount"`
	// InventoryRevision is the controller's status.inventory.revision: the
	// count of successful applies that wrote an inventory, starting at 1.
	// Absent when the controller recorded none.
	InventoryRevision int64      `json:"inventoryRevision,omitempty"`
	LastAppliedAt     *time.Time `json:"lastAppliedAt,omitempty"`
	// RenderContracts are every contract the instance's render used, most
	// fulfilled by the catalog itself; they are not the provider contracts
	// it demands.
	RenderContracts []string `json:"renderContracts"`
	// ProviderOf are the TransformerRegistrations the instance's inventory
	// holds; absent when it holds none.
	ProviderOf []ProviderClaim `json:"providerOf,omitempty"`
}

// ProviderClaim is one TransformerRegistration an instance's or package's
// inventory holds, with the controller's standing when the caller may read
// it. A claim the caller may not read carries its name and access only.
type ProviderClaim struct {
	Registration string `json:"registration"`
	// Access is ok, forbidden or notReadable.
	Access   string `json:"access"`
	Accepted bool   `json:"accepted,omitempty"`
	Active   bool   `json:"active,omitempty"`
	Verdict  string `json:"verdict,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// ProviderRefMatches is set only when Access is ok and the registration
	// was read: true when the owner is a ModuleInstance and the
	// registration's spec.providerRef names its namespace and name. Always
	// false for a ModulePackage, since the reference names a ModuleInstance.
	// Absent for a registration the inventory names but the cluster does
	// not hold.
	ProviderRefMatches *bool `json:"providerRefMatches,omitempty"`
}

// InstanceList is the instances the caller may list. Access is forbidden,
// with no items, when the caller may not list them in the scope asked.
type InstanceList struct {
	TypeMeta
	Access string            `json:"access"`
	Items  []InstanceSummary `json:"items"`
}

// Instance is one ModuleInstance with its inventory grouped by component.
type Instance struct {
	TypeMeta
	InstanceSummary
	ServiceAccountName string         `json:"serviceAccountName,omitempty"`
	Conditions         []Condition    `json:"conditions"`
	History            []HistoryEntry `json:"history"`
	LastApplied        Digests        `json:"lastApplied"`
	Components         []Component    `json:"components"`
	// Revisions are the versions that status.revisions records, newest
	// first; absent when it records none.
	Revisions []Revision `json:"revisions,omitempty"`
}

// The values of Revision.Restore the portal knows. Any other is served as the
// controller wrote it.
const (
	RestoreExact         = "Exact"
	RestorePackageFields = "PackageFields"
	RestoreLocalModule   = "LocalModule"
	RestoreTooLarge      = "TooLarge"
)

// Revision is one version of an app that was applied. It never
// carries the settings of that version.
type Revision struct {
	Revision  int64      `json:"revision"`
	Module    Module     `json:"module"`
	AppliedAt *time.Time `json:"appliedAt,omitempty"`
	// HealthyAt is when the version was first healthy; absent when it never
	// was.
	HealthyAt *time.Time `json:"healthyAt,omitempty"`
	// RestoredFrom is the version this one brought back.
	RestoredFrom int64 `json:"restoredFrom,omitempty"`
	// Restore is the controller's word for what a restore brings back, as it
	// wrote it.
	Restore string `json:"restore,omitempty"`
	// PackageFields names the fields a package set that a restore leaves
	// out. Absent in-cluster.
	PackageFields []string `json:"packageFields,omitempty"`
}

// SourceRef is the source a ModulePackage reads.
type SourceRef struct {
	APIVersion string `json:"apiVersion,omitempty"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
}

// SourceArtifact is what a ModulePackage's last reconcile fetched.
type SourceArtifact struct {
	Revision string `json:"revision,omitempty"`
	Digest   string `json:"digest,omitempty"`
}

// The values of EffectivePrune.From the portal knows. Any other is served as
// the controller wrote it.
const (
	PruneFromSpec      = "Spec"
	PruneFromNamespace = "Namespace"
	PruneFromDefault   = "Default"
)

// EffectivePrune is status.prune of a ModulePackage or a ModuleInstance: the
// value that counts, and what decided it.
type EffectivePrune struct {
	Value bool   `json:"value"`
	From  string `json:"from"`
	// Message is the controller's sentence about a value of the namespace's
	// annotation that is not allowed. Absent when it wrote none, and
	// in-cluster.
	Message string `json:"message,omitempty"`
}

// PackageSummary is one ModulePackage in a list.
type PackageSummary struct {
	Ref    ObjectRef `json:"ref"`
	UID    string    `json:"uid,omitempty"`
	Source SourceRef `json:"source"`
	// Interval is spec.interval as written; absent when the package sets
	// none.
	Interval string `json:"interval,omitempty"`
	// SourceArtifact is the revision and digest the controller recorded in
	// status.source; absent when it recorded none.
	SourceArtifact *SourceArtifact `json:"sourceArtifact,omitempty"`
	// DependsOn are the packages spec.dependsOn names; an absent namespace
	// is the package's own.
	DependsOn []ObjectRef `json:"dependsOn,omitempty"`
	Path      string      `json:"path,omitempty"`
	// Prune is spec.prune as written; absent when the package does not set
	// it, never a default.
	Prune *bool `json:"prune,omitempty"`
	// EffectivePrune is the prune decision the controller reports; absent
	// when it reports none.
	EffectivePrune *EffectivePrune `json:"effectivePrune,omitempty"`
	// Suspended is spec.suspend as written: true, or absent.
	Suspended      bool       `json:"suspended,omitempty"`
	Reconcile      Reconcile  `json:"reconcile"`
	Health         Health     `json:"health"`
	InventoryCount int64      `json:"inventoryCount"`
	LastAppliedAt  *time.Time `json:"lastAppliedAt,omitempty"`
	// ProviderOf are the TransformerRegistrations the package's inventory
	// holds; absent when it holds none.
	ProviderOf []ProviderClaim `json:"providerOf,omitempty"`
}

// PackageList is the packages the caller may list.
type PackageList struct {
	TypeMeta
	Access string           `json:"access"`
	Items  []PackageSummary `json:"items"`
}

// Package is one ModulePackage with its inventory.
type Package struct {
	TypeMeta
	PackageSummary
	// ServiceAccountName is the ServiceAccount the controller applies the
	// package's objects as; absent means the controller's own.
	ServiceAccountName string         `json:"serviceAccountName,omitempty"`
	Conditions         []Condition    `json:"conditions"`
	History            []HistoryEntry `json:"history"`
	LastApplied        Digests        `json:"lastApplied"`
	Components         []Component    `json:"components"`
	// SourceState is the package's Flux source as the caller read it; absent
	// when the package names none.
	SourceState *SourceState `json:"sourceState,omitempty"`
}

// SourceState is a package's Flux source (OCIRepository, GitRepository or
// Bucket) as the caller read it, with get only. Access is ok, forbidden (the
// caller's get was refused, or the reference is malformed) or notReadable. State is absent unless Access is ok: ready, notReady,
// noArtifact (the Ready condition is True and the source has no artifact),
// unknown, notFound, kindNotServed or unsupportedKind. Reason, Message and
// Revision are the Ready condition's reason and message and the artifact's
// revision as source-controller wrote them, cut to 256, 1024 and 256
// Unicode code points, with an ellipsis ending a cut value. The artifact's
// URL is never served.
type SourceState struct {
	Access   string `json:"access"`
	State    string `json:"state,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Message  string `json:"message,omitempty"`
	Revision string `json:"revision,omitempty"`
}

// Subscription is one catalog the Platform's spec subscribes to.
type Subscription struct {
	Catalog string `json:"catalog"`
	Version string `json:"version,omitempty"`
	Enable  *bool  `json:"enable,omitempty"`
}

// Catalog is one entry of the Platform's resolved registry.
type Catalog struct {
	Catalog string `json:"catalog"`
	Version string `json:"version,omitempty"`
	Enabled bool   `json:"enabled"`
	// Source is Subscription or Registration.
	Source string `json:"source,omitempty"`
	// Claimants are the readable registrations that claim the catalog,
	// whatever their verdict.
	Claimants []string `json:"claimants"`
	// ContributedBy is the accepted, active registration the registry's
	// contribution is joined to, when the source is Registration.
	ContributedBy string `json:"contributedBy,omitempty"`
}

// Registration is one TransformerRegistration: whether it was accepted and
// whether it is active are two values; Verdict is Accepted, Refused,
// Pending, RemovalBlocked or Unknown.
type Registration struct {
	Name          string     `json:"name"`
	Catalog       string     `json:"catalog"`
	Version       string     `json:"version,omitempty"`
	Provides      []string   `json:"provides,omitempty"`
	Provider      *ObjectRef `json:"provider,omitempty"`
	Accepted      bool       `json:"accepted"`
	Active        bool       `json:"active"`
	Verdict       string     `json:"verdict"`
	Reason        string     `json:"reason,omitempty"`
	Message       string     `json:"message,omitempty"`
	ActiveReason  string     `json:"activeReason,omitempty"`
	ActiveMessage string     `json:"activeMessage,omitempty"`
	Reconcile     Reconcile  `json:"reconcile"`
	// Conditions are the registration's own status conditions.
	Conditions []Condition `json:"conditions,omitempty"`
	// HeldBy are the ModuleInstances and ModulePackages the caller may read
	// whose inventory holds the registration, whatever their kind.
	HeldBy []ObjectRef `json:"heldBy,omitempty"`
	// HeldByPartial: the caller could not list every instance and package,
	// so HeldBy may lack a holder, even when it is empty.
	HeldByPartial bool `json:"heldByPartial,omitempty"`
}

// Platform is the Platform with its subscriptions, resolved catalogs and
// the registrations the caller may read.
type Platform struct {
	TypeMeta
	Name              string         `json:"name"`
	UID               string         `json:"uid,omitempty"`
	Type              string         `json:"type,omitempty"`
	ControllerVersion string         `json:"controllerVersion,omitempty"`
	Reconcile         Reconcile      `json:"reconcile"`
	Conditions        []Condition    `json:"conditions"`
	Subscriptions     []Subscription `json:"subscriptions"`
	Catalogs          []Catalog      `json:"catalogs"`
	Registrations     []Registration `json:"registrations"`
	// RegistrationsAccess says whether Registrations is all of them.
	RegistrationsAccess string `json:"registrationsAccess"`
}

// Cluster is the connection the portal reads one path cluster with. It
// names the kubeconfig context and its cluster entry, never a server URL, a
// user entry or a credential, and the caller's own username.
type Cluster struct {
	TypeMeta
	// Name is the path cluster.
	Name string `json:"name"`
	// Mode is where the portal runs: local or in-cluster.
	Mode string `json:"mode"`
	// Source is kubeconfig or in-cluster.
	Source string `json:"source"`
	// Context and ClusterEntry are the kubeconfig context and the name of
	// its cluster entry; absent when Source is in-cluster.
	Context      string    `json:"context,omitempty"`
	ClusterEntry string    `json:"clusterEntry,omitempty"`
	ReadingAs    ReadingAs `json:"readingAs"`
	// KubernetesVersion is the API server's gitVersion, read once at start;
	// absent when that read failed.
	KubernetesVersion string `json:"kubernetesVersion,omitempty"`
}

// ReadingAs is the requesting caller's own identity, as the portal reads
// for it.
type ReadingAs struct {
	Username string `json:"username"`
}

// Event is one line of a recent-activity feed: repeats with the same type,
// reason and note folded into one, with a count and the latest time. Events
// expire after about an hour; no state is read from them.
type Event struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
	// Note is the event's note as written, capped at 512 Unicode code
	// points: a longer note ends in an ellipsis after its first 511.
	Note                string     `json:"note,omitempty"`
	ReportingController string     `json:"reportingController,omitempty"`
	Regarding           ObjectRef  `json:"regarding"`
	FieldPath           string     `json:"fieldPath,omitempty"`
	Count               int64      `json:"count"`
	LastSeen            *time.Time `json:"lastSeen,omitempty"`
}

// Event list scopes: what an EventList merges.
const (
	// EventScopeAll is the owner's events merged with those of every object
	// and runtime child its inventory reaches that the caller may read.
	EventScopeAll = "all"
)

// EventList is the recent activity about one object, newest first. For an
// instance or package asked with scope=all it is the activity about the
// owner and everything its inventory reaches, merged.
type EventList struct {
	TypeMeta
	Regarding ObjectRef `json:"regarding"`
	Items     []Event   `json:"items"`
	// Scope is "all" when the list merges the owner's events with those of
	// every object its inventory reaches; absent for one object's feed.
	Scope string `json:"scope,omitempty"`
	// Partial is true when some reached objects were left out: the caller
	// may not read them, may not list events where their events live, or
	// those events could not be listed; or when the caller may not read the
	// runtime children of a workload. Absent otherwise.
	Partial bool `json:"partial,omitempty"`
}

// Graph is a laid-out relationship graph: of an instance, a package or the
// Platform (Scope).
type Graph struct {
	TypeMeta
	Scope  string      `json:"scope"`
	Root   string      `json:"root"`
	Layout GraphLayout `json:"layout"`
	Nodes  []GraphNode `json:"nodes"`
	Edges  []GraphEdge `json:"edges"`
	// Folding is set on a graph by level, which the option components asks for.
	Folding *GraphFolding `json:"folding,omitempty"`
}

// GraphFolding is how much of an app a graph by level shows. Shown counts its
// boxes and Total those with everything open; an open family is no box.
type GraphFolding struct {
	Folds bool `json:"folds"`
	Shown int  `json:"shown"`
	Total int  `json:"total"`
}

// GraphFold is what a component or a family stands for while it is folded:
// how many objects and Pods, and the worst health of each. Claim is the
// verdict of a claim it holds that is not accepted. PodsUnread says that the
// Pods of an object in it could not be read, so Pods leaves them out.
type GraphFold struct {
	Open         bool   `json:"open"`
	Objects      int    `json:"objects"`
	ObjectsState string `json:"objectsState,omitempty"`
	Pods         int    `json:"pods"`
	PodsState    string `json:"podsState,omitempty"`
	PodsUnread   bool   `json:"podsUnread,omitempty"`
	Claim        string `json:"claim,omitempty"`
}

// GraphLayout is the size of a laid-out graph and its columns.
type GraphLayout struct {
	Width      int           `json:"width"`
	Height     int           `json:"height"`
	NodeWidth  int           `json:"nodeWidth"`
	NodeHeight int           `json:"nodeHeight"`
	Columns    []GraphColumn `json:"columns"`
	// Frames stand around the open families of a graph by level.
	Frames []GraphFrame `json:"frames,omitempty"`
}

// GraphFrame is the frame around what the open family Group holds.
type GraphFrame struct {
	Group  string `json:"group"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// GraphColumn is one column of a layout.
type GraphColumn struct {
	Title string `json:"title"`
	X     int    `json:"x"`
	// Width is the width of the column's boxes in a graph by level.
	Width int `json:"width,omitempty"`
}

// GraphHealth is a node's workload health.
type GraphHealth struct {
	State   string `json:"state"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	Partial bool   `json:"partial,omitempty"`
	NotLive bool   `json:"notLive,omitempty"`
	// Flapping: a container at or below the node crashes again and again.
	Flapping bool          `json:"flapping,omitempty"`
	Counts   *HealthCounts `json:"counts,omitempty"`
}

// GraphRegistration is a registration node's claim and standing.
type GraphRegistration struct {
	Catalog       string   `json:"catalog"`
	Version       string   `json:"version,omitempty"`
	Provides      []string `json:"provides,omitempty"`
	Accepted      bool     `json:"accepted"`
	Active        bool     `json:"active"`
	Verdict       string   `json:"verdict"`
	Reason        string   `json:"reason,omitempty"`
	Message       string   `json:"message,omitempty"`
	ActiveReason  string   `json:"activeReason,omitempty"`
	ActiveMessage string   `json:"activeMessage,omitempty"`
}

// GraphCatalog is a catalog node's registry entry.
type GraphCatalog struct {
	Version string `json:"version,omitempty"`
	Enabled bool   `json:"enabled"`
	Source  string `json:"source,omitempty"`
}

// GraphPlatform is what the platform node says beyond its reconcile state.
type GraphPlatform struct {
	Type                string `json:"type,omitempty"`
	ControllerVersion   string `json:"controllerVersion,omitempty"`
	RegistrationsAccess string `json:"registrationsAccess"`
}

// GraphKindCount is a number of nodes of one kind.
type GraphKindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// GraphGroup is what a group node stands in for: configuration, pods or
// more.
type GraphGroup struct {
	Kind string `json:"kind"`
	// Family is a configuration group's kind family: crds, rbac, webhooks or
	// other. A client that does not know one still has the group's kind,
	// members and health.
	Family  string   `json:"family,omitempty"`
	Members []string `json:"members,omitempty"`
	// ObjectKinds counts the inventory objects a configuration group's
	// members hold, by kind, sorted by kind.
	ObjectKinds []GraphKindCount `json:"objectKinds,omitempty"`
	Hidden      []GraphKindCount `json:"hidden,omitempty"`
}

// GraphNode is one node. Ids are stable across restarts and never hold a
// UID. Fields that do not apply to the node's kind are absent.
type GraphNode struct {
	ID    string     `json:"id"`
	Kind  string     `json:"kind"`
	Label string     `json:"label"`
	Ref   *ObjectRef `json:"ref,omitempty"`
	// Access: ok, forbidden or notReadable; absent on nodes that stand for
	// no read.
	Access  string `json:"access,omitempty"`
	Missing bool   `json:"missing,omitempty"`
	// Keep: the object stays in the cluster when its app goes.
	Keep   bool         `json:"keep,omitempty"`
	Health *GraphHealth `json:"health,omitempty"`
	// Reconcile carries state, reason, message and retrying only.
	Reconcile       *Reconcile         `json:"reconcile,omitempty"`
	Owner           string             `json:"owner,omitempty"`
	RenderContracts []string           `json:"renderContracts,omitempty"`
	Version         string             `json:"version,omitempty"`
	Path            string             `json:"path,omitempty"`
	Registration    *GraphRegistration `json:"registration,omitempty"`
	// SourceState is a package source node's state, as on the Package.
	SourceState    *SourceState   `json:"sourceState,omitempty"`
	Catalog        *GraphCatalog  `json:"catalog,omitempty"`
	Platform       *GraphPlatform `json:"platform,omitempty"`
	Group          *GraphGroup    `json:"group,omitempty"`
	MemberOf       string         `json:"memberOf,omitempty"`
	Replicas       *int64         `json:"replicas,omitempty"`
	ChildrenUnread bool           `json:"childrenUnread,omitempty"`
	// EndpointsReady is the ready endpoints the cluster records for a Service:
	// a count, 0 included. Absent when the read was not made or failed, when no
	// EndpointSlice is recorded, and on every node that is not a Service the
	// caller may read.
	EndpointsReady *int64 `json:"endpointsReady,omitempty"`
	// EndpointsUnread is true when the ready endpoints of a Service could not
	// be read: the caller or the portal may not list its EndpointSlices, or the
	// list failed. Never present with EndpointsReady.
	EndpointsUnread  bool `json:"endpointsUnread,omitempty"`
	HiddenScaledDown int  `json:"hiddenScaledDown,omitempty"`
	// Fold and Height belong to a graph by level: what a component or a family
	// stands for, on each that can fold, and the height of the box.
	Fold   *GraphFold `json:"fold,omitempty"`
	Height int        `json:"height,omitempty"`
	Column int        `json:"column"`
	Row    int        `json:"row"`
	X      int        `json:"x"`
	Y      int        `json:"y"`
}

// GraphPoint is a position in a layout.
type GraphPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// GraphEdge is one edge, with the field it was drawn from. Verified is set
// on an edge a second source can confirm, false with Reason when it does
// not. Route holds four points, the corners of the elbow the edge is
// drawn as.
type GraphEdge struct {
	ID       string       `json:"id"`
	Kind     string       `json:"kind"`
	From     string       `json:"from"`
	To       string       `json:"to"`
	Source   string       `json:"source"`
	Verified *bool        `json:"verified,omitempty"`
	Reason   string       `json:"reason,omitempty"`
	Route    []GraphPoint `json:"route"`
}

// Object is one object an inventory reaches, as the cluster serves it,
// without managed fields, the last-applied annotation or, on a
// ModuleInstance or ModulePackage, spec.values and the values of each entry
// of status.revisions. It is the only document that carries a raw object; a
// YAML view renders it.
type Object struct {
	TypeMeta
	Ref    ObjectRef      `json:"ref"`
	Object map[string]any `json:"object"`
}

// TopicChange adds topics to an open stream and removes topics from it.
type TopicChange struct {
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

// Removed says a followed object does not exist: it was deleted, or was
// not there when the stream's snapshot was taken.
type Removed struct {
	TypeMeta
	Ref ObjectRef `json:"ref"`
}

// Problem codes. The set is open: a client treats an unknown code by its
// HTTP status.
const (
	CodeUnauthenticated     = "unauthenticated"
	CodeForbidden           = "forbidden"
	CodeNotFound            = "not_found"
	CodeBadRequest          = "bad_request"
	CodeMethodNotAllowed    = "method_not_allowed"
	CodeTooManyStreams      = "too_many_streams"
	CodeNotReadableByPortal = "not_readable_by_portal"
	CodeUpstreamUnavailable = "upstream_unavailable"
	ProblemContentType      = "application/problem+json"
	ProblemTypeBlank        = "about:blank"
)

// Problem is an RFC 9457 problem document. Code is the machine-readable
// part.
type Problem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance,omitempty"`
	Code     string `json:"code"`
}
