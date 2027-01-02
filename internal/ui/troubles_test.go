package ui

import (
	"slices"
	"strings"
	"testing"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// TestABrokenPodSaysWhatToDo: the portal knows the reason, so it also says
// what a person can do about it.
func TestABrokenPodSaysWhatToDo(t *testing.T) {
	part := overviewAt(t, newSite(t, apitest.F1Broken(t), apitest.AllowAll), podinfoPage).troubleBy(t, "health")
	if got, want := wordsOf(part), "Check the name and the tag of the image"; !strings.Contains(got, want) {
		t.Errorf("the part says %q and not what to do: %q", got, want)
	}
}

// TestADeploymentWhosePodsAreLocked: the Deployment is all that the reader
// sees of it, and the part says that a Pod can be the cause.
func TestADeploymentWhosePodsAreLocked(t *testing.T) {
	const word = "Its Pods could not be read, and one of them can be the cause."
	objs := deadlineExceeded(t, apitest.F1Broken(t))
	part := overviewAt(t, newSite(t, objs, apitest.DenyResources("pods")), podinfoPage).troubleBy(t, "health")
	checkShows(t, part, "Show the Deployment", nodeDeployment)
	if got := wordsOf(part); !strings.Contains(got, word) {
		t.Errorf("the part says %q, without %q", got, word)
	}
	part = overviewAt(t, newSite(t, deadlineExceeded(t, apitest.F1(t)), apitest.AllowAll), podinfoPage).troubleBy(t, "health")
	if got := wordsOf(part); strings.Contains(got, word) {
		t.Errorf("every Pod was read, and the part says %q", got)
	}
}

// child is a Pod with a state and the reason for it.
func child(name, state, reason string) v1.RuntimeChild {
	c := v1.RuntimeChild{Ref: v1.ObjectRef{Version: "v1", Kind: "Pod", Namespace: "a", Name: name}}
	c.Health = v1.ObjectHealth{State: state, Reason: reason}
	return c
}

// shopOf is an app of one component that holds the objects.
func shopOf(objs ...v1.InventoryObject) *ownerView {
	return &ownerView{Components: []v1.Component{{Name: "shop", Objects: objs}}}
}

// workload is an object of an app with the Pods below it.
func workload(kind, name, state, reason string, pods ...v1.RuntimeChild) v1.InventoryObject {
	var o v1.InventoryObject
	o.Ref, o.Access = v1.ObjectRef{Kind: kind, Namespace: "a", Name: name}, v1.AccessOK
	o.Health = &v1.ObjectHealth{State: state, Reason: reason}
	o.Children = pods
	return o
}

// TestTheCauseThatIsTold: of several things that are broken, the page tells of
// the one that the others follow from.
func TestTheCauseThatIsTold(t *testing.T) {
	titled := child("titled", "Degraded", "CrashLoopBackOff")
	titled.Health.Title = "A container starts and crashes again"
	for name, tc := range map[string]struct {
		app  *ownerView
		want string
	}{
		"a Pod before its Deployment":           {shopOf(workload("Deployment", "web", "Degraded", "Late", child("web-1", "Degraded", "X"))), "web-1"},
		"what is broken before what is missing": {shopOf(workload("Service", "gone", "Missing", "NotFound"), workload("Deployment", "web", "Degraded", "Late")), "web"},
		"what the portal can put in words":      {shopOf(workload("Deployment", "web", "Degraded", "Late", child("raw", "Degraded", "X"), titled)), "titled"},
		"else the first":                        {shopOf(workload("Deployment", "one", "Degraded", "Late"), workload("Deployment", "two", "Degraded", "Late")), "one"},
	} {
		causes, _, _ := causesOf(tc.app)
		if len(causes) == 0 || causes[0].ref.Name != tc.want {
			t.Errorf("%s: the page tells of %+v, want %s", name, causes, tc.want)
		}
	}
}

// TestTheOtherPodsAreCounted: beside a broken Pod stands how the others are.
func TestTheOtherPodsAreCounted(t *testing.T) {
	bad, fine := child("bad", "Degraded", "X"), child("fine", "Healthy", "")
	for name, tc := range map[string]struct {
		pods []v1.RuntimeChild
		want []string
	}{
		"alone":              {nil, nil},
		"one like it":        {[]v1.RuntimeChild{bad}, []string{"1 more Pod has the same trouble."}},
		"two like it, a few": {[]v1.RuntimeChild{bad, bad, fine}, []string{"2 more Pods have the same trouble.", "1 other Pod is healthy."}},
		"two fine":           {[]v1.RuntimeChild{fine, fine}, []string{"2 other Pods are healthy."}},
		"another trouble":    {[]v1.RuntimeChild{child("other", "Degraded", "Y")}, nil},
	} {
		if got := siblingNote(&cause{health: bad.Health, siblings: tc.pods}); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// TestAComponentWithALockedObject: its circle promises no more than the one of
// the app. Pods that are locked change neither.
func TestAComponentWithALockedObject(t *testing.T) {
	for denied, want := range map[string]string{"deployments": "unknown", "pods": "done"} {
		o := overviewAt(t, newSite(t, apitest.F1(t), apitest.DenyResources(denied)), podinfoPage)
		if circle, word := o.line(t, nodeComponent).state(); circle != want || word != "Healthy" {
			t.Errorf("without the right to read %s the component reads %q with the circle %q, want %q", denied, word, circle, want)
		}
		if got := shownState(o.head, "health"); got.circle != want {
			t.Errorf("without the right to read %s the app has the circle %q, want %q", denied, got.circle, want)
		}
	}
}

// TestARefusedClaimIsOneTrouble: the object of a refused claim is not well
// either, and that is the same trouble. Anything else that is not well stays
// one of its own.
func TestARefusedClaimIsOneTrouble(t *testing.T) {
	bad := func(kind, name string) v1.InventoryObject {
		return v1.InventoryObject{Ref: v1.ObjectRef{Kind: kind, Name: name}, Access: v1.AccessOK, Health: &v1.ObjectHealth{State: healthDegraded, Reason: "X"}}
	}
	held := claim(verdictRefused, false)
	object := bad(kindRegistration, held.Registration)
	for name, tc := range map[string]struct {
		claim   v1.ProviderClaim
		objects []v1.InventoryObject
		want    []string
	}{
		"only the claim":        {held, []v1.InventoryObject{object}, []string{"claim"}},
		"a Deployment too":      {held, []v1.InventoryObject{object, bad(kindDeployment, "a")}, []string{"health", "claim"}},
		"another claim":         {held, []v1.InventoryObject{bad(kindRegistration, "other")}, []string{"health", "claim"}},
		"an accepted claim":     {claim(verdictAccepted, true), []v1.InventoryObject{object}, []string{"health"}},
		"no object that is bad": {held, nil, []string{"health", "claim"}},
	} {
		v := &ownerView{Kind: instanceKind, Health: v1.Health{State: healthDegraded}, ProviderOf: []v1.ProviderClaim{tc.claim}, Components: []v1.Component{{Objects: tc.objects}}}
		var got []string
		for _, tr := range troubles(v, &v1.Graph{}, appLinks{}) {
			got = append(got, tr.By)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: the troubles are %q, want %q", name, got, tc.want)
		}
	}
}
