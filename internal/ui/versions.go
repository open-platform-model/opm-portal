package ui

import (
	"fmt"
	"strconv"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// The tab Versions of an instance: what the controller applied before, and how
// to go back to it. Nothing here shows the settings of a version, because they
// can hold passwords.

// versionsTab is the table, the newest version first.
type versionsTab struct {
	Rows []versionRow
	// Command brings back the newest version before this one that was healthy,
	// empty where there is none.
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
		if i > 0 && t.Command == "" && r.HealthyAt != nil && r.Restore == v1.RestoreExact {
			t.Command = "opm instance rollback " + v.Name + " " + strconv.FormatInt(r.Revision, 10) + " -n " + v.Namespace
		}
	}
	return t
}

// wayBackTo puts the word of the controller for a restore into the words of the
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
