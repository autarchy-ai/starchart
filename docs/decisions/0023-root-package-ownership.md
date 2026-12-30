# 0023: Let a layer own the package at the module root

Date: 2026-12-28.

Decision for [issue #202](https://github.com/autarchy-ai/starchart/issues/202).
This record replaces the rule for the root package in [0012](0012-architecture-discovery.md).

## Context

A Go library can have its [main package at the module root](https://go.dev/doc/modules/layout).
Each component package must be in a layer, but both schemas rejected the module root as a layer directory.
Thus the root package had no owner, and component reports and trials stopped.

A layer owns its directory and all directories below it.
With this rule, a layer at the root owns the full module and overlaps each other layer.

## Decision

In model version 2, a layer can have the directory `.`.
This layer owns only the package at the module root.
A component owns that package with its exact import path.

```yaml
layers:
  - id: root
    directory: .
    description: The public package.
    uses: [store]
    external: []
components:
  - id: library
    containers: [program]
    description: The public package.
    packages: [example.com/m]
    depends_on: [store]
```

### Child directories

The layer `.` does not own a child directory and does not overlap a different layer.
A package in a child directory needs its own layer.

The pattern `example.com/m/...` matches packages in more than one layer directory.
A component cannot use it, as before.
All packages of a component must be in one layer, so a component cannot own the root package and a child package.

### Model version

[Decision 0001](0001-one-model-for-structure-and-checks.md#consequences) requires a new version for a format change.
No release contains model version 2, so the new value becomes part of that version.
Version 1 stays unchanged and rejects the value.

### Ownership candidates

The root package gets a candidate with the directory `.`, as other packages do.
Without a model, the version 2 rules apply to each candidate, because only that version accepts the directory `.`.

### Design records

A new layer or component is a structural change.
The change from version 1 to version 2 is also a structural change.
With both base inputs, the change needs a new design record.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| A Boolean field for the root package | It gives a layer two fields for one location. Each consumer then needs a special case. |
| An empty `directory` | An empty value looks like an error. |
| A layer `.` that owns each directory without a layer | A new directory then gets an owner without a review. |
| A component owner without a layer | The layer rules then do not apply to the imports of the root package. |
| The value `.` in version 1 | It changes a released format without a new version. |

## Consequences

A version 1 model must change to version 2 before it can own the root package.
A valid model of each version keeps its meaning.

With a version 1 model, `inspect -suggest` now reports a `missing-layer` gap and an `invalid-directory` unresolved item for the root package instead of `root-package`.
Without a model, a package path that only version 2 accepts is now in a candidate and not in the unresolved list.
