package readmodel

import (
	"context"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-portal/internal/authz"
	"github.com/open-platform-model/opm-portal/internal/health"
)

// ListInstances returns the ModuleInstances in namespace ("" for every
// namespace the Model holds), sorted by namespace and name. g must cover
// list moduleinstances in that namespace; the list holds nothing outside it
// (portal:D7:R2).
func (m *Model) ListInstances(ctx context.Context, who authz.Identity, g authz.Grant, namespace string) ([]InstanceItem, error) {
	if err := covers(who, g, "list", moduleInstances, namespace, ""); err != nil {
		return nil, err
	}
	objs, err := m.listHeld(ctx, moduleInstances, namespace)
	if err != nil {
		return nil, err
	}
	ev := m.newEvaluator(who)
	cl := m.newClaims(ctx, who)
	out := make([]InstanceItem, 0, len(objs))
	for _, u := range objs {
		item := instanceItem(u)
		item.Health = ev.inventoryHealth(ctx, u).Instance
		item.ProviderOf = cl.of(u)
		out = append(out, item)
	}
	return out, nil
}

// Instance returns one ModuleInstance with its inventory grouped by
// component. g must cover get moduleinstances namespace/name. It makes no
// review and no list of EndpointSlices: see InstanceWithEndpoints.
func (m *Model) Instance(ctx context.Context, who authz.Identity, g authz.Grant, namespace, name string) (InstanceDetail, error) {
	return m.instance(ctx, who, g, namespace, name, false)
}

// InstanceWithEndpoints is Instance with the ready-endpoint count of each
// Service of the inventory, or the mark that it could not be read. Only the
// graph view, which shows the count, asks for it (portal:D11:R7).
func (m *Model) InstanceWithEndpoints(ctx context.Context, who authz.Identity, g authz.Grant, namespace, name string) (InstanceDetail, error) {
	return m.instance(ctx, who, g, namespace, name, true)
}

func (m *Model) instance(ctx context.Context, who authz.Identity, g authz.Grant, namespace, name string, withEndpoints bool) (InstanceDetail, error) {
	if err := covers(who, g, "get", moduleInstances, namespace, name); err != nil {
		return InstanceDetail{}, err
	}
	u, err := m.getHeld(ctx, moduleInstances, namespace, name)
	if err != nil {
		return InstanceDetail{}, err
	}
	res, components := m.evaluated(ctx, who, u, withEndpoints)
	item := instanceItem(u)
	item.Health = res.Instance
	item.ProviderOf = m.newClaims(ctx, who).of(u)
	return InstanceDetail{
		InstanceItem:       item,
		ServiceAccountName: str(u.Object, "spec", "serviceAccountName"),
		Conditions:         conditions(u),
		History:            history(u),
		LastApplied:        lastApplied(u),
		Components:         components,
		Revisions:          revisions(u),
	}, nil
}

// InstanceExists reports whether the Model holds ModuleInstance
// namespace/name, without evaluating it. g must cover get moduleinstances
// namespace/name; a missing instance is the same not-found error Instance
// returns.
func (m *Model) InstanceExists(ctx context.Context, who authz.Identity, g authz.Grant, namespace, name string) error {
	if err := covers(who, g, "get", moduleInstances, namespace, name); err != nil {
		return err
	}
	_, err := m.getHeld(ctx, moduleInstances, namespace, name)
	return err
}

func instanceItem(u *unstructured.Unstructured) InstanceItem {
	item := InstanceItem{
		Ref:               refOf(u),
		UID:               string(u.GetUID()),
		Module:            ModuleRef{Path: str(u.Object, "spec", "module", "path"), Version: str(u.Object, "spec", "module", "version")},
		Owner:             ownerOf(u),
		Suspended:         suspended(u),
		Applied:           health.ReadApplied(u),
		InventoryCount:    inventoryCount(u, inventory(u)),
		InventoryRevision: inventoryRevision(u),
		LastAppliedAt:     timestamp(u.Object, "status", "lastAppliedAt"),
		RenderContracts:   strs(u.Object, "status", "requiredContracts"),
		Prune:             pruneOf(u),
	}
	// The controller deletes nothing of an instance the CLI owns. After a
	// move to the CLI, the last decision stands in the status until the
	// controller has looked, and counts no more.
	if item.Owner != OwnerCLI {
		item.EffectivePrune = effectivePruneOf(u)
	}
	return item
}
