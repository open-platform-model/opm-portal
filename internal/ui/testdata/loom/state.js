/* state.js: the circle that says how a part of the work stands.

     loomState.of(state, size)   the text of the circle, an <svg>. The size is 20 when none is given
     loomState.say(state, word, colour)
                                 the text of the circle with a word, a <span class="standing">. Without a word it is the name of the state.
                                 When colour is true, the word is in colour. loom.css has the look of it
     loomState.set(what, state, word)
                                 turns a circle, or one with a word, into another state. In the middle of a turn it goes on from where it is
     loomState.mark(drawing)     gives each box of a Mermaid drawing its circle when the text marks it with one of the states, such as
                                 ":::done". The drawing is the <svg>, or what it stands in. It has to be shown, because its boxes are measured.
                                 Called again, it adds only what is missing, such as in a tab that was closed at first

   The states are planned, work, you, stopped, done, error and unknown. A box of a drawing can be marked with the first five.
   The <svg> can also stand in the HTML of a page, so that it shows without this file. Every state has the same three parts, one
   ring, one line of seven points and one dot, so each can turn into each other one.
   A line without a width and a dot without a size are not seen.

   Nothing here is a colour. The circle holds names of loom.css on itself, so it also has its colours in a drawing of Mermaid, in a tree
   of its own (shadow root), and in a document of the site, which does not load loom.css. */
