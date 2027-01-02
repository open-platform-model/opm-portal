"""graph.py: the Graph of an app, in a real browser.

Usage: python3 graph.py <browser> <site URL>

The site (serveStaleSite in cmd/opm-portal/browser_test.go) is the UI over the F1 capture with a stream
that this script drives, and POST /ctl/render picks what the cluster holds: ok (F1), broken (the image of
default/podinfo cannot be pulled), large (F1 and commerce/commerce, an app of 418 boxes whose component
payments is broken), rollout (the same after a new version, which heals payments and breaks accounts),
small (F1 and kiosk/kiosk, an app of 38 boxes) or grown (the same with 5 more Pods). Both apps are
constructed, not captured. Each part prints one line for each check and runs on its own, so a run names
every part that fails; the exit code is 1 when one did.

contrast    In light and in dark every text of the page and of the boxes has 4.5 to 1. What is broken has a
            red border and what the cluster made a dashed one, each with 3 to 1.
sizes       At 390 and 360 px the page does not scroll sideways, and the graph does in its own view.
titles      The number of boxes and the title of each column are in sight, also when the graph is scrolled,
            and a title stands above its column.
lines       A press on a folded line opens it where it stands, without loading the page again. A second one
            leaves the first open, the order stays, and a press on an open one folds it. "Open all" and
            "Fold all" do so for all. What is open is open in the Overview too.
broken      A broken component that is folded is folded when the page is loaded again.
details     A press on a box opens its details beside it. The graph keeps its place and its zoom, the box is
            marked and in sight. The YAML opens in the details, and Escape closes them. Folding the line of a
            box closes its details. The box of the app opens the details of the app.
zoom        The graph opens at 100 %. The buttons, Ctrl or Cmd with the wheel, and a pull with the mouse.
full        The full screen fills the window and stays while lines open and fold. Escape closes the details
            first and then leaves it.
focus       "Show in the graph" leads from the details to the box, with its way in full and the rest faint,
            in the middle of the view, also in a folded component. "Show everything" ends it. On the
            phone the details close then, because they would cover the graph.
rollout     While two components and the details of an object are open, one in zoom and in full screen, a new
            version heals one component and breaks another: the circles change, and nothing else does.
            Loaded again, the component that is broken now stands first.
grown       A small app that grows past 40 boxes keeps every component open and the box at the top of the
            view in its place.
tree        The tree of the Overview stays as it was in the same rollout.
image       The image of podinfo breaks while its graph is open: the new Pod is there without a reload.
keyboard    Tab goes through the boxes from the top to the bottom, and Enter opens a line and the details.
plain       Without script each of this is a link, and no button stands there that would do nothing.

With OPM_PORTAL_BROWSER_SHOTS set, a part that fails saves a screenshot there.
"""

import os
import re
import sys
import time
import traceback
from urllib.parse import parse_qs, quote, urlsplit

from playwright.sync_api import Error, sync_playwright

PODINFO = "/instances/default/podinfo"
LARGE = "/instances/commerce/commerce"
SMALL = "/instances/kiosk/kiosk"
WIDE = {"width": 1440, "height": 800}
ROOT = "mi:default/podinfo"
COMPONENT = "comp:mi/default/podinfo/podinfo"
DEPLOYMENT = "obj:apps/Deployment/default/podinfo-podinfo"
SERVICE = "obj:_/Service/default/podinfo-podinfo"
REPLICASET = "obj:apps/ReplicaSet/default/podinfo-podinfo-d9585d794"
POD = "obj:_/Pod/default/podinfo-podinfo-d9585d794-67j74"
BROKEN_POD = "obj:_/Pod/default/podinfo-podinfo-794bd8c7fb-cc5ql"
PAYMENTS, ACCOUNTS, CART, INVENTORY = (f"comp:mi/commerce/commerce/{n}" for n in ("payments", "accounts", "cart", "inventory"))
PAY_DEPLOYMENT = "obj:apps/Deployment/commerce/commerce-payments"
PAY_POD = "obj:_/Pod/commerce/commerce-payments-7d9f8b6c5-9wzrt"

# The functions that the expressions below share.
TOOLS = """
    const canvas = document.createElement("canvas"); canvas.width = canvas.height = 1;
    const pen = canvas.getContext("2d", {willReadFrequently: true});
    const rgba = (c) => { pen.clearRect(0, 0, 1, 1); pen.fillStyle = "#000"; pen.fillStyle = c; pen.fillRect(0, 0, 1, 1);
        const d = pen.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2], d[3] / 255]; };
    const over = (a, b) => [0, 1, 2].map((i) => a[i] * a[3] + b[i] * (1 - a[3])).concat(1);
    const light = (c) => { const [r, g, b] = c.slice(0, 3).map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); });
        return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
    const ratio = (a, b) => { const [x, y] = [light(a), light(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
    // The form of a box: the largest shape in it that is painted.
    const form = (a) => [...a.querySelectorAll("rect, path")].filter((e) => { const s = getComputedStyle(e); return s.fill !== "none" || s.stroke !== "none"; })
        .map((e) => [e.getBBox().width * e.getBBox().height, e]).sort((p, q) => q[0] - p[0]).map((p) => p[1])[0];
    const ground = (e) => { const all = [];
        const box = e.closest("a.node, a[data-sum]"), shape = box && form(box);
        if (shape && getComputedStyle(shape).fill !== "none") all.push(rgba(getComputedStyle(shape).fill));
        for (let n = e; n && !(all.length && all[all.length - 1][3] === 1); n = n.parentElement) all.push(rgba(getComputedStyle(n).backgroundColor));
        return all.reverse().reduce((under, c) => over(c, under), rgba(getComputedStyle(document.documentElement).colorScheme === "dark" ? "#000" : "#fff")); };
"""

