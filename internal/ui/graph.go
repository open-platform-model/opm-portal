package ui

import (
	"net/url"
	"strings"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// What the pages know about the nodes of a graph document. levels.go draws it.

// kindText names node kinds for people.
var kindText = map[string]string{
	"instance":  "Instance",
	"package":   "Package",
	"module":    "Module",
	"source":    "Source",
	"component": "Component",
	"object":    "Object",
	"runtime":   "Runtime",
	"group":     "Group",
}

// familyText names a configuration group's family. A family this version
// does not know reads "Configuration".
var familyText = map[string]string{
	"crds":     "CRDs",
	"rbac":     "RBAC",
	"webhooks": "Webhook configuration",
	"other":    "Other configuration",
}

// The node kinds and group kinds the pages branch on.
const (
	kindObject         = "object"
	kindSource         = "source"
	kindRuntime        = "runtime"
	groupConfiguration = "configuration"
	standingActive     = "active"
	slugInactive       = "inactive"
	textRemovalBlocked = "Removal blocked"
	configGroupPrefix  = "grp:configuration/"
	podGroupPrefix     = "grp:pods/"
)

func isConfigGroup(id string) bool { return strings.HasPrefix(id, configGroupPrefix) }

// chain returns id, its ancestors (edges walked backward) and its
// descendants (edges walked forward). It is two directed walks, not an
// undirected closure: a closure would light every node joined to any
// ancestor, such as a Pod's Service sibling through the shared component.
func chain(edges []v1.GraphEdge, id string) map[string]bool {
	back, forward := map[string][]string{}, map[string][]string{}
	for i := range edges {
		e := &edges[i]
		back[e.To] = append(back[e.To], e.From)
		forward[e.From] = append(forward[e.From], e.To)
	}
	out := map[string]bool{id: true}
	for _, next := range []map[string][]string{back, forward} {
		seen := map[string]bool{id: true}
		stack := []string{id}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, m := range next[n] {
				if !seen[m] {
					seen[m] = true
					out[m] = true
					stack = append(stack, m)
				}
			}
		}
	}
	return out
}

// graphHandoff is the Graph tab spotlighting node id, with group expanded
// and fitted when the node is folded into one.
func graphHandoff(base, id, group string) string {
	q := url.Values{"tab": {tabGraph}, "focus": {id}}
	if group != "" {
		q.Set("expand", group)
		q.Set("fit", group)
	}
	return base + "?" + q.Encode()
}

// restingNode is the node whose panel a page shows when nothing is
// selected: the first held registration, by name, that the caller may read
// and whose claim needs attention (refused, pending, accepted but not
// active, or removal blocked), and otherwise the owner's own node.
func restingNode(g *v1.Graph) *v1.GraphNode {
	var first *v1.GraphNode
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if n.Registration == nil || (n.Access != "" && n.Access != v1.AccessOK) {
			continue
		}
		if slug, _ := standingOf(n.Registration); slug == standingActive || slug == unknownWord {
			continue
		}
		if first == nil || registrationName(n) < registrationName(first) {
			first = n
		}
	}
	if first != nil {
		return first
	}
	return findNode(g, g.Root)
}

func registrationName(n *v1.GraphNode) string {
	if n.Ref != nil {
		return n.Ref.Name
	}
	return n.Label
}

// standingOf is a registration's standing as a class suffix and a status
// line: what the controller wrote, never one the portal computed.
func standingOf(r *v1.GraphRegistration) (slug, text string) {
	switch r.Verdict {
	case verdictRemovalBlocked:
		return "blocked", textRemovalBlocked
	case verdictAccepted:
		if r.Active {
			return standingActive, "Accepted · active"
		}
		return slugInactive, "Accepted · not active"
	case verdictRefused:
		return standingRefused, firstOf(r.Reason, "Refused")
	case verdictPending:
		return "pending", firstOf(r.Reason, "Pending")
	}
	return unknownWord, wordUnknown
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func sourceStatus(s *v1.SourceState) string {
	switch s.State {
	case "ready":
		if s.Revision != "" {
			return "Artifact ready · " + nodeRevision(s.Revision)
		}
		return "Artifact ready"
	case "notReady":
		return firstOf(s.Reason, "Not ready")
	case "noArtifact":
		return "No artifact yet"
	case "kindNotServed":
		return "Kind not installed"
	case "notFound":
		return "Not found"
	case "unsupportedKind":
		return "Not read by the portal"
	}
	return wordUnknown
}

// nodeRevision keeps the start of a digest ("sha256:0123456789ab" reads
// "0123456") and any other revision as it is, clipped.
func nodeRevision(rev string) string {
	if i := strings.LastIndex(rev, ":"); i >= 0 {
		return string([]rune(rev[i+1:])[:min(7, len([]rune(rev[i+1:])))])
	}
	return clipMiddle(rev, 12)
}

// qualified is a node's name as namespace/name.
func qualified(n *v1.GraphNode) string {
	if n.Ref != nil && n.Ref.Name != "" && n.Group == nil {
		if n.Ref.Namespace != "" {
			return n.Ref.Namespace + "/" + n.Ref.Name
		}
		return n.Ref.Name
	}
	return n.Label
}

// clipEnd shortens s to n characters, keeping its head.
func clipEnd(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// clipMiddle shortens s to n characters, keeping its head and its longer
// tail around an ellipsis: names that share a prefix differ at the end.
func clipMiddle(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	head := (n - 1) * 2 / 5
	tail := n - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

// findNode returns the node with id, or nil.
func findNode(g *v1.Graph, id string) *v1.GraphNode {
	for i := range g.Nodes {
		if g.Nodes[i].ID == id {
			return &g.Nodes[i]
		}
	}
	return nil
}
