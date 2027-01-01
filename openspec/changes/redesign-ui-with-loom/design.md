## Context

The pages are HTML from `html/template`, swapped by htmx, with one page script and one stylesheet.
There is no build step, and the page policy allows files from the portal only and no inline style.
Loom's design system is one stylesheet, `loom.css`, with a script that draws the circles of a state.

## Goals / Non-Goals

**Goals:** the look and the parts of Loom, unchanged; pages that say what is wrong; everything that
the portal shows today can still be found.

**Non-Goals:** sign-in, an in-cluster mode, a marketplace, writing to the cluster, other themes than
Graphite, a client framework.

## Decisions

### The files of Loom are copies

`internal/ui/static/vendor/loom/` holds `loom.css`, its letters and the icons in use, and
`CHECKSUMS` beside them names the commit of loom-design and the SHA-256 of each. Nobody edits them.
What the portal adds stands in `static/portal.css`, which names colours only by the variables of
`loom.css`. Alternative: a link to the published file. The portal has to work without the internet.

### The server draws the circles

Loom's `state.js` writes colours into style attributes, which the page policy forbids. So
`circle(state, size)` in `internal/ui` draws the same shapes with attributes and without a colour,
and `portal.css` gives the colours by `data-state`. A copy of `state.js` under `testdata/loom/`
holds the shapes in a test.

### Two frames while the change is built

A page that is rebuilt uses the template `layout`, `loom.css` and `portal.css`. Any other uses
`layout-old` and `old.css`. A boosted link from one frame to the other gets `HX-Redirect`, so the
browser loads the page whole. The last section removes the old frame.

### One group for each app

Each app is in the first group that fits: something is wrong, not known, on its way, suspended, all
is well. The function that decides this is the one source for the order of Installed, its filter
State and the counts of Home.

| Group | When |
| --- | --- |
| wrong | Controller is Failed or Stalled, Health is Degraded or Missing, or a claim is refused |
| unknown | Controller or Health is unknown, or a claim that the reader may not read or whose verdict is unknown |
| working | Controller is Reconciling, Health is Progressing, or a claim is pending |
| suspended | Controller is Suspended |
| fine | everything else |

### The filter State

One field takes the place of the two fields Applied and Health. Its values are the five groups, then
the words of each state with the name of the state before them: `state=wrong`,
`state=controller:Failed`, `state=health:Degraded`. The parameters `applied`, `health` and
`provider` of old links still filter. They have no field, so each shows as a chip that can be removed.

### The order of the list stays while the page is open

The server puts what is wrong first. A live refresh would let a row jump away under the pointer, so
the page script puts the rows of a fresh render into the order that is on the screen. A row that is
new comes at the place that the server gave it.

### Names in the markup

What tests and the page script hold on to:

- `.shell` with `nav.side#nav`, `.main` with `#region-banner` before `main#main`, and
  `nav.bar#nav-bar` for the phone. `html` has `data-theme="graphite"` and, once a mode is chosen,
  `data-mode`.
- `details#cluster-menu` and `details#you-menu` in the side, each with a `.menu`. The choice of the
  mode is three buttons with `data-theme-choice` (`light`, `dark`, `system`) in the second.
- A circle is `svg.state[data-state]` with `role="img"` and a name, or `aria-hidden` when its word
  stands beside it in a `.standing`. The states are `done`, `work`, `stopped`, `error`, `unknown`.
- A state on a page is `.stated[data-axis]` (`controller`, `health` or `claim`) with the name of the
  axis in `.axis`, and a `.standing`.
- Installed: `#list` with a `tbody[data-keep-order]` whose rows have `data-key="<kind>/<namespace>/<name>"`
  and `data-group`. The count is `#shown.shown` in the head of the page. The fields that are used
  less are `.more-fields` after `details#more-filters`, which is open when one of them is set.

- The page of an app: `header.head#owner-head` with `a.back`, `h1`, and the states in `.end`. The tabs
  are `nav.tabs` with links, the open one `aria-current="page"`. The Overview has `#trouble` with one
  `article.trouble[data-by]` (`controller`, `health` or `claim`) for each thing that is wrong, `#tree`
  with `ul.tree > li[data-node]`, `#about` and `#history`. Each follows live by `data-follow`.
- The details are `aside.panel#details[data-node]` inside `main`, with `a#details-close` and `nav.tabs`.
  Its tab stands in the address as `view` (`about`, `events`, `yaml`).

### The tree is drawn from the graph

The tree of the Overview and the graph show the same things, so the tree is made from the graph document:
its nodes, its edges and its groups. What opens in one is `expand` in the address, and opens in the other.
Alternative: a second walk over the inventory, as the Resources tab has. It would fold by rules of its
own, and the two would come apart.

### The app itself has a YAML view

The details of the app itself show its document, which the `object` read refused until now, although the
events of one object already accept the owner. It is the same document that the reader sees with `kubectl`,
without `spec.values`, under the same two reviews as any other object.

### The old tabs stay in the old frame for now

The Overview is a page of its own in the new frame. The tabs Graph, Resources, Events, Logs, YAML and
Provider keep the old frame until the sections that rebuild them. Every tab links to every other.

### What is wrong comes from one function

`troubles(app)` in `internal/ui` gives, for one app, what is wrong: the sentence or the reason, the
message, and the object to show. The page of the app shows all of them, and Home shows the first.

## Research & Decisions

### Where the look is settled

**Context**: The owner chose the look from mocks in several rounds.
**Decision**: The mock decides the look and the words, and the plan of the work decides where the two
differ. Both belong to the design work of 2026-12-31.

## Risks / Trade-offs

- [The pull request is large] → six sections, each green, and a pause after the second when it grows
  too large to review.
- [Two frames at once] → only on the branch. The last section fails when the old one is still there.
- [The words hide the word of the cluster] → each word has the value of the cluster as its title.
