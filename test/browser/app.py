"""app.py: the Overview of an app and the details at its right, in a real browser.

Usage: python3 app.py <browser> <site URL>

The site (serveStaleSite in cmd/opm-portal/browser_test.go) is the UI over the F1 capture with a stream
that this script drives, and POST /ctl/render picks what the cluster holds: ok (F1) or broken (the image
of default/podinfo cannot be pulled). Each part prints one line for each check and runs on its own, so a
run names every part that fails; the exit code is 1 when one did.

contrast    Every text has 4.5 to 1, in light and in dark, on a broken app with the details open at each
            of their tabs, and on a package. The measure is the one of installed.py.
sizes       At 390 and 360 px the page does not scroll sideways, with the details closed and open, and
            each line of the tree shows its name and its word. Each level of the tree stands further in
            than the one above it.
panel       The details are 480 px wide at the right edge of a wide window, and from 820 px down they
            cover all of it. The button that closes them is in sight, also when a long document is
            scrolled.
press       A press on a line opens its details, and the page beside it is not loaded again and does not
            move. Escape and the button each close them and give the focus back to the line. The address
            names what is open, and opens the same when it is loaded.
plain       Without script each of this is a link: a line, a tab, the button that closes, a group, and
            "Show the Pod".
live        An app that breaks says so without a reload. The details stay open and are renewed, what
            the reader scrolled and the focus stay, and the lines keep their order.
kept        The focus stays on the tab YAML of the details over a change. A request for another tab that is
            open during a change still shows that tab. The details of an object that goes say so.
group       A group opens in place and closes again, the address holds it, and the Graph shows the same
            group open.
frames      From Installed to an app and from each of its tabs to the next the page is swapped, also with
            Back. The Platform is loaded whole, in its own frame.

With OPM_PORTAL_BROWSER_SHOTS set, a part that fails saves a screenshot there.
"""

import os
import sys
import time
import traceback
from urllib.parse import parse_qs, quote, urlsplit

from playwright.sync_api import Error, sync_playwright

PATH = "/instances/default/podinfo"
PACKAGE = "/packages/pkg/podinfo"
GROUPS = "/instances/cert-manager/cert-manager"
WIDE = {"width": 1280, "height": 800}
COMPONENT = "comp:mi/default/podinfo/podinfo"
DEPLOYMENT = "obj:apps/Deployment/default/podinfo-podinfo"
SERVICE = "obj:_/Service/default/podinfo-podinfo"
REPLICASET = "obj:apps/ReplicaSet/default/podinfo-podinfo-d9585d794"
POD = "obj:_/Pod/default/podinfo-podinfo-d9585d794-67j74"
BROKEN_POD = "obj:_/Pod/default/podinfo-podinfo-794bd8c7fb-cc5ql"
RBAC = "grp:configuration/mi/cert-manager/cert-manager/rbac"
CRDS = "grp:configuration/mi/cert-manager/cert-manager/crds"
SENTENCE = "A container image cannot be pulled"

# Each text of the page that is paler than 4.5 to 1 on what it stands on.
PALE = """() => {
    const canvas = document.createElement("canvas"); canvas.width = canvas.height = 1;
    const pen = canvas.getContext("2d", {willReadFrequently: true});
    const rgba = (c) => { pen.clearRect(0, 0, 1, 1); pen.fillStyle = "#000"; pen.fillStyle = c; pen.fillRect(0, 0, 1, 1);
        const d = pen.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2], d[3] / 255]; };
    const over = (a, b) => [0, 1, 2].map((i) => a[i] * a[3] + b[i] * (1 - a[3])).concat(1);
    const ground = (e) => { const all = []; for (let n = e; n; n = n.parentElement) { const c = rgba(getComputedStyle(n).backgroundColor); all.push(c); if (c[3] === 1) break; }
        return all.reverse().reduce((under, c) => over(c, under), rgba(getComputedStyle(document.documentElement).colorScheme === "dark" ? "#000" : "#fff")); };
    const light = (c) => { const [r, g, b] = c.slice(0, 3).map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); });
        return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
    const ratio = (a, b) => { const [x, y] = [light(a), light(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
    const out = [], texts = new Set();
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) {
        const e = walk.currentNode.parentElement;
        if (!walk.currentNode.data.trim() || e.closest("select, script, style, svg, [hidden], .skip, .vh")) continue;
        const s = getComputedStyle(e), range = document.createRange(); range.selectNodeContents(walk.currentNode);
        const box = range.getBoundingClientRect();
        if (s.visibility === "hidden" || s.display === "none" || box.width < 1 || box.height < 1) continue;
        texts.add(e);
        const back = ground(e), got = ratio(over(rgba(s.color), back), back);
        if (got < 4.5) out.push(`"${walk.currentNode.data.trim().slice(0, 40)}" ${got.toFixed(2)}`);
    }
    return {out, texts: texts.size};
}"""

