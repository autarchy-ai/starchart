# Package inspection for one Go build

This design specifies the inventory and the import path query in [proposal 0011](../docs/decisions/0011-semantic-evidence.md).
[Decision 0019](../docs/decisions/0019-starchart.md) gives the command name.
The [model](model.yaml) gives the component boundaries.

[Semantic evidence](semantic-evidence.md) specifies the declaration, type, implementation and call queries that use the same build.

The [component report](#component-report-version-4) uses the inventory for the measurements in [decision 0013](../docs/decisions/0013-structural-metrics.md).
[Component comparison](component-comparison.md) specifies the base report, the changes of cycles and the edge query.

[Component trial](component-trial.md) specifies the trial of import removals or a second model.
[Component breaks](component-breaks.md) specifies the search for import removals that break a component cycle.
[Component moves](component-moves.md) specifies the proposals for ownership changes.

[Package impact](package-impact.md) specifies snapshots and the query for changed packages.

[Declaration impact](declaration-impact.md) specifies the evidence for changed declarations.
[Model generation](model-generation.md) specifies the query that makes a model from decisions.

## Command interface

The command package selects `inspect` before the ordinary flag check.
It uses the current directory as the module root.

Only `-components`, `-api`, `-suggest -model path`, `-generate FILE -model path` and `-snapshot REVISION -model path` read an architecture model.
The [exported API design](exported-api.md#actual-interface) specifies the `-api` query.
No query reads a design record, a reservation or the Git repository.

`-report` and `-snapshot` accept the checkout revision as an argument.
The ordinary command and `reserve` keep their flags and exit status.

The help text is as follows.

```text
usage: starchart inspect [-tests] [-json] [-symbol selector | (-callers selector | -callees selector) [-to selector] | [-type selector] -interface selector | -path FROM TO | -components [-component ID | -base FILE [-reject-new-cycles] | (-component ID | -edge FROM:TO) -breaks | [-edge FROM:TO] [-omit PATH:PATH... | -model path] | -propose ID [-select KIND:PATH:OWNER]] | -suggest [-model path] | -generate FILE [-model path] | -snapshot REVISION [-model path] | -impact -base FILE (-package PATH | -symbol selector | -head FILE -revisions BASE:HEAD -changes FILE) | -report UNIT -revision REV [-bind JSON]... | -api ID [-model path]]
Inspect one Go build in the current module.
With no query, show packages and direct imports.
  -tests               Include separate test variants for inventory, -symbol, -callers, -callees, -interface, -path, -suggest or -report.
  -json                Write JSON. Each report has its own version.
  -symbol selector     Show a declaration and its uses in this module.
                       With -impact, propose a change to one exported function, method or type.
  -callers selector    Show the direct calls that lead to a function or method.
  -callees selector    Show the direct calls that start at a function or method.
  -to selector         With -callers or -callees, show one shortest path of direct calls.
  -type selector       Check the value and pointer against -interface.
  -interface selector  Show the types that implement an interface, their methods and their known uses.
                       With -type, check only that type.
  -path                Show one shortest import path and its source sites.
  -components          Show incoming and outgoing component dependencies for the production build.
                       Show the outgoing ratio and the connected package groups of each component.
                       Show each component cycle with one path and its import sites.
  -component ID        With -components, show one component and its incoming and outgoing edges.
  -base FILE           With -components, show the changes since the component report in FILE.
                       The changes include the import sites that each package pair gained and lost.
                       With -impact, read the base snapshot from FILE.
  -reject-new-cycles   With -components and -base, give status 1 for a new or expanded component cycle.
  -edge FROM:TO        With -components, show one dependency and its shortest return path.
                       With -omit or -model, show this cycle before and after the trial.
  -omit PATH:PATH      With -components, try the build without one package import. Repeat for each import.
  -breaks              With -components and -component or -edge, show import sets whose removal breaks the cycle.
  -propose ID          With -components, propose moves of packages or groups from component ID.
  -select MOVE         With -propose, write the model with move KIND:PATH:OWNER to standard output.
  -suggest             Show candidate layers, component owners and package groups from imports.
  -generate FILE       Write a model from the decisions in FILE. Write the permission proposals to standard error.
  -model path          With -suggest, compare the packages with a local model.
                       With -generate, add the decisions to this model.
                       With -snapshot, add the package owners of a local model.
                       With -components, try this model on the same build.
                       With -api, read this model instead of architecture/model.yaml.
  -snapshot REVISION   Write a JSON snapshot with the commit ID of this checkout.
  -impact              Show the owners, importers, candidate tests and declaration uses of a change.
  -package PATH        With -impact, propose a change to one package in the base snapshot.
  -head FILE           With -impact, read the head snapshot from FILE.
  -revisions BASE:HEAD With -impact, give the commit IDs that the two snapshots must have.
  -changes FILE        With -impact, read the changed file names from FILE.
  -report UNIT         Write the import report of this module for starchart system.
  -revision REV        With -report, give the checkout revision of this module.
  -bind JSON           With -report, give the revision of one selected module. Repeat for each module.
  -api ID              Print the actual Go interfaces for one API configuration of the model.
Use -components without -tests or another query. It reads architecture/model.yaml.
The ratio and the groups do not show a common purpose or give a quality grade.
Use only one of -component, -base, -edge and -propose.
Use only one of -omit and -model, without -component, -base or -propose. A trial changes no file.
Use -select with -propose and without -json. It changes no file.
Use -breaks without -omit, -model, -base or -propose. To try an option, give each of its imports to one -omit.
Options are in order of package pairs and sites for this build and selection. This order does not show repair cost.
Give the package with the import first in -omit. Use two package paths of this module.
Set GOOS, GOARCH and CGO_ENABLED for a trial. After an edit, run starchart and the tests.
For -components, write FILE with starchart inspect -components -json in the base checkout.
Each FILE must be a regular file below the current directory. Use forward slashes.
Use only letters, digits, _, . and - in each part of the name.
Set GOOS, GOARCH and CGO_ENABLED to the same values for both reports.
Use -snapshot and -impact without -tests or another query. Snapshots always include tests.
Write each snapshot with starchart inspect -snapshot REVISION in its checkout.
Write the changed names with git diff --name-only -z --no-renames BASE HEAD.
Use complete, different commit IDs. An impact report does not permit you to omit tests.
An impact report does not compare function bodies or type definitions, and it does not show compatibility.
Use import/path.Name or, except for -type and -interface, import/path.Receiver.Method.
Use only one of -callers and -callees. The caller of a path must be in the module.
An unresolved line is not a direct call. Its runtime target is unknown.
With -interface, an unresolved line identifies no implementation.
Omit the pointer star. Use -type with -interface and without -tests.
Use -path alone with two package selectors after all flags.
Use a package path for production, also with -tests.
For a test variant, use -tests and PATH:VARIANT:FORTEST.
Use internal, external or recompiled for VARIANT.
Use the package path under test for FORTEST.
FROM must be in the module.
TO can also be a direct import of any package in the module, except C.
The search stops at packages outside the inventory.
Use -suggest without selectors. Give the model path relative to the module root.
Use -generate without -tests, -json or another query. It changes no file.
Send the model to a new file. The shell empties an existing file before the command reads it.
Use -report with -revision and without -json or another query. It always writes JSON.
Set GOOS, GOARCH and CGO_ENABLED for -report.
REV is a full Git object ID. JSON is a -bind value of starchart system for consumer UNIT.
Without a binding, the report gives no provider revision and the system check reports a gap.
Use -api without -tests, -json or another query. It does not change the declared interfaces.
A gap identifies a limit of the evidence.
```

General help prints the same first line before the flag list.
Ordinary error messages stay the same.
A separate Go `flag.FlagSet` uses `ContinueOnError`, eight Boolean flags and twenty-three string flags.

All Boolean flags start at false.
Go flag syntax permits any flag order, one or two hyphens, repeated flags and explicit Boolean values with `=`.
The last value of each flag applies, except that each `-bind` adds one binding and each `-omit` adds one package pair.

Flag processing stops at `--` or the first operand.
If `-path` is false, the command accepts no operands.
If `-path` is true, the command accepts exactly two operands after the flags.

A true `-suggest` selects ownership candidates.
The command accepts `-suggest` with `-tests`, `-json` and an optional `-model path` or `-model=path`.
It rejects operands and combinations with an active `-path`, `-components`, `-symbol`, `-callers`, `-callees`, `-to`, `-type` or `-interface`.

An explicit model requires `-generate`, `-snapshot`, or a final true value for `-suggest` or `-components`.
Each model argument must be a nonempty relative path with forward slashes.
Each segment must match `^[A-Za-z0-9_.-]+$` and must differ from `.` and `..`.

The path cannot start with a hyphen.

A syntax error in any occurrence gives status 2 before file access.

The command rejects `-path` with `-symbol`, `-callers`, `-callees`, `-to`, `-type` or `-interface` before the load.

`-report` selects the [import report](system-boundaries.md#go-report-producer).
It needs `-revision` and accepts `-tests` and any number of `-bind` flags.
The output is always JSON.

`-revision` and `-bind` need `-report`.
The command rejects `-report` with `-json` or a different query.
The unit ID and revision use the [report rules](system-boundaries.md#document-conventions).

The first operand selects the source package.
The second selects the target package.

For example, this query starts at an external test package in the module.

```sh
starchart inspect -tests -path example.org/m_test:external:example.org/m example.org/m/helper:recompiled:example.org/m
```

Each selector gives one exact identity.
A path alone selects `production` with a null `forTest`.
The three fields of a test selector give the identity tuple in inventory order.

The command accepts only the three test variants in the help text with `-tests`.

The command separates the fields at each colon.
It uses the same predicate in the code package for `PATH` and `FORTEST`.
The predicate applies the `inspectionPath` checks before the additional selector checks.

Each slash-separated element contains only ASCII letters, digits, dot, underscore, tilde or hyphen.
An empty element or a final dot in an element gives a usage error.
A path that starts with a hyphen or contains `...` also gives a usage error.

The command compares bytes without a change of case or path normalization.
Selectors supply no file names, Go patterns or build flags.

The command discards the flag parser output.
It sends the help text to standard error on `flag.ErrHelp` (`-h` or `-help`).

For an invalid `-bind` value it sends `starchart inspect: invalid binding` and then the help text.
This includes a different consumer and a second binding for one module.

For other usage errors it sends `starchart inspect: invalid arguments` and then the help text.
All these cases give status 2.

Status 0 gives one full report on standard output.
This includes an empty inventory and a path query without a connection.

Only `-generate` also writes to standard error with status 0. It writes the list of proposals there.

The command sends operational errors to standard error.
Only findings can give more than one diagnostic line.

Except for findings and the list of `-generate`, each line starts with `starchart inspect: `.
The [rule for new cycles](component-comparison.md#rule-for-new-cycles) also gives status 1, after a full report.
The following errors give status 1.

| Condition | Message |
| --- | --- |
| Root or module declaration error | `check go.mod in the current directory` |
| Selected Go toolchain not available | `the selected Go toolchain is not available: run "go list ./..." in the module directory for the cause` |
| Go load or package error | `check the Go build and its dependencies` |
| Missing or conflicting evidence, including duplicate identities | `incomplete package inventory` |
| No selected source in the module, or a call query with a caller outside the module | `source package not in module inventory` |
| No selected target in the graph | `target package not in import graph` |
| Unknown target, tags or cgo setting for `-report` | `set GOOS, GOARCH and CGO_ENABLED, clear GOEXPERIMENT, GOFIPS140 and settings such as GOAMD64, and omit -race, -msan, -asan and -compiler from GOFLAGS` |
| Import report outside the version 1 rules | `a name or size does not fit import report version 1` |
| Context cancellation | `inspection canceled` |
| Decisions for `-generate` that are not one YAML document | `cannot parse decisions` |
| Existing model for `-generate` with a YAML alias | `the model has a YAML alias: write its value in each location` |
| Report encoding or write error | `cannot write report` |

The command checks the context before output.
It writes one report through a buffered writer and checks the encoder, writes and final flush.
A short write is an error.

A diagnostic or help write error gives status 1 without a second attempt.
A write error can leave part of a report on the stream.
Consumers must check the exit status.

## Load boundary

`code.Inspect(ctx, dir, tests)` gives the command one inventory or an error category.
`code.InspectPath(ctx, dir, tests, from, to)` accepts two package identities.
It gives the command one path report or an error category.

`code.InspectImports(ctx, dir, tests, header, bindings)` accepts the caller facts of an import report.
It gives the command validated JSON bytes or an error category.

All inspection operations use `loadInspection` for one load and validation path.
The loader accepts optional path evidence and retains typed packages for semantic queries.

The command owns the interrupt context, flags, streams and both report formats.

The code package owns Go types and file positions.
The command receives only report data or an error category.

The loader uses `modulePath` and the physical absolute root directory.
The shared load function accepts a `packages.Config` and patterns.
It calls `packages.Load` and checks `packageErrors`.

The checker keeps its two load modes, port selection and test setting.
Inspection bypasses `graphBuilder.addRoots` because that function combines variants and files.

Inspection takes one copy of the environment.
It sets `GOPACKAGESDRIVER=off` in that copy to select the Go driver.
It keeps the workspace, target, flags and cgo settings.

Both commands reject source overlays in the effective `GOFLAGS`, including settings saved with `go env -w` and defaults of the Go installation.
The shared check accepts Go flag boundaries and rejects unterminated quotes.
It rejects both `-overlay` and `--overlay`, with or without a value.

The configuration includes the root directory, caller context and test selection.
The only source pattern is `./...`.

Inspection uses `LoadAllSyntax | NeedModule | NeedForTest`.
One typed graph gives each import its actual target variant and module.
This costs memory for dependency syntax but avoids a join of types from different loads.

A visit to the graph also finds test copies outside the root list.
The loader checks cancellation between packages.
No graph or inventory persists after the command stops.

A second query for package metadata is necessary only for imports without module data.
The same Go driver loads `std` with `NeedName | NeedFiles` and tests off.
A match requires the same package path and physical directory in both queries.

This query supplies no types or inventory roots.
An error in this optional query leaves the affected owners unknown.
Cancellation always stops inspection.

### Toolchain selection

A Go command can select a different toolchain from `GOTOOLCHAIN`, `go.mod` or `go.work`.
Inspection reads the syntax of the standard library, so the package loader must use the language version of that toolchain.

`go/packages` asks the Go command for this version with `GO111MODULE=off`.
Toolchain selection needs modules, so an older Go command then gives its own version.
The [Go issue](https://go.dev/issue/68495) for this behavior is open.

Before an inspection load, `selectGo` queries the directory of package `runtime`.
A query with an empty `GOROOT` gives the installation of the selected Go command.
`selectGo` puts the `bin` directory of that installation first in `PATH`.

The loader then starts the selected Go command directly.
`go/packages` has no option for the Go command, so `PATH` of the Starchart process must change.

If the caller sets `GOROOT`, a second query gives the standard library that this Go command uses.
`selectGo` sets `GOROOT` to that installation.

An older Go command replaces `GOROOT` when it selects a toolchain, but the selected command obeys the value.
Thus the standard library is the same before and after the selection.

The Go command sets the release tags, not the installation in `GOROOT`.
If their `VERSION` files give different versions, `goVersion` is unknown.
It is also unknown if the settings file gives `GOROOT`, because no query can find the command.

The Go command refuses to save `GOROOT`, but a user can write it in the settings file.
`selectGo` cannot find the selected Go command then, so it changes nothing.
An older Go command can then still fail with the general load diagnostic.

The change applies to the Starchart process and its child processes.
All other build settings stay the same, for example `GOFLAGS`, `GOOS`, `GOTOOLCHAIN` and `GOWORK`.

The overlay check comes first, so an overlay in the caller settings does not reach the Go command.
If a query fails, the load stops.
The loader still rejects each type error, also an error in the standard library.

The first load of the ordinary check does not read the syntax of dependencies, so it does not need `selectGo`.
Method rules, path rules and API configurations use inspection loads, so the ordinary check uses `selectGo` for them.

If the Go command cannot get the toolchain, each load of the ordinary check or of inspection stops with `ErrToolchain`.
The error is a fixed message, because the output of the Go command can contain paths and environment values.

## Scope and gaps

The report gives the module declaration and the test selection.
Go selects the files with its effective build settings.
The public package API does not give all these settings.

| Field | Evidence |
| --- | --- |
| `goVersion` | The version of the selected Go installation. See [build settings](#build-settings). |
| `goos`, `goarch` | Each explicit target setting from known Go target names in the Go driver environment after a successful load |
| `tags` | The `-tags` list of the effective `GOFLAGS`. See [build settings](#build-settings). |
| `cgo` | False for explicit `CGO_ENABLED=0`, true for explicit `CGO_ENABLED=1` or a selected source import of `C` |
| `tests` | The Boolean value from the command |

An absent or unrecognized setting gives null.
The existing `ports()` list supplies the GOOS and GOARCH names.
The vocabulary limits disclosure and does not select files.

The loader resolves `GOFLAGS` in the same order as the Go command to reject source overlays:

1. The process environment, if the value is not empty.
2. The Go environment file of the user, if it has the setting.
3. The `go.env` file of the selected Go installation.

The third source needs one query for the directory of package `runtime`.
This query always uses the Go driver, because another driver cannot answer for the Go command.

For the overlay check, the loader makes this query only when the first two sources have no value.
If that query fails, the load stops.

These flags also supply the `tags` field.

Host defaults cannot prove the target.
The caller controls the revision and the stability of the workspace during inspection.

Each unknown scope field adds its field name to `gaps`.
Other gap names are `module` for unknown ownership and `site` for an unavailable file position.
A gap describes a limit of the evidence.

It does not remove a package, source file or import from the inventory.
These limits permit status 0.
Two reports with unknown settings cannot prove that the builds agree.

A valid module with no matching packages gives an empty package list.
Only the existing no-files exception for `matched no packages` permits an empty error entry.
The inventory omits that entry.

The loader rejects an ill-typed package or a package with a module error.
A source package needs a name, a path and a file list.

A directory with only test files has no production entry.
With `-tests`, its test variants remain in the report.

A failed source load, dependency error, type error or missing required fact stops the report.
A conflict between observations also stops the report.
No partial inventory represents a successful load.

### Build settings

`loadInspection` adds the Go toolchain and the build tags to the scope after it validates the packages.
Thus each report of one build has the same evidence for these settings.

| Field | Evidence |
| --- | --- |
| `goVersion` | The first line of the `VERSION` file in the selected Go installation |
| `tags` | The last `-tags` value in the effective `GOFLAGS`, sorted, with each tag once. Without that flag, the list is empty. |

The language version in `go.mod` and the version of the Starchart runtime do not supply `goVersion`.

After the load, one query to the same Go driver gives the directory of package `runtime`.
The query uses the same directory and environment, so the Go command selects the same toolchain.
The installation is two directories above that package.

If the query fails, both settings stay unknown.
Cancellation during the query stops inspection.

The version must pass `IsValid` from the standard package `go/version`.
A development toolchain without a `VERSION` file leaves `goVersion` unknown.

The tag parser follows `cmd/go`.
A value with a space or a single quote uses the word rules of `splitGoFlags`.
All other values use commas.

The loader passes no build flags, so `GOFLAGS` is the only source of `-tags`.

Other settings add build tags that are not in this list.
Each of these settings leaves `tags` unknown:

- `-race`, `-msan`, `-asan` or `-compiler` in the effective `GOFLAGS`.
- A value for `GOEXPERIMENT`, `GOFIPS140` or an architecture level such as `GOAMD64`, in one of the three sources of [Go settings](#scope-and-gaps).

An unknown setting stays null and keeps its gap.
The report does not show defaults that are compiled into the Go toolchain.

## Package identity

The inventory includes packages of the selected module only.
The declared module path and physical module directory must both agree.
A workspace main flag alone cannot establish identity.

A different active module declaration for the same physical root stops inspection, including declarations selected with `-modfile`.

A source root without module identity is an error.
A dependency from another module supplies target data only.
The loader checks module paths before output to exclude absolute paths and local replacement names.

The identity is the tuple `(path, variant, forTest)`.
The package name is a separate field.
The loader uses object identity for graph visits.

It does not parse or print package IDs.
Different objects with the same public identity cause an error.

| Variant | Condition |
| --- | --- |
| `production` | Empty `ForTest` after exclusion of test executables |
| `internal` | Nonempty `ForTest` equal to `PkgPath` |
| `external` | Path `ForTest + "_test"`, with test files in the directory of the package under test |
| `recompiled` | Other packages with nonempty `ForTest` |

The loader first identifies test executables in test mode.
Go gives each such package the name `main`, an empty `ForTest` and the path of a companion package plus `.test`.

The companion has the same directory.
The executable has one entry in `GoFiles`.
The Go driver gives this cache file a name without the `.go` extension.

The loader excludes this combination.

A suffix alone cannot exclude a real command.
Each variant keeps all its files, including files that also occur in production.

## Source and import evidence

Each entry in `GoFiles` gives one source file per variant.
This includes generated Go source in the module.

The report excludes compiler inputs that occur only in `CompiledGoFiles`.
These inputs can contain imports that the compiler adds for cgo.

The loader matches syntax to source by physical token filename.
It does not pair array indexes.
For each ordinary import it uses `TypesInfo.PkgNameOf(spec).Imported().Path()` as in `fileOf`.

The import map gives the target package for the unquoted literal.
The target path must agree with the typed path.
Each alias, blank import and dot import has its own occurrence.

For a source file that needs preprocessing, the loader reads the original imports with `go/parser` and `ImportsOnly`.
It uses the same package import map for path resolution.
The pseudo-import `C` has kind `cgo` and no module.

Only an original file with a pseudo-import of `C` can use this fallback.
The loader never substitutes generated positions for original positions.
A missing source, unreadable import, missing ordinary syntax or unresolved real import stops inspection.

The anchor is the opening quote or backtick of the path literal.
`FileSet.PositionFor(spec.Path.Pos(), false)` ignores line directives.

Lines and byte columns start at one.
The checker keeps its own position rules.

The loader resolves symbolic links before the `filepath.Rel` check.
It accepts only local relative paths below the physical root.
It uses slash separators in the report.

A source file on a different volume or outside the module stops inspection before import data enter the report.
The ordinary checker also rejects source links that resolve outside the module.
A failed path lookup or invalid in-module position is an error.

The target module path comes from the original `Module.Path`.
A replacement keeps that identity.

`replacement` is `none`, `local` for a replacement without a version, or `module` for a versioned replacement.
No replacement directory goes to the report.

| Kind | Module path | Replacement |
| --- | --- | --- |
| `main` | Selected module | `none` |
| `dependency` | Other module, including a workspace peer | As above |
| `standard` | null | `none` |
| `cgo` | null | `none` |
| `unknown` | null | null |

Missing module evidence without a standard package match gives `unknown`.
A module error stops inspection.

## Import path graph

Path queries and [local reports with build evidence](../docs/architecture-views.md#selected-build) use the same graph of source imports.
Only a path query starts the search.

For each real import, `inspectImport` gives the loader the target object with the occurrence.
The loader keeps the source object, target object and physical site together in memory.

It keeps these associations separate from the public inventory.
File order can change when `finishInspection` sorts the inventory.

The graph uses the package identities from `inspectionEntries`.
The same variant rules apply to targets outside the module.
The variant function uses the package path, `ForTest`, directory and file metadata.

It reads no dependency source files.
The loader uses the companion table from the source load for both groups.
Each object has one identity in this load.

Two different objects with one identity stop the query, even for a terminal target.

| Package evidence | Source | Target | Outgoing edges |
| --- | --- | --- | --- |
| Module inventory entry, including an external test variant | Yes | Yes | Its original source imports |
| Direct import from a module entry with kind `dependency` or `standard` | No | Yes | None |
| Direct import with kind `unknown` | No | Yes | None |
| Pseudo-import `C`, synthetic executable or empty placeholder | No | No | None |

An edge goes from the package with the import to the exact target object of that import.
A `main` target must have an inventory entry for that object.
Only a source import can add a terminal target.

Packages that occur only behind a terminal target are absent from this graph.
The graph has no edges for `C` or compiler inputs alone.

An unknown owner gives a `module` gap.
The typed target still proves the direct import.
The search makes no claim about paths through packages without proof of module membership.

Unknown build settings also stay in the report.
A missing real target, identity or physical site stops the query.

The loader completes all evidence checks before endpoint selection.
The source check comes first.
If the graph has no eligible package for a selector, the command gives the applicable package diagnostic.

This rule also applies to an empty inventory.
The pseudo-import `C` gives no package for either selector.
The command accepts no partial identity or variant pattern.

An incorrect selector format gives a usage error before the load.

### Shortest path

The search uses directed breadth-first search with a first-in, first-out queue.
Each edge has a length of one.
A Go slice and a predecessor map keep each import site with its edge without a graph library or an ID conversion.

For each source, the search sorts all its edges together with `slices.SortFunc`.
The first key is the target identity in inventory order.
The next keys are the relative file path, line and byte column, in that order.

Only the first site for a given edge can occur in the path.
The inventory keeps all occurrences.

The search marks the source when it puts the source in the queue.
For each new target, the search records the predecessor and the site when it adds the target to the queue.
Each identity goes into the queue only once, even in a cycle.

A Go import cycle with a load error stops inspection before the search.

The first visit gives the shortest path with the first sequence of identities in tuple order.
If the queue becomes empty before a visit to the target, the result is `found=false`.

The search follows the predecessors from the target.
The report gives the steps in the opposite order.
The search examines the caller context between packages, during edge processing and during path reconstruction.

Two steps connect only at the same package identity.
The two ends of one edge can have different `forTest` values.
Component membership gives no connection.

```mermaid
flowchart LR
    A[External test of m] -->|x_test.go| B[Helper for test of m]
    B -->|h.go| C[Internal test of m]
    D[Production helper] -->|h.go| E[Production m]
```

In this example, the two copies of the helper use the same file.
The external test has no path to production `m`.

## Report version 1

JSON uses the following field order and types.
A question mark permits null.

All fields are mandatory.
Lists use empty arrays for zero items.
An unknown list is null.

The import path identifies the target package path.
Version 1 does not identify a target variant for a dependency path query.

The version string is independent of the model version.
A change to fields or meanings requires a new version.
New evidence for a nullable field keeps the version, because null still means unknown.

```text
Report  = {version: "1", scope: Scope, gaps: [string], packages: [Package]}
Scope   = {module: string, goVersion: string?, goos: string?, goarch: string?,
           tags: [string]?, cgo: bool?, tests: bool}
Package = {path: string, name: string, variant: string, forTest: string?, files: [File]}
File    = {path: string?, imports: [Import]}
Import  = {path: string, kind: string, module: string?, replacement: string?,
           line: integer?, column: integer?}
```

Production has a null `forTest`.
Other variants give the path of the package under test.

An import inherits its file path from its parent.
The JSON encoder uses compact Go `encoding/json` output with default escaping and one final line feed.

Text uses the following line templates.
Each field in angle brackets uses the same compact JSON value as the JSON report.

Each line ends with one line feed.
Indentation uses two spaces per level.

```text
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=<tests>
gaps <gaps>
package <path> <name> <variant> <forTest>
  file <path>
    import <path> <kind> <module> <replacement> <line>:<column>
```

The first two lines always occur.
Each package, file and import adds one line under its parent.
Both formats use the same ascending order.

Strings use UTF-8 byte order.
Numbers use numeric order.
Null comes first.

- Gap names occur once in name order.
- Packages use identity tuple order.
- Files use path order, then the compact JSON of their sorted imports.
- Imports use path, line, column, kind, module and replacement in that order.

## Path report version 2

Both formats use one result in source-to-target order.
The scope, gaps, field order convention, escaping and line endings follow version 1.
The gaps apply to the full inventory.

Each endpoint gives its identity and its ownership kind.

```text
Report   = {version: "2", scope: Scope, gaps: [string], from: Endpoint,
            to: Endpoint, found: bool, steps: [Step]}
Endpoint = {path: string, variant: string, forTest: string?, kind: string}
Step     = {to: Endpoint, file: string, line: integer, column: integer}
```

The first step starts at `from`.
Each other step starts at the target of the step before it.
Each site identifies the import in the source of that step.

The last step ends at the report target.

| Condition | `found` | `steps` |
| --- | --- | --- |
| Same eligible identity | true | `[]` |
| Different identities with a path | true | One step per import |
| Both identities present without a path in this graph | false | `[]` |

Text starts with the version 1 scope and gaps lines.
The next two lines give the query and its result.
Each step adds one line.

```text
from <path> <variant> <forTest> <kind>
to <path> <variant> <forTest> <kind> found=<found>
  step <path> <variant> <forTest> <kind> at <file>:<line>:<column>
```

## Ownership report version 2

[Decision 0012](../docs/decisions/0012-architecture-discovery.md) gives the purpose of `-suggest`.
[Decision 0023](../docs/decisions/0023-root-package-ownership.md) gives the rule for the root package.

The [Go module layout guide](https://go.dev/doc/modules/layout) gives examples of command and internal directories.
Only the maintainer can decide which packages belong together.

### Model input

Without `-model`, the command reads no model, even if the default file exists.
With this flag, the command opens the module root with `os.OpenRoot`.
The last path must name a regular file below that root.

The path check in `systemReader.validatePath` excludes symbolic links in all segments.
The command uses `validatedModel` with the root file system for schema and semantic checks.
Any error or finding stops the query.

`code.InspectSuggest(ctx, dir, tests, m)` accepts a validated model or nil.
With a model, it compares `m.Module` with `modulePath(dir)` before the Go load.
It also checks the module in the result of `Inspect` before it groups packages.

The inventory supplies all source evidence.
The query needs no second source load and no directory scan.

The following additional errors give status 1 and no report.

| Condition | Standard error line |
| --- | --- |
| File access, file type, symbolic link, YAML, schema or semantic error | `starchart inspect: check the architecture model` |
| Different module paths | `starchart inspect: model module does not match go.mod` |

A module declaration error keeps the root diagnostic.
The command checks arguments before the model and the model before the build.
The common cancellation, load, inventory and output errors apply.

### Directory candidates

Use only the packages of the active module.
A nested module or workspace peer can supply import evidence only.
Use the full production import path as the key.

For internal and external tests, use `forTest`.
A test-only directory thus has one key with `-tests` and none without it.
A recompiled copy supplies evidence only.

Never remove a literal `_test` suffix from a production path.

Collect distinct keys before the first ownership check.
A key outside the module path stops the report with `incomplete package inventory`.
Use slash boundaries for all comparisons.

Check the context between packages.

The root package uses the same rules as the other packages.
Its directory is `.`, and only a layer with that directory owns it.
It has no effect on the groups below it.

With a model, use `model.LayerOf` and the checker owner lookup with `model.MatchPattern`.
Keep exact and subtree matches, including the base of each subtree.

| Package | Assignment or gap | Candidate directory and reason |
| --- | --- | --- |
| Declared owner | Assignment with layer and component IDs | None |
| Declared layer without an owner | `missing-component` with layer ID | Declared directory with `missing-component` |
| Outside all declared layers | `missing-layer` with null layer ID | Directory rule below |
| No model | None | Directory rule below |

Keep each ownership gap even if the package also gives an unresolved item.
The directory rule uses the import path after the module prefix and the next slash, or `.` for the root package.
Apply the first applicable row.

| Relative path | Directory | Reason |
| --- | --- | --- |
| `.` | `.` | `root-package` |
| First segment is `cmd` or `internal` and that segment has a package | First segment for the full group, even for a parent alone | `parent-package` |
| First segment is `cmd` or `internal` without a package | First two segments | `second-directory` |
| All other paths | First segment | `first-directory` |

Check each proposed directory against `layers[].directory` in the schema of the model version.
The [version 1 schema](../schema/model.schema.json) has the pattern `^[a-z]+(-[a-z]+)*(/[a-z]+(-[a-z]+)*)*$`.
The [version 2 schema](../schema/model-v2.schema.json) also accepts `.`.

Thus the root package is unresolved with reason `invalid-directory` for a version 1 model.

Use `model.Within` to check for a declared layer below the proposed directory.

For each package without an owner, the first failure gives one unresolved item with the selected directory.

| Failure | Reason |
| --- | --- |
| The proposed directory fails the schema check | `invalid-directory` |
| The proposed directory contains a declared layer | `layer-overlap` |
| The exact path fails the component package schema or the model import path rules | `invalid-package` |

The exact path must pass the package pattern check and `module.CheckImportPath`.
The directory and package checks use the schema of the model version, or the version 2 schema without a model.
A schema engine error stops the report with `incomplete package inventory`.

Group only the remaining packages without owners by directory.
Give one candidate component per group with exact paths and no wildcard.

Use the layer ID for an existing layer and null for a new layer.
Do not split, rename or extend a declared layer.

The schema package checks the two values with the compiled model subschemas.
The model package supplies these checks to the code package.
This dependency keeps the schema in one place.

The directory candidates need only a set of keys and groups by directory.
The checker and the query use the same owner lookup.

| Packages relative to the module | Result without a model |
| --- | --- |
| `.`, `api` | One group at `.` and one group at `api` |
| `api`, `api/v2`, `api/v2/x`, `apix` | `api` for the first three packages and `apix` for the last |
| `internal/a`, `internal/a/b`, `internal/a/b/c`, `internal/d` | `internal/a` and `internal/d` |
| `cmd`, `cmd/a`, `cmd/b/x` | One group at `cmd` |
| `internal`, `internal/v2/x` | One group at `internal` |
| `internal/v2/x` alone | Unresolved directory `internal/v2` |

Deeper parents cannot cause overlap because the rule selects at most two segments.
Only the proposed layer directory needs the directory pattern.
A declared layer always takes precedence.

Unobserved declarations stay in the model and can prevent overlap.
They add no packages to the inventory.

### Import groups

The import groups use the production imports between packages of the module.
The directories and the declared owners do not change the groups.

A test variant supplies no import to a group.
The groups are thus the same with and without `-tests`.
A package without a production variant is in no group.

With a model, omit each test support package and its imports, as in the [component report](#measurement).

Give each package one reason. Apply the first applicable row.

| Package | Group | Reason |
| --- | --- | --- |
| Root package | New group | `root-package` |
| Package with the name `main` | New group | `main-package` |
| No importer | New group | `no-importer` |
| Importers in two or more groups | New group | `several-importer-groups` |
| All importers in the group of a root or `main` package | New group | `program-importer` |
| All importers in one other group | That group | `one-importer-group` |

The first package of a new group is its head. The path of the head is the ID of the group.

A `main` package assembles the program, and the root package cannot belong to a layer.
Neither package thus takes other packages into its group.

An import from a different group always enters at the head, and the head reaches each package of its group.
Thus a cycle between groups needs a cycle between packages, which Go prohibits.
Each connection between groups therefore has one direction.

The rule has no threshold, no score and no random choice.
One visit to each package finds its group from the groups of its importers.
A cycle in the inventory stops the report with `incomplete package inventory`.

An `unknown` import kind or a main-module import without a source site also stops the report, because the target or site is necessary.

### Connections and alternatives

`componentMeasurement` groups the import sites of the [component report](#measurement).
The query gives it the group of each package instead of the component.

It returns the imports within each group and the connections between groups, with all source sites.
A connection from group A to group B shows that A uses B. This is the observed layer direction.

A head with the reason `several-importer-groups` or `program-importer` can also join a group that imports it.
The report gives one alternative for each such group.
A head with a declared component has no alternative, because its owner stays the same.

An alternative can cause a cycle if the joined group also reaches the head through a different group.
`cycle` gives the group IDs of one shortest path of this type, or an empty list.
`searchInspectionPaths` finds this path without the direct connection.

`limits` gives the [model limits](#limits-of-the-model) that apply to the combined packages of the two groups.

### Comparison

The report compares the groups with two other sets of boundaries.
The `directory` basis for groups, differences, cycles and limits uses production packages only, so `-tests` does not change them.

| `basis` | Boundary of a package |
| --- | --- |
| `directory` | The directory of its declared layer, or the directory rule on production packages. The root package has `.`. |
| `component` | The declared component. Packages without an owner are not in this comparison. |

Each difference has one `kind`.

| `kind` | Condition | `id` | `parts` |
| --- | --- | --- | --- |
| `group-spans` | One group has packages in two or more boundaries | Group | Boundaries |
| `boundary-splits` | One boundary has packages of two or more groups | Boundary | Groups |

`imports` gives the evidence: each import between two parts in the item `id`, with its sites.
An empty list shows that no direct import connects the parts.
The reason of each package then explains its group.

### Cycles

Directories and components can have cycles, because one boundary can contain unrelated packages.
For the `directory` basis, use the boundaries of the comparison.
For the `component` basis, each package without an owner needs a proposed boundary.

| Declared components in its group | Boundary of a package without an owner |
| --- | --- |
| None, or two or more | Its group |
| One | That component |

The root package has the boundary `.` in the two bases.

`explainEdges` finds the connections that have a return path.
Connected results make one cycle item. The report gives two alternatives for each item.

- `join` lists the boundaries that can become one boundary. `joinLimits` gives the [model limits](#limits-of-the-model) that apply to all packages in those boundaries.
- `divide` lists the groups of the packages in these connections. These groups have no cycle.

A removed import can also break the cycle. `connections` gives the sites.

### Limits of the model

A component must be in one layer, a layer has one directory, and the model permits no cycles.
`limits` lists each condition that prevents a direct declaration of the group as one component.

| Limit | Condition |
| --- | --- |
| `no-common-layer` | No single valid, non-overlapping layer can contain all packages of the group |
| `isolated-layer` | The group connects to another group in the same declared isolated layer |
| `several-components` | The packages have two or more declared components |
| `invalid-directory`, `layer-overlap`, `invalid-package` | A package of the group fails the production candidate check with this reason |

An item in `cycles` is also a proposal that the model cannot express.
An empty `limits` list gives no permission.

### Declared owners

`assignments` and the directory candidates keep their version 1 rules.
A group shows the declared component of each package and never changes it.

For packages without an owner, `owners` gives the possible component:

- With no owner, the group is a candidate for a new component.
- With one owner, these packages are candidates for that component.
- With two or more owners, the maintainer selects one of them or a new component.

### Report fields

The command gives status 0 for a complete report, including empty lists and unresolved packages.
JSON uses the following field order.

```text
Report = {query: "suggest", version: "2", scope: Scope, gaps: [string], model: bool,
          assignments: [Assignment], ownershipGaps: [Gap], candidates: [Candidate],
          unresolved: [Item], groups: [Group], connections: [Edge],
          differences: [Difference], cycles: [Cycle], packages: [Package]}
Assignment = {path: string, layer: string, component: string}
Gap = {path: string, layer: string?, reason: string}
Candidate = {directory: string, layer: string?, packages: [string], reason: string}
Item = {path: string, directory: string?, reason: string}
Group = {id: string, packages: [Member], owners: [string], usedBy: [string], uses: [string],
         imports: [Pair], limits: [string], alternatives: [Alternative]}
Member = {path: string, directory: string, component: string?, reason: string}
Alternative = {join: string, cycle: [string], limits: [string]}
Difference = {basis: string, kind: string, id: string, parts: [string], imports: [Pair]}
Cycle = {basis: string, join: [string], joinLimits: [string], divide: [string], connections: [Edge]}
```

`Edge` and `Pair` are the types of the [component report](#output).
In `connections`, the endpoints of an `Edge` are group IDs. In a cycle, they are boundaries.

In a group, `imports` gives the internal connections. `usedBy` and `uses` select its external connections.

Version 1 had no `groups`, `connections`, `differences` or `cycles`.

All fields are mandatory.
A question mark permits null.
Empty lists use `[]`.

The `model` field indicates an explicit model.
Without a model, `assignments` and `ownershipGaps` are empty.
The `scope`, `gaps` and final `packages` fields retain the full version 1 inventory.

Only inventory gaps go in `gaps`.
A directory candidate gives one `components[].packages` list.
Only a null layer calls for a new `layers[].directory`.

Text starts with these lines in order.
Each list gives one line per entry.

```text
query "suggest" version="2"
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=<tests>
gaps <gaps>
model <model>
assignment <path> <layer> <component>
ownership-gap <path> <layer> <reason>
candidate <directory> <layer> <packages> <reason>
unresolved <path> <directory> <reason>
group <id> owners=<owners> usedBy=<usedBy> uses=<uses> limits=<limits>
  member <path> <directory> <component> <reason>
  import <from> <to>
    site <file>:<line>:<column>
  alternative join=<join> cycle=<cycle> limits=<limits>
connection <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
difference <basis> <kind> <id> <parts>
  import <from> <to>
    site <file>:<line>:<column>
cycle <basis> join=<join> joinLimits=<joinLimits> divide=<divide>
cycle-connection <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
```

The `cycle-connection` lines follow their `cycle` line.
Text contains each value of the JSON report.

The version 1 package, file and import lines follow the last group of lines.
Both formats use the inventory encoding, line endings and order for evidence.

Sort candidates by directory and their package lists by full path.
Sort assignments, ownership gaps and unresolved items separately by full path.

Sort groups by ID, members by path and alternatives by `join`.
Sort differences by `basis`, `kind` and `id`, and cycles by `basis` and `join`.
Sort each list of strings by value, except `cycle`, which follows the path.

All string comparisons use ascending UTF-8 byte order.

Each import stays with its source variant, file, site and target module.
No observation gives a permission or a test exception.

## Component report version 4

### Selection and model input

`starchart inspect -components` shows direct dependencies for all components.
`starchart inspect -components -component code -json` selects the component with ID `code`.

The query accepts no operands.
It rejects true `-tests`, true `-path`, true `-suggest`, `-symbol`, `-callers`, `-callees`, `-to`, `-type` and `-interface`.

Only true `-components` permits `-component`.
An empty ID is a usage error.
Without `-component`, the report includes all components.

These argument checks precede file access.
The common usage error and help rules apply.

The command reads `architecture/model.yaml` from the module root through `validatedModel`.
The ordinary check and `view` read the same default file with the same function.

The YAML, schema and semantic checks also apply to components outside the selection.
Overlapping ownership patterns give model findings before the build.

### Measurement

The command gives the context, module directory, valid model and optional ID to `code.InspectComponents`.
An empty component list or an unknown ID stops the query before the load.
Otherwise, this function calls `Inspect(ctx, dir, false)` once.

The module path in the model must equal `scope.module`.

The checker alone compares imports with permissions.
A dependency without a declaration still contributes to the measurement.

1. Start with one row per model component, including components without active packages.
2. Use the checker test support predicate on each production package.
   Omit each matching package and all its imports.
3. Assign each other package to exactly one component with the shared checker ownership function.
   Use `model.MatchPattern` for both predicates.
   Keep the assignment by package path, even for packages without imports.
4. Examine the imports of each assigned package.
   Ignore `standard`, `dependency` and `cgo`.
   Stop on `unknown` because module membership is necessary.

   For `main`, omit targets in the test support set.
   Require an assignment for each other target.
5. Group the imports by ordered owner pair, then by ordered package pair.
   Keep each distinct physical site once per package pair.
   Put the pairs of one owner with itself in `internal` and all others in `edges`.

   Use the relative file path, one-based line and one-based byte column of the import literal.
6. For each owner pair in `edges`, add the target ID to the source outgoing list.
   Add the source ID to the target incoming list.
   Each count is the length of its list.
7. For each component, divide the outgoing count by the sum of the two counts.
   A zero sum gives a null ratio.
8. Join the two packages of each pair in `internal`, without regard to its direction.
   Each set of connected packages is one group of its component.
   A package without such a pair is a group with one package.
9. Find the return path of each item in `edges`.
   Join the items that have a return path if they share a component.
   Each result is one [cycle](component-comparison.md#cycles) with its components as members.
   Its path is its first item in `edges` with the return path of that item.
10. Apply the exact ID selection after all checks and counts.
    Keep the selected row and each `edges` or `internal` item with that ID at either end.
    Keep each cycle with that ID as a member.
    Keep all assignments, test support patterns, scope fields and inventory gaps.

The package index avoids a pattern search for each import.
Go maps and sorted slices suffice for the groups.

The search for connected packages is the search that also joins the edges of a [boundary cycle](#cycles).
Its time increases with the number of packages and pairs.

Storage increases with the number of components, packages, pairs and sites.
No component matrix or second build is necessary.
The [cycle search](component-comparison.md#cost) examines each edge.

### Output

The field order is as follows.

`Scope`, null values, escaping and line endings follow [inventory version 1](#report-version-1).
All fields are mandatory.

Empty result lists are `[]`.
Only an absent filter gives a null `component` at the report level.

```text
Report     = {query: "components", version: "4", scope: Scope, gaps: [string],
              testSupport: [string], component: string?, assignments: [Assignment],
              components: [Component], edges: [Edge], internal: [Edge],
              cycles: [Cycle]}
Assignment = {package: string, component: string}
Component  = {id: string, incoming: integer, outgoing: integer, outgoingRatio: number?,
              incomingFrom: [string], outgoingTo: [string], groups: [[string]]}
Edge       = {from: string, to: string, imports: [Pair]}
Pair       = {from: string, to: string, sites: [Site]}
Site       = {file: string, line: integer, column: integer}
Cycle      = {members: [string], path: [Edge]}
```

`testSupport` gives the model patterns.
`tests` is false.
An isolated component has two zero counts, two empty neighbor lists and a null ratio.

`outgoingRatio` is the nearest 64-bit floating-point value, from 0 to 1.
A null value means that the ratio is undefined.
A neighbor in both directions occurs in both counts, so it adds two to the denominator.

`groups` gives the package paths of each group. Each package of the component occurs in one group.
A component without packages in this build has an empty list.

Both packages of an `internal` pair are in the same group, so `internal` gives the edges and sites of each group.

Edge endpoints are component IDs.
Pair endpoints are package paths.
Both use the import direction.

An `internal` item has the same component at both ends.
It gives the imports between packages of that component and adds nothing to the neighbor counts.
Comparison needs these imports to separate a new import from an ownership change.

`cycles` gives all cycles of the build. An empty list means that no component has a path back to itself.
The `path` of a cycle starts and ends at its first member and can omit members.

Each step gives the complete edge.

Version 3 had no `cycles`.
Version 2 had no `outgoingRatio` and no `groups`, and its text omitted `internal`.
Version 1 had no `internal` list and no evidence for the two build settings.

The report has no size limit. `groups` adds each package path one more time, and `cycles` repeats an edge one time at most.
The [base report](component-comparison.md#read) of a comparison keeps its limit of 8 MiB.

Both formats use ascending UTF-8 byte order for strings and numeric order for integers.

Sort patterns and neighbor IDs by value, assignments by package and components by ID.
Sort edges and package pairs by `from`, then `to`.
Sort sites by file, line and column with `compareSemanticSite`.

Sort the packages of a group by path and the groups of a component by their first package.
No two groups have the same first package, because each package is in one group.

Sort the members of a cycle by value and the cycles by their first member.

```text
query "components" version="4"
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=false
gaps <gaps>
testSupport <testSupport>
componentFilter <component>
assignment <package> <component>
component <id> incoming=<incoming> outgoing=<outgoing> outgoingRatio=<outgoingRatio> incomingFrom=<incomingFrom> outgoingTo=<outgoingTo>
group <id> <packages>
edge <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
internal <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
cycle <members>
path <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
```

The first five lines always occur.
Each item in the remaining lists adds one line at the level shown.

The `group` lines of a component follow its `component` line.
The `path` lines of a cycle follow its `cycle` line, with one line for each step.

The command uses `renderSemanticHeader` and `inspectionLine` for text.
Each variable field is a compact JSON value.
The JSON encoder uses default escaping.

The [common stream rules](#command-interface) apply to both formats.

### Failures

The build load checks for cancellation before it starts.
The measurement checks the context between packages, and the command checks it before output.
Cancellation gives `inspection canceled`.

The common load and write errors apply.

After argument checks, the first failure stops the report with status 1.
The messages below use the common prefix and one line feed.

| Condition | Message |
| --- | --- |
| Model file error | `cannot read architecture/model.yaml` |
| Model decode error | `cannot parse architecture/model.yaml` |
| Valid model with an empty component list | `model has no components` |
| Requested ID absent from the model | `component not in model` |
| Model and build module paths differ | `model module does not match go.mod` |
| Production package without a component | `package has no component; run starchart for details` |
| Unknown import kind, absent main target or missing site on a measured import | `incomplete package inventory` |

For model findings, the command uses the `view` format instead of a fixed message.
It writes each sorted `safeFinding` to standard error, then `starchart: N findings` or `starchart: 1 finding`.
Each output ends with a line feed.

A failed diagnostic write stops further output.
No raw file, loader or parser error goes to the caller.

### Component data flow and protection

The [build data flow](#data-flow-and-protection) also applies to this query.

```mermaid
flowchart LR
    Caller[Developer or CI]
    subgraph Workspace[Workspace boundary]
        Model[(Model file)]
        Source[(Module files)]
    end
    subgraph Process[Starchart process]
        CLI[Command]
        Validate[Model validation]
        Load[Production inspection]
        Measure[Component measurement]
    end
    Go[Go toolchain]
    Caller -->|Flags| CLI
    CLI -->|Default model name| Validate
    Model -->|YAML| Validate
    Validate -->|Model or findings| CLI
    CLI -->|Model and selection| Measure
    Source -->|Module and source| Load
    Load -->|Package query| Go
    Go -->|Build evidence| Load
    Load -->|Inventory and gaps| Measure
    Measure -->|Report or error category| CLI
    CLI -->|Report on stdout| Caller
    CLI -->|Diagnostics on stderr| Caller
```

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Caller flags change the build | Only the fixed production query reaches Go | Invalid flags fail before a load |
| Arguments select other files | The report has one fixed model path. Only a [trial](component-trial.md#data-flow-and-protection) reads a second model, below the module root. | A path outside the module root is a usage error |
| A model gives false ownership | Full validation and module equality | Overlap, foreign modules and missing owners stop output |
| A filter hides incomplete evidence | All assignments and imports precede selection | An unknown import outside the selection stops output |
| Repeated sites change a measure | One edge per ordered owner pair and one pair per two packages | Duplicate sites leave the counts, the ratio and the groups unchanged |
| Test code joins separate groups | Test files and test support packages give no pair | A test support package that imports two groups leaves them separate |
| Names add terminal lines | JSON fields and safe findings | Quotes and newlines preserve the output layout |
| Interrupted work gives false results | Context checks and checked writes | Cancellation and short writes give status 1 |

A symbolic link at the model path can select a file outside the module.
The caller must trust the model file and keep the checkout stable.
Large models and inventories can exhaust job resources.

Reports also disclose ownership and test support patterns.
The caller must protect reports and diagnostics.

## Data flow and protection

```mermaid
flowchart LR
    User[Developer or CI]
    subgraph Process[Starchart process]
        CLI[Command]
        Code[Package inspection]
        Facts[(Inventory in memory)]
        Model[Model validation]
        Owners[Ownership query in internal/code]
        Groups[Import groups in internal/code]
        CLI -->|Explicit local file| Model
        Model -->|Validated model or error| CLI
        CLI -->|Optional model and context| Owners
        Facts -->|Packages and build evidence| Owners
        Owners -->|Production imports, directories and owners| Groups
        Groups -->|Groups, connections, differences and cycles| Owners
        Owners -->|Ownership report or error category| CLI
        Edges[(Source import graph in memory)]
        Search[Package path search]
        CLI -->|Context, directory, tests| Code
        CLI -->|Context and two identities| Search
        Code -->|Package objects and physical sites| Edges
        Edges -->|Identities and directed edges with sites| Search
        Facts -->|Scope and gaps| Search
        Search -->|Path report or error category| CLI
        Code -->|Sorted facts and gaps| Facts
        Facts -->|Inventory| CLI
        Code -->|Error category| CLI
    end
    subgraph Build[Go toolchain boundary]
        Go[Go driver and build tools]
        Cache[(Go caches)]
        Go -->|Build data| Cache
        Cache -->|Packages| Go
    end
    subgraph Input[Workspace boundary]
        Files[(Module and workspace files)]
        YAML[(Optional model file)]
    end
    Proxy[Dependency services]
    User -->|Arguments| CLI
    User -->|Build environment| Code
    YAML -->|Model bytes| CLI
    Files -->|Module declaration and source| Code
    Files -->|Build inputs| Go
    Code -->|Package queries and environment| Go
    Go -->|Package metadata and compilation inputs| Code
    Go -->|Dependency requests| Proxy
    Proxy -->|Dependencies| Go
    CLI -->|Report on stdout| User
    CLI -->|Help or diagnostic on stderr| User
```

The protected data include source text, credentials, local paths and the integrity of the inventory.
The command writes no project files.

Go can run build tools, update caches and contact dependency services.
The command gives no isolation from those actions.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| A model path can select a foreign file | Root file system and regular file check | A traversal or link fails. A local file succeeds. |
| A false declaration can replace an owner | Schema, semantic and module checks before grouping | Invalid and foreign models fail. A valid subtree keeps its owner. |
| A layer at the module root can hide a child package without an owner | The layer `.` owns only the root package | A child package outside each layer keeps its `missing-layer` gap |
| Import evidence can appear to give permission | Separate candidate, connection and inventory fields | The ordinary check rejects an import after adoption without grants. |
| Import evidence can replace a declared owner | A group shows owners but does not assign them | A group with two owners leaves both assignments unchanged |
| A test import can change a group | Only production variants supply imports to groups | A test import between two groups leaves the groups unchanged |
| Incomplete evidence can give a false group | An unknown import kind or a failed load stops the report | Each case gives status 1 and no report |
| Caller arguments can disclose data in errors | Fixed diagnostics exclude arguments and raw errors | Invalid options and load errors with marker text leave no marker on either stream |
| Selectors can change a Go query | Only the search receives the identities | A flag or pattern in a selector gives status 2 |
| A shared path can connect different test copies | Each source import supplies its target object | A test copy cannot use an import from a different copy |
| A dependency can import a module package | Only inventory entries supply outgoing edges | A workspace peer can be the target, but a path through that peer gives `found=false` |
| Workspace names can corrupt the report | JSON escaping protects both formats, and invalid UTF-8 stops inspection | Names with quotes and control characters preserve record boundaries |
| Workspace links and line directives can give false sites | Physical paths and unadjusted positions protect site identity | Outside source links stop the report, and a line directive leaves the byte column unchanged |
| An empty `GOFLAGS` hides a saved overlay or saved tags | An empty process value selects the saved value, as in `cmd/go` | A saved overlay with an empty `GOFLAGS` stops the load |
| The Go installation supplies an overlay or tags | The shared resolution reads its `go.env` file last | An overlay there stops the load, and tags there enter the report |
| A toolchain file gives a false version | Only a valid Go version enters the report | An absent or invalid `VERSION` file leaves the gap |
| Hidden settings can add tags to the build | A setting that adds other tags leaves `tags` unknown | `-race` or a value for `GOAMD64` leaves the gap |
| Build settings can mix incompatible files | One typed load supplies the inventory | Opposite targets give separate file sets, and repeated loads give identical bytes for fixed inputs |
| An older Go command gives a false language version | The loader starts the selected Go command directly and keeps its standard library | An older command and a direct command give equal reports. A type error in the module still stops the load. |
| A toolchain error can disclose paths and environment values | One fixed message replaces the output of the Go command | An unavailable toolchain and a private `GOPROXY` value leave no marker on either stream |
| Build tools can read secrets or send private data | Untrusted builds need an isolated job without credentials and with restricted network access | An offline job with local dependencies needs no reservation token |
| Build tools can exhaust memory or time | The job limits resources, and the loader uses the interrupt context | Cancellation stops output |
| An output error can leave incomplete data | Consumers check status before use | Failed and short writes give status 1 |

Ownership reports also disclose matching layer and component IDs.
The caller must keep the model file stable during the path check and read.

Reports disclose package names, module paths and relative file names by design.
The caller controls access to reports.

Changes to files during a load can invalidate results.
A stable checkout and a trusted Go installation are necessary.
