"""filters.py: filter forms apply as the user types and announce their count, in a real browser.

Usage: python3 filters.py <browser> <site URL> <context>

The site is the portal's UI over the F1 capture. Checks, each printing one line, exiting 1 on the
first failure:

1. Typing `backup` in Installed's search applies after the pause and keeps focus and caret in the
   field: the address becomes /installed?q=backup, the history entry is replaced (its length does
   not grow), the list holds the two backup instances, and the focused element is the search field
   with its caret at the end.
2. Back after typing returns to the page before the filters were touched (Home).
3. Enter submits once: typing and pressing Enter at once makes one request.
4. Characters typed while a request is in flight are kept and applied: with the first request held
   (`ba`) and `ck` typed meanwhile, the page ends on /installed?q=back with `back` in the field,
   the caret after it, and focus kept.
5. A select applies at once, and the remembered Installed filter is still stored after a typed
   search (the replaced entry is remembered as a pushed one is).
6. The Apply button is not visible until it takes keyboard focus (Tab reaches it, and it shows),
   and the same page opened with scripts off shows it (the opm-js class is what hides it).
7. A text field that is not a search applies when the user leaves it: the form of Installed, with such
   a field added by the test. Tab out of the field lands on the Apply button, and after the swap focus
   is on the new Apply button, not on the page.
8. The announced count: the page's one status region holds the new count ("2 of 7") after typing,
   after a select change and after "Clear"; a followed refresh leaves it as it was; a change of the
   stream's state rewrites the stream's text only; a move to Home empties it; the
   region is not atomic and is the only element with role status.

10. The events on Home: the link of the Platform in the table filters it to that resource and sets the
   select Resource, and the select's change to a claim filters the table and announces the count that the
   page shows, "1 of 2".

11. The contents of a catalog: typing in the search applies with no reload and keeps the focus, the
   select Kind applies at once and keeps the search, and each announces once the count that the page shows.

12. The link of an app on Installed paints its focus ring (WCAG 2.2 2.4.7): Tab to it, and it or
   its row has a solid outline of at least 2 px in a colour that is not transparent.

13. The announced count is the one of the form that made the request: on Home a pick of the events whose
   response has no count for them announces nothing, and no other number of the page.

The browser script also counts what the test needs: htmx requests, and the requests it holds. With
OPM_PORTAL_BROWSER_SHOTS set, a failure saves a screenshot there.
"""

import os
import re
import sys

from playwright.sync_api import sync_playwright

PATH = "/installed"

# Counts htmx requests and, on demand, holds each request's send until released, so the test can type
# while a request is in flight. An aborted held request is dropped when released.
INIT = """
(() => {
  window.__reqs = 0; window.__hold = false; window.__held = [];
  document.addEventListener("htmx:beforeRequest", () => { window.__reqs++; });
  const send = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.send = function (body) {
    if (window.__hold) { window.__held.push([this, body]); return; }
    return send.call(this, body);
  };
  window.__release = () => {
    window.__hold = false;
    for (const [x, b] of window.__held.splice(0)) { try { send.call(x, b); } catch (e) { /* aborted */ } }
  };
})();
"""

STATE = """() => {
    const a = document.activeElement;
    return {
        active: a && (a.name || a.id), value: a && a.value, caret: a && a.selectionStart,
        path: location.pathname + location.search, hist: history.length, reqs: window.__reqs,
        note: document.querySelector("#live .live-note").textContent,
        text: document.querySelector("#live .live-text").textContent,
        shown: (document.getElementById("shown") || {textContent: ""}).textContent.trim(),
        rows: document.querySelectorAll("#list tbody tr").length,
    };
}"""
# Whether the Apply button of Installed can be seen: it, and not what lies over or around it, is what a
# pointer at its middle would hit.
APPLY = """() => {
    const b = document.querySelector("form[data-filters=installed] button[type=submit]"), r = b.getBoundingClientRect();
    const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
    return {seen: r.width > 1 && r.height > 1 && !!at && b.contains(at), js: document.documentElement.classList.contains("opm-js")};
}"""


def strip_count(route):
    """Answers a pick of the events on Home without the count of its form, as for a list that could not be
    read."""
    resp = route.fetch()
    body = re.sub(r'<(\w+) class="shown" id="events-shown"[^>]*>.*?</\1>', "", resp.text(), count=1, flags=re.S)
    route.fulfill(response=resp, body=body)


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


