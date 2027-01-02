## Why

OPM is getting a way back to an earlier version of an app
(https://github.com/open-platform-model/.github/issues/60). For it, a ModuleInstance will record
the versions that ran before in `status.revisions`, and each entry holds that version's settings in
plain text. The portal hides `spec.values`, but it does not know this list, so its YAML view would
show old settings, passwords included. A portal that runs in a cluster would show them to people who
may not read the ModuleInstance. The portal has to hide them before anything writes the list.

## What Changes

- The YAML view and the `object` resources of the read API leave out `status.revisions[].values` of
  a ModuleInstance, as they leave out `spec.values`. The other fields of an entry stay.
- The cluster capture and the dump of a failed e2e run leave them out too, and the capture check
  refuses a capture that holds them.
- The security page, the read API reference and the OpenAPI descriptions say so.

What does not change: the portal shows no list of earlier versions, and no document gets a new
field. A cluster that records no `status.revisions` looks the same as before.

SemVer: PATCH, `fix(readmodel)`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `read-model`: held and returned objects carry no settings of earlier versions.
- `read-api`: no document carries them.
- `web-ui`: the YAML view shows none.
- `portal-docs`: the security page says so.
- `kind-e2e-environment`: captures and dumps hold none, and the capture check refuses them.

## Impact

- Packages: `internal/readmodel`. The scripts under `test/e2e/`.
- API: no path, field or type changes. The descriptions in `openapi/` name the field.
- Principle V: the change reads nothing new. It withholds more.
- Portal decisions: portal:D8 gains requirement R7.
