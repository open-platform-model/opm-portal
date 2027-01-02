package health

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// controllerConditionReasons is a copy of the reasons opm-controller writes into
// conditions, from internal/status (constants ending in Reason) at
// opm-controller b3fbce38. The controller keeps them in an internal package, so
// they cannot be imported. Update this list with the table.
var controllerConditionReasons = []string{
	"Suspended", "ResolutionFailed", "RenderFailed", "SkewRefused", "DuplicateIdentities",
	"ApplyFailed", "PruneFailed", "ImpersonationFailed", "DeletionSAMissing",
	"ReconciliationSucceeded", "DriftDetected", "ManagedExternally", "SelfManagementRefused",
	"Generated", "GenerateFailed", "BuildFailed", "CoreMajorMismatch",
	"ContractCollisions", "OverSubscribedContracts", "ComparablePredicates",
	"UnfulfilledContracts", "ContractsFulfilled", "NoContractsDefined",
	"SourceNotReady", "FetchFailed", "PathNotFound", "InstanceFileNotFound", "UnsupportedKind",
	"DependenciesNotReady", "PlatformNotReady",
	"Accepted", "CatalogUnresolved", "CatalogWrongKind", "ProvidesMismatch", "ProviderMismatch",
	"ProviderInventoryPending", "BuildIncompatible", "ProviderReady", "ProviderNotReady",
	"ContractSubscribed", "ContractClaimed", "DuplicateClaim", "DependentsRemain",
	"ClaimConflict", "ReconcilePanic", "RenderTimedOut", "DriftCheckForbidden",
	"RolledOut", "NotRolledOut", "ProgressDeadlineExceeded", "HealthUnknown", "JobFailed",
	"DriftUndoGivenUp", "InSync", "WatchForbidden", "DependencyNotHealthy",
	"DiskRefused", "WaitingForRender", "ProviderUpgradeRefused", "ProviderUpgradePending",
	"IdentityChangeUnsettled", "ApplyRefused", "DuplicateOwner", "DeletionInProgress", "DeletionBlocked",
	"NotTakenOver",
}

// controllerConditionTypes are the condition types the controller writes, and
// one that it does not.
var controllerConditionTypes = []string{
	"Ready", "Reconciling", "Stalled", "ModuleResolved", "Drifted", "Healthy", "Active",
	"ContractsFulfilled", "ProviderClaimAccepted", "SomethingNew",
}

// controllerLiteralReasons are condition reasons the controller writes as string
// literals rather than constants: "Progressing" in its MarkReconciling calls
// (internal/reconcile) and "ModuleResolved" in MarkModuleResolved.
var controllerLiteralReasons = []string{"Progressing", "ModuleResolved"}

// controllerEventOnlyReasons are reason constants the controller only uses on
// events, never on a condition; they need no row.
// OrphanedOnDeletion is declared among the condition reasons but is only
// emitted as an event when a deletion orphans its objects. ClaimsKept is the
// event of a prune or a deletion cleanup that left PersistentVolumeClaims in
// the cluster because spec.dataPolicy is not Delete.
var controllerEventOnlyReasons = []string{
	"Applied", "Pruned", "Resumed", "NoOp", "RenderWarning", "OrphanedOnDeletion", "ClaimsKept",
	"DriftUndone", "UnmanagedFieldNotFound", "ProviderForceDeleted", "LeftBehind", "SecretKeysRemoved",
	"FieldsTakenBack", "TaskReplaced", "AdoptedElsewhere", "DeletionUnconfirmed",
	"InvalidNamespaceMark", "InvalidMark",
}

