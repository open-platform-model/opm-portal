package readmodeltest

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

// App describes a ModuleInstance that WithApp builds with everything its
// inventory names and everything the cluster made below that, so a test can
// have an app of any size. Nothing of it was captured.
type App struct {
	Namespace, Name string
	Components      []AppComponent
}

// AppComponent is one component of an App. Kind is the kind of its workload,
// and empty for a component that runs nothing.
type AppComponent struct {
	Name string
	Kind string
	// Hash is the part of the name of a ReplicaSet that the Deployment gives
	// it; a new one is a new version.
	Hash string
	Pods []AppPod
	// Objects are the objects beside the workload.
	Objects []AppObject
}

// AppPod is one Pod of a workload. Tail ends its name.
type AppPod struct {
	Tail  string
	State PodState
}

// PodState is how a Pod of an App does.
type PodState int

// The states of a Pod.
const (
	PodReady PodState = iota
	// PodCrashes: its container starts and crashes again.
	PodCrashes
	// PodStarts: its container is being created.
	PodStarts
)

// AppObject is an object of an App that runs nothing.
type AppObject struct{ Kind, Name string }

// podTails end the names of the Pods of an App, in order.
var podTails = []string{"x2kqp", "9wzrt", "m4hvd", "kq2mz", "t7wnx", "zz8lp", "b5rjc", "h8vgs", "n6tfd", "w3plq", "c9mxk", "r4dzb", "j7qhn", "f2wsv"}

// Workload returns a component that runs n Pods in a workload of kind, with a
// ConfigMap, a ServiceAccount and, but for a CronJob, a Service, and one
// object for each of more: hpa, pdb, route, pvc, net.
func (a *App) Workload(component, kind, hash string, n int, more ...string) AppComponent {
	name := a.Name + "-" + component
	c := AppComponent{Name: component, Kind: kind, Hash: hash, Objects: []AppObject{{"ConfigMap", name + "-config"}, {"ServiceAccount", name}}}
	for i := range n {
		tail := podTails[i%len(podTails)]
		if kind == "StatefulSet" {
			tail = strconv.Itoa(i)
		}
		c.Pods = append(c.Pods, AppPod{Tail: tail})
	}
	if kind != cronJob {
		c.Objects = append(c.Objects, AppObject{"Service", name})
	}
	kinds := map[string]AppObject{
		"hpa":   {"HorizontalPodAutoscaler", name},
		"pdb":   {"PodDisruptionBudget", name},
		"route": {"HTTPRoute", name},
		"pvc":   {"PersistentVolumeClaim", name + "-data"},
		"net":   {"NetworkPolicy", name},
	}
	for _, m := range more {
		c.Objects = append(c.Objects, kinds[m])
	}
	return c
}

// Component returns the component named name, to change it.
func (a *App) Component(t testing.TB, name string) *AppComponent {
	t.Helper()
	for i := range a.Components {
		if a.Components[i].Name == name {
			return &a.Components[i]
		}
	}
	t.Fatalf("app %s has no component %s", a.Name, name)
	return nil
}

// The app Commerce returns, and what it has: CommerceBoxes counts the app, its
// components, its objects and what the cluster made below them.
const (
	CommerceNamespace = "commerce"
	CommerceName      = "commerce"
	CommerceBoxes     = 418
)

// Words that the objects of an App repeat.
const (
	cronJob = "CronJob"
	yes     = "True"
	no      = "False"
)

// hashes are the parts of the ReplicaSet names of Commerce.
var hashes = []string{"7d9f8b6c5", "5c4bd9f77", "6b7f5d8c9", "84c6f7d5b", "59d8c7b6f"}

