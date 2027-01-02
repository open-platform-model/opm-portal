package ui

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// ownerKind is what an owner page is about: a ModuleInstance or a
// ModulePackage.
type ownerKind struct {
	Path   string // instances or packages
	Title  string // Instance or Package
	Plural string // Instances or Packages
	Topic  string // instance or package
}

var (
	instanceKind = ownerKind{Path: "instances", Title: "Instance", Plural: "Instances", Topic: "instance"}
	packageKind  = ownerKind{Path: "packages", Title: "Package", Plural: "Packages", Topic: "package"}
)

// eventsView is a recent-activity feed and where it is refreshed from.
type eventsView struct {
	Problem *v1.Problem
	Items   []v1.Event
	// About names the object the feed is about, when it is not the page's.
	About string
	// Follow is the events topic the feed follows, if any.
	Follow string
	// Partial is true when the feed left out what the caller could not read.
	Partial bool
	// Read is when the handler rendered the feed, and Reload the address that
	// renders it again: the note of a panel view that has gone stale.
	Read   *time.Time
	Reload string
}

// signIn answers a request the read API did not authenticate.
func (h *Handler) signIn(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusUnauthorized, "message", page{Title: "Sign in", NoSession: true, Main: message{
		Heading: "You are not signed in",
		Text: "This browser holds no live session for this portal. Open the newest link that opm-portal serve printed, " +
			"or start it again for a new one.",
		Code: v1.CodeUnauthenticated,
	}})
}

// unauthenticated reports whether a read was refused for want of a session.
func unauthenticated(p *v1.Problem) bool { return p != nil && p.Code == v1.CodeUnauthenticated }

// problemStatus is the page status a main document's problem gives. A
// forbidden document renders as a locked region of a page that was served
// as asked, so it is 200, as the read API answers a list the caller may
// not read; the others keep the API's status.
func problemStatus(p *v1.Problem) int {
	if p == nil || p.Code == v1.CodeForbidden {
		return http.StatusOK
	}
	if p.Status >= 400 && p.Status <= 599 {
		return p.Status
	}
	return http.StatusServiceUnavailable
}

// listRedirect answers a former list page with 308 to Installed filtered
// by its kind, keeping its namespace (portal:D17:R1).
func listRedirect(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := url.Values{"kind": {kind}}
		if ns := r.URL.Query().Get("namespace"); ns != "" {
			q.Set("namespace", ns)
		}
		http.Redirect(w, r, "/installed?"+q.Encode(), http.StatusPermanentRedirect)
	}
}

func nsQuery(ns string) url.Values {
	if ns == "" {
		return nil
	}
	return url.Values{"namespace": {ns}}
}

// dnsLabel reports whether s could be a namespace: a DNS-1123 label.
func dnsLabel(s string) bool {
	if s == "" || len(s) > 63 {
		return false
	}
	for i, c := range s {
		alnum := c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
		if !alnum && (c != '-' || i == 0 || i == len(s)-1) {
			return false
		}
	}
	return true
}

func appendUnique(list []string, more ...string) []string {
	for _, s := range more {
		if s != "" && !slices.Contains(list, s) {
			list = append(list, s)
		}
	}
	return list
}

// --- Owner pages ---

// logPane is one container's log, followed on its log topic.
type logPane struct {
	ID        string
	Topic     string
	Pod       string
	Container string
	Previous  string
	// PodValue names the Pod in the Events resource filter; Reason is the
	// Pod's health reason, which says whether the container has started.
	PodValue string
	Reason   string
}

func (k ownerKind) base(ns, name string) string {
	return "/" + k.Path + "/" + url.PathEscape(ns) + "/" + url.PathEscape(name)
}

// logPanes lists one pane per container of every Pod below the inventory.
func logPanes(cs []v1.Component) []logPane {
	var out []logPane
	for i := range cs {
		for j := range cs[i].Objects {
			for k := range cs[i].Objects[j].Children {
				ch := &cs[i].Objects[j].Children[k]
				if !isPod(ch.Ref) {
					continue
				}
				for _, c := range ch.Containers {
					topic := "log:" + ch.Ref.Namespace + "/" + ch.Ref.Name + "/" + c
					out = append(out, logPane{ID: logID(ch.Ref.Name, c), Topic: topic, Previous: topic + "/previous", Pod: ch.Ref.Name, Container: c,
						PodValue: resourceValue(ch.Ref), Reason: ch.Health.Reason})
				}
			}
		}
	}
	return out
}

func isPod(r v1.ObjectRef) bool { return r.Kind == "Pod" && r.Group == "" }

// logLink is the Logs tab opened on the pane id: ?tab=logs&log=<id>.
func logLink(base, id string) string {
	return base + "?tab=" + tabLogs + "&log=" + url.QueryEscape(id)
}

// logID is the id of a container's log pane.
func logID(pod, container string) string { return domID("log", pod, container) }

// domID joins parts into an element id. The ids it makes reach a page
// only for a Pod's containers (logID: Pod names and container names, both
// DNS labels) and for a workload's old-revisions fold (objectViewOf: an
// object that has old ReplicaSets, so its group, kind, namespace and name
// follow DNS and identifier rules). None of those parts hold an underscore
// or whitespace, so joining them with an underscore keeps ids of different
// parts apart: Pod a-b's container c and Pod a's container b-c differ. A
// name validated only as a path segment, such as an RBAC role's, may hold
// other characters, so an id rendered for such an object needs another
// separator.
func domID(prefix string, parts ...string) string {
	return prefix + "_" + strings.Join(parts, "_")
}

// containersOf maps each Pod below cs to its first container.
func containersOf(cs []v1.Component) func(string) string {
	first := map[string]string{}
	for i := range cs {
		for j := range cs[i].Objects {
			for k := range cs[i].Objects[j].Children {
				ch := &cs[i].Objects[j].Children[k]
				if isPod(ch.Ref) && len(ch.Containers) > 0 {
					first[ch.Ref.Name] = ch.Containers[0]
				}
			}
		}
	}
	return func(pod string) string { return first[pod] }
}

// objectYAML is the YAML view of one object.
type objectYAML struct {
	Problem *v1.Problem
	Ref     v1.ObjectRef
	Text    string
	YAML    string
	// Read is when the handler rendered the view, and Reload the address that
	// renders it again: the note of a panel view that has gone stale.
	Read   *time.Time
	Reload string
}

// events reads one feed.
func (h *Handler) events(r *http.Request, path string, q url.Values) eventsView {
	var doc v1.EventList
	var ev eventsView
	ev.Problem = h.fetch(r, path, q, &doc)
	ev.Items = doc.Items
	ev.Partial = doc.Partial
	return ev
}