WIDTH = "() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth)"
BOX = "(s) => { const e = document.querySelector(s); if (!e) return null; const r = e.getBoundingClientRect(); return {left: r.left, right: r.right, top: r.top, bottom: r.bottom, w: r.width, h: r.height, shown: getComputedStyle(e).display !== 'none' && r.width > 0}; }"
LINES = "() => [...document.querySelectorAll('#tree li[data-node]')].map((li) => li.getAttribute('data-node'))"
FOCUS = "() => { const li = document.activeElement && document.activeElement.closest('#tree li[data-node]'); return li && li.getAttribute('data-node'); }"
SHEETS = "() => [...document.styleSheets].map((s) => new URL(s.href).pathname)"

# Whether the button that closes the details is in sight and nothing covers it.
CLOSE_IN_SIGHT = """() => { const e = document.getElementById("details-close"); if (!e) return false; const r = e.getBoundingClientRect();
    if (r.width < 8 || r.height < 8 || r.left < 0 || r.top < 0 || r.right > innerWidth || r.bottom > innerHeight) return false;
    const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return !!top && (top === e || e.contains(top)); }"""

# Scrolls the details to their end, whichever part of them scrolls, and says how far it went.
SCROLL_DETAILS = """(to) => { const d = document.getElementById("details");
    const all = [d, ...d.querySelectorAll("*")].filter((e) => e.scrollHeight > e.clientHeight + 4 && /auto|scroll/.test(getComputedStyle(e).overflowY));
    const e = all[0]; if (!e) return 0; if (to !== null) e.scrollTop = to < 0 ? e.scrollHeight : to; return e.scrollTop; }"""


def line(node):
    return f'#tree li[data-node="{node}"]'


def opener(node):
    """The link of a line that opens the details of its node."""
    return f'{line(node)} a[href*="node={quote(node, safe="")}" i]'


def details(node):
    return f'aside#details[data-node="{node}"]'


class Missing(Exception):
    """A part cannot go on, because what it stands on is not there."""


