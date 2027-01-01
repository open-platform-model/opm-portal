## Why

Whoever looks after an OPM cluster opens the portal and has to search for what is wrong, behind
words such as "Applied | Applied". The first page describes the Platform and not the apps, and the
look is one of its own. The portal shall say on its first page what is wrong and in which words, and
look like a relative of Loom, whose design system it takes as it is, in the theme Graphite.

## What Changes

The change is one pull request with six sections. Each ends green. Until the last one, a page that
is not rebuilt yet keeps the old frame and the old stylesheet.

- **The frame and Installed.** A side at the left with the pages, the cluster and the reader, and a
  bar at the lower edge on the phone, take the place of the sticky header. Installed becomes a table
  with the states Controller and Health as circles with words, filters by one field State, and what
  is wrong first.
- **The page of an app.** Its two states, a sentence in words when something is wrong, a tree of what
  it is made of, and the details of an object at the right.
- **The graph** in columns by level, with components that fold.
- **Events, Logs, Conditions and Provider** of an app, and pages for providers and catalogs, with a
  list "Used by" and links to the documentation.
- **Home** in place of the Platform page. Every old address leads to its new place.
- **The gaps of the first version:** packages follow live, events of Pods too, reasons that the
  controller learned since. The old look leaves the code.

Affected: `internal/ui`, later also `internal/graph`, `internal/health`, `internal/stream`,
`internal/api`, `api/v1alpha1` (new optional fields only) and a new `internal/catalogs`.

Decisions: portal:D19 (the flat look) is replaced, and the grouping rule portal:D4:R5 changes.
portal:D3 (applied and health apart), portal:D7, portal:D14 and portal:D17 hold as they are. The
part of portal:D18 that names a sticky header gives way to the side. `docs/DESIGN.md` says so in the
last section.

No new kind of object is read and no other identity is used, so Principle V is not touched.

SemVer: MINOR. The read API only grows. On the 0.x line it ships as `feat(ui)`.

## User stories

- As a platform operator, I want the first page to name what is wrong, so that I start there.
- As a platform operator, I want every state as a circle with a word, so that I read a list at a glance.
- As a platform operator, I want to go from a catalog or provider to the apps that use it, so that I
  know whom a change reaches.
- As a reader on the phone, I want every page to fit, so that I can look from anywhere.

## Capabilities

### New Capabilities

- `catalog-contents`: what the portal knows of the catalogs of OPM, and how that is kept up to date.

### Modified Capabilities

- `web-ui`: the frame, Installed and its filters, the page of an app, and the pages for providers and catalogs.
- `read-api`: a short title for a known reason, and the document of the app itself, and one wait for a cluster that does not answer.

## Enhancement

None.
