package ui

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// PagePolicy is the Content-Security-Policy of every page: the front door's
// default-src 'none', widened only to the portal's own origin for what a
// page loads. No inline script or style and no eval are allowed.
const PagePolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; " +
	"connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// defaultAPIBase is the read API's cluster path the pages read from.
const defaultAPIBase = "/api/v1alpha1/clusters/default"

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// Config wires a Handler.
type Config struct {
	// API is the read API's handler. Every document a page shows is fetched
	// through it in-process, with the incoming request's cookies, so it
	// authenticates and authorizes the caller itself.
	API http.Handler
	// APIBase is the path of the cluster the pages read. Default
	// /api/v1alpha1/clusters/default.
	APIBase string
	// Now is the clock relative times are shown against. Default time.Now.
	Now func() time.Time
	// Logger receives operational logs. Default: discarded.
	Logger *slog.Logger
}

// Handler serves the pages and their static assets.
type Handler struct {
	cfg    Config
	log    *slog.Logger
	mux    *http.ServeMux
	pages  map[string]*template.Template
	static http.Handler
}

// New returns a Handler over cfg. API is required.
func New(cfg Config) (*Handler, error) {
	if cfg.API == nil {
		return nil, errors.New("ui: no read API")
	}
	if cfg.APIBase == "" {
		cfg.APIBase = defaultAPIBase
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, fmt.Errorf("ui: static assets: %w", err)
	}
	h := &Handler{cfg: cfg, log: cfg.Logger, mux: http.NewServeMux(), static: http.StripPrefix("/static/", http.FileServerFS(sub))}
	if h.pages, err = parsePages(h.templateFuncs()); err != nil {
		return nil, err
	}
	h.routes()
	return h, nil
}

// ServeHTTP serves GET and HEAD only.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) routes() {
	h.mux.HandleFunc("/{$}", h.platformPage)
	h.mux.HandleFunc("/installed", h.installedPage)
	h.mux.HandleFunc("/catalog", h.catalogPage)
	h.mux.HandleFunc("/instances", listRedirect(instanceKind.Topic))
	h.mux.HandleFunc("/packages", listRedirect("package"))
	for _, k := range []ownerKind{instanceKind, packageKind} {
		h.mux.HandleFunc("/"+k.Path+"/{namespace}/{name}", h.ownerPage(k))
		h.mux.HandleFunc("/"+k.Path+"/{namespace}/{name}/node", h.ownerNode(k))
		h.mux.HandleFunc("/"+k.Path+"/{namespace}/{name}/object", h.ownerObject(k))
		h.mux.HandleFunc("/"+k.Path+"/{namespace}/{name}/events", h.ownerEvents(k))
	}
	h.mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.static.ServeHTTP(w, r)
	})
	h.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h.render(w, r, http.StatusNotFound, "message", page{Title: "Not found", Main: message{
			Heading: "Nothing here",
			Text:    "The portal has no page at this address.",
		}})
	})
}

