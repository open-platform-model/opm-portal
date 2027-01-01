// Package catalogs knows what the catalogs of OPM hold: each resource, trait
// and blueprint of each minor version, with its sentence and the address of
// its documentation. The cluster records a catalog by path and version only.
//
// The data are part of the binary, so nothing is fetched while the portal
// runs. `task catalogs:update` writes them from the signed documentation
// bundles of the catalog.
package catalogs

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The kinds of a member.
const (
	Resource  = "resource"
	Trait     = "trait"
	Blueprint = "blueprint"
)

// Member is one resource, trait or blueprint of a catalog.
type Member struct {
	// Kind is resource, trait or blueprint.
	Kind string
	// Name and Version are the parts of the name as people say it, such as
	// container and v1beta2.
	Name    string
	Version string
	// Contract is the full name, as an app records that it uses it.
	Contract string
	// Sentence says what it is.
	Sentence string
	// Page is the address of its documentation in this version.
	Page string
	// ByProvider: an app that is a provider has to bring it, the catalog alone
	// does not.
	ByProvider bool
}

// Catalog is one catalog in one minor version.
type Catalog struct {
	// Path names the catalog with its major version.
	Path string
	// Minor is the minor version, such as 4.11.
	Minor string
	// Docs is the address of its documentation.
	Docs    string
	Members []Member
}

// Use is a catalog that the Platform uses, in the version that it uses.
type Use struct{ Path, Version string }

// File is the form of the data in catalogs.json.
type File struct {
	// Docs is the address of the overview of all versions.
	Docs string `json:"docs"`
	// Path names the catalog without its major version.
	Path     string        `json:"path"`
	Versions []FileVersion `json:"versions"`
}

// FileVersion is one minor version in the data.
type FileVersion struct {
	Path    string       `json:"path"`
	Minor   string       `json:"minor"`
	Members []FileMember `json:"members"`
}

// FileMember is a member in the data. Page is the part of its address below
// the one of the version.
type FileMember struct {
	Kind       string `json:"kind"`
	Contract   string `json:"contract"`
	Sentence   string `json:"sentence"`
	Page       string `json:"page"`
	ByProvider bool   `json:"byProvider,omitempty"`
}

//go:embed catalogs.json
var data []byte

// load reads the data once. They are part of the binary and held by a test, so
// data that cannot be read are a fault of the build.
var load = sync.OnceValue(func() File {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		panic(fmt.Sprintf("reading the embedded catalogs: %v", err))
	}
	return f
})

// Contents is what the catalog path holds in version. known is false for a
// version that the portal does not hold, and for a catalog that is not one of
// OPM. The nearest version is never taken in its place.
func Contents(path, version string) (c Catalog, known bool) {
	minor, ok := minorOf(version)
	if !ok {
		return Catalog{}, false
	}
	f := load()
	for i := range f.Versions {
		v := &f.Versions[i]
		if v.Path != path || v.Minor != minor {
			continue
		}
		c = Catalog{Path: path, Minor: minor, Docs: f.Docs + minor + "/", Members: make([]Member, 0, len(v.Members))}
		for _, m := range v.Members {
			name, ver := split(m.Contract)
			c.Members = append(c.Members, Member{
				Kind: m.Kind, Name: name, Version: ver, Contract: m.Contract, Sentence: m.Sentence,
				Page: c.Docs + m.Page + "/", ByProvider: m.ByProvider,
			})
		}
		return c, true
	}
	return Catalog{}, false
}

// Overview is the address of the documentation of all versions of the catalog
// path. It is empty for a catalog that is not one of OPM.
func Overview(path string) string {
	if f := load(); family(path) == f.Path {
		return f.Docs
	}
	return ""
}

// Names reports whether the full name contract is one of the catalog path, by
// its name alone.
func Names(path, contract string) bool {
	return strings.HasPrefix(contract, family(path)+"/")
}

// Find is the one member that contract is among the catalogs in use. When two
// of them hold it, the one of the higher version counts.
func Find(contract string, uses []Use) (Member, bool) {
	m, _, ok := find(contract, uses)
	return m, ok
}

// Holder is the catalog in use that Find takes the member from.
func Holder(contract string, uses []Use) (Use, bool) {
	_, u, ok := find(contract, uses)
	return u, ok
}

func find(contract string, uses []Use) (Member, Use, bool) {
	sorted := slices.Clone(uses)
	slices.SortStableFunc(sorted, func(a, b Use) int { return compare(b.Version, a.Version) })
	for _, u := range sorted {
		c, known := Contents(u.Path, u.Version)
		if !known {
			continue
		}
		for _, m := range c.Members {
			if m.Contract == contract {
				return m, u, true
			}
		}
	}
	return Member{}, Use{}, false
}

// family is the path of a catalog without its major version.
func family(path string) string {
	f, _, _ := strings.Cut(path, "@")
	return f
}

// split is the last part of a full name, and the version behind it.
func split(contract string) (name, version string) {
	name, version, _ = strings.Cut(contract[strings.LastIndex(contract, "/")+1:], "@")
	return name, version
}

// numbers are the three numbers of a release. A prerelease is none, and
// neither is anything else.
func numbers(version string) (n [3]int, ok bool) {
	version, _, _ = strings.Cut(strings.TrimPrefix(version, "v"), "+")
	parts := strings.Split(version, ".")
	if len(parts) != len(n) {
		return n, false
	}
	for i, p := range parts {
		v, err := strconv.ParseUint(p, 10, 31)
		if err != nil || strconv.FormatUint(v, 10) != p {
			return n, false
		}
		n[i] = int(v)
	}
	return n, true
}

// minorOf is the minor version of a release, such as 4.11 for 4.11.2.
func minorOf(version string) (string, bool) {
	n, ok := numbers(version)
	return fmt.Sprintf("%d.%d", n[0], n[1]), ok
}

// compare orders two versions. One that is no release comes first.
func compare(a, b string) int {
	x, _ := numbers(a)
	y, _ := numbers(b)
	return slices.Compare(x[:], y[:])
}
