package ui

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// TestYAMLOfAnInstanceHidesEarlierSettings: the YAML of an app shows which
// versions ran before and no setting of any, on its own page and on the page of
// the package that installed it (portal:D8).
func TestYAMLOfAnInstanceHidesEarlierSettings(t *testing.T) {
	objs := apitest.F1WithRevisions(t)
	// What a package applies has this label, and the portal watches by it.
	instanceNamed(t, objs, "default", "podinfo").SetLabels(map[string]string{"module-instance.opmodel.dev/uuid": "00000000-0000-4000-8000-000000005e77"})
	s := newSite(t, objs, apitest.AllowAll)
	for page, node := range map[string]string{
		podinfoPage:               "mi:default/podinfo",
		"/packages/pkg/installer": "obj:opmodel.dev/ModuleInstance/default/podinfo",
	} {
		t.Run(page, func(t *testing.T) {
			_, side := detailsAt(t, s, page, node, "yaml")
			body := wordsOf(side)
			for _, want := range []string{"kind: ModuleInstance", "revisions:", "revision: 1", "version: v0.1.10", "revision: 2", "version: v0.1.11", "podinfo@v0"} {
				if !strings.Contains(body, want) {
					t.Errorf("the YAML lacks %q", want)
				}
			}
			for _, never := range []string{apitest.EarlierSetting, "values:", "last-applied-configuration"} {
				if strings.Contains(body, never) {
					t.Errorf("the YAML carries %q", never)
				}
			}
		})
	}
}

// TestNoPageShowsAnEarlierSetting: every page and tab that shows the instance
// or its package, and the details of the instance.
func TestNoPageShowsAnEarlierSetting(t *testing.T) {
	s := newSite(t, apitest.F1WithRevisions(t), apitest.AllowAll)
	const pkg = "/packages/pkg/installer"
	paths := make([]string, 0, 22)
	paths = append(paths, "/", "/installed")
	for page, node := range map[string]string{podinfoPage: "mi:default/podinfo", pkg: "obj:opmodel.dev/ModuleInstance/default/podinfo"} {
		for _, tab := range []string{"", "graph", "versions", "events", "logs", "conditions", "provider"} {
			paths = append(paths, page+"?tab="+tab)
		}
		for _, view := range []string{"about", "events", "yaml"} {
			paths = append(paths, page+"?node="+url.QueryEscape(node)+"&view="+view)
		}
	}
	for _, path := range paths {
		res := s.get(t, path)
		if res.status != http.StatusOK {
			t.Errorf("GET %s = %d", path, res.status)
		}
		if strings.Contains(res.body, apitest.EarlierSetting) {
			t.Errorf("GET %s shows a setting", path)
		}
	}
}
