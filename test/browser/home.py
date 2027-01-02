"""home.py: Home, in a real browser.

Usage: python3 home.py <browser> <site URL> <context>

The site (serveStaleSite in cmd/opm-portal/browser_test.go) is the UI over the F1 capture with a stream
that this script drives, and POST /ctl/render picks what the cluster holds: ok (F1, where a package and a
claim are wrong), broken (the image of default/podinfo cannot be pulled too), more (one package more,
whose claim is refused), gone (default/backup-consumer is not there). Each part prints one line for each
check and runs on its own, so a run names every part that fails; the exit code is 1 when one did.

contrast    Every text has 4.5 to 1 and the border of every field 3 to 1, in light and in dark, with
            three things wrong and both folds open.
sizes       At 390 and 360 px the page does not scroll sideways, also with both folds open, the bar marks
            Home, and it covers nothing at the end. The rows of what is wrong have one height, at each
            width from 1280 to 360 px, also beside one with a state more, and the message of the cluster has one line.
plain       Without script the page says "not live", both folds open, and a press on a group works.
mark        The words beside the title say "read live" while the stream is open, "not live" when it is
            lost, and "read live" again only once the page was read again. They do not speak on their own.
live        A second app breaks: the heading and the number of its group follow, its row comes, the rows that
            were there keep their order, and what is folded open stays open. One that is well again loses its
            row. The next load has the order of the server.
packages    A package breaks: its row, its group and the number beside Home follow the list of the packages
            alone, without a reload. On Installed it goes to the group of what is wrong in the same way.
side        The number beside Home goes up while the page of a catalog is open, with no load of the page,
            and stays right after a move.
groups      A press on each group opens a list that is as long as its number, in the same frame.
events      The field Resource leaves the lines of one object, says their number once, and the events stay
            open. The empty choice leads to all of them.
remembered  Filters that an earlier portal remembered for its tabs filter nothing, on Home, on Providers and on
            Catalogs, and nobody is led away from Home.

With OPM_PORTAL_BROWSER_SHOTS set, a part that fails saves a screenshot there.
"""

import os
import re
import sys
import time
import traceback
from urllib.parse import quote

from playwright.sync_api import Error, sync_playwright

PATH = "/"
WIDE = {"width": 1280, "height": 800}
FIRST, CLAIM = "package/pkg/podinfo", "claim/default.refused-claim-fixture"
BROKEN, LATER = "instance/default/podinfo", "package/pkg/provider"
OPM = "/catalog?path=opmodel.dev%2Fcatalogs%2Fopm%40v4"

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


# What Home says: its rows by key, its heading, the numbers of the groups, and the number in the side.
STATE = """() => {
    const text = (e) => e ? e.textContent.replace(/\\s+/g, " ").trim() : null;
    const tallies = {};
    document.querySelectorAll("#groups a.tally").forEach((a) => { tallies[a.dataset.group] = text(a.querySelector("b")); });
    return {
        keys: [...document.querySelectorAll("#wrong [data-keep-order] .need")].map((e) => e.dataset.key),
        heading: text(document.querySelector("#wrong h2")), tallies,
        side: ((text(document.querySelector("#nav-home .count")) || "").match(/\\d+/) || [""])[0],
        word: text(document.querySelector("#read-live [data-live-word]")), mark: text(document.querySelector("#live .live-text")),
        folds: ["platform-conditions", "platform-events"].map((id) => { const d = document.getElementById(id); return d ? d.open : null; }),
    };
}"""


WIDTH = "() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth)"
BOX = "(s) => { const e = document.querySelector(s); if (!e) return null; const r = e.getBoundingClientRect(); return {left: r.left, right: r.right, top: r.top, bottom: r.bottom, w: r.width, h: r.height, shown: getComputedStyle(e).display !== 'none' && r.width > 0}; }"


class Missing(Exception):
    """A part cannot go on, because what it stands on is not there."""


