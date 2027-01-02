"""loading.py: a slow request shows as designed, in a real browser.

Usage: python3 loading.py <browser> <site URL>

The site is the portal's UI over the F1 capture. Requests are held and released by the script, so
how long they run is the script's choice, and the page's clock is Playwright's, paused and moved
by run_for, so a second is exactly a second. The request is a press on a line of podinfo's tree, which
opens the details of an object. Checks, each printing one line, exit 1 on the first failure:

1. A request held for 900 ms shows nothing; at 1100 ms the bar at the top of the window is drawn
   (body.is-loading, a 3 px ::before) and the page beside it stays; when the answer arrives it is gone.
2. A request that ends in 300 ms never shows anything, not even for one frame (an observer), and
   its timer does not carry over to a request that begins at 800 ms.
3. Two requests in flight: the bar stays until both have ended.
4. A request answered with 500 and one that is aborted each end the bar.
5. The stream's background refresh (fetch, not htmx) does not show the bar.
6. The bar is static, not animated, under prefers-reduced-motion: reduce, and animated otherwise.
7. At 360 px, with the bar shown, the page's scroll width is at most 360.

With OPM_PORTAL_BROWSER_SHOTS set, a failure saves a screenshot there.
"""

import os
import sys
import time
from datetime import datetime, timedelta, timezone

from playwright.sync_api import sync_playwright

PODINFO = "/instances/default/podinfo"
DEPLOY = "obj:apps/Deployment/default/podinfo-podinfo"
POD = "obj:_/Pod/default/podinfo-podinfo-d9585d794-67j74"
T0 = datetime(2026, 10, 21, 16, 10, 0, tzinfo=timezone.utc)  # the page's start: any fixed time

LOADING = "document.body.classList.contains('is-loading')"
BAR = """() => {
    const s = getComputedStyle(document.body, "::before");
    return { height: s.height, name: s.animationName, content: s.content, place: s.position, width: parseFloat(s.width) };
}"""


def shoot(page):
    out = os.environ.get("OPM_PORTAL_BROWSER_SHOTS")
    if not out:
        return
    path = os.path.join(out, os.environ.get("OPM_PORTAL_BROWSER_SHOT", "browser") + ".png")
    try:
        page.screenshot(path=path, full_page=True)
        print(f"screenshot: {path}")
    except Exception as err:  # a failed screenshot must not hide the failure itself
        print(f"screenshot failed: {err}")


class Held:
    """Routes the script holds until it releases them: what a slow cluster does."""

    def __init__(self, page, match):
        self.routes = []
        page.route(match, lambda route: self.routes.append(route))

    def wait(self, n, page, timeout=10.0):
        end = time.time() + timeout
        while len(self.routes) < n and time.time() < end:
            page.wait_for_timeout(50)
        return len(self.routes) >= n

    def release(self):
        routes, self.routes = self.routes, []
        for r in routes:
            r.continue_()


def new_page(browser, base, path, reduced=None, width=1440):
    """A page whose clock is Playwright's, paused at T0 + 1 s before the load."""
    ctx = browser.new_context(viewport={"width": width, "height": 900 if width > 400 else 700}, reduced_motion=reduced)
    page = ctx.new_page()
    page.clock.install(time=T0)
    page.clock.pause_at(T0 + timedelta(seconds=1))
    page.goto(base + path)
    page.wait_for_selector("#tree")
    page.clock.run_for(100)
    return page


def press(page, node):
    """Presses the line of a node in the tree, which asks for its details."""
    page.evaluate("""(node) => { const li = document.querySelector(`#tree li[data-node="${CSS.escape(node)}"]`);
        [...li.querySelectorAll("a")].find((a) => new URL(a.href).searchParams.get("node") === node).click(); }""", node)


def asks(url):
    return "node=" in url


def shows(page, node):
    """Waits for the details of a node. The clock is paused, so it moves it for the swap to settle."""
    end = time.time() + 8
    while time.time() < end:
        if page.evaluate("(n) => { const d = document.getElementById('details'); return !!d && d.dataset.node === n; }", node):
            page.clock.run_for(100)
            return True
        page.clock.run_for(20)
        page.wait_for_timeout(50)
    return False


