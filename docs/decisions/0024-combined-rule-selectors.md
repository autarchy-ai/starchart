# 0024: Combine source selectors and permitted packages in a rule

Date: 2026-12-28.

Decision for [issue #209](https://github.com/autarchy-ai/starchart/issues/209).
This record extends the rule form in [0014](0014-architecture-policy.md).
See the [detailed design](../../architecture/architecture-policy.md#source-selection).

## Context

A rule selects its sources by layer only.
It can exclude a component, but it cannot select one.

A rule also has no form for an approved boundary.
A prohibition of `example.com/m/storage/...` includes the public package `example.com/m/storage/api`.
A path rule also reports each path that goes through that public package.

## Existing mechanisms

| Mechanism | Limit for this need |
| --- | --- |
| `uses` of a layer | It permits or prohibits a full layer. It has no API uses. |
| `depends_on` of a component | It can separate two storage components, but not two packages of one component. It has no paths and no API uses. |
| `scope.layers` of a rule | It cannot select two components of a layer. |
| `except_components` of a rule | To select two components, it must exclude each other component, also each new one. It excludes production and test files together. |
| `forbid_imports` and `forbid_reachable` | A list of the private packages omits each new private package. |
| `forbid_symbols` and `forbid_methods` | They identify exact names, so they need no change. |

The rule form, its evaluator, its evidence and its findings already do the remaining work.

## Decision

Extend the rule of model version 2 with five optional lists.

| Field | Effect |
| --- | --- |
| `scope.components` | The rule applies only to packages of these components. |
| `scope.packages` | The rule applies only to packages that match these patterns. |
| `except_packages` | The rule does not apply to packages that match these patterns. |
| `except_test_components` | The rule does not apply to the test files and test support packages of these components. |
| `permit_packages` | The import and path prohibitions of the rule do not include these packages. A path stops at them. |

`scope.layers` is optional in version 2. A scope needs one or more of the three selector lists.

This rule permits two components to use only a public storage API.

```yaml
- id: storage-boundary
  description: The order and billing services use storage only through its public API.
  scope:
    components: [orders, billing]
    test_files: false
  forbid_imports: [example.com/m/storage/...]
  forbid_reachable: [example.com/m/storage/...]
  permit_packages: [example.com/m/storage/api]
  forbid_methods:
    - package: example.com/m/storage/api
      receiver: Client
      method: Purge
  fix: Use a permitted operation of the public storage API.
```

### Combination of conditions

- **Any:** one entry of a selector list is sufficient.
- **All:** a package must meet each selector list that the scope contains.
- **Exclusion:** one matching exception is sufficient to exclude the package from that rule.

A layer is one directory, and a component is a list of package patterns.
Thus `scope.packages` can also express an alternative between a layer and a component.
No nested expression is necessary.

To exclude a layer, omit it from `scope.layers` or give its directory pattern in `except_packages`.

### Permitted uses

A rule permits each import, path and API use that it does not prohibit.
`permit_packages` limits a prohibition of a package pattern.

The API prohibitions contain exact names, so a permission has nothing to remove from them.
To permit an API use only for an approved group, prohibit it in a wider scope and exclude that group.

A permission has an effect only in its own rule.
It does not replace an entry in `uses`, `depends_on` or `external`.

### More than one rule

The checker applies each matching rule independently, and all of them must pass.
Each broken rule gives its own finding with its own ID.
The order of the rules has no effect.

An exception or a permission in one rule does not change a different rule.

### Validation

The checker rejects a rule that cannot have its stated effect before it loads a package.
The [design](../../architecture/architecture-policy.md#contradictions) gives the conditions.

### Model version

[Decision 0001](0001-one-model-for-structure-and-checks.md#consequences) requires a new version for a format change.
No release contains model version 2, so the new fields become part of that version.
Version 1 stays unchanged and rejects the fields.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| Nested `all`, `any` and `not` expressions | They need a recursive schema, a new evaluator and a larger analysis of contradictions. The flat lists meet the need. A more complex selection can use two rules. |
| Package patterns only | A copy of the component packages in each rule becomes incorrect when a component changes. |
| `allow` lists that prohibit each other import | Each rule must then list the standard library and each dependency. |
| The longest match of [depguard](https://github.com/OpenPeeDeeP/depguard) between permitted and prohibited entries | The result depends on the length of a path. A permission with a clear priority is easier to review. |
| Predicates in code, as in [ArchUnit](https://www.archunit.org/userguide/html/000_Index.html) | The model must not contain executable policy code. |
| CEL or OPA | [Decision 0014](0014-architecture-policy.md#alternatives-and-consequences) gives the reasons. |

## Consequences

A version 1 model must change to version 2 before it uses the fields.
Each version 1 model keeps its meaning.

A version 2 rule that always excludes an entry of its scope is now a model finding.
Version 1 continues to accept such a rule.

A change of a selector, an exception or a permission is a structural change.
With both base inputs, it needs a new design record.
