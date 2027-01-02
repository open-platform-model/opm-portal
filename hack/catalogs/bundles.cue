// What `task catalogs:update` pulls: the documentation bundles of OPM's catalog, one for each minor
// version, and the one signer that is accepted. The form is that of docs-kit's opm-docs pull. The
// policy is the one of the public documentation site, which shows the same bundles.
registry: "ghcr.io/open-platform-model/docs"
signer: {
	issuer:   "https://token.actions.githubusercontent.com"
	workflow: "https://github.com/open-platform-model/docs-kit/.github/workflows/publish.yml"
	refs: ["refs/tags/v[0-9]*"]
}
tabs: {
	"catalog-opm": {repo: "open-platform-model/catalog_opm", root: "/catalogs/opm/", from: "4.5", edge: false}
}
docs: {}
sections: {}
versions: {}
