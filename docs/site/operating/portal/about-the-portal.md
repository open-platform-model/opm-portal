---
title: "The OPM portal"
description: "What the portal shows about a cluster, where each fact comes from, and why the state of the controller and the health are two values."
type: explanation
weight: 10
---

The OPM portal is a read-only view of what a cluster runs under OPM. Its first page, **Home**, begins with what is wrong, each thing in a sentence. From there you go to **Installed** (every ModuleInstance and ModulePackage in one table), to the **Providers** and **Catalogs** of the Platform, and down through each app to the objects it applied and the Pods those objects run. The side of every page names the cluster. Its menu shows the context and the cluster entry of the kubeconfig and the cluster's Kubernetes version, and a second menu, "Reads as", names the user the portal reads as. Everything it shows of the cluster comes from what the OPM controller and the Kubernetes API server already record. The portal adds three things of its own: an access check before every read, a health value computed from live objects, and the contents of OPM's own catalogs, which are built into it.

Where `kubectl get` shows one kind at a time, the portal joins the kinds OPM spreads a deployment over: the instance, its inventory, the workloads in the inventory and the Pods below them. The comparison stops at the edge of OPM. The portal shows only objects an OPM inventory reaches, so it is not a general cluster browser, and it never edits, restarts or deletes anything.

This page assumes you know what a ModuleInstance is and that you run the controller or the `opm` CLI. To start the portal, see [Run the portal locally](/docs/operating/portal/run-the-portal-locally/).

## How it works

### A read API, with the web UI as its first client

The portal's contract is a versioned read API under `/api/v1alpha1`: JSON documents over `GET`, and one server-sent-events stream per browser tab that carries changes to the same documents. The documents are shaped for the portal (an instance, a package, the Platform, a graph, a list of events), never a copy of a custom resource's status. The web UI renders only from these documents, so a script or another tool that reads the API with the same identity sees what the UI shows. The resources are listed in [Portal read API](/docs/reference/portal/read-api/).

### Two values for every app: Controller and Health

Each instance and package, an app for short, carries two values side by side, and the portal never merges them. Each is a circle with a word, so you can read it without its colour.

**Controller** is what the controller's conditions say. The controller sets `Ready=True` when every object of the render was applied; it does not wait for the workloads to come up. The portal therefore shows `Ready=True` as Applied, never as healthy. The other words are Applying, Waiting, Being deleted, Suspended, Suspended by the namespace, Stuck, "Failed, tries again", Failed, Undo failed and, for a state that the portal cannot read or does not know, Not known. An instance the `opm` CLI owns reads By the CLI, because the controller leaves it alone; that is not a fault.

**Health** is the portal's own computation from live objects. Each object in the inventory is judged by the standard Kubernetes status rules, the ones `kstatus` implements. One rule is added: a Pod whose container is waiting with `ErrImagePull`, `ImagePullBackOff`, `CrashLoopBackOff`, `CreateContainerConfigError` or `InvalidImageName` marks the workload that owns it Degraded. So does a container that crashes again and again: one that was started again at least twice, and whose last run ended in a crash after less than ten minutes. It counts as well again once it has run for ten minutes. Until then it says "flapping" beside Degraded, because it can be up at this moment and will probably fall again. And so does a Pod that no node has room for. The results roll up worst first, from objects to components to the instance, as Healthy, Progressing, Degraded, Missing or Not known.

### Home begins with what is wrong

Home lists everything that is wrong: an app that failed or is stuck, one that does not run well, a refused claim, the Platform itself. Each row has a sentence, the message of the cluster and a button that opens it. The number of these rows stands beside Home on every page. A line says what you may not read, so a fault can be missing there.

Below it, Home counts the apps in groups. An app is in the first group that fits: Something is wrong, Not known, On its way, Changed by hand, Suspended, All is well. When you may not read Pods, the line All is well says how many of its apps were judged without them. It also says how many the controller could not compare with what it applied, because a change by hand would not show there. A press on a count opens Installed with exactly those apps. Beside the groups stands the Platform with its state, its versions, its catalogs and its providers, and below them what the controller recorded lately.

### Installed, Providers and Catalogs

