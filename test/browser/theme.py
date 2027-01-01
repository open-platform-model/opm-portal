"""theme.py: the stored theme and the remembered filters, in a real browser.

Usage: python3 theme.py <browser> <site URL> <context>

The site is the portal's UI over the F1 capture. Checks, each printing one line, exiting 1 on the
first failure:

1. A stored Dark theme is applied before first paint on a light system: by DOMContentLoaded the
   root already carries data-mode="dark", set by the head script before the stylesheet link.
   The dark background is checked once the stylesheet is applied and a frame has painted: two
   animation frames after `load`. At DOMContentLoaded WebKit may not have applied a head
   stylesheet yet (it reports a transparent body), but it does not paint before that stylesheet is
   in, so the earlier reading says nothing about what was painted. At `load` itself WebKit can
   still report the body as transparent for a stylesheet of about 55 KB or more, with the root's
   custom properties already resolved (measured: old.css of main plus 6.7 KB of comment failed
   5 of 8 runs; main alone failed 0 of 14), so the load-time reading is kept in the output only.
2. A stored Installed filter opens filtered on a full load: /installed becomes
   /installed?kind=package and lists only packages. A MutationObserver records each document
   when its <body> appears, with whether <html> carries the opm-restoring class (the stylesheet's
   rule for that class hides the body; the check reads the class, not the computed visibility,
   which depends on the stylesheet having loaded). The replaced /installed document either never
   reached <body> (the head script replaced it first) or reached it with the class; the output
   says which. The final document must have a record, without the class.
3. A boosted navigation restores it too: from the Platform page, the Installed link of the
   navigation requests /installed?kind=package (an htmx request) and the browser ends there.
4. A stale stored value is dropped: health=Bogus&namespace=default opens
   /installed?namespace=default, and a stored query that validates to nothing is removed.
5. A link wins over the remembered filters: with health=Healthy stored, /installed?health=Degraded
   stays as it is and the stored query becomes health=Degraded.
6. Filters stored under another context are not restored.
7. With storage throwing on every call, pages render and the menu of the reader still switches the theme.
8. The Instance chip reads in both themes (portal:D19:R2): under a stored Dark theme
   the Instance chip of /instances/default/podinfo has the slate fill rgb(58, 67, 82) and a light text colour; under Light it
   has the ink fill rgb(20, 24, 32) and a light text colour.
9. Nothing animates in (portal:D19, the owner's decision of 2026-10-11): /installed loaded with
   motion allowed has, right after the load event, no running animation whose target lies inside
   main. The live dot's pulse lies outside main.
10. The theme menu fits a phone (PIC-A2) and marks the choice with a check (platform-32): at a
   360 px viewport on the Platform page, with the menu open, its box lies inside the viewport and
   the page does not scroll sideways; the check SVG of the pressed choice is visible and the
   others are not.
"""

import sys

from playwright.sync_api import sync_playwright

DARK_BG = "rgb(12, 15, 20)"
CHIP_DARK = "rgb(58, 67, 82)"
CHIP_LIGHT = "rgb(20, 24, 32)"

# Records every document as soon as its <body> appears (before DOMContentLoaded, so a document
# the head script replaces is still seen if it gets that far), the theme at DOMContentLoaded, and
# the body's background at load (reported only) and two frames after it (the one checked).
RECORD = (
    "(() => {"
    " const mo = new MutationObserver(() => { if (!document.body) return; mo.disconnect();"
    "  const log = JSON.parse(sessionStorage.getItem('rec') || '[]');"
    "  log.push({path: location.pathname + location.search,"
    "   restoring: document.documentElement.classList.contains('opm-restoring')});"
    "  sessionStorage.setItem('rec', JSON.stringify(log)); });"
    " mo.observe(document, {childList: true, subtree: true});"
    " document.addEventListener('DOMContentLoaded', () => {"
    "  window.__theme = document.documentElement.getAttribute('data-mode'); });"
    " window.addEventListener('load', () => {"
    "  window.__bg = getComputedStyle(document.body).backgroundColor;"
    "  requestAnimationFrame(() => requestAnimationFrame(() => {"
    "   window.__painted = getComputedStyle(document.body).backgroundColor; }));"
    "  window.__anims = document.getAnimations().filter(a => a.effect && a.effect.target"
    "   && a.effect.target.closest && a.effect.target.closest('main')).length; });"
    "})();"
)

