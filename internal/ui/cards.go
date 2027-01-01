package ui

import (
	"strconv"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The instance and package page's summary cards: the Applied, Health and
// Provider axes as state blocks (portal:D19:R3), and the identity card's
// facts. Every word and number on a card comes from a recorded field; a
// sentence the controller did not write is never phrased as its verdict
// (design.md decision 2).

// Applied states the UI knows that carry a hue of their own.
const (
	stateApplied     = "Applied"
	stateReconciling = "Reconciling"
	stateFailed      = "Failed"
	stateStalled     = "Stalled"
	stateSuspended   = "Suspended"
	stateManaged     = "ManagedExternally"
)

// Health states.
const (
	healthHealthy     = "Healthy"
	healthProgressing = "Progressing"
	healthDegraded    = "Degraded"
	healthMissing     = "Missing"
)

// Hues of the state block that more than one card draws, and the hue and the
// word of a state the UI does not know.
const (
	hueProgressing = "progressing"
	hueDegraded    = "degraded"
	hueUnknown     = "unknown"
	wordUnknown    = "Unknown"
	wordActive     = "Active"
	ownerCLI       = "cli"
	outcomeFailed  = "Failed"
	outcomeOK      = "Succeeded"
)

// platformRead is the Platform document as an owner page reads it: the
// Provider card needs it on every tab, the Provider tab reuses it.
type platformRead struct {
	Doc v1.Platform
	// Read: the document was read; Locked: the caller may not read the
	// Platform; Problem: another failure.
	Read    bool
	Locked  bool
	Problem *v1.Problem
}

func (p *platformRead) registration(name string) *v1.Registration {
	if p == nil || !p.Read {
		return nil
	}
	for i := range p.Doc.Registrations {
		if p.Doc.Registrations[i].Name == name {
			return &p.Doc.Registrations[i]
		}
	}
	return nil
}

// ownerRef is the owner as an event names it.
func (v *ownerView) ownerRef() v1.ObjectRef {
	return v1.ObjectRef{Group: "opmodel.dev", Kind: v.Kind.objectKind(), Namespace: v.Namespace, Name: v.Name}
}

// --- Applied ---

// failedRun is the trailing run of failed attempts: History is newest first,
// so it is the count of failed entries before the first that is not.
func failedRun(history []v1.HistoryEntry) int {
	n := 0
	for i := range history {
		if history[i].Outcome != outcomeFailed {
			break
		}
		n++
	}
	return n
}

// humanInterval says a Go duration the way a person reads it: "1 min",
// "90 s", "2 h". A value that is not a duration is shown as written.
func humanInterval(s string) string {
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return s
	}
	switch {
	case d%time.Hour == 0:
		return strconv.FormatInt(int64(d/time.Hour), 10) + " h"
	case d%time.Minute == 0:
		return strconv.FormatInt(int64(d/time.Minute), 10) + " min"
	case d%time.Second == 0:
		return strconv.FormatInt(int64(d/time.Second), 10) + " s"
	}
	return s
}

func (v *ownerView) inventoryCount() int64 {
	switch {
	case v.Instance != nil:
		return v.Instance.InventoryCount
	case v.Package != nil:
		return v.Package.InventoryCount
	}
	return 0
}

// attempts says "attempt" or "N attempts" with the count.
func attempts(n int) string {
	if n == 1 {
		return "attempt"
	}
	return itoa(int64(n)) + " attempts"
}

// --- Health ---

func healthTotal(c v1.HealthCounts) int {
	return c.Healthy + c.Progressing + c.Degraded + c.Missing + c.Unknown
}

// --- Provider ---

// --- Identity ---