# Each text that is paler than 4.5 to 1 on what it stands on, in the boxes too.
PALE = "() => {" + TOOLS + """
    const out = [], texts = new Set(); let boxes = 0;
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) {
        const e = walk.currentNode.parentElement;
        if (!walk.currentNode.data.trim() || e.closest("select, script, style, title, [hidden], .skip, .vh, .said")) continue;
        const s = getComputedStyle(e), range = document.createRange(); range.selectNodeContents(walk.currentNode);
        const box = range.getBoundingClientRect(), svg = !!e.closest("svg");
        if (s.visibility === "hidden" || s.display === "none" || box.width < 1 || box.height < 1) continue;
        texts.add(e); if (svg && e.closest("a.node")) boxes++;
        const back = ground(e), got = ratio(over(rgba(svg ? s.fill : s.color), back), back);
        if (got < 4.5) out.push(`"${walk.currentNode.data.trim().slice(0, 40)}" ${got.toFixed(2)}`);
    }
    return {out: out.slice(0, 12), texts: texts.size, boxes};
}"""

# The border of a box: whether it is red, whether it is dashed, and its contrast with the page beside it.
BORDER = "(id) => {" + TOOLS + """
    const a = document.querySelector(`#graph a.node[data-node="${CSS.escape(id)}"]`), e = a && form(a);
    if (!e) return null;
    const s = getComputedStyle(e), back = ground(a.closest("svg")), c = over(rgba(s.stroke), back);
    return {red: c[0] > c[1] + 40 && c[0] > c[2] + 40, dashed: s.strokeDasharray !== "none" && parseFloat(s.strokeDasharray) > 0, ratio: ratio(c, back), wide: parseFloat(s.strokeWidth)};
}"""

WIDTH = "() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth)"
BOXES = "() => [...document.querySelectorAll('#graph a.node')].map((a) => a.dataset.node)"
# What can fold, in the order of the page, with whether it is open.
FOLDS = "() => [...document.querySelectorAll('#graph a.node[aria-expanded]')].map((a) => [a.dataset.node, a.getAttribute('aria-expanded') === 'true'])"
# The boxes of the column Component, from the top to the bottom.
ORDER = """() => [...document.querySelectorAll('#graph a.node')].filter((a) => /^(comp:|grp:configuration)/.test(a.dataset.node))
    .map((a) => [a.getBoundingClientRect().top, a.dataset.node]).sort((p, q) => p[0] - q[0]).map((p) => p[1])"""
STATES = "() => Object.fromEntries([...document.querySelectorAll('#graph a.node')].map((a) => [a.dataset.node, a.dataset.state || '']))"
FAINT = "() => [...document.querySelectorAll('#graph a.node.faint')].map((a) => a.dataset.node)"
MARKED = "() => [...document.querySelectorAll('#graph a.node[aria-current=\"true\"]')].map((a) => a.dataset.node)"
FOCUS = "() => { const e = document.activeElement, a = e && e.closest('#graph a.node'); return a && a.dataset.node; }"
VIEW = """() => { const v = document.querySelector('#graph .view'), r = v.getBoundingClientRect();
    return {left: r.left, top: r.top, right: r.right, bottom: r.bottom, x: v.scrollLeft, y: v.scrollTop, page: scrollY, maxX: v.scrollWidth - v.clientWidth, maxY: v.scrollHeight - v.clientHeight}; }"""
# Where a box stands on the screen (its form, without a text that reaches out of it), and whether its middle is in sight and nothing lies over it.
AT = """(id) => { const a = document.querySelector(`#graph a.node[data-node="${CSS.escape(id)}"]`); if (!a) return null;
    const forms = [...a.querySelectorAll('rect, path')].map((e) => e.getBoundingClientRect()).sort((p, q) => q.width * q.height - p.width * p.height);
    const r = forms[0] || a.getBoundingClientRect(), v = a.closest('.view').getBoundingClientRect(), x = r.left + r.width / 2, y = r.top + r.height / 2;
    const top = document.elementFromPoint(x, y);
    return {left: r.left, top: r.top, right: r.right, bottom: r.bottom, x, y, seen: x > v.left && x < v.right && y > v.top && y < v.bottom && !!top && a.contains(top)}; }"""
# Puts a box some way below the upper edge of the view, as a reader does who scrolls.
SCROLL_TO = """([id, down]) => { const a = document.querySelector(`#graph a.node[data-node="${CSS.escape(id)}"]`), v = a.closest('.view');
    const want = () => a.getBoundingClientRect().top - Math.max(v.getBoundingClientRect().top, 0) - down;
    v.scrollTop += want(); window.scrollBy(0, want()); }"""
# Puts a box in the middle of the view, as far as the view can be scrolled.
MIDDLE = """(id) => { const a = document.querySelector(`#graph a.node[data-node="${CSS.escape(id)}"]`), v = a.closest('.view');
    a.scrollIntoView({block: 'center', inline: 'center'});
    const r = a.getBoundingClientRect(), w = v.getBoundingClientRect(), y = (Math.max(w.top, 0) + Math.min(w.bottom, innerHeight)) / 2;
    v.scrollLeft += r.left + r.width / 2 - w.left - w.width / 2; v.scrollTop += r.top + r.height / 2 - y; }"""
# The topmost box of the column Component that is in sight below the titles.
TOPMOST = """() => { const v = document.querySelector('#graph .view').getBoundingClientRect(), h = document.querySelector('#graph svg.heads').getBoundingClientRect();
    const from = Math.max(v.top, h.bottom, 0) - 1;
    const all = [...document.querySelectorAll('#graph a.node')].filter((a) => /^(comp:|grp:configuration)/.test(a.dataset.node))
        .map((a) => ({id: a.dataset.node, top: a.getBoundingClientRect().top})).filter((a) => a.top >= from && a.top < Math.min(v.bottom, innerHeight)).sort((p, q) => p.top - q.top);
    return all[0] || null; }"""
# How far two boxes stand from each other on the screen: what changes with the zoom and with nothing else.
SPAN = "([a, b]) => { const at = (id) => document.querySelector(`#graph a.node[data-node=\"${CSS.escape(id)}\"]`).getBoundingClientRect(); return at(b).left - at(a).left; }"
LIVE = "() => (document.querySelector('#live .live-text') || {}).textContent"


def box(node):
    return f'#graph a.node[data-node="{node}"]'


def details(node):
    return f'aside#details[data-node="{node}"]'


def objects(ids):
    return [i for i in ids if i.startswith("obj:")]


class Missing(Exception):
    """A part cannot go on, because what it stands on is not there."""


