## Context

`stripWithheld` in `internal/readmodel` removes what the portal never serves. Every object the read
model holds passes it, and so does the one object it reads on demand for a YAML view. The
`Object` document is the only one that carries a raw object, and it takes it from there. The capture
and dump scripts under `test/e2e/` repeat the rule in `yq`.

An entry of `status.revisions` holds a revision number, the module's path and version, `values`,
times, a render digest and notes on how the version can be restored. Only `values` holds settings.

## Decisions

**Remove the settings, keep the entry.** The rest of an entry says which version ran when, and holds
no setting. Removing the whole list would hide a fact that `spec.values` does not hide today either:
which module version runs. Rejected: removing `status.revisions` whole.

**Remove what has another form.** When `status.revisions` is not a list, or an entry is not an
object, the portal cannot tell where the settings are, so it removes that part whole. The capture
and dump scripts remove only `values`: they run on the fixture cluster, whose
CustomResourceDefinition will declare a list of objects and so refuse another form.

**One rule for ModuleInstance and ModulePackage.** Only a ModuleInstance gets the list. The rule for
`spec.values` covers both kinds already, and one rule for both cannot fall behind.

**The list in its place, no search for `values` at any depth.** A field named `values` elsewhere can
be harmless, and objects of other kinds must stay as `kubectl` shows them.

## Risks

- The controller could name the field in another way when it is released. Then nothing is hidden.
  Mitigation: the portal's release waits until the names are final.