**Installed** is one table of every instance and package, with what is wrong first. Filters live in the page address, so a filtered view is a link you can share. Each filter that offers choices lists the values present in the rows you may read, with the number of rows each stands for, and applies as you choose or type; without script, a button applies them. The Module filter matches a module path, and for a package its source. A reader who may list only some namespaces sees no counts for the lists locked to them and types a namespace instead of picking one. Your browser also remembers the light or dark mode you pick and the filters you last used on Installed, per cluster context; see [The portal's security model](/docs/operating/portal/portal-security/).

**Providers** lists the transformer registrations: each claim, its catalog, the app that holds it and the controller's verdict. A provider is any instance or package whose inventory holds a TransformerRegistration. The portal shows the controller's verdict on the claim as it is. Today the controller accepts a claim only from the ModuleInstance its `providerRef` names, so a package that ships one shows as a refused provider, with the controller's reason.

**Catalogs** lists the catalogs the Platform subscribes to, holds in its resolved registry, or a provider claims, and the contracts that no provider brings yet. The page of a catalog shows its contents: each resource, trait and blueprint with a sentence, a link to its page in the documentation, and the apps that use it. For OPM's own catalogs these contents are built into the portal, so it asks nobody for them while it runs. When the cluster uses a version that your portal does not know, the page says so; a newer portal knows it.

### The page of an app

The page opens on **Overview**. When something is wrong, it comes first, in a sentence, with the message and a button that shows the object. Below it stand, calmly, the things that are no fault but that you may want to know:

- An object was changed by hand. The sentence says what to do to keep the change. When the controller gave up putting it back, it counts as wrong.
- The app is suspended, and by whom: by itself, by its namespace, or by both.
- A package waits for another one, with a button that opens the other one.
- The app is being deleted. Its objects go one after the other, so what is missing then is no fault.

**What it is made of** is a tree of the components, the objects the app applied, and what the cluster made of them. A pin with the word "stays" marks an object with the annotation `opmodel.dev/keep`, which OPM never deletes. **About** tells the module, the source, who manages the app, what it uses, and whether it prunes and who decided that. **History** lists the last runs of the controller.

A press on an object opens its details at the right, with the tabs **About**, **Events** and **YAML**. They cover the page on a phone. A Secret has no YAML.

The details of a Service have a line **Endpoints**, such as "2 ready". It is the cluster's count of ready endpoints in the Service's EndpointSlices, read at most ten seconds ago, plus the delay of the control plane. It is not proof that the Service works: a Service with ready endpoints can still answer wrongly. "Could not be read" means that you may not list EndpointSlices, that the portal's role predates the rule that lets it, or that the list failed; the details do not say which, and they never show "0 ready" for a read the portal could not make. No line means that the cluster records no EndpointSlice for the Service. On a Service with `publishNotReadyAddresses` set, the count can include Pods that are not ready.

The other tabs of an app:

- **Graph** draws the same things as the tree.
- **Events** merges the app's own events with those of every object its inventory reaches and every Pod or ReplicaSet below them, so a failed image pull shows without a filter. It follows live. A note says when the events of some objects or namespaces are ones you may not read.
- **Logs** follows one container, the one you pick.
- **Conditions** shows each condition the controller wrote, with what its reason means.
- **Provider** is there for an app that holds a claim, and shows what it provides and who uses it.
- **Versions** is there for an instance that records earlier versions. It says when each ran, whether it was healthy, whether you can go back to it, and the `opm` command that does so. The portal runs nothing itself, and it never shows the settings of a version, because they can hold passwords.

### Every graph edge comes from a recorded field

Each instance and package page draws a graph, from left to right: the app, its components, its inventory objects, then the ReplicaSets, Pods and Jobs found through the owner references below those objects. Each column has its title. Each kind of edge has exactly one source field. The portal never renders a module to find an edge. The read API also serves a Platform graph of catalogs, registrations and the instances that provide them; the pages show the same joins as lists instead, and where a registration's provider and the provider's inventory disagree, both are shown.

### The graph folds what is large

An app of up to 40 boxes stands open. In a larger one each component folds into one box, which says how many objects and Pods it holds and the worst state among them. Components that hold only configuration, such as RBAC rules, CustomResourceDefinitions or webhooks, fold into one box per kind family, so the workloads stay readable. A component that is broken stands open at the top, also one that holds only configuration. A press opens or folds a box where it stands, and several can be open at once. **Open all** and **Fold all** do so for the whole graph. What is open stands in the address and is open in the tree of the Overview too.

A press on any other box opens its details, as in the tree. A red border marks what is broken, a dashed one what the cluster made, and the key below the graph says who applied the rest.

**Fit** sizes the whole graph to the view, and Ctrl or Cmd with the wheel zooms from 10 to 200 percent. The full screen button fills the window. Esc steps back one thing at a time: an open menu, the details, then the full screen.

On a package graph a box beside the package shows the source its `spec.sourceRef` names, read as you, with its own state. It says that the kind is not installed until Flux serves the source kind; that clears within five minutes of installing Flux. The source box is locked when you may not read it, and the portal reads only the three Flux source kinds.

### The page follows the cluster, and says when it does not

The words "read live" in the head of Home say that the page follows changes. Times on a page, such as "4m ago", keep counting without a reload; hold the pointer over one for the exact time in UTC. A request that takes longer than a second draws a thin line along the upper edge. When the stream drops, or the cluster does not answer, a red line stands above the page: "Showing data read 20s ago. Reconnecting." It stays until the page has read the cluster again, not only until the stream is back. When the session expires, the line says so and offers **Reload**, which opens the page with a new stream. When the portal was started again, it knows no earlier session, and the line asks you to open the newest link that `opm-portal serve` printed. When the app of an open page is deleted, the line says that it is not there any more, and the page keeps what it showed last.

A change moves as little as possible. The rows of a list keep their place while the page is open, an open component stays open, and the graph keeps its place and its zoom.

### Events and logs are read when you look

Events about an object are read when you open it, and repeats are folded into one entry with a count. The API server deletes events after a while, an hour by default, so the event list is a recent feed, not a history; the controller's conditions and status history are the record. Pod logs follow one container at a time, only for Pods an inventory reaches, and the portal bounds each log stream itself.

## Why it is built this way

### Why Applied is not healthy

The controller's `Ready` is correct for what it says: the apply succeeded. A rollout can still be broken. When an instance's image tag does not exist, the new Pod cannot pull it while the old replicas keep serving. The Deployment stays available, and the standard status rules call it in progress until its progress deadline passes, about ten minutes later. A single status badge would show green for those ten minutes. The Pod rule makes the instance Degraded within seconds of the Pod reporting its waiting reason, while the controller still reads Applied.

### Why the API comes first

Standalone Kubernetes UIs tend to be abandoned when their UI is the only interface. A read API that other tools can build on outlives any one UI, and making the portal's own UI a real client of it is what keeps the API complete.

### Why the portal keeps a watched view

Answering one instance page by reading each inventory object on request took seven to nine seconds for an instance with about forty objects. The portal therefore watches the four OPM kinds, and the kinds an inventory names while a page needs them, and answers from that view. A kind your identity may get but not list and watch is polled instead, and the details say how old the answer is. So is an object that lost the label `module-instance.opmodel.dev/uuid`, which the portal needs to follow it live.

## Common mistakes

### Applied does not mean it is running

Applied says the controller applied every object. Read Health to learn whether the workloads run.

### An empty list is not an empty cluster

A list you may not read comes back empty and says it is forbidden, with no count of what it hides. A missing permission and a missing object look the same on purpose; see [The portal's security model](/docs/operating/portal/portal-security/).

### Partial health is not healthy

When the portal or you may not read some objects of an instance, its health is computed from the rest and marked partial. A partial Healthy says nothing about the objects left out.

### The portal does not show every object

An object no OPM inventory reaches, such as a Deployment you applied with `kubectl`, is not served, and a request for it is refused like a forbidden one.

## What enforces this

- The portal refuses every Kubernetes verb other than `get`, `list` and `watch` before it sends a request. Its only creates are access reviews the API server answers and does not store.
- The portal refuses a request for an object no inventory reaches, with the same answer a missing permission gets.
- The API server enforces your access: every read is checked for your identity before it is made, against an answer at most 30 seconds old.
- The read API changes only by addition within `v1alpha1`: the portal's CI refuses a change to its OpenAPI document that removes or renames something, unless the change is marked breaking.

> [!NOTE]
> **Direction**
>
> An in-cluster mode, in which people sign in with OIDC and every read is checked for the signed-in user, is a future plan with no date: the portal's [roadmap](https://github.com/open-platform-model/opm-portal/blob/main/ROADMAP.md) lists it under future plans and its [design record](https://github.com/open-platform-model/opm-portal/blob/main/docs/DESIGN.md) holds the decisions. It is not built, and `opm-portal serve` runs local mode only.
