package ui

import (
	"fmt"
	"html/template"
	"strings"
)

// baseTemplates are parsed into every page: the layout and the shared
// partials. Every other file defines one page's "content".
var baseTemplates = []string{"layout.html", "layout-old.html", "parts.html", "partials.html"}

// pageTemplates name each page by its file.
var pageTemplates = []string{"platform", "home", "installed", "app", "providers", "catalogs", "catalog", "message"}

// layoutOf is the layout that the page name stands in. Only the Platform page
// still has the old one, with the old stylesheet.
func layoutOf(name string) string {
	if name == "platform" {
		return "layout-old"
	}
	return "layout"
}

// parsePages parses one template set per page, each the base templates and
// the page's own file.
func parsePages(fm template.FuncMap) (map[string]*template.Template, error) {
	paths := make([]string, 0, len(baseTemplates))
	for _, b := range baseTemplates {
		paths = append(paths, "templates/"+b)
	}
	base, err := template.New("base").Funcs(fm).ParseFS(templateFS, paths...)
	if err != nil {
		return nil, fmt.Errorf("ui: parsing the layout: %w", err)
	}
	if err := parseIcons(base, staticFS); err != nil {
		return nil, err
	}
	pages := make(map[string]*template.Template, len(pageTemplates))
	for _, name := range pageTemplates {
		t, err := base.Clone()
		if err != nil {
			return nil, fmt.Errorf("ui: %s: %w", name, err)
		}
		if t, err = t.ParseFS(templateFS, "templates/"+name+".html"); err != nil {
			return nil, fmt.Errorf("ui: parsing %s: %w", name, err)
		}
		pages[name] = t
	}
	return pages, nil
}

// templateFuncs are the functions templates call; stamp needs the
// handler's clock.
func (h *Handler) templateFuncs() template.FuncMap {
	fm := template.FuncMap{"stamp": h.stamp, "lower": strings.ToLower}
	for k, v := range funcs {
		fm[k] = v
	}
	return fm
}
