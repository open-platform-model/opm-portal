---
title: "The portal's security model"
description: "What the portal reads, as whom, how local mode keeps other users and web pages out, and what it never shows."
type: explanation
weight: 30
---

When you run the portal on your machine, it reads a cluster as you and shows you only what you could read yourself. In local mode, the only mode built, it reads with your kubeconfig, so your RBAC is the whole boundary: run that way, the portal adds no credential, holds no role of its own and installs nothing in the cluster. What it adds is a set of rules about who may reach it on your machine, what it reads, and what it never shows, even to you.

To try the portal on a shared cluster, the same local mode can also run in a Pod, as the README's [Try it in a cluster](https://github.com/open-platform-model/opm-portal#try-it-in-a-cluster) section shows. There it reads as the Pod's ServiceAccount through a read-only role, not as you, and whoever holds its launch token sees what that ServiceAccount may read. Getting the token takes `pods/log`, and reaching the portal takes `pods/portforward`, in the portal's namespace, so whoever holds those grants holds the portal: treat it as a test tool, not as access checked per person. The built-in `view` role includes `pods/log`, so anyone who may view that namespace, or the whole cluster, can take a token that has not been used yet; log shippers and the node's `/var/log/pods` keep copies of it; and anyone who may patch the Deployment can get a new token with a rollout restart. Open the link right after deploying, since a used token opens nothing, and keep log, port-forward and patch access in that namespace to the people meant to use the portal.

The role also lists EndpointSlices, so the details of a Service can show how many of a Service's endpoints are ready. The portal keeps that one number and shows no address, name, port or node from the slices. In this mode, whoever holds the launch token sees the count for every Service in an inventory, whether or not they may list EndpointSlices themselves.

This page assumes you know Kubernetes RBAC. To start the portal, see [Run the portal locally](/docs/operating/portal/run-the-portal-locally/).

## How it works

### Only your machine can reach it

Local mode listens on a loopback address only and refuses to start on any other address. A port on loopback is still open to every process and every user on the same machine, so loopback alone is not enough. The portal prints a link that carries a one-time launch token. The first request with the token receives a session cookie and the page Home, and the token then works for no other browser. Every later request must carry that cookie. The session lasts at most 12 hours. A request without it is refused with `unauthenticated` before anything is read. Another user on a shared machine, or a process that finds the port, has neither the token nor the cookie.

Local mode listens on `127.0.0.1:7878` unless you pass `--addr`, so the port is fixed and known, not hidden. Reaching the portal still takes the one-time launch token and then the session cookie, which is host-only and `SameSite=Strict`. A cookie is not kept apart per port: browsers scope cookies by host and ignore the port, so another portal, or any other server on `127.0.0.1`, shares the portal's cookie scope.

### What your browser keeps

Your browser keeps two kinds of display preference for the portal's address: the light or dark mode you picked, and the filter query you last used on Installed, stored per cluster context so filters for one cluster are never applied to another. Filters name namespaces, modules and contracts you have already seen; no document, user name, token or access decision is stored. Browser storage belongs to an origin, which includes the port: any other local process that later listens on `127.0.0.1:7878` serves pages from the same origin and can read the stored filter queries. Clear the site's data in the browser to remove them.

### Other web pages cannot use it

A web page you visit in the same browser can send requests to a loopback address. Two defences stop it from reading the cluster through the portal. The portal refuses every request whose `Host` header names anything other than its own loopback address and port, which defeats DNS rebinding, where an attacker's domain is made to resolve to `127.0.0.1`. And the portal refuses every method other than `GET` from another origin, never sets a permissive cross-origin header, and accepts its one `POST`, which changes the topics of a page's own change stream, only as JSON from its own origin. Every response, refusals included, carries a Content-Security-Policy: its pages may load scripts, styles and fonts only from the portal itself, with no inline script or style, and every other response may load nothing, so another site's page can neither read its responses nor run script in them. The scripts, the letters and the contents of OPM's catalogs are built into the binary; nothing loads from the internet. A link to the documentation opens the public site in a new tab, and only when you press it; it sends no referrer.

### Every read is checked before it is made

The portal learns who your kubeconfig authenticates as with a SelfSubjectReview when it starts, and refuses to start when the answer is an empty or anonymous user. Before each read, it asks the API server whether that identity may make it, with a SelfSubjectAccessReview for the exact verb, resource, namespace and name. The API server answers both reviews in its response and stores nothing. Only on an allow does the portal read. A resource you may not read is shown as locked, without being read. A review that fails or times out is never taken as an allow: nothing is read, the request is answered with `upstream_unavailable`, and an item inside a page is marked not readable.

Each answer is cached for up to 30 seconds from when it arrives, for that identity and that exact request. A permission granted or revoked in the cluster therefore takes effect in the portal within about 35 seconds: the 30 seconds an answer is kept, plus up to 5 seconds for the check that produced it. That holds for a change stream or log stream already open too.

The check runs on the request's attributes before anything is looked up. When you may not read a kind in a namespace, the portal gives the same `forbidden` answer whether the object exists or not, and a list you may not read is empty, with no count of what it hides. Inside a page you may read, an object you may not read is marked forbidden instead of failing the page.

### A package's source is read as you

