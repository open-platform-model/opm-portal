package ui

import (
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"strings"
)

// iconDirs hold the icons of the pages: those that Loom has, and beside them
// the few of the same set that only the portal needs.
var iconDirs = []string{"static/vendor/loom/icons", "static/vendor/lucide"}

// parseIcons adds one template for each icon to base, named "icon/<name>",
// which draws it at the size it is given. An icon stands beside words that say
// the same, so a screen reader skips it.
func parseIcons(base *template.Template, fsys fs.FS) error {
	for _, dir := range iconDirs {
		files, err := fs.Glob(fsys, dir+"/*.svg")
		if err != nil {
			return fmt.Errorf("ui: listing the icons: %w", err)
		}
		for _, f := range files {
			b, err := fs.ReadFile(fsys, f)
			if err != nil {
				return fmt.Errorf("ui: reading an icon: %w", err)
			}
			_, rest, open := strings.Cut(string(b), "<svg")
			_, rest, body := strings.Cut(rest, ">")
			inside, _, end := strings.Cut(rest, "</svg>")
			if !open || !body || !end {
				return fmt.Errorf("ui: %s is no icon", f)
			}
			name := "icon/" + strings.TrimSuffix(path.Base(f), ".svg")
			if _, err := base.New(name).Parse(`<svg width="{{.}}" height="{{.}}" viewBox="0 0 24 24" fill="none" stroke="currentColor" ` +
				`stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` +
				strings.Join(strings.Fields(inside), " ") + `</svg>`); err != nil {
				return fmt.Errorf("ui: parsing %s: %w", f, err)
			}
		}
	}
	return nil
}
