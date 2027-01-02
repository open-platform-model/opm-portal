"""phone_banner.py: the banner of a lost stream holds 360 px beside two long names, in a real browser.

Usage: python3 phone_banner.py <browser> <site URL> <path>...

The site's kubeconfig names a 90 character context and a different 90 character cluster entry, with no
space in either (an EKS ARN is of this kind). The viewport is 360 by 640. For each path, with the banner
hidden and then shown (the script dispatches htmx:sseError on the body, which runs the page's own
loss code; the real stream stays open, so the banner stays):

1. The page's scrollWidth is at most 360, and the name of the cluster in the side is cut inside it. Where the
   page itself names the cluster, as Home does beside its title, the name stays inside the window.
2. The banner is inside the viewport (its right edge at most 360) and its Reload link is in sight.
3. A link brought into view by Shift+Tab, and a heading brought into view by a fragment link, sit below the
   banner and in the viewport.

What the menu of the cluster shows of the two names is held by installed.py. With OPM_PORTAL_BROWSER_SHOTS set, a
failure saves a screenshot there.
"""

import os
import sys

from playwright.sync_api import sync_playwright

WIDTH = 360
SPACER = """() => {
    const main = document.querySelector("main");
    const wrap = document.createElement("div");
    const a = document.createElement("a");
    a.id = "probe-a"; a.href = "#probe-h"; a.textContent = "probe a";
    const h = document.createElement("h2");
    h.id = "probe-h"; h.tabIndex = -1; h.textContent = "probe heading";
    const gap = document.createElement("div");
    gap.style.height = "5000px";
    const b = document.createElement("a");
    b.id = "probe-b"; b.href = "#probe-h"; b.textContent = "probe b";
    const tail = document.createElement("div");
    tail.style.height = "2000px";
    wrap.append(a, h, gap, b, tail);
    main.append(wrap);
}"""
MEASURE = """(name) => {
    const de = document.documentElement, b = document.getElementById("region-banner"), link = b.querySelector("a").getBoundingClientRect();
    const leaves = (root) => [...root.querySelectorAll("*")].filter((n) => n.children.length === 0 && n.textContent.trim() === name);
    const side = leaves(document.querySelector("#cluster-menu > summary"))[0], main = leaves(document.querySelector("main"));
    return {
        scroll: Math.max(de.scrollWidth, document.body.scrollWidth),
        cut: !!side && side.scrollWidth > side.clientWidth && side.getBoundingClientRect().right <= innerWidth,
        inMain: main.map((n) => n.getBoundingClientRect().right),
        bannerShown: !b.hidden, bannerRight: b.getBoundingClientRect().right,
        reload: link.width > 0 && link.left >= 0 && link.right <= innerWidth && link.top >= 0 && link.bottom <= innerHeight,
    };
}"""
PLACE = """(id) => {
    const e = id ? document.getElementById(id) : document.activeElement, r = e.getBoundingClientRect();
    const b = document.getElementById("region-banner"), over = b.hidden ? 0 : b.getBoundingClientRect().bottom;
    return {id: e.id, top: r.top, over, clear: r.top >= over - 0.5 && r.bottom <= innerHeight + 0.5};
}"""


def shoot(page):
    out = os.environ.get("OPM_PORTAL_BROWSER_SHOTS")
    if not out:
        return
    path = os.path.join(out, os.environ.get("OPM_PORTAL_BROWSER_SHOT", "browser") + ".png")
    try:
        page.screenshot(path=path)
        print(f"screenshot: {path}")
    except Exception as err:  # a failed screenshot must not hide the failure itself
        print(f"screenshot failed: {err}")


def until(page, script, what):
    """Waits until script is true. The page's policy refuses wait_for_function, which evaluates a string."""
    for _ in range(150):
        if page.evaluate(script):
            return
        page.wait_for_timeout(100)
    raise TimeoutError(f"waited 15 s for {what}")


def main() -> int:
    engine, base, paths = sys.argv[1], sys.argv[2], sys.argv[3:]
    ok = True
    with sync_playwright() as p:
        browser = getattr(p, engine).launch()
        try:
            for path in paths:
                for banner in (False, True):
                    page = browser.new_context(viewport={"width": WIDTH, "height": 640}).new_page()
                    page.goto(base + path)
                    until(page, "() => document.querySelector('#live .live-text').textContent === 'Live'", "the stream")
                    label = f"{path} {'with' if banner else 'without'} the banner"

                    def check(good, line):
                        nonlocal ok
                        print(f"{engine}: {'' if good else 'FAIL '}{label}: {line}")
                        if not good:
                            ok = False
                            shoot(page)

                    if banner:
                        page.evaluate("() => document.body.dispatchEvent(new Event('htmx:sseError'))")
                        until(page, "() => !document.getElementById('region-banner').hidden", "the banner")
                    page.wait_for_timeout(300)
                    m = page.evaluate(MEASURE, "c" * 90)
                    check(m["scroll"] <= WIDTH and m["cut"], f"scroll width {m['scroll']}, the name is cut in the side: {m['cut']}")
                    if path == "/":
                        check(len(m["inMain"]) > 0 and max(m["inMain"]) <= WIDTH, f"beside the title the name ends at {m['inMain']}")
                    if banner:
                        check(m["bannerShown"] and m["bannerRight"] <= WIDTH and m["reload"], f"the banner ends at {m['bannerRight']:.0f}, its link is in sight: {m['reload']}")
                    page.evaluate(SPACER)
                    page.evaluate("() => { document.getElementById('probe-b').focus(); window.scrollTo(0, 3000); }")
                    page.wait_for_timeout(100)
                    page.keyboard.press("Shift+Tab")
                    page.wait_for_timeout(200)
                    pos = page.evaluate(PLACE, None)
                    check(pos["id"] == "probe-a" and pos["clear"], f"Shift+Tab to {pos['id']!r} puts it at {pos['top']:.1f}, below {pos['over']:.1f}")
                    page.evaluate("() => window.scrollTo(0, 3000)")
                    page.evaluate("() => document.getElementById('probe-a').click()")
                    page.wait_for_timeout(200)
                    pos = page.evaluate(PLACE, "probe-h")
                    check(pos["clear"], f"a fragment link puts the heading at {pos['top']:.1f}, below {pos['over']:.1f}")
                    page.context.close()
        finally:
            browser.close()
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
