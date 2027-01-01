// Package catalogs knows what is in the catalogs of OPM: each resource, trait
// and blueprint of each minor version that the documentation has, with its
// sentence and its page. The cluster records a catalog with its path and its
// version and nothing of its contents. The data come with the binary, and the
// package imports no other package of the module.
package catalogs

// Member is one resource, trait or blueprint of a catalog.
type Member struct {
	// Kind is resource, trait or blueprint.
	Kind    string
	Name    string
	Version string
	// Contract is the full name, as an app records what it uses.
	Contract string
	// Sentence says what it is for.
	Sentence string
	// Page is the whole address of its page in the documentation.
	Page string
	// ByProvider: the catalog only names it, and a provider has to bring it.
	ByProvider bool
}

// Catalog is one minor version of a catalog.
type Catalog struct {
	Members []Member
	// Docs is the whole address of this version in the documentation.
	Docs string
}

// Use is a catalog that the Platform uses, by its path and its version.
type Use struct {
	Path    string
	Version string
}

// Contents is the catalog at path in this version, and whether the version is
// known. A version that is not known has no contents, and never those of
// another one.
func Contents(path, version string) (Catalog, bool) {
	return Catalog{}, false
}

// Overview is the address of the overview of all versions of the catalog at
// path, or nothing when it is no catalog of OPM.
func Overview(path string) string {
	return ""
}

// Find is the one member that contract is, among the catalogs in use. When two
// of them hold it, the one of the higher version counts.
func Find(contract string, uses []Use) (Member, bool) {
	return Member{}, false
}