def run(p, engine, base, context):
    browser = getattr(p, engine).launch()
    ok = True

    def check(page, cond, line):
        nonlocal ok
        print(f"{engine}: {'' if cond else 'FAIL '}{line}")
        if not cond:
            ok = False
            shoot(page)
        return cond

    def fresh():
        ctx = browser.new_context(viewport={"width": 1280, "height": 800})
        ctx.add_init_script(INIT)
        return ctx.new_page()

    def wait_path(page, want, timeout=8000):
        page.wait_for_function("([w]) => location.pathname + location.search === w", arg=[want], timeout=timeout)

    def wait_settled(page, timeout=8000):
        # htmx processes swapped-in markup when the swap settles (20 ms after the swap): a form changed
        # before that submits natively, a race only a script can win.
        page.wait_for_function("() => !document.querySelector('.htmx-settling, .htmx-swapping, .htmx-request')", timeout=timeout)

    def wait_count(page, want, timeout=8000):
        """Waits until the status region says this count, whatever words stand around it."""
        page.wait_for_function("([w]) => document.querySelector('#live .live-note').textContent.includes(w)", arg=[want], timeout=timeout)

    def wait_note(page, want, timeout=8000):
        page.wait_for_function("([w]) => document.querySelector('#live .live-note').textContent === w", arg=[want], timeout=timeout)

    try:
        # 1, 2, 5 (remembered), 6 (Apply), 8 (announced count): from Home to Installed.
        page = fresh()
        page.goto(base + "/", wait_until="load")
        page.click('nav a[href="/installed"]')
        wait_path(page, PATH)
        before = page.evaluate(STATE)
        if not check(page, page.evaluate(APPLY)["js"], "script adds opm-js to the root"):
            return False
        if not check(page, not page.evaluate(APPLY)["seen"], "the Apply button is hidden until focused"):
            return False
        # 6: the same page with scripts off shows the Apply button (nothing else may hide it).
        ctx = browser.new_context(viewport={"width": 1280, "height": 800}, java_script_enabled=False)
        bare = ctx.new_page()
        bare.goto(base + PATH, wait_until="load")
        box = bare.locator("form[data-filters=installed] button[type=submit]").first.bounding_box()
        scripted = bare.locator("html.opm-js").count()
        if not check(bare, scripted == 0 and box is not None and box["width"] > 1 and box["height"] > 1,
                     f"with scripts off the Apply button shows (opm-js {scripted}, {box and round(box['width'])} x {box and round(box['height'])})"):
            return False
        ctx.close()
        page.click("[name=q]")
        page.keyboard.type("backup", delay=30)
        wait_path(page, "/installed?q=backup")
        page.wait_for_function("() => document.querySelectorAll('#list tbody tr').length === 2", timeout=8000)
        got = page.evaluate(STATE)
        if not check(page, got["active"] == "q" and got["value"] == "backup" and got["caret"] == 6,
                     f"typing applies after the pause and keeps focus and caret (focus {got['active']!r}, value {got['value']!r}, caret {got['caret']})"):
            return False
        if not check(page, got["hist"] == before["hist"] and got["rows"] == 2,
                     f"the history entry is replaced (length {before['hist']} -> {got['hist']}) and 2 rows are listed"):
            return False
        stored = page.evaluate("(k) => window.localStorage.getItem(k)", f"opm-portal.filters.installed:{context}")
        if not check(page, stored == "q=backup", f"the remembered Installed filter is stored after the typed search ({stored!r})"):
            return False
        wait_count(page, "2 of 7")
        note = page.evaluate(STATE)["note"]
        if not check(page, note.count("2 of 7") == 1, f"the count is announced once through the status region: {note!r}"):
            return False

        # 8: the region is not atomic and the only status element.
        live = page.evaluate("""() => ({
            atomic: document.getElementById("live").getAttribute("aria-atomic"),
            status: document.querySelectorAll('[role="status"]').length })""")
        if not check(page, live["atomic"] == "false" and live["status"] == 1,
                     f"#live is not atomic (aria-atomic {live['atomic']!r}) and is the only role=status ({live['status']})"):
            return False

        # 6: Tab reaches the Apply button and shows it.
        page.click("[name=q]")
        shown = None
        for _ in range(12):
            page.keyboard.press("Tab")
            if page.evaluate("() => document.activeElement && document.activeElement.matches('form[data-filters=installed] button[type=submit]')"):
                shown = page.evaluate(APPLY)["seen"]
                break
        if not check(page, shown, f"Tab reaches the Apply button and it shows ({shown})"):
            return False

        # 5, 8: a select applies at once and updates the count.
        page.select_option("[name=kind]", "package")
        wait_path(page, "/installed?q=backup&kind=package")
        wait_count(page, "0 of 7")
        check(page, True, "a select applies at once and the count follows: '0 of 7'")
        wait_settled(page)
        page.select_option("[name=kind]", "")
        wait_path(page, "/installed?q=backup")
        wait_count(page, "2 of 7")
        check(page, True, "a select that is emptied applies at once too: '2 of 7'")

        # 8: clearing the filters announces the count of all.
        wait_settled(page)
        page.click('main a[data-clear-filters="installed"]')
        wait_path(page, PATH)
        wait_count(page, "7 in 5 namespaces")
        check(page, True, "clearing the filters announces the count of all: '7 in 5 namespaces'")
        wait_settled(page)

        # 8: a followed refresh leaves the note; a change of the stream's state rewrites the stream's text only.
        page.click("[name=q]")
        page.keyboard.type("backup", delay=30)
        wait_count(page, "2 of 7")
        said = page.evaluate(STATE)["note"]
        page.evaluate("() => { window.__shown = document.getElementById('shown'); }")
        page.evaluate("""() => document.getElementById("stream-events").dispatchEvent(
            new CustomEvent("sse:upsert", { detail: { data: JSON.stringify({ topic: "instances" }) } }))""")
        page.wait_for_function("() => document.getElementById('shown') !== window.__shown", timeout=10000)
        after = page.evaluate(STATE)
        if not check(page, after["note"] == said, f"a followed refresh leaves the note as it was ({after['note']!r})"):
            return False
        page.evaluate("() => document.body.dispatchEvent(new CustomEvent('htmx:sseError'))")
        after = page.evaluate(STATE)
        if not check(page, after["text"] == "Reconnecting" and after["note"] == said,
                     f"a change of the stream's state rewrites its text only (text {after['text']!r}, note {after['note']!r})"):
            return False

        # 8: a move to another page empties the note.
        page.click("#nav-home")
        wait_path(page, "/")
        wait_note(page, "")
        check(page, True, "a move to Home leaves the note empty")
        page.context.close()

        # 2: Back after typing.
        page = fresh()
        page.goto(base + "/", wait_until="load")
        page.click('nav a[href="/installed"]')
        wait_path(page, PATH)
        page.click("[name=q]")
        page.keyboard.type("backup", delay=30)
        wait_path(page, "/installed?q=backup")
        page.go_back()
        wait_path(page, "/")
        page.wait_for_function("() => document.title.startsWith('Home')", timeout=8000)
        check(page, page.title().startswith("Home"), "Back after typing returns to the page before the filters were touched")
        page.context.close()

        # 3: Enter submits once.
        page = fresh()
        page.goto(base + PATH, wait_until="load")
        page.click("[name=q]")
        page.keyboard.type("backup", delay=20)
        page.keyboard.press("Enter")
        wait_path(page, "/installed?q=backup")
        page.wait_for_timeout(800)
        got = page.evaluate(STATE)
        check(page, got["reqs"] == 1, f"Enter submits once ({got['reqs']} request)")
        page.context.close()

        # 4: characters typed while a request is in flight are kept and applied.
        page = fresh()
        page.goto(base + PATH, wait_until="load")
        page.evaluate("() => { window.__hold = true; }")
        page.click("[name=q]")
        page.keyboard.type("ba", delay=30)
        page.wait_for_function("() => window.__held.length >= 1", timeout=8000)
        page.keyboard.type("ck", delay=0)
        page.evaluate("() => window.__release()")
        wait_path(page, "/installed?q=back")
        page.wait_for_timeout(500)
        got = page.evaluate(STATE)
        check(page, got["value"] == "back" and got["caret"] == 4 and got["active"] == "q" and got["path"] == "/installed?q=back",
              f"characters typed in flight are kept and applied (value {got['value']!r}, caret {got['caret']}, focus {got['active']!r}, {got['path']})")
        page.context.close()

        # 4, when the pause of the newer characters ends just as the answer to the older ones is swapped in: a
        # busy browser is made by a handler that holds the page for longer than the pause. The new form is not
        # htmx's yet then, so a submit would load the page anew with the older text.
        page = fresh()
        page.goto(base + PATH, wait_until="load")
        page.evaluate("""() => {
          window.__same = true; window.__hold = true; window.__busy = 0;
          document.addEventListener("htmx:afterSwap", (evt) => {
            if (evt.target.id !== "main" || window.__busy++) { return; }
            const end = performance.now() + 500;
            while (performance.now() < end) { /* busy */ }
          }, true);
        }""")
        page.click("[name=q]")
        page.keyboard.type("ba", delay=30)
        page.wait_for_function("() => window.__held.length >= 1", timeout=8000)
        page.keyboard.type("ck", delay=0)
        page.evaluate("() => window.__release()")
        page.wait_for_timeout(3000)
        got = page.evaluate(STATE)
        same = page.evaluate("() => window.__same === true")
        check(page, same and got["value"] == "back" and got["path"] == "/installed?q=back",
              f"a pause that ends during the swap loses nothing (value {got['value']!r}, {got['path']}, same page {same})")
        page.context.close()

        # 7: a text field that is not a search applies when the user leaves it.
        page = fresh()
        page.goto(base + PATH, wait_until="load")
        # No form of the portal has a text field that is no search, so the test adds one. The handlers are the page's own:
        # they act on any text input of a form[data-filters], and the Apply button and its id are the page's.
        page.evaluate("""() => {
          const form = document.querySelector("form[data-filters=installed]");
          const wrap = document.createElement("div");
          wrap.innerHTML = '<label for="f-reason">Reason</label><input id="f-reason" name="reason" value="" autocomplete="off">';
          form.insertBefore(wrap, form.querySelector("button[type=submit]"));
        }""")
        field = page.query_selector("#f-reason")
        field.click()
        page.keyboard.type("BackOff", delay=20)
        page.keyboard.press("Tab")
        on_apply = page.evaluate("() => document.activeElement && document.activeElement.id")
        if not check(page, on_apply == "apply-installed", f"Tab out of the field lands on the Apply button ({on_apply!r})"):
            return False
        page.wait_for_function("() => location.search.includes('reason=BackOff')", timeout=8000)
        wait_settled(page)
        after = page.evaluate("() => document.activeElement && document.activeElement.id")
        if not check(page, after == "apply-installed",
                     f"a text field applies when the user leaves it, and focus is on the new Apply button after the swap ({after!r})"):
            return False
        page.context.close()

        # 10: the events on Home: a resource link filters the table and sets eresource, and the select's change
        # updates the announced count.
        page = fresh()
        page.goto(base + "/", wait_until="load")
        LINES = "document.querySelectorAll('#platform-events tbody tr').length"
        PICKED = "(document.querySelector('#platform-events [name=eresource]') || {}).value"
        total = page.evaluate(LINES)
        if not check(page, total == 2, f"Home holds the events of the Platform and of the claims ({total})"):
            return False
        page.click("#platform-events > summary")
        page.locator('#platform-events tbody a[href*="eresource=platform"]').first.click()
        wait_path(page, "/?eresource=platform")
        wait_settled(page)
        left, picked = page.evaluate(LINES), page.evaluate(PICKED)
        if not check(page, left == 1 and picked == "platform", f"a resource link filters the events (to {left} of {total}) and sets the select to {picked!r}"):
            return False
        page.select_option("#platform-events [name=eresource]", "registration:default.refused-claim-fixture")
        wait_path(page, "/?eresource=registration%3Adefault.refused-claim-fixture")
        wait_count(page, "1 of 2")
        rows = page.evaluate("[...document.querySelectorAll('#platform-events tbody tr')].map(e => e.textContent)")
        shown, note = page.inner_text("#events-shown").strip(), page.evaluate(STATE)["note"]
        if not check(page, len(rows) == 1 and "default.refused-claim-fixture" in rows[0] and note == shown,
                     f"the change of the select filters the events ({len(rows)}) and announces {note!r}, as the page shows it"):
            return False
        page.context.close()

        # 11: the contents of a catalog are filtered as somebody types, and the count is announced once.
        CAT = "/catalog?path=opmodel.dev%2Fcatalogs%2Fopm%40v4"
        page = fresh()
        page.goto(base + CAT, wait_until="load")
        page.evaluate("window.__m = 1")
        members = "() => document.querySelectorAll('#contents li[data-member]').length"
        said = """() => { const note = document.querySelector('#live .live-note').textContent.trim();
            const shown = [...document.querySelectorAll('main *')].some((e) => e.textContent.trim() === note && e.getClientRects().length > 0);
            return note && shown ? note : ''; }"""
        total = page.evaluate(members)
        if not check(page, total > 10, f"the page of OPM's catalog lists what it holds ({total})"):
            return False
        page.click("main form [name=q]")
        page.keyboard.type("backup", delay=20)
        page.wait_for_function("() => new URLSearchParams(location.search).get('q') === 'backup'", timeout=8000)
        wait_settled(page)
        found, note = page.evaluate(members), page.evaluate(said)
        if not check(page, 0 < found < total and re.search(rf"\b{found}\b", note) is not None and page.evaluate("document.activeElement.name") == "q",
                     f"typing filters the contents to {found} of {total}, announces {note!r} as the page shows it, and keeps the focus"):
            return False
        page.select_option("main form [name=kind]", "trait")
        page.wait_for_function("() => new URLSearchParams(location.search).get('kind') === 'trait'", timeout=8000)
        wait_settled(page)
        fewer, note = page.evaluate(members), page.evaluate(said)
        if not check(page, 0 < fewer <= found and "q=backup" in page.url and re.search(rf"\b{fewer}\b", note) is not None and page.evaluate("window.__m") == 1,
                     f"Kind applies at once beside the search ({fewer}), announces {note!r}, and the page is not loaded again"):
            return False
        page.context.close()

        # 12: the focused Installed row paints its focus ring.
        page = fresh()
        page.goto(base + PATH, wait_until="load")
        page.click("[name=q]")
        if not check(page, tab_to(page, "#list tbody tr a"), "Tab reaches the link of an app on Installed"):
            return False
        ring = page.evaluate("""() => {
            const a = document.activeElement;
            return [a, a.closest("tr")].map((e) => { const c = getComputedStyle(e);
                return [c.outlineStyle, parseFloat(c.outlineWidth), c.outlineColor]; });
        }""")
        drawn = [r for r in ring if r[0] == "solid" and r[1] >= 2 and r[2] not in ("transparent", "rgba(0, 0, 0, 0)")]
        if not check(page, len(drawn) > 0, f"the focused app draws a ring (link {ring[0]}, row {ring[1]})"):
            return False
        page.context.close()

        # 13: a form whose response holds no count announces nothing, not another number of the page.
        page = fresh()
        page.route(re.compile(r"/\?eresource=platform"), strip_count)
        page.goto(base + "/", wait_until="load")
        wait_settled(page)
        page.click("#platform-events > summary")
        page.select_option("#platform-events [name=eresource]", "platform")
        wait_path(page, "/?eresource=platform")
        wait_settled(page)
        page.wait_for_timeout(300)
        note, counted = page.evaluate(STATE)["note"], page.locator("#events-shown").count()
        if not check(page, counted == 0 and note == "", f"a pick whose answer has no count announces nothing (note {note!r}, counts {counted})"):
            return False
        page.context.close()
    finally:
        browser.close()
    return ok


def tab_to(page, selector, limit=60):
    """Presses Tab until the element matching selector has focus; returns whether it got there."""
    for _ in range(limit):
        page.keyboard.press("Tab")
        if page.evaluate("(s) => document.activeElement && document.activeElement.matches(s)", selector):
            return True
    return False


def main() -> int:
    if len(sys.argv) != 4:
        print(__doc__)
        return 2
    engine, base, context = sys.argv[1], sys.argv[2].rstrip("/"), sys.argv[3]
    with sync_playwright() as p:
        return 0 if run(p, engine, base, context) else 1


if __name__ == "__main__":
    sys.exit(main())