// Commerce is a very large app: 28 components that run something, and 33
// components of configuration in four families. A Pod of the component
// payments crashes again and again, and one of search is starting.
func Commerce() App {
	a := App{Namespace: CommerceNamespace, Name: CommerceName}
	for i, w := range []struct {
		name string
		pods int
		kind string
		more string
	}{
		{"storefront", 14, "Deployment", "hpa pdb route net"},
		{"admin", 2, "Deployment", "route net"},
		{"api-gateway", 6, "Deployment", "hpa pdb route net"},
		{"accounts", 3, "Deployment", "hpa net"},
		{"sessions", 3, "Deployment", "pdb net"},
		{"catalog", 4, "Deployment", "hpa net"},
		{"search", 3, "Deployment", "hpa net"},
		{"search-index", 3, "StatefulSet", "pvc pdb net"},
		{"cart", 4, "Deployment", "hpa net"},
		{"checkout", 4, "Deployment", "hpa pdb net"},
		{"payments", 3, "Deployment", "pdb net"},
		{"invoices", 2, "Deployment", "net"},
		{"tax", 2, "Deployment", "net"},
		{"promotions", 2, "Deployment", "net"},
		{"inventory", 3, "Deployment", "hpa net"},
		{"warehouse", 2, "Deployment", "net"},
		{"shipping", 3, "Deployment", "net"},
		{"returns", 2, "Deployment", "net"},
		{"reviews", 2, "Deployment", "net"},
		{"recommendations", 3, "Deployment", "hpa net"},
		{"mail", 2, "Deployment", "net"},
		{"events-broker", 3, "StatefulSet", "pvc pdb net"},
		{"cache", 3, "StatefulSet", "pdb net"},
		{"orders-db", 2, "StatefulSet", "pvc pdb net"},
		{"image-proxy", 4, "Deployment", "hpa net"},
		{"log-agent", 12, "DaemonSet", ""},
		{"nightly-report", 1, cronJob, ""},
		{"cleanup", 1, cronJob, ""},
	} {
		c := a.Workload(w.name, w.kind, hashes[i%len(hashes)], w.pods, strings.Fields(w.more)...)
		switch w.name {
		case "payments":
			c.Pods[1].State = PodCrashes
		case "search":
			c.Pods[2].State = PodStarts
		}
		a.Components = append(a.Components, c)
	}

	crds := AppComponent{Name: "crds"}
	for _, n := range []string{"orders", "carts", "prices", "promotions", "warehouses", "shipments", "returns", "taxrules", "channels", "stores", "invoices", "refunds"} {
		crds.Objects = append(crds.Objects, AppObject{"CustomResourceDefinition", n + ".commerce.acme.example"})
	}
	a.Components = append(a.Components, crds)
	for _, n := range []string{"storefront", "admin", "admin-audit", "api-gateway", "accounts", "catalog", "search", "checkout", "payments", "payments-refund", "invoices",
		"inventory", "warehouse", "shipping", "returns", "events-broker", "orders-db", "log-agent", "view", "edit", "leader-election", "metrics-reader"} {
		a.Components = append(a.Components, AppComponent{Name: n + "-rbac", Objects: []AppObject{{"ClusterRole", "commerce-" + n}, {"ClusterRoleBinding", "commerce-" + n}}})
	}
	a.Components = append(a.Components,
		AppComponent{Name: "webhook-mutating", Objects: []AppObject{{"MutatingWebhookConfiguration", "commerce-defaults"}}},
		AppComponent{Name: "webhook-validating", Objects: []AppObject{{"ValidatingWebhookConfiguration", "commerce-orders"}, {"ValidatingWebhookConfiguration", "commerce-prices"}}})
	for _, n := range []string{"mail-templates", "feature-flags", "currencies", "tax-tables", "dashboards", "alerts", "network-default", "quotas"} {
		a.Components = append(a.Components, AppComponent{Name: n, Objects: []AppObject{{"ConfigMap", "commerce-" + n}, {"ConfigMap", "commerce-" + n + "-overrides"}}})
	}
	return a
}

// CommerceRolledOut is Commerce after a new version of two components:
// payments is well, and a Pod of accounts crashes. It has as many boxes.
func CommerceRolledOut(t testing.TB) App {
	t.Helper()
	a := Commerce()
	pay := a.Component(t, "payments")
	pay.Hash, pay.Pods[1].State = "66c8d5f4b9", PodReady
	acc := a.Component(t, "accounts")
	acc.Hash, acc.Pods[0].State = "77b9c4d8f6", PodCrashes
	return a
}

// The app Kiosk returns; its boxes are KioskBoxes, and 5 more when it grew.
const (
	KioskNamespace = "kiosk"
	KioskName      = "kiosk"
	KioskBoxes     = 38
)

// Kiosk is an app that is just small enough to be open completely, with a
// component of two ConfigMaps among the others. When it grew it has 5 more
// Pods, and no more than 5 below one ReplicaSet.
func Kiosk(grew bool) App {
	a := App{Namespace: KioskNamespace, Name: KioskName}
	pods := []int{3, 3, 2, 2}
	if grew {
		pods = []int{4, 4, 4, 3}
	}
	for i, n := range []string{"door", "map", "screen", "sound"} {
		a.Components = append(a.Components, a.Workload(n, "Deployment", hashes[i], pods[i]))
	}
	a.Components = append(a.Components, AppComponent{Name: "texts", Objects: []AppObject{{"ConfigMap", "kiosk-texts-en"}, {"ConfigMap", "kiosk-texts-sv"}}})
	return a
}

