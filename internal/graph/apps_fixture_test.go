package graph

import (
	"testing"

	"github.com/open-platform-model/opm-portal/internal/health"
	"github.com/open-platform-model/opm-portal/internal/readmodel"
	"github.com/open-platform-model/opm-portal/internal/readmodel/readmodeltest"
)

// commerce reads the very large app, or the same one after a rollout.
func commerce(t testing.TB, rolledOut bool) readmodel.InstanceDetail {
	t.Helper()
	a := readmodeltest.Commerce()
	if rolledOut {
		a = readmodeltest.CommerceRolledOut(t)
	}
	c := newCluster(t, readmodeltest.WithApp(t, f1(t), a), readmodeltest.AllowAll)
	return c.instance(t, a.Namespace, a.Name)
}

// kiosk reads the app of 38 boxes, or the same one with 5 more Pods.
func kiosk(t testing.TB, grew bool) readmodel.InstanceDetail {
	t.Helper()
	a := readmodeltest.Kiosk(grew)
	c := newCluster(t, readmodeltest.WithApp(t, f1(t), a), readmodeltest.AllowAll)
	return c.instance(t, a.Namespace, a.Name)
}

// boxesOf counts the app, its components, their objects and what the cluster
// made below them, from what the read model says.
func boxesOf(d *readmodel.InstanceDetail) int {
	n := 1
	for i := range d.Components {
		n++
		for j := range d.Components[i].Objects {
			n += 1 + len(d.Components[i].Objects[j].Children)
		}
	}
	return n
}

// TestTheLargeAppIsAsTheTestsNeedIt guards the constructed apps: how many
// boxes they have, and that only the components that shall not be well are
// not.
func TestTheLargeAppIsAsTheTestsNeedIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		d     readmodel.InstanceDetail
		boxes int
		bad   map[string]health.State
	}{
		{"commerce", commerce(t, false), readmodeltest.CommerceBoxes, map[string]health.State{"payments": health.Degraded, "search": health.Progressing}},
		{"commerce rolled out", commerce(t, true), readmodeltest.CommerceBoxes, map[string]health.State{"accounts": health.Degraded, "search": health.Progressing}},
		{"kiosk", kiosk(t, false), readmodeltest.KioskBoxes, nil},
		{"kiosk grew", kiosk(t, true), readmodeltest.KioskBoxes + 5, nil},
	} {
		if got := boxesOf(&tc.d); got != tc.boxes {
			t.Errorf("%s: %d boxes, want %d", tc.name, got, tc.boxes)
		}
		for i := range tc.d.Components {
			c := &tc.d.Components[i]
			want := tc.bad[c.Name]
			if want == "" {
				want = health.Healthy
			}
			if c.Health.State != want {
				t.Errorf("%s: component %s is %s, want %s", tc.name, c.Name, c.Health.State, want)
			}
		}
	}
}
