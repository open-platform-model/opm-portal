// OPM Portal page script. Served from the portal under a policy that
// allows no inline script and no eval. It keeps the tab's one stream on
// the topics the page needs, re-renders the regions a change touches, fills
// log panes as text, and zooms, moves and keeps the graph of an app.
// Untrusted text (log lines) is only ever assigned as textContent.
(function () {
  "use strict";

  var body = document.body;
  var listener = document.getElementById("stream-events");
  var streamBase = body.getAttribute("data-stream-base") || "";

  // ---- Address after a launch ----
  // The launch answers with the landing page itself, so it reads without
  // script. Firefox and WebKit treat a reload of that page as part of the
  // cross-site navigation an --open launch started and withhold the
  // SameSite=Strict session cookie, so the page moves once, from its own
  // origin, to its own address; the spent token leaves the history.
  var main = document.getElementById("main");
  if (location.pathname === "/launch" && main) {
    location.replace(main.getAttribute("data-canonical") || "/");
    return;
  }
  window.setTimeout(function () { body.classList.add("loaded"); }, 900);

  // ---- Theme ----
  // prefs.js applied the stored theme before first paint; the menu changes
  // it for this page and keeps it in the browser when storage allows.
  var prefs = window.opmPortalPrefs || null;

  var themeNames = { light: "Light", dark: "Dark", system: "System" };

  function markTheme() {
    var cur = document.documentElement.getAttribute("data-mode") || "system";
    document.querySelectorAll("[data-theme-choice]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-theme-choice") === cur ? "true" : "false");
    });
    document.querySelectorAll("[data-theme-summary]").forEach(function (s) {
      s.setAttribute("aria-label", "Theme: " + (themeNames[cur] || "System"));
    });
  }

  // A click outside closes an open menu; Escape closes it too (the one
  // Escape handler, under Graph view).
  document.addEventListener("click", function (evt) {
    document.querySelectorAll("details.theme[open], details.pop[open]").forEach(function (open) {
      if (!open.contains(evt.target)) {
        open.open = false;
      }
    });
  });
  markTheme();

  // closeMenu closes a menu and puts the focus back on what opened it.
  function closeMenu(menu) {
    if (!menu) {
      return;
    }
    var inside = menu.contains(document.activeElement);
    menu.open = false;
    var opener = menu.querySelector("summary");
    if (inside && opener) {
      opener.focus();
    }
  }

  document.addEventListener("click", function (evt) {
    var b = evt.target.closest && evt.target.closest("[data-theme-choice]");
    if (!b) {
      return;
    }
    var choice = b.getAttribute("data-theme-choice");
    if (prefs) {
      prefs.setTheme(choice);
    } else if (choice === "light" || choice === "dark") {
      document.documentElement.setAttribute("data-mode", choice);
    } else {
      document.documentElement.removeAttribute("data-mode");
    }
    markTheme();
    closeMenu(b.closest("details"));
  });

  // ---- Header ----
  // The header slims once a sentinel 48 px down the page leaves the
  // viewport; the transition is off under reduced motion (portal.css).
  var sentinel = document.getElementById("top-sentinel");
  var masthead = document.getElementById("masthead");
  if (sentinel && masthead && "IntersectionObserver" in window) {
    new IntersectionObserver(function (entries) {
      masthead.classList.toggle("compact", !entries[entries.length - 1].isIntersecting);
    }).observe(sentinel);
  }

  // The header's height is a custom property on the root, so the page keeps
  // clear of it (WCAG 2.2 2.4.11): portal.css reads it for scroll-padding-top
  // and for the sticky details panel's offset. The border box is read, not
  // the content box, which leaves out the padding. It is set through the
  // CSSOM (a style attribute would break the page policy), at load, when
  // the banner comes or goes, and whenever the header's size changes (the
  // slimmed header, a wrapped header on a phone, a larger text size).
  function syncMastheadHeight() {
    if (masthead) {
      document.documentElement.style.setProperty("--masthead-h", masthead.getBoundingClientRect().height + "px");
    }
  }
  syncMastheadHeight();
  if (masthead && "ResizeObserver" in window) {
    new ResizeObserver(syncMastheadHeight).observe(masthead);
  }
  // Firefox can take a reading of the header while the page loads and not
  // call the observer again when the header settles at another height, which
  // left --masthead-h 27.5 px short on a phone. Read it again when the page
  // and its fonts have loaded.
  window.addEventListener("load", syncMastheadHeight);
  if (document.fonts && document.fonts.ready) {
    document.fonts.ready.then(syncMastheadHeight);
  }

  // ---- Relative times ----
  // The server writes each time as "4m ago" and nothing updates it, so the
  // script counts: every 30 seconds, and once when the tab shows again, it
  // rewrites the text of each time[data-relative] from its datetime. The
  // table is relative() in internal/ui/view.go; internal/ui/testdata/
  // relative-time.json holds both copies to the same rows. Ages run against
  // the server's clock, read once from the page's meta (the browser clock
  // may be minutes off, and a clock offset does not change in a session).
  // Only the text node is written, and only when it differs, so a tick
  // that changes nothing touches nothing, and tabular numerals keep the
  // width still. A page without the meta, or an element without a
  // parseable datetime, is left as the server wrote it.
  var clockSkew = null;
  (function () {
    var meta = document.querySelector('meta[name="opm-portal-now"]');
    var served = meta ? Date.parse(meta.getAttribute("content") || "") : NaN;
    if (!isNaN(served)) {
      clockSkew = served - Date.now();
    }
  })();

  function relativeText(ageMs) {
    if (ageMs < 0) {
      return "just now";
    }
    var s = Math.floor(ageMs / 1000);
    if (s < 60) {
      return s + "s ago";
    }
    var m = Math.floor(s / 60);
    if (m < 60) {
      return m + "m ago";
    }
    var h = Math.floor(s / 3600);
    if (h < 48) {
      return h + "h ago";
    }
    return Math.floor(s / 86400) + "d ago";
  }

  function tickTimes() {
    if (clockSkew === null) {
      return;
    }
    var now = Date.now() + clockSkew;
    var els = document.querySelectorAll("time[data-relative]");
    for (var i = 0; i < els.length; i++) {
      var at = Date.parse(els[i].getAttribute("datetime") || "");
      var node = els[i].firstChild;
      if (isNaN(at) || !node || node.nodeType !== 3) {
        continue;
      }
      var text = relativeText(now - at);
      if (node.nodeValue !== text) {
        node.nodeValue = text;
      }
    }
  }
  window.setInterval(tickTimes, 30000);
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "visible") {
      tickTimes();
    }
  });

  // ---- Loading ----
  // htmx requests are the only ones counted (the stream's refresh, a topic
  // POST use fetch). The registry is a Set of the requests, not a counter: one
  // request may fire more than one end event (an error answer fires
  // responseError, then afterRequest), and a second delete of the same one does
  // nothing. A request that runs for a second sets body.is-loading (the bar at
  // the top), which ends when the last request has ended. Only classes are set,
  // never style.
  var openRequests = new Set();
  var loadingTimer = 0;

  function requestStarted(evt) {
    var xhr = evt.detail && evt.detail.xhr;
    if (!xhr) {
      return;
    }
    openRequests.add(xhr);
    if (!loadingTimer) {
      loadingTimer = window.setTimeout(function () { body.classList.add("is-loading"); }, 1000);
    }
  }

  function requestEnded(evt) {
    openRequests.delete(evt.detail && evt.detail.xhr);
    if (openRequests.size === 0) {
      window.clearTimeout(loadingTimer);
      loadingTimer = 0;
      body.classList.remove("is-loading");
    }
  }

  document.addEventListener("htmx:beforeRequest", requestStarted);
  ["htmx:afterRequest", "htmx:sendError", "htmx:responseError", "htmx:timeout"].forEach(function (name) {
    document.addEventListener(name, requestEnded);
  });

  // beside matches where the details stand beside the page (portal.css) and do
  // not cover it.
  var beside = window.matchMedia("(min-width:1200px)");

  // ---- Remembered filters ----
  // A boosted link to a remembered list view whose URL carries none of the
  // view's filters is requested, and pushed, with the filters the browser
  // remembers for it; htmx requests and pushes the path left in
  // htmx:configRequest (design.md, the boosted filter restore spike). Only
  // a boosted link is rewritten: a form submit, a chip or "Clear filters"
  // (data-filters-explicit), a region refresh, a panel fetch and the
  // topic change never are.
  document.addEventListener("htmx:configRequest", function (evt) {
    var d = evt.detail;
    if (d && d.headers) {
      // The server sends a page of the other frame to the browser whole.
      d.headers["OPM-Portal-Frame"] = document.body.getAttribute("data-frame") || "";
    }
    if (d && d.verb === "get" && d.elt && d.elt.matches && d.elt.matches("form[data-filters]")) {
      dropEmpty(d);
      return;
    }
    if (d && d.elt && d.elt.matches && d.elt.matches("a[data-in-graph]") && !beside.matches) {
      // The details would cover the box that the link shows.
      d.path = d.path.replace(/([?&])node=[^&]*&?/, "$1");
      return;
    }
    if (!prefs || !d || !d.boosted || d.verb !== "get" || !d.elt || d.elt.tagName !== "A" ||
        d.elt.hasAttribute("data-filters-explicit")) {
      return;
    }
    var u;
    try {
      u = new URL(d.path, location.href);
    } catch (e) {
      return;
    }
    if (u.origin !== location.origin) {
      return;
    }
    var next = prefs.restored(u.pathname, u.search);
    if (next !== null) {
      d.path = next + u.hash;
    }
  });

  // dropEmpty leaves the fields a filter form submits empty out of its
  // request, so the address shows only the filters that apply.
  function dropEmpty(d) {
    var empty = [];
    if (d.formData && d.formData.forEach) {
      d.formData.forEach(function (v, k) {
        if (v === "") {
          empty.push(k);
        }
      });
    }
    empty.forEach(function (k) {
      try {
        d.formData.delete(k);
        delete d.parameters[k];
      } catch (e) {
        // The request keeps the empty field; it filters nothing.
      }
    });
  }

  // After each render, a remembered view stores the filters it shows;
  // a document prefs.js is replacing stores nothing.
  function rememberFilters() {
    if (prefs && !prefs.restoring) {
      prefs.remember(location.pathname, location.search);
    }
  }
  rememberFilters();
  document.addEventListener("htmx:pushedIntoHistory", rememberFilters);
  // A filter form replaces its history entry, so Back leaves the filtered
  // view instead of walking back through every keystroke.
  document.addEventListener("htmx:replacedInHistory", rememberFilters);
  document.addEventListener("htmx:historyRestore", function () {
    rememberFilters();
    markTheme();
    setLiveNote("");
  });

  // "Clear filters" forgets the view first, so nothing restores them.
  document.addEventListener("click", function (evt) {
    var a = evt.target.closest && evt.target.closest("a[data-clear-filters]");
    if (a && prefs) {
      prefs.forget(a.getAttribute("data-clear-filters"));
    }
  }, true);

  // ---- Filter forms ----
  // A filter form's selects apply at once; without script its button does.
  document.addEventListener("change", function (evt) {
    var sel = evt.target;
    if (sel && sel.matches && sel.matches("form[data-filters] select") && sel.form && sel.form.requestSubmit) {
      sel.form.requestSubmit();
    }
  });

  // A search or text field of a form[data-filters] applies after a pause in
  // typing. The pending timer names its form by the form's data-filters
  // value and looks it up when it fires, so a swap that replaced the form
  // never leaves it submitting a detached one. A submit clears it, so Enter
  // submits once, and so does a request the form did not make (a link
  // followed while a key was pending).
  var FILTER_PAUSE = 300;
  var typingTimer = 0;
  var typingForm = "";

  function armFilter(form) {
    window.clearTimeout(typingTimer);
    typingForm = form.getAttribute("data-filters") || "";
    typingTimer = window.setTimeout(function () {
      typingTimer = 0;
      var live = typingForm ? document.querySelector('form[data-filters="' + CSS.escape(typingForm) + '"]') : null;
      if (live && live.requestSubmit) {
        live.requestSubmit();
      }
    }, FILTER_PAUSE);
  }

  function disarmFilter() {
    window.clearTimeout(typingTimer);
    typingTimer = 0;
  }

  function filterInput(el, selector) {
    return !!(el && el.matches && el.form && el.matches(selector) && el.form.matches("form[data-filters]"));
  }

  document.addEventListener("input", function (evt) {
    if (filterInput(evt.target, "input[type=search]")) {
      armFilter(evt.target.form);
    }
  });
  document.addEventListener("change", function (evt) {
    if (filterInput(evt.target, "input:not([type=search]):not([type=hidden]):not([type=checkbox]):not([type=radio])")) {
      armFilter(evt.target.form);
    }
  });
  document.addEventListener("submit", function (evt) {
    if (evt.target && evt.target.matches && evt.target.matches("form[data-filters]")) {
      disarmFilter();
    }
  }, true);

  // The field the user is typing in is recorded just before a page swap
  // replaces it. htmx puts focus and caret back on a field with an id, but
  // the swap renders the value the server received, so a key typed while
  // the request was in flight would be lost: after the page settles the live
  // value and caret are restored, and the pause starts again so the newer
  // text is applied next.
  var typed = null;
  document.addEventListener("htmx:beforeSwap", function (evt) {
    var t = evt.detail && evt.detail.target;
    var a = document.activeElement;
    typed = null;
    if (t && t.id === "main" && a && a.id && t.contains(a) && filterInput(a, "input:not([type=hidden])")) {
      try {
        typed = { id: a.id, value: a.value, start: a.selectionStart, end: a.selectionEnd };
      } catch (e) {
        typed = null;
      }
    }
  });

  // "More" of a filter form stays as the reader left it when a filter
  // applies and the page is swapped.
  var moreOpen = null;
  document.addEventListener("htmx:beforeSwap", function (evt) {
    var more = document.getElementById("more-filters");
    moreOpen = more && evt.detail && evt.detail.requestConfig && evt.detail.requestConfig.elt &&
      more.parentElement.contains(evt.detail.requestConfig.elt) ? more.open : null;
  });
  document.addEventListener("htmx:afterSettle", function (evt) {
    var more = document.getElementById("more-filters");
    if (isMainSettle(evt) && moreOpen !== null && more) {
      more.open = moreOpen;
      moreOpen = null;
    }
  });

  // isMainSettle says an htmx:afterSettle is the one of the swapped page. A
  // boosted request settles twice, once for #nav (hx-select-oob) and once for
  // #main, with the same detail; what must happen once per request acts on
  // the #main event.
  function isMainSettle(evt) {
    return !!(evt.target && evt.target.id === "main");
  }

  document.addEventListener("htmx:afterSettle", function (evt) {
    if (!isMainSettle(evt)) {
      return;
    }
    var rec = typed;
    typed = null;
    var el = rec && document.getElementById(rec.id);
    if (!el || !el.form || el.value === rec.value) {
      return;
    }
    el.value = rec.value;
    if (document.activeElement !== el) {
      el.focus({ preventScroll: true });
    }
    try {
      el.setSelectionRange(rec.start, rec.end);
    } catch (e) {
      // The field takes no selection; the value is back.
    }
    armFilter(el.form);
  });

  // A link that opens or closes something in the page (the details, a group
  // of the tree) says where the focus goes then: data-then is the focus key of
  // that element, and a link without it keeps the focus itself.
  var focusThen = null;
  document.addEventListener("htmx:beforeRequest", function (evt) {
    var elt = evt.detail && evt.detail.elt;
    if (elt && elt.matches && elt.matches("#main a")) {
      focusThen = elt.getAttribute("data-then") || elt.getAttribute("data-focus-key");
    }
  });

  document.addEventListener("htmx:afterSettle", function (evt) {
    if (!isMainSettle(evt) || !focusThen) {
      return;
    }
    var key = focusThen;
    focusThen = null;
    refocus({ key: key });
  });

  document.addEventListener("htmx:beforeRequest", function (evt) {
    var elt = evt.detail && evt.detail.elt;
    var own = !!(elt && elt.matches && elt.matches("form[data-filters]"));
    var chip = !!(elt && elt.matches && elt.matches("a.chip, a.fchip, a.fclear") && elt.closest("form[data-filters]"));
    if (typingTimer && !own) {
      disarmFilter();
    }
    // A filter change started this request: a field, a chip's remove link
    // or "Clear all" of a filter form. Its settled count is announced.
    var form = own ? elt : (chip ? elt.closest("form[data-filters]") : null);
    filterChange = form ? form.getAttribute("data-filters") || "" : null;
  });

  // The count of a filter change that has applied is announced once through
  // the header's polite status region, in its hidden .live-note, so no live
  // region is added to the page. The region is not atomic, so a change of
  // the stream's state (.live-text) presents that text only. A page move
  // empties the note, which belongs to the page it was written for.
  // It holds the data-filters name of the form that made the request, or
  // null when no filter form did.
  var filterChange = null;

  function setLiveNote(text) {
    var note = document.querySelector("#live .live-note");
    if (note && note.textContent !== text) {
      note.textContent = text;
    }
  }

  document.addEventListener("htmx:afterSettle", function (evt) {
    if (!isMainSettle(evt)) {
      return;
    }
    if (filterChange === null) {
      setLiveNote("");
      return;
    }
    // The count is the one inside the form that made the request, or the one
    // it names (data-count): a page with two filter forms
    // has two counts. A form that shows none (a list the caller may not read)
    // announces nothing, never another form's count.
    var form = filterChange ? document.querySelector('form[data-filters="' + CSS.escape(filterChange) + '"]') : null;
    var count = form && (document.getElementById(form.getAttribute("data-count") || "") || form.querySelector(".shown"));
    filterChange = null;
    setLiveNote(count ? (count.textContent || "").replace(/\s+/g, " ").trim() : "");
  });

  // ---- Stream topics ----
  var streamID = "";
  var expired = false;
  var opened = words(body.getAttribute("data-opened-topics"));
  var subscribed = new Set(opened);
  var primed = new Set();
  var logTopics = new Set();
  var pending = null;

  function words(s) {
    return (s || "").split(/\s+/).filter(Boolean);
  }

  function pageTopics() {
    var m = document.getElementById("main");
    var want = new Set(m ? words(m.getAttribute("data-topics")) : []);
    logTopics.forEach(function (t) { want.add(t); });
    return want;
  }

  function post(add, remove) {
    if (!streamID || (add.length === 0 && remove.length === 0)) {
      return Promise.resolve();
    }
    return fetch(streamBase + "/" + encodeURIComponent(streamID) + "/topics", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ add: add, remove: remove })
    }).then(function (res) {
      if (!res.ok && !expired) {
        postFailed = true;
        setStream("lost", "Topics refused");
      } else if (res.ok && postFailed) {
        // The topics reached the server again: what the page missed while
        // they did not is read back before the banner goes.
        postFailed = false;
        if (lost && !expired && connected) {
          beginResync();
        }
      }
    }).catch(function () {
      if (!expired) {
        postFailed = true;
        setStream("lost", "Offline");
      }
    });
  }

  // sync moves the stream to the topics the page wants now.
  function sync() {
    if (pending) {
      window.clearTimeout(pending);
    }
    pending = window.setTimeout(function () {
      pending = null;
      var want = pageTopics();
      var add = [], remove = [];
      want.forEach(function (t) { if (!subscribed.has(t)) { add.push(t); } });
      subscribed.forEach(function (t) { if (!want.has(t)) { remove.push(t); primed.delete(t); } });
      subscribed = want;
      post(add, remove);
    }, 50);
  }

  function setLive(ok, text) {
    body.classList.toggle("is-live", ok);
    body.classList.toggle("is-offline", !ok);
    var el = document.querySelector("#live .live-text");
    if (el && el.textContent !== text) { // written anew, it would be read aloud again
      el.textContent = text;
    }
    sayLive();
  }

  // sayLive keeps the words beside the title of Home true. The server writes
  // "not live", which holds without script and until the stream is open.
  function sayLive() {
    document.querySelectorAll("[data-live-word]").forEach(function (el) {
      el.textContent = body.classList.contains("is-live") ? "read live" : "not live";
    });
  }

  // ---- The stream's state and the banner ----
  // One function sets the live mark and the banner, so they cannot
  // disagree. The mark is the one announcer (#live is a polite status
  // region); the banner has no role and no live region of its own, and
  // holds the same words with the time of the data on screen.
  //
  // lastRead is that time, in the browser's clock: the page's load, then the
  // last message the stream delivered (a heartbeat counts) while it is
  // healthy. It freezes at the first sign of a loss and moves again only
  // when a resync has re-rendered the followed regions, so the banner never
  // says "read just now" over regions that were drawn before the outage.
  var banner = document.getElementById("region-banner");
  var lastRead = Date.now();
  var lost = false;
  var resyncing = false;
  var resyncEpoch = 0;
  var everOpened = false;
  var connected = true;
  var postFailed = false;

  // state: "live" | "lost" | "expired" | "signedout". word is the live
  // mark's text ("Reconnecting"); it also ends a lost banner.
  function setStream(state, word) {
    lost = state !== "live";
    setLive(state === "live", word);
    showBanner(state, word);
    if (lost) {
      document.querySelectorAll("[data-following]").forEach(function (d) {
        if (d.querySelector('.log-state [data-is="live"], .log-state [data-is="connecting"]')) {
          showLogState(d, "lost");
        }
      });
    }
  }

  function pad2(n) {
    return (n < 10 ? "0" : "") + n;
  }

  function showBanner(state, word) {
    if (!banner) {
      return;
    }
    if (state === "live") {
      banner.hidden = true;
      banner.removeAttribute("data-state");
    } else {
      var lead = banner.querySelector(".rb-lead");
      var tail = banner.querySelector(".rb-word");
      var when = banner.querySelector("time");
      if (lead) {
        lead.textContent = state === "expired" ? "Session expired. " : (state === "signedout" ? "Signed out. " : "");
      }
      if (tail) {
        tail.textContent = state === "lost" ? " " + word + "." : "";
      }
      if (when) {
        // The time partial's form: the instant in datetime, the same instant
        // in UTC in title, and the relative words, which the tick keeps true.
        var skew = clockSkew === null ? 0 : clockSkew;
        var at = new Date(Math.floor((lastRead + skew) / 1000) * 1000);
        when.setAttribute("datetime", at.toISOString().replace(".000Z", "Z"));
        when.setAttribute("title", at.getUTCFullYear() + "-" + pad2(at.getUTCMonth() + 1) + "-" + pad2(at.getUTCDate()) +
          " " + pad2(at.getUTCHours()) + ":" + pad2(at.getUTCMinutes()) + ":" + pad2(at.getUTCSeconds()) + " UTC");
        when.textContent = relativeText(Date.now() + skew - at.getTime());
      }
      banner.setAttribute("data-state", state);
      banner.hidden = false;
    }
    syncMastheadHeight();
  }

  // streamMessage records the time of a message the healthy stream delivered.
  function streamMessage() {
    if (!lost && !expired) {
      lastRead = Date.now();
    }
  }

  // The resync: after a loss, every followed region is read again from one
  // fetch of the page, and the mark and the banner are true again only when
  // that fetch has been answered 200 and the regions are replaced.
  function markAllDirty() {
    pageTopics().forEach(function (t) { changed(t); });
  }

  function settleLive() {
    var back = lost;
    resyncing = false;
    lastRead = Date.now();
    setStream("live", "Live");
    if (back) {
      // What the server closed while the cluster did not answer is followed
      // again.
      unanswered.clear();
      sync();
    }
  }

  // unanswered are the topics that the server closed because their read failed,
  // while the page itself could be read. The next heartbeat asks for them again,
  // so that the page never says "Live" over a part that stands still for good.
  // What changed in between is not lost: such a topic counts as known, so its
  // first snapshot reads its part of the page again.
  var unanswered = new Set();
  function askAgain() {
    if (lost || resyncing || expired || unanswered.size === 0) {
      return;
    }
    unanswered.forEach(function (t) { primed.add(t); });
    unanswered.clear();
    sync();
  }

  // noAnswer is for a topic that the server closed because its read failed.
  // Either the cluster does not answer, or only this read fails. The page tells
  // them apart: it is read again, and when it fails too, the red line says so
  // and each heartbeat tries again. The events are left out, because
  // their part of the page says by itself that they could not be read.
  function noAnswer(topic) {
    if (!resyncing && !expired && !/^(events|activity):/.test(topic)) {
      beginResync();
    }
  }

  function beginResync() {
    resyncing = true;
    resyncEpoch++;
    var any = false;
    pageTopics().forEach(function (t) {
      if (following(t).some(function (el) { return el.id; })) {
        any = true;
      }
    });
    if (!any) {
      // Nothing follows a topic: there is nothing to read again.
      settleLive();
      return;
    }
    markAllDirty();
  }

  // A resync that failed is tried again on the next stream event of any
  // kind, once the failed fetch has settled and nothing else waits.
  function retryResync() {
    if (resyncing && !inflight && !refreshTimer && dirty.size === 0) {
      markAllDirty();
    }
  }

  function parse(evt) {
    var msg = evt.detail;
    if (!msg || typeof msg.data !== "string") {
      return null;
    }
    try {
      return JSON.parse(msg.data);
    } catch (e) {
      return null;
    }
  }

  function following(topic) {
    var out = [];
    document.querySelectorAll("[data-follow]").forEach(function (el) {
      if (words(el.getAttribute("data-follow")).indexOf(topic) >= 0) {
        out.push(el);
      }
    });
    return out;
  }

  // changed marks topic dirty. 400 ms after the first mark the page is
  // fetched once and every region following a dirty topic is replaced by
  // the region of the same id from that one document, so the regions of a
  // refresh come from one render. One fetch runs at a time: marks that
  // arrive meanwhile wait for it to settle, so an older render never lands
  // over a newer one. Regions carry no htmx attributes, so links inside
  // them inherit nothing from them.
  var dirty = new Set();
  var refreshTimer = null;
  var inflight = false;
  function changed(topic) {
    dirty.add(topic);
    schedule();
  }

  function schedule() {
    if (!refreshTimer && !inflight && dirty.size > 0) {
      refreshTimer = window.setTimeout(refresh, 400);
    }
  }

  // kept is an address with what its page shows now. The graph and the tree
  // name that in data-keep: what is open, and the order of the components. So
  // a live update changes states and never what is open or where it stands.
  // The tab Logs names the log that is shown: without a name the server gives
  // the first one, and a new Pod can come before it.
  function kept(address) {
    var u = new URL(address, location.href);
    var log = document.querySelector("[data-stay][data-log-topic]");
    if (log) {
      u.searchParams.set("log", log.id);
      return u.pathname + u.search;
    }
    var el = document.querySelector("[data-keep]");
    if (!el) {
      return address;
    }
    ["expand", "close", "first", "folds"].forEach(function (k) { u.searchParams.delete(k); });
    new URLSearchParams(el.getAttribute("data-keep")).forEach(function (v, k) { u.searchParams.append(k, v); });
    return u.pathname + u.search;
  }

  // A press in the page of an app keeps that order too. The server leaves
  // these two out of the address that it gives back.
  document.addEventListener("htmx:configRequest", function (evt) {
    var d = evt.detail;
    var el = document.querySelector("[data-keep]");
    if (!el || !d || d.verb !== "get" || !d.target || d.target.id !== "main") {
      return;
    }
    var u = new URL(d.path, location.href);
    var tab = u.searchParams.get("tab");
    if (u.pathname !== location.pathname || (tab && tab !== "graph")) {
      return;
    }
    new URLSearchParams(el.getAttribute("data-keep")).forEach(function (v, k) {
      if (k === "first" || k === "folds") {
        u.searchParams.append(k, v);
      }
    });
    d.path = u.pathname + u.search;
  });

  function refresh() {
    refreshTimer = null;
    var topics = dirty;
    dirty = new Set();
    var regions = [];
    topics.forEach(function (t) {
      following(t).forEach(function (el) {
        if (el.id && regions.indexOf(el) < 0) {
          regions.push(el);
        }
      });
    });
    // Only the first fetch that starts after the stream's open event is the
    // resync; one already in flight at that event reads the old render.
    var isResync = resyncing;
    var epoch = resyncEpoch;
    if (regions.length === 0) {
      if (isResync && connected && !expired) {
        settleLive();
      }
      return;
    }
    inflight = true;
    var url = location.pathname + location.search;
    var word = "Offline";
    fetch(kept(url), { credentials: "same-origin", headers: { "Accept": "text/html" } }).then(function (res) {
      if (res.status === 401) {
        // The session is gone; a fetch answered so is not tried again.
        resyncing = false;
        if (!expired) {
          setStream("signedout", "Signed out");
        }
        return null;
      }
      if (isResync && res.status !== 200) {
        // The portal is there and says that it could not read.
        word = res.status === 503 ? "The cluster does not answer" : word;
        throw new Error("status " + res.status);
      }
      return res.text();
    }).then(function (text) {
      if (text === null) {
        return;
      }
      if (url !== location.pathname + location.search) {
        // The page moved on while this render was read: what changed
        // still has to reach the page now open.
        topics.forEach(function (t) { dirty.add(t); });
        return;
      }
      var doc = new DOMParser().parseFromString(text, "text/html");
      var view = seen();
      var focused = focusKey(regions);
      regions.forEach(function (el) {
        var next = el.id && doc.getElementById(el.id);
        if (!next || !el.isConnected) {
          return;
        }
        keepOpen(el, next);
        keepOrder(el, next);
        var fresh = document.importNode(next, true);
        var shown = fresh;
        if (mergeAround(el, fresh)) {
          shown = el;
        } else {
          var at = scrolls(el);
          dress(fresh);
          el.replaceWith(fresh);
          rescroll(fresh, at);
        }
        if (typeof htmx !== "undefined") {
          htmx.process(shown);
        }
        shown.classList.add("refreshed");
        window.setTimeout(function () { shown.classList.remove("refreshed"); }, 900);
      });
      recount(doc);
      followLogs();
      lookAt(view);
      refocus(focused);
      if (isResync && epoch === resyncEpoch && connected && !expired) {
        settleLive();
      }
    }).catch(function () {
      if (!expired) {
        resyncing = true;
        setStream("lost", word);
      }
    }).then(function () {
      inflight = false;
      schedule();
    });
  }

  // keepOpen carries the open state of details groups with an id from the
  // region on the page to its replacement.
  function keepOpen(from, to) {
    if (from.matches("details[id]") && to.matches("details[id]") && from.id === to.id) {
      to.open = from.open;
    }
    from.querySelectorAll("details[id]").forEach(function (d) {
      var twin = to.querySelector("#" + CSS.escape(d.id));
      if (twin) {
        twin.open = d.open;
      }
    });
  }

  // recount brings the numbers in the options of a filter form up to date. The
  // form itself stays, with what is typed into it. A select in use keeps its
  // options, because changing them closes its list.
  function recount(doc) {
    document.querySelectorAll("form[data-filters] select").forEach(function (sel) {
      var next = sel.id && doc.getElementById(sel.id);
      if (!next || !next.options) {
        return;
      }
      var values = function (s) { return Array.from(s.options, function (o) { return o.value; }).join("\n"); };
      if (values(sel) === values(next)) {
        Array.from(next.options).forEach(function (o, i) {
          if (sel.options[i].text !== o.text) {
            sel.options[i].text = o.text;
          }
        });
      } else if (document.activeElement !== sel) {
        // What is picked stays picked, also when it is gone: the log of a Pod
        // that ended can still be read.
        var picked = sel.options[sel.selectedIndex];
        sel.replaceChildren.apply(sel, Array.from(next.children, function (o) { return document.importNode(o, true); }));
        if (picked && !Array.from(sel.options).some(function (o) { return o.value === picked.value; })) {
          sel.appendChild(picked);
        }
        sel.value = picked ? picked.value : "";
      }
    });
  }

  // keepOrder puts the rows of a fresh render into the order that is on the
  // screen, so that no row jumps away under the pointer. A row that is new
  // stands behind the one that the server put before it. The next load of the
  // page has the order of the server again.
  function keepOrder(from, to) {
    var shown = from.querySelector("[data-keep-order]");
    var fresh = to.querySelector("[data-keep-order]");
    if (!shown || !fresh) {
      return;
    }
    var rows = Array.from(fresh.children);
    var place = new Map();
    Array.from(shown.children).forEach(function (row, i) { place.set(row.getAttribute("data-key"), i); });
    var known = function (row) { return place.has(row.getAttribute("data-key")); };
    var order = rows.filter(known).sort(function (a, b) {
      return place.get(a.getAttribute("data-key")) - place.get(b.getAttribute("data-key"));
    });
    rows.forEach(function (row, i) {
      if (!known(row)) {
        order.splice(i === 0 ? 0 : order.indexOf(rows[i - 1]) + 1, 0, row);
      }
    });
    order.forEach(function (row) { fresh.appendChild(row); });
  }

  // focusKey names the focused element when a refreshed region holds it:
  // by id, or a graph node by its graph and node ids; refocus focuses its
  // twin in the fresh render, so keyboard focus survives a refresh.
  function focusKey(regions) {
    var a = document.activeElement;
    if (!a || a === document.body || !regions.some(function (r) { return r.contains(a); })) {
      return null;
    }
    var g = a.closest && a.closest(".graph[data-graph]");
    return {
      id: a.id || "",
      graph: g ? g.getAttribute("data-graph") : "",
      node: a.getAttribute("data-node") || "",
      key: (a.getAttribute && a.getAttribute("data-focus-key")) || ""
    };
  }

  function refocus(key) {
    if (!key) {
      return;
    }
    var el = null;
    if (key.node && key.graph) {
      el = document.querySelector('.graph[data-graph="' + CSS.escape(key.graph) + '"] .node[data-node="' + CSS.escape(key.node) + '"]');
    } else if (key.id) {
      el = document.getElementById(key.id);
    } else if (key.key) {
      el = document.querySelector('[data-focus-key="' + CSS.escape(key.key) + '"]');
    }
    if (el && el.focus) {
      el.focus({ preventScroll: true });
    }
  }

  // scrolls says how far the details and the YAML in them are scrolled, and
  // rescroll puts their replacements there.
  function scrolls(el) {
    var code = el.querySelector(".code");
    return { top: el.scrollTop, left: code ? code.scrollLeft : 0 };
  }

  function rescroll(el, at) {
    if (at.top) {
      el.scrollTop = at.top;
    }
    var code = at.left ? el.querySelector(".code") : null;
    if (code) {
      code.scrollLeft = at.left;
    }
  }

  // mergeAround brings a region up to date around what has to stay as it is: a
  // filter form that somebody may be typing in, and a log with its lines, its
  // place and the focus (data-stay). Such a part is never taken out of the page,
  // because it would lose all of that. The log of a Pod that is gone stays too
  // and says so, but not where the Pods could not be read: then nobody knows.
  // When the Pod is back under its name, its log is followed anew. It answers false, and changes nothing, for a region without
  // such a part.
  function mergeAround(el, fresh) {
    var stays = function (c) { return c.hasAttribute("data-stay"); };
    var old = Array.from(el.children).filter(stays);
    if (old.length === 0) {
      return false;
    }
    var twins = new Map();
    var alone = false;
    old.forEach(function (c) {
      var twin = Array.from(fresh.children).find(function (n) { return stays(n) && n.id === c.id; });
      if (twin) {
        twins.set(twin, c);
        if (c.querySelector('.log-state [data-is="gone"]')) {
          followAgain(c);
        }
      } else if (c.hasAttribute("data-log-topic")) {
        alone = true;
        if (!fresh.querySelector(':scope > [data-locked="pods"]')) {
          showLogState(c, "gone");
        }
      } else {
        c.remove();
      }
    });
    if (alone) {
      fresh.querySelectorAll(":scope > [data-stay], :scope > .empty, :scope > .log-hint").forEach(function (n) { n.remove(); });
    }
    Array.from(el.childNodes).forEach(function (n) {
      if (old.indexOf(n) < 0) {
        el.removeChild(n);
      }
    });
    var at = el.firstChild;
    Array.from(fresh.childNodes).forEach(function (n) {
      if (twins.has(n)) {
        at = twins.get(n).nextSibling;
      } else {
        el.insertBefore(n, at);
      }
    });
    Array.from(el.attributes).forEach(function (a) {
      if (!fresh.hasAttribute(a.name)) {
        el.removeAttribute(a.name);
      }
    });
    Array.from(fresh.attributes).forEach(function (a) {
      el.setAttribute(a.name, a.value);
    });
    return true;
  }

  if (listener) {
    // The stream's own open event carries the stream id; EventSource's
    // connection-level open event, which shares the name, carries no data.
    listener.addEventListener("sse:open", function (evt) {
      var data = parse(evt);
      if (!data || !data.stream) {
        return;
      }
      streamID = data.stream;
      connected = true;
      streamMessage();
      var reopened = lost && everOpened;
      everOpened = true;
      if (!reopened) {
        // The first open of a page, or a loss before it: the page was drawn
        // a moment ago and nothing was missed.
        postFailed = false;
        setStream("live", "Live");
      }
      var want = pageTopics();
      var remove = [];
      opened.forEach(function (t) { if (!want.has(t)) { remove.push(t); } });
      subscribed.forEach(function (t) { if (!want.has(t) && remove.indexOf(t) < 0) { remove.push(t); } });
      subscribed = want;
      primed.clear();
      post(Array.from(want), remove);
      if (reopened) {
        // The mark keeps the word of the loss and the banner stays, until
        // the resync is answered.
        beginResync();
      }
    });

    // Every message of a healthy stream is the time of the data on screen;
    // after a loss it also retries a resync that failed. The expired event
    // is not one: it ends the stream.
    ["sse:snapshot", "sse:upsert", "sse:delete", "sse:k8sevent", "sse:log", "sse:logend", "sse:closed", "sse:heartbeat"].forEach(function (name) {
      listener.addEventListener(name, function () {
        streamMessage();
        retryResync();
      });
    });
    listener.addEventListener("sse:heartbeat", askAgain);

    ["sse:snapshot", "sse:upsert", "sse:delete", "sse:k8sevent"].forEach(function (name) {
      listener.addEventListener(name, function (evt) {
        var data = parse(evt);
        if (!data || !data.topic) {
          return;
        }
        if (data.topic.indexOf("log:") === 0) {
          if (name === "sse:snapshot") {
            logSnapshot(data.topic, data.items || []);
          }
          return;
        }
        if (name === "sse:snapshot" && !primed.has(data.topic)) {
          // The first snapshot of a topic is what the page already shows.
          primed.add(data.topic);
          return;
        }
        changed(data.topic);
      });
    });

    listener.addEventListener("sse:log", function (evt) {
      var data = parse(evt);
      if (data && data.topic) {
        logLines(data.topic, [data.item], false);
      }
    });
    listener.addEventListener("sse:logend", function (evt) {
      var data = parse(evt);
      if (data && data.topic) {
        logLines(data.topic, [data.item], false);
        logState(data.topic, endStates[(data.item || {}).reason] || "ended");
      }
    });
    listener.addEventListener("sse:closed", function (evt) {
      var data = parse(evt);
      if (!data || !data.topic) {
        return;
      }
      subscribed.delete(data.topic);
      primed.delete(data.topic);
      following(data.topic).forEach(function (el) {
        el.classList.add("topic-closed");
        el.setAttribute("title", "No longer live: " + (data.code || "closed"));
      });
      logState(data.topic, data.code === "not_found" ? "gone" : "lost");
      if (data.code === "upstream_unavailable" && data.topic.indexOf("log:") !== 0) {
        unanswered.add(data.topic);
        noAnswer(data.topic);
      }
    });

    // The session ended. The extension closes the stream on this event
    // (sse-close), so it does not reconnect into a refusal; the page keeps
    // what it shows and says how to go on.
    listener.addEventListener("sse:expired", function () {
      streamID = "";
      expired = true;
      connected = false;
      resyncing = false;
      setStream("expired", "Session expired, reload");
    });
  }

  body.addEventListener("htmx:sseError", function () {
    if (!expired) {
      connected = false;
      resyncing = false;
      setStream("lost", "Reconnecting");
    }
  });
  // The connection opened. After a loss it is not yet true: the mark and the
  // banner wait for the resync.
  body.addEventListener("htmx:sseOpen", function () {
    connected = true;
    if (!lost) {
      setLive(true, "Live");
    }
  });

  // A boosted navigation swaps #main: move the stream to the new page.
  document.addEventListener("htmx:afterSettle", function () {
    sync();
    sayLive();
    rememberFilters();
  });

  // ---- Logs ----
  // The tab Logs has one log. The server draws its place, and its lines come
  // over the stream: each line of the container has a number, which the
  // stylesheet shows, and what the portal itself says stands between them
  // without one.
  var maxLogLines = 2000;
  // endStates are the states of a log whose read ended for this reason. Every
  // other reason is the end of the log.
  var endStates = {
    upstream_closed: "lost", unavailable: "lost", pod_not_found: "gone", container_not_found: "gone",
    container_waiting: "none", no_previous: "none"
  };
  var endWords = {
    container_stopped: "The container stopped. This is the end of its log.",
    completed: "This is the end of the log.",
    upstream_closed: "The cluster ended the connection, and the container may still run. Open the page again to go on.",
    container_waiting: "The container has not started yet, so there is no log.",
    container_not_found: "The Pod has no such container any more.",
    no_previous: "The container did not start again so far, so there is no log from before.",
    pod_not_found: "The Pod is gone.",
    unavailable: "The log could not be read."
  };

  function logFor(topic) {
    return Array.from(document.querySelectorAll("[data-log-topic]")).find(function (d) {
      return d.getAttribute("data-following") === topic;
    });
  }

  // showLogState puts the circle and the word of a state into the head of a
  // log. The server drew one of each.
  function showLogState(d, is) {
    var place = d.querySelector(".log-state");
    var want = d.querySelector('.log-states [data-is="' + is + '"]');
    if (place && want && (!place.firstElementChild || place.firstElementChild.getAttribute("data-is") !== is)) {
      place.replaceChildren(want.cloneNode(true));
    }
  }

  function logState(topic, is) {
    var d = logFor(topic);
    if (d) {
      showLogState(d, is);
    }
  }

  // markText is what the portal says between the lines.
  function markText(m) {
    var n = m.dropped || 0;
    if (m.type === "end") {
      return endWords[m.reason] || endWords.completed;
    }
    if (m.marker === "skipped") {
      return n + (n === 1 ? " older line is" : " older lines are") + " left out here.";
    }
    if (n) {
      return n + (n === 1 ? " line is" : " lines are") + " left out here, because the log is faster than the portal shows it.";
    }
    return m.text || "Something is left out here.";
  }

  function logLines(topic, items, replace) {
    var d = logFor(topic);
    var pre = d && d.querySelector(".log-lines");
    if (!pre) {
      return;
    }
    var at = pre.scrollTop;
    var atBottom = at + pre.clientHeight >= pre.scrollHeight - 8;
    if (replace) {
      emptyLog(d);
    }
    var n = Number(pre.getAttribute("data-lines")) || 0;
    items.forEach(function (m) {
      if (!m) {
        return;
      }
      var line = document.createElement("span");
      if (m.type === "line") {
        n++;
        line.setAttribute("data-n", String(n));
        var words = line.appendChild(document.createElement("span"));
        words.textContent = (m.text || "") + (m.cut ? " … " + m.cut + " more bytes are left out" : "");
      } else {
        line.className = "mark";
        line.textContent = markText(m);
      }
      pre.append(line, "\n");
    });
    pre.setAttribute("data-lines", String(n));
    while (pre.childElementCount > maxLogLines) {
      pre.firstChild.remove();
      pre.firstChild.remove();
    }
    if (atBottom) {
      pre.scrollTop = pre.scrollHeight;
    } else if (replace) {
      pre.scrollTop = at;
    }
  }

  function emptyLog(d) {
    var pre = d.querySelector(".log-lines");
    pre.replaceChildren();
    pre.removeAttribute("data-lines");
  }

  function logSnapshot(topic, items) {
    logLines(topic, items, true);
    logState(topic, "live");
  }

  // followLog asks for the log of d: the one of now, or the one from before the
  // restart while that button is pressed.
  function followLog(d) {
    var before = d.querySelector("[data-log-before]");
    var previous = before && before.getAttribute("aria-pressed") === "true";
    var topic = d.getAttribute(previous ? "data-log-previous" : "data-log-topic");
    logTopics.clear();
    logTopics.add(topic);
    d.setAttribute("data-following", topic);
    showLogState(d, lost && everOpened ? "lost" : "connecting");
    sync();
  }

  // followAgain asks for the log of d once more. The stream leaves a topic that
  // it has alone, so it is let go first.
  function followAgain(d) {
    followLog(d);
    var topic = d.getAttribute("data-following");
    if (subscribed.has(topic)) {
      post([], [topic]).then(function () { return post([topic], []); });
    }
  }

  // followLogs follows a log that is new on the page.
  function followLogs() {
    var d = document.querySelector("[data-log-topic]");
    if (d && !d.hasAttribute("data-following")) {
      followLog(d);
    } else if (!d && logTopics.size > 0) {
      logTopics.clear();
      sync();
    }
  }
  followLogs();
  document.addEventListener("htmx:afterSettle", followLogs);

  document.addEventListener("click", function (evt) {
    var b = evt.target.closest && evt.target.closest("[data-log-before], [data-log-wrap]");
    var d = b && b.closest("[data-log-topic]");
    if (!d) {
      return;
    }
    var on = b.getAttribute("aria-pressed") !== "true";
    b.setAttribute("aria-pressed", String(on));
    if (b.hasAttribute("data-log-wrap")) {
      d.querySelector(".log-lines").classList.toggle("wrap", on);
      return;
    }
    emptyLog(d);
    followLog(d);
  });

  // Panes swapped away with their page stop following.
  var mainSwapped = false;
  var tabClicked = false;
  // A swap a tab link started puts focus on the new current tab; any other
  // puts it on the page.
  document.addEventListener("click", function (evt) {
    tabClicked = !!(evt.target.closest && evt.target.closest(".tabs a"));
  }, true);
  document.addEventListener("htmx:beforeSwap", function (evt) {
    var t = evt.detail && evt.detail.target;
    if (t && t.id === "main") {
      logTopics.clear();
      mainSwapped = true;
    }
  });
  // After a page swap, focus moves to the current tab, or to the page, so
  // keyboard users are not left on a detached element.
  document.addEventListener("htmx:afterSettle", function (evt) {
    if (!mainSwapped || !evt.target || evt.target.id !== "main") {
      return;
    }
    mainSwapped = false;
    var m = document.getElementById("main");
    var tab = tabClicked && m && m.querySelector(".tabs a[aria-current]");
    tabClicked = false;
    // htmx put focus back on a field with an id inside the new page (a
    // filter form being used): leave it there.
    var active = document.activeElement;
    if (m && active && active !== m && active !== document.body && m.contains(active)) {
      return;
    }
    var target = tab || m;
    if (target && target.focus) {
      target.focus({ preventScroll: true });
    }
  });

  // ---- The graph of an app ----
  // The server draws it, and every box is a link. This adds the zoom, the pull
  // with the mouse and the full screen, and keeps all three, and the place that
  // is looked at, when the graph is drawn again. Sizes are attributes of the
  // SVG, so the policy needs no exception for styles.
  var look = { graph: "", zoom: 1, full: false, lit: "" };
  var ZOOM_LEAST = 0.1, ZOOM_MOST = 2, ZOOM_STEP = 1.25;

  function graphNow() { return document.getElementById("graph"); }
  function viewOf(g) { return g && g.querySelector(".view"); }

  // dress gives a graph that was just drawn the zoom and the full screen of
  // the one before it. The graph of another app begins anew.
  function dress(root) {
    var g = root.matches && root.matches("[data-graph]") ? root : root.querySelector("[data-graph]");
    if (!g) {
      return;
    }
    if (look.graph !== g.getAttribute("data-graph")) {
      look = { graph: g.getAttribute("data-graph"), zoom: 1, full: false, lit: "" };
    }
    g.classList.toggle("full", look.full);
    var b = g.querySelector("[data-graph-full]");
    if (b) {
      var word = look.full ? "Leave the full screen" : "Full screen";
      b.setAttribute("aria-pressed", String(look.full));
      b.setAttribute("aria-label", word);
      b.title = word;
    }
    g.querySelectorAll("svg.drawing, svg.heads").forEach(function (s) {
      s.setAttribute("width", s.viewBox.baseVal.width * look.zoom);
      s.setAttribute("height", s.viewBox.baseVal.height * look.zoom);
    });
    var one = g.querySelector('[data-zoom="one"]');
    if (one) {
      one.textContent = Math.round(look.zoom * 100) + " %";
    }
  }

  // seen says what stands where in the view: the boxes of components and
  // objects that are in sight, from the top. lookAt moves the view of a graph
  // that was drawn again so that the first of them that is still there stands
  // where it stood.
  function seen() {
    var g = graphNow(), view = viewOf(g);
    if (!view) {
      return null;
    }
    var at = view.getBoundingClientRect(), heads = view.querySelector(".heads");
    var top = heads ? heads.getBoundingClientRect().bottom : at.top;
    var out = [];
    g.querySelectorAll(".node[data-node]:not([data-made])").forEach(function (n, i) {
      var r = n.querySelector(".box:not(.under)").getBoundingClientRect();
      // The first is the app itself, which stands above everything.
      if (i > 0 && r.bottom > top && r.top < at.bottom) {
        out.push({ id: n.getAttribute("data-node"), y: r.top - at.top });
      }
    });
    return { graph: g.getAttribute("data-graph"), left: view.scrollLeft, top: view.scrollTop, boxes: out };
  }

  function boxOf(g, id) {
    return g.querySelector('.node[data-node="' + CSS.escape(id) + '"] .box:not(.under)');
  }

  function lookAt(was) {
    var g = graphNow(), view = viewOf(g);
    if (!view || !was || was.graph !== g.getAttribute("data-graph")) {
      return;
    }
    view.scrollLeft = was.left;
    view.scrollTop = was.top;
    was.boxes.some(function (b) {
      var box = boxOf(g, b.id);
      if (!box) {
        return false;
      }
      view.scrollTop += box.getBoundingClientRect().top - view.getBoundingClientRect().top - b.y;
      return true;
    });
  }

  // besideDetails brings the box whose details have opened out from under them:
  // the view is narrower then.
  function besideDetails() {
    var g = graphNow(), view = viewOf(g);
    var open = view && g.querySelector('.node[aria-current="true"] .box:not(.under)');
    if (!open) {
      return;
    }
    var r = open.getBoundingClientRect(), v = view.getBoundingClientRect();
    if (r.right > v.left + view.clientWidth) {
      view.scrollLeft += r.right - v.left - view.clientWidth + 12;
    }
  }

  // showLit puts the box of the spotlight into the middle of the view, once.
  // The box whose details are open comes into sight on a page that is new.
  function showLit(anew) {
    var g = graphNow(), view = viewOf(g);
    if (!view) {
      return;
    }
    var lit = g.getAttribute("data-spotlight") || "";
    var again = lit === look.lit;
    look.lit = lit;
    var open = g.querySelector('.node[aria-current="true"]');
    var id = lit && !again ? lit : (anew && open ? open.getAttribute("data-node") : "");
    var box = id && boxOf(g, id);
    if (!box) {
      return;
    }
    var r = box.getBoundingClientRect(), v = view.getBoundingClientRect();
    if (id !== lit && r.top >= v.top && r.bottom <= v.bottom && r.left >= v.left && r.right <= v.right) {
      return;
    }
    view.scrollLeft += r.left + r.width / 2 - v.left - view.clientWidth / 2;
    view.scrollTop += r.top + r.height / 2 - v.top - view.clientHeight / 2;
  }

  // zoomTo changes the size and keeps the point x, y of the window in place,
  // which is the middle of the view when none is given.
  function zoomTo(size, x, y) {
    var g = graphNow(), view = viewOf(g);
    var svg = view && view.querySelector("svg.drawing");
    if (!svg) {
      return;
    }
    var v = view.getBoundingClientRect();
    x = x === undefined ? v.left + view.clientWidth / 2 : x;
    y = y === undefined ? v.top + view.clientHeight / 2 : y;
    var r = svg.getBoundingClientRect(), old = look.zoom;
    var px = (x - r.left) / old, py = (y - r.top) / old;
    look.zoom = Math.min(ZOOM_MOST, Math.max(ZOOM_LEAST, size));
    dress(g);
    r = svg.getBoundingClientRect();
    view.scrollLeft += r.left + px * look.zoom - x;
    view.scrollTop += r.top + py * look.zoom - y;
  }

  // fitted is the size at which the whole graph is in sight, at most its own.
  function fitted() {
    var view = viewOf(graphNow());
    var w = 0, h = 0;
    view.querySelectorAll("svg.drawing, svg.heads").forEach(function (s) {
      w = Math.max(w, s.viewBox.baseVal.width);
      h += s.viewBox.baseVal.height;
    });
    // A view that is not full grows with the graph up to its greatest height.
    var most = look.full ? NaN : parseFloat(window.getComputedStyle(view).maxHeight);
    return Math.min(1, (view.clientWidth - 2) / w, ((isNaN(most) ? view.clientHeight : most) - 4) / h);
  }

  function zoomBy(how) {
    var to = { one: 1, fit: 0, out: look.zoom / ZOOM_STEP, "in": look.zoom * ZOOM_STEP }[how];
    if (how === "fit") {
      to = fitted();
    } else if ((look.zoom < 1 && to > 1) || (look.zoom > 1 && to < 1)) {
      to = 1; // no step jumps over the size that the graph was drawn in
    }
    zoomTo(to);
  }

  function setFull(on) {
    look.full = on;
    var was = seen();
    if (graphNow()) {
      dress(graphNow());
      lookAt(was);
    }
  }

  // follow opens the link of a box. htmx boosts no link inside an SVG.
  function follow(a) {
    if (typeof htmx === "undefined") {
      return false;
    }
    var href = a.getAttribute("href");
    htmx.ajax("GET", href, {
      source: a, target: "#main", select: "#main", swap: "outerHTML show:none", push: href, headers: { "HX-Boosted": "true" }
    });
    return true;
  }

  document.addEventListener("click", function (evt) {
    if (!evt.target.closest || !evt.target.closest("#graph")) {
      return;
    }
    var zoom = evt.target.closest("[data-zoom]");
    if (zoom) {
      zoomBy(zoom.getAttribute("data-zoom"));
      return;
    }
    if (evt.target.closest("[data-graph-full]")) {
      setFull(!look.full);
      return;
    }
    var a = evt.target.closest("svg a");
    if (a && !evt.defaultPrevented && evt.button === 0 && !evt.ctrlKey && !evt.metaKey && !evt.shiftKey && !evt.altKey && follow(a)) {
      evt.preventDefault();
    }
  });

  document.addEventListener("wheel", function (evt) {
    if (!(evt.ctrlKey || evt.metaKey) || !evt.target.closest || !evt.target.closest("#graph .view")) {
      return;
    }
    evt.preventDefault();
    zoomTo(look.zoom * Math.exp(-evt.deltaY * 0.0015), evt.clientX, evt.clientY);
  }, { passive: false });

  // A pull with the mouse moves the view and presses nothing. A finger scrolls
  // it as it scrolls everything.
  var pull = null, pulled = false;
  document.addEventListener("pointerdown", function (evt) {
    var view = evt.target.closest && evt.target.closest("#graph .view");
    pulled = false;
    if (view && evt.button === 0 && evt.pointerType !== "touch") {
      pull = { id: evt.pointerId, x: evt.clientX, y: evt.clientY, left: view.scrollLeft, top: view.scrollTop };
    }
  });
  document.addEventListener("pointermove", function (evt) {
    var view = viewOf(graphNow());
    if (!pull || !view || evt.pointerId !== pull.id) {
      return;
    }
    var dx = evt.clientX - pull.x, dy = evt.clientY - pull.y;
    if (!pulled && Math.abs(dx) + Math.abs(dy) < 5) {
      return;
    }
    pulled = true;
    view.scrollLeft = pull.left - dx;
    view.scrollTop = pull.top - dy;
  });
  ["pointerup", "pointercancel"].forEach(function (name) {
    document.addEventListener(name, function () { pull = null; });
  });
  document.addEventListener("click", function (evt) {
    if (pulled && evt.target.closest && evt.target.closest("#graph .view")) {
      evt.preventDefault();
      evt.stopPropagation();
    }
    pulled = false;
  }, true);
  document.addEventListener("dragstart", function (evt) {
    if (evt.target.closest && evt.target.closest("#graph .view")) {
      evt.preventDefault();
    }
  });

  // The page of the same app that was swapped in shows the graph as it was.
  // htmx gives an element with an id the attributes of the one before until the
  // page settles, so the class of the full screen is set again then.
  var lastView = null;
  document.addEventListener("htmx:beforeSwap", function (evt) {
    if (evt.detail && evt.detail.target && evt.detail.target.id === "main") {
      lastView = seen();
    }
  });
  function swapped() {
    var g = graphNow();
    if (!g) {
      look = { graph: "", zoom: 1, full: false, lit: "" };
      return;
    }
    var same = !!lastView && lastView.graph === g.getAttribute("data-graph");
    dress(g);
    lookAt(lastView);
    if (same) {
      besideDetails();
    }
    showLit(!same);
  }
  document.addEventListener("htmx:afterSwap", function (evt) {
    if (evt.detail && evt.detail.target && evt.detail.target.id === "main") {
      swapped();
    }
  });
  document.addEventListener("htmx:afterSettle", function (evt) {
    if (isMainSettle(evt) && graphNow()) {
      dress(graphNow());
    }
  });
  document.addEventListener("htmx:historyRestore", function () {
    lastView = null;
    swapped();
  });
  swapped();

  // ---- Info tips (WCAG 2.2 1.4.13, 4.1.2) ----
  // The CSS shows a .tip's box on hover and on focus, and the pointer can reach
  // the box. The trigger is a native button, so Enter and Space reach the click
  // handler with no key handler of ours. These delegated handlers, which keep
  // working on markup htmx swaps in, add what CSS cannot: Escape dismisses
  // (is-dismissed), a click or tap toggles (is-open and is-dismissed), a tap
  // outside closes, and an opened tip closes when focus or the pointer leaves
  // it. They set classes only, never a style attribute.
  var tipDown = null; // {tip, shown}: the tip a pointer went down on, and whether its box was shown then

  function tipOf(node) {
    return node && node.closest ? node.closest(".tip") : null;
  }

  // tipShown says whether a tip's box is on screen now, from layout, so it
  // follows the CSS whatever rule shows it.
  function tipShown(tip) {
    var box = tip.querySelector(".tipbox");
    return !!box && box.getClientRects().length > 0;
  }

  // fitTip keeps a shown box inside the viewport: the CSS puts it under the
  // start of its trigger, and a trigger near the right edge of a phone would
  // push the page sideways. The offset is a CSSOM property, never a style
  // attribute in the markup, and is read fresh each time the box shows.
  function fitTip(tip) {
    var box = tip.querySelector(".tipbox");
    if (!box) {
      return;
    }
    box.style.left = "";
    if (box.getClientRects().length === 0) {
      return;
    }
    var edge = 8;
    var wide = document.documentElement.clientWidth;
    var r = box.getBoundingClientRect();
    var shift = 0;
    if (r.right > wide - edge) {
      shift = wide - edge - r.right;
    }
    if (r.left + shift < edge) {
      shift = edge - r.left;
    }
    if (shift !== 0) {
      // An offset, not a transform: WebKit counts a box's untranslated place in
      // the page's scroll width. It also keeps that place when an absolute box
      // moves after its first layout, so the box is taken out of the absolute
      // layout for one read, which makes WebKit measure its new place.
      var offset = r.left + shift - tip.getBoundingClientRect().left;
      box.style.position = "static";
      void box.offsetWidth;
      box.style.left = offset + "px";
      box.style.position = "";
    }
  }

  function fitTipSoon(tip) {
    fitTip(tip);
    window.requestAnimationFrame(function () { fitTip(tip); });
  }

  // tipHeld says whether focus or the pointer is on a tip now. Only a held tip
  // can be dismissed: is-dismissed clears when focus and the pointer leave, so
  // one set on a tip that neither holds would stay and hide the next show.
  function tipHeld(tip) {
    return tip.matches(":focus-within") || tip.matches(":hover");
  }

  // dismissTips hides every tip that is shown and leaves focus where it is.
  function dismissTips() {
    var any = false;
    document.querySelectorAll(".tip").forEach(function (tip) {
      if (tipShown(tip)) {
        tip.classList.remove("is-open");
        if (tipHeld(tip)) {
          tip.classList.add("is-dismissed");
        }
        any = true;
      }
    });
    return any;
  }

  function toggleTip(tip, shown) {
    if (shown) {
      tip.classList.remove("is-open");
      tip.classList.add("is-dismissed");
    } else {
      tip.classList.remove("is-dismissed");
      tip.classList.add("is-open");
      fitTipSoon(tip);
    }
  }
  // Reaching a tip again (a mouse in from outside, or focus in) lifts a dismiss. A touch
  // has no hover, and its pointerover comes just before the pointerdown that reads
  // whether the box is shown, so it lifts nothing.
  document.addEventListener("pointerover", function (evt) {
    var tip = tipOf(evt.target);
    if (tip) {
      if (evt.pointerType !== "touch" && !tip.contains(evt.relatedTarget)) {
        tip.classList.remove("is-dismissed");
      }
      fitTipSoon(tip);
    }
  });
  document.addEventListener("focusin", function (evt) {
    var tip = tipOf(evt.target);
    if (tip) {
      tip.classList.remove("is-dismissed");
      fitTipSoon(tip);
    }
  });

  document.addEventListener("pointerdown", function (evt) {
    var tip = tipOf(evt.target);
    if (!tip) {
      // A tap or click outside every tip closes the opened ones. A tip
      // that still holds focus (a touch screen may not move it) is blurred, or
      // :focus-within would keep its box on screen.
      document.querySelectorAll(".tip.is-open").forEach(function (t) { t.classList.remove("is-open"); });
      var held = tipOf(document.activeElement);
      if (held) {
        document.activeElement.blur();
      }
      tipDown = null;
      return;
    }
    if (evt.target.closest(".tipbox")) {
      tipDown = null;
      return;
    }
    // Read the box now, before focus moves: a tap focuses the trigger, and
    // :focus-within alone then shows the box, so reading after the focus would
    // close the tip the tap opened. A touch has no hover, so its hover does not count.
    var visible = tipShown(tip);
    if (evt.pointerType === "touch" && !tip.classList.contains("is-open") && !tip.matches(":focus-within")) {
      visible = false;
    }
    tipDown = { tip: tip, shown: visible };
  });
  document.addEventListener("click", function (evt) {
    var tip = tipOf(evt.target);
    if (!tip || evt.target.closest(".tipbox")) {
      tipDown = null;
      return;
    }
    var shown = tipDown && tipDown.tip === tip ? tipDown.shown : tipShown(tip);
    tipDown = null;
    toggleTip(tip, shown);
  });
  // A tip closes when focus or the pointer leaves it. The pointer that leaves
  // ends is-open and, when focus is not in the tip, is-dismissed; focus that
  // leaves does the same unless the pointer still rests on the tip. A touch has
  // no hover, so a touch pointer leaving (it fires after the tap lifts) does not
  // count. relatedTarget names where the pointer or focus went.
  document.addEventListener("pointerout", function (evt) {
    var tip = tipOf(evt.target);
    if (!tip || evt.pointerType === "touch" || tip.contains(evt.relatedTarget)) {
      return;
    }
    tip.classList.remove("is-open");
    if (!tip.matches(":focus-within")) {
      tip.classList.remove("is-dismissed");
    }
  });
  document.addEventListener("focusout", function (evt) {
    var tip = tipOf(evt.target);
    if (!tip || tip.contains(evt.relatedTarget)) {
      return;
    }
    tip.classList.remove("is-open");
    if (!tip.matches(":hover")) {
      tip.classList.remove("is-dismissed");
    }
  });

  // Escape steps back one thing per press: a shown info tip, an open menu, the
  // details at the right, then the full screen.
  document.addEventListener("keydown", function (evt) {
    if (evt.key !== "Escape" || evt.defaultPrevented) {
      return;
    }
    if (dismissTips()) {
      evt.preventDefault();
      return;
    }
    var menu = document.querySelector("details.theme[open], details.pop[open]");
    if (menu) {
      menu.open = false;
      var s = menu.querySelector("summary");
      if (s) {
        s.focus();
      }
      evt.preventDefault();
      return;
    }
    var close = document.getElementById("details-close");
    if (close) {
      close.click();
      evt.preventDefault();
      return;
    }
    if (look.full) {
      setFull(false);
      evt.preventDefault();
    }
  });
})();