// WithApp returns objs plus the ModuleInstance of a, the objects of its
// inventory, and the ReplicaSets, Jobs and Pods below its workloads.
//
// CONSTRUCTED, not captured: no cluster held this app. The ModuleInstance is
// F1's default/podinfo with its own name, inventory and conditions, and each
// object has the fields of its kind that the status rules, the read model and
// a page read, in the shape the API server of F1 writes them. Every object
// carries ConstructedAnnotation.
func WithApp(t testing.TB, objs []*unstructured.Unstructured, a App) []*unstructured.Unstructured {
	t.Helper()
	b := &appBuilder{app: a, instanceUUID: uidOf("instance", a.Namespace, a.Name)}
	for i := range a.Components {
		b.component(&a.Components[i])
	}
	mi := Find(t, objs, "ModuleInstance", "podinfo").DeepCopy()
	mi.SetName(a.Name)
	mi.SetNamespace(a.Namespace)
	mi.SetUID(types.UID(uidOf("ModuleInstance", a.Namespace, a.Name)))
	mi.SetAnnotations(map[string]string{ConstructedAnnotation: "true"})
	set := func(v any, fields ...string) {
		if err := unstructured.SetNestedField(mi.Object, v, fields...); err != nil {
			t.Fatal(err)
		}
	}
	set("acme.example/modules/"+a.Name+"@v3", "spec", "module", "path")
	set("v3.12.0", "spec", "module", "version")
	set(b.instanceUUID, "status", "instanceUUID")
	set("3.12.0", "status", "lastAppliedVersion")
	set(map[string]any{"count": int64(len(b.entries)), "entries": b.entries, "revision": int64(1)}, "status", "inventory")
	healthy, reason, message := yes, "RolledOut", fmt.Sprintf("%d/%d objects ready", len(b.entries), len(b.entries))
	if b.notReady > 0 {
		healthy, reason, message = no, "Progressing", fmt.Sprintf("%d/%d objects ready", len(b.entries)-b.notReady, len(b.entries))
	}
	condition := func(typ, status, reason, message string) map[string]any {
		return map[string]any{"type": typ, "status": status, "reason": reason, "message": message,
			"lastTransitionTime": appTime, "observedGeneration": int64(1)}
	}
	set([]any{
		condition("Ready", yes, "ReconciliationSucceeded", "Reconciliation succeeded"),
		condition("Healthy", healthy, reason, message),
		condition("ModuleResolved", yes, "ModuleResolved", "module resolved: acme.example/modules/"+a.Name+"@v3@v3.12.0"),
	}, "status", "conditions")
	return append(append(slices.Clone(objs), mi), b.out...)
}

// appTime is when everything of an App was made.
const appTime = "2026-10-21T16:04:28Z"

// apiOf is the apiVersion of each kind an App holds; the others are in v1.
var apiOf = map[string]string{
	"Deployment":                     "apps/v1",
	"ReplicaSet":                     "apps/v1",
	"StatefulSet":                    "apps/v1",
	"DaemonSet":                      "apps/v1",
	cronJob:                          "batch/v1",
	"Job":                            "batch/v1",
	"HorizontalPodAutoscaler":        "autoscaling/v2",
	"PodDisruptionBudget":            "policy/v1",
	"HTTPRoute":                      "gateway.networking.k8s.io/v1",
	"NetworkPolicy":                  "networking.k8s.io/v1",
	"CustomResourceDefinition":       "apiextensions.k8s.io/v1",
	"ClusterRole":                    "rbac.authorization.k8s.io/v1",
	"ClusterRoleBinding":             "rbac.authorization.k8s.io/v1",
	"MutatingWebhookConfiguration":   "admissionregistration.k8s.io/v1",
	"ValidatingWebhookConfiguration": "admissionregistration.k8s.io/v1",
}

// clusterScoped are the kinds of an App that are in no namespace.
var clusterScoped = map[string]bool{
	"CustomResourceDefinition": true, "ClusterRole": true, "ClusterRoleBinding": true,
	"MutatingWebhookConfiguration": true, "ValidatingWebhookConfiguration": true,
}

// appBuilder collects the objects of one App.
type appBuilder struct {
	app          App
	instanceUUID string
	out          []*unstructured.Unstructured
	entries      []any
	notReady     int
}

func (b *appBuilder) component(c *AppComponent) {
	if c.Kind != "" {
		b.workload(c)
	}
	for _, o := range c.Objects {
		b.applied(c.Name, o.Kind, o.Name, objectFields(o.Kind))
	}
}

