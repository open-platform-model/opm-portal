"""tabs.py: Events, Logs, Conditions and Provider of an app, and the pages for providers and catalogs, in a real browser.

Usage: python3 tabs.py <browser> <site URL>

The site (serveStaleSite in cmd/opm-portal/browser_test.go) is the UI over the F1 capture with a stream
that this script drives, and POST /ctl/render picks what the cluster holds: ok (F1), broken (the image of
default/podinfo cannot be pulled), happened (F1 with one more event of a Pod of podinfo) or more (F1 and a
package whose claim is refused). Nothing here leaves the
machine: a link to the documentation is read and not followed. Each part prints one line for each check and
runs on its own, so a run names every part that fails; the exit code is 1 when one did.

contrast    Every text has 4.5 to 1, in light and in dark, on each of the tabs and pages.
log         The log of the first container follows by itself. Its lines come in with their numbers, as text
            also where they look like markup, and the state reads "Live". Who reads the end stays at the end;
            who scrolled up stays there. A live change of the page leaves the log, its place and the focus
            alone, and a field in use its choices. Lines that are left out are named. The end of the log takes "Live" away, and the word
            says why it ended: "Ended" stands only where the container is done.
buttons     "Before the restart" follows the other log and back, and the wrap breaks long lines. Each says
            whether it is pressed, and works with the keyboard.
container   Another container in the field is another log, without a reload, and the first is let go.
events      From an event to all events of its object, and a type, without a reload. A new event comes in
            and changes the number on the tab, and the focus stays. An event of a Pod comes in the same way.
provider    From Providers to the provider, to an app that uses it, and back, without a reload.
catalog     From Catalogs to a catalog, its contents and who uses it. The links to the documentation open a
            page of their own that learns nothing of this one.
plain       Without script each of this is a link or a form.
old         An old address of Resources and of YAML shows the page that took its place.

With OPM_PORTAL_BROWSER_SHOTS set, a part that fails saves a screenshot there.
"""

import json
import os
import sys
import time
import traceback
from urllib.parse import parse_qs, quote, urlsplit

from playwright.sync_api import Error, sync_playwright

PATH = "/instances/default/podinfo"
PROVIDER = "/instances/default/backup-provider"
CONSUMER = "/instances/default/backup-consumer"
PACKAGE = "/packages/pkg/podinfo"
WIDE = {"width": 1280, "height": 800}
DEPLOYMENT = "obj:apps/Deployment/default/podinfo-podinfo"
OPM = "/catalog?path=" + quote("opmodel.dev/catalogs/opm@v4", safe="")
BACKUP = "/catalog?path=" + quote("testing.opmodel.dev/catalogs/controller/backup@v0", safe="")
REFUSED = "/catalog?path=" + quote("testing.opmodel.dev/catalogs/controller/refused-claim-fixture-absent@v0", safe="")
DOCS = "https://open-platform-model.github.io/opmodel.dev/catalogs/opm/"
LOG = "#logs [data-log-topic]"
LINES = LOG + " pre.log-lines"

# What the log shows: its lines, its state, and where it is scrolled.
SHOWN = """() => {
    const log = document.querySelector("#logs [data-log-topic]"), pre = log && log.querySelector("pre.log-lines");
    if (!pre) return null;
    const lines = [...pre.querySelectorAll("[data-n]")], state = log.querySelector(".log-state .standing");
    const circle = state && state.querySelector("svg[data-state]");
    return {
        numbers: lines.map((l) => Number(l.dataset.n)), texts: lines.map((l) => l.textContent.replace(/\\n$/, "")),
        drawn: lines.length > 0 && !["none", "normal", '""'].includes(getComputedStyle(lines[0], "::before").content),
        word: state ? state.textContent.trim() : "", circle: circle ? circle.dataset.state : "",
        top: pre.scrollTop, bottom: pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 2, over: pre.scrollWidth - pre.clientWidth,
        focused: document.activeElement === pre, same: pre === window.__pre, markup: pre.querySelectorAll("b, img, script").length,
    };
}"""


