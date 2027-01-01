# Component moves

This design specifies the query `-propose` in [decision 0027](../docs/decisions/0027-component-moves.md).

[Component trial](component-trial.md) defines the two views, the direct findings and the unevaluated checks.
[Component comparison](component-comparison.md) defines the comparison and the cycles.
The [model](model.yaml) gives the component boundaries.

## Command interface

```text
starchart inspect -components -propose ID [-json | -select KIND:PATH:OWNER]
```

| Command | Standard output |
| --- | --- |
| `-propose api` | A report of all moves from the component `api` |
| `-propose api -select group:example.com/m/format:store` | The model with that move, in YAML |

The report gives the exact `-select` value of each move:

| Part | Value |
| --- | --- |
| `KIND` | `package` or `group` |
| `PATH` | The package, or the first package of the group in sorted order |
| `OWNER` | The ID of the new owner |

`PATH` obeys the [selector path rules](inspection.md#command-interface). No path and no component ID contains a colon.

These conditions are usage errors with status 2 before file access:

- `-propose` without `-components`, or `-select` without `-propose`.
- An empty component ID or an incorrect `-select` value.
- `-propose` with `-component`, `-base`, `-edge`, `-omit` or `-model`.
- `-select` with `-json`.

A complete report gives status 0, also when no move is useful.
The command reads `architecture/model.yaml` and changes no file.

## Components and interfaces

| Component | Responsibility |
| --- | --- |
| `command` | Reads the flags and the model. Writes the report, the proposed model or a diagnostic. |
| `code` | Finds, evaluates and selects the moves. |
| `model` | Replaces the package lists in the model document. |

| Function | Result |
| --- | --- |
| `code.ProposeMoves(ctx, dir, m, id)` | The report of all moves |
| `code.SelectMove(ctx, dir, m, document, id, move)` | The model document with one move |
| `model.ReplacePackages(document, components...)` | A document with the new `packages` lists of the given components |

| Existing part | Use |
| --- | --- |
| `Load` | Gives all packages of the module, also those outside the active build |
| `Inspect` | Gives the one production build of both views |
| `trialView` and `compareViews` | Measure and compare the two views |
| `Groups` of `ComponentCoupling` | Gives the connected groups |
| Denied imports of `checker` | Give the additional permissions with their sites |
| `edit` in `internal/model` | Keeps comments and field order, and refuses an alias |
| `Parse`, `Validate` and `SameStructure` | Verify the proposed model |

The components, layers and permissions of Starchart stay the same.
Only descriptions change in the model, so the change needs no design record.

## Moves

The packages of a move come from the component report of the current model.
Test support packages are thus not in a move.

1. Each package of the component is a move unit.
2. Each connected group with two or more packages is also a move unit.
3. Each unit with each other component is one move.

The command makes a copy of the model for each move and changes the `packages` lists of the two components.
Each pattern of the old owner has one of these results:

| Packages that match the pattern | Result |
| --- | --- |
| None of them moves | The old owner keeps the pattern |
| All of them move | Exact paths of those packages move to the new owner |
| Some of them move | Exact paths of all these packages replace the pattern. Each owner gets its own paths |

The matching packages come from `Load`, because a package can have only tests or files for another target.
Such a package keeps its owner when a pattern changes to exact paths.

### Rejected moves

The first applicable reason rejects the move:

| Reason | Condition |
| --- | --- |
| `different-layer` | The two components are in different layers. A component must be in one layer. |
| `empty-component` | The old owner keeps no package. |
| `isolated-layer` | The move needs a dependency between two components of an isolated layer. |

The other rules of `Validate` cannot fail, because the move changes no ID, permission or layer.
`-select` applies `Validate` to the result again.

## Evaluation

The first view is the build with the current model. The second view is the same build with the changed copy.
Each move thus uses the same packages, imports and sites.

### Additional permissions

`grants` has each missing permission with at least one import site that the current model does not already deny for that permission.
Each grant lists only those new sites.
This check reads all loaded packages of the module, including test files and other ports.

The field is `components.depends_on` or `components.modules`.
A move changes no directory, so it needs no new layer permission.

A grant is evidence and not an approval.
A grant can close a cycle in `depends_on`. Model validation rejects this cycle when a maintainer adds the grant.

### Useful moves

`useful` is true when each of these conditions is true:

- A cycle has the change `resolved` or `split`, or a `component-dependency` or `component-module` finding disappears.
- No cycle has the change `new` or `expanded`.
- No finding is new, including model-rule findings across all loaded files.
- `grants` is empty.
- No moved package loses a model rule that applied to it before the move.

This decision compares the count of each `(location, rule)` pair, so a second violation on the same line is new.
A single finding that only names a different owner is not new. The `findings` lists still show both texts.

The absence of a finding of a model rule does not make a move useful.
The import stays, so the finding can disappear only because the rule does not select the new owner.

## Report

`Scope`, `Edges`, `CycleChange`, `Change` and `Finding` are the types of the [trial report](component-trial.md#report).
All fields are mandatory. Empty lists are `[]`.

```text
Report   = {query: "component-moves", version: "1", scope: Scope, gaps: [string],
            testSupport: [string], component: string, unevaluated: [string],
            useful: integer, moves: [Move], rejected: [Rejected]}
Move     = {id: string, useful: bool, packages: [Owner], edges: Edges, cycles: [CycleChange],
            components: [Change], findings: {added: [Finding], removed: [Finding]}, grants: [Grant]}
Owner    = {package: string, from: string, to: string}
Rejected = {id: string, reason: string, fromLayer: string, toLayer: string, grants: [Grant]}
Grant    = {field: string, id: string, value: string, imports: [Import]}
Import   = {path: string, file: string, line: integer, test: bool}
```

`unevaluated` has the values of a [trial](component-trial.md#unevaluated-checks).
It also has `symbol rules`, `import path rules`, `call path rules` and `method rules`, in this order after `runtime behavior`.
The trial of a selected move applies these rules.

`useful` of the report is the number of useful moves.
`components` gives the package groups and the incoming and outgoing neighbors before and after the move.
`grants` of a rejected move is empty, except for the reason `isolated-layer`.

Moves and rejected moves are in the order of `id`. Grants are in the order of `field`, `id` and `value`.

```text
query "component-moves" version="1"
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=false
gaps []
testSupport <testSupport>
component <component>
unevaluated <unevaluated>
useful <useful>
move <id> useful=<useful>
finding added <location> <rule> <message> <fix>
finding removed <location> <rule> <message> <fix>
grant <field> <id> <value>
  import <path> at <file>:<line> test=<test>
rejected <id> reason=<reason> fromLayer=<fromLayer> toLayer=<toLayer>
```

The lines of the comparison, from `package reassigned` to `component`, come between `move` and `finding`.
The `grant` lines also follow `rejected`.

### Example

The component `api` owns `client`, `format` and `types`. It can use `store` and `queue`.

`client` imports `store` and `queue`. `types` imports `format`. `store` imports `types`.

`web` is in a different layer and imports `client`.

| Move | Result |
| --- | --- |
| `group:example.com/m/internal/format:store` | Useful. The cycle of `api` and `store` disappears, and also the finding of `store`. |
| `package:example.com/m/internal/types:store` | Not useful. `types` still imports `format` in `api`, so the cycle stays. |
| `package:example.com/m/internal/client:queue` | Not useful. The cycle disappears, but `queue` needs `store` and `web` needs `queue`. |
| `group:example.com/m/internal/format:web` | Rejected. `web` is in a different layer. |

## Selection

`-select` finds the move in the current build and evaluates it again.
It then changes the `packages` lists in the model document and keeps the other values and comments.

A comment on a replaced package entry disappears with that entry.

Before output, the result must pass `Parse` and `Validate`.
It must also have the [same structure](designs/0067-typed-model-comparison.md) as the evaluated copy.

The same inputs, build and Starchart version give the same bytes.
The model limit is 1 MiB, as in [model generation](model-generation.md#command-interface).

The proposed model does not contain the grants.
The ordinary check of that model thus reports each import that needs a grant, and each permission without a use.

## Failures

The first failure stops the command with status 1 and an empty standard output.
The errors of the [component report](inspection.md#failures) also apply.

| Condition | Message |
| --- | --- |
| Unknown component in `-propose` | `component not in model` |
| Missing build evidence or unread files | `current report is incomplete: <item>` |
| Model file larger than 1 MiB for `-select` | `model exceeds 1 MiB` |
| `-select` value that the current build does not give | `component move not found` |
| `-select` value of a rejected move | `component move is not permitted: <reason>` |
| Model with a YAML alias | `the model has a YAML alias: write its value in each location` |
| Proposed model fails `Parse` or `Validate` | `proposed model is invalid` |
| Result with a different structure | `proposed model differs from the evaluated move; run the command again` |

Each message in this table has the prefix `starchart inspect: `.
These messages contain no caller argument, file name or model data.
Model findings use the format of the ordinary check.

Cancellation gives `inspection canceled`. The command examines the context before each move.

A second run needs no recovery, because the command keeps no state.

## Cost

The number of moves is the number of units multiplied by the number of other components.
The reasons `different-layer` and `empty-component` reject a move before its measurement.

Each other move measures the loaded build one time. No move starts a load.

## Data flow and protection

```mermaid
flowchart LR
    Caller[Developer, agent or CI]
    subgraph Workspace[Workspace boundary]
        Current[(Current model)]
        Source[(Module files)]
    end
    subgraph Process[Starchart process]
        CLI[Command]
        Build[Package load and inspection]
        Moves[Move evaluation]
        Document[Model document]
        Validate[Model validation]
    end
    subgraph Toolchain[Go toolchain boundary]
        Go[Go driver and build tools]
    end
    Caller -->|Component ID and move| CLI
    Current -->|Model bytes| CLI
    CLI -->|Model bytes| Validate
    Validate -->|Valid model or findings| CLI
    CLI -->|Valid model and selection| Moves
    Source -->|Source files| Go
    Build -->|Package queries| Go
    Go -->|Packages, imports and sites| Build
    Build -->|Package paths and one build| Moves
    Moves -->|Changed package lists| Document
    Document -->|Proposed model bytes| Validate
    Validate -->|Valid proposed model| Moves
    Moves -->|Report or proposed model| CLI
    CLI -->|Report or model on stdout| Caller
    CLI -->|Diagnostic on stderr| Caller
```

The protected assets are the intent in the current model, the source files and the integrity of the report.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Caller: an argument adds a Go flag, a pattern or a file path | The path rules apply, and only the move search receives the value | A flag, a pattern and traversal give status 2 before file access |
| Caller: an old move applies to a changed build | The current build must give the move | An absent package or group gives status 1 |
| Evaluation: a wider policy looks like an improvement | Permissions stay the same, and `grants` lists each additional permission | A move that needs a permission has a finding and a grant, and the proposed model has no grant |
| Evaluation: an exception of a rule hides a violation | The absence of a rule finding does not make a move useful | A move into an excepted component is not useful |
| Evaluation: a move contradicts a layer | The layer checks reject the move, and `Validate` examines the result | A move to a different layer and a move in an isolated layer are rejected |
| Evaluation: a changed pattern removes an owner without a message | Exact paths come from all packages of the module | A package for another target keeps its owner |
| Workspace: the command changes a model or source | The rule `no-file-changes`, and copies of the model lists | The files and the input model are equal before and after success and failure |
| Workspace: an incomplete build or unread file hides a dependency or owner | The build evidence and loaded files must be complete | Each unknown build setting and any unread file stop the command |
| Document: the written model differs from the evaluated move | `Parse`, `Validate` and `SameStructure` before output | A changed document gives status 1 and no model |
| Output: names add terminal lines | JSON escaping of each field | A control character stays escaped |

These risks remain:

- A move can remove a package from a symbol, path or method rule that selects components. `unevaluated` names these checks, and a trial of the proposed model makes them.
- A group can have different packages after a source change and keep the same `id`. A trial of the proposed model shows the packages that move.
- Large modules can exhaust job resources, because the number of moves has no limit.
- A change to the source between the two loads can give mixed evidence. A stable checkout is necessary.
- Go can run build tools during a load. [Inspection](inspection.md#data-flow-and-protection) gives the limits.

The report and the proposed model disclose package names, file names and policy. The caller controls access to them.