class Run:
    def __init__(self, p, engine, base):
        self.engine, self.base = engine, base
        self.browser = getattr(p, engine).launch()
        self.page, self.part, self.ok = None, "", True

    def open(self, path, **options):
        """Opens a page in a window of its own. late holds its style back for some seconds."""
        if self.page is not None:
            self.page.context.close()
        options.setdefault("viewport", WIDE)
        options.setdefault("color_scheme", "light")
        late = options.pop("late", 0)
        self.page = self.browser.new_context(**options).new_page()
        self.page.set_default_timeout(6000)
        if late:
            def hold(route):
                time.sleep(late)
                route.continue_()
            self.page.route("**/static/portal.css", hold)
        self.page.goto(self.base + path, wait_until="load")
        return self.page

    def graph(self, path, *pairs, **options):
        """Opens the Graph of an app with pairs of a parameter and its value."""
        page = self.open(path + "?tab=graph" + "".join(f"&{k}={quote(v, safe='')}" for k, v in pairs), **options)
        self.need("#graph .view a.node", "graph with its boxes")
        return page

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
            self.open("/installed")
        self.ctl("render", mode=mode)

    def changed(self, app, mode):
        """The cluster holds another capture now, and the stream says that app changed."""
        self.ctl("render", mode=mode)
        namespace, name = app.split("/")[2:4]
        self.ctl("send", frame=f'event: upsert\ndata: {{"topic":"instance:{namespace}/{name}","kind":"ModuleInstance","namespace":"{namespace}","name":"{name}"}}')

    def query(self):
        return parse_qs(urlsplit(self.page.url).query)

    def live(self):
        self.until(lambda: self.page.evaluate(LIVE) == "Live", "the word Live")

    def stay(self):
        """Marks the page, so that loading it again shows."""
        self.page.evaluate("window.__same = 1")

    def same(self):
        return self.page.evaluate("window.__same") == 1

    def folds(self):
        return dict(self.page.evaluate(FOLDS))

    def press(self, node):
        """Presses a box in its middle with the mouse, and brings it in sight before when it is not. Playwright's own
        press does not find a box that Firefox scrolled inside an SVG."""
        self.need(box(node), "box to press")
        if not self.page.evaluate(AT, node)["seen"]:
            self.page.evaluate(MIDDLE, node)
            self.page.wait_for_timeout(100)
        at = self.page.evaluate(AT, node)
        if not at["seen"]:
            raise Missing(f"something lies over {node}, or it cannot be scrolled in sight")
        self.page.mouse.click(at["x"], at["y"])

    def line(self, node, is_open):
        self.press(node)
        self.until(lambda: self.folds().get(node) == is_open, f"{node} to {'open' if is_open else 'fold'}")

    def opened(self, node, what):
        self.until(lambda: self.page.locator(details(node)).count() == 1 and self.page.locator(details(node)).is_visible(), what)

    def closed(self, what):
        self.until(lambda: self.page.locator("#details[data-node]:visible").count() == 0 and "node" not in self.query(), what)

    def rest(self):
        """Waits until nothing moves any more: the place of the boxes is the same twice."""
        last = None
        for _ in range(40):
            now = self.page.evaluate("() => [...document.querySelectorAll('#graph a.node')].slice(0, 40).map((a) => Math.round(a.getBoundingClientRect().top * 4) + ',' + Math.round(a.getBoundingClientRect().left * 4)).join()")
            if now == last:
                return
            last = now
            self.page.wait_for_timeout(100)

    def size(self):
        """The size that the button for 100 % says, in percent."""
        got = re.search(r"(\d+)\s*%", self.page.inner_text('#graph [data-zoom="one"]'))
        return int(got.group(1)) if got else None

    def span(self, a, b):
        return self.page.evaluate(SPAN, [a, b])

    # --- the parts ---

    def contrast(self):
        for mode, path, pairs in (("large", LARGE, [("expand", CART), ("node", PAY_POD)]), ("broken", PODINFO, [])):
            self.render(mode)
            for scheme in ("light", "dark"):
                page = self.graph(path, *pairs, color_scheme=scheme)
                page.evaluate("document.fonts.ready.then(() => true)")
                page.mouse.move(1, 1)
                page.wait_for_timeout(250)
                got = page.evaluate(PALE)
                self.check(not got["out"] and got["boxes"] > 10, f"{scheme}, {path}: {got['texts']} texts, {got['boxes']} of them in boxes, too pale: {got['out'] or 'none'}")
                if mode == "large":
                    want = {PAY_POD: (True, True), PAY_DEPLOYMENT: (True, False), CART: (False, False)}
                else:
                    want = {BROKEN_POD: (True, True), REPLICASET: (False, True), DEPLOYMENT: (True, False), SERVICE: (False, False)}
                for node, (red, dashed) in want.items():
                    b = page.evaluate(BORDER, node)
                    self.check(b is not None and b["red"] == red and b["dashed"] == dashed and b["wide"] > 0 and (b["ratio"] >= 3 or not (red or dashed)),
                               f"{scheme}: the border of {node} is {'red' if red else 'not red'} and {'dashed' if dashed else 'whole'} ({b})")

    def sizes(self):
        for mode, path, pairs in (("large", LARGE, []), ("large", LARGE, [("expand", CART), ("focus", PAY_POD)]), ("ok", PODINFO, []), ("ok", PODINFO, [("node", POD)])):
            self.render(mode)
            for width in (390, 360):
                page = self.graph(path, *pairs, viewport={"width": width, "height": 780})
                wide, view = page.evaluate(WIDTH), page.evaluate(VIEW)
                self.check(wide <= width and view["maxX"] > 0 and view["right"] <= width, f"{width} px: {path} {[k for k, _ in pairs]} is {wide} px wide, and the graph scrolls {view['maxX']:.0f} px in its view")
                out = page.evaluate("""() => [...document.querySelectorAll('#graph header a, #graph header button')].filter((e) => { const r = e.getBoundingClientRect();
                    return r.width > 0 && (r.left < 0 || r.right > innerWidth); }).map((e) => e.textContent.trim() || e.getAttribute('aria-label'))""")
                self.check(not out, f"{width} px: every tool of the graph is within the window; outside: {out or 'none'}")

    def titles(self):
        self.render("large")
        page = self.graph(LARGE, ("expand", CART), viewport={"width": 1440, "height": 600})
        self.check("Shows " in page.inner_text("#graph .shows") and "of 418 boxes" in page.inner_text("#graph .shows"), f"it says how much it shows ({page.inner_text('#graph .shows')!r})")
        places = """() => { const v = document.querySelector('#graph .view').getBoundingClientRect();
            return [...document.querySelectorAll('#graph svg.heads text.col-name')].map((t) => { const r = t.getBoundingClientRect(), x = r.left + 2, y = r.top + r.height / 2;
                const top = document.elementFromPoint(x, y);
                return {name: t.textContent.trim(), left: r.left, seen: r.top >= v.top - 1 && r.bottom <= v.bottom && y > 0 && y < innerHeight && !(top && top.closest('a.node'))}; }); }"""
        before = page.evaluate(places)
        self.check(len(before) == 5 and all(t["seen"] and t["name"] for t in before), f"every column has its title in sight ({[t['name'] for t in before]})")
        page.evaluate(SCROLL_TO, [INVENTORY, 120])
        self.rest()
        view, after = page.evaluate(VIEW), page.evaluate(places)
        self.check(view["y"] + view["page"] > 200 and len(after) == 5 and all(t["seen"] for t in after), f"and keeps it when the graph is scrolled {view['y'] + view['page']:.0f} px ({[t['name'] for t in after if not t['seen']] or 'all'} in sight)")
        page.locator('#graph [data-zoom="in"]').click()
        self.rest()
        page.evaluate("() => { document.querySelector('#graph .view').scrollLeft = 60; }")
        self.rest()
        heads, left = page.evaluate(places), page.evaluate("(ids) => ids.map((id) => document.querySelector(`#graph a.node[data-node=\"${CSS.escape(id)}\"]`).getBoundingClientRect().left)", ["mi:commerce/commerce", PAYMENTS, PAY_DEPLOYMENT])
        off = [round(h["left"] - x) for h, x in zip(heads, left)]
        self.check(len(off) == 3 and all(-4 <= o <= 24 for o in off), f"larger and pulled aside, each title stands above its column ({off} px from its boxes)")

    def lines(self):
        self.render("large")
        page = self.graph(LARGE)
        order, before = page.evaluate(ORDER), self.folds()
        self.check([n for n, o in before.items() if o] == [PAYMENTS] and order[0] == PAYMENTS, f"only the broken component is open, and stands first ({[n for n, o in before.items() if o]})")
        self.stay()
        for node, now_open in ((ACCOUNTS, [PAYMENTS, ACCOUNTS]), (INVENTORY, [PAYMENTS, ACCOUNTS, INVENTORY])):
            page.evaluate(SCROLL_TO, [node, 160])
            self.rest()
            was = page.evaluate(AT, node)
            self.line(node, True)
            self.rest()
            now = page.evaluate(AT, node)
            self.check(self.same() and abs(now["top"] - was["top"]) <= 2, f"{node} opens where it stands, without loading the page again ({was['top']:.0f} to {now['top']:.0f})")
            self.check(sorted(n for n, o in self.folds().items() if o) == sorted(now_open), f"open are {[n for n, o in self.folds().items() if o]}")
            self.check(page.evaluate(ORDER) == order, "the lines have the order of before")
        named = self.query().get("expand", [])
        self.check(ACCOUNTS in named and INVENTORY in named and not {"first", "folds"} & set(self.query()), f"the address names both, and neither the order nor whether the app folds ({page.url[:300]})")
        page.reload(wait_until="load")
        self.check({n for n, o in self.folds().items() if o} == {PAYMENTS, ACCOUNTS, INVENTORY}, "and opens the same when it is loaded")
        self.stay()
        page.locator("main nav.tabs a", has_text="Overview").first.click()
        self.until(lambda: page.locator("#tree").count() == 1, "the Overview")
        shown = page.evaluate("() => [...document.querySelectorAll('#tree li[data-node]')].map((li) => li.dataset.node)")
        self.check({"obj:apps/Deployment/commerce/commerce-accounts", "obj:apps/Deployment/commerce/commerce-inventory", PAY_DEPLOYMENT} <= set(shown) and "obj:apps/Deployment/commerce/commerce-cart" not in shown,
                   "the same components are open in the Overview")
        page.go_back()
        self.until(lambda: page.locator(box(ACCOUNTS)).count() == 1, "the Graph after Back")
        self.stay()
        self.line(ACCOUNTS, False)
        self.check(self.same() and {n for n, o in self.folds().items() if o} == {PAYMENTS, INVENTORY} and ACCOUNTS not in self.query().get("expand", []), "a press on an open component folds it")
        page.locator("#graph [data-open-all]").click()
        self.until(lambda: page.inner_text("#graph .shows").strip() == "418 boxes", "all of the 418 boxes")
        self.check(self.same() and all(self.folds().values()) and page.locator("#graph a.node").count() >= 418, f"Open all opens everything ({page.locator('#graph a.node').count()} boxes and frames)")
        page.locator("#graph [data-fold-all]").click()
        self.until(lambda: not any(self.folds().values()), "every line to fold")
        self.check(self.same() and not objects(page.evaluate(BOXES)), f"Fold all folds everything, also the broken one ({page.locator('#graph a.node').count()} boxes)")

    def broken(self):
        self.render("large")
        page = self.graph(LARGE)
        self.stay()
        self.line(PAYMENTS, False)
        self.check(self.same() and self.query().get("close") == [PAYMENTS], f"the address names it as close ({page.url[:200]})")
        page.reload(wait_until="load")
        self.check(self.folds().get(PAYMENTS) is False and page.evaluate(STATES).get(PAYMENTS) == "error", "loaded again it is folded, with the circle of an error")

    def details(self):
        self.render("large")
        page = self.graph(LARGE, ("expand", INVENTORY))
        node = "obj:apps/Deployment/commerce/commerce-inventory"
        page.locator('#graph [data-zoom="in"]').click()
        self.rest()
        page.evaluate(SCROLL_TO, [node, 200])
        self.rest()
        self.stay()
        size, was, far = self.size(), page.evaluate(AT, node), self.span(INVENTORY, node)
        self.press(node)
        self.opened(node, "the details of the Deployment")
        self.rest()
        now = page.evaluate(AT, node)
        self.check(self.same() and abs(now["top"] - was["top"]) <= 2 and self.size() == size and abs(self.span(INVENTORY, node) - far) <= 3, f"a press opens them, the graph keeps its place and its zoom ({was['top']:.0f} to {now['top']:.0f}, {size} to {self.size()} %)")
        self.check(page.evaluate(MARKED) == [node] and now["seen"], f"the box is marked, and the details do not lie over it ({page.evaluate(MARKED)})")
        side = page.evaluate("() => { const r = document.getElementById('details').getBoundingClientRect(); return [r.right, innerWidth, r.width]; }")
        self.check(abs(side[0] - side[1]) <= 1 and abs(side[2] - 480) <= 1, f"they stand at the right edge, 480 px wide ({side})")
        page.locator("#details nav.tabs a", has_text="YAML").click()
        self.until(lambda: page.locator("#details pre").count() > 0 and "kind: Deployment" in page.inner_text("#details"), "the YAML of the Deployment")
        self.check(self.same() and page.evaluate(MARKED) == [node] and self.query().get("node") == [node] and self.query().get("tab") == ["graph"], f"the YAML opens in them, and the address holds the box ({page.url[:200]})")
        page.keyboard.press("Escape")
        self.closed("Escape to close the details")
        self.rest()
        self.check(self.same() and not page.evaluate(MARKED) and self.size() == size and abs(page.evaluate(AT, node)["top"] - was["top"]) <= 2, "Escape closes them, and the graph stays")
        self.until(lambda: page.evaluate(FOCUS) == node, "the focus on the box after Escape", 2)
        self.check(True, "and gives the focus back to the box")
        self.press(node)
        self.opened(node, "the details again")
        self.line(INVENTORY, False)
        self.closed("the details of a box that is folded away")
        self.check(self.same(), "folding the line of a box closes its details")
        self.line(INVENTORY, True)
        pod = page.evaluate("""() => [...document.querySelectorAll('#graph a.node[data-node*="/Pod/commerce/commerce-inventory"]')].map((a) => a.dataset.node)[0] || ''""")
        self.need(f'#graph a.node[data-node="{pod}"]', "Pod of inventory")
        page.evaluate(SCROLL_TO, [pod, 200])
        self.press(pod)
        self.opened(pod, "the details of a Pod")
        self.rest()
        at = page.evaluate(AT, pod)
        edge = page.evaluate("() => { const v = document.querySelector('#graph .view'); return v.getBoundingClientRect().left + v.clientWidth; }")
        self.check(at["seen"] and at["right"] <= edge, f"a box of the last column comes out from under its details ({at['right']:.0f} of {edge:.0f})")
        self.press("mi:commerce/commerce")
        self.opened("mi:commerce/commerce", "the details of the app")
        self.check("commerce" in page.inner_text("#details"), "the box of the app opens the details of the app")

    def zoom(self):
        self.render("large")
        # Narrow enough that the graph, a little larger, has room to move to each side.
        page = self.graph(LARGE, ("expand", CART), ("expand", INVENTORY), viewport={"width": 1100, "height": 800})
        far = self.span(PAYMENTS, PAY_DEPLOYMENT)
        self.check(self.size() == 100, f"the graph opens at 100 % ({self.size()})")
        tools = page.evaluate("""() => ['[data-zoom="out"]', '[data-zoom="one"]', '[data-zoom="in"]', '[data-zoom="fit"]', '[data-graph-full]'].map((s) => { const e = document.querySelector('#graph ' + s);
            return !!e && e.localName === 'button' && !!(e.getAttribute('aria-label') || e.textContent).trim(); })""")
        self.check(all(tools), f"each button is there with a name ({tools})")

        def grown():
            return self.span(PAYMENTS, PAY_DEPLOYMENT) / far * 100

        for which, good in (("in", lambda s: s > 100), ("one", lambda s: s == 100), ("out", lambda s: s < 100), ("one", lambda s: s == 100)):
            page.locator(f'#graph [data-zoom="{which}"]').click()
            self.rest()
            self.check(good(self.size()) and abs(grown() - self.size()) <= 1.5, f"{which}: the button says {self.size()} %, the boxes stand {grown():.1f} % apart")
        page.locator('#graph [data-zoom="fit"]').click()
        self.rest()
        hidden = page.evaluate("""() => { const v = document.querySelector('#graph .view').getBoundingClientRect();
            return [...document.querySelectorAll('#graph a.node')].filter((a) => { const r = a.getBoundingClientRect(); return r.left < v.left - 1 || r.right > v.right + 1 || r.top < v.top - 1 || r.bottom > v.bottom + 1; }).map((a) => a.dataset.node); }""")
        self.check(not hidden and self.size() < 100 and abs(grown() - self.size()) <= 1.5, f"Fit shows the whole graph at {self.size()} % ({len(hidden)} boxes are not in sight)")
        page.locator('#graph [data-zoom="one"]').click()
        page.locator('#graph [data-zoom="in"]').click()
        for key in ("Control", "Meta"):
            page.evaluate(SCROLL_TO, [INVENTORY, 200])
            self.rest()
            was, before = page.evaluate(AT, INVENTORY), self.size()
            page.mouse.move(was["x"], was["y"])
            page.keyboard.down(key)
            page.mouse.wheel(0, -60)
            page.wait_for_timeout(200)
            page.keyboard.up(key)
            self.rest()
            now = page.evaluate(AT, INVENTORY)
            self.check(self.size() > before and abs(now["x"] - was["x"]) <= 3 and abs(now["y"] - was["y"]) <= 3, f"{key} with the wheel zooms at the pointer ({before} to {self.size()} %, off by {now['x'] - was['x']:.1f} and {now['y'] - was['y']:.1f} px)")
        before, was = self.size(), page.evaluate(VIEW)
        page.mouse.wheel(0, 120)
        page.wait_for_timeout(300)
        now = page.evaluate(VIEW)
        self.check(self.size() == before and now["y"] + now["page"] > was["y"] + was["page"], f"the wheel alone scrolls ({was['y'] + was['page']:.0f} to {now['y'] + now['page']:.0f})")
        # At the upper left, where the pointer is over the graph also when it is small: beside it the wheel would zoom
        # the whole page.
        at = page.evaluate(VIEW)
        page.mouse.move(at["left"] + 20, max(at["top"], 0) + 40)
        for way, end in ((-400, 200), (400, 10)):
            page.keyboard.down("Control")
            for _ in range(60):
                page.mouse.wheel(0, way)
                page.wait_for_timeout(30)
                if self.size() == end:
                    break
            page.mouse.wheel(0, way)
            page.wait_for_timeout(100)
            page.keyboard.up("Control")
            self.rest()
            self.check(self.size() == end, f"the wheel ends at {end} % ({self.size()})")
        # A pull from a box.
        page.locator('#graph [data-zoom="one"]').click()
        for _ in range(4):  # large enough to be pulled both ways
            page.locator('#graph [data-zoom="in"]').click()
        page.evaluate(MIDDLE, "obj:apps/Deployment/commerce/commerce-inventory")
        self.rest()
        self.stay()
        node = "obj:apps/Deployment/commerce/commerce-inventory"
        was, address = page.evaluate(AT, node), page.url
        page.mouse.move(was["x"], was["y"])
        page.mouse.down()
        page.mouse.move(was["x"] - 20, was["y"] - 30, steps=4)
        page.mouse.move(was["x"] - 40, was["y"] - 90, steps=6)
        page.mouse.up()
        page.wait_for_timeout(500)
        now = page.evaluate(AT, node)
        self.check(abs(now["y"] - was["y"] + 90) <= 6 and abs(now["x"] - was["x"] + 40) <= 6, f"a pull moves the graph with the pointer ({now['x'] - was['x']:.0f} and {now['y'] - was['y']:.0f} px)")
        self.check(self.same() and page.url == address and page.locator("#details[data-node]:visible").count() == 0, "and presses nothing")
        self.press(node)
        self.opened(node, "the details after a pull")
        self.check(True, "a press after it opens the details")

    def full(self):
        self.render("large")
        page = self.graph(LARGE)
        fills = """() => { const g = document.getElementById('graph'), r = g.getBoundingClientRect(), under = [];
            for (const x of [3, innerWidth / 2, innerWidth - 3]) for (const y of [3, innerHeight / 2, innerHeight - 3]) { const e = document.elementFromPoint(x, y); if (!e || !(g.contains(e) || e.closest('#details'))) under.push([x, y].join()); }
            return g.classList.contains('full') && r.left <= 0 && r.top <= 0 && r.right >= innerWidth && r.bottom >= innerHeight && !under.length; }"""
        self.stay()
        page.locator("#graph [data-graph-full]").click()
        self.until(lambda: page.evaluate(fills), "the graph to fill the window")
        self.check(self.same(), "the full screen fills the window")
        self.line(CART, True)
        self.check(page.evaluate(fills), "it stays when a line opens")
        self.line(CART, False)
        self.check(page.evaluate(fills) and self.same(), "and when one folds")
        self.press(PAY_POD)
        self.opened(PAY_POD, "the details of the Pod")
        self.rest()
        over = page.evaluate("() => { const r = document.getElementById('details-close').getBoundingClientRect(), e = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return !!e && !!e.closest('#details'); }")
        self.check(over and page.evaluate("document.getElementById('graph').classList.contains('full')") and page.evaluate(AT, PAY_POD)["seen"], "the details open over it, beside the box")
        page.keyboard.press("Escape")
        self.closed("the first Escape to close the details")
        page.wait_for_timeout(200)
        self.check(page.evaluate(fills), "the first Escape closes the details and keeps the full screen")
        page.keyboard.press("Escape")
        self.until(lambda: not page.evaluate("document.getElementById('graph').classList.contains('full')"), "the second Escape to leave the full screen")
        self.check(self.same() and page.locator("#side, .side").first.is_visible(), "the second leaves it, and the page is back")
        page.locator("#graph [data-graph-full]").click()
        self.until(lambda: page.evaluate(fills), "the full screen again")
        page.locator("#graph [data-graph-full]").click()
        self.until(lambda: not page.evaluate("document.getElementById('graph').classList.contains('full')"), "the button to leave the full screen")
        self.check(True, "the button leaves it too")

    def focus(self):
        self.render("ok")
        page = self.open(f"{PODINFO}?node={quote(POD, safe='')}")
        self.need(f"{details(POD)} a[data-in-graph]", "link Show in the graph")
        page.locator("#details a[data-in-graph]").click()
        self.until(lambda: page.locator(box(POD)).count() == 1, "the Graph")
        self.rest()
        full = [n for n in page.evaluate(BOXES) if n not in page.evaluate(FAINT)]
        self.check(self.query().get("focus") == [POD] and sorted(full) == sorted([ROOT, COMPONENT, DEPLOYMENT, REPLICASET, POD]) and SERVICE in page.evaluate(FAINT), f"the way to the Pod is in full, the rest is faint ({page.evaluate(FAINT)})")
        seen = page.evaluate("(id) => { const o = (a) => { let v = 1; for (let n = a; n; n = n.parentElement) v *= parseFloat(getComputedStyle(n).opacity); return v; }; const a = (i) => document.querySelector(`#graph a.node[data-node=\"${CSS.escape(i)}\"]`); return id.map((i) => o(a(i))); }", [POD, SERVICE])
        self.check(seen[1] < seen[0] and page.evaluate(AT, POD)["seen"], f"faint is paler to the eye ({seen}), and the Pod is in sight")
        page = self.open(f"{PODINFO}?node={quote(POD, safe='')}", viewport={"width": 390, "height": 780})
        self.need(f"{details(POD)} a[data-in-graph]", "link Show in the graph")
        page.locator("#details a[data-in-graph]").click()
        self.until(lambda: page.locator(box(POD)).count() == 1, "the Graph on the phone")
        self.rest()
        self.check(page.locator("#details").count() == 0 and page.evaluate(AT, POD)["seen"], "on the phone the details close, and the Pod is in sight")
        page.locator("#graph [data-show-all]").click()
        self.until(lambda: page.locator("#graph a.node.faint").count() == 0, "everything to be shown on the phone")
        self.check("focus" not in self.query() and page.locator("#details").count() == 0, "Show everything opens no details there")
        self.render("large")
        page = self.graph(LARGE, ("expand", INVENTORY))
        pod = [n for n in page.evaluate(BOXES) if n.startswith("obj:_/Pod/commerce/commerce-inventory-")][1]
        page = self.graph(LARGE, ("focus", pod), ("node", pod))
        self.rest()
        at, view = page.evaluate(AT, pod), page.evaluate(VIEW)
        self.check(self.folds().get(INVENTORY) is True and at is not None and at["seen"], "a Pod of a folded component: the component is open, and the Pod is in sight")
        middle = (max(view["top"], 0) + min(view["bottom"], WIDE["height"])) / 2
        self.check(abs(at["y"] - middle) <= 80, f"it stands in the middle of the view ({at['y']:.0f}, the middle is {middle:.0f})")
        # WebKit does not wait for the style before it runs the script.
        page = self.graph(LARGE, ("focus", pod), ("node", pod), late=0.8)
        self.rest()
        at = page.evaluate(AT, pod)
        self.check(at["seen"] and abs(at["y"] - middle) <= 80, f"also when the style of the page comes late ({at['y']:.0f})")
        self.stay()
        page.locator("#graph [data-show-all]").click()
        self.until(lambda: "focus" not in self.query(), "the address to lose focus")
        self.until(lambda: not page.evaluate(FAINT), "nothing to be faint")
        self.check(self.same() and self.query().get("node") == [pod] and page.locator(details(pod)).is_visible(), "Show everything ends it, and the details stay open")
        self.check(page.locator(box(pod)).count() == 1 and self.folds().get(INVENTORY) is True, "and the component stays open")

    def rollout(self):
        try:
            for way in ("plain", "larger and in full screen"):
                self.render("large")
                page = self.graph(LARGE, ("expand", ACCOUNTS), viewport={"width": 1440, "height": 560})
                self.live()
                if way != "plain":
                    page.locator('#graph [data-zoom="in"]').click()
                    page.locator("#graph [data-graph-full]").click()
                    self.rest()
                self.press(PAY_DEPLOYMENT)
                self.opened(PAY_DEPLOYMENT, "the details of the Deployment")
                page.evaluate(SCROLL_TO, [ACCOUNTS, 90])
                self.rest()
                self.stay()
                order, folds, size, top, view, states = page.evaluate(ORDER), self.folds(), self.size(), page.evaluate(TOPMOST), page.evaluate(VIEW), page.evaluate(STATES)
                self.check(states[PAYMENTS] == "error" and states[ACCOUNTS] == "done", f"{way}: payments is broken and accounts is well")
                self.changed(LARGE, "rollout")
                self.until(lambda: page.evaluate(STATES).get(ACCOUNTS) == "error" and page.evaluate(STATES).get(PAYMENTS) == "done", "the circles of the new version")
                self.rest()
                now = page.evaluate(STATES)
                self.check(self.same() and any("commerce-accounts-77b9c4d8f6-" in n for n in now) and not any("commerce-accounts-84c6f7d5b-" in n for n in now), f"{way}: without a reload the circles change, and the new Pods are there")
                self.check(page.evaluate(ORDER) == order, f"{way}: the lines have the order of before")
                self.check(self.folds() == folds, f"{way}: payments and accounts are open and nothing else ({[n for n, o in self.folds().items() if o]})")
                there = page.evaluate(AT, top["id"])
                self.check(there is not None and abs(there["top"] - top["top"]) <= 2 and abs(page.evaluate(VIEW)["x"] - view["x"]) <= 2, f"{way}: the box at the top of the view, {top['id']}, stands where it stood ({top['top']:.0f} to {there and there['top']:.0f})")
                self.check(page.locator(details(PAY_DEPLOYMENT)).is_visible() and page.evaluate(MARKED) == [PAY_DEPLOYMENT], f"{way}: the details are open, and their box is marked")
                self.until(lambda: "Healthy" in page.inner_text("#details"), "the details to say Healthy")
                self.check(self.size() == size and page.evaluate("document.getElementById('graph').classList.contains('full')") == (way != "plain"), f"{way}: the zoom ({size} to {self.size()} %) and the full screen are as before")
                self.check(not {"first", "folds"} & set(self.query()), f"{way}: the address says nothing about the order")
                if way == "plain":
                    page.reload(wait_until="load")
                    self.check(page.evaluate(ORDER)[0] == ACCOUNTS, f"loaded again, the component that is broken now stands first ({page.evaluate(ORDER)[0]})")
            # Nobody opened anything: a component that breaks stays folded, one that heals stays open.
            self.render("large")
            page = self.graph(LARGE)
            self.live()
            self.stay()
            self.changed(LARGE, "rollout")
            self.until(lambda: page.evaluate(STATES).get(ACCOUNTS) == "error", "the circle of accounts")
            self.check(self.same() and self.folds()[ACCOUNTS] is False and self.folds()[PAYMENTS] is True and page.evaluate(ORDER)[0] == PAYMENTS, "a component that breaks stays folded, and the one that is well again stays open and first")
            self.line(CART, True)
            self.check(self.folds()[ACCOUNTS] is False and self.folds()[PAYMENTS] is True and page.evaluate(ORDER)[0] == PAYMENTS, "also after the next press on a line")
        finally:
            self.render("ok")

    def grown(self):
        try:
            self.render("small")
            page = self.graph(SMALL, viewport={"width": 1440, "height": 520})
            self.live()
            self.check("38 boxes" in page.inner_text("#graph .shows") and not self.folds(), f"38 boxes are drawn, and nothing folds ({page.inner_text('#graph .shows')!r})")
            order = page.evaluate(ORDER)
            page.evaluate(SCROLL_TO, [order[2], 60])
            self.rest()
            self.stay()
            top, before = page.evaluate(TOPMOST), set(objects(page.evaluate(BOXES)))
            self.changed(SMALL, "grown")
            self.until(lambda: "43" in page.inner_text("#graph .shows"), "the 43 boxes")
            self.rest()
            after = set(objects(page.evaluate(BOXES)))
            self.check(self.same() and before <= after and len(after) == len(before) + 5, f"every component is still open ({len(before)} to {len(after)} objects)")
            there = page.evaluate(AT, top["id"])
            self.check(page.evaluate(ORDER) == order and abs(there["top"] - top["top"]) <= 2, f"the order is as before, and {top['id']} stands where it stood ({top['top']:.0f} to {there['top']:.0f})")
        finally:
            self.render("ok")

    def tree(self):
        try:
            self.render("large")
            page = self.open(f"{LARGE}?expand={quote(ACCOUNTS, safe='')}")
            self.need(f'#tree li[data-node="{ACCOUNTS}"]', "line of accounts")
            self.live()
            self.stay()
            order = "() => [...document.querySelectorAll('#tree li[data-node]')].map((li) => li.dataset.node).filter((n) => /^(comp:|grp:configuration)/.test(n))"
            shown = "() => [...document.querySelectorAll('#tree li[data-node]')].map((li) => li.dataset.node).filter((n) => /^obj:(apps.(Deployment|StatefulSet|DaemonSet)|batch.CronJob)/.test(n))"
            word = "(id) => document.querySelector(`#tree li[data-node=\"${CSS.escape(id)}\"] .standing`).textContent"
            lines, before = page.evaluate(order), page.evaluate(shown)
            self.check(before == [PAY_DEPLOYMENT, "obj:apps/Deployment/commerce/commerce-accounts"] and "Degraded" in page.evaluate(word, PAYMENTS), f"payments and accounts are open in the tree ({before})")
            self.changed(LARGE, "rollout")
            self.until(lambda: "Degraded" in page.evaluate(word, ACCOUNTS) and "Healthy" in page.evaluate(word, PAYMENTS), "the words of the new version")
            self.check(self.same() and page.evaluate(order) == lines and page.evaluate(shown) == before, "the words change, and the order and what is open do not")
        finally:
            self.render("ok")

    def image(self):
        try:
            self.render("ok")
            page = self.graph(PODINFO)
            self.live()
            page.locator('#graph [data-zoom="in"]').click()
            self.stay()
            size = self.size()
            self.changed(PODINFO, "broken")
            self.until(lambda: page.evaluate(STATES).get(BROKEN_POD) == "error", "the Pod that waits for its image")
            self.check(self.same() and "ImagePullBackOff" in page.locator(box(BROKEN_POD)).text_content() and "Degraded" in page.inner_text("#owner-head") and self.size() == size, f"the new Pod is there without a reload, at {self.size()} %")
            page.locator("main nav.tabs a", has_text="Overview").first.click()
            self.until(lambda: page.locator("#tree").count() == 1, "the Overview")
            self.check("podinfo-podinfo-794bd8c7fb-cc5ql" in page.inner_text("#tree"), "and the tree lists it")
        finally:
            self.render("ok")

    def keyboard(self):
        self.render("ok")
        page = self.graph(PODINFO)
        boxes = page.evaluate(BOXES)
        page.locator(box(boxes[0])).focus()
        went = [page.evaluate(FOCUS)]
        for _ in boxes[1:]:
            page.keyboard.press("Tab")
            went.append(page.evaluate(FOCUS))
        self.check(went == boxes and boxes[:2] == [ROOT, COMPONENT], f"Tab goes through the boxes from the app down ({went})")
        ring = page.evaluate("""(id) => { const a = document.querySelector(`#graph a.node[data-node="${CSS.escape(id)}"]`), say = () => [a, ...a.querySelectorAll('rect, path')].map((e) => { const s = getComputedStyle(e); return [s.outlineStyle, s.outlineWidth, s.stroke, s.strokeWidth, s.strokeDasharray].join(); }).join(';');
            const on = say(); a.blur(); return on !== say(); }""", boxes[-1])
        self.check(ring, "the box with the focus looks different")
        self.render("large")
        page = self.graph(LARGE)
        self.stay()
        page.locator(box(CART)).focus()
        page.keyboard.press("Enter")
        self.until(lambda: self.folds().get(CART) is True, "Enter to open a line")
        self.until(lambda: page.evaluate(FOCUS) == CART, "the focus on the line that was opened", 2)
        self.check(self.same(), "Enter opens a line, and the focus stays on it")
        page.keyboard.press("Tab")
        self.check(page.evaluate(FOCUS) == "obj:apps/Deployment/commerce/commerce-cart", f"and Tab goes on to what it holds ({page.evaluate(FOCUS)})")
        page.keyboard.press("Enter")
        self.opened("obj:apps/Deployment/commerce/commerce-cart", "Enter to open the details")
        self.check(self.same(), "Enter opens the details of a box")

    def plain(self):
        self.render("large")
        page = self.graph(LARGE, java_script_enabled=False)
        dead = page.locator("#graph [data-zoom]:visible, #graph [data-graph-full]:visible").count()
        self.check(dead == 0, f"no button stands there that does nothing ({dead})")
        for node, is_open in ((CART, True), (PAYMENTS, False)):
            self.press(node)
            self.until(lambda: page.locator(f'{box(node)}[aria-expanded="{str(is_open).lower()}"]').count() == 1, f"{node} to {'open' if is_open else 'fold'} as a link")
        self.check(self.query().get("expand") == [CART] and self.query().get("close") == [PAYMENTS], f"a line opens and folds as a link ({page.url[:260]})")
        node = "obj:apps/Deployment/commerce/commerce-cart"
        self.press(node)
        self.opened(node, "the details as a link")
        page.locator("#details a[data-in-graph]").click()
        self.until(lambda: self.query().get("focus") == [node] and page.locator("#graph a.node.faint").count() > 0, "the box in full and the rest faint")
        page.locator("#graph [data-show-all]").click()
        self.until(lambda: "focus" not in self.query() and page.locator("#graph a.node.faint").count() == 0, "everything to be shown")
        self.check(page.locator(details(node)).count() == 1, "the details, Show in the graph and Show everything are links")
        page.locator("#graph [data-open-all]").click()
        self.until(lambda: page.inner_text("#graph .shows").strip() == "418 boxes", "Open all as a link")
        page.locator("#graph [data-fold-all]").click()
        self.until(lambda: page.locator('#graph a.node[aria-expanded="true"]').count() == 0, "Fold all as a link")
        self.check(True, "Open all and Fold all are links")

    def all(self):
        for name in ("contrast", "sizes", "titles", "lines", "broken", "details", "zoom", "full", "focus", "rollout", "grown", "tree", "image", "keyboard", "plain"):
            self.part, before, self.ok = name, self.ok, True
            try:
                getattr(self, name)()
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