PICKED = "() => { const o = document.querySelector('#logs select[name=log]').selectedOptions[0]; return o ? o.value + ' ' + o.textContent.trim() : ''; }"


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
        if (!walk.currentNode.data.trim() || e.closest("select, script, style, svg, [hidden], .skip, .vh, .said")) continue;
        const s = getComputedStyle(e), range = document.createRange(); range.selectNodeContents(walk.currentNode);
        const box = range.getBoundingClientRect();
        if (s.visibility === "hidden" || s.display === "none" || box.width < 1 || box.height < 1) continue;
        texts.add(e);
        const back = ground(e), got = ratio(over(rgba(s.color), back), back);
        if (got < 4.5) out.push(`"${walk.currentNode.data.trim().slice(0, 40)}" ${got.toFixed(2)}`);
    }
    return {out, texts: texts.size};
}"""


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

    def changed(self, topic="instance:default/podinfo"):
        """Says on the stream that something with this topic changed."""
        self.ctl("send", frame="event: upsert\ndata: " + json.dumps({"topic": topic}))

    def query(self):
        return parse_qs(urlsplit(self.page.url).query)

    def live(self):
        self.until(lambda: self.page.evaluate("(document.querySelector('#live .live-text') || {}).textContent") == "Live", "the word Live")

    def stay(self):
        self.page.evaluate("window.__same = 1")

    def same(self):
        return self.page.evaluate("window.__same") == 1

    # --- the parts ---

    def contrast(self):
        pages = [(PATH + "?tab=events", "#events"), (PATH + "?tab=logs", "#logs"), (PATH + "?tab=conditions", "#conditions"),
                 (PROVIDER + "?tab=provider", "#provider"), (PROVIDER + "?tab=conditions", "#conditions"), (PACKAGE + "?tab=conditions", "#conditions"),
                 ("/packages/pkg/provider?tab=provider", "#provider"), ("/providers", "#list"), ("/catalogs", "#list"), (OPM, "#contents"), (OPM + "&tab=users", "#users"),
                 (BACKUP, "#contents"), (REFUSED, "#contents"), (REFUSED + "&tab=events", "#events"), (OPM + "&q=zzz", "#contents")]
        try:
            self.render("more")
            for mode in ("light", "dark"):
                for path, part in pages:
                    page = self.open(path, color_scheme=mode)
                    page.evaluate("document.fonts.ready.then(() => true)")
                    page.mouse.move(1, 1)
                    page.wait_for_timeout(200)
                    if page.locator(".shell " + part).count() != 1:
                        self.check(False, f"{mode}, {path}: there is no {part} in the new frame")
                        continue
                    got = page.evaluate(PALE)
                    self.check(not got["out"] and got["texts"] > 15, f"{mode}, {path}: {got['texts']} texts, too pale: {got['out'] or 'none'}")
        finally:
            self.render("ok")

    def topics(self):
        """Collects the topics that the page asks for and lets go, from now on."""
        posts = []

        def record(request):
            if request.method == "POST" and request.url.endswith("/topics") and request.post_data:
                posts.append(json.loads(request.post_data))

        self.page.on("request", record)

        def held():
            out = set()
            for p in posts:  # one change can come in two requests, so the net effect counts
                out |= set(p.get("add") or [])
                out -= set(p.get("remove") or [])
            return out

        return held

    def log_at(self, path):
        """Opens a tab Logs, and answers the topic of its log and the topics that the page holds."""
        if self.page is not None:
            self.page.context.close()
        ctx = self.browser.new_context(viewport=WIDE, color_scheme="light")
        self.page = ctx.new_page()
        self.page.set_default_timeout(6000)
        held = self.topics()
        self.page.goto(self.base + path, wait_until="load")
        self.need(LINES, "log")
        self.live()
        topic = self.page.locator(LOG).get_attribute("data-log-topic")
        self.until(lambda: topic in held(), f"the page to ask for {topic}")
        return topic, held

    def say(self, topic, *texts):
        for t in texts:
            self.ctl("send", frame="event: log\ndata: " + json.dumps({"topic": topic, "item": {"type": "line", "text": t}}))

    def snapshot(self, topic, texts):
        self.ctl("send", frame="event: snapshot\ndata: " + json.dumps({"topic": topic, "items": [{"type": "line", "text": t} for t in texts]}))

    def log(self):
        topic, _ = self.log_at(PATH + "?tab=logs")
        page = self.page
        first = page.evaluate(SHOWN)
        self.check(first["word"] not in ("", "Live") and first["circle"] not in ("", "done", "error"), f"before the first line the state is {first['word']!r}")
        self.snapshot(topic, [f"line {i}" for i in range(1, 121)])
        self.until(lambda: len(page.evaluate(SHOWN)["numbers"]) == 120, "the lines")
        got = page.evaluate(SHOWN)
        self.check(got["numbers"] == list(range(1, 121)) and got["texts"][4] == "line 5" and got["drawn"], "each line has its number, and the number is no part of its text")
        self.check(got["word"] == "Live" and got["circle"] not in ("", "error", "unknown"), f"the state reads {got['word']!r} with the circle {got['circle']!r}")
        self.say(topic, "<b>bold</b><img src=x>")
        self.until(lambda: len(page.evaluate(SHOWN)["numbers"]) == 121, "one more line")
        got = page.evaluate(SHOWN)
        self.check(got["texts"][-1] == "<b>bold</b><img src=x>" and got["markup"] == 0 and got["numbers"][-1] == 121, "a line that looks like markup is text")
        self.check(got["bottom"], "who reads the end sees the new line")

        # A change of the page while somebody reads.
        page.evaluate("(s) => { const pre = document.querySelector(s); window.__pre = pre; pre.tabIndex >= 0 && pre.focus(); pre.scrollTop = 300; }", LINES)
        page.wait_for_timeout(100)
        before = page.evaluate(SHOWN)
        self.check(before["focused"], "the log takes the focus, so the keyboard can scroll it")
        self.say(topic, "one more")
        self.until(lambda: len(page.evaluate(SHOWN)["numbers"]) == 122, "a line while somebody reads above")
        self.check(abs(page.evaluate(SHOWN)["top"] - before["top"]) <= 1, "who scrolled up stays there")
        options = page.locator("#logs select[name=log] option").count()
        kept = lambda s: s and s["same"] and len(s["numbers"]) == 122 and s["focused"] and abs(s["top"] - before["top"]) <= 1
        with page.expect_response(lambda r: "tab=logs" in r.url):
            self.changed()
        page.wait_for_timeout(300)
        after = page.evaluate(SHOWN)
        self.check(kept(after) and after["word"] == "Live", f"a change of the page leaves the log, its place and the focus alone ({after and after['word']})")
        # A second Pod, whose name comes first, is no reason to call the first one gone.
        try:
            self.ctl("render", mode="scaled")
            self.changed()
            self.until(lambda: page.locator("#logs select[name=log] option").count() > options, "the second Pod in the field")
            page.wait_for_timeout(300)
            after = page.evaluate(SHOWN)
            self.check(kept(after) and after["word"] == "Live", f"one more Pod is offered, and the log of the first stays and says {after and after['word']!r}")
        finally:
            self.ctl("render", mode="ok")
        self.changed()
        self.until(lambda: page.locator("#logs select[name=log] option").count() == options, "the field without the second Pod")
        # Who has the field open keeps its choices, because new ones would close it. They come once it is left.
        try:
            page.locator("#logs select[name=log]").focus()
            self.ctl("render", mode="scaled")
            with page.expect_response(lambda r: "tab=logs" in r.url):
                self.changed()
            page.wait_for_timeout(300)
            self.check(page.locator("#logs select[name=log] option").count() == options, "a field in use keeps its choices")
            page.evaluate("(s) => document.querySelector(s).focus()", LINES)
            self.changed()
            self.until(lambda: page.locator("#logs select[name=log] option").count() > options, "the second Pod in the field that was left")
        finally:
            self.ctl("render", mode="ok")
        self.changed()
        self.until(lambda: page.locator("#logs select[name=log] option").count() == options, "the field without the second Pod again")
        # While the Pods cannot be read, nobody knows whether this one is gone.
        try:
            self.ctl("render", mode="unread")
            self.changed()
            self.until(lambda: page.locator('#logs [data-locked="pods"]').count() == 1, "the words that no Pod could be read")
            after = page.evaluate(SHOWN)
            self.check(kept(after) and after["word"] == "Live", f"while the Pods cannot be read, the log stays and says {after and after['word']!r}")
        finally:
            self.ctl("render", mode="ok")
        self.changed()
        self.until(lambda: page.locator('#logs [data-locked="pods"]').count() == 0, "the Pods to be there again")
        picked = page.evaluate(PICKED)
        # The sample of the broken rollout has other Pods only.
        try:
            self.ctl("render", mode="broken")
            self.changed()
            self.until(lambda: page.locator("#logs select[name=log] option").count() > options, "the new Pod in the field")
            page.wait_for_timeout(300)
            after = page.evaluate(SHOWN)
            self.check(kept(after) and after["word"] == "The Pod is gone", f"a rollout offers the new Pod, and the log of the old one stays and says {after and after['word']!r}")
            self.check(page.evaluate(PICKED) == picked, f"the field still names the Pod whose log it is ({page.evaluate(PICKED)})")
        finally:
            self.ctl("render", mode="ok")
        # A Pod that comes back under its name has a log again.
        with page.expect_request(lambda r: r.method == "POST" and topic in (json.loads(r.post_data or "{}").get("add") or [])):
            self.changed()
        self.until(lambda: page.evaluate(SHOWN)["word"] != "The Pod is gone", "the log of the Pod that is back")
        self.check(True, f"the log of a Pod that is back is asked for again ({page.evaluate(SHOWN)['word']!r})")
        self.say(topic, "after the change")
        self.until(lambda: page.evaluate(SHOWN)["texts"][-1] == "after the change", "a line after the change")
        self.ctl("send", frame="event: log\ndata: " + json.dumps({"topic": topic, "item": {"type": "marker", "marker": "dropped", "dropped": 37}}))
        self.until(lambda: "37" in page.locator(LINES).text_content(), "the words for the lines that were left out")
        got = page.evaluate(SHOWN)
        self.check(len(got["texts"]) == 123 and got["texts"][-1] == "after the change", "lines that were left out are named, and that is no line of the log")
        # Why a read ended decides the word: a log whose connection broke has not ended.
        for reason, word in (("container_stopped", "Ended"), ("upstream_closed", "Not live"), ("completed", "Ended"), ("unavailable", "Not live"),
                             ("pod_not_found", "The Pod is gone"), ("container_waiting", "No log"), ("container_not_found", "The Pod is gone"), ("no_previous", "No log")):
            self.ctl("send", frame="event: logend\ndata: " + json.dumps({"topic": topic, "item": {"type": "end", "reason": reason}}))
            self.until(lambda: page.evaluate(SHOWN)["word"] == word, f"the word {word!r} for the end {reason}")  # noqa: B023 - asked at once
            self.check(page.evaluate(SHOWN)["circle"] != "", f"a read that ended with {reason} reads {word!r}")

    def buttons(self):
        topic, held = self.log_at(PATH + "?tab=logs")
        page = self.page
        previous = page.locator(LOG).get_attribute("data-log-previous")
        before, wrap = page.locator(LOG + " button[data-log-before]"), page.locator(LOG + " button[data-log-wrap]")
        self.check(before.get_attribute("aria-pressed") == "false" and wrap.get_attribute("aria-pressed") == "false", "neither is pressed at first")
        self.snapshot(topic, ["now"])
        self.until(lambda: page.evaluate(SHOWN)["texts"] == ["now"], "the line of now")
        before.focus()
        page.keyboard.press("Enter")
        self.until(lambda: previous in held() and topic not in held(), "the page to ask for the log before the restart")
        self.check(before.get_attribute("aria-pressed") == "true" and "now" not in page.evaluate(SHOWN)["texts"], "the log from before the restart takes the place of the other")
        self.snapshot(previous, ["then"])
        self.until(lambda: page.evaluate(SHOWN)["texts"] == ["then"], "the line of then")
        self.check(page.evaluate("document.activeElement.hasAttribute('data-log-before')"), "the focus stays on the button")
        page.keyboard.press("Enter")
        self.until(lambda: topic in held() and previous not in held(), "the page to ask for the log of now")
        self.check(before.get_attribute("aria-pressed") == "false", "pressed again it leads back")
        self.snapshot(topic, ["word " * 400])
        self.until(lambda: page.evaluate(SHOWN)["over"] > 200, "a line wider than the window")
        wrap.focus()
        page.keyboard.press("Space")
        page.wait_for_timeout(150)
        self.check(page.evaluate(SHOWN)["over"] <= 1 and wrap.get_attribute("aria-pressed") == "true", "the wrap breaks a long line")
        wrap.click()
        page.wait_for_timeout(150)
        self.check(page.evaluate(SHOWN)["over"] > 200 and wrap.get_attribute("aria-pressed") == "false", "and lets it run again")

    def container(self):
        topic, held = self.log_at(PATH + "?tab=logs")
        page = self.page
        self.snapshot(topic, ["of the first"])
        self.until(lambda: page.evaluate(SHOWN)["texts"] == ["of the first"], "the line of the first")
        self.stay()
        page.select_option("#logs select[name=log]", index=1)
        self.until(lambda: self.query().get("log") and page.locator(LOG).get_attribute("data-log-topic") != topic, "the other log")
        other = page.locator(LOG).get_attribute("data-log-topic")
        self.until(lambda: other in held() and topic not in held(), "the page to ask for it and to let the first go")
        self.check(self.same() and page.evaluate(SHOWN)["texts"] == [], f"another container is another log, without a reload ({other})")
        self.snapshot(other, ["of the other"])
        self.until(lambda: page.evaluate(SHOWN)["texts"] == ["of the other"], "the line of the other")
        self.say(topic, "late, of the first")
        page.wait_for_timeout(200)
        self.check(page.evaluate(SHOWN)["texts"] == ["of the other"], "a late line of the first does not come into it")
        page.locator("main nav.tabs a", has_text="Events").first.focus()
        page.keyboard.press("Enter")
        self.until(lambda: page.locator("#events").count() == 1 and other not in held(), "the page to let the log go on another tab")
        self.check(self.same(), "on another tab no log is followed")
        self.until(lambda: page.evaluate("document.activeElement.getAttribute('aria-current')") == "page", "the focus on the tab that was pressed")
        self.check(page.evaluate("document.activeElement.textContent").startswith("Events"), "after a press on a tab the focus is on it, so the keyboard goes on from there")

    def events(self):
        page = self.open(PATH + "?tab=events")
        rows = page.locator("#events tbody tr")
        self.need("#events tbody tr[data-type]", "table of events")
        self.live()
        total = rows.count()
        self.stay()
        page.locator('#events tbody a[href*="resource="]', has_text="podinfo-podinfo").first.click()
        self.until(lambda: "resource" in self.query() and 0 < rows.count() < total, "the events of one object")
        picked = page.locator("#events select[name=resource]").input_value()
        names = {parse_qs(urlsplit(h).query).get("resource", [""])[0] for h in page.eval_on_selector_all("#events tbody a[href*='resource=']", "(all) => all.map((a) => a.getAttribute('href'))")}
        self.check(self.same() and picked == self.query()["resource"][0] and names <= {picked}, f"from an event to all {rows.count()} events of its object ({picked}), without a reload")
        page.go_back()
        self.until(lambda: rows.count() == total and "resource" not in self.query(), "all events after Back")
        self.stay()  # the browser keeps no data of the cluster, so Back loads the page whole
        page.select_option("#events select[name=type]", "Warning")
        self.until(lambda: self.query().get("type") == ["Warning"] and 0 < rows.count() < total, "the warnings")
        self.check(self.same() and page.locator("#events tbody tr[data-type=Normal]").count() == 0, f"a type applies at once ({rows.count()} warnings)")
        count = "() => document.getElementById('count-events').textContent.trim()"
        self.check(page.evaluate(count) == str(total), f"the number on the tab counts all {total}")
        page.locator("#events select[name=type]").focus()
        try:
            self.ctl("render", mode="broken")
            self.changed("activity:instance:default/podinfo")
            self.until(lambda: page.evaluate(count) != str(total), "the number on the tab to change")
            self.check(self.same() and page.evaluate("document.activeElement.name") == "type" and self.query().get("type") == ["Warning"], f"new events come in ({page.evaluate(count)}), and the filter and the focus stay")
        finally:
            self.render("ok")

    def pod_event(self):
        """A Pod of the app gets an event: only the topic of the events of all its objects tells of it."""
        self.render("ok")
        page = self.open(PATH + "?tab=events")
        rows = page.locator("#events tbody tr[data-type]")
        self.need("#events tbody tr[data-type]", "table of events")
        self.live()
        self.stay()
        total = rows.count()
        count = "() => document.getElementById('count-events').textContent.trim()"
        self.check(page.locator("#events tbody tr", has_text="NewReason").count() == 0, "before, the event is not there")
        try:
            self.ctl("render", mode="happened")
            self.changed("activity:instance:default/podinfo")
            self.until(lambda: page.locator("#events tbody tr", has_text="NewReason").count() == 1, "the event of the Pod")
            self.until(lambda: page.evaluate(count) == str(total + 1), "the number on the tab to follow")
            self.check(self.same() and rows.count() == total + 1, f"it stands in the table without a reload ({rows.count()} lines, {page.evaluate(count)} on the tab)")
        finally:
            self.render("ok")

    def provider(self):
        page = self.open("/providers")
        self.need("#list tr[data-key]", "list of providers")
        self.stay()
        page.locator('#nav a[href="/providers"]').wait_for()
        page.locator(f'#list a[href^="{PROVIDER}"]').first.click()
        self.until(lambda: urlsplit(page.url).path == PROVIDER and page.locator("#provider article.claim").count() == 1, "the tab Provider")
        page.locator(f'#users a[href^="{CONSUMER}"]').first.click()
        self.until(lambda: urlsplit(page.url).path == CONSUMER and page.locator("#about").count() == 1, "the app that uses it")
        back = page.locator(f'main a[href^="{PROVIDER}"], main a[href^="/catalog?"]')
        self.check(self.same() and back.count() > 0, "from Providers to the provider and to an app that uses it, without a reload, and there is a way on from there")
        page.go_back()
        self.until(lambda: page.locator("#provider article.claim").count() == 1, "the tab Provider after Back")
        page.go_back()
        self.until(lambda: urlsplit(page.url).path == "/providers" and page.locator("#list tr[data-key]").count() > 0, "Providers after Back")
        self.check(True, "and back")

    def catalog(self):
        page = self.open("/catalogs")
        self.need("#list tr[data-key]", "list of catalogs")
        self.stay()
        page.locator('#list tr[data-key="catalog/opmodel.dev/catalogs/opm@v4"] a').first.click()
        self.until(lambda: page.locator("#contents li[data-member]").count() > 30, "what the catalog holds")
        self.check(page.locator('#nav a[aria-current="page"]').inner_text().strip() == "Catalogs", "the side still marks Catalogs")
        links = page.eval_on_selector_all("a[data-docs]", "(all) => all.map((a) => [a.href, a.target, a.rel])")
        bad = [a for a in links if not a[0].startswith(DOCS) or a[1] != "_blank" or set(a[2].split()) != {"noopener", "noreferrer"}]
        self.check(len(links) > 30 and not bad, f"each of the {len(links)} links to the documentation opens a page of its own that learns nothing of this one; not so: {bad[:3] or 'none'}")
        boosted = page.evaluate("""() => { const a = document.querySelector("#contents a[data-docs]"); let asked = 0;
            document.addEventListener("htmx:configRequest", () => { asked++; }, { once: true });
            a.addEventListener("click", (e) => e.preventDefault(), { once: true });
            a.click(); return asked; }""")
        self.check(boosted == 0, "a press on one does not ask for it from inside the page")
        page.locator('#contents a[href*="tab=users"]').first.click()
        self.until(lambda: page.locator("#users tr[data-key]").count() > 0, "the apps that use a part of it")
        self.check(self.same() and len(self.query().get("contract", [])) == 1, f"the number at a contract leads to its apps ({page.url})")
        page.locator("main nav.tabs a", has_text="Contents").first.click()
        self.until(lambda: page.locator("#contents li[data-member]").count() > 30, "the contents again")
        page.locator("#catalog-head a.back").click()
        self.until(lambda: urlsplit(page.url).path == "/catalogs" and page.locator("#list").count() == 1, "Catalogs")
        self.check(self.same(), "and the head leads back to Catalogs")

    def plain(self):
        page = self.open(PATH, java_script_enabled=False)
        page.locator("main nav.tabs a", has_text="Events").first.click()
        page.wait_for_url("**tab=events**")
        line = page.evaluate("""() => { const a = document.querySelector("main nav.tabs a[aria-current=page]"), s = getComputedStyle(a), t = getComputedStyle(a, "::after");
            return a.textContent.trim().startsWith("Events") && (parseFloat(s.borderBottomWidth) > 0 || s.boxShadow !== "none" || t.content !== "none"); }""")
        self.check(line, "the tab Events opens, with the line below it")
        self.need("#events select[name=type]", "field Type")
        page.select_option("#events select[name=type]", "Warning")
        page.locator("#events form button[type=submit]").click()
        page.wait_for_url("**type=Warning**")
        self.check(page.locator("#events tbody tr").count() > 0 and page.locator("#events tbody tr[data-type=Normal]").count() == 0, "a button applies the fields")
        page = self.open(OPM, java_script_enabled=False)
        self.need("main form input[name=q]", "search in the contents")
        page.fill("main form input[name=q]", "backup")
        page.locator("main form button[type=submit]").click()
        page.wait_for_url("**q=backup**")
        self.check(self.query().get("path") == ["opmodel.dev/catalogs/opm@v4"] and 0 < page.locator("#contents li[data-member]").count() < 15, "the contents are searched too")

    def old(self):
        page = self.open(f"{PATH}?tab=resources&focus={quote(DEPLOYMENT, safe='')}")
        self.check(page.locator("#tree").count() == 1 and "tab" not in self.query() and self.query().get("focus") == [DEPLOYMENT], f"the old address of Resources leads to {page.url}")
        page = self.open(f"{PATH}?tab=yaml&object=apps/Deployment/default/podinfo-podinfo")
        self.check(page.locator("aside#details .code").count() == 1 and "kind: Deployment" in page.inner_text("aside#details"), f"the old address of a YAML leads to {page.url}")

    def all(self):
        for name, part in (("contrast", self.contrast), ("log", self.log), ("buttons", self.buttons), ("container", self.container), ("events", self.events), ("pod_event", self.pod_event),
                           ("provider", self.provider), ("catalog", self.catalog), ("plain", self.plain), ("old", self.old)):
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
