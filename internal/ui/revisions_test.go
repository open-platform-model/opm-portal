package ui

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/open-platform-model/opm-portal/internal/api/apitest"
)

// TestYAMLOfAnInstanceHidesEarlierSettings: the YAML view of an app that a
// package installed shows which versions ran before and no setting of any, in
// the fragment and in the package's YAML tab (portal:D8).
func TestYAMLOfAnInstanceHidesEarlierSettings(t *testing.T) {
	s := newSite(t, apitest.F1WithRevisions(t), apitest.AllowAll)
	views := map[string]string{
		"fragment": s.get(t, "/packages/pkg/installer/object?group=opmodel.dev&kind=ModuleInstance&namespace=default&name=podinfo", htmxRequest).body,
		"tab":      yamlRegion(s.get(t, "/packages/pkg/installer?tab=yaml&object="+url.QueryEscape("opmodel.dev/ModuleInstance/default/podinfo")).body),
	}
	for name, body := range views {
		t.Run(name, func(t *testing.T) {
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
// or its package, and the instance's details panel.
func TestNoPageShowsAnEarlierSetting(t *testing.T) {
	s := newSite(t, apitest.F1WithRevisions(t), apitest.AllowAll)
	const instance, pkg = "/instances/default/podinfo", "/packages/pkg/installer"
	for _, path := range []string{
		"/",
		instance, instance + "?tab=graph", instance + "?tab=resources", instance + "?tab=events", instance + "?tab=logs", instance + "?tab=yaml",
		pkg, pkg + "?tab=graph", pkg + "?tab=resources", pkg + "?tab=events", pkg + "?tab=logs", pkg + "?tab=yaml",
		pkg + "/node?id=" + url.QueryEscape("obj:opmodel.dev/ModuleInstance/default/podinfo"),
	} {
		res := s.get(t, path)
		if res.status != http.StatusOK {
			t.Errorf("GET %s = %d", path, res.status)
		}
		if strings.Contains(res.body, apitest.EarlierSetting) {
			t.Errorf("GET %s shows a setting", path)
		}
	}
}
