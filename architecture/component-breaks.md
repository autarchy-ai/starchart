# Import sets that break a component cycle

This design finds sets of package imports whose removal breaks one component cycle.
It applies the rules in [decision 0015](../docs/decisions/0015-refactoring.md).

[Component trial](component-trial.md) defines the two views, the direct findings and the unevaluated checks.
[Component comparison](component-comparison.md) defines a cycle and the return path search.

[Inspection](inspection.md) defines the build, the common streams and the help text.
The [model](model.yaml) gives the component boundaries.

## Command interface

```text
starchart inspect -components (-component ID | -edge FROM:TO) -breaks [-json]
```

| Selection | An option breaks the cycle when |
| --- | --- |
| `-component api` | No cycle contains `api` |
| `-edge api:store` | No cycle contains both `api` and `store` |

The second condition is `found=false` in a trial with the same `-edge`.

These conditions are usage errors with status 2 before file access:

- `-breaks` without `-components`, or without `-component` or `-edge`.
- `-breaks` with `-omit`, `-model` or `-base`.
- `-components` with `-tests` or another query, as before.

A complete report gives status 0, also when it has no cycle or no option.

The command writes only the report. It writes no project file and no model.

## Components and interfaces

| Component | Responsibility |
| --- | --- |
| `command` | Reads the flags and the model. Writes the report and diagnostics. |
| `code` | Loads the build once, searches the import sets and makes a trial of each option. |

`code.BreakComponents(ctx, dir, m, selection)` accepts the model and one component ID or one pair of component IDs.
It gives one report or an error category.

| Existing part | Use |
| --- | --- |
| `Inspect` | One load supplies all views |
| `omitImports` | Gives the dependencies that remain without one package pair |
| `breakSet.remaining` | Gives the dependencies that remain without a complete set of dependencies |
| `explainEdges` and `witnessCycle` | Find a shortest closed path through the selection |
| Trial of `tryComponents` | Gives the removed dependencies, the cycles and the findings of each option |

The trial and this query use the same first view, so the command measures the current build one time.

The dependencies between components and layers stay the same.
Only descriptions change in the model, so the change needs no design record.

## Search

### Closed path

The search needs one closed path through the selection.

- For `-component`, it is the shortest closed path that starts at the component.
  Between equal paths, the first dependency in report order applies.
- For `-edge`, it is a shortest path from the source to the target and a shortest path back.
  The two paths can share a dependency. The path shows it twice. Each set counts it once.

Without a closed path, the selection is in no cycle.
The search examines the empty set.
The report then has no omission and no option, `examined` is 1 and `complete` is true.

### One omission

For each package pair on the closed path, the report shows the result of its omission alone.
A pair outside this path cannot break the cycle alone, because the path stays.

If the cycle remains, `remaining` gives a closed path without the pair.
Each dependency on that path shows its first remaining package pair with all sites of that pair.

- The same dependency with a different package pair shows a second supporting import.
- A different dependency shows a second path.

### Candidate sets

A dependency disappears only when all its package pairs disappear.
A candidate is thus a set of component dependencies with all their package pairs.