func TestExplain_EveryControllerReasonHasARow(t *testing.T) {
	// Scenario: Controller adds a reason
	// Fails when: a reason in the copied controller lists has no row, or a row names no controller reason, and the suite passes without naming it.
	want := map[string]bool{}
	for _, r := range append(append([]string{}, controllerConditionReasons...), controllerLiteralReasons...) {
		want[r] = true
		e, ok := Explain("Ready", r)
		if !ok {
			t.Errorf("controller reason %q has no explanation", r)
			continue
		}
		if e.Meaning == "" {
			t.Errorf("reason %q has an empty meaning", r)
		}
	}
	// The reasons of a Pod that cannot run are the kubelet's, and the one of a Pod without
	// a node is the scheduler's.
	for r := range brokenWaitingReasons {
		want[r] = true
	}
	want[reasonUnschedulable] = true
	for r := range reasonExplanations {
		if !want[r] {
			t.Errorf("explanation for %q names no reason that the controller or a Pod writes", r)
		}
	}
}

// failures are reasons of a condition or of a Pod that always tell of a
// failure.
var failures = []string{
	// Of an instance or a package.
	"ResolutionFailed", "RenderFailed", "SkewRefused", "DuplicateIdentities", "ApplyFailed", "PruneFailed",
	"ImpersonationFailed", "DeletionSAMissing", "SelfManagementRefused", "ClaimConflict", "ReconcilePanic", "RenderTimedOut",
	"SourceNotReady", "FetchFailed", "PathNotFound", "InstanceFileNotFound", "UnsupportedKind",
	"ProgressDeadlineExceeded", "JobFailed", "DuplicateOwner", "ApplyRefused", "DiskRefused", "IdentityChangeUnsettled",
	"NotTakenOver", "DeletionBlocked", "ProviderUpgradeRefused", "ProviderUpgradePending", "DriftUndoGivenUp",
	// Of the Platform.
	"GenerateFailed", "BuildFailed", "CoreMajorMismatch",
	// Of a claim.
	"CatalogUnresolved", "CatalogWrongKind", "ProvidesMismatch", "ProviderMismatch", "BuildIncompatible", "DuplicateClaim",
	// Of a container that waits.
	"ErrImagePull", "ImagePullBackOff", "CrashLoopBackOff", "CreateContainerConfigError", "InvalidImageName",
	// Of a Pod without a node.
	"Unschedulable",
}

// TestExplain_AFailureHasATitle: a page that says what is wrong begins with
// one short sentence, so each failure has one: a single line that ends
// without a full stop, and does not repeat the reason.
func TestExplain_AFailureHasATitle(t *testing.T) {
	for _, r := range failures {
		e, ok := Explain("Ready", r)
		switch {
		case !ok:
			t.Errorf("the failure %q has no explanation", r)
		case e.Title == "":
			t.Errorf("the failure %q has no title", r)
		case len(e.Title) > 80 || strings.ContainsAny(e.Title, "\n\r") || strings.HasSuffix(e.Title, "."):
			t.Errorf("the title of %q is no short line without a full stop: %q", r, e.Title)
		case strings.Contains(e.Title, r):
			t.Errorf("the title of %q repeats the reason: %q", r, e.Title)
		}
	}
	for r := range brokenWaitingReasons {
		if !slices.Contains(failures, r) {
			t.Errorf("the reason %q of a broken Pod is not among the failures of this test", r)
		}
	}
}

// TestExplain_TheTitlesThatWereChosen: the sentences that the design wrote.
func TestExplain_TheTitlesThatWereChosen(t *testing.T) {
	for r, want := range map[string]string{
		"ImagePullBackOff": "A container image cannot be pulled",
		"ErrImagePull":     "A container image cannot be pulled",
		"CrashLoopBackOff": "A container starts and crashes again",
		"SourceNotReady":   "The source of the package is not ready",
		"DriftDetected":    "An object was changed by hand",
	} {
		if e, _ := Explain("Ready", r); e.Title != want {
			t.Errorf("the title of %q is %q, want %q", r, e.Title, want)
		}
	}
}

// TestExplain_WhatIsNoFailureHasNoTitle: a title says that something is
// wrong, so what is fine or on its way has none, and a reason that nobody
// knows gets none invented.
func TestExplain_WhatIsNoFailureHasNoTitle(t *testing.T) {
	for _, r := range []string{
		"Progressing", "ReconciliationSucceeded", "ModuleResolved", "Suspended", "ManagedExternally", "RolledOut",
		"Generated", "ContractsFulfilled", "InSync", "DeletionInProgress", "WaitingForRender", "Accepted", "ProviderReady", "SomethingNew", "imagepullbackoff", "",
	} {
		if e, _ := Explain("Ready", r); e.Title != "" {
			t.Errorf("%q is no known failure and has the title %q", r, e.Title)
		}
	}
	if _, ok := Explain("Ready", "SomethingNew"); ok {
		t.Error("a reason that nobody knows is explained")
	}
}