class Run:
    def __init__(self, p, engine, base):
        self.engine, self.base = engine, base
        self.browser = getattr(p, engine).launch()
        self.page, self.part, self.ok = None, "", True

    def open(self, path, **options):
        if self.page is not None:
            self.page.context.close()
        options.setdefault("viewport", WIDE)
        options.setdefault("color_scheme", "light")
        self.page = self.browser.new_context(**options).new_page()
        self.page.set_default_timeout(6000)
        self.page.goto(self.base + path, wait_until="load")
        return self.page

    def check(self, good, said):
        print(f"{self.engine}: {self.part}: {'' if good else 'FAIL '}{said}", flush=True)
        if not good:
            self.ok = False
        return good

    def need(self, selector, what):
        if self.page.locator(selector).count() == 0:
            raise Missing(f"there is no {what} ({selector})")

    def until(self, fn, what, seconds=8.0):
        end = time.time() + seconds
        while time.time() < end:
            try:
                got = fn()
            except Error as err:  # the page is on its way to another address
                if "destroyed" not in str(err) and "navigat" not in str(err).lower():
                    raise
                got = None
            if got:
                return got
            self.page.wait_for_timeout(60)
        raise Missing(f"waited {seconds:.0f} s for {what}")

    def ctl(self, cmd, **q):
        qs = "&".join(f"{k}={quote(str(v))}" for k, v in q.items())
        r = self.page.request.post(f"{self.base}/ctl/{cmd}" + (f"?{qs}" if qs else ""))
        assert r.ok, (cmd, r.status)

    def render(self, mode):
        if self.page is None:
            self.open(PATH)
        self.ctl("render", mode=mode)

    def changed(self):
        """Says on the stream that podinfo changed."""
        self.ctl("send", frame='event: upsert\ndata: {"topic":"instance:default/podinfo","kind":"ModuleInstance","namespace":"default","name":"podinfo"}')

    def query(self):
        return parse_qs(urlsplit(self.page.url).query)

    def opened(self, node, what):
        self.until(lambda: self.page.locator(details(node)).count() == 1 and self.page.locator(details(node)).is_visible(), what)

    def closed(self, what):
        self.until(lambda: self.page.locator("#details[data-node]:visible").count() == 0 and "node" not in self.query(), what)

    # --- the parts ---

    def contrast(self):
        try:
            self.render("broken")
            for mode in ("light", "dark"):
                self.open(PATH, color_scheme=mode)
                self.need("#trouble article.trouble", "part that says what is wrong")
                self.measure(f"{mode}, a broken app")
                for view in ("about", "events", "yaml"):
                    self.open(f"{PATH}?node={quote(BROKEN_POD)}&view={view}", color_scheme=mode)
                    self.need(details(BROKEN_POD), "panel with the details")
                    self.measure(f"{mode}, the details at {view}")
            for mode in ("light", "dark"):
                self.open(PACKAGE, color_scheme=mode)
                self.measure(f"{mode}, a package whose source is not ready")
        finally:
            self.render("ok")

    def measure(self, what):
        self.page.evaluate("document.fonts.ready.then(() => true)")
        self.page.mouse.move(1, 1)
        self.page.wait_for_timeout(250)
        got = self.page.evaluate(PALE)
        self.check(not got["out"] and got["texts"] > 20, f"{what}: {got['texts']} texts, too pale: {got['out'] or 'none'}")

    def sizes(self):
        try:
            self.render("broken")
            for width in (390, 360):
                phone = {"width": width, "height": 780}
                for path in (PATH, PACKAGE, GROUPS, f"{GROUPS}?expand={quote(RBAC)}", f"{PATH}?node={quote(BROKEN_POD)}", f"{PATH}?node={quote(DEPLOYMENT)}&view=yaml"):
                    page = self.open(path, viewport=phone)
                    self.need("#tree li[data-node]", "tree")
                    wide = page.evaluate(WIDTH)
                    self.check(wide <= width, f"{width} px: {path} is {wide} px wide")
                page = self.open(PATH, viewport=phone)
                hidden = page.evaluate("""() => { const out = [];
                    for (const li of document.querySelectorAll("#tree li[data-node]")) for (const s of ["a", ".standing"]) {
                        const e = li.querySelector(s), r = e && e.getBoundingClientRect();
                        if (!e || r.width < 4 || r.height < 4 || r.left < 0 || r.right > innerWidth || getComputedStyle(e).visibility === "hidden") out.push(li.dataset.node + " " + s); }
                    return out; }""")
                self.check(not hidden, f"{width} px: each line shows its name and its word; not shown: {hidden or 'none'}")
                message = page.evaluate("""() => { const e = document.querySelector("#trouble article.trouble"), r = e.getBoundingClientRect();
                    return [e.innerText.includes("does-not-exist-0.0.0"), r.left >= 0 && r.right <= innerWidth && e.scrollWidth <= e.clientWidth + 1]; }""")
                self.check(message == [True, True], f"{width} px: the message of the cluster stands there whole and breaks within the window ({message})")
            self.render("ok")
            page = self.open(PATH)
            left = [page.evaluate("(s) => { const a = document.querySelector(s); return a ? a.getBoundingClientRect().left : null; }", opener(n)) for n in (COMPONENT, DEPLOYMENT, REPLICASET, POD)]
            self.check(None not in left and all(a + 4 <= b for a, b in zip(left, left[1:])), f"each level stands further in than the one above ({left})")
        finally:
            self.render("ok")

    def panel(self):
        at = f"{PATH}?node={quote(DEPLOYMENT)}&view=yaml"
        for width, covers in ((1280, False), (821, False), (820, True), (390, True)):
            page = self.open(at, viewport={"width": width, "height": 780})
            self.need(details(DEPLOYMENT), "panel with the details")
            page.wait_for_timeout(400)
            box = page.evaluate(BOX, "#details")
            want = width if covers else 480
            self.check(abs(box["w"] - want) <= 1 and abs(box["right"] - width) <= 1, f"{width} px: the details are {box['w']:.0f} px wide and end at {box['right']:.0f}, want {want} at the right edge")
            if covers:
                free = page.evaluate("""() => { const d = document.getElementById("details"), out = [];
                    for (const x of [4, innerWidth / 2, innerWidth - 4]) for (const y of [4, innerHeight / 2, innerHeight - 4]) { const e = document.elementFromPoint(x, y); if (!e || !d.contains(e)) out.push([x, y].join()); }
                    return out; }""")
                self.check(not free, f"{width} px: they cover the whole window; not at {free or 'any point'}")
            self.check(page.evaluate(CLOSE_IN_SIGHT), f"{width} px: the button that closes them is in sight")
            went = page.evaluate(SCROLL_DETAILS, -1)
            page.wait_for_timeout(100)
            self.check(went > 0 and page.evaluate(CLOSE_IN_SIGHT), f"{width} px: it stays in sight when the document is scrolled ({went:.0f} px)")
            page.locator("#details-close").click()
            self.closed("the details to close")

    def press(self):
        page = self.open(PATH, viewport={"width": 1280, "height": 420})
        self.need(opener(DEPLOYMENT), "line of the Deployment")
        for way in ("Escape", "the button"):
            page.locator(opener(DEPLOYMENT)).first.scroll_into_view_if_needed()
            page.evaluate("window.__same = 1")
            at, where = page.evaluate("scrollY"), page.evaluate(BOX, line(DEPLOYMENT))
            page.locator(opener(DEPLOYMENT)).first.click()
            self.opened(DEPLOYMENT, "the details of the Deployment")
            now = page.evaluate(BOX, line(DEPLOYMENT))
            self.check(page.evaluate("window.__same") == 1 and abs(page.evaluate("scrollY") - at) <= 2 and abs(now["top"] - where["top"]) <= 2, f"a press opens them, and the page beside them stays ({at:.0f} to {page.evaluate('scrollY'):.0f})")
            self.check(self.query().get("node") == [DEPLOYMENT], f"the address names the Deployment ({page.url})")
            if way == "Escape":
                page.keyboard.press("Escape")
            else:
                page.locator("#details-close").click()
            self.closed(f"{way} to close the details")
            self.check(page.evaluate("window.__same") == 1 and abs(page.evaluate("scrollY") - at) <= 2, f"{way} closes them, and the page stays")
            self.until(lambda: page.evaluate(FOCUS) == DEPLOYMENT, f"the focus on the line after {way}", 2)
            self.check(True, f"{way} gives the focus back to the line")
        # From the keyboard, and from one to another.
        page.locator(opener(SERVICE)).first.focus()
        page.keyboard.press("Enter")
        self.opened(SERVICE, "the details from the keyboard")
        page.locator("#details nav.tabs a", has_text="YAML").click()
        self.until(lambda: page.locator("#details pre").count() > 0 and self.query().get("view") == ["yaml"], "the YAML of the Service")
        self.check(page.evaluate("window.__same") == 1 and "kind: Service" in page.inner_text("#details"), "a tab of the details opens in them")
        page.locator(f"{line(DEPLOYMENT)} .standing").first.click()
        self.opened(DEPLOYMENT, "the details of another line, pressed at its word")
        self.check(page.locator("#details").count() == 1 and page.evaluate("window.__same") == 1, "a press on another line shows that one in their place")
        address = page.url
        page.goto(address, wait_until="load")
        self.opened(DEPLOYMENT, "the details of the address")
        page.keyboard.press("Escape")
        self.closed("Escape to close the details of an address")
        self.until(lambda: page.evaluate(FOCUS) == DEPLOYMENT, "the focus on the line of the address", 2)
        self.check(True, "the address opens the same, and Escape closes it")
        page.keyboard.press("Escape")
        page.wait_for_timeout(200)
        self.check(urlsplit(page.url).path == PATH and page.locator("#tree").count() == 1, "Escape with nothing open does nothing")

    def plain(self):
        try:
            self.render("broken")
            page = self.open(PATH, java_script_enabled=False)
            self.need("#trouble", "place for what is wrong")
            page.locator("#trouble a", has_text="Show the Pod").click()
            self.opened(BROKEN_POD, "the details behind Show the Pod")
            page.locator("#details nav.tabs a", has_text="YAML").click()
            self.until(lambda: "kind: Pod" in page.inner_text("#details"), "the YAML of the Pod")
            page.locator("#details-close").click()
            self.closed("the link that closes the details")
            page.locator(opener(SERVICE)).first.click()
            self.opened(SERVICE, "the details behind a line")
            self.check(True, "the details open, change their tab and close as links")
            page = self.open(GROUPS, java_script_enabled=False)
            before = len(page.evaluate(LINES))
            page.locator(f'{line(RBAC)} a[href*="expand="]').first.click()
            self.until(lambda: self.query().get("expand") == [RBAC], "the group in the address")
            self.check(len(page.evaluate(LINES)) >= before + 13, f"a group opens as a link ({before} to {len(page.evaluate(LINES))} lines)")
        finally:
            self.render("ok")

    def live(self):
        try:
            page = self.open(f"{PATH}?node={quote(DEPLOYMENT)}", viewport={"width": 1280, "height": 420})
            self.need(details(DEPLOYMENT), "panel with the details")
            self.need("#trouble", "place for what is wrong")
            self.until(lambda: page.evaluate("(document.querySelector('#live .live-text') || {}).textContent") == "Live", "the word Live")
            before = page.evaluate(LINES)
            self.check(page.locator("#trouble article").count() == 0 and "Healthy" in page.inner_text("#details"), "the app is well before it breaks")
            page.evaluate("window.__same = 1; window.scrollTo(0, 120); document.getElementById('details-close').focus()")
            at = page.evaluate("scrollY")
            self.ctl("render", mode="broken")
            self.changed()
            self.until(lambda: page.locator("#trouble article.trouble[data-by=health]").count() == 1, "the part that says what is wrong")
            self.check(SENTENCE in page.inner_text("#trouble") and page.evaluate("window.__same") == 1, "an app that breaks says so without a reload")
            self.until(lambda: "Degraded" in page.inner_text("#details"), "the details to be renewed")
            self.check(page.locator(details(DEPLOYMENT)).is_visible() and self.query().get("node") == [DEPLOYMENT], "the details stay open, and show the new state")
            self.check("Degraded" in page.inner_text("#owner-head") and "Degraded" in page.inner_text(f"{line(DEPLOYMENT)} .standing >> nth=0"), "the head and the line of the tree change too")
            self.check(page.evaluate("document.activeElement && document.activeElement.id") == "details-close", "the focus stays")
            after = page.evaluate(LINES)
            stay = [n for n in before if n in after]
            self.check(len(stay) >= 4 and [n for n in after if n in before] == stay and BROKEN_POD in after, f"the lines keep their order, and the new Pod is there ({len(before)} to {len(after)})")
            self.ctl("render", mode="ok")
            self.changed()
            self.until(lambda: page.locator("#trouble article").count() == 0, "the part to go")
            self.check(abs(page.evaluate("scrollY") - at) <= 2, f"the page stands where the reader scrolled it ({at:.0f} to {page.evaluate('scrollY'):.0f})")
            # A long document that somebody reads stays where it is.
            page = self.open(f"{PATH}?node={quote(DEPLOYMENT)}&view=yaml", viewport={"width": 1280, "height": 420})
            self.need(details(DEPLOYMENT), "panel with the details")
            self.until(lambda: page.evaluate("(document.querySelector('#live .live-text') || {}).textContent") == "Live", "the word Live")
            went = page.evaluate(SCROLL_DETAILS, 300)
            self.ctl("render", mode="broken")
            self.changed()
            self.until(lambda: page.locator("#trouble article").count() == 1, "the second change")
            page.wait_for_timeout(300)
            now = page.evaluate(SCROLL_DETAILS, None)
            self.check(went > 100 and abs(now - went) <= 2 and self.query().get("view") == ["yaml"], f"the document in the details stays where it was scrolled ({went:.0f} to {now:.0f})")
        finally:
            self.render("ok")

    def kept(self):
        live = "(document.querySelector('#live .live-text') || {}).textContent"
        tab = '#details [data-focus-key="view:yaml"]'
        try:
            page = self.open(f"{PATH}?node={quote(DEPLOYMENT)}")
            self.need(tab, "tab YAML in the details")
            self.until(lambda: page.evaluate(live) == "Live", "the word Live")
            page.evaluate("(s) => { window.__tab = document.querySelector(s); window.__tab.focus(); }", tab)
            self.ctl("render", mode="broken")
            self.changed()
            self.until(lambda: "Degraded" in page.inner_text("#details") and not page.evaluate("window.__tab.isConnected"), "the new details")
            self.check(page.evaluate("(s) => document.activeElement === document.querySelector(s)", tab), "the focus is on the tab YAML of the new details")
            held = []
            page.route(lambda url: "view=yaml" in url, lambda route: held.append(route))
            page.keyboard.press("Enter")
            self.until(lambda: held, "the request for the YAML")
            self.ctl("render", mode="ok")
            self.changed()
            page.wait_for_timeout(1500)
            for route in held:
                route.continue_()
            page.unroute_all()
            self.until(lambda: self.query().get("view") == ["yaml"] and page.locator("#details .code").count() == 1, "the YAML after its request")
            self.check("kind: Deployment" in page.inner_text("#details") and page.locator(details(DEPLOYMENT)).is_visible(), "a request for the YAML that was open during a change shows the YAML")
            page = self.open(f"{PATH}?node={quote(POD)}")
            self.need(details(POD), "panel with the details")
            self.until(lambda: page.evaluate(live) == "Live", "the word Live")
            self.ctl("render", mode="broken")
            self.changed()
            self.until(lambda: "not there any more" in page.inner_text("#details"), "the words that the object is gone")
            self.check("Healthy" not in page.inner_text("#details") and self.query().get("node") == [POD], "the details of an object that goes say so, without a state")
        finally:
            self.render("ok")

    def group(self):
        page = self.open(GROUPS)
        self.need(line(RBAC), "line of the group RBAC")
        page.locator(line(RBAC)).first.scroll_into_view_if_needed()
        page.evaluate("window.__same = 1")
        before, where = page.evaluate(LINES), page.evaluate(BOX, line(RBAC))
        page.locator(f'{line(RBAC)} a[href*="expand="]').first.click()
        self.until(lambda: len(page.evaluate(LINES)) > len(before), "the members of the group")
        now = page.evaluate(BOX, line(RBAC))
        self.check(page.evaluate("window.__same") == 1 and abs(now["top"] - where["top"]) <= 2, "a group opens in place")
        self.check(self.query().get("expand") == [RBAC], f"the address holds it ({page.url})")
        page.locator("main nav.tabs a", has_text="Graph").first.click()
        self.until(lambda: self.query().get("tab") == ["graph"] and page.locator("main #graph a.node").count() > 0, "the Graph")
        state = page.evaluate("() => Object.fromEntries([...document.querySelectorAll('#graph a.node[data-node^=\"grp:\"]')].map((e) => [e.dataset.node, e.getAttribute('aria-expanded')]))")
        self.check(self.query().get("expand") == [RBAC] and state.get(CRDS) == "false" and state.get(RBAC) == "true", f"the Graph shows the same group open ({state})")
        page.go_back()
        self.until(lambda: page.locator(line(RBAC)).count() == 1 and len(page.evaluate(LINES)) > len(before), "the open group after Back")
        page.locator(f"{line(RBAC)} a:not([href*='node='])").first.click()
        self.until(lambda: page.evaluate(LINES) == before, "the group to close")
        self.check("expand" not in self.query(), "and a second press closes it")

    def frames(self):
        page = self.open("/installed")
        page.evaluate("window.__same = 1")
        page.locator('#list tr[data-key="instance/default/podinfo"] a').first.click()
        self.until(lambda: urlsplit(page.url).path == PATH and page.locator("#tree").count() == 1, "the Overview")
        self.check(page.evaluate("window.__same") == 1 and "/static/old.css" not in page.evaluate(SHEETS), "from Installed to an app the page is swapped")
        page.locator("main nav.tabs a", has_text="Graph").first.click()
        self.until(lambda: page.locator(".shell #graph a.node").count() > 0, "the Graph")
        self.check(page.evaluate("window.__same") == 1 and "/static/old.css" not in page.evaluate(SHEETS), "from the Overview to the Graph too")
        for tab, part in (("Events", "#events"), ("Logs", "#logs"), ("Conditions", "#conditions"), ("Overview", "#tree")):
            page.locator("main nav.tabs a", has_text=tab).first.click()
            self.until(lambda: page.locator(part).count() == 1, f"the tab {tab}")
            self.check(page.evaluate("window.__same") == 1 and page.locator(".shell").count() == 1, f"to {tab} too")
        for part, what in (("#conditions", "Conditions"), ("#logs", "Logs"), ("#events", "Events"), (".shell #graph a.node", "the Graph"), ("#tree", "the Overview")):
            page.go_back()
            self.until(lambda: page.locator(part).count() > 0, f"{what} after Back")
        self.check(page.locator(".shell").count() == 1, "Back shows each again")
        page.evaluate("window.__same = 1")  # Back loads a page whole, because the browser keeps no data of the cluster
        page.locator("#owner-head a.back").click()
        self.until(lambda: urlsplit(page.url).path == "/installed" and page.locator("#list").count() == 1, "Installed")
        self.check(page.evaluate("window.__same") == 1, "and the head leads back to Installed")
        page.locator("#nav a[href='/']", has_text="Platform").click()
        self.until(lambda: urlsplit(page.url).path == "/" and page.locator(".shell").count() == 0, "the Platform")
        page.wait_for_load_state("load")
        self.check(page.evaluate(SHEETS) == ["/static/old.css"], "the Platform is loaded whole, in its own frame")
        page.go_back()
        self.until(lambda: page.locator(".shell #list").count() == 1, "Installed after Back")

    def all(self):
        for name, part in (("contrast", self.contrast), ("sizes", self.sizes), ("panel", self.panel), ("press", self.press), ("plain", self.plain), ("live", self.live), ("kept", self.kept),
                           ("group", self.group), ("frames", self.frames)):
            self.part, before, self.ok = name, self.ok, True
            try:
                part()
            except Missing as err:
                self.check(False, str(err))
            except Exception as err:  # one part that breaks must not hide the others
                traceback.print_exc()
                self.check(False, f"{type(err).__name__}: {str(err).splitlines()[0]}")
            if not self.ok:
                self.shoot()
            self.ok = self.ok and before
        self.browser.close()
        return self.ok

    def shoot(self):
        out = os.environ.get("OPM_PORTAL_BROWSER_SHOTS")
        if not out or self.page is None:
            return
        path = os.path.join(out, f"{os.environ.get('OPM_PORTAL_BROWSER_SHOT', 'browser')}_{self.part}.png")
        try:
            self.page.screenshot(path=path)
            print(f"screenshot: {path}")
        except Exception as err:  # a failed screenshot must not hide the failure itself
            print(f"screenshot failed: {err}")


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__)
        return 2
    with sync_playwright() as p:
        return 0 if Run(p, sys.argv[1], sys.argv[2].rstrip("/")).all() else 1


if __name__ == "__main__":
    sys.exit(main())