1. Start with the empty set.
2. Take the first set in the order of [options](#order).
   Ignore a set that contains all dependencies of an option.
3. Find a closed path without the dependencies of the set.
4. If no closed path exists, the set is an option.
5. If a closed path exists, add one new set for each dependency on the path. The new set also contains that dependency.
6. Continue at step 2 until no set remains or a [bound](#bounds) applies.

The search has custom code because the Go standard library has no graph search.
It is a best-first search on a sorted list from the `slices` package.

### Order

The order of sets, and thus of options, is:

1. The number of package pairs.
2. The number of import sites.
3. The dependencies in report order.

The same files, model and build settings give the same report.

### Bounds

| Bound | Value | Reason |
| --- | --- | --- |
| Examined sets | 1000 | The number of sets can increase exponentially with the size of the cycle. |
| Options | 10 | Each option repeats the remaining cycles and findings. |

Each set taken from the list counts once, also when step 2 ignores it. Stop immediately at either bound.

The bounds are constants. They do not limit the size of a path or the list of single omissions. The report always gives both bounds and the number of examined sets.

`complete` is true when no set remains. The list then contains each option.

`complete` is false when a bound stops the search. Other options can then exist.

### What the order proves

In these statements, an option contains no unnecessary package pair.
They apply to one selection in one build with one model.

- Each set that breaks the cycle contains a dependency of each closed path.
  Step 5 adds a set for each dependency on one closed path.
  Thus, for each breaking set, the list always contains a part of that set or the search has an option in it.
- Each dependency has one or more package pairs, so a new set always comes after its source set in the order.
- The search takes the sets in order. Thus, no breaking set with fewer package pairs exists than in the first option.
- An option contains no smaller breaking set, because the search finds the smaller set first and step 2 ignores the larger one.
- If `complete` is true, the list contains each option for the same reasons.

The statement about the first option is also true when a bound stops the search after the first option.
If a bound stops the search before the first option, the report proves nothing about the number of package pairs.

A small number of package pairs gives no estimate of repair cost.
It does not show that a developer can remove the imports safely.

## Trial of an option

The command makes a [trial](component-trial.md) of each option with all its package pairs.
The report takes the removed dependencies, the remaining cycles and the changed findings from that trial.

For a component selection, remove `-component ID` and `-breaks` for the trial. For an edge selection, keep `-edge`.
Each component of the selected edge can stay in a different cycle.

To reproduce an option, give each of its package pairs to one `-omit` flag:

```text
starchart inspect -components -edge api:store -omit PATH:PATH -omit PATH:PATH
```

`cycles` gives all remaining cycles of the build, not only cycles of the selection.
A disjoint cycle thus stays in the report of each option.

## Report

`Scope`, `Edge`, `Pair`, `Cycle`, null values, escaping, order and line endings follow the [component report](inspection.md#output).
`Finding` and `unevaluated` follow the [component trial](component-trial.md#report).

All fields are mandatory. Empty lists are `[]`.

```text
Report    = {query: "component-breaks", version: "1", scope: Scope, gaps: [string],
             testSupport: [string], selection: Selection, unevaluated: [string], search: Search,
             findings: [Finding], path: [Edge], omissions: [Omission], options: [Option]}
Selection = {component: string?, from: string?, to: string?}
Search    = {examined: integer, limit: integer, optionLimit: integer, complete: bool}
Omission  = {omitted: Pair, breaks: bool, remaining: [Edge]}
Option    = {pairs: integer, sites: integer, remove: [Edge], cycles: [Cycle],
             findings: {added: [Finding], removed: [Finding]}}
```

`findings` of the report has all direct findings of the current build.
`findings` of an option has only the changes, as in a trial. All other findings stay.

`path` has the closed path of the current build. An empty list means that the selection is in no cycle.

`omissions` follows the order of `path` and then of its package pairs. Each pair occurs once.

`pairs` and `sites` count the package pairs and the import sites in `remove`.

```text
query "component-breaks" version="1"
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=false
gaps []
testSupport <testSupport>
selection component=<component> from=<from> to=<to>
unevaluated <unevaluated>
search examined=<examined> limit=<limit> optionLimit=<optionLimit> complete=<complete>
finding <location> <rule> <message> <fix>
selected <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
omission breaks=<breaks>
  import <from> <to>
    site <file>:<line>:<column>
remaining <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
option pairs=<pairs> sites=<sites>
remove <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
cycle <members>
path <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
finding added <location> <rule> <message> <fix>
finding removed <location> <rule> <message> <fix>
```

The `selected` lines give `path`. The `remaining` lines follow their `omission` line.
The `remove`, `cycle`, `path` and changed `finding` lines follow their `option` line.

### Example

Packages `client`, `jobs` and `types` are in component `api`.
`client` and `jobs` import `store`. `store` imports `types` and `queue`, and `queue` imports `types`.

| Omission | Remaining closed path | Reason |
| --- | --- | --- |
| `client` to `store` | `api`, `store`, `api` | `jobs` also imports `store`. |
| `jobs` to `store` | `api`, `store`, `api` | `client` also imports `store`. |
| `store` to `types` | `api`, `store`, `queue`, `api` | `queue` gives a second return path. |

With `-edge api:store` and one site for each import, the options have two package pairs each:

1. `client` to `store` and `jobs` to `store`.
2. `queue` to `types` and `store` to `types`.
3. `store` to `types` and `store` to `queue`.

## Failures

The first failure stops the command with status 1 and no report.
The messages and their order are the same as for a [component trial](component-trial.md#failures) without a second model.

An unknown ID in `-component` gives `component not in model`.
Cancellation gives `inspection canceled` at each stage, also during the search.

## Data flow and protection

```mermaid
flowchart LR
    Caller[Developer, agent or CI]
    subgraph Workspace[Workspace boundary]
        Model[(Current model)]
        Source[(Module files)]
    end
    subgraph Process[Starchart process]
        CLI[Command]
        Validate[Model validation]
        Load[Production inspection]
        Search[Bounded search]
        Trial[Component trial]
    end
    Go[Go toolchain]
    Caller -->|Flags and component IDs| CLI
    Model -->|YAML| Validate
    Validate -->|Valid model or an error| CLI
    CLI -->|Model and selection| Search
    Source -->|Source| Load
    Load -->|Package query| Go
    Go -->|Build evidence| Load
    Load -->|Inventory and gaps| Search
    Search -->|Package pairs of each option| Trial
    Trial -->|Cycles and findings of each option| Search
    Search -->|Report or an error| CLI
    CLI -->|Report on stdout| Caller
    CLI -->|Diagnostics on stderr| Caller
```

The protected assets are the project files, the ordinary check result, the integrity of the report and the resources of the job.
The flags, the model and the source files cross a trust boundary.
The query adds no file input, no network access and no process.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Too many trials exhaust the job | Constant bounds and cancellation checks | A dense graph stops at each bound with `complete=false`, and a canceled context gives no report |
| A bounded search looks complete | `complete` and both bounds are in each report | A stopped search never gives `complete=true` |
| An incomplete build hides a path | Complete build evidence before the search | Each null scope field and a gap stop the command |
| A stale or unknown selection looks acyclic | The component must be in the model, and the dependency of `-edge` must be in the build | An unknown ID and an absent dependency stop the command |
| An option differs from its trial | The report takes the results from the trial | A trial with the pairs of each option gives the same cycles and findings |
| The query changes a view or a file | Each omission copies its lists, and the command writes only its streams | The inventory, the model and the files stay equal after success and failure |
| Model or source names add terminal lines | JSON fields and fixed messages | Control characters stay escaped |

The report discloses package names, file names, ownership and rule text, so the caller must protect it.
Go can run build tools during the load. The [inspection design](inspection.md#data-flow-and-protection) gives those risks.
