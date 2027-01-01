package health

// Explanation says what a controller condition reason means and, when a
// person can act on it, what to do next. Title is the failure in a few words;
// a reason that is no failure has none. The text is shown to users as is.
type Explanation struct {
	Title    string
	Meaning  string
	NextStep string
}

// Explain returns the explanation for a controller condition reason. A reason
// the portal does not know returns false; callers show it raw.
func Explain(reason string) (Explanation, bool) {
	e, ok := reasonExplanations[reason]
	return e, ok
}

// reasonNotFound is the health reason of an object that is not there.
const reasonNotFound = "NotFound"

// ObjectWords is the reason of an object's health in a few words, and what a
// person can do about it. Both are empty for a reason the portal does not
// know; callers show that one raw.
func ObjectWords(reason string) (title, nextStep string) {
	if reason == reasonNotFound {
		return "An object is missing from the cluster", ""
	}
	e := reasonExplanations[reason]
	return e.Title, e.NextStep
}

// reasonExplanations holds one row per reason the controller writes into a
// condition, and one per waiting reason that marks a Pod broken. The test suite compares its keys with the controller's reason
// constants.
var reasonExplanations = map[string]Explanation{
	// What the kubelet says of a container that cannot run.
	"ErrImagePull": {
		Title:    "A container image cannot be pulled",
		Meaning:  "The node could not pull the image of a container. It tries again.",
		NextStep: "Check the name and the tag of the image, and that the node may read the registry.",
	},
	"ImagePullBackOff": {
		Title:    "A container image cannot be pulled",
		Meaning:  "The node could not pull the image of a container and waits before it tries again.",
		NextStep: "Check the name and the tag of the image, and that the node may read the registry.",
	},
	"InvalidImageName": {
		Title:    "The name of a container image is not valid",
		Meaning:  "The image of a container has a name that no registry can hold.",
		NextStep: "Correct the name of the image.",
	},
	"CrashLoopBackOff": {
		Title:    "A container starts and crashes again",
		Meaning:  "A container ended again and again, and the node waits before it starts it once more.",
		NextStep: "Read the log of the Pod.",
	},
	"CreateContainerConfigError": {
		Title:    "A container cannot start with its settings",
		Meaning:  "A setting of a container names something that is not there, such as a Secret, a ConfigMap or a key in one.",
		NextStep: "Read the message for what is missing.",
	},

	// Progress and success.
	"Progressing": {
		Meaning: "The controller is working on the latest change.",
	},
	"ReconciliationSucceeded": {
		Meaning: "Every object was applied. This says nothing about whether the workloads run; see Health.",
	},
	"ModuleResolved": {
		Meaning: "The module version was found in the registry.",
	},
	"Suspended": {
		Meaning: "Reconciliation is suspended; the controller applies nothing until it is resumed.",
	},
	"ManagedExternally": {
		Meaning: "The CLI applied this instance; the controller only records it.",
	},
	"DriftDetected": {
		Meaning:  "Some applied objects differ from what the controller applied last.",
		NextStep: "Inspect the drifted objects; the next reconcile reapplies them.",
	},

	// ModuleInstance and ModulePackage failures.
	"ResolutionFailed": {
		Title:    "The module could not be found in the registry",
		Meaning:  "The module could not be resolved from the registry.",
		NextStep: "Check the module path and version, and that the registry is reachable.",
	},
	"RenderFailed": {
		Title:    "The module could not be rendered",
		Meaning:  "The module did not render against the platform.",
		NextStep: "Read the message for the failing value or definition and fix the module or its values.",
	},
	"SkewRefused": {
		Title:    "The module needs a newer catalog",
		Meaning:  "The module needs a newer catalog build than the platform pins, and the platform refuses skew.",
		NextStep: "Raise the platform's catalog version, or use an older module version.",
	},
	"DuplicateIdentities": {
		Title:    "Two objects of the module have the same name",
		Meaning:  "Two or more rendered objects share one Kubernetes identity, so nothing was applied.",
		NextStep: "Remove or rename one of the components the message names.",
	},
	"ApplyFailed": {
		Title:    "The objects could not be applied",
		Meaning:  "Applying the rendered objects failed.",
		NextStep: "Read the message; a Forbidden error usually means the applying ServiceAccount lacks permissions, for example for cluster-scoped objects.",
	},
	"PruneFailed": {
		Title:    "Objects that are no longer used could not be deleted",
		Meaning:  "Objects no longer rendered could not be deleted.",
		NextStep: "Check that the applying ServiceAccount may delete the objects the message names.",
	},
	"ImpersonationFailed": {
		Title:    "The ServiceAccount of the app cannot be used",
		Meaning:  "The controller could not act as the ServiceAccount the spec names.",
		NextStep: "Check that the ServiceAccount exists and that the controller may impersonate it.",
	},
	"DeletionSAMissing": {
		Title:    "The app cannot be deleted without its ServiceAccount",
		Meaning:  "Deletion is blocked: the ServiceAccount needed to prune the objects is gone.",
		NextStep: "Restore the ServiceAccount, set spec.prune to false and delete again, or annotate the object with opm.dev/force-delete-orphan=true to leave the objects behind.",
	},
	"SelfManagementRefused": {
		Title:    "The controller does not manage itself",
		Meaning:  "This instance deploys the controller itself, which the controller never manages.",
		NextStep: "Set spec.owner to cli.",
	},
	"ClaimConflict": {
		Title:    "A PersistentVolumeClaim could not be changed",
		Meaning:  "The API server refused the update of a PersistentVolumeClaim, and the controller does not delete and recreate a claim unless spec.dataPolicy is Delete. Nothing was applied; the controller retries.",
		NextStep: "Resolve the conflict on the claim the message names; the controller retries.",
	},
	"ReconcilePanic": {
		Title:    "The controller had an error of its own",
		Meaning:  "The controller hit an internal error while it reconciled this object, and recorded the attempt as failed.",
		NextStep: "Read the controller log for the panic and report it; the controller retries.",
	},
	"RenderTimedOut": {
		Title:    "Rendering the module took too long",
		Meaning:  "The render did not finish within the controller's render timeout, or an earlier render that did not finish is still running. The controller retries.",
		NextStep: "If it keeps happening, check the module for an expensive or unbounded definition, or raise the controller's render timeout.",
	},
	"DriftCheckForbidden": {
		Title:    "It is not known whether an object was changed",
		Meaning:  "The API server refused the dry run that detects drift for the identity that applies this instance, so whether an object drifted is not known.",
		NextStep: "Grant the applying ServiceAccount the permissions the message names.",
	},
	"PlatformNotReady": {
		Title:    "The Platform is not ready",
		Meaning:  "The Platform is not ready, so nothing can be rendered against it yet.",
		NextStep: "Look at the Platform's status.",
	},
	"DependentsRemain": {
		Title:    "Other apps still need this provider",
		Meaning:  "Removing this provider, or a contract it provides, is refused while instances still demand it.",
		NextStep: "Remove the dependent instances the message names first.",
	},

	// Health of the applied objects, as the controller judges it.
	"RolledOut": {
		Meaning: "Every object of the inventory was read after the apply and judged healthy.",
	},
	"NotRolledOut": {
		Title:    "An object is not ready or not there",
		Meaning:  "An object of the inventory is not healthy yet, or does not exist.",
		NextStep: "Open the objects that are not ready and read their conditions and events.",
	},
	"ProgressDeadlineExceeded": {
		Title:    "A rollout does not finish",
		Meaning:  "A Deployment reports that its rollout stalled past its progress deadline.",
		NextStep: "Open the Deployment's Pods and read their events and logs.",
	},
	"HealthUnknown": {
		Meaning: "The controller could not judge the health: an object could not be read, or the inventory is empty.",
	},

	// ModulePackage.
	"SourceNotReady": {
		Title:    "The source of the package is not ready",
		Meaning:  "The package's source is not ready or does not exist.",
		NextStep: "Check the source object the package names; the controller retries.",
	},
	"FetchFailed": {
		Title:    "The package could not be fetched",
		Meaning:  "The package's artifact could not be fetched.",
		NextStep: "Check the source's artifact URL and that the controller can reach it.",
	},
	"PathNotFound": {
		Title:    "The path of the package does not exist",
		Meaning:  "The path the package names does not exist in the artifact.",
		NextStep: "Fix spec.path.",
	},
	"InstanceFileNotFound": {
		Title:    "The package holds no instance file",
		Meaning:  "The package path holds no instance file.",
		NextStep: "Check that the artifact contains the instance file at spec.path.",
	},
	"UnsupportedKind": {
		Title:    "The package holds a kind that is not deployed",
		Meaning:  "The package holds a kind the controller does not deploy.",
		NextStep: "Package a supported kind.",
	},
	"DependenciesNotReady": {
		Title:    "Another package has to be ready first",
		Meaning:  "A package this one depends on is not ready yet.",
		NextStep: "Look at the packages in spec.dependsOn.",
	},

	// Platform.
	"Generated": {
		Meaning: "The platform module was generated and built.",
	},
	"GenerateFailed": {
		Title:    "The Platform could not be written",
		Meaning:  "The platform module could not be written.",
		NextStep: "Read the message; this is usually a controller storage problem.",
	},
	"BuildFailed": {
		Title:    "The Platform could not be built",
		Meaning:  "The platform module did not build: a catalog did not resolve, or its contracts could not be read.",
		NextStep: "Check the catalog versions in the registry subscriptions and that the registry is reachable.",
	},
	"CoreMajorMismatch": {
		Title:    "A catalog does not fit the controller",
		Meaning:  "A catalog or the platform module is built on another opmodel.dev/core major than the controller, so the controller refuses the platform.",
		NextStep: "Pin a version of the module the message names that is built on the controller's core major, in spec.registry.",
	},
	"ContractCollisions": {
		Title:    "Two catalogs define the same contract",
		Meaning:  "More than one enabled catalog defines the same contract.",
		NextStep: "Disable all but one of the registry entries the message names.",
	},
	"OverSubscribedContracts": {
		Title:    "Two providers offer the same contract",
		Meaning:  "A provider contract is provided by more than one enabled catalog or registration.",
		NextStep: "Disable a competing catalog or remove its registration.",
	},
	"ComparablePredicates": {
		Title:    "Two transformers render the same component",
		Meaning:  "Two transformers would both render the same components.",
		NextStep: "Narrow or withdraw one of the transformers the message names.",
	},
	"UnfulfilledContracts": {
		Meaning: "Some provider contracts have no provider yet. This is normal on a new platform; a module that needs one waits until a provider registers.",
	},
	"ContractsFulfilled": {
		Meaning: "Every provider contract the platform defines has a provider.",
	},
	"NoContractsDefined": {
		Meaning: "The enabled catalogs define no contracts, so nothing was checked.",
	},

	// TransformerRegistration.
	"Accepted": {
		Meaning: "The registration passed every check. Whether it is active is shown separately.",
	},
	"CatalogUnresolved": {
		Title:    "The catalog of the provider could not be found",
		Meaning:  "The registered catalog and version resolve to nothing.",
		NextStep: "Check the catalog path and version, including the version's format, and the registry.",
	},
	"CatalogWrongKind": {
		Title:    "What the provider registered is no catalog",
		Meaning:  "The registered module is not a catalog.",
		NextStep: "Register a catalog module.",
	},
	"ProvidesMismatch": {
		Title:    "The provider lists other contracts than its catalog has",
		Meaning:  "The contracts the registration lists differ from the ones its catalog implements.",
		NextStep: "List exactly the contracts the catalog implements.",
	},
	"ProviderMismatch": {
		Title:    "The claim names another provider",
		Meaning:  "The registration did not come from the provider instance it names.",
		NextStep: "Let the provider module render the registration instead of applying it by hand.",
	},
	"ProviderInventoryPending": {
		Meaning: "The provider instance has not recorded its objects yet; the verdict follows.",
	},
	"BuildIncompatible": {
		Title:    "The catalog of the provider does not fit the Platform",
		Meaning:  "The catalog needs a shared dependency version the platform did not resolve to.",
		NextStep: "Align the catalog with the platform's resolved versions.",
	},
	"ProviderReady": {
		Meaning: "The provider is ready, so the registration is active.",
	},
	"ProviderNotReady": {
		Title:    "The provider is not ready yet",
		Meaning:  "The registration is accepted, and its provider instance is not ready yet.",
		NextStep: "Look at the provider instance's status.",
	},
	"ContractSubscribed": {
		Title:    "The Platform already has one of these contracts",
		Meaning:  "A catalog the platform subscribes to already provides one of these contracts.",
		NextStep: "Remove that subscription from the Platform, or drop the contract from this registration.",
	},
	"ContractClaimed": {
		Title:    "Another provider already offers one of these contracts",
		Meaning:  "Another active registration already provides one of these contracts.",
		NextStep: "Remove the other provider first.",
	},
	"DuplicateClaim": {
		Title:    "Another provider already holds this catalog",
		Meaning:  "Another registration already holds this catalog.",
		NextStep: "Remove the registration the message names, or this one.",
	},
}
