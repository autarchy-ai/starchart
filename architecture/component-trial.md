# Component trial of an import removal or an ownership change

This design tries one change on a production build in memory.
It applies the rules in [decision 0015](../docs/decisions/0015-refactoring.md) and [decision 0029](../docs/decisions/0029-rules-in-a-trial.md).

[Component comparison](component-comparison.md) defines the comparison, the edge query and the return path search.
[Inspection](inspection.md) defines the build, the common streams and the help text.

The [rule design](architecture-policy.md) defines the path, call and method evidence.

[Component moves](component-moves.md) uses the two views to find and compare ownership changes.
The [model](model.yaml) gives the component boundaries.

## Command interface

```text
starchart inspect -components [-edge FROM:TO] (-omit PATH:PATH | -model path) [-json]
```

| Command | Result |
| --- | --- |
| `starchart inspect -components -edge api:store` | The import sites of the selected cycle, without a trial |
| `starchart inspect -components -edge api:store -omit example.com/m/a:example.com/m/b` | The same build without the imports of the second package in the first package |
| `starchart inspect -components -edge api:store -model proposed.yaml` | The same build with the owners and permissions of a second model |

`-omit` or `-model` selects a trial. `-edge` is optional and selects a cycle.
The first component ID of `-edge` is the source of the dependency.