def run(p, engine, base):
    browser = getattr(p, engine).launch()
    page = None
    ok = True

    def check(good, line):
        nonlocal ok
        print(f"{engine}: {'' if good else 'FAIL '}{line}")
        if not good:
            ok = False
            shoot(page)
        return good

    def loading():
        return page.evaluate(LOADING)

    try:
        # 1. A request held: nothing at 900 ms, the bar at 1100 ms, nothing on arrival.
        page = new_page(browser, base, PODINFO)
        held = Held(page, asks)
        press(page, DEPLOY)
        if not check(held.wait(1, page), "the request for the details was made and held"):
            return False
        page.clock.run_for(900)
        if not check(not loading(), "nothing is shown for a request 900 ms old"):
            return False
        page.clock.run_for(200)
        bar = page.evaluate(BAR)
        if not check(loading() and bar["height"] == "3px" and bar["content"] != "none" and bar["place"] == "fixed" and bar["width"] >= 1400 and bar["name"] != "none",
                     f"at 1100 ms the bar is drawn across the window and moves ({bar})"):
            return False
        if not check(page.locator("#tree").is_visible(), "the page stays readable below the bar"):
            return False
        held.release()
        if not check(shows(page, DEPLOY) and not loading(), "the details arrive and the bar is gone"):
            return False

        # 2. A fast request shows nothing, not even for a frame.
        page.evaluate("""() => {
            window.sawLoading = false;
            new MutationObserver(() => { if (document.body.classList.contains("is-loading")) { window.sawLoading = true; } })
                .observe(document.body, { attributes: true });
        }""")
        press(page, POD)
        if not check(held.wait(1, page), "a second request was made and held"):
            return False
        page.clock.run_for(300)
        held.release()
        if not check(shows(page, POD), "it was answered after 300 ms"):
            return False
        # Another begins before the second of the first is over: that second must not carry over to it.
        page.clock.run_for(300)
        press(page, DEPLOY)
        if not check(held.wait(1, page), "a third request was made and held"):
            return False
        page.clock.run_for(600)
        if not check(not loading(), "600 ms into it nothing is shown, though the one before began more than a second ago"):
            return False
        held.release()
        shows(page, DEPLOY)
        page.clock.run_for(3000)
        if not check(not page.evaluate("window.sawLoading"), "requests that ended within a second were never shown, and no timer fired late"):
            return False

        # 3. Two requests in flight: the bar stays until both have ended.
        press(page, POD)
        held.wait(1, page)
        nav = Held(page, lambda url: url.endswith("/installed"))
        page.evaluate("() => { htmx.ajax('GET', '/installed', { source: '#nav', target: '#nav-bar', select: 'unset', swap: 'none' }); }")
        if not check(nav.wait(1, page), "a second request beside the first was made and held"):
            return False
        page.clock.run_for(1100)
        if not check(loading(), "with two requests open the bar is on"):
            return False
        held.release()
        shows(page, POD)
        if not check(loading(), "the end of one keeps the bar for the other"):
            return False
        nav.release()
        end = time.time() + 5
        while loading() and time.time() < end:
            page.clock.run_for(50)
            page.wait_for_timeout(50)
        if not check(not loading(), "the end of both ends the bar"):
            return False
        page.unroute_all()

        # 4. A 500 and an abort each end the bar.
        for how in ("a 500 answer", "an aborted request"):
            page.goto(base + PODINFO)
            page.wait_for_selector("#tree")
            page.clock.run_for(100)
            held = Held(page, asks)
            press(page, DEPLOY)
            held.wait(1, page)
            page.clock.run_for(1100)
            if not check(loading(), f"{how}: the bar is on"):
                return False
            if how == "a 500 answer":
                held.routes.pop(0).fulfill(status=500, body="boom")
            else:
                held.routes.pop(0).abort()
            end = time.time() + 5
            while loading() and time.time() < end:
                page.wait_for_timeout(50)
                page.clock.run_for(50)
            if not check(not loading(), f"{how}: the bar ends"):
                return False
            page.unroute_all()

        # 5. The stream's background refresh is not an htmx request.
        page.goto(base + PODINFO)
        page.wait_for_selector("#tree")
        page.clock.run_for(100)
        refresh = Held(page, lambda url: url.split("?")[0].endswith(PODINFO))
        page.evaluate(
            "() => document.getElementById('stream-events').dispatchEvent(new CustomEvent('sse:upsert',"
            " {detail: {data: JSON.stringify({topic: 'instance:default/podinfo', item: {}})}}))")
        page.clock.run_for(500)
        if not check(refresh.wait(1, page), "the background refresh was made and held"):
            return False
        page.clock.run_for(2000)
        if not check(not loading(), "a refresh that has run for 2 s does not show the bar"):
            return False
        refresh.release()
        page.unroute_all()

        # 6. Reduced motion: the bar is drawn and does not move.
        page.close()
        page = new_page(browser, base, PODINFO, reduced="reduce")
        held = Held(page, asks)
        press(page, DEPLOY)
        held.wait(1, page)
        page.clock.run_for(1100)
        bar = page.evaluate(BAR)
        if not check(loading() and bar["height"] == "3px" and bar["name"] == "none", f"under reduced motion the bar is drawn and static ({bar})"):
            return False
        held.release()

        # 7. At 360 px the bar adds no sideways scroll.
        page.close()
        page = new_page(browser, base, PODINFO, width=360)
        held = Held(page, asks)
        press(page, DEPLOY)
        held.wait(1, page)
        page.clock.run_for(1100)
        wide = page.evaluate("Math.max(document.documentElement.scrollWidth, document.body.scrollWidth)")
        if not check(loading() and wide <= 360, f"at 360 px with the bar shown the page is {wide} px wide"):
            return False
        held.release()
        return ok
    except Exception:
        if page is not None:
            shoot(page)
        raise
    finally:
        browser.close()


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__)
        return 2
    engine, base = sys.argv[1], sys.argv[2].rstrip("/")
    with sync_playwright() as p:
        return 0 if run(p, engine, base) else 1


if __name__ == "__main__":
    sys.exit(main())
