package ui

import (
	"slices"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// group is what an app is counted under: the first of these that fits.
type group string

const (
	groupWrong     group = "wrong"
	groupUnknown   group = "unknown"
	groupWorking   group = "working"
	groupChanged   group = "changed"
	groupSuspended group = "suspended"
	groupFine      group = "fine"
)

// groupWord is one group with its words.
type groupWord struct {
	Group group
	Word  string
}

// changedWord is what an app is called that somebody changed.
const changedWord = "Changed by hand"

// groupWords are the groups in the order of the pages, what is wrong first.
var groupWords = []groupWord{
	{groupWrong, "Something is wrong"},
	{groupUnknown, notKnown},
	{groupWorking, "On its way"},
	{groupChanged, changedWord},
	{groupSuspended, "Suspended"},
	{groupFine, "All is well"},
}

// rank is the place of g in the order of the pages.
func (g group) rank() int {
	for i, w := range groupWords {
		if w.Group == g {
			return i
		}
	}
	return len(groupWords)
}

// groupOf decides the group of an app from what the controller says, what the
// portal sees running, and the claims the app holds. It is the one place that
// decides it: the order of Installed and its filter both ask here.
func groupOf(a *installedRow) group {
	if goesAway(a.Reconcile) {
		// Its objects go one after the other, so what is missing or ends now is
		// no fault.
		return groupWorking
	}
	health, _ := wordOf(healthWords, a.Health.State)
	signs := append(make([]string, 0, 2+len(a.ProviderOf)), controllerStanding(a.Reconcile, a.Suspended).Circle)
	// Before the first apply there is nothing whose health could be known.
	if !a.nothingYet() || health.Circle != circleUnknown {
		signs = append(signs, health.Circle)
	}
	for _, c := range a.ProviderOf {
		signs = append(signs, claimState(c).Circle)
	}
	if leftOut(a.Health.Counts) {
		signs = append(signs, circleUnknown)
	}
	switch {
	case slices.Contains(signs, circleError):
		return groupWrong
	case slices.Contains(signs, circleUnknown):
		return groupUnknown
	case slices.Contains(signs, circleWork):
		return groupWorking
	case changedByHand(a.Reconcile):
		return groupChanged
	case slices.Contains(signs, circleStopped):
		return groupSuspended
	}
	return groupFine
}

// leftOut says that a health was judged without an object that it should count:
// the reader may not read it, or the read failed, and it can be the broken one.
// Pods that could not be read are no such object, because the workload above
// them was judged by what it says itself.
func leftOut(c v1.HealthCounts) bool { return c.Forbidden+c.NotReadable > 0 }

// claimState is the standing of a registration that an app holds, as the
// controller wrote it and never as the portal computed it
// (portal:D15:R2/R4).
func claimState(c v1.ProviderClaim) standing {
	s := standing{Axis: "claim", Name: "Claim", Title: c.Registration}
	if c.Access != v1.AccessOK {
		s.Circle, s.Word, s.Title = circleUnknown, "claim locked", accessText(c.Access)
		if c.Access == v1.AccessNotReadable {
			s.Word = "claim not known"
		}
		return s
	}
	switch {
	case c.Verdict == verdictRefused:
		s.Circle, s.Word = circleError, "claim refused"
	case c.Verdict == verdictPending:
		s.Circle, s.Word = circleWork, "claim waiting"
	case c.Verdict == verdictRemovalBlocked:
		s.Circle, s.Word = circleWork, "removal blocked"
	case c.Verdict == verdictAccepted && c.Active:
		s.Circle, s.Word = circleDone, "provider"
	case c.Verdict == verdictAccepted:
		// Nothing of it is there yet.
		s.Circle, s.Word = circleWork, "accepted, not active"
	default:
		s.Circle, s.Word = circleUnknown, "claim not known"
	}
	if c.Reason != "" {
		s.Title += ": " + c.Reason
	}
	return s
}