A package's page and graph show the Flux source its `spec.sourceRef` names: whether it is ready, its revision, and whether the cluster serves its kind at all. The portal reads that source as it reads everything else, as you, with `get` only and by name. It reads three kinds, `OCIRepository`, `GitRepository` and `Bucket` in `source.toolkit.fluxcd.io`, chosen by the kind alone as the package controller chooses them, so a `sourceRef` that names another kind is shown as not read, without a review or a read. It looks for the source in the namespace the `sourceRef` names, or else the package's. A user who may read the package in one namespace and not its source in another sees the source locked, and the portal sends no `get` for it. It never reads the source's `secretRef`, and never serves the artifact's URL.

The Ready condition's message, its reason and the artifact's revision are text that Flux wrote from errors it met. The portal serves them in both modes, cut to 1024 Unicode code points for the message and 256 for the reason and the revision. A cut value ends with an ellipsis, and the full text stays in the cluster for `kubectl describe`.

The portal's roles carry no rule for the source kinds. In a Pod run from `deploy/`, the ServiceAccount is the caller, so the source shows locked unless you add a rule for it. In-cluster, a user the cluster allows to get the source sees it as not readable by the portal. The portal asks its discovery client every five minutes, never on a request, whether the cluster serves the three kinds, so "kind not installed" clears within five minutes of Flux being installed.

### Nothing is written

The portal sends `get`, `list` and `watch` requests, and refuses any other verb before it sends it. The two reviews above are its only creates. It never reads a subresource that opens a channel into a workload, such as `exec`, `attach`, `portforward` or `proxy`.

### No Secret data, and no values

The portal never reads a Secret, in any mode. An inventory entry that names a Secret shows as withheld, and does not make the instance's health partial.

The portal does not show an instance's or a package's `spec.values`. It does not show the settings of earlier versions either: when an instance records them in `status.revisions`, the portal shows each version without its `values`. It also removes the `kubectl.kubernetes.io/last-applied-configuration` annotation from every object it serves, because a client-side apply copies the full values into it. Values are hidden as a whole because nothing in the stored values marks which of them are secret: the marks live in the module's schema.

Hiding the values does not hide what they became. A value a module renders into an object that is not a Secret, such as a ConfigMap entry or a container's environment variable, is readable to anyone who may read that object, in the portal as with `kubectl`. To keep a value out of reach, the module has to render it into a Secret.

### Messages are shown as written

In local mode, condition messages, status history and event notes are shown exactly as the controller and the API server wrote them. The portal does not remove secret values from them. This reveals nothing new: anyone who can open the portal can read the same text with `kubectl` and your kubeconfig. All cluster text, log lines included, is treated as untrusted and escaped before it reaches a page.

## Why it is built this way

### Why check first instead of reading and handling the refusal

The portal could send every read and turn the API server's refusal into a locked node. Checking first lets a page show what is locked before anything is read. It also keeps one place where access is decided, apart from the reads.

### Why a launch token on loopback

Notebook servers use the same defence for the same reason: loopback keeps the network out but not the other processes and users of the machine. A token that works once, traded for a cookie, ties the portal to the browser you opened it in.

## Common mistakes

### Hidden values are not hidden secrets

The portal hides `spec.values`, but a password a module renders into a ConfigMap or an environment variable is shown to anyone who may read that object. Read what your modules render before you rely on the portal for secrecy.

### Locked does not mean missing

A locked or forbidden item may exist. The portal answers the same for both on purpose, so a refusal tells you nothing about whether the object is there.

### The portal does not widen your access

The portal reads as you. If `kubectl auth can-i` says no, the portal shows the resource as locked.

## What enforces this

- The portal refuses to listen on any address other than loopback, refuses a request without the session cookie or after the session ends, and refuses a request whose `Host` is not its own address and port.
- The portal refuses any verb other than `get`, `list` and `watch`, any read of `secrets`, and any `exec`, `attach`, `portforward` or `proxy` subresource, before a request is sent.
- The API server decides every SelfSubjectAccessReview, from your RBAC.
- The portal's read model drops `spec.values`, the `values` in `status.revisions` and the last-applied annotation before it stores an object, so no response can carry them.
- Nothing stops a module from rendering a value into a ConfigMap or an environment variable. That is the module author's choice.

> [!NOTE]
> **Direction**
>
> An in-cluster mode, with OIDC sign-in and a SubjectAccessReview for the signed-in user before every read, is a future plan with no date, listed in the portal's [roadmap](https://github.com/open-platform-model/opm-portal/blob/main/ROADMAP.md) and decided in its [design record](https://github.com/open-platform-model/opm-portal/blob/main/docs/DESIGN.md), and is not built. It would swap the self review for a review of the signed-in user in the one place access is decided, without changing a read path. It would send no self review: inside a cluster, a SelfSubjectAccessReview answers for the portal's own ServiceAccount, and a check that answers for the portal would let anyone read what the portal may read. The controller does not remove secret values from its messages, so that mode will show the reason of every condition and history entry the controller writes and of every event it reports, with the portal's explanation of it, and never the controller's message text, until the controller does. Text the kubelet and other controllers write, such as the note that an image cannot be pulled, will still be shown as written: it is not the controller's, and it is what tells you how to fix a failing workload.
