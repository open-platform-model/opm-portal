## Why

`spec.prune` of a package or an instance no longer says alone whether the controller deletes its objects.
The controller gets an annotation, `opmodel.dev/prune`, on a namespace, and a launch parameter,
`--default-prune`, and it reports in `status.prune` which value counts and what decided it. The
portal shows only `spec.prune` of a package, so it can read "on" for a package whose objects stay, and
it shows nothing for an instance.

Part of https://github.com/open-platform-model/.github/issues/62

## What Changes

- The read API of a package and of an instance, in the document and in list items, gains
  `effectivePrune` with `value`, `from` and `message`, taken from `status.prune`. It is absent when the
  controller reports none, as an older one does, and for an instance that the CLI owns.
- An instance also gains `prune`: `spec.prune` as written.
- The page of a package shows the value that counts and what decided it, and what the package itself
  says when that differs. "Prune" gets an explanation. Without a report the page shows `spec.prune`
  as before.
- The page of an instance shows the same line when the controller reports a decision, and no line
  otherwise.
- When the annotation has a value that is not allowed, both pages show the controller's message about
  it below the line. In-cluster no document carries that message.
- `prune` keeps its meaning: `spec.prune` as written.

SemVer: MINOR. New optional fields. On the 0.x line it ships as `feat(ui)`.

## User stories

- As a platform operator, I want the page of an app to say whether its objects are deleted with
  it and what decided that, so that I am not surprised when I delete it.
- As a platform operator, I want the page to name a typing error in the annotation, so that I can
  correct it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `read-model`: package and instance views carry the reported prune decision.
- `read-api`: packages and instances carry `effectivePrune`.
- `web-ui`: the identity card names the value that counts and what decided it.

## Impact

- Packages: `api/v1alpha1`, `internal/readmodel`, `internal/api`, `internal/ui`, and `openapi/`.
- Pages: the page of a package and the page of an instance. Docs: the read-API reference page.
- Principle V: the change reads no new kind and reads as no new identity. `status.prune` stands on
  the ModulePackage and the ModuleInstance, which the portal reads already. The message is text of the
  controller, so in-cluster mode omits it, also from the raw object (portal:D8:R5).
- Portal decisions: implements portal:D2:R2. None changes.

## Enhancement

None.
