package readmodel

import (
	"context"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"

	"github.com/open-platform-model/opm-portal/internal/health"
)

// TestWhatNobodyWaitedForIsNotHeld: when the waiting of a document has ended,
// its reads fail without an answer of the cluster. The next document asks again
// and gets one, for the children of a namespace and for an object that is polled.
func TestWhatNobodyWaitedForIsNotHeld(t *testing.T) {
	getOnly := func(_ string, ra authorizationv1.ResourceAttributes) bool {
		return ra.Resource != "services" || ra.Verb == "get"
	}
	e := newEnv(t, loadF1(t), allowAll, getOnly)
	ended, end := context.WithCancel(t.Context())
	end()
	if _, access := e.m.listedChildren(ended, "default"); access != health.AccessNotReadable {
		t.Errorf("the children, after the waiting ended: %q", access)
	}
	if objs, access := e.m.listedChildren(t.Context(), "default"); access != health.AccessOK || len(objs) == 0 {
		t.Errorf("the children, for the next document: %q with %d objects", access, len(objs))
	}
	p := newPoller(clusterKinds[2].GVR())
	if held := p.read(ended, e.m, "default", "podinfo-podinfo"); held.access != health.AccessNotReadable {
		t.Errorf("the Service, after the waiting ended: %q", held.access)
	}
	if held := p.read(t.Context(), e.m, "default", "podinfo-podinfo"); held.access != health.AccessOK || held.object == nil {
		t.Errorf("the Service, for the next document: %q", held.access)
	}
}
