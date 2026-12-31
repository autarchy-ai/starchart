# 0026: Require an intermediary on import and call paths

Date: 2026-12-31.

Decision for [issue #210](https://github.com/autarchy-ai/starchart/issues/210).
This record extends [0014](0014-architecture-policy.md) and [0024](0024-combined-rule-selectors.md).
See the [detailed design](../../architecture/architecture-policy.md#required-intermediaries).

## Context

A service can have an approved route to storage through a facade.
It can also have a longer route that omits the facade.
A rule that forbids all reachability rejects both routes.

An import and a call are different relationships.
A service can import only the facade and call a method of a storage value that the facade returns.
A package can also import storage and never call it.

## Existing mechanisms

A source must use an intermediary if it cannot reach the target when the search stops at the intermediary.
`forbid_reachable` with `permit_packages` already makes this check for imports.
It reports each path that omits the permitted packages, with its sites, its rule and its fix.

No rule field makes this check for calls.
The [call query](../../architecture/semantic-evidence.md#call-queries) already finds direct calls, their sites and the unresolved uses of one build.

## Decision

Add one optional list, `forbid_call_paths`, to the rules of model version 3.
Each entry is a package pattern in the module.
The rule forbids a path of direct calls from a package in the scope to a function of a matching package.

`permit_packages` names the approved intermediaries for the import and call prohibitions of the rule.
Each search stops at them.
With more than one intermediary, a path through one of them is sufficient.

This rule requires the facade for the two relationships.

```yaml
- id: storage-through-facade
  description: The service must reach storage through the facade.
  scope:
    layers: [service]
    test_files: false
  forbid_reachable: [example.com/m/store/...]
  forbid_call_paths: [example.com/m/store/...]
  permit_packages: [example.com/m/facade]
  fix: Call the facade.
```

The checker examines each relationship independently.
An import path never supplies a step of a call path.
To check only one relationship, omit the other field.

### Incomplete evidence

The checker cannot follow a call through an interface or a function value.
It lists each such use that can hide a path, separate from the findings.

By default, this list does not change the exit status.
With `-fail-on-unresolved`, unresolved calls give status `1`.

A source file without type information that can hide a call stops the check with status `1`.

### Model version

[Decision 0001](0001-one-model-for-structure-and-checks.md#consequences) requires a new version for a format change.
Release 1.2.0 contains model version 2, so the new field needs version 3.

Version 3 accepts each version 2 field. Versions 1 and 2 stay unchanged and reject the new field.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| A `require_intermediary` object with targets and intermediaries | For imports, it gives the same result as `forbid_reachable` with `permit_packages`. The model then has two forms for one constraint. |
| Only the import relationship | An import path does not show which functions run. Issue #210 needs the two relationships. |
| Function names as targets or intermediaries | The approved boundary in the issue is a package. Package patterns use the existing validation. |
| A finding for each unresolved call | Each interface call, for example `err.Error()`, then stops CI. |
| No report of unresolved calls | A passing check then hides the limit of its evidence. |
| Possible targets from `cha`, `rta` or `vta` | They can report a path that the program never runs. The [semantic design](../../architecture/semantic-evidence.md#reason-for-typed-syntax) gives the comparison. |
| The new field in version 2 | A released version then has two formats. |

## Consequences

A model must change to version 3 before it uses the field.
With the two base inputs, the version change and each change of the field need a new design record.

A check that passes does not prove that no call reaches the target.
An import rule also cannot show a target that the program supplies through an interface.
Review the unresolved list for these uses.

A rule with this field can add many unresolved lines in code that uses many interfaces.
A smaller scope decreases their number.