A colon separates the two package paths of `-omit`. Each path obeys the [selector path rules](inspection.md#command-interface).
`-model` obeys the path rules of [model input](inspection.md#model-input).

These conditions are usage errors with status 2 before file access:

- An incorrect package path, model path or `-edge` value.
- `-omit` without `-components`.
- `-omit` with `-model`.
- `-omit` or `-model` with `-component`, `-base` or `-reject-new-cycles`.
- `-components` with `-tests` or another query, as before.

A complete comparison gives status 0, also when it shows a new cycle or a new finding.
The command writes only the report. It writes no project file and no model.

## Components and interfaces

| Component | Responsibility |
| --- | --- |
| `command` | Reads the flags and the two models. Writes the report and diagnostics. |
| `code` | Loads the build once, makes the second view and compares the two views. |

`code.TryComponents(ctx, dir, m, trial)` accepts the current model and one trial.
The trial has the optional component IDs, and a package pair or a valid second model with its name.
The function gives one report or an error category.

| Existing part | Use |
| --- | --- |
| `loadInspection` | One load supplies both views, with the types, the import sites and the calls |
| `measureComponents` | Measures each view with its model |
| `compareComponentReports` | Compares the views and checks that the evidence is complete |
| Return path search of `explainEdges` | Finds the paths of the selected cycle in each view |
| `checker.checkPackage` | Gives the direct findings of each view |
| `activeChecker` | Gives the path, call and method findings of each view, as in the ordinary check |
| `scanFileSymbolRefs` | Gives the symbol uses of the build, as in the ordinary check |
| `confinedModel` | Reads and validates the second model |

The dependencies between components and layers stay the same.
Only descriptions change in the model, so the change needs no design record.

## Two views

The first view is the inventory with the current model.
The second view differs in one input.

- For `-omit`, a copy of the inventory has no import of the target package in the source package.
  All sites of the pair are absent from the copy. The model stays the same.
- For `-model`, the inventory stays the same and the second model replaces the current model.

The first view never changes, because the omission copies each list that it shortens.

An omission hides the import also from the import path search.
It changes no symbol use, no method use and no call, because these facts come from the source.

The pair must be a direct import between two packages of the module in the production build.
It can join two packages of one component, or include a test support package.
The component comparison excludes both cases from `edges`, but a direct finding can still change.

### Stale and incomplete input

The report uses the current files only. No saved report is an input.
A selection from an earlier build is stale when the current build does not contain it.

| Input | Control |
| --- | --- |
| `-edge` | The dependency must exist in the first view. |
| `-omit` | The import must exist in the first view. |
| Second model, structure | The schema and semantic checks must give no finding. |
| Second model, scope | The version, the module and the test support patterns must equal the values in the current model. |
| Second model, owners | Each production package outside test support must have a component. |
| Build evidence | No scope field is null and `gaps` is empty, as in a [comparison](component-comparison.md#completeness). |

A second model can name a package that the production build does not contain.
That package can have only tests or files for another target.
The report thus lists this check as unevaluated and does not refuse the model.

## Comparison

The report has these parts:

1. The [component comparison](component-comparison.md#comparison) from the first view to the second view.
2. The changed support of each dependency that both views contain.
3. The selected cycle in each view.
4. The changed permissions and restrictions.
5. The observed uses of a prohibited API that the trial affects.
6. The changed findings, which are the effect of the assumption.
7. The uncertain checks.

### Changed support

A dependency can stay in both views while different package imports support it.
`support` has each such dependency with its added and removed package pairs.
A pair with a changed owner can leave one dependency and join a different one, without a change of an import.

### Selected cycle

The selected cycle joins the two components of `-edge`.
For each view, the search finds a shortest path from the source to the target and a shortest path back.

`found` is true only when both paths exist. The two paths are then the witness.

`sites` is the number of different import sites on the two paths. It gives no estimate of repair cost.

In the first view, the forward path is the selected edge.
In the second view, a longer forward path shows an alternate path after the edge disappears.

A result without a witness applies only to these two components.
`cycles` in the comparison shows the changes of all cycles.
Without `-edge`, `cycle` is null.

### Permissions and restrictions

The report compares the policy of the two models as two sets of entries.
A permission permits a dependency. A restriction forbids a dependency, or applies a rule to more code.

| Change | Effect on the policy |
| --- | --- |
| Added permission, removed restriction | Wider |
| Removed permission, added restriction | Narrower |

Each entry has the name of the model field, the ID of its layer, component or rule, and one value.

| Permission `field` | `id` | `value` |
| --- | --- | --- |
| `layers.directory` | Layer | Directory |
| `layers.uses` | Layer | Layer ID |
| `layers.external` | Layer | Path |
| `components.depends_on` | Component | Component ID |
| `components.modules` | Component | Module path |
| `test_modules` | Empty | Module path |
| `rules.except_components`, for a rule in both models | Rule | Component ID |
| `rules.except_test_components`, for a rule in both models | Rule | Component ID |
| `rules.except_packages`, for a rule in both models | Rule | Pattern |
| `rules.permit_packages`, for a rule in both models | Rule | Pattern |

| Restriction `field` | `id` | `value` |
| --- | --- | --- |
| `layers.isolated` | Layer | `true` |
| `rules.scope.layers` | Rule | Layer ID or `*` |
| `rules.scope.components` | Rule | Component ID or `*` |
| `rules.scope.packages` | Rule | Pattern or `*` |
| `rules.scope.test_files` | Rule | `true` |
| `rules.forbid_imports` | Rule | Pattern |
| `rules.forbid_symbols` | Rule | Symbol |
| `rules.forbid_reachable` | Rule | Pattern |
| `rules.forbid_call_paths` | Rule | Pattern |
| `rules.forbid_methods` | Rule | Method |
| `rules.except_components`, for a rule in one model | Rule | Component ID |
| `rules.except_test_components`, for a rule in one model | Rule | Component ID |
| `rules.except_packages`, for a rule in one model | Rule | Pattern |
| `rules.permit_packages`, for a rule in one model | Rule | Pattern |

A `false` value restricts nothing, so it has no entry.

A scope without a selector list applies to each value of that selector.
If only one of the two models has the list for a rule, the other model gives the value `*`.
Thus a new list in a scope shows as a removed `*` restriction and the restrictions that replace it.

A layer directory permits packages in that directory and below it, except `.`, which permits only the root package.
A directory change can thus move packages to other permissions.

An exception permits nothing without its rule.
When only one model has a rule ID, all entries of that rule are restrictions, with its exceptions and permitted packages.
Read these entries as one unit: the exceptions and the permitted packages are the parts that the rule does not restrict.

The lists also include fields that only an unevaluated check uses.
A wider policy thus stays visible when a finding disappears.

For `-omit`, all these lists are empty.

### Findings

Each view uses these checks of the ordinary checker:

- The direct import checks: layers, test support, components, external modules and `forbid_imports`.
- The model rules `forbid_symbols`, `forbid_methods`, `forbid_reachable` and `forbid_call_paths`.

Each rule applies its own scope, exceptions and permitted packages to each view.
With a second model, the rule findings of the second view are those of the ordinary check for the production files of this build.

The report compares complete findings.
A finding that names a changed owner is thus a removed finding and an added finding.
A finding that both views contain is not in the report.

A path finding contains one shortest path, so its text can change while the prohibited target stays reachable.
`changed` has such a finding with its text in each view.

It is the same finding when the field, the rule, the source package and the target are equal.
The target of `forbid_reachable` is a package. The target of `forbid_call_paths` is a function.

For example, `service` reaches `store` through `cache` and through `queue`.
Without the import in `cache`, the finding stays and shows the path through `queue`.

Without the import in `queue`, the displayed path through `cache` stays equal, so the finding is unchanged and does not appear in `removed` or `changed`.
If only `cache` imports `store`, the omission removes the finding.

`requires` lists what the changed findings need before they are true for the module.

| Trial | `requires` | Reason |
| --- | --- | --- |
| `-omit` | `changed source`, `new build` | The source still has the import. |
| `-model` | Empty | The build stays the same, and only the policy changes. |

### Observed uses

`uses` lists symbol, method and call path findings.
The source has each of these uses in both views.
`before` and `after` show if a rule prohibits the use in each view.

| Trial | Listed use |
| --- | --- |
| `-model` | The finding is in only one view. |
| `-omit` | The finding depends on the hidden import. |

With `-model`, a removed finding thus stays visible as a use that no rule prohibits.
The comparison matches uses by field, rule, source site (or source package for call paths) and target, not by finding text.
A changed rule description or fix text alone does not add a `uses` entry.

With `-omit`, a finding depends on the hidden import when these conditions are true for the use or for one call of the path:

- The use or call is in the source package of the omission.
- The declaring package is not empty (builtins do not depend on an import).
- The second view has no direct import of the declaring package in that source package.
- The declaring package is the hidden target package, or is reachable from it through imports in the loaded build.

The last condition includes a method that the source gets through a type of the hidden package, and excludes unrelated imports.
`before` and `after` are then true, because the omission removes no use.

### Uncertain checks

`uncertain` has one entry for each conclusion that the second view cannot give.
Each entry names the model field and the rule.

| `reason` | Condition | Necessary action |
| --- | --- | --- |
| `changed-source` | `uses` has an entry for this field and rule, and the trial is an omission. | Change the source and load a new build. |
| `test-files` | The rule has `test_files: true`. | Load a build with tests. The ordinary check does this. |
| `unresolved-call` | The call search finds a use without a known runtime target. | Examine the runtime target. |
| `untyped-source` | The check needs a package with a cgo file, which has no typed syntax. | Examine the file. |

The reason `test-files` applies to each prohibition field of the rule, also to `forbid_imports`.

The ordinary check stops when a file has no typed syntax.
The trial continues with the known uses, because one entry cannot hide the other results.

### Unevaluated checks

`unevaluated` has the checks that no trial makes, in this order:

| Value | Reason |
| --- | --- |
| `compilation` | An omitted import can leave unresolved references. |
| `tests` | The trial runs no tests. |
| `runtime behavior` | The trial runs no code. |
| `exported APIs` | The trial does not load the declared build configurations. |
| `test files` | The inventory has production files only. |
| `files outside this build` | The trial uses one target. |
| `component patterns without a package` | One production build cannot show that a package does not exist. |
| `unused dependencies` | One production build cannot show that no file uses a permission. |
| `owners of test support packages` | The component report excludes these packages. |
| `design records` | The trial reads no design record. |

## Report

`Scope`, `Edge`, `Pair`, null values, escaping, order and line endings follow the [component report](inspection.md#output).
`Packages`, `Imports`, `Edges`, `CycleChange` and `Change` are the types of the same fields in a [comparison](component-comparison.md#component-comparison-version-4).

All fields are mandatory. Empty lists are `[]`.

```text
Report     = {query: "component-trial", version: "5", scope: Scope, gaps: [string],
              testSupport: [string], packages: Packages, imports: Imports, edges: Edges,
              cycles: [CycleChange], components: [Change], assumption: Assumption, requires: [string], unevaluated: [string],
              support: [Support], cycle: Cycle?, permissions: Policy, restrictions: Policy,
              uses: [Use], findings: Findings, uncertain: [Uncertain]}
Assumption = {omitted: Pair?, model: string?}
Support    = {from: string, to: string, added: [Pair], removed: [Pair]}
Cycle      = {from: string, to: string, before: Witness, after: Witness}
Witness    = {found: bool, sites: integer, forwardPath: [Edge], returnPath: [Edge]}
Policy     = {added: [Entry], removed: [Entry]}
Entry      = {field: string, id: string, value: string}
Use        = {check: string, before: bool, after: bool, ...Finding}
Findings   = {added: [Finding], removed: [Finding], changed: [{before: Finding, after: Finding}]}
Uncertain  = {check: string, reason: string, ...Finding}
Finding    = {location: string, rule: string, message: string, fix: string}
```

`...Finding` shows that the object also has the four fields of `Finding`.
`check` is the prohibition field of the rule, for example `forbid_methods`.

`location` is empty in an uncertain entry that applies to a full rule or a full package.
`message` gives the cause, and `fix` gives the necessary action.

One `scope` applies to both views.
In each `Change`, `base` is the first view and `current` is the second view.

Version 1 had no package groups and no ratio in `Change`.
Version 2 had no `changed` list in `imports`.
Version 3 had no `cycles`.

Version 4 had no `requires`, `uses`, `uncertain` and `findings.changed`, and it listed the four rule checks in `unevaluated`.

In `imports`, `changed` is always empty. An omission hides all sites of its package pair, and a second model changes no import.

Exactly one field of `assumption` is not null.
`omitted` keeps the original sites. `model` is the path from the command.

Permissions and restrictions are in the order of `field`, `id` and `value`.
Findings are in the order of the ordinary checker.
Changed findings are in the order of their `before` value.

Uses are in the order of their finding, and then of `check`.
Uncertain entries are in the order of `check`, `reason` and their finding.

```text
query "component-trial" version="5"
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=false
gaps []
testSupport <testSupport>
assumption omitted <from> <to>
    site <file>:<line>:<column>
assumption model <model>
requires <requires>
unevaluated <unevaluated>
support <from> <to>
  import added <from> <to>
    site <file>:<line>:<column>
  import removed <from> <to>
    site <file>:<line>:<column>
cycle <from> <to>
before found=<found> sites=<sites>
forward <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
return <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
after found=<found> sites=<sites>
permission added <field> <id> <value>
permission removed <field> <id> <value>
restriction added <field> <id> <value>
restriction removed <field> <id> <value>
use <check> before=<before> after=<after> <location> <rule> <message> <fix>
finding added <location> <rule> <message> <fix>
finding removed <location> <rule> <message> <fix>
finding changed before <location> <rule> <message> <fix>
finding changed after <location> <rule> <message> <fix>
uncertain <check> <reason> <location> <rule> <message> <fix>
```

One `assumption` line occurs.
The lines of the comparison, from `package added` to `component`, come between `unevaluated` and `support`.
The `forward` and `return` lines also follow `after`.

In this example, `client` and `jobs` in component `api` import `store`, and `store` imports `types` in `api`.
The trial omits the import in `client`. The import in `jobs` keeps the cycle.

```text
query "component-trial" version="5"
scope "example.com/m" go="go1.27.5" goos="linux" goarch="amd64" tags=[] cgo=false tests=false
gaps []
testSupport []
assumption omitted "example.com/m/client" "example.com/m/store"
    site "client/client.go":3:10
requires ["changed source","new build"]
unevaluated ["compilation","tests","runtime behavior","exported APIs","test files","files outside this build","component patterns without a package","unused dependencies","owners of test support packages","design records"]
import removed "example.com/m/client" "example.com/m/store"
    site "client/client.go":3:10
cycleChange "existing" cause=null
baseCycle ["api","store"]
path "api" "store"
  import "example.com/m/client" "example.com/m/store"
    site "client/client.go":3:10
  import "example.com/m/jobs" "example.com/m/store"
    site "jobs/jobs.go":3:10
path "store" "api"
  import "example.com/m/store" "example.com/m/types"
    site "store/store.go":3:10
currentCycle ["api","store"]
path "api" "store"
  import "example.com/m/jobs" "example.com/m/store"
    site "jobs/jobs.go":3:10
path "store" "api"
  import "example.com/m/store" "example.com/m/types"
    site "store/store.go":3:10
support "api" "store"
  import removed "example.com/m/client" "example.com/m/store"
    site "client/client.go":3:10
cycle "api" "store"
before found=true sites=3
forward "api" "store"
  import "example.com/m/client" "example.com/m/store"
    site "client/client.go":3:10
  import "example.com/m/jobs" "example.com/m/store"
    site "jobs/jobs.go":3:10
return "store" "api"
  import "example.com/m/store" "example.com/m/types"
    site "store/store.go":3:10
after found=true sites=2
forward "api" "store"
  import "example.com/m/jobs" "example.com/m/store"
    site "jobs/jobs.go":3:10
return "store" "api"
  import "example.com/m/store" "example.com/m/types"
    site "store/store.go":3:10
```

In the next example, `no-delete` prohibits the method `store.Store.Delete` and has an exception for component `admin`.
The second model moves the package `purge` from `admin` to `api`. These are the last lines of the report:

```text
use "forbid_methods" before=false after=true "purge/purge.go:5" "no-delete" "use of example.com/m/store.Store.Delete at purge/purge.go:5:40 breaks the rule: Only admin deletes data." "Call the admin component."
finding added "purge/purge.go:5" "no-delete" "use of example.com/m/store.Store.Delete at purge/purge.go:5:40 breaks the rule: Only admin deletes data." "Call the admin component."
```

## Failures

The first failure stops the command with status 1 and no report.
Each message has the prefix `starchart inspect: ` and one line feed.
The errors of the [component report](inspection.md#failures) also apply to the current model and the build.

| Order | Condition | Message |
| --- | --- | --- |
| Before the load | Unsafe, absent, linked or invalid second model | `check the proposed model; run starchart with -model for its findings` |
| Before the load | Unknown ID in `-edge` | `component not in model` |
| Before the load | Different `version`, `module` or `test_support` in the second model | `proposed model is incompatible: different <item>` |
| After the load | Null scope field | `current report is incomplete: unknown <field>` |
| After the load | Other gap | `current report is incomplete: evidence gap` |
| After the load | No current edge between the components of `-edge` | `component dependency not found` |
| After the load | No current import for `-omit` | `package import not found` |
| After the load | Production package without a component in the second model | `proposed model is incomplete: package has no component` |

`<item>` is the first difference in the order `version`, `module`, `test_support`.
The order of test support patterns has no effect.

No message contains a file name, an argument or model data.
Cancellation gives `inspection canceled` at each stage.

## Independence of the ordinary checker

The ordinary check does not call the trial and reads no trial model.
The trial calls the import checks and the rule checks of the ordinary check.
It gives them a build or a model, and the checks are the same for both callers.

The trial has no saved state. After an edit, the ordinary checker loads the real files.
A trial thus cannot give permission for a change.

## Data flow and protection

```mermaid
flowchart LR
    Caller[Developer, agent or CI]
    subgraph Workspace[Workspace boundary]
        Current[(Current model)]
        Proposed[(Second model)]
        Source[(Module files)]
    end
    subgraph Process[Starchart process]
        CLI[Command]
        Validate[Model validation]
        Load[Production inspection]
        Views[Two views]
        Compare[Comparison and path search]
        Check[Direct import checks]
        Rules[Model rule checks]
    end
    Go[Go toolchain]
    Caller -->|Flags, package pair and model path| CLI
    CLI -->|Confined model path| Validate
    Current -->|YAML| Validate
    Proposed -->|YAML| Validate
    Validate -->|Valid models or an error| CLI
    CLI -->|Models and trial| Views
    Source -->|Source| Load
    Load -->|Package query| Go
    Go -->|Build evidence| Load
    Load -->|Inventory and gaps| Views
    Views -->|Two measurements| Compare
    Views -->|Packages and imports| Check
    Load -->|Types, calls and import sites| Rules
    Views -->|Hidden import and the two models| Rules
    Compare -->|Changes and witnesses| CLI
    Check -->|Findings of each view| CLI
    Rules -->|Findings, observed uses and uncertain checks| CLI
    CLI -->|Report on stdout| Caller
    CLI -->|Diagnostics on stderr| Caller
```

The protected assets are the project files, the ordinary check result, the integrity of the report and files outside the workspace.
The second model crosses a trust boundary, because a different person or agent can write it.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| The model path selects a file outside the module | Safe relative names, no links, regular files only, `os.Root` | Parent paths, absolute paths, links and directories fail |
| A package path adds a Go flag or pattern | The path rules apply, and only the comparison receives the pair | A flag, a pattern or traversal gives status 2 |
| A stale selection gives a false result | Both selections must exist in the current build | An absent edge or import stops the command |
| An incomplete model or build hides a dependency | Complete owners and complete build evidence | A package without an owner and each null field stop the command |
| A wider grant looks like a repair | Separate permissions, restrictions and import changes | A grant or a dropped rule removes a finding. The report shows the wider policy and no removed import |
| An owner change removes a rule exception or adds one without a sign | The same rule checks apply to each view, and `uses` shows the use that stays | A move out of an exception adds the finding of the ordinary check. The opposite move shows a use with `after=false` |
| A hidden import looks like a removed call | Only the import path search reads the omission | The symbol, method and call path findings stay, with `after=true` and `changed-source` |
| A path through a different package disappears from the report | The search runs again in the second view, and `changed` joins the two paths | One of two paths gives a changed finding. The last path gives a removed finding |
| Missing types, tests or call targets look like a passed check | One `uncertain` entry for each rule, field and cause | A cgo file, a rule with tests and an interface call each give their entry in text and JSON |
| A trial changes the first view or a file | The omission copies its lists, and the command writes only its streams | The inventory, the files and the component report stay equal after success and failure |
| A trial result replaces the ordinary check | The ordinary check has no connection to the trial, and the report names its limits | The ordinary check gives the same result before and after a trial |
| Model or source names add terminal lines or leak through errors | JSON fields and fixed messages | Control characters stay escaped, and marker text never reaches standard error |

The second model has no size limit, as with `-suggest`. A large model can exhaust job resources.
The files must stay unchanged while the command reads them.

The path and call searches run two times for each rule and source, without a second load.
A large module can thus need more time.

A source package can import the declaring package and also get the same type through the hidden import.
The report then does not show the use as dependent on the omission.

The report discloses package names, file names, ownership and rule text, so the caller must protect it.
Go can run build tools during the load. The [inspection design](inspection.md#data-flow-and-protection) gives those risks.
