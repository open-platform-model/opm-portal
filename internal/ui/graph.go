package ui

import (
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

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// nodeRevision keeps the start of a digest ("sha256:0123456789ab" reads
// "0123456") and any other revision as it is, clipped.
func nodeRevision(rev string) string {
	if i := strings.LastIndex(rev, ":"); i >= 0 {
		return string([]rune(rev[i+1:])[:min(7, len([]rune(rev[i+1:])))])
	}
	return clipMiddle(rev, 12)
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