(function () {
  'use strict';
  /* The numbers of a state: seven points and the width of the line, the middle and the size of the dot, the width of the ring,
     and how wide the ten gaps in the ring are, when it has some. Then its colours: the ground, the ring, and the sign on it. */
  var states = {
    planned: { says: 'Planned', at: [12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 0, 12, 12, 0, 1.5], ground: 'var(--surface)', ring: 'var(--quiet-line)', sign: 'var(--quiet-line)' },
    /* The dot is the line: seven times the same point, 7 wide, with round ends. */
    work: { says: 'At work', at: [12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 7, 12, 12, 0, 2], ground: 'var(--surface)', ring: 'var(--act)', sign: 'var(--act)' },
    you: { says: 'Needs you', at: [9.2, 9.7, 9.2, 5.8, 15, 6, 15, 9.6, 15, 11.6, 12, 11.5, 12, 13.6, 2, 12, 16.8, 1.25, 2], ground: 'var(--you)', ring: 'var(--you-edge)', sign: 'var(--you-ink)' },
    stopped: { says: 'Stopped', at: [8, 12, 9.3, 12, 10.6, 12, 12, 12, 13.3, 12, 14.6, 12, 16, 12, 2.4, 12, 12, 0, 2], ground: 'var(--ink-2)', ring: 'var(--ink-2)', sign: 'var(--surface)' },
    done: { says: 'Finished', at: [7.8, 12.3, 8.8, 13.3, 9.8, 14.3, 10.8, 15.3, 12.6, 13.4, 14.4, 11.4, 16.2, 9.5, 2, 12, 12, 0, 2], ground: 'var(--done)', ring: 'var(--done)', sign: 'var(--surface)' },
    error: { says: 'Something is wrong', at: [12, 6.9, 12, 7.9, 12, 8.9, 12, 9.9, 12, 10.9, 12, 11.9, 12, 12.9, 2.2, 12, 16.8, 1.25, 2], ground: 'var(--error)', ring: 'var(--error)', sign: 'var(--error-ink)' },
    /* The ring has ten gaps, because nobody knows what is inside. */
    unknown: { says: 'Not known', at: [12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 0, 12, 12, 0, 1.8, 3.08], ground: 'var(--surface)', ring: 'var(--muted)', sign: 'var(--muted)' }
  };
  /* What a box of a drawing can be marked with. The other two tell of something that runs, and a drawing does not. */
  var MARKS = ['planned', 'work', 'you', 'stopped', 'done'];
  /* The ring is 62.8 long, so a tenth of it is a dash and a gap. */
  var TENTH = 2 * Math.PI;
  var LASTS = 350, turns = new WeakMap(), still = matchMedia('(prefers-reduced-motion:reduce)');

  /* The numbers on the way from one state to another. One without gaps has gaps of no width. */
  function between(from, to, far) {
    for (var out = [], n = 0; n < 20; n++) out.push((from[n] || 0) + ((to[n] || 0) - (from[n] || 0)) * far);
    return out;
  }
  function known(state) {
    if (!Object.prototype.hasOwnProperty.call(states, state)) throw new Error('loomState: there is no state "' + state + '". The states are ' + Object.keys(states).join(', ') + '.');
    return states[state];
  }
  function line(at) { return 'M' + at.slice(0, 2).join(' ') + 'C' + at.slice(2, 8).join(' ') + 'C' + at.slice(8, 14).join(' '); }

  function gaps(at) { return at[19] ? (TENTH - at[19]).toFixed(3) + ' ' + at[19].toFixed(3) : ''; }

  function of(state, size) {
    var its = known(state), at = its.at, wide = size || 20;
    /* The colours and the widths are styles, because the styles of a Mermaid drawing are stronger than an attribute. */
    return '<svg class="state" data-state="' + state + '" width="' + wide + '" height="' + wide + '" viewBox="0 0 24 24" stroke-linecap="round" stroke-linejoin="round" role="img" aria-label="' + its.says + '">'
      + '<circle cx="12" cy="12" r="10" style="fill:' + its.ground + ';stroke:' + its.ring + ';stroke-width:' + at[18] + (gaps(at) ? ';stroke-dasharray:' + gaps(at) : '') + '"/>'
      + '<path d="' + line(at) + '" style="fill:none;stroke:' + its.sign + ';stroke-width:' + at[14] + '"/>'
      + '<circle cx="' + at[15] + '" cy="' + at[16] + '" r="' + at[17] + '" style="fill:' + its.sign + ';stroke:none"/></svg>';
  }

  function named(its, word) { return word === undefined || word === null || word === '' ? its.says : String(word); }
  /* A word that is the name of the state says it already. With another one a screen reader also says the state. */
  function hush(svg, word) { if (word === known(svg.dataset.state).says) svg.setAttribute('aria-hidden', 'true'); else svg.removeAttribute('aria-hidden'); }

  function say(state, word, colour) {
    var its = known(state), says = named(its, word), text = says.replace(/&/g, '&amp;').replace(/</g, '&lt;');
    return '<span class="standing"' + (colour ? ' data-in="colour"' : '') + '>' + of(state, 18).replace(' role="img"', (says === its.says ? ' aria-hidden="true"' : '') + ' role="img"') + '<span>' + text + '</span></span>';
  }

  function write(svg, at) {
    var ring = svg.children[0], sign = svg.children[1], dot = svg.children[2];
    sign.setAttribute('d', line(at)); sign.style.strokeWidth = at[14];
    dot.setAttribute('cx', at[15]); dot.setAttribute('cy', at[16]); dot.setAttribute('r', at[17]);
    ring.style.strokeWidth = at[18]; ring.style.strokeDasharray = gaps(at);
  }

  function set(what, state, word) {
    var its = known(state), said = what.matches('.standing') ? what : null, svg = said ? said.querySelector('svg.state') : what, was = svg.dataset.state, turn = turns.get(svg);
    if (said) said.lastElementChild.textContent = named(its, word);
    if (was === state) { if (said) hush(svg, said.lastElementChild.textContent); return; }
    var from = turn ? turn.at : known(was).at, begun = performance.now(), parts = [].slice.call(svg.children);
    if (turn) cancelAnimationFrame(turn.next);
    svg.dataset.state = state; svg.setAttribute('aria-label', its.says);
    if (said) hush(svg, said.lastElementChild.textContent);
    /* The browser turns the colours, over the same time and in the same way as the shapes below. */
    function over(names) { return still.matches ? 'none' : names.map(function (name) { return name + ' ' + LASTS + 'ms cubic-bezier(.215,.61,.355,1)'; }).join(); }
    parts.forEach(function (part) { part.style.transition = over(['fill', 'stroke']); });
    if (said) said.style.transition = over(['color', 'background-color', 'border-color']);
    parts[0].style.fill = its.ground; parts[0].style.stroke = its.ring; parts[1].style.stroke = parts[2].style.fill = its.sign;
    turn = { at: from, next: 0 }; turns.set(svg, turn);
    (function step() {
      var gone = still.matches ? 1 : Math.min(1, (performance.now() - begun) / LASTS), far = 1 - Math.pow(1 - gone, 3);
      turn.at = gone < 1 ? between(from, its.at, far) : its.at;
      write(svg, turn.at);
      if (gone < 1) turn.next = requestAnimationFrame(step);
      else { turns.delete(svg); parts.concat(said || []).forEach(function (part) { part.style.transition = ''; }); }
    })();
  }

  /* The circle of each box that a Mermaid text marks with ":::done" and the like. */
  function mark(drawing) {
    var drawings = drawing.matches && drawing.matches('svg.mermaid') ? [drawing] : [].slice.call(drawing.querySelectorAll('svg.mermaid'));
    drawings.forEach(function (svg) {
      [].forEach.call(svg.querySelectorAll('.node,.cluster,.statediagram-cluster'), function (box) {
        var state = MARKS.filter(function (one) { return box.classList.contains(one); }).pop(), before = box.nextElementSibling;
        if (!state || before && before.matches('svg.state')) return;
        var its = box.getBBox(), here = box.getScreenCTM(), frame = box.querySelector('rect,polygon,path,circle,ellipse'), point = svg.createSVGPoint(), x, y, far = 0;
        if (!here || !its.width || !frame) return; /* It is not shown now. */
        /* On the upper right corner. A shape that has nothing there, such as a diamond, has it on its edge instead, where the way from the
           corner to its middle meets it. A round corner still counts as one: it is filled 4 px further in. */
        function filled(more) { point.x = x - more; point.y = y + more; return frame.isPointInFill(point); }
        function go(far) { x = its.x + its.width - 3 - far * (its.width / 2 - 3); y = its.y + 1 + far * (its.height / 2 - 1); }
        go(0);
        if (!filled(4)) while (far < 1 && !filled(0)) go(far += .02);
        if (far >= 1) go(0);
        /* It stands beside the box and not in it, because the frame of a table cuts off what lies outside. */
        var to = box.parentNode.getScreenCTM().inverse().multiply(here);
        box.insertAdjacentHTML('afterend', of(state).replace('<svg ', '<svg x="' + (x + to.e - 10) + '" y="' + (y + to.f - 10) + '" '));
        svg.style.overflow = 'visible'; /* A drawing without room at its edge would cut it. */
      });
    });
  }
  window.loomState = { of: of, say: say, set: set, mark: mark };
})();
