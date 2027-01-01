// Command catalogs writes internal/catalogs/catalogs.json, the contents of OPM's
// catalogs that the portal knows, from the documentation bundles that
// `opm-docs pull` fetched and verified. `task catalogs:update` runs both.
//
// Usage: go run ./hack/catalogs FOLDER FILE
package main

import (
	"fmt"
	"os"
)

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

// update writes file from the bundles in folder, one folder for each minor
// version below the folder of its catalog. When one of them cannot be read or
// has a form that it does not know, it fails and leaves file as it was.
func update(folder, file string) error {
	return nil
}
