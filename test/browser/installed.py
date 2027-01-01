"""installed.py: the frame with the side and the Installed page, in a real browser.

Usage: python3 installed.py <browser> <site URL> <site with long names> <Loom's state.js>

The site (serveStaleSite in cmd/opm-portal/browser_test.go) is the UI over the F1 capture with a stream
that this script drives, and POST /ctl/render picks what the cluster holds: ok (F1), broken (the image
of default/podinfo cannot be pulled), more (one package more, whose claim is refused), gone
(default/backup-consumer is not there). The second site reads a context and a cluster with names of 90
letters. Each part prints one line for each check and runs on its own, so a run names every part that
fails; the exit code is 1 when one did.

contrast    Every text has 4.5 to 1 and the border of every field 3 to 1, in light and in dark, with
            both menus and More open, on Installed with a broken app, an ignored filter and a refused
            claim. The measure itself is tried on a text that is too pale.
sizes       At 390 and 360 px the page does not scroll sideways, the bar stands at the lower edge with
            Installed as the current page, the side is one row at the top, and each row shows its name,
            Controller and Health with their words. At 1280 px the side stands at the left and stays in
            sight on a page that is scrolled, and the bar is not shown.
menus       Both menus open without script, and stay inside the window at 1280 and at 360 px. With
            script Escape closes one and gives the focus back. A long name is cut in the side and whole
            in the menu.
theme       Dark turns the page dark at once and is marked. The next page opens dark, and so does a page
            that is loaded again.
circles     The color, the line and the gaps of each circle are the ones that Loom's script draws, in
            light and in dark.
live        An app that breaks changes in place, without a reload, and keeps its place. After a reload
            it stands first. A new app comes in where the server puts it, one that is gone goes, and
            the count and the numbers in the filter State follow.
row         A press on any cell opens the app.
frames      A press on a page in the side, and on the phone in the bar, changes the page and keeps the
            frame, and both mark it. Back and Forward each show a whole page.
lost        When the stream drops, a red line stands at the top of a page that is scrolled, with a
            Reload link, and only the live mark speaks.
filters     More opens without script, and the form sends without script. A remembered group is used
            again, and a remembered one that nobody knows is dropped. A list keeps More open when it
            refreshes.

With OPM_PORTAL_BROWSER_SHOTS set, a part that fails saves a screenshot there.
"""

import os
import sys
import time
import traceback
from urllib.parse import quote

from playwright.sync_api import Error, sync_playwright

PATH = "/installed"
WIDE = {"width": 1280, "height": 800}

# The color that a value of CSS paints, as red, green, blue and alpha, whatever way it is written.
COLOR = """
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
const seen = (e) => { const r = e.getBoundingClientRect(), s = getComputedStyle(e);
    return r.width > 1 && r.height > 1 && s.visibility !== "hidden" && s.display !== "none"; };
"""

# Each text of the page that is paler than 4.5 to 1, and each border of a field below 3 to 1.
PALE = "() => {" + COLOR + """
    const out = [], texts = new Set();
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) {
        const e = walk.currentNode.parentElement;
        if (!walk.currentNode.data.trim() || e.closest("select, script, style, svg, [hidden], .skip, .vh") || !seen(e)) continue;
        const range = document.createRange(); range.selectNodeContents(walk.currentNode);
        const box = range.getBoundingClientRect();
        if (box.width < 1) continue;
        texts.add(e);
        const back = ground(e), got = ratio(over(rgba(getComputedStyle(e).color), back), back);
        if (got < 4.5) out.push(`"${walk.currentNode.data.trim().slice(0, 40)}" ${got.toFixed(2)}`);
    }
    let fields = 0;
    for (const e of document.querySelectorAll("main form :is(input:not([type=hidden]), select)")) {
        let edge = e;
        while (edge && edge.tagName !== "FORM" && (parseFloat(getComputedStyle(edge).borderTopWidth) === 0 || rgba(getComputedStyle(edge).borderTopColor)[3] === 0 || getComputedStyle(edge).opacity === "0")) edge = edge.parentElement;
        if (!edge || edge.tagName === "FORM") { if (seen(e)) out.push(`the field ${e.name} has no border`); continue; }
        if (!seen(edge)) continue;
        fields++;
        const back = ground(edge.parentElement), got = ratio(over(rgba(getComputedStyle(edge).borderTopColor), back), back);
        if (got < 3) out.push(`the border of the field ${e.name} ${got.toFixed(2)}`);
    }
    return {out, texts: texts.size, fields};
}"""