class Run:
    def __init__(self, p, engine, base, context):
        self.engine, self.base, self.context = engine, base, context
        self.browser = getattr(p, engine).launch()
        self.ok, self.page, self.part = True, None, ""

    def open(self, path=PATH, **options):
        if self.page is not None:
            self.page.context.close()
        options.setdefault("viewport", WIDE)
        options.setdefault("color_scheme", "light")
        self.page = self.browser.new_context(**options).new_page()
        self.page.set_default_timeout(6000)
        self.page.goto(self.base + path, wait_until="load")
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

    def state(self):
        return self.page.evaluate(STATE)

    def live(self):
        """Waits until the page follows the stream."""
        self.until(lambda: self.page.evaluate("(document.querySelector('#live .live-text') || {}).textContent") == "Live", "the word Live")

    def changed(self):
        """Says on the stream that the apps changed."""
        self.ctl("send", frame='event: upsert\ndata: {"topic":"instances","kind":"ModuleInstance","namespace":"default","name":"podinfo"}')

    def package_changed(self):
        """Says on the stream that a package changed, and nothing of the instances."""
        self.ctl("send", frame='event: upsert\ndata: {"topic":"packages","kind":"ModulePackage","namespace":"pkg","name":"provider"}')

    def render(self, mode):
        """Picks what the cluster holds. The open page does not know of it until changed()."""
        if self.page is None:
            self.open()
        self.ctl("render", mode=mode)

    def unfold(self):
        for fold in ("#platform-conditions", "#platform-events"):
            self.need(f"{fold} > summary", "fold")
            if not self.page.evaluate("(s) => document.querySelector(s).open", fold):
                self.page.locator(f"{fold} > summary").click()

    def same(self):
        """Marks the open document, so that a load of a page can be told from a swap."""
        self.page.evaluate("window.__same = 1")

    # --- the parts ---

    def contrast(self):
        self.render("broken")
        for mode in ("light", "dark"):
            page = self.open(color_scheme=mode)
            self.need("#wrong .need", "row of what is wrong")
            # A WebKit that was just started draws its first frame only seconds later, and a click waits for frames.
            page.evaluate("new Promise((r) => requestAnimationFrame(() => r(true)))")
            self.unfold()
            page.evaluate("document.fonts.ready.then(() => true)")
            page.mouse.move(1, 1)
            page.wait_for_timeout(250)
            got = page.evaluate(PALE)
            self.check(not got["out"] and got["texts"] > 40 and got["fields"] >= 1, f"{mode}: {got['texts']} texts and {got['fields']} fields, too pale: {got['out'] or 'none'}")
        # The measure can fail: a text that is too pale is named.
        page.evaluate("() => { const e = document.createElement('p'); e.textContent = 'too pale'; e.style.color = '#999'; e.style.background = '#fff'; document.querySelector('main').append(e); }")
        self.check(any("too pale" in line for line in page.evaluate(PALE)["out"]), "the measure names a text that is too pale")

    def sizes(self):
        # In "more" the package holds a refused claim, so its row has one state more than the others.
        for mode, width in (("broken", 1280), ("broken", 900), ("broken", 390), ("broken", 360), ("more", 1280), ("more", 700), ("more", 600), ("more", 561), ("more", 390), ("more", 360)):
            self.render(mode)
            page = self.open(viewport={"width": width, "height": 780})
            self.need("#wrong .need", "row of what is wrong")
            page.evaluate("document.fonts.ready.then(() => true)")
            rows = page.evaluate("""() => [...document.querySelectorAll("#wrong .need")].map((e) => { const p = e.querySelector("p.context"), s = p && getComputedStyle(p), a = e.querySelector("a.button").getBoundingClientRect();
                const line = s && (parseFloat(s.lineHeight) || 1.5 * parseFloat(s.fontSize));
                return {h: e.getBoundingClientRect().height, lines: p ? (p.getBoundingClientRect().height - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom)) / line : 0, open: a.width > 20 && a.left >= 0 && a.right <= innerWidth}; })""")
            heights = [r["h"] for r in rows]
            self.check(len(rows) == 3 and max(heights) - min(heights) <= 1 and min(heights) > 20, f"{mode}, {width} px: the rows are equally high ({heights})")
            self.check(all(r["lines"] < 1.5 for r in rows), f"{width} px: each message has one line ({[round(r['lines'], 1) for r in rows]})")
            self.check(all(r["open"] for r in rows), f"{width} px: each row shows its button Open")
            self.check(page.evaluate(WIDTH) <= width, f"{width} px: the page is {page.evaluate(WIDTH)} px wide")
            self.unfold()
            self.check(page.evaluate(WIDTH) <= width, f"{width} px: with both folds open it is {page.evaluate(WIDTH)} px wide")
            if width > 500:
                continue
            current = page.evaluate("[...document.querySelectorAll('#nav-bar [aria-current=page]')].map((e) => e.id)")
            self.check(current == ["bar-home"], f"{width} px: the bar marks {current}")
            page.evaluate("window.scrollTo(0, document.documentElement.scrollHeight)")
            page.wait_for_timeout(150)
            last, bar = page.evaluate(BOX, "#lately"), page.evaluate(BOX, "#nav-bar")
            self.check(last["bottom"] <= bar["top"] + 1, f"{width} px: the bar does not cover the end of the page ({last['bottom']:.0f} of {bar['top']:.0f})")

    def plain(self):
        self.render("ok")
        page = self.open(java_script_enabled=False)
        self.need("#read-live [data-live-word]", "word beside the title")
        self.check(self.state()["word"] == "not live" and page.locator("#read-live [data-live-word]").is_visible(), f"without script it says {self.state()['word']!r}")
        self.unfold()
        self.check(page.locator("#platform-conditions [data-condition]").first.is_visible() and page.locator("#platform-events tbody tr").first.is_visible(), "both folds open without script")
        self.need('#groups a.tally[data-group="wrong"]', "group of what is wrong")
        page.locator('#groups a.tally[data-group="wrong"]').click()
        self.until(lambda: page.url.endswith("/installed?state=wrong"), "the list of what is wrong")
        self.check(page.locator("#list tbody tr").count() == 1, "a press on a group opens its list")

    def mark(self):
        self.render("ok")
        page = self.open()
        self.need("#read-live [data-live-word]", "word beside the title")
        self.live()
        self.until(lambda: self.state()["word"] == "read live", "the words \"read live\"")
        self.check(self.context in page.inner_text("#read-live"), f"beside the title stands {page.inner_text('#read-live')!r}")
        page.evaluate("""() => { window.__said = new Set();
            for (const el of document.querySelectorAll('[role=status], [role=alert], [aria-live]:not([aria-live=off])')) new MutationObserver(() => window.__said.add(el.id || el.tagName)).observe(el, {subtree: true, childList: true, characterData: true}); }""")
        try:
            self.ctl("refuse", on=1)
            self.ctl("drop")
            self.until(lambda: self.state()["word"] == "not live", "the words \"not live\"")
            self.check(self.state()["mark"] != "Live", f"the live mark agrees ({self.state()['mark']!r})")
            # The stream comes back, and the page is being read again.
            fetched = int(page.request.get(self.base + "/ctl/state").text().split()[1])
            self.ctl("fetch", mode="hold")
            self.ctl("refuse", on=0)
            self.until(lambda: int(page.request.get(self.base + "/ctl/state").text().split()[1]) > fetched, "the page to be read again", 70)
            page.wait_for_timeout(300)
            self.check(self.state()["word"] == "not live", f"while the page is read again it says {self.state()['word']!r}")
            self.ctl("fetch", mode="ok")
            self.ctl("release")
            self.until(lambda: self.state()["word"] == "read live", "the words \"read live\" after the page was read")
            self.check(self.state()["mark"] == "Live", "it says \"read live\" once the page was read again")
            self.check(page.evaluate("[...window.__said]") == ["live"], f"only the live mark speaks ({page.evaluate('[...window.__said]')})")
        finally:
            self.ctl("fetch", mode="ok")
            self.ctl("refuse", on=0)

    def follow(self):
        self.render("ok")
        page = self.open()
        self.need("#wrong [data-keep-order]", "list of what is wrong")
        self.live()
        self.same()
        self.unfold()
        start = self.state()
        self.check(start["keys"] == [FIRST, CLAIM] and start["heading"] == "2 things are wrong" and start["tallies"].get("wrong") == "1", f"two things are wrong before ({start['heading']!r}, {start['keys']}, {start['tallies']})")
        # Measured from the top of the part, because a browser scrolls a page whose upper parts grow.
        down = lambda: page.evaluate(BOX, f'#wrong .need[data-key="{FIRST}"]')["top"] - page.evaluate(BOX, "#wrong")["top"]
        top = down()
        self.render("more")
        self.changed()
        self.until(lambda: LATER in self.state()["keys"], "the row of the app that broke")
        now = self.state()
        self.check(now["keys"] == [FIRST, LATER, CLAIM], f"its row stands behind the one that the server has before it ({now['keys']})")
        self.check(abs(down() - top) <= 1, "the first row stays where it was")
        self.check(now["heading"] == "3 things are wrong" and now["tallies"].get("wrong") == "2", f"the heading and the group follow ({now['heading']!r}, {now['tallies']})")
        self.check(now["folds"] == [True, True], f"what is folded open stays open ({now['folds']})")
        self.render("ok")
        self.changed()
        self.until(lambda: LATER not in self.state()["keys"], "the row to go")
        self.check(self.state()["keys"] == [FIRST, CLAIM] and self.state()["heading"] == "2 things are wrong", f"an app that is well again loses its row ({self.state()['keys']})")
        # One that the server puts before all others: the rows that are there keep their order.
        self.render("broken")
        self.changed()
        self.until(lambda: BROKEN in self.state()["keys"], "the row of default/podinfo")
        now = self.state()
        self.check([k for k in now["keys"] if k != BROKEN] == [FIRST, CLAIM] and now["heading"] == "3 things are wrong", f"the others keep their order ({now['keys']})")
        words = page.inner_text(f'#wrong .need[data-key="{BROKEN}"]')
        self.check("image" in words.lower() and "Degraded" in words, f"the new row tells the cause and the state ({words!r})")
        self.check(now["folds"] == [True, True] and page.evaluate("window.__same") == 1, "the folds stay open, and the page was not loaded again")
        page.reload(wait_until="load")
        self.check(self.state()["keys"] == [BROKEN, FIRST, CLAIM], f"the next load has the order of Installed ({self.state()['keys']})")

    def packages(self):
        self.render("ok")
        page = self.open()
        self.need("#wrong [data-keep-order]", "list of what is wrong")
        self.live()
        self.same()
        start = self.state()
        self.check(start["tallies"].get("wrong") == "1" and start["side"] == "2" and LATER not in start["keys"], f"before, one app is wrong ({start['tallies']}, {start['side']!r} beside Home)")
        self.render("more")
        self.package_changed()
        self.until(lambda: LATER in self.state()["keys"], "the row of the package that broke")
        now = self.state()
        self.check(now["tallies"].get("wrong") == "2" and now["heading"] == "3 things are wrong", f"the groups and the heading follow ({now['tallies']}, {now['heading']!r})")
        self.until(lambda: self.state()["side"] == "3", "the number beside Home to go up")
        self.check(page.evaluate("window.__same") == 1, "without a reload")
        self.render("ok")
        page = self.open("/installed")
        self.live()
        self.same()
        row = f'#list tr[data-key="{LATER}"]'
        self.check(page.locator(row).count() == 0, "before, the package is not on Installed")
        self.render("more")
        self.package_changed()
        self.until(lambda: page.locator(row).count() == 1, "the row of the package on Installed")
        self.check(page.locator(row).get_attribute("data-group") == "wrong" and page.evaluate("window.__same") == 1, "its row comes in the group of what is wrong, without a reload")

    def side(self):
        self.render("ok")
        page = self.open(OPM)
        self.need("#nav-home", "entry Home in the side")
        self.live()
        self.same()
        self.check(self.state()["side"] == "2", f"the page of a catalog shows {self.state()['side']!r} beside Home")
        self.render("broken")
        self.changed()
        self.until(lambda: self.state()["side"] == "3", "the number beside Home to go up")
        self.check(page.evaluate("window.__same") == 1, "the number goes up while the page of a catalog stays open")
        marked = page.evaluate("[...document.querySelectorAll('#nav [aria-current=page]')].map((e) => e.id)")
        self.check(marked == ["nav-catalogs"], f"the side still marks the open page ({marked})")
        page.locator("#nav-home").click()
        self.until(lambda: page.locator("#wrong .need").count() == 3, "Home with three rows")
        self.check(self.state()["side"] == "3" and self.state()["heading"] == "3 things are wrong" and page.evaluate("window.__same") == 1, f"Home says the same number, in the same frame ({self.state()['heading']!r})")
        self.render("ok")
        self.changed()
        self.until(lambda: self.state()["side"] == "2", "the number to go down")
        self.check(True, "and it goes down again")

    def groups(self):
        self.render("broken")
        page = self.open()
        self.need("#groups a.tally", "group")
        for group, number in self.state()["tallies"].items():
            page = self.open()
            self.same()
            page.locator(f'#groups a.tally[data-group="{group}"]').click()
            self.until(lambda: page.evaluate("location.pathname + location.search") == f"/installed?state={group}", f"the list of the group {group}")
            self.until(lambda: page.locator(".shell #main h1").inner_text() == "Installed", "Installed")
            rows = page.locator("#list tbody tr").count()
            self.check(number == str(rows) and page.evaluate("window.__same") == 1, f"{group}: Home says {number}, the list has {rows}, and the page is swapped")
        page.go_back()
        self.until(lambda: page.evaluate("location.pathname") == PATH and page.locator("#wrong").count() == 1, "Home after Back")
        self.check(True, "Back leads to Home")

    def events(self):
        self.render("ok")
        page = self.open()
        self.need("#platform-events select[name=eresource]", "field Resource")
        self.unfold()
        lines = "document.querySelectorAll('#platform-events tbody tr').length"
        total = page.evaluate(lines)
        page.select_option("#platform-events select[name=eresource]", "platform")
        self.until(lambda: page.evaluate("location.pathname + location.search") == "/?eresource=platform", "the address of the field")
        self.until(lambda: page.evaluate(lines) < total, "the lines of one object")
        few = page.evaluate(lines)
        self.until(lambda: re.search(rf"\b{few}\b.*\b{total}\b", page.evaluate("document.querySelector('#live .live-note').textContent")), "the number of the lines to be said")
        self.check(0 < few < total and page.evaluate("document.getElementById('platform-events').open"), f"the field leaves {few} of {total} lines, and the events stay open")
        page.select_option("#platform-events select[name=eresource]", "")
        self.until(lambda: page.evaluate(lines) == total, "all events")
        self.check("eresource=platform" not in page.url, f"the empty choice leads to all of them ({page.url})")

    def remembered(self):
        self.render("ok")
        page = self.open("/catalogs")
        kept = {"providers": "pstatus=refused", "catalogs": "csource=claim", "providers-page": "pstatus=refused", "catalogs-page": "csource=claim"}
        whole = page.locator("#list tbody tr").count()
        for path, title, rows in ((PATH, "Home", None), ("/providers", "Providers", 2), ("/catalogs", "Catalogs", whole)):
            page.evaluate("([c, kept]) => { for (const [k, v] of Object.entries(kept)) localStorage.setItem(`opm-portal.filters.${k}:${c}`, v); }", [self.context, kept])
            page.goto(self.base + path, wait_until="load")
            page.wait_for_timeout(300)
            at, head, n = page.evaluate("location.pathname + location.search"), page.locator("main h1").inner_text(), page.locator("#list tbody tr").count()
            self.check(at == path and head == title and rows in (None, n), f"{path} opens without a filter ({at}, {head!r}, {n} rows)")
        for key, title in (("home", "Home"), ("providers", "Providers"), ("catalogs", "Catalogs")):
            page.locator(f"#nav-{key}").click()
            self.until(lambda: page.locator("main h1").inner_text() == title, title)
            self.check(page.evaluate("location.search") == "", f"a press on {title} brings no filter ({page.evaluate('location.search')!r})")

    def all(self):
        for name, part in (("contrast", self.contrast), ("sizes", self.sizes), ("plain", self.plain), ("mark", self.mark), ("live", self.follow), ("packages", self.packages), ("side", self.side),
                           ("groups", self.groups), ("events", self.events), ("remembered", self.remembered)):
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
    if len(sys.argv) != 4:
        print(__doc__)
        return 2
    engine, base, context = sys.argv[1], sys.argv[2].rstrip("/"), sys.argv[3]
    with sync_playwright() as p:
        return 0 if Run(p, engine, base, context).all() else 1


if __name__ == "__main__":
    sys.exit(main())
