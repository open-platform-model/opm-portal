## Why

`spec.prune` of a package no longer says alone whether the controller deletes the package's objects.
The controller gets an annotation, `opmodel.dev/prune`, on a namespace, and a launch parameter,
`--default-prune`, and it reports in `status.prune` which value counts and what decided it. The
portal shows only `spec.prune`, so it can read "on" for a package whose objects stay.

Part of https://github.com/open-platform-model/.github/issues/62

## What Changes

- The read API of a package, in its document and in list items, gains `effectivePrune` with `value`
  and `from`, taken from `status.prune`. It is absent when the controller reports none, as an older
  one does.
- The page of a package shows the value that counts and what decided it, and what the package itself
  says when that differs. "Prune" gets an explanation. Without a report the page shows `spec.prune`
  as before.
- `prune` keeps its meaning: `spec.prune` as written.

SemVer: MINOR. A new optional field. On the 0.x line it ships as `feat(ui)`.

Not covered: instances, and the message that the controller adds when the annotation has a value that
is not allowed.

## User stories

- As a platform operator, I want the page of a package to say whether its objects are deleted with
  it and what decided that, so that I am not surprised when I delete it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `read-model`: package views carry the reported prune decision.
- `read-api`: packages carry `effectivePrune`.
- `web-ui`: the identity card of a package names the value that counts and what decided it.

## Impact

- Packages: `api/v1alpha1`, `internal/readmodel`, `internal/api`, `internal/ui`, and `openapi/`.
- Pages: the page of a package. Docs: the read-API reference page.
- Principle V: the change reads no new kind and reads as no new identity. `status.prune` stands on
  the ModulePackage, which the portal reads already.
- Portal decisions: implements portal:D2:R2. None changes.

## Enhancement

None.
