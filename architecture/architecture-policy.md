# Path and method rules for one Go build

[Decision 0014](../docs/decisions/0014-architecture-policy.md) adds two prohibitions to the module check.
[Decision 0024](../docs/decisions/0024-combined-rule-selectors.md) adds source selectors, exceptions and permitted packages to rules.

The [model](model.yaml) gives the component boundaries.
The [inspection design](inspection.md) gives the package identities and import sites.

The [semantic design](semantic-evidence.md) gives the method identities and reference sites.

## Components

The command gives the model and record packages the same inputs for both versions.
The model package uses the schema package for each document.

The record package uses the model package to compare the two model structures.
The comparison ignores the order of lists.

The command starts the code check only if the model has no finding.
Findings of the design records and of the base comparison do not stop the code check.
With `-code=false`, the command stops before the first Go load.

The view command uses the same model validation.
It shows the model version but no rules.

The code package keeps the ordinary load for direct permissions, imports and symbols.
That graph can contain files from different ports.
It cannot give proof of a path or a method use in one build.

For either new prohibition, `code.CheckActive(ctx, dir, m)` gives the command findings or an error.
Without these prohibitions, it does no load.

The command combines these lists with the record findings and uses `finding.Sort`.
A code check error stops the command before output of findings.

## Data flow

```mermaid
flowchart LR
    User[Developer or CI]
    subgraph Local["File boundary"]
        Policy[(Model, records and base inputs)]
        Source[(Module and dependencies)]
    end
    subgraph Go["Go toolchain boundary"]
        Driver[Go command]
    end
    subgraph Checker["Starchart process"]
        Schemas[(Embedded schemas)] -->|Format constraints| Read([Validate inputs and compare structures])
        Read -->|Model and record findings| Out([Sort and format])
        Read -->|Valid model| Direct([Ordinary check])
        Read -->|New prohibitions and scope| Active([Active build check])
        Direct -->|Direct findings or error| Out
        Active -->|Paths, method findings or error| Out
        Active -->|Fixed query and test selection| Driver
        Driver -->|Selected packages and imports| Load([Inspection load])
        Load -->|Typed packages and sites| Facts[(One build in memory)]
        Facts -->|Edges and references| Active
        Load -->|Error category| Out
    end
    User -->|Flags and file names| Read
    Policy -->|YAML, record data and names| Read
    Source -->|Build inputs| Driver
    Source -->|Original files| Load
    Direct -->|Package queries for selected ports| Driver
    Driver -->|Packages for selected ports| Direct
    Out -->|Standard streams and exit status| User
```