// render writes a page, or only its main region when htmx asked for a
// fragment of it, with the page policy.
func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, name string, p page) {
	t, ok := h.pages[name]
	if !ok {
		h.log.Error("no such page template", "page", name)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	layout := layoutOf(name)
	if boosted(r) && layout != layoutAt(r.Header.Get("HX-Current-URL")) {
		// The page that is open has the other look, so its frame and its
		// stylesheet cannot take this one: the browser loads it whole.
		w.Header().Set("HX-Redirect", r.URL.RequestURI())
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		return
	}
	p.Path = r.URL.RequestURI()
	if p.Canonical == "" {
		p.Canonical = r.URL.Path
	}
	p.StreamURL = h.cfg.APIBase + "/stream"
	p.Header = h.header(r)
	if layout == "layout" {
		p.Header.Controller = h.controllerVersion(r)
	}
	p.FilterSpec = filterSpec()
	p.Now = h.cfg.Now().UTC().Format(time.RFC3339)
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, layout, p); err != nil {
		h.log.Error("rendering a page", "page", name, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeHTML(w, status, buf.Bytes(), h.log)
}

// boosted says that a link or a form of an open page asked for the page.
func boosted(r *http.Request) bool { return r.Header.Get("HX-Boosted") == "true" }

// layoutAt is the layout of the page open at address.
func layoutAt(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return layoutOf("")
	}
	if u.Path == installedFilters.Path {
		return layoutOf("installed")
	}
	// An app is /instances/<namespace>/<name> or /packages/..., and its
	// Overview is the page of every address that names no other tab.
	at := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(at) == 3 && (at[0] == instanceKind.Path || at[0] == packageKind.Path) {
		for _, t := range ownerTabsFor(true) {
			if t.Name != tabOverview && t.Name == u.Query().Get("tab") {
				return layoutOf("owner")
			}
		}
		return layoutOf("app")
	}
	return layoutOf("")
}

// renderFragment writes one fragment template: alone for htmx, inside the
// layout for a plain request, so every fragment link also works without
// script.
func (h *Handler) renderFragment(w http.ResponseWriter, r *http.Request, status int, name string, p page) {
	if r.Header.Get("HX-Request") != "true" || boosted(r) {
		h.render(w, r, status, name, p)
		return
	}
	t, ok := h.pages[name]
	if !ok {
		h.log.Error("no such fragment template", "fragment", name)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "content", p); err != nil {
		h.log.Error("rendering a fragment", "fragment", name, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeHTML(w, status, buf.Bytes(), h.log)
}

func writeHTML(w http.ResponseWriter, status int, body []byte, log *slog.Logger) {
	hd := w.Header()
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "no-store")
	hd.Set("Content-Security-Policy", PagePolicy)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Add("Vary", "HX-Request")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		log.Debug("writing a page", "error", err)
	}
}

// page is what the layout renders.
type page struct {
	Title string
	// Nav names the active navigation entry: platform or installed.
	Nav string
	// Header is what the page header says about the connection.
	Header header
	// FilterSpec is the remembered views' filter parameters, for the page
	// scripts.
	FilterSpec string
	// Now is the handler's clock when the page was rendered, in RFC 3339;
	// the page script measures its browser's clock against it, so a relative
	// time reads the same age whatever the browser clock says.
	Now string
	// Topics are the stream topics the page follows.
	Topics []string
	// Canonical is the page's own address; after a launch the page script
	// puts it in the address bar.
	Canonical string
	Path      string
	StreamURL string
	Main      any
}

// header is the connection the page header names: the cluster, the reader
// and the version, from the read API's Cluster document, the one place
// they show (portal:D18). OK is false when that document could not be
// read; the header then says unknown in the degraded style and the page
// still renders.
type header struct {
	OK bool
	// Cluster is the kubeconfig context, or "in cluster".
	Cluster string
	// Entry is the name of the kubeconfig's cluster entry, only when it adds
	// something: the source is a kubeconfig, the document carries a name and
	// the name differs from Cluster (portal:D18:R1). Empty otherwise, and
	// the pill then reads as it always did.
	Entry string
	// Context keys what the browser remembers: the context name, or
	// in-cluster.
	Context string
	// InCluster is true when the portal reads with the Pod's own credentials:
	// there is no kubeconfig context, so the pill's tip does not call the
	// mode one.
	InCluster bool
	Username  string
	Version   string
	// Controller is the version of the controller, from the Platform
	// document; empty when it could not be read.
	Controller string
}

// clusterFact is one line of the cluster menu. An empty value is not known.
type clusterFact struct{ Name, Value string }

// ClusterWord is the name of the cluster in the side.
func (hd header) ClusterWord() string {
	if !hd.OK || hd.Cluster == unknownWord {
		return notKnown
	}
	return hd.Cluster
}

// Facts are the lines of the cluster menu.
func (hd header) Facts() []clusterFact {
	known := func(s string) string {
		if s == unknownWord {
			return ""
		}
		return s
	}
	out := []clusterFact{{"Context", known(hd.Cluster)}}
	if hd.InCluster {
		out[0] = clusterFact{"Reads from", "inside the cluster"}
	}
	if hd.Entry != "" {
		out = append(out, clusterFact{"Cluster", hd.Entry})
	}
	return append(out, clusterFact{"Kubernetes", known(hd.Version)}, clusterFact{"Controller", known(hd.Controller)})
}

// Reader is who the portal reads as.
func (hd header) Reader() string {
	if hd.Username == "" {
		return notKnown
	}
	return hd.Username
}

// Letter stands for the reader in the side.
func (hd header) Letter() string {
	for _, r := range hd.Username {
		return strings.ToUpper(string(r))
	}
	return "?"
}

// controllerVersion is the version of the controller as the Platform
// document gives it, or empty.
func (h *Handler) controllerVersion(r *http.Request) string {
	var p v1.Platform
	if h.fetch(r, "/platform", nil, &p) != nil {
		return ""
	}
	return p.ControllerVersion
}

// navPage is one page of the side and of the bar, with the size of its icon.
type navPage struct {
	Key, Href, Name string
	Size            int
}

// navPages are the pages of the side and of the bar.
func navPages(size int) []navPage {
	return []navPage{
		{"platform", "/", "Platform", size},
		{"installed", "/installed", "Installed", size},
	}
}

// header reads the Cluster document for the caller of r.
func (h *Handler) header(r *http.Request) header {
	var c v1.Cluster
	if p := h.fetch(r, "", nil, &c); p != nil {
		return header{}
	}
	hd := header{OK: true, Cluster: c.Context, Context: c.Context, Username: c.ReadingAs.Username, Version: c.KubernetesVersion}
	switch {
	case c.Source == v1.SourceInCluster:
		hd.Cluster, hd.Context = "in cluster", v1.SourceInCluster
		hd.InCluster = true
	case c.Context == "":
		// No context to key remembered filters by: the browser keeps none.
		hd.Cluster = unknownWord
	}
	if c.Source == v1.SourceKubeconfig && c.ClusterEntry != "" && c.ClusterEntry != hd.Cluster {
		hd.Entry = c.ClusterEntry
	}
	return hd
}

// message is a page that only says something: not found, sign in.
type message struct {
	Heading string
	Text    string
	Code    string
}
