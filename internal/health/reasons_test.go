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
// conditions, from internal/status/conditions.go (constants ending in Reason)
// at opm-controller main addab6af. The controller keeps them in an internal
// package, so they cannot be imported. Update this list with the table.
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
	"RolledOut", "NotRolledOut", "ProgressDeadlineExceeded", "HealthUnknown",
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
var controllerEventOnlyReasons = []string{"Applied", "Pruned", "Resumed", "NoOp", "RenderWarning", "OrphanedOnDeletion", "ClaimsKept"}

func TestExplain_EveryControllerReasonHasARow(t *testing.T) {
	// Scenario: Controller adds a reason
	// Fails when: a reason in the copied controller lists has no row, or a row names no controller reason, and the suite passes without naming it.
	want := map[string]bool{}
	for _, r := range append(append([]string{}, controllerConditionReasons...), controllerLiteralReasons...) {
		want[r] = true
		e, ok := Explain(r)
		if !ok {
			t.Errorf("controller reason %q has no explanation", r)
			continue
		}
		if e.Meaning == "" {
			t.Errorf("reason %q has an empty meaning", r)
		}
	}
	// The reasons of a Pod that cannot run are the kubelet's.
	for r := range brokenWaitingReasons {
		want[r] = true
	}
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
	"ProgressDeadlineExceeded",
	// Of the Platform.
	"GenerateFailed", "BuildFailed", "CoreMajorMismatch",
	// Of a claim.
	"CatalogUnresolved", "CatalogWrongKind", "ProvidesMismatch", "ProviderMismatch", "BuildIncompatible", "DuplicateClaim",
	// Of a container that waits.
	"ErrImagePull", "ImagePullBackOff", "CrashLoopBackOff", "CreateContainerConfigError", "InvalidImageName",
}

// TestExplain_AFailureHasATitle: a page that says what is wrong begins with
// one short sentence, so each failure has one: a single line that ends
// without a full stop, and does not repeat the reason.
func TestExplain_AFailureHasATitle(t *testing.T) {
	for _, r := range failures {
		e, ok := Explain(r)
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
	} {
		if e, _ := Explain(r); e.Title != want {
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
		"Generated", "ContractsFulfilled", "Accepted", "ProviderReady", "SomethingNew", "imagepullbackoff", "",
	} {
		if e, _ := Explain(r); e.Title != "" {
			t.Errorf("%q is no known failure and has the title %q", r, e.Title)
		}
	}
	if _, ok := Explain("SomethingNew"); ok {
		t.Error("a reason that nobody knows is explained")
	}
}

func TestExplain_CoreMajorMismatch(t *testing.T) {
	// Scenario: Platform refused for a core major mismatch
	// Fails when: Explain has no row for CoreMajorMismatch, or its row has an empty meaning or an empty next step.
	e, ok := Explain("CoreMajorMismatch")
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
	for r, e := range reasonExplanations {
		if citation.MatchString(e.Title) || citation.MatchString(e.Meaning) || citation.MatchString(e.NextStep) {
			t.Errorf("explanation for %q cites an enhancement", r)
		}
	}
}

func TestExplain_KnownAndUnknown(t *testing.T) {
	e, ok := Explain("ProvidesMismatch")
	if !ok || e.Meaning == "" || e.NextStep == "" {
		t.Fatalf("ProvidesMismatch: %+v %v", e, ok)
	}
	if _, ok := Explain("SomethingTheControllerNeverWrites"); ok {
		t.Fatal("unknown reason explained")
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
	path := filepath.Join(root, "internal", "status", "conditions.go")
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	var source []string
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
				source = append(source, v)
			}
		}
	}
	copied := append(append([]string{}, controllerConditionReasons...), controllerEventOnlyReasons...)
	sort.Strings(source)
	sort.Strings(copied)
	if strings.Join(source, ",") != strings.Join(copied, ",") {
		t.Fatalf("reason constants differ from the copy\nsource: %v\ncopy:   %v", source, copied)
	}
}