// workload adds the workload of a component and what the cluster makes below
// it.
func (b *appBuilder) workload(c *AppComponent) {
	name := b.app.Name + "-" + c.Name
	total, ready := int64(len(c.Pods)), int64(0)
	for _, p := range c.Pods {
		if p.State == PodReady {
			ready++
		}
	}
	if ready < total {
		b.notReady++
	}
	top := b.applied(c.Name, c.Kind, name, workloadFields(c.Kind, total, ready))
	owner, stem := top, name
	switch c.Kind {
	case "Deployment":
		stem = name + "-" + c.Hash
		owner = b.made(c.Name, "ReplicaSet", stem, top, workloadFields("ReplicaSet", total, ready))
	case cronJob:
		stem = name + "-29450880"
		owner = b.made(c.Name, "Job", stem, top, workloadFields("Job", total, ready))
	}
	for _, p := range c.Pods {
		b.made(c.Name, "Pod", stem+"-"+p.Tail, owner, podFields(c.Name, p.State, c.Kind == cronJob))
	}
}

// applied adds an object of the inventory.
func (b *appBuilder) applied(component, kind, name string, fields map[string]any) *unstructured.Unstructured {
	o := b.object(component, kind, name, fields)
	labels := o.GetLabels()
	labels["module-instance.opmodel.dev/uuid"] = b.instanceUUID
	labels["app.kubernetes.io/managed-by"] = "opm-controller"
	o.SetLabels(labels)
	gv, err := schema.ParseGroupVersion(o.GetAPIVersion())
	if err != nil {
		panic(err)
	}
	entry := map[string]any{"component": component, "kind": kind, "name": name, "v": gv.Version}
	if gv.Group != "" {
		entry["group"] = gv.Group
	}
	if ns := o.GetNamespace(); ns != "" {
		entry["namespace"] = ns
	}
	b.entries = append(b.entries, entry)
	return o
}

// made adds an object that the cluster made below owner.
func (b *appBuilder) made(component, kind, name string, owner *unstructured.Unstructured, fields map[string]any) *unstructured.Unstructured {
	o := b.object(component, kind, name, fields)
	controls := true
	o.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: owner.GetAPIVersion(), Kind: owner.GetKind(), Name: owner.GetName(), UID: owner.GetUID(),
		Controller: &controls, BlockOwnerDeletion: &controls,
	}})
	return o
}

func (b *appBuilder) object(component, kind, name string, fields map[string]any) *unstructured.Unstructured {
	api := apiOf[kind]
	if api == "" {
		api = "v1"
	}
	metadata := map[string]any{
		"name": name, "uid": uidOf(kind, b.app.Namespace, name), "generation": int64(1),
		"resourceVersion": "1300", "creationTimestamp": appTime,
		"annotations": map[string]any{ConstructedAnnotation: "true"},
		"labels": map[string]any{
			"app.kubernetes.io/name":           component,
			"component.opmodel.dev/name":       component,
			"module-instance.opmodel.dev/name": b.app.Name,
		},
	}
	if !clusterScoped[kind] {
		metadata["namespace"] = b.app.Namespace
	}
	o := &unstructured.Unstructured{Object: map[string]any{"apiVersion": api, "kind": kind, "metadata": metadata}}
	for k, v := range fields {
		o.Object[k] = v
	}
	b.out = append(b.out, o)
	return o
}

// workloadFields are the spec and the status of a workload of which ready of
// total Pods are ready.
func workloadFields(kind string, total, ready int64) map[string]any {
	switch kind {
	case "Deployment":
		available := yes
		if ready == 0 {
			available = no
		}
		return map[string]any{
			"spec": map[string]any{"replicas": total, "progressDeadlineSeconds": int64(600)},
			"status": map[string]any{"observedGeneration": int64(1), "replicas": total, "updatedReplicas": total, "readyReplicas": ready, "availableReplicas": ready,
				"conditions": []any{
					map[string]any{"type": "Available", "status": available, "reason": "MinimumReplicasAvailable", "lastTransitionTime": appTime},
					map[string]any{"type": "Progressing", "status": yes, "reason": "NewReplicaSetAvailable", "lastTransitionTime": appTime},
				}},
		}
	case "ReplicaSet":
		return map[string]any{
			"spec": map[string]any{"replicas": total},
			"status": map[string]any{"observedGeneration": int64(1), "replicas": total, "fullyLabeledReplicas": total,
				"readyReplicas": ready, "availableReplicas": ready},
		}
	case "StatefulSet":
		return map[string]any{
			"spec": map[string]any{"replicas": total},
			"status": map[string]any{"observedGeneration": int64(1), "replicas": total, "currentReplicas": total, "updatedReplicas": total,
				"readyReplicas": ready, "availableReplicas": ready, "currentRevision": "1", "updateRevision": "1"},
		}
	case "DaemonSet":
		return map[string]any{
			"spec": map[string]any{},
			"status": map[string]any{"observedGeneration": int64(1), "desiredNumberScheduled": total, "currentNumberScheduled": total,
				"updatedNumberScheduled": total, "numberReady": ready, "numberAvailable": ready},
		}
	case cronJob:
		return map[string]any{
			"spec":   map[string]any{"schedule": "0 0 * * *"},
			"status": map[string]any{"lastScheduleTime": appTime, "lastSuccessfulTime": appTime},
		}
	case "Job":
		return map[string]any{
			"spec": map[string]any{"completions": total, "parallelism": total},
			"status": map[string]any{"startTime": appTime, "completionTime": appTime, "succeeded": total,
				"conditions": []any{map[string]any{"type": "Complete", "status": yes, "lastTransitionTime": appTime}}},
		}
	}
	panic("no workload kind " + kind)
}