func TestExplain_CoreMajorMismatch(t *testing.T) {
	// Scenario: Platform refused for a core major mismatch
	// Fails when: Explain has no row for CoreMajorMismatch, or its row has an empty meaning or an empty next step.
	e, ok := Explain("Ready", "CoreMajorMismatch")
	if !ok {
		t.Fatal("CoreMajorMismatch has no explanation")
	}
	if e.Meaning == "" {
		t.Error("CoreMajorMismatch has an empty meaning")
	}
	if e.NextStep == "" {
		t.Error("CoreMajorMismatch has an empty next step")
	}
}

func TestExplain_TextCitesNoEnhancement(t *testing.T) {
	citation := regexp.MustCompile(`\b\d{4}:D\d+|\bD\d+\b|enhancement`)
	for r := range reasonExplanations {
		for _, typ := range controllerConditionTypes {
			e, _ := Explain(typ, r)
			if citation.MatchString(e.Title) || citation.MatchString(e.Meaning) || citation.MatchString(e.NextStep) {
				t.Errorf("explanation for %q at %s cites an enhancement", r, typ)
			}
		}
	}
}

func TestExplain_KnownAndUnknown(t *testing.T) {
	e, ok := Explain("Ready", "ProvidesMismatch")
	if !ok || e.Meaning == "" || e.NextStep == "" {
		t.Fatalf("ProvidesMismatch: %+v %v", e, ok)
	}
	for _, typ := range controllerConditionTypes {
		for _, reason := range []string{"SomethingTheControllerNeverWrites", ""} {
			if e, ok := Explain(typ, reason); ok || e != (Explanation{}) {
				t.Errorf("unknown reason %q at %s explained: %+v", reason, typ, e)
			}
		}
	}
}

func TestExplain_UndoingAndWaiting(t *testing.T) {
	// Scenario: Reasons of undoing and waiting
	// Fails when: one of the reasons has no meaning or no next step at the condition that carries it.
	for _, c := range []struct{ typ, reason string }{
		{"Healthy", "JobFailed"},
		{"Drifted", "DriftUndoGivenUp"},
		{"Drifted", "InSync"},
		{"Drifted", "WatchForbidden"},
		{"Ready", "NotTakenOver"},
	} {
		t.Run(c.reason, func(t *testing.T) {
			e, ok := Explain(c.typ, c.reason)
			if !ok || e.Meaning == "" || e.NextStep == "" {
				t.Errorf("%s at %s: %+v, known %v; want a meaning and a next step", c.reason, c.typ, e, ok)
			}
		})
	}
}

func TestExplain_RefusalsHaveANextStep(t *testing.T) {
	// Fails when: a reason after which a person has to act says only what happened.
	for _, reason := range []string{"ApplyRefused", "DuplicateOwner", "DiskRefused", "IdentityChangeUnsettled",
		"DeletionBlocked", "ProviderUpgradeRefused", "ProviderUpgradePending"} {
		if e, _ := Explain("Ready", reason); e.NextStep == "" {
			t.Errorf("%s has no next step", reason)
		}
	}
}

func TestExplain_InSyncNextStepIsAboutUnmanagedFields(t *testing.T) {
	// Fails when: the next step of InSync asks for something else than a look at the
	// annotation lines that name no field. When nothing differs there is nothing else to do.
	e, _ := Explain("Drifted", "InSync")
	if !strings.Contains(e.NextStep, "opmodel.dev/unmanaged-fields") {
		t.Errorf("the next step of InSync does not name opmodel.dev/unmanaged-fields: %q", e.NextStep)
	}
}

