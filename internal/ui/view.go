package ui

import (
	"fmt"
	"html/template"
	"math"
	"net/url"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// unknownWord stands in wherever a value is missing or not one the portal knows.
const unknownWord = "unknown"

// wordLocked is the word shown, and read aloud, where a source is locked.
const wordLocked = "locked"

// lockedWord stands where the state of something that may not be read would.
const lockedWord = "Locked"

// appliedValues are the applied states the UI knows, in the order the pages
// list them. Any other value is shown as unknown, never as an error
// (portal:D2:R3).
var appliedValues = []string{"Applied", "Reconciling", "Failed", "Stalled", "Suspended", "ManagedExternally", "Unknown"}

// healthValues are the health states the UI knows, in order.
var healthValues = []string{"Healthy", "Progressing", "Degraded", "Missing", "Unknown"}

// accessText says why something is locked.
func accessText(access string) string {
	switch access {
	case v1.AccessForbidden:
		return "Locked: you may not read this."
	case v1.AccessNotReadable:
		return "Locked: the portal cannot read this right now."
	case v1.AccessWithheld:
		return "Withheld: the portal never reads Secret data."
	}
	return "Locked: the portal does not know this access value."
}

// stamp is a time as the pages show it: absolute in the datetime attribute
// and the tooltip, relative in the text.
type stamp struct {
	ISO      string
	Absolute string
	Relative string
}

func (h *Handler) stamp(t *time.Time) *stamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return &stamp{
		ISO:      t.UTC().Format(time.RFC3339),
		Absolute: t.UTC().Format("2006-01-02 15:04:05 UTC"),
		Relative: relative(h.cfg.Now().Sub(*t)),
	}
}

func relative(d time.Duration) string {
	switch {
	case d < 0:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(math.Floor(d.Hours()/24)))
}

// refText names an object the way kubectl does: kind[.group] ns/name.
func refText(r v1.ObjectRef) string {
	kind := r.Kind
	if r.Group != "" {
		kind += "." + r.Group
	}
	if r.Namespace != "" {
		return kind + " " + r.Namespace + "/" + r.Name
	}
	return kind + " " + r.Name
}

// refQuery is the query naming an object for the object and events
// resources.
func refQuery(r v1.ObjectRef) url.Values {
	q := url.Values{"kind": {r.Kind}, "name": {r.Name}}
	if r.Group != "" {
		q.Set("group", r.Group)
	}
	if r.Namespace != "" {
		q.Set("namespace", r.Namespace)
	}
	return q
}

// segments cuts s after every dot and slash, so a template can let a long
// reference wrap only there.
func segments(s string) []string {
	var out []string
	start := 0
	for i, r := range s {
		if r == '.' || r == '/' {
			out = append(out, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// plural picks the word for n.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// isSecret reports whether r is a core Secret, which the portal never
// reads.
func isSecret(r v1.ObjectRef) bool { return r.Group == "" && r.Kind == "Secret" }

var funcs = template.FuncMap{
	"circle":   circle,
	"navPages": navPages,
	"join":     strings.Join,
	"segments": segments,
	"plural":   plural,
	"nodeKey":  nodeKey,
	"timeOf":   func(t time.Time) *time.Time { return &t },
	"add":      func(a, b int) int { return a + b },
}

// newestFirst orders two event times newest first, an event with no time
// last.
func newestFirst(x, y *time.Time) int {
	switch {
	case x == nil && y == nil:
		return 0
	case x == nil:
		return 1
	case y == nil:
		return -1
	}
	return y.Compare(*x)
}

// link is one plain link: the words and where they go.
type link struct {
	Text string
	Href string
}