// podFields are the spec and the status of a Pod with one container named
// container. A Pod of a Job has finished.
func podFields(container string, state PodState, finished bool) map[string]any {
	status := map[string]any{"ready": true, "started": true, "restartCount": int64(0),
		"state": map[string]any{"running": map[string]any{"startedAt": appTime}}}
	phase, ready := "Running", yes
	switch {
	case finished:
		phase, ready = "Succeeded", no
		status["ready"], status["started"] = false, false
		status["state"] = map[string]any{"terminated": map[string]any{"exitCode": int64(0), "reason": "Completed"}}
	case state == PodCrashes:
		ready = no
		status["ready"], status["started"], status["restartCount"] = false, false, int64(7)
		status["state"] = map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff",
			"message": "back-off 5m0s restarting failed container=" + container}}
		status["lastState"] = map[string]any{"terminated": map[string]any{"exitCode": int64(1), "reason": "Error",
			"startedAt": appTime, "finishedAt": appTime}}
	case state == PodStarts:
		phase, ready = "Pending", no
		status["ready"], status["started"] = false, false
		status["state"] = map[string]any{"waiting": map[string]any{"reason": "ContainerCreating"}}
	}
	status["name"] = container
	status["image"] = "acme.example/" + container + ":3.12.0"
	return map[string]any{
		"spec": map[string]any{"nodeName": "node-1", "containers": []any{map[string]any{"name": container, "image": status["image"]}}},
		"status": map[string]any{"phase": phase, "startTime": appTime,
			"conditions":        []any{map[string]any{"type": "Ready", "status": ready, "lastTransitionTime": appTime}},
			"containerStatuses": []any{status}},
	}
}

// objectFields are the fields of an object that runs nothing, as far as the
// status rules read them.
func objectFields(kind string) map[string]any {
	switch kind {
	case "ConfigMap":
		return map[string]any{"data": map[string]any{"made-for": "a test"}}
	case "Service":
		return map[string]any{"spec": map[string]any{"type": "ClusterIP", "clusterIP": "10.96.0.20", "ports": []any{map[string]any{"name": "http", "port": int64(8080)}}}}
	case "PersistentVolumeClaim":
		return map[string]any{"spec": map[string]any{"accessModes": []any{"ReadWriteOnce"}}, "status": map[string]any{"phase": "Bound"}}
	case "PodDisruptionBudget":
		return map[string]any{"spec": map[string]any{"minAvailable": int64(1)}, "status": map[string]any{"observedGeneration": int64(1), "currentHealthy": int64(2), "desiredHealthy": int64(1)}}
	case "CustomResourceDefinition":
		return map[string]any{"spec": map[string]any{"scope": "Namespaced"}, "status": map[string]any{"conditions": []any{
			map[string]any{"type": "NamesAccepted", "status": yes, "reason": "NoConflicts", "lastTransitionTime": appTime},
			map[string]any{"type": "Established", "status": yes, "reason": "InitialNamesAccepted", "lastTransitionTime": appTime},
		}}}
	case "HorizontalPodAutoscaler", "HTTPRoute", "NetworkPolicy":
		return map[string]any{"spec": map[string]any{}}
	}
	return nil
}

// uidOf is a UID that stays the same for the same object.
func uidOf(parts ...string) string {
	h := fnv.New64a()
	for _, p := range parts {
		_, _ = h.Write([]byte(p + "/")) // a hash never fails to take bytes
	}
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", h.Sum64()&0xffffffffffff)
}
