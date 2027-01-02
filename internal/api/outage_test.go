package api

import (
	"encoding/json"
	"net/http"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

// TestAListWaitsOnceForACluster: a list needs a review for the objects of each
// app. When the cluster stops answering, the first that is not answered is the
// last that is asked: the apps stand there, and their health is not known. The
// next request asks again.
func TestAListWaitsOnceForACluster(t *testing.T) {
	e := newEnv(t, loadF1(t), readmodeltest.AllowAll)
	read := func() (v1.InstanceList, int) {
		t.Helper()
		before := e.reviews.Count()
		res := e.get(t, "/api/v1alpha1/clusters/default/instances")
		if res.status != http.StatusOK {
			t.Fatalf("status %d: %s", res.status, res.body)
		}
		var l v1.InstanceList
		if err := json.Unmarshal(res.body, &l); err != nil {
			t.Fatal(err)
		}
		return l, e.reviews.Count() - before
	}
	e.reviews.SetSilent(func(ra authorizationv1.ResourceAttributes) bool { return ra.Resource != "moduleinstances" })
	for turn, want := range []int{2, 1} {
		l, asked := read()
		if asked != want {
			t.Errorf("request %d: %d reviews, want %d", turn+1, asked, want)
		}
		if len(l.Items) < 2 {
			t.Fatalf("request %d: %d apps", turn+1, len(l.Items))
		}
		for i := range l.Items {
			if h := l.Items[i].Health; !h.Partial || h.Counts.Healthy != 0 {
				t.Errorf("request %d: the health of %s is %+v", turn+1, l.Items[i].Ref.Name, h)
			}
		}
	}
	e.reviews.SetSilent(nil)
	l, _ := read()
	for i := range l.Items {
		if h := l.Items[i].Health; h.Counts.NotReadable != 0 {
			t.Errorf("after the outage the health of %s is %+v", l.Items[i].Ref.Name, h)
		}
	}
}