ROWS = """() => [...document.querySelectorAll("#list tbody tr")].map((tr) => {
    const said = (axis) => { const s = tr.querySelector(`.stated[data-axis=${axis}]`); if (!s) return null;
        const c = s.querySelector("svg.state"), w = s.querySelector(".standing");
        return {word: w ? w.textContent.replace(/\\s+/g, " ").trim() : null, circle: c && c.getAttribute("data-state")}; };
    return {key: tr.getAttribute("data-key"), group: tr.getAttribute("data-group"), controller: said("controller"), health: said("health")};
})"""

WIDTH = "() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth)"
BOX = "(s) => { const e = document.querySelector(s); if (!e) return null; const r = e.getBoundingClientRect(); return {left: r.left, right: r.right, top: r.top, bottom: r.bottom, w: r.width, h: r.height, shown: getComputedStyle(e).display !== 'none' && r.width > 0}; }"


class Missing(Exception):
    """A part cannot go on, because what it stands on is not there."""


class Run:
    def __init__(self, p, engine, base, long_names, loom):
        self.engine, self.base, self.long_names, self.loom = engine, base, long_names, loom
        self.browser = getattr(p, engine).launch()
        self.ok, self.page, self.part = True, None, ""

    def open(self, path, site=None, **options):
        if self.page is not None:
            self.page.context.close()
        options.setdefault("viewport", WIDE)
        options.setdefault("color_scheme", "light")
        self.page = self.browser.new_context(**options).new_page()
        self.page.set_default_timeout(6000)
        self.page.goto((site or self.base) + path, wait_until="load")
        return self.page

    def check(self, good, line):
        print(f"{self.engine}: {self.part}: {'' if good else 'FAIL '}{line}", flush=True)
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

    def rows(self):
        return self.page.evaluate(ROWS)

    def keys(self):
        return [r["key"] for r in self.rows()]

    def live(self):
        """Waits until the page follows the stream."""
        self.until(lambda: self.page.evaluate("(document.querySelector('#live .live-text') || {}).textContent") == "Live", "the word Live")

    def changed(self):
        """Says on the stream that the apps changed."""
        self.ctl("send", frame='event: upsert\ndata: {"topic":"instances","kind":"ModuleInstance","namespace":"default","name":"podinfo"}')

    # --- the parts ---

    def contrast(self):
        try:
            self.ctl_render("broken")
            for mode in ("light", "dark"):
                page = self.open(PATH + "?health=Bogus&q=pod", color_scheme=mode)
                self.need(".side", "side")
                self.measure(f"{mode}, a broken app and an ignored filter")
                for menu in ("#cluster-menu", "#you-menu"):
                    self.need(menu, "menu")
                    page.locator(f"{menu} > summary").click()
                    self.measure(f"{mode}, {menu} open")
                    page.locator(f"{menu} > summary").click()
                page.locator("#more-filters > summary").click()
                self.measure(f"{mode}, More open", fields=7)
            self.ctl_render("more")
            for mode in ("light", "dark"):
                page = self.open(PATH, color_scheme=mode)
                self.measure(f"{mode}, a refused claim")
                tone = page.evaluate("() => {" + COLOR + """
                    const row = document.querySelector('[data-key="package/pkg/provider"]');
                    const said = [...row.querySelectorAll("*")].find((e) => e.children.length === 0 && e.textContent.trim() === "claim refused");
                    const probe = document.createElement("i"); document.body.append(probe); probe.style.color = "var(--error)";
                    const want = getComputedStyle(probe).color; probe.remove();
                    return said ? [rgba(getComputedStyle(said).color).join(), rgba(want).join()] : null; }""")
                self.check(tone is not None and tone[0] == tone[1], f"{mode}: \"claim refused\" has the color of an error ({tone})")
            # The measure can fail: a text that is too pale is named.
            page.evaluate("() => { const e = document.createElement('p'); e.textContent = 'too pale'; e.style.color = '#999'; e.style.background = '#fff'; document.querySelector('main').append(e); }")
            self.check(any("too pale" in line for line in page.evaluate(PALE)["out"]), "the measure names a text that is too pale")
        finally:
            self.ctl_render("ok")

    def measure(self, what, fields=3):
        self.page.evaluate("document.fonts.ready.then(() => true)")
        self.page.mouse.move(1, 1)
        self.page.wait_for_timeout(250)
        got = self.page.evaluate(PALE)
        self.check(not got["out"] and got["texts"] > 20 and got["fields"] >= fields,
                   f"{what}: {got['texts']} texts and {got['fields']} fields, too pale: {got['out'] or 'none'}")

    def ctl_render(self, mode):
        if self.page is None:
            self.open(PATH)
        self.ctl("render", mode=mode)

    def sizes(self):
        for width in (390, 360):
            page = self.open(PATH, viewport={"width": width, "height": 780})
            self.need("#nav-bar", "bar")
            self.check(page.evaluate(WIDTH) <= width, f"{width} px: the page is {page.evaluate(WIDTH)} px wide")
            bar, side = page.evaluate(BOX, "#nav-bar"), page.evaluate(BOX, "#nav")
            self.check(bar["shown"] and abs(bar["bottom"] - 780) <= 1 and bar["left"] <= 1 and bar["right"] >= width - 1, f"{width} px: the bar stands at the lower edge ({bar})")
            self.check(side["shown"] and side["top"] <= 1 and side["h"] < 90 and side["w"] >= width - 1, f"{width} px: the side is one row at the top ({side})")
            current = page.evaluate("[...document.querySelectorAll('#nav-bar [aria-current=page]')].map((e) => e.textContent.trim())")
            self.check(current == ["Installed"], f"{width} px: the bar marks {current}")
            hidden = page.evaluate("""() => { const out = [];
                for (const tr of document.querySelectorAll("#list tbody tr")) for (const s of ["a", ".stated[data-axis=controller] .axis", ".stated[data-axis=controller] .standing", ".stated[data-axis=health] .axis", ".stated[data-axis=health] .standing"]) {
                    const e = tr.querySelector(s), r = e && e.getBoundingClientRect();
                    if (!e || r.width < 4 || r.height < 4 || r.left < 0 || r.right > innerWidth || getComputedStyle(e).visibility === "hidden") out.push(tr.dataset.key + " " + s); }
                return out; }""")
            self.check(len(self.rows()) == 7 and not hidden, f"{width} px: each row shows its name and both states in words; not shown: {hidden or 'none'}")
            page.evaluate("window.scrollTo(0, document.documentElement.scrollHeight)")
            page.wait_for_timeout(150)
            last, bar = page.evaluate(BOX, "#list tbody tr:last-child"), page.evaluate(BOX, "#nav-bar")
            self.check(last["bottom"] <= bar["top"] + 1, f"{width} px: the bar does not cover the last app ({last['bottom']:.0f} of {bar['top']:.0f})")
        page = self.open(PATH, viewport={"width": 1280, "height": 300})
        page.evaluate("() => { const e = document.createElement('div'); e.style.height = '3000px'; document.querySelector('main').append(e); window.scrollTo(0, 2000); }")
        page.wait_for_timeout(150)
        side, bar = page.evaluate(BOX, "#nav"), page.evaluate(BOX, "#nav-bar")
        self.check(page.evaluate("scrollY") > 1000 and side["left"] <= 1 and side["top"] <= 1 and side["bottom"] >= 299, f"1280 px: the side stays in sight when the page is scrolled ({side})")
        self.check(not bar["shown"], "1280 px: the bar is not shown")

    def menus(self):
        for width, height in ((1280, 800), (360, 640)):
            page = self.open(PATH, site=self.long_names, java_script_enabled=False, viewport={"width": width, "height": height})
            for menu in ("#cluster-menu", "#you-menu"):
                self.need(menu, "menu")
                before = page.locator(f"{menu} .menu").is_visible()
                page.locator(f"{menu} > summary").click()
                box = page.locator(f"{menu} .menu").bounding_box()
                self.check(not before and box is not None and box["x"] >= 0 and box["x"] + box["width"] <= width and box["y"] >= 0 and box["y"] + box["height"] <= height,
                           f"{width} px, without script: {menu} opens inside the window ({box})")
                page.locator(f"{menu} > summary").click()
        page = self.open(PATH, site=self.long_names)
        name, entry = "c" * 90, "e" * 90
        cut = page.evaluate("""(name) => { const e = [...document.querySelectorAll("#cluster-menu > summary *")].find((n) => n.children.length === 0 && n.textContent.trim() === name);
            return e ? {cut: e.scrollWidth > e.clientWidth, right: e.getBoundingClientRect().right, side: document.getElementById("nav").getBoundingClientRect().right} : null; }""", name)
        self.check(cut is not None and cut["cut"] and cut["right"] <= cut["side"], f"a long name is cut in the side ({cut})")
        page.locator("#cluster-menu > summary").click()
        whole = page.evaluate("""(names) => { const box = document.querySelector("#cluster-menu .menu"), b = box.getBoundingClientRect();
            return names.map((name) => { const e = [...box.querySelectorAll("*")].find((n) => n.children.length === 0 && n.textContent.trim() === name);
                if (!e) return false; const range = document.createRange(); range.selectNodeContents(e); const r = range.getBoundingClientRect();
                return e.scrollWidth <= e.clientWidth + 1 && r.left >= b.left && r.right <= b.right + 1; }); }""", [name, entry])
        self.check(whole == [True, True], f"both long names are whole in the menu ({whole})")
        page.keyboard.press("Escape")
        after = page.evaluate("[document.getElementById('cluster-menu').open, document.activeElement === document.querySelector('#cluster-menu > summary')]")
        self.check(after == [False, True], f"Escape closes the menu and the focus is back on it (open {after[0]}, focus {after[1]})")
        page.locator("#you-menu > summary").click()
        page.mouse.click(900, 700)
        self.check(not page.evaluate("document.getElementById('you-menu').open"), "a press beside an open menu closes it")

    def theme(self):
        page = self.open(PATH)
        self.need("#you-menu", "menu of the reader")
        ground = "() => {" + COLOR + " return light(ground(document.querySelector('main'))); }"
        pressed = "[...document.querySelectorAll('[data-theme-choice]')].filter((b) => b.getAttribute('aria-pressed') === 'true').map((b) => b.dataset.themeChoice)"
        before = page.evaluate(ground)
        page.locator("#you-menu > summary").click()
        page.locator('[data-theme-choice="dark"]').click()
        page.wait_for_timeout(400)
        self.check(before > 0.5 and page.evaluate(ground) < 0.1 and page.evaluate(pressed) == ["dark"], f"Dark turns the page dark at once and is marked ({before:.2f} to {page.evaluate(ground):.2f}, {page.evaluate(pressed)})")
        if not page.evaluate("document.getElementById('you-menu').open"):
            page.locator("#you-menu > summary").click()
        look = page.evaluate("[...document.querySelectorAll('#you-menu [data-theme-choice]')].map((b) => { const s = getComputedStyle(b); return [s.backgroundColor, s.color, s.borderTopColor, s.boxShadow, s.fontWeight, b.querySelector('svg') ? getComputedStyle(b.querySelector('svg:last-of-type')).visibility : ''].join(); })")
        self.check(look[1] != look[0] and look[0] == look[2], "the chosen one looks other than the two that are not")
        page.reload(wait_until="load")
        self.check(page.evaluate(ground) < 0.1 and page.evaluate(pressed) == ["dark"], "the page that is loaded again is dark")
        page.goto(self.base + "/", wait_until="load")
        self.check(page.evaluate("document.documentElement.getAttribute('data-mode')") == "dark" and page.evaluate(pressed) == ["dark"], "the next page is dark")

    def circles(self):
        for mode in ("light", "dark"):
            page = self.open(PATH, bypass_csp=True, color_scheme=mode)
            self.need("svg.state", "circle")
            # Only three states stand on this page, so the others are drawn by turning one round: the colors
            # come from portal.css by data-state, and the shapes of all five are held by a Go test.
            page.evaluate(self.loom)
            wrong = page.evaluate("""() => {
                const out = [], look = (e, keys) => keys.map((k) => { const v = getComputedStyle(e)[k]; return k + " " + v; });
                for (const state of ["done", "work", "stopped", "error", "unknown"]) {
                    const mine = document.querySelector(`#list svg.state[data-state=${state}]`) || (() => { const c = document.querySelector("#list svg.state").cloneNode(true); c.setAttribute("data-state", state); document.querySelector("#list svg.state").parentElement.append(c); c.turned = true; return c; })();
                    const box = document.createElement("div"); box.innerHTML = loomState.of(state, 18); document.querySelector("main").append(box);
                    const theirs = box.firstElementChild;
                    const ring = mine.turned ? ["fill", "stroke"] : ["fill", "stroke", "strokeWidth", "strokeDasharray"];
                    const a = look(mine.children[0], ring), b = look(theirs.children[0], ring);
                    const near = (x, y) => x === y || (x.match(/[\\d.]+/g) || []).length > 0 && (x.match(/[\\d.]+/g) || []).every((n, i) => Math.abs(n - (y.match(/[\\d.]+/g) || [])[i]) < 0.01) && x.replace(/[\\d.]+/g, "") === y.replace(/[\\d.]+/g, "");
                    a.forEach((v, i) => { if (!near(v, b[i])) out.push(`${state}: the ring has ${v}, Loom's ${b[i]}`); });
                    if (!mine.turned && parseFloat(getComputedStyle(theirs.children[1]).strokeWidth) > 0) {
                        const sign = mine.querySelector("path"), k = ["fill", "stroke", "strokeWidth"];
                        if (!sign) out.push(`${state}: no sign`); else look(sign, k).forEach((v, i) => { if (!near(v, look(theirs.children[1], k)[i])) out.push(`${state}: the sign has ${v}, Loom's ${look(theirs.children[1], k)[i]}`); });
                    }
                    if (!mine.turned && parseFloat(theirs.children[2].getAttribute("r")) > 0) {
                        const dot = mine.querySelectorAll("circle")[1];
                        if (!dot) out.push(`${state}: no dot`); else if (getComputedStyle(dot).fill !== getComputedStyle(theirs.children[2]).fill) out.push(`${state}: the dot has ${getComputedStyle(dot).fill}`);
                    }
                }
                return out; }""")
            self.check(not wrong, f"{mode}: the circles look as Loom's ({wrong or 'all five'})")

    def live_list(self):
        try:
            page = self.open(PATH + "?namespace=default")
            self.need("tbody[data-keep-order]", "list that keeps its order")
            self.live()
            page.evaluate("window.__same = 1")
            state = "() => [...document.querySelector('form[data-filters] select[name=state]').options].map((o) => o.text)"
            first = page.evaluate(state)
            self.check("Something is wrong (1)" in first and "Health: Degraded (1)" not in first, f"one app is wrong before, and none is Degraded ({first})")
            before = self.rows()
            want = ["instance/default/backup-consumer", "instance/default/backup-provider", "instance/default/podinfo"]
            self.check([r["key"] for r in before] == want and before[-1]["health"] == {"word": "Healthy", "circle": "done"}, f"the last app is well before it breaks ({before[-1]})")
            self.ctl("render", mode="broken")
            self.changed()
            self.until(lambda: self.rows()[-1]["health"]["word"] != "Healthy", "the health of the last app to change")
            after = self.rows()
            self.check([r["key"] for r in after] == want, f"the app that broke keeps its place ({[r['key'] for r in after]})")
            self.check(after[-1]["health"] == {"word": "Degraded", "circle": "error"} and after[-1]["controller"]["word"] == "Applied" and after[-1]["group"] == "wrong", f"its circle and its word change ({after[-1]})")
            self.check(page.evaluate("window.__same") == 1, "the page was not loaded again")
            shown = page.evaluate(state)
            self.check("Something is wrong (2)" in shown and "Health: Degraded (1)" in shown, f"the numbers in the filter State follow, and a new word comes in ({shown})")
            page.reload(wait_until="load")
            self.check(shown == page.evaluate(state), "a reload shows the same options")
            self.check(self.keys()[0] == "instance/default/podinfo", f"after a reload it stands first ({self.keys()})")

            self.ctl("render", mode="ok")
            page = self.open(PATH)
            self.live()
            start, count = self.keys(), page.inner_text("#shown")
            self.ctl("render", mode="more")
            self.changed()
            self.until(lambda: "package/pkg/provider" in self.keys(), "the new app")
            self.check(self.keys() == ["package/pkg/podinfo", "package/pkg/provider"] + start[1:], f"a new app comes where the server puts it ({self.keys()[:3]})")
            self.check(count.strip() == "7 in 5 namespaces" and page.inner_text("#shown").strip() == "8 in 5 namespaces", f"the count follows ({count!r} to {page.inner_text('#shown')!r})")
            self.ctl("render", mode="gone")
            self.changed()
            self.until(lambda: "package/pkg/provider" not in self.keys(), "the app to go")
            self.check(self.keys() == [k for k in start if k != "instance/default/backup-consumer"], f"an app that is gone goes, and the others keep their places ({len(self.keys())} rows)")
            self.check(page.inner_text("#shown").strip() == "6 in 5 namespaces", f"the count follows again ({page.inner_text('#shown')!r})")
        finally:
            self.ctl("render", mode="ok")

    def row(self):
        page = self.open(PATH)
        cells = page.locator('#list tr[data-key="instance/default/podinfo"] :is(td, th)').count()
        if cells == 0:
            raise Missing("there is no row of default/podinfo")
        for i in range(cells):
            page = self.open(PATH)
            cell = page.locator('#list tr[data-key="instance/default/podinfo"] :is(td, th)').nth(i)
            cell.scroll_into_view_if_needed()
            box = cell.bounding_box()
            page.mouse.click(box["x"] + box["width"] - 6, box["y"] + box["height"] / 2)
            try:
                self.until(lambda: page.evaluate("location.pathname") == "/instances/default/podinfo", "the page of the app", 4)
                good = True
            except Missing:
                good = False
            self.check(good, f"a press on cell {i + 1} of {cells} opens the app")

    def frames(self):
        marked = "(nav) => [...document.querySelectorAll(nav + ' [aria-current=page]')].map((e) => e.id)"
        sheets = "[...document.styleSheets].map((s) => new URL(s.href).pathname)"
        for nav, size in (("#nav", WIDE), ("#nav-bar", {"width": 390, "height": 780})):
            page = self.open(PATH, viewport=size)
            self.need(nav, "navigation")
            page.evaluate("window.__same = 1")
            page.locator(f'{nav} .entry[href="/"], {nav} .place[href="/"]').click()
            self.until(lambda: page.evaluate("location.pathname") == "/" and page.inner_text("main h1") == "Home", "Home")
            self.until(lambda: page.title().startswith("Home"), "the title of Home")
            self.check(page.evaluate("window.__same") == 1 and "/static/old.css" not in page.evaluate(sheets), f"from {nav}: the way to Home keeps the frame ({page.evaluate(sheets)})")
            self.check(page.evaluate(marked, "#nav") == ["nav-home"] and page.evaluate(marked, "#nav-bar") == ["bar-home"], f"the side and the bar mark Home ({page.evaluate(marked, '#nav')}, {page.evaluate(marked, '#nav-bar')})")
            page.locator(f'{nav} a[href="/installed"]').click()
            self.until(lambda: page.evaluate("location.pathname") == PATH and len(self.rows()) == 7, "Installed")
            self.check(page.evaluate("window.__same") == 1 and page.evaluate(marked, "#nav") == ["nav-installed"] and page.evaluate(marked, "#nav-bar") == ["bar-installed"], f"and back: Installed is marked in the side and in the bar ({page.evaluate(marked, '#nav')})")
            page.go_back()
            self.until(lambda: page.evaluate("location.pathname") == "/" and page.locator("main h1").count() == 1 and page.inner_text("main h1") == "Home", "Home after Back")
            page.go_forward()
            self.until(lambda: page.evaluate("location.pathname") == PATH and page.locator(".shell #list").count() == 1, "Installed after Forward")
            self.check(len(self.rows()) == 7, "Back and Forward each show a whole page")

    def lost(self):
        page = self.open(PATH)
        self.need(".main #region-banner", "line for a lost stream")
        self.live()
        page.evaluate("""() => { const e = document.createElement("div"); e.style.height = "5000px"; document.querySelector("main").append(e); window.scrollTo(0, 3000); window.__said = new Set();
            for (const el of document.querySelectorAll('[role=status], [role=alert], [aria-live]:not([aria-live=off])')) new MutationObserver(() => window.__said.add(el.id || el.tagName)).observe(el, {subtree: true, childList: true, characterData: true}); }""")
        try:
            self.ctl("refuse", on=1)
            self.ctl("drop")
            self.until(lambda: not page.evaluate("document.getElementById('region-banner').hidden"), "the line")
            line, link = page.evaluate(BOX, "#region-banner"), page.evaluate(BOX, "#region-banner a")
            self.check(page.evaluate("scrollY") > 2000 and 0 <= line["top"] < 120 and link["shown"] and 0 <= link["top"] and link["bottom"] <= 800, f"the line and its Reload link are in sight on a page that is scrolled ({line['top']:.0f}, {link['top']:.0f})")
            red = page.evaluate("() => {" + COLOR + " const e = document.getElementById('region-banner'); const all = [e, ...e.querySelectorAll('*')].flatMap((n) => { const s = getComputedStyle(n); return [s.backgroundColor, s.color, s.borderTopColor, s.borderLeftColor]; }).map(rgba); return all.some((c) => c[3] > 0 && c[0] > c[1] + 40 && c[0] > c[2] + 40); }")
            self.check(red, "the line is red")
            self.measure("with the line of a lost stream", fields=0)
            words = page.inner_text("#region-banner")
            self.check("Showing data read" in words and "Reconnecting" in words, f"it says what the page shows ({words!r})")
            self.check(page.evaluate("[...window.__said]") == ["live"], f"only the live mark speaks ({page.evaluate('[...window.__said]')})")
        finally:
            self.ctl("refuse", on=0)
        self.until(lambda: page.evaluate("document.getElementById('region-banner').hidden"), "the line to go")
        self.check(True, "the line goes when the stream is back")

    def filters(self):
        page = self.open(PATH, java_script_enabled=False)
        self.need("#more-filters", "button More")
        uses = page.locator("[name=uses]")
        before = uses.is_visible()
        page.locator("#more-filters > summary").click()
        self.check(not before and uses.is_visible(), f"More opens without script (Uses shows: {before}, then {uses.is_visible()})")
        page.locator("main form [name=state]").select_option("wrong")
        page.locator("main form [name=q]").fill("pod")
        page.locator("main form button[type=submit]").click()
        self.until(lambda: "state=wrong" in page.url, "the address of the sent form")
        page.wait_for_load_state("load")
        self.check("state=wrong" in page.url and page.locator("#list tbody tr").count() == 1, f"the form sends without script ({page.url})")

        page = self.open(PATH)
        key = "opm-portal.filters.installed:" + page.evaluate("document.documentElement.getAttribute('data-context')")
        page.evaluate("([k, v]) => localStorage.setItem(k, v)", [key, "state=wrong"])
        page.goto(self.base + PATH, wait_until="commit")
        self.until(lambda: page.evaluate("location.search") == "?state=wrong", "the remembered group")
        page.wait_for_load_state("load")
        self.check(self.keys() == ["package/pkg/podinfo"], f"a remembered group is used again ({self.keys()})")
        page.goto(self.base + "/", wait_until="load")
        page.evaluate("([k, v]) => localStorage.setItem(k, v)", [key, "state=bogus&namespace=default"])
        page.goto(self.base + PATH, wait_until="commit")
        self.until(lambda: "namespace=default" in page.evaluate("location.search"), "the remembered namespace")
        self.check(page.evaluate("location.search") == "?namespace=default", f"a remembered group that nobody knows is dropped ({page.evaluate('location.search')})")

        page = self.open(PATH)
        self.live()
        page.locator("#more-filters > summary").click()
        page.evaluate("window.__list = document.getElementById('list')")
        self.changed()
        self.until(lambda: page.evaluate("document.getElementById('list') !== window.__list || document.getElementById('list').classList.contains('refreshed')"), "a refresh of the list")
        self.check(page.evaluate("document.getElementById('more-filters').open") and page.locator("[name=uses]").is_visible(), "More stays open when the list refreshes")

    def all(self):
        for name, part in (("contrast", self.contrast), ("sizes", self.sizes), ("menus", self.menus), ("theme", self.theme), ("circles", self.circles), ("live", self.live_list),
                           ("row", self.row), ("frames", self.frames), ("lost", self.lost), ("filters", self.filters)):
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
    if len(sys.argv) != 5:
        print(__doc__)
        return 2
    engine, base, long_names, loom = sys.argv[1], sys.argv[2].rstrip("/"), sys.argv[3].rstrip("/"), sys.argv[4]
    with sync_playwright() as p:
        return 0 if Run(p, engine, base, long_names, loom).all() else 1


if __name__ == "__main__":
    sys.exit(main())