THROWING = (
    "for (const m of ['getItem', 'setItem', 'removeItem']) {"
    " Storage.prototype[m] = function () { throw new Error('blocked'); }; }"
)


def check(engine, ok, line):
    print(f"{engine}: {line}")
    return ok


def run(p, engine, base, context):
    key = f"opm-portal.filters.installed:{context}"
    browser = getattr(p, engine).launch()
    try:
        page = browser.new_context(color_scheme="light").new_page()
        page.add_init_script(RECORD)
        page.goto(base + "/")
        page.evaluate("localStorage.setItem('opm-portal.theme', 'dark')")
        page.goto(base + "/", wait_until="load")
        # The page's CSP refuses wait_for_function (it evaluates a string); poll through evaluate.
        for _ in range(50):
            if page.evaluate("window.__painted !== undefined"):
                break
            page.wait_for_timeout(100)
        theme, bg, painted = page.evaluate("[window.__theme, window.__bg, window.__painted]")
        if not check(engine, theme == "dark" and painted == DARK_BG,
                     f"data-mode={theme!r} at DOMContentLoaded, background={painted!r} two frames after load "
                     f"({bg!r} at load)"):
            return False

        page.evaluate(f"localStorage.setItem({key!r}, 'kind=package'); sessionStorage.removeItem('rec')")
        page.goto(base + "/installed", wait_until="commit")
        page.wait_for_url("**/installed?kind=package")
        page.wait_for_load_state()
        rec = page.evaluate("JSON.parse(sessionStorage.getItem('rec') || '[]')")
        replaced = [r for r in rec if r["path"] == "/installed"]
        final = [r for r in rec if r["path"] == "/installed?kind=package"]
        if not final or any(r["restoring"] for r in final):
            return check(engine, False, f"full load opened {page.url}; no unmarked record of the final document in {rec!r}")
        if not replaced:
            how = "the replaced document was aborted before <body>"
        elif all(r["restoring"] for r in replaced):
            how = "the replaced document reached <body> marked opm-restoring (hidden)"
        else:
            return check(engine, False, f"the replaced document reached <body> unmarked: {replaced!r}")
        check(engine, True, f"full load opened {page.url}; {how}; the final document is not marked")
        keys = page.evaluate("[...document.querySelectorAll('#list tbody tr')].map(r => r.getAttribute('data-key'))")
        if not check(engine, bool(keys) and all((k or "").startswith("package/") for k in keys), f"rows {keys!r}"):
            return False

        page.goto(base + "/")
        with page.expect_request(lambda r: "/installed" in r.url and r.headers.get("hx-request") == "true") as req:
            page.locator('#nav a[href="/installed"]').click()
        page.wait_for_url("**/installed?kind=package")
        if not check(engine, req.value.url.endswith("/installed?kind=package"),
                     f"boosted Installed link requested {req.value.url}, opened {page.url}"):
            return False
        # The boosted page stores its filters once it settles, which can land after a query this
        # script stores; leave it for a page that stores nothing under the key first.
        page.goto(base + "/", wait_until="load")

        page.evaluate(f"localStorage.setItem({key!r}, 'health=Bogus&namespace=default')")
        page.goto(base + "/installed", wait_until="commit")
        page.wait_for_url("**/installed?namespace=default")
        check(engine, True, f"stale stored query opened {page.url}")
        page.evaluate(f"localStorage.setItem({key!r}, 'health=Bogus')")
        page.goto(base + "/installed")
        left = page.evaluate(f"localStorage.getItem({key!r})")
        if not check(engine, page.url.endswith("/installed") and left is None,
                     f"a stored query of nothing valid opened {page.url}, left {left!r}"):
            return False

        page.evaluate(f"localStorage.setItem({key!r}, 'health=Healthy')")
        page.goto(base + "/installed?health=Degraded")
        page.wait_for_load_state()
        left = page.evaluate(f"localStorage.getItem({key!r})")
        if not check(engine, page.url.endswith("/installed?health=Degraded") and left == "health=Degraded",
                     f"a link over remembered filters opened {page.url}, stored {left!r}"):
            return False

        page.evaluate(f"localStorage.clear(); localStorage.setItem('opm-portal.filters.installed:another', 'kind=package')")
        page.goto(base + "/installed")
        if not check(engine, page.url.endswith("/installed"), f"filters of another context: opened {page.url}"):
            return False

        blocked = browser.new_context(color_scheme="light").new_page()
        blocked.add_init_script(THROWING)
        blocked.goto(base + "/installed")
        blocked.locator("#you-menu > summary").click()
        blocked.locator('[data-theme-choice="dark"]').click()
        theme = blocked.evaluate("document.documentElement.getAttribute('data-mode')")
        rows = blocked.locator("#list tbody tr").count()
        if not check(engine, theme == "dark" and rows > 0, f"storage throwing: {rows} rows, theme {theme!r} after picking Dark"):
            return False

        for mode, want in (("dark", CHIP_DARK), ("light", CHIP_LIGHT)):
            context_ = browser.new_context(color_scheme="light")
            chip_page = context_.new_page()
            chip_page.goto(base + "/")
            chip_page.evaluate(f"localStorage.setItem('opm-portal.theme', {mode!r})")
            chip_page.goto(base + "/catalog?path=testing.opmodel.dev/catalogs/controller/backup@v0")
            fill, ink = chip_page.evaluate(
                "(() => { const s = getComputedStyle(document.querySelector('main .kind-instance'));"
                " return [s.backgroundColor, s.color]; })()")
            light_text = sum(int(c) for c in ink[ink.index("(") + 1:ink.index(")")].split(",")[:3]) > 450
            if not check(engine, fill == want and light_text, f"{mode} theme: Instance chip fill {fill}, text {ink}"):
                return False
            context_.close()

        motion = browser.new_context(color_scheme="light", reduced_motion="no-preference").new_page()
        motion.add_init_script(RECORD)
        motion.goto(base + "/installed", wait_until="load")
        anims = motion.evaluate("window.__anims")
        if not check(engine, anims == 0, f"animations inside main right after load: {anims}"):
            return False

        phone = browser.new_context(viewport={"width": 360, "height": 640}, color_scheme="light").new_page()
        phone.goto(base + "/", wait_until="load")
        phone.locator("details.theme > summary").click()
        box = phone.evaluate(
            "(() => { const r = document.querySelector('.theme-list').getBoundingClientRect();"
            " return [r.left, r.right, r.top, r.bottom, window.innerWidth, window.innerHeight,"
            " Math.max(document.documentElement.scrollWidth, document.body.scrollWidth)]; })()")
        if not check(engine, box[0] >= 0 and box[1] <= box[4] and box[2] >= 0 and box[3] <= box[5] and box[6] <= 360,
                     f"360 px, menu open: box {box[0]:.0f} to {box[1]:.0f} of {box[4]}, down to {box[3]:.0f} of {box[5]}, page scrolls {box[6]}"):
            return False
        marks = phone.evaluate(
            "[...document.querySelectorAll('.theme-list button')].map(b => [b.getAttribute('aria-pressed'),"
            " getComputedStyle(b.querySelector('.theme-check')).visibility])")
        if not check(engine, marks == [["false", "hidden"], ["false", "hidden"], ["true", "visible"]],
                     f"the check shows on the pressed choice only: {marks}"):
            return False
    finally:
        browser.close()
    return True


def main() -> int:
    engine, base, context = sys.argv[1], sys.argv[2].rstrip("/"), sys.argv[3]
    with sync_playwright() as p:
        return 0 if run(p, engine, base, context) else 1


if __name__ == "__main__":
    sys.exit(main())
