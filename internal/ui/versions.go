package ui

import (
	"fmt"
	"strconv"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The tab Versions of an instance: what was applied before, and how to go back
// to it. Nothing here shows the settings of a version, because they
// can hold passwords.

// versionsTab is the table, the newest version first.
type versionsTab struct {
	Rows []versionRow
	// Command brings back the version that goBackTo names, empty without one.
	Command string
}

// versionRow is one version.
type versionRow struct {
	v1.Revision
	// Runs: it is the newest.
	Runs bool
	Back wayBack
}

// wayBack says whether one can go back to a version, and why not.
type wayBack struct {
	Word, Why string
	// Fields name what would be missing.
	Fields []string
}

func versionsOf(v *ownerView) *versionsTab {
	t := &versionsTab{}
	for i, r := range v.Instance.Revisions {
		t.Rows = append(t.Rows, versionRow{Revision: r, Runs: i == 0, Back: wayBackTo(&r)})
	}
	if n := goBackTo(v.Instance.Revisions); n != 0 {
		t.Command = "opm instance rollback " + v.Name + " " + strconv.FormatInt(n, 10) + " -n " + v.Namespace
	}
	return t
}

// goBackTo is the number of the newest version that was healthy and that can be
// built again, without the one that runs and without those that somebody went
// back from: the command must not lead forward to what was just left. 0 is for
// none. opm without a number also compares the settings of the versions. The
// portal does not know them, so here two versions are the same only where one
// brought the other back.
func goBackTo(list []v1.Revision) int64 {
	// same is the first version that each one is the same as. An older version
	// comes later in the list and has the smaller number.
	same := map[int64]int64{}
	for i := len(list) - 1; i >= 0; i-- {
		n, from := list[i].Revision, list[i].RestoredFrom
		switch first, known := same[from]; {
		case from == 0:
			same[n] = n
		case known:
			same[n] = first
		default:
			same[n] = from
			same[from] = from
		}
	}
	// passed says of each version met so far whether it is passed over. The last
	// time that it ran decides: whoever applied it again after they left it
	// wanted it.
	passed := map[int64]bool{}
	for i, r := range list {
		first := same[r.Revision]
		if _, met := passed[first]; !met {
			passed[first] = i == 0 || list[i-1].RestoredFrom != 0 && list[i-1].Revision == r.Revision+1
		}
		if !passed[first] && r.HealthyAt != nil && r.Restore == v1.RestoreExact {
			return r.Revision
		}
	}
	return 0
}

// wayBackTo puts the recorded word for a restore into the words of the
// page. A word that the portal does not know is shown and never means yes.
func wayBackTo(r *v1.Revision) wayBack {
	const no = "Not possible"
	switch r.Restore {
	case v1.RestoreExact:
		return wayBack{Word: "Possible"}
	case v1.RestorePackageFields:
		why := "files of the app set more fields, and they would be missing"
		if n := len(r.PackageFields); n > 0 {
			why = fmt.Sprintf("files of the app set %d more %s", n, plural(n, "field", "fields"))
		}
		return wayBack{Word: no, Why: why, Fields: r.PackageFields}
	case v1.RestoreLocalModule:
		return wayBack{Word: no, Why: "its module came from files, and no registry has it"}
	case v1.RestoreTooLarge:
		return wayBack{Word: no, Why: "its settings were too large to keep"}
	case "":
		return wayBack{Word: notKnown}
	}
	return wayBack{Word: notKnown, Why: "the controller says " + r.Restore}
}