func TestExplain_DependencyNotHealthyPerCondition(t *testing.T) {
	// Scenario: A package waits for a healthy dependency
	// Fails when: Reconciling and Ready do not both say that the package waits, or Drifted does not say, in a
	// sentence of its own, that nothing is looked for until the new version is applied.
	at := map[string]Explanation{}
	for _, typ := range []string{"Reconciling", "Ready", "Drifted"} {
		e, ok := Explain(typ, "DependencyNotHealthy")
		if !ok || e.Meaning == "" || e.NextStep == "" {
			t.Errorf("DependencyNotHealthy at %s: %+v, known %v; want a meaning and a next step", typ, e, ok)
		}
		at[typ] = e
	}
	if at["Reconciling"].Meaning != at["Ready"].Meaning {
		t.Errorf("two meanings for one wait:\nReconciling: %q\nReady:       %q", at["Reconciling"].Meaning, at["Ready"].Meaning)
	}
	if !strings.Contains(at["Reconciling"].Meaning, "wait") {
		t.Errorf("the meaning at Reconciling does not say that the package waits: %q", at["Reconciling"].Meaning)
	}
	if at["Drifted"].Meaning == at["Reconciling"].Meaning {
		t.Errorf("Drifted has the meaning of Reconciling: %q", at["Drifted"].Meaning)
	}
	if !strings.Contains(at["Drifted"].Meaning, "until the new version is applied") {
		t.Errorf("the meaning at Drifted does not say until when nothing is looked for: %q", at["Drifted"].Meaning)
	}
}

func TestExplain_DriftIsNotUndoneByItself(t *testing.T) {
	// Scenario: Drift is not undone by itself
	// Fails when: the next step of DriftDetected does not name the setting that decides and the message that
	// names what changed, or still promises that the next reconcile puts the change back.
	e, ok := Explain("Drifted", "DriftDetected")
	if !ok {
		t.Fatal("DriftDetected has no explanation")
	}
	for _, want := range []string{"spec.rollout.driftCorrection", "message"} {
		if !strings.Contains(e.NextStep, want) {
			t.Errorf("the next step lacks %q: %q", want, e.NextStep)
		}
	}
	if strings.Contains(e.NextStep, "next reconcile reapplies") {
		t.Errorf("the next step promises an undo: %q", e.NextStep)
	}
}

