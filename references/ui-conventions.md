# UI conventions

Covers `internal/ui`, the pages the portal serves: the Content-Security-Policy, the API-only data path, vendored assets, untrusted text, the dev server and the browser tests.

## The data path

`internal/ui` reads only through the read API. It calls the API handler in process. A test fails if `internal/ui` imports `internal/readmodel`. The reason is Principle III of `CONSTITUTION.md`: the UI is the first consumer of `/api/v1alpha1`, and it never reads anything the API does not expose. Tests build the API with the helper package under `internal/api/`.

## Content-Security-Policy

Pages run under a CSP that allows `'self'` only. Therefore:

- No inline `<script>`.
- No inline `style` attribute and no inline `<style>` block.
- No `hx-on` attribute. htmx evaluates it as script.
- No htmx trigger filters. They need `eval`.

Put script in the page script and style in the CSS file. A page that needs a dynamic style uses a class.

## Untrusted text

Condition messages, event notes, labels, annotations and log lines come from the cluster, so anyone who can write to the cluster controls them. Render them through `html/template` only, never `text/template`. The CSP above is the second layer; do not rely on it alone.

## Vendored assets

Vendored files live in `internal/ui/static/vendor/`. Each has its SHA-256 in `CHECKSUMS` in that directory, and `internal/ui`'s tests check it. The file header of `CHECKSUMS` says each file was extracted from the npm tarball named after it, after the tarball's sha512 matched the registry integrity value.

Upgrade one asset by replacing the file, its `CHECKSUMS` line and the name the layout template loads, all in one diff. A partial upgrade fails the tests.

The portal has no frontend build step.

## The look

The look is Loom's design system in the theme Graphite (`docs/DESIGN.md`, D19). `static/vendor/loom/` holds its stylesheet, letters and icons as copies from one commit of loom-design, which its `CHECKSUMS` names. Nobody edits them: change the look in loom-design, then copy. The icons that Loom does not have come from Lucide, in `static/vendor/lucide/`.

`static/portal.css` holds what the portal needs beside them. It names colours only by the variables of `loom.css`, and a test holds that. Use a class of Loom before you write one. A state is always the template `standing`: a circle with its word.

## Pages and goldens

Each page has a golden file of its `<main>` in `internal/ui/testdata/golden/`. Update with `go test ./internal/ui -update`, then read the diff before you commit.

## Look at the pages without a cluster

```bash
task ui:dev
```

This serves the pages over the F1 capture at `127.0.0.1:18080`; set `UI_DEV_ADDR` to change the address. Optional variables, set in the environment:

- `OPM_PORTAL_UI_DEV_BROKEN=1`: the image-break sample.
- `OPM_PORTAL_UI_DEV_DENY=<resource>`: show that resource locked.
- `OPM_PORTAL_UI_DEV_HOLDER`: add the package that holds a refused claim.
- `OPM_PORTAL_UI_DEV_APP=commerce`, or `rollout`: add the large app, for the second in the middle of a rollout.
- `OPM_PORTAL_UI_DEV_FOR`: how long it serves (default 10 minutes).

## Browser tests (`test/browser/`, build tag `browser`)

`task test:browser` runs the browser tests of `cmd/opm-portal/` in Chromium, Firefox and WebKit. It uses the Playwright image (podman by default; `OPM_PORTAL_CONTAINER_ENGINE=docker` otherwise). It pulls the image by its pinned digest and installs the matching Playwright package, so it needs the network. `OPM_PORTAL_BROWSER_SHOTS=<directory>` saves a screenshot of each failing browser there.

A Go client ignores SameSite, so only this tier catches a launch whose cookie a browser withholds. Run `task test:browser` after a change to the code in the right column:

| Area | Checks | Run after a change to |
| --- | --- | --- |
| Launch | A local session starts from the `--open` page (file://) and from the printed link | `internal/auth` or the launch code of `cmd/opm-portal/` |
| Expired stream | A stream ended with the `expired` event says so and does not reconnect | The stream or page script |
| Theme and filters | Over the F1 capture, a stored Dark theme paints dark first; a stored Installed filter opens filtered on a full load and on a boosted navigation | `prefs.js`, the page script's filter code |
| Graph | The graph of an app: measured contrast in light and dark, a line opened in place, zoom, pull and full screen, what a live change keeps (order, open components, details, zoom), a box brought in sight with its way in full, the same without script, phone widths | The graph, its level, `portal.css` or the page script's graph code |
| Phone width | Every F1 page stays within 360 px wide | A template or CSS that changes page width |
| Home | Measured contrast in light and dark, rows of one height at every width, the page without script, the words beside the title while the stream is open, lost and back, a fault that comes and one that goes, the number beside Home on another page, each group beside its list, the events, and filters that an earlier portal remembered | `portal.css`, Home, the side, or the refresh code of the page script |
| Tab count | The count beside the tab Events follows live changes | The tab count code |
| Filter forms | Filter forms apply as you type and announce the count | The filter forms |
| Loading state | A slow request shows a loading state; relative times keep counting | The loading or time code |
| Lost stream | The banner of a lost stream shows, also when the stream is fine and the cluster does not answer, and the page resyncs | Stream or banner code |
| Frame and Installed | Measured contrast in light and dark, phone widths, the two menus, the mode, the circles beside Loom's own, a live list that keeps its order, moves between the pages | `portal.css`, the layout, Installed, or the copy of Loom |
| Page of an app | Measured contrast in light and dark, phone widths, the details at the right that open, close and cover the phone, the same without script, a live change that closes and moves nothing, a group opened in place, the YAML kept over a live change | `portal.css`, the Overview of an app, its tree or its details |
| Tabs, Providers and Catalogs | Events, Logs, Conditions and Provider of an app, and the pages of the providers and the catalogs: measured contrast in light and dark, the buttons and the container of the logs, a log that keeps its place, focus and tail over a live change, filters that apply as you type, the same without script, the old addresses | `portal.css`, a tab of an app, Providers, Catalogs, a catalog, or the log code of the page script |

The browser tests in `cmd/opm-portal/` and the scripts in `test/browser/` are the source of the exact steps; this table is a summary.

## Pitfalls

- Treating a green `go test` as proof that a launch works in a browser. Only `test:browser` sees SameSite.
- Adding `hx-on:...` or an inline handler "just for one button". The CSP blocks it and the page breaks only in a browser, so a Go test can pass.
- Upgrading htmx by replacing the file only. The checksum test fails.
- Reading `internal/readmodel` from a handler in `internal/ui` because it is faster. Add the field to the read API instead, additively.
- Rendering a cluster string with `text/template` or `template.HTML`.

## Check before you finish

- [ ] No inline script, no inline style, no `hx-on`, no trigger filter in any template.
- [ ] Every cluster string reaches the page through `html/template`.
- [ ] `go test ./internal/ui` passes.
- [ ] You ran `task test:browser` for any change in the browser table above.
- [ ] A vendored asset upgrade changed the file, `CHECKSUMS` and the layout in one diff.
