// Command catalogs writes the data of internal/catalogs from the documentation
// bundles that `opm-docs pull` has verified and unpacked. `task
// catalogs:update` runs both.
//
// Usage: go run ./hack/catalogs FOLDER FILE
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/open-platform-model/opm-portal/internal/catalogs"
)

const (
	// dataSchema is the one form of the data that this command knows.
	dataSchema = "docs.opmodel.dev/data/cue-catalog/v1"
	// tab is the folder of the bundles, as bundles.cue names it.
	tab = "catalog-opm"
	// edge is the folder of the build of the main branch.
	edge = "edge"
	// docs is where the documentation of the catalog stands.
	docs = "https://open-platform-model.github.io/opmodel.dev/catalogs/opm/"
	// family is the catalog without its major version.
	family = "opmodel.dev/catalogs/opm"
)

// source is what the command reads of one data/catalog.json.
type source struct {
	Schema     string   `json:"schema"`
	ModulePath string   `json:"modulePath"`
	Version    string   `json:"version"`
	Members    []member `json:"members"`
}

// member is one resource, trait or blueprint in it.
type member struct {
	Kind        string `json:"kind"`
	FQN         string `json:"fqn"`
	Description string `json:"description"`
	Page        string `json:"page"`
	// Who brings it: the catalog itself, a provider, or nobody for a
	// blueprint, which is made of the others.
	BroughtBy string `json:"fulfilment"` //nolint:misspell // the name of the field in the data
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: catalogs FOLDER FILE")
		os.Exit(2)
	}
	if err := update(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "catalogs:", err)
		os.Exit(1)
	}
}

// update writes file from the bundles in folder. When one of them cannot be
// read or has a form that it does not know, it fails and leaves file as it was.
func update(folder, file string) error {
	b, err := build(os.DirFS(folder))
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, b, 0o644); err != nil { //nolint:gosec // a file of the repository
		return fmt.Errorf("writing the catalogs: %w", err)
	}
	return nil
}

// build makes the data from every version in the folder of the pull.
func build(in fs.FS) ([]byte, error) {
	names, err := fs.Glob(in, tab+"/*/data/catalog.json")
	if err != nil {
		return nil, fmt.Errorf("looking for the data: %w", err)
	}
	// The build of the main branch is no version.
	names = slices.DeleteFunc(names, func(name string) bool { return path.Base(path.Dir(path.Dir(name))) == edge })
	if len(names) == 0 {
		return nil, fmt.Errorf("no %s/<version>/data/catalog.json: nothing was pulled", tab)
	}
	f := catalogs.File{Docs: docs, Path: family}
	for _, name := range names {
		v, err := version(in, name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		f.Versions = append(f.Versions, v)
	}
	slices.SortFunc(f.Versions, func(a, b catalogs.FileVersion) int { return slices.Compare(parts(a.Minor), parts(b.Minor)) })
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return nil, fmt.Errorf("writing the data: %w", err)
	}
	return append(b, '\n'), nil
}

var (
	minorForm    = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
	pathForm     = regexp.MustCompile(`^` + regexp.QuoteMeta(family) + `@v[0-9]+$`)
	contractForm = regexp.MustCompile(`^` + regexp.QuoteMeta(family) + `/(resources|traits|blueprints)/[a-z0-9-]+@v[0-9]+((alpha|beta)[0-9]+)?$`)
	pageForm     = regexp.MustCompile(`^[a-z0-9-]+(/[a-z0-9-]+)*$`)
)

// check says what is wrong with a member.
func (m *member) check() error {
	switch {
	case m.Kind != catalogs.Resource && m.Kind != catalogs.Trait && m.Kind != catalogs.Blueprint:
		return fmt.Errorf("member %q has the kind %q, which is not known", m.FQN, m.Kind)
	case !contractForm.MatchString(m.FQN), !pageForm.MatchString(m.Page):
		return fmt.Errorf("member %q with the page %q has a form that is not known", m.FQN, m.Page)
	case strings.TrimSpace(m.Description) == "":
		return fmt.Errorf("member %q has no sentence", m.FQN)
	case m.BroughtBy != "catalog" && m.BroughtBy != "provider" && (m.Kind != catalogs.Blueprint || m.BroughtBy != ""):
		return fmt.Errorf("member %q is brought by %q, which is not known", m.FQN, m.BroughtBy)
	}
	return nil
}

// version reads one data file. The folder is the minor version, which the docs
// have in their addresses.
func version(in fs.FS, name string) (catalogs.FileVersion, error) {
	b, err := fs.ReadFile(in, name)
	if err != nil {
		return catalogs.FileVersion{}, fmt.Errorf("reading: %w", err)
	}
	var s source
	if err := json.Unmarshal(b, &s); err != nil {
		return catalogs.FileVersion{}, fmt.Errorf("reading: %w", err)
	}
	minor := strings.Split(name, "/")[1]
	switch {
	case s.Schema != dataSchema:
		return catalogs.FileVersion{}, fmt.Errorf("the schema is %q, and this command knows %q only", s.Schema, dataSchema)
	case !minorForm.MatchString(minor) || !strings.HasPrefix(s.Version, minor+"."):
		return catalogs.FileVersion{}, fmt.Errorf("version %q does not belong to %q", s.Version, minor)
	case !pathForm.MatchString(s.ModulePath):
		return catalogs.FileVersion{}, fmt.Errorf("%q is no path of this catalog", s.ModulePath)
	case len(s.Members) == 0:
		return catalogs.FileVersion{}, errors.New("it has no member")
	}
	v := catalogs.FileVersion{Path: s.ModulePath, Minor: minor}
	for i := range s.Members {
		m := &s.Members[i]
		if err := m.check(); err != nil {
			return catalogs.FileVersion{}, err
		}
		v.Members = append(v.Members, catalogs.FileMember{
			Kind: m.Kind, Contract: m.FQN, Sentence: strings.Join(strings.Fields(m.Description), " "),
			Page: m.Page, ByProvider: m.BroughtBy == "provider",
		})
	}
	slices.SortFunc(v.Members, func(a, b catalogs.FileMember) int { return strings.Compare(a.Contract, b.Contract) })
	return v, nil
}

// parts are the numbers of a minor version, which version has checked.
func parts(minor string) []int {
	var out []int
	for p := range strings.SplitSeq(minor, ".") {
		n, _ := strconv.Atoi(p) //nolint:errcheck // digits only
		out = append(out, n)
	}
	return out
}