func TestExplain_TextHoldsInEveryCase(t *testing.T) {
	// Fails when: a text leads to harm, or claims a cause, a setting or an account that is not there in every
	// case in which the controller writes the reason.
	for _, c := range []struct {
		name, typ, reason string
		want, not         []string
	}{
		{"a CLI instance loses its objects with opm instance delete", "Ready", "DuplicateOwner",
			[]string{"message", "not with opm instance delete"}, []string{"set its spec.prune"}},
		{"a restart is only one cause", "Drifted", "DependencyNotHealthy",
			[]string{"for example"}, []string{"was restarted meanwhile"}},
		{"controller 1.6 has no driftCorrection", "Drifted", "DriftDetected",
			[]string{"With newer controllers, spec.rollout.driftCorrection"}, nil},
		{"a right can be missing while an object differs", "Drifted", "DriftDetected",
			[]string{"list and watch"}, nil},
		{"the controller itself can lack the right", "Drifted", "WatchForbidden",
			[]string{"ServiceAccount", "the controller itself"}, nil},
		{"the Job is not back at once", "Healthy", "JobFailed",
			[]string{"at its next check"}, nil},
		{"an object can be refused or deleted again", "Drifted", "DriftUndoGivenUp",
			[]string{"refused", "deleted"}, nil},
		{"an object that could not be compared was not changed by anybody", "Drifted", "DriftUndoGivenUp",
			[]string{"not compared", "Forbidden", "Invalid"}, []string{"stopped putting that object back"}},
		{"an edit since the last check is not seen yet", "Drifted", "WatchForbidden",
			[]string{"at the last check", "not seen yet"}, []string{"differs now"}},
		{"the card shows only the meaning, so it says what to do", "Drifted", "DriftCheckForbidden",
			[]string{"Give it that right", "admission"}, nil},
		{"Undo puts back and Report does not", "Drifted", "DriftDetected",
			[]string{"with Undo it does", "With Report, or without the setting, it stays"}, nil},
		{"a Job that Kubernetes removes is not created again", "Healthy", "JobFailed",
			[]string{"A Job ended in failure", "ttlSecondsAfterFinished is not created again"}, nil},
		{"the instance can go on or go back", "Ready", "NotTakenOver",
			[]string{"Give the ServiceAccount the right", "spec.owner to cli"}, nil},
		{"the rights to give", "Drifted", "WatchForbidden",
			[]string{"the rights list and watch"}, nil},
		{"how to make the controller try again", "Drifted", "DriftUndoGivenUp",
			[]string{"opmodel.dev/reconcile-requested-at"}, nil},
		{"most often there is nothing to do", "Drifted", "InSync",
			[]string{"Nothing to do, unless"}, nil},
		{"a suspended app gets no change back", "Drifted", "DriftDetected",
			[]string{"While the app is suspended, nothing goes back"}, nil},
		{"a suspended app gets no other change back either", "Drifted", "DriftUndoGivenUp",
			[]string{"unless the app is suspended"}, nil},
		{"what a suspension stops, and how it ends", "Ready", "Suspended",
			[]string{"applies nothing", "puts no change made by hand back", "looks for none", "spec.suspend", "opmodel.dev/suspend"}, nil},
		{"a suspended package holds the one that waits", "Reconciling", "DependencyNotHealthy",
			[]string{"neither of them is suspended"}, nil},
		{"the package waited for can be missing", "Reconciling", "DependencyNotHealthy",
			[]string{"not found", "spec.dependsOn"}, []string{"What is already installed"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := Explain(c.typ, c.reason)
			text := e.Meaning + " " + e.NextStep
			for _, want := range c.want {
				if !strings.Contains(text, want) {
					t.Errorf("%s at %s lacks %q: %q", c.reason, c.typ, want, text)
				}
			}
			for _, not := range c.not {
				if strings.Contains(text, not) {
					t.Errorf("%s at %s still says %q: %q", c.reason, c.typ, not, text)
				}
			}
		})
	}
}

// TestControllerReasonsMatchSource compares the copied lists with the reason
// constants of an opm-controller checkout. It runs only when OPM_CONTROLLER_SRC
// names that checkout, because CI has no sibling repo.
func TestControllerReasonsMatchSource(t *testing.T) {
	root := os.Getenv("OPM_CONTROLLER_SRC")
	if root == "" {
		t.Skip("set OPM_CONTROLLER_SRC to an opm-controller checkout to compare reason constants")
	}
	paths, err := filepath.Glob(filepath.Join(root, "internal", "status", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var source []string
	for _, path := range paths {
		if !strings.HasSuffix(path, "_test.go") {
			source = append(source, reasonConstants(t, path)...)
		}
	}
	if len(source) == 0 {
		t.Fatalf("no reason constants under %s", root)
	}
	copied := append(append([]string{}, controllerConditionReasons...), controllerEventOnlyReasons...)
	sort.Strings(source)
	sort.Strings(copied)
	if strings.Join(source, ",") != strings.Join(copied, ",") {
		t.Fatalf("reason constants differ from the copy\nsource: %v\ncopy:   %v", source, copied)
	}
}

// reasonConstants returns the values of the string constants of a Go file
// whose names end in Reason.
func reasonConstants(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	var out []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if !strings.HasSuffix(name.Name, "Reason") || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				v, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquoting %s: %v", name.Name, err)
				}
				out = append(out, v)
			}
		}
	}
	return out
}

// TestObjectWords: an object that is not there has a sentence, and a reason that
// the portal does not know has none, so that it is shown as it is.
func TestObjectWords(t *testing.T) {
	for reason, want := range map[string]string{
		"NotFound": "An object is missing from the cluster", "CrashLoopBackOff": "A container starts and crashes again", "Glowing": "", "": "",
	} {
		if got, _ := ObjectWords(reason); got != want {
			t.Errorf("%q reads %q, want %q", reason, got, want)
		}
	}
}