The [inspection data flow](inspection.md#data-flow-and-protection) shows the Go environment, caches and dependency services.
The new rules use the same process and toolchain.

The [architecture model](model.yaml) needs no new component, dependency or permission.

## Model versions

The integer `version` selects an embedded schema.
Version 1 keeps `schema/model.schema.json`.

Version 2 uses `schema/model-v2.schema.json` with its own identifier.
Each schema compiles once without external access.

The required text of version 2 must contain a character that is not white space.
Version 1 keeps its published constraint.

Version 2 keeps the version 1 rule fields.
Its path and symbol patterns accept each value that the Go rules in the model package accept.
A layer can have the directory `.`, as [decision 0023](../docs/decisions/0023-root-package-ownership.md) states.

Version 1 keeps its narrower patterns, because a [format change needs a new version](../docs/decisions/0001-one-model-for-structure-and-checks.md#consequences).

Each rule must have one or more of the four prohibition fields.

Each prohibition list must contain one or more different entries.
The schema rejects unknown fields, wrong types and duplicate entries in a prohibition list.

For example, this rule has two prohibitions.

```yaml
- id: service-storage
  description: The service must use the public API.
  scope:
    layers: [service]
    test_files: false
  forbid_reachable: [example.org/m/internal/store/...]
  forbid_methods:
    - package: example.org/m/api
      receiver: Client
      method: Delete
  fix: Use the public read operation.
```

### Source selection

These version 2 fields select the sources of a rule.

| Field | Condition |
| --- | --- |
| `scope.layers`, `scope.components`, `scope.packages` | One entry of each list that the scope contains must match. |
| `except_components`, `except_packages` | No entry can match. |
| `except_test_components` | No entry can match the owner of a test file or a test support package. |
| `scope.test_files` | The value must be `true` for a test file or a test support package. |

The schema requires one or more of the three selector lists.
Each list contains one or more different entries, except that `except_components` can be empty.

One function in the code package applies these conditions.
The ordinary check, the active build check, the trial and the observed view use it.

A package without a layer gives the ordinary `layer` finding and no rule finding.

### Permitted packages

`permit_packages` contains import patterns.
They have an effect only on `forbid_imports` and `forbid_reachable` of the same rule.

- A permitted package does not match a prohibition of the rule.
- A path search does not continue through a permitted package, unless that package is the source.

Thus a source can use the public package although that package imports a private one.
A different path to the same private package still gives a finding.

```mermaid
flowchart LR
    Source[Package in the scope] -->|Permitted import| Public[storage/api]
    Source -->|Finding| Private[storage/disk]
    Source --> Helper[Package outside the scope]
    Helper -->|Finding with the full path| Private
    Public -.->|The search stops before this import| Private
```

A permission in one rule has no effect on a different rule or on a direct permission check.

### Contradictions

The model package represents each layer, component and package entry as package patterns.
It compares these patterns and needs no source code.
It reports these conditions as model findings, so the command makes no load.

| Condition | Versions |
| --- | --- |
| A scope entry has no package in common with the other selector lists. | 2 |
| The rule excludes each package of a scope entry. With `test_files: false`, test support packages are also excluded. | 2 |
| A permission includes all of a prohibited pattern. | 2 |
| A permission has no effect: no import prohibition overlaps it, and it is outside the module or the rule has no path prohibition. | 2 |
| A test exception is in a rule with `test_files: false`. | 2 |

Version 1 accepts a rule that excludes all packages of a scope entry, so the checker keeps that behavior.

An exception outside the scope is not an error, because it removes no source.
A valid pattern can match no package in the code.
As for a prohibited pattern, this condition gives no finding.

### References and patterns

The model package verifies layer and component references.
A path pattern selects a package in the module.

Only a final `/...` can extend the selection to packages below that package.
The module name must end at a path segment boundary.

A method entry has exactly three strings.
The package is an exact Go import path.

It can identify a package in the module, a dependency or a standard package.
Neither path field accepts a flag, a traversal element or an embedded `...`.

The receiver is a Go identifier other than `_`.
It names the base type without a pointer star or type arguments.

The method is an exported Go identifier.
The three fields prevent ambiguity when the package path contains a dot.

For migration, change a version 1 model to `version: 2` before you use the new fields.
Replace each required text that is only white space, because version 2 rejects it.
With both base inputs, the version change alone needs a new design record.

The comparison includes the version, rule ID, scope, exceptions, permitted packages and all prohibitions.
It ignores descriptions and fixes.

## Sources in the active build

One `loadInspection` call supplies both prohibitions for all rules.
It uses `./...` with the active Go settings.

It needs no separate list of standard packages.
CI must select each necessary target and set of build tags in a separate run.

The load includes tests if a rule with a new prohibition has `test_files: true`.
The identity contains the package path, variant and package under test.
Synthetic test programs supply no evidence.

For an external test package, the package under test gives the layer and component.
For other variants, the source package path gives this information.
A recompiled package keeps its own owner.

The existing rule filter uses the first import file or the file with the method reference.
An exception removes only that rule for the selected sources.
It cannot remove a direct permission check or a different rule.

All applicable restrictions must pass, and each broken rule gives its own finding.
A direct import can also give a path finding.

A production rule uses only production variants.
No test file or test support package can supply a step or method use for that rule.
A test support package can end a production path, but it cannot continue one.

A rule with tests also uses the separate test variants and test support sources.
Only the actual import target of each step can supply the next step.

## Path evidence

The inspection graph gives the ordered steps for each package identity.
Only packages in the module inventory can supply or end a step.

A path can go through a component outside the source scope.
Component permissions alone give no edges.

The inspection search uses breadth-first order.
The search ignores ineligible edges before it selects a predecessor.
This keeps a longer eligible path available when a shorter path uses test support.

One search from a source supplies all targets of one rule, because each rule can have different permitted packages.
The first visit gives the shortest path.
The order for equal lengths is the target identity, then the import file, line and byte column at each step.

The check finds one path for each rule, source identity and selected target identity.
Two patterns for the same target give only one path.

The path must contain at least one import.
The inspection query can still give an empty path from a package to itself.

## Method evidence

The three selector fields give one declaration candidate.
The declaration search uses the typed packages of the same load.

Each variant keeps its own objects.
Only explicit methods of the named type or interface can supply declarations.

The reference scanner uses the original method object for all instances of a generic type.
Pointer and value receivers have the same base type.

A promoted use identifies the declaring type.
An alias gives no new receiver.

The scanner compares typed references with all selected objects in one pass through the module sources.
Each call, method value or method expression gives a finding at the method identifier.

An interface use identifies only the declared interface member.
A later call through a stored value gives no second reference to the original method.

An absent target in a complete build gives no finding.
A missing declaration site outside the module does not remove a known use.

A method rule needs typed original syntax for each source file in its scope.
An imports-only cgo file cannot prove the absence of a method use.

The code package verifies the necessary type maps before the scan.
A missing selection or a conflict with the typed use stops the check.
The search and the scan use the command context for cancellation.

## Command results

The general help for `-code` gives this information.

```text
Check Go packages. Version 2 path and method rules use only the active build.
```

The command keeps the ordinary finding format.
The first import or the method identifier gives the location.

Each site uses a physical module-relative file, a line and a byte column.
Lines and columns start at one.

Each path step gives the next package path and the import site.
A method finding gives the declared method and the site of the use.

A finding does not name the test variant.
Thus one source site in two variants gives one finding, because the command removes exact duplicates.
Paths with different import sites stay separate.

The `inspect -path` command gives the full identities.

```text
service/s.go:3: service-storage: path example.org/m/service -> example.org/m/api at service/s.go:3:8 -> example.org/m/internal/store at api/a.go:4:8 breaks the rule: The service must use the public API.
	fix: Use the public read operation.
service/s.go:9: service-storage: use of example.org/m/api.Client.Delete at service/s.go:9:4 breaks the rule: The service must use the public API.
	fix: Use the public read operation.
starchart: 2 findings
```

Each fix starts with one tab.
The command sorts by location, rule, message and fix.
It removes exact duplicates.

| Condition | Result on standard error |
| --- | --- |
| Unsupported version | Model finding at `/version`: `value must be the integer 1 or 2` |
| Schema error | Model finding with the JSON pointer |
| Invalid path pattern | `forbid_reachable pattern "../store" of rule "service-storage" is not an import path in module "example.org/m"` |
| Invalid method field | `rule "service-storage" has invalid forbid_methods receiver "*Client"` |
| Unknown layer or component | Existing scope finding with the rule ID and unknown ID |
| Invalid scope or exception pattern | `scope.packages pattern "../orders" of rule "storage-boundary" is not an import path in module "example.org/m"` |
| Scope entry without a common package | `scope entry "billing" of rule "storage-boundary" has no package in common with the other selectors` |
| Excluded scope entry | `rule "storage-boundary" never applies to scope entry "billing", because its exceptions or its test_files value exclude each package` |
| Invalid permission | `rule "storage-boundary" has invalid permit_packages pattern "../api"` |
| Permission for a full prohibition | `rule "storage-boundary" permits all of its prohibited pattern "example.org/m/storage/api"` |
| Permission without an effect | `rule "storage-boundary" permits "example.org/m/web", which it does not prohibit` |
| Test exception without test files | `rule "storage-boundary" has except_test_components, but its test_files value is false` |
| Structural change without a new record | Existing `design-record` finding |
| Active module error | `starchart: check go.mod in the current directory` |
| Selected Go toolchain not available | `starchart: the selected Go toolchain is not available: run "go list ./..." in the module directory for the cause` |
| Active load error | `starchart: check the Go build and its dependencies` |
| Missing or conflicting evidence | `starchart: incomplete package inventory` |

Findings and errors give status 1.
Cancellation stops the check with status 1.

Help and usage errors give status 2.
Only a successful check gives `starchart: no findings` on standard output and status 0.

## Protection and verification

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Model input can hide a rule or change a load. | Use closed schemas and fixed load patterns. | Try unknown fields, flag text and invalid paths before a load. |
| A base change can remove a restriction without a record. | Compare both model structures. | Change each selector and the test scope separately. Compare a change to the fix only. |
| A contradictory selector can disable a rule without a sign. | Compare the selector patterns before a load. | Try each contradiction with a source file that cannot compile. |
| An exception or a permission can hide a violation of a different rule. | Apply each rule independently. | Break two rules at one site, and add the exception or the permission to one of them. |
| A permitted package can hide a different path to a private package. | Stop only the search through the permitted package. | Compare a path through the public package with a path through a helper package. |
| A foreign package can give a false path. | Use the physical module root and module identity at each step. | Try a workspace peer and a source link outside the root. |
| Different builds can give a false path. | Keep one graph with separate variants. | Compare incompatible files and test copies with a connected path. |
| Equal names can identify different methods. | Compare declaration objects and typed selections. | Compare two receivers and an interface with the same method name. |
| Missing facts can hide a violation. | Stop on load errors and incomplete evidence. | Remove an import site or a required selection. Cancel a scan and repeat the check. |
| Source text can give false locations or extra output lines. | Use physical positions and the command diagnostic filter. | Try a line directive and control characters in a fix. |

The caller controls the workspace and the Go environment.
An untrusted build needs an isolated job without credentials.
The caller must protect findings that show private names and file paths.

A large typed graph can use much memory.
The check keeps no graph after the command stops.
