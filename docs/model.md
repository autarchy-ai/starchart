# Architecture model, versions 1, 2 and 3

The model describes one Go module. The default model is `architecture/model.yaml`.

The `version` field selects the JSON schema that defines the format: [version 1](../schema/model.schema.json), [version 2](../schema/model-v2.schema.json) or [version 3](../schema/model-v3.schema.json).

Version 2 has all the version 1 fields and two more prohibitions for rules.
It also has more [source selectors, exceptions and permitted packages](#rule-sources) for rules.
Version 3 has all the version 2 fields and `forbid_call_paths`, which forbids direct call paths in the active build.

It can also declare the builds that have [declared Go interfaces](#exported-apis).
It also accepts more [Go paths and symbols](#go-paths-and-symbols) and the layer directory `.` for the package at the module root.

In versions 2 and 3, each name, technology, description, reason and fix must contain a character that is not white space. Version 1 also accepts text that is only white space.

The checker also applies the semantic rules on this page.
For steps to create a model, see the [task guide](check-module.md#set-up-the-model).

## Contents

| Element | Content |
| --- | --- |
| `version` | The model format version. The value is the integer `1`, `2` or `3`. |
| `module` | The Go module path. |
| `system`, `people`, `external_systems` | The C4 context. Each element has an `id`, a `name`, and a `description`. |
| `relationships` | Connections between elements and containers. Each has `from`, `to`, `description`, and optional `technology` fields. |
| `containers` | Deployable or runtime units. Each has an `id`, a `name`, a `technology`, and a `description`. |
| `layers` | Package groups. Each has an `id`, a `directory`, a `description`, a `uses` list, and an `external` list. In versions 2 and 3, `directory` can be `.`, which owns only the package at the module root. Each external entry has a `path` and a `reason`. The optional `isolated` field prohibits dependencies between components in the same layer, but not in test files. |
| `components` | Package owners. Each has an `id`, a `description`, a list of `containers`, and a list of `packages`. The optional `depends_on` and `modules` lists permit dependencies on other components and external modules. |
| `test_modules` | External modules that test files can import. |
| `test_support` | Optional list of test support package patterns. Examples include shared fakes and conformance suites. |
| `rules` | Rules for imports, symbols, import paths, call paths, and methods. Each rule has an `id`, a `description`, a `scope`, and a `fix` message. The `scope` selects the [sources](#rule-sources) and has a `test_files` flag. Each rule has one or more [prohibitions](#prohibitions). The optional `except_components` list excludes components from the rule. |
| `api_configurations` | Optional list of Go builds, in versions 2 and 3. Each has an `id`, a `goos`, a `goarch`, and an optional `tags` list. See [Exported APIs](#exported-apis). |

## Prohibitions

Each prohibition is a list with one or more different entries.

| Field | Version | Entry | Finding |
| --- | --- | --- | --- |
| `forbid_imports` | 1, 2 and 3 | Import pattern | A direct import that matches the pattern. |
| `forbid_symbols` | 1, 2 and 3 | Builtin function or `importpath.Name` | A use of the symbol. |
| `forbid_reachable` | 2 and 3 | Package pattern in this module | An import path from a package in the scope to a package that matches the pattern. |
| `forbid_call_paths` | 3 | Package pattern in this module | A direct call path from a package in the scope to a function of a package that matches the pattern. |
| `forbid_methods` | 2 and 3 | `package`, `receiver` and `method` | A use of the method. |

This version 2 rule has the two new prohibitions.

```yaml
- id: service-storage
  description: The service must use the public API.
  scope:
    layers: [service]
    test_files: false
  forbid_reachable: [example.com/m/internal/store/...]
  forbid_methods:
    - package: example.com/m/api
      receiver: Client
      method: Delete
  fix: Use the public read operation.
```

In a method entry, `package` is the exact import path of the package that declares the type.
The package can be in this module, in a dependency or in the standard library.

The `receiver` is the name of the type, without a pointer star or type arguments.
The `method` is an exported name.

### Rule sources

A `scope` selects packages with one or more lists. Version 1 has only `layers`, and that list is mandatory.
In versions 2 and 3, one of the three lists is sufficient.

| Field | Version | Packages |
| --- | --- | --- |
| `scope.layers` | 1, 2 and 3 | Packages of these layers. |
| `scope.components` | 2 and 3 | Packages of these components. |
| `scope.packages` | 2 and 3 | Packages of the module that match these patterns. |
| `except_components` | 1, 2 and 3 | The rule does not apply to these components. |
| `except_packages` | 2 and 3 | The rule does not apply to packages that match these patterns. |
| `except_test_components` | 2 and 3 | The rule does not apply to the test files and test support packages of these components. |

The checker combines the lists as follows:

- **Any:** a package must match only one entry of a list.
- **All:** a package must match each list that the scope contains.
- **Exclusion:** one matching exception excludes the package from the rule.

For example, this scope selects the packages of the `service` layer below `example.org/m/service/orders`.

```yaml
scope:
  layers: [service]
  packages: [example.org/m/service/orders/...]
  test_files: true
```

An external test package has the path of the package under test.
A package without a layer gives a `layer` finding, and no rule applies to it.

### Permitted packages

In versions 2 and 3, `permit_packages` lists patterns that `forbid_imports`, `forbid_reachable` and `forbid_call_paths` of the same rule do not include.
A forbidden import or call path cannot go through a permitted package, unless that package is the source.
With more than one permitted package, a path through any one of them is sufficient.

```yaml
- id: storage-boundary
  description: The order and billing services use only the public storage API.
  scope:
    components: [orders, billing]
    test_files: false
  forbid_imports: [example.org/m/storage/...]
  forbid_reachable: [example.org/m/storage/...]
  permit_packages: [example.org/m/storage/api]
  forbid_methods:
    - package: example.org/m/storage/api
      receiver: Client
      method: Purge
  fix: Use a permitted operation of the public storage API.
```

A permission has no effect on `uses`, `depends_on`, `external`, `forbid_symbols`, `forbid_methods` or a different rule.

A rule permits each symbol and method that it does not name.
A public function can return a type of a private package. To prohibit a method of that type, name it in `forbid_methods`.

### Several rules

The checker applies each rule independently, and the code must obey all rules that apply to it.
Each broken rule gives its own finding with its ID, its evidence and its fix.
The order of the rules has no effect.

An exception or a permission changes only its own rule.

## Matching

- A package pattern or import pattern matches its base path. A pattern that ends in `/...` also matches each path below the base path.
- An external pattern stops at a module boundary. Each nested module or `/vN` version needs its own external entry.
- A path match ends at a path segment boundary. The path `k8s.io/apiserver` is outside `k8s.io/api/...`.
- A forbidden symbol matches an exact name. The code check reads uses of builtin functions and package-level functions and variables from other packages. It names a function of the `unsafe` package by its qualified name, for example `unsafe.Sizeof`.
- A forbidden method matches one declaration. A method with the same name on a different type does not match.
- A use of a promoted method matches the type that declares the method. A type alias or a type that only embeds the method matches nothing.
- An interface method matches uses through that interface. It does not match the methods that implement it.

## Go paths and symbols

Version 2 accepts each path and symbol that meets the Go rules in [model checks](#model-checks). The version 1 schema is narrower.

| Value | Version 1 | Version 2 |
| --- | --- | --- |
| Module path without a slash, for example `example.com` | Rejected in `module` | Accepted |
| `~` in the path in `module` | Rejected | Accepted after the first slash |
| `+` in an import path, a package pattern or a symbol path | Rejected | Accepted |
| `_` or `~` before the first slash of an import path or a package pattern | Rejected | Accepted |
| Symbol name with letters or digits outside ASCII, for example `example.com/text.Écrire` | Rejected | Accepted |
| Layer directory `.` for the package at the module root | Rejected | Accepted |

To use these values in a version 1 model, change the model to `version: 2`.

## Model checks

The model must contain one YAML document. The checker reports schema findings by JSON pointer.
It checks the rules below when the model meets the schema.

- The system, people, external systems, containers, and components have unique IDs in one group. Layers, rules, and API configurations each have their own group of unique IDs.
- Each relationship connects two different elements or containers. Each other reference uses an ID from the applicable group.
- Layer directories cannot overlap. Layer uses and component dependencies cannot contain cycles or references to themselves.
- Module paths, package patterns, and forbidden import patterns must have valid Go paths. Component and test support package patterns must name paths in the module.
- External entries in a layer have distinct paths outside the Go standard library.
- All package patterns for a component must belong to one layer. A component cannot use `<module>/...`, because `.` owns only the root package. Component package patterns cannot overlap.
- A component in an isolated layer cannot depend on another component in the same layer.
- If a component depends on a component in a different layer, its layer must list that layer in `uses`.
- A forbidden symbol must name a builtin function or use `importpath.Name` with an exported `Name`.
- The patterns of `forbid_reachable`, `forbid_call_paths`, `scope.packages` and `except_packages` must name paths in the module. Only a final `/...` can contain `...`.
- A `permit_packages` pattern must have a valid Go path. Only a final `/...` can contain `...`.
- A permission cannot include all of a prohibited pattern of its rule.
- A permission must have an effect. It must have a package in common with `forbid_imports`, or name a path in the module when the rule has `forbid_reachable` or `forbid_call_paths`.
- A rule with `except_test_components` must have `test_files: true`.
- In versions 2 and 3, each scope entry must have a package in common with the other lists of the scope.
- In versions 2 and 3, a rule cannot exclude all packages of a scope entry. Its exceptions can cause this condition. With `test_files: false`, an entry that contains only test support packages also causes it.
- A forbidden method must have a valid import path without `...`, a Go type name and an exported method name.

## Code checks

The model checks compare patterns and do not read the code.
Thus a valid pattern in a rule can match no package, and this condition gives no finding.

A model finding stops the check before the checker loads packages.
A design record finding does not. The checker reports record and code findings together.

The checker loads the module's packages and test files with `golang.org/x/tools/go/packages`. It checks the rules below.

- The module path in `go.mod` must match `module` in the model.
- Each package must belong to a layer. In versions 2 and 3, a layer with directory `.` owns only the package at the module root and no child directory.
- To import a package in a different layer, the importing layer must list that layer in `uses`.
- To import a package from another module, the layer must have a matching `external` entry.
- If the model has components, each package must have a component. Each component package pattern must match at least one package.
- To import a package in a different component, the importing component must list that component in `depends_on`. This rule does not apply to test files.
- To import a package from another module, the importing component must also list that module in `modules`.
- Test files can import packages from `test_modules` without a layer or component entry.
- Test files can import packages of other components without a component dependency, also in an isolated layer. The layer check still applies.
- Only test files and test support packages can import test support packages.
- Each `depends_on` entry and each `external` entry must have a [use in the code](#unused-dependencies).
- A rule applies to the [sources](#rule-sources) that its `scope` selects and its exceptions do not exclude. For test files and test support packages, `test_files` must also be `true`.

Import and symbol findings use file paths relative to the module root and physical line numbers.
Go `//line` directives do not change these locations.

The checker first loads packages for the operating system and architecture in its Go environment.
A build constraint or file name suffix can exclude a Go file from that load.

For an excluded file, the checker selects the first matching port from its Go 1.27 port list.
It gives priority to first-class ports. It loads the package for that port with cgo disabled.

The go command selects the files for each port with the effective build settings of that port.
These settings include the tags in `GOFLAGS` and the architecture feature tags of the port, for example `amd64.v1`.

Each excluded file can cause a maximum of one more load. The checker adds the new files from each load.

A name in a shared file can refer to a different symbol on each port.
Thus the checker also adds the new symbol uses of the files that it read before.

The checker reports files and directories that it cannot read.
Examples include a file with the `ignore` build tag and a file that needs cgo on a different port.

If all files of a package are excluded, the checker still checks the other packages.
It reports the excluded files as `unread-path` findings.
Syntax, type and import errors still stop the load.

The `go` command selects a toolchain from `GOTOOLCHAIN`, `go.mod` or `go.work`.
If that toolchain is not available, the check stops with status `1` and this message:

```text
starchart: the selected Go toolchain is not available: run "go list ./..." in the module directory for the cause
```

### Unused dependencies

An `unused-dependency` finding names the component or the layer, and the entry that the code does not use.
Its location is the model file.

| Entry | Use |
| --- | --- |
| A component in `depends_on` | A production file of the source component imports a package of that component. |
| A path in `external` | A file of a package in the layer, also a test file, imports a package that the entry [matches](#matching). |

Here, a production file is each file whose name does not end in `_test.go`. This includes files of test support packages and generated files in the module.

An import in one file is sufficient, also if only one port selects that file.
If two `external` entries match the same import, the code uses both entries.
An import that `test_modules` permits also counts as a use of a matching `external` entry.

The module of an imported package decides its type. An import from a nested module is not a use of a component.
An import from the module of the model is not a use of an `external` entry.

An entry of a component or a layer without packages has no use.

If only test files import a component, remove its `depends_on` entry. Test files need no entry.

```text
architecture/model.yaml: unused-dependency: component "app" lists "store" in depends_on, but no production file of the component imports it
	fix: Remove the entry in a design step, or add the import that it permits.
architecture/model.yaml: unused-dependency: layer "core" lists "example.org/money/..." in external, but no package of the layer imports it
	fix: Remove the entry in a design step, or add the import that it permits.
```

The checker omits these findings if it reports an `unread-path` or `module-path` finding, because the evidence is then incomplete.

### Path, call path and method checks

The checker uses only the active build for `forbid_reachable`, `forbid_call_paths` and `forbid_methods`.
The Go environment selects this build. The checker does not add files from other ports.

A model without these prohibitions needs no additional load.

The rule scope and the exceptions apply to the file with the first import, the first call or the method use.
The checker evaluates `forbid_reachable` and `forbid_call_paths` separately. An import never supplies a call step.

The path can then go through any package in the module. It stops at packages of other modules.

A call path starts at all direct calls in the source package, including calls in function literals and package initializers.
A call path stops at a permitted package or at the first function reached in a prohibited package.
Package initializers of packages outside the rule scope are not followed.

With `test_files: false`, a path contains only production code.
A test support package can end such a path, but it cannot continue one.

With `test_files: true`, the checker also examines each test variant separately.

An external test package has the layer and the component of the package that it tests.

For each import source and target, the finding shows one shortest path.
For equal import lengths, the first path in package, file, line and column order applies.
For a call path, the finding shows one shortest path to each first function reached, ordered by callee and then site.

Each import step gives the import site. Each call step gives the next function and the call site.
A method finding gives the site of the call, method value or method expression.

Sites have the form `file:line:column`, with byte columns that start at one.

```text
service/s.go:3: service-storage: path example.com/m/service -> example.com/m/api at service/s.go:3:8 -> example.com/m/internal/store at api/a.go:3:10 breaks the rule: The service must use the public API.
	fix: Use the public read operation.
service/s.go:7: service-storage: use of example.com/m/api.Client.Delete at service/s.go:7:4 breaks the rule: The service must use the public API.
	fix: Use the public read operation.
```

For `forbid_call_paths`, the checker lists unresolved dynamic calls and function values separately on standard error after findings.
By default, this list does not change the exit status, and standard output still contains `starchart: no findings`.
With `-fail-on-unresolved`, unresolved calls exit with status `1` and omit `starchart: no findings`.

The checker does not predict which function an interface call or function value runs.
Calls made by dependencies, reflection, assembly or `go:linkname` do not appear in call evidence.

A package or method that the complete build does not contain gives no finding.
A call through a stored function value does not give a second finding.

An error stops the check with status `1` and no findings or unresolved calls.

| Diagnostic after `starchart: ` | Correction |
| --- | --- |
| `check go.mod in the current directory` | Run the command from the module root and correct `go.mod`. |
| `check the Go build and its dependencies` | Correct the build for the active target. |
| `incomplete package inventory` | Make the evidence complete. For example, a method or call path rule cannot check a package that uses cgo on a searched path. Exclude the component or permit the intermediary, or set `CGO_ENABLED=0` if the file is not necessary. |

### Exported APIs

Each entry of `api_configurations` declares one Go build.

```yaml
api_configurations:
  - id: linux-amd64
    goos: linux
    goarch: amd64
    tags: [integration]
```

The file `api/ID.txt` in the directory of the model declares the interface of each package in that build.
For the default model, the file for this entry is `architecture/api/linux-amd64.txt`.

The checker loads the production packages of each configuration with cgo disabled.
It uses only the tags of the configuration, and not the tags in `GOFLAGS`.

The checker compares only the declared builds.
A file that only a different build includes gives no finding from this rule.

A model without `api_configurations` needs no additional load, and the checker does not compare its exported APIs.

The rule `exported-api` gives a finding for each of these conditions:

- A line is only in the actual interface or only in the declared interface.
- A package in the build has no declared interface. If the file does not exist, each package gives this finding.
- The file declares a package that is not in the build.

```text
architecture/api/linux-amd64.txt: exported-api: package "example.com/m/api" in API configuration "linux-amd64" has a line that is not declared: func Close()
	fix: Correct the code, or run "starchart inspect -api linux-amd64 -model architecture/model.yaml", review the actual interface and change the declared interface.
```

An interface file has text in this format:

```text
package example.com/m/api
name api
const Limit untyped int = 10
func Open(dir string) (*handle, error)
method (*handle) Close() error
type Options struct{Name string "json:\"name\""}
type handle struct{}
```

A `package` line starts the interface of one package. The order of the other lines has no meaning.

| Line | Content |
| --- | --- |
| `name` | The package name. |
| `const` | The type and the exact value. |
| `var`, `func` | The type, or the signature with its parameter names. |
| `type` | The type parameters and the underlying type, or the target of an alias. |
| `field` | An exported field that an embedded type supplies, with its tag. |
| `method` | An exported method of the type or of its pointer, also from an embedded type. |

A struct shows only its exported fields.
An interface with private methods has the method `_()`.
A private type has lines only when the exported API uses it.

A change of a function body, a private declaration or a private field gives no finding.
A new name for a parameter, or for a private type that the exported API uses, gives a finding.

These conditions are errors. They give status `1` and no findings:

- A configuration builds no package. For example, its `goos` is not correct.
- A package of the build does not compile.
- An interface file has text before its first `package` line, or it has a package two times.

A file that needs a tag also needs that tag in `GOFLAGS`. Otherwise the checker reports it as `unread-path`.

If one file needs a tag and a different file excludes the same tag, each value of `GOFLAGS` gives this finding for one of them.
A file that needs cgo is not in these builds.

The Go settings `GOAMD64` and `GOEXPERIMENT`, and similar settings, can select different files. Use the same values for each check.

See [Declare the exported API](check-module.md#declare-the-exported-api) for the procedure.

## Design records

Design records are Markdown files. The default directory is `architecture/designs`.

A record file name has the form `NNNN-slug.md`. `NNNN` has four digits.
The slug has lowercase letters and digits in groups separated by hyphens.

A record starts with YAML front matter between two `---` lines.
Each line ends with LF or CRLF. The closing line can also be the end of the file.

The `design` field must be an integer that matches the number in the file name. Each record has a different design number.

The `issue` field must be a positive integer. The `title` field must be a string that is not blank.

The checker does not convert other YAML types. For example, `1.0` is not an integer, and `true` is not a string.
Put quotation marks around a title that YAML reads as a different type, such as a number or a date.

With `-base-model` and `-base-designs`, the checker reports a structural change that adds no record with a new design number.
A new slug for an existing design number is not a new record.

The structural comparison ignores formatting, the order of lists, names, descriptions, technologies, reasons, and fix messages.
It includes the model version and the ID, scope, exceptions, permitted packages and prohibitions of each rule.
It also includes each API configuration, but not the interface files.

An omitted optional list is the same as an empty list.
Each relationship counts, so a second relationship between the same two endpoints is a structural change.

See [Number a design record](check-module.md#number-a-design-record) for the number of a new record.

## Design-number reservations

`starchart reserve` creates an annotated GitHub tag `design/NNNN` with the message `issue: N`.
The tag points to the commit that was at the tip of the default branch when the command read it.

The command starts with one more than the largest number in the local design record names and existing reservation tags.
It tries the next number if GitHub reports that the reference already exists. The maximum number is `9999`.

If the request to create a reference gets no response, the command stops and reports an unknown outcome.
Each successful call creates a new tag, keeps existing tags, and prints the number as four digits.

The `reserve` command reads a GitHub token from `GH_TOKEN`. The token needs write access to the repository contents.
See [Reserve a design number](check-module.md#reserve-a-design-number) for the procedure.

The optional `-reservations` check reads a local file and skips empty lines.
Each other line has the full tag reference, the object type, and the tag subject, separated by tabs.
The reference must have the form `refs/tags/design/NNNN` with a number from `0001` to `9999`.

The object type must be `tag` and the subject must be `issue: N` for the tag to match a record for issue `N`.

A record needs no tag when its design number is the same as its issue number.
The checker reports a finding for any other record without an annotated tag.
It also reports a finding when the tag of a record names a different issue or no issue.

A malformed line or duplicate tag reference is an error. An empty file enables the check with zero reservations.
See [Check reservation tags](check-module.md#check-reservation-tags) for the steps to write and use the file.

## Command

```sh
starchart [-model path] [-designs dir] [-base-model path -base-designs path] [-reservations path] [-code=false] [-fail-on-unresolved]
starchart view [-model path] [-format html|json] [-observed [-tests] [-path FROM TO]]
starchart reserve -repo owner/name -issue N [-designs dir]
starchart inspect [-tests] [-json] [-symbol selector | (-callers selector | -callees selector) [-to selector] | [-type selector] -interface selector | -path FROM TO | -components [-component ID | -base FILE [-reject-new-cycles] | (-component ID | -edge FROM:TO) -breaks | [-edge FROM:TO] [-omit PATH:PATH... | -model path] | -propose ID [-select KIND:PATH:OWNER]] | -suggest [-model path] | -generate FILE [-model path] | -snapshot REVISION [-model path] | -impact -base FILE (-package PATH | -symbol selector | -head FILE -revisions BASE:HEAD -changes FILE) | -report UNIT -revision REV [-bind JSON]... | -api ID [-model path]]
```

All forms use the module root as the working directory.
An interrupt cancels Go package loading. A canceled check exits with status `1`
and does not print `starchart: no findings`.

Paths for `-model` and `-designs` are relative to that root. Other path flags accept relative or absolute paths.
Module checks and `reserve` also accept a leading `./`, a trailing separator and the path separators of the operating system in these two flags.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-model` | `architecture/model.yaml` | Current model file. For `inspect`, only `-components` and `-api` use this default. |
| `-designs` | `architecture/designs` | Current design record directory. This flag applies to checks and reservations. |
| `-base-model` | Empty | Model file from the base revision. Requires `-base-designs`. |
| `-base-designs` | Empty | File with the base revision's record names, one for each line, as `git ls-tree --name-only` prints them. Requires `-base-model`. |
| `-reservations` | Empty | Local file of reservation tags. |
| `-code` | `true` | When `false`, checks the model and design records and skips Go package loading and code checks. Path, call path and method rules use only the active build. |
| `-fail-on-unresolved` | `false` | When `true`, exits with status `1` when a call path rule reports unresolved calls. |
| `-repo` | Required for `reserve` | GitHub repository in `owner/name` form. |
| `-issue` | Required for `reserve` | Positive issue number for the reservation. |

| Exit status | Check | Reserve | Inspect | View |
| --- | --- | --- | --- | --- |
| `0` | No findings, and no unresolved calls when `-fail-on-unresolved` is set. The checker prints `starchart: no findings` to standard output. | The command prints the reserved number to standard output. | A complete report on standard output. `-generate` also writes its list to standard error. | A complete report on standard output. |
| `1` | Findings, unresolved calls with `-fail-on-unresolved`, or an error on standard error. | An error. The command writes diagnostics to standard error. | A fixed diagnostic or, for `-components` and `-generate`, findings on standard error. With `-reject-new-cycles`, a new or expanded cycle also gives this status after the complete report. | An error or model finding on standard error. |
| `2` | Usage error or a request for help. | Usage error or a request for help. | Usage error or a request for help. | Usage error or a request for help. |

## Inspection

`starchart inspect [-tests] [-json] [-symbol selector | (-callers selector | -callees selector) [-to selector] | [-type selector] -interface selector | -path FROM TO | -components [-component ID | -base FILE [-reject-new-cycles] | (-component ID | -edge FROM:TO) -breaks | [-edge FROM:TO] [-omit PATH:PATH... | -model path] | -propose ID [-select KIND:PATH:OWNER]] | -suggest [-model path] | -generate FILE [-model path] | -snapshot REVISION [-model path] | -impact -base FILE (-package PATH | -symbol selector | -head FILE -revisions BASE:HEAD -changes FILE) | -report UNIT -revision REV [-bind JSON]... | -api ID [-model path]]` reads one active build without design records.

Only `-components`, `-api`, `-suggest -model path`, `-generate FILE -model path` and `-snapshot REVISION -model path` read an architecture model.
With `-model path`, `-components` reads a second model for a [trial](#component-trial).

`-impact` reads reports and loads no build.
`-api` prints the actual [interface file](#exported-apis) for one API configuration. It loads that build and not the active build.

It preserves the build environment and disables external package drivers.
It does not combine files from other targets as the ordinary checker does.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-tests` | `false` | Include separate test variants. |
| `-json` | `false` | Write compact JSON. Component reports, component comparisons and component trials have version `"4"`. A trial with multiple omissions has version `"5"`. Path reports, ownership reports, snapshots and impact reports have version `"2"`. All other reports have version `"1"`. |
| `-symbol` | Empty | Select a declaration and its uses in this module. With `-impact`, propose a change to one exported function, method or type. |
| `-callers` | Empty | Show the direct calls that lead to a [function or method](#call-queries). |
| `-callees` | Empty | Show the direct calls that start at a function or method. |
| `-to` | Empty | Show one shortest path of direct calls to this other end. Requires `-callers` or `-callees`. |
| `-type` | Empty | Select the type for an interface check. Requires `-interface`. |
| `-interface` | Empty | Show the types that [implement an interface](#implementation-query), their methods and their known uses. With `-type`, check only that type. |
| `-path` | `false` | Show one shortest directed import path with a source site for each step. Requires two selectors. |
| `-components` | `false` | Count the direct component dependencies of the production build. Show the outgoing ratio and the connected package groups of each component. Show each component cycle. |
| `-component` | Empty | Show one component and its edges. Requires `-components` and a component ID from the model. |
| `-base` | Empty | Show the changes since the component report in this file, with the changed import sites. Requires `-components`. With `-impact`, read the base snapshot from this file. |
| `-reject-new-cycles` | `false` | Give status `1` for a [new or expanded component cycle](#component-comparison). Requires `-components` and `-base`. |
| `-edge` | Empty | Show one component dependency and its return path. Requires `-components` and `FROM:TO`. With a trial, select the cycle. |
| `-breaks` | `false` | Find [sets of imports](#component-breaks) that break a cycle. Requires `-components` and either `-component` or `-edge`. |
| `-omit` | Empty | Repeat for each different package pair. Try the build without the imports of the second package in the first package. Requires `-components` and `PATH:PATH`. |
| `-propose` | Empty | Propose moves of packages or connected groups from one component. Requires `-components` and a component ID. |
| `-select` | Empty | Write the model with one proposed move `KIND:PATH:OWNER` to standard output. Requires `-propose` and does not permit `-json`. |
| `-suggest` | `false` | Show candidate layers, component owners and package groups from imports. |
| `-generate` | Empty | Write a [model from the decisions](#model-generation) in this file. Does not permit `-tests`, `-json` or another query. |
| `-model path` | None | Use a validated model with `-suggest`, `-generate`, `-snapshot`, `-components` or `-api` only. With `-components`, try this model on the same build. With `-api`, the default is `architecture/model.yaml`. |
| `-snapshot` | Empty | Write a JSON snapshot with this commit ID. The snapshot always includes tests. |
| `-impact` | `false` | Show the owners, importers, candidate tests and declaration uses of a change. Requires `-base`. |
| `-package` | Empty | Propose a change to this package. Requires `-impact`. |
| `-head` | Empty | Read the head snapshot from this file. Requires `-impact`, `-revisions` and `-changes`. |
| `-revisions` | Empty | Give the expected commit IDs as `BASE:HEAD`. Requires `-impact`, `-head` and `-changes`. |
| `-changes` | Empty | Read the changed file names from this file. Requires `-impact`, `-head` and `-revisions`. |
| `-report` | Empty | Write the import report of this module for a unit ID. Requires `-revision` and always writes JSON. |
| `-revision` | Empty | Full Git object ID of the checkout. Requires `-report`. |
| `-bind` | None | Revision of one selected module as a [binding](system.md#report-and-binding). Requires `-report`. Repeat for each module. |
| `-api` | Empty | Print the actual Go interfaces for this API configuration ID. Does not permit `-tests`, `-json` or another query. |

All eight Boolean flags accept explicit values.
All flags accept any order, one or two hyphens, and repetition.
The last value applies, except that each `-bind` adds one binding and each `-omit` adds one pair.

`--` or the first operand ends flag processing.
Without `-path`, no operands are valid.
With `-path`, exactly two operands are required after the flags.

The command accepts `-suggest` with `-tests`, `-json` and an optional `-model path` or `-model=path`.
It rejects operands and combinations with an active `-path`, `-components`, `-symbol`, `-callers`, `-callees`, `-to`, `-type` or `-interface`.
An explicit model requires a final true value for `-suggest` or `-components`, or `-generate`, `-snapshot` or `-api`.

Each model argument must be a nonempty relative path with forward slashes.
Each segment must match `^[A-Za-z0-9_.-]+$` and must differ from `.` and `..`.
The path cannot start with a hyphen.

A syntax error in any occurrence gives status 2 before file access.

The command rejects `-path` with `-symbol`, `-callers`, `-callees`, `-to`, `-type` or `-interface` before the load.
It also rejects `-components` with `-tests` or another query.
Only one of `-component`, `-base`, `-edge` and `-propose` is valid, and none of them permits an empty value.

`-reject-new-cycles` is valid only with `-components` and `-base`.

The command rejects `-breaks` with `-omit`, `-model`, `-base` or `-propose`. A duplicate pair in `-omit` is a usage error.

Only one of `-omit` and `-model` is valid with `-components`. The command rejects both with `-component`, `-base` and `-propose`.

The command rejects `-snapshot` and `-impact` with `-tests` or another query.
`-impact` requires exactly one of `-package`, `-symbol`, and `-head` with `-revisions` and `-changes`.

A commit ID has 40 or 64 lowercase hexadecimal digits and is not all zeros.
The two IDs of `-revisions` must differ.

`-h` and `-help` write help to standard error and give status `2`.

Both formats use the same sorted evidence and end each line with a line feed.
Text fields use JSON escaping.

With no query flag, the inventory contract stays the same.
It has no `query` field.

JSON fields are mandatory.
Empty collections are arrays and unknown values are `null`.
The JSON version is independent of the model version.

| Report element | Fields |
| --- | --- |
| Report | `version` (`"1"`), `scope`, `gaps`, `packages`. |
| Scope | `module`, `goVersion`, `goos`, `goarch`, `tags`, `cgo`, `tests`. |
| Package | `path`, `name`, `variant`, `forTest`, `files`. |
| File | `path`, `imports`. |
| Import | `path`, `kind`, `module`, `replacement`, `line`, `column`. |

`goVersion` is the version in the `VERSION` file of the selected Go installation.
It is not the language version in `go.mod`.
It is unknown if `GOROOT` selects an installation with a different version than the Go command, or if the Go settings file gives `GOROOT`.

`tags` is the sorted `-tags` list of the effective `GOFLAGS`. An empty list means that the build has no such tags.

Some settings add other build tags, so `tags` is unknown with them.
These settings are `-race`, `-msan`, `-asan`, `-compiler`, `GOEXPERIMENT`, `GOFIPS140` and architecture levels such as `GOAMD64`.

`goos` and `goarch` report only validated explicit environment settings after a successful load.
`cgo` reports an explicit `CGO_ENABLED` value of `0` or `1`, or a selected source import of `C`.

Unknown settings do not prove that two builds agree.

Unknown scope fields add their names to `gaps`.
Unknown ownership adds `module`, and an unavailable physical source location adds `site`.
These gaps permit status `0` and do not remove source files or imports.

A package identity comprises `path`, `variant` and `forTest`.
The variants are `production`, `internal`, `external` and `recompiled`.

Production uses a null `forTest`.
Other variants name the package under test.

Synthetic test executables are excluded.
A genuine command whose path ends in `.test` remains in the report.

Files use paths relative to the physical module root, with slash separators.
Import coordinates point to the opening quote or backtick of the path literal.
Lines and byte columns start at one and ignore `//line` directives.

Source links that resolve outside the module stop inspection and ordinary checks.

Both commands reject source overlays in the effective `GOFLAGS`, including settings saved with `go env -w` and defaults of the Go installation.
Inspection also rejects conflicting active module declarations for the same physical root.

Test-only directories have no production entry.
With `-tests`, their test variants remain in the report.
Compiler-generated inputs that are absent from the source file list are excluded.

Import kinds are `main`, `dependency`, `standard`, `cgo` and `unknown`.
Dependencies include other workspace modules.

Replacements retain the original module identity: `replacement` is `none`, `local` or `module`.
Reports exclude replacement directories.

Unknown ownership has a null module and replacement.
Standard and cgo imports have a null module and replacement `none`.

Gaps use ascending name order.
Packages use identity order.
Files use path order, then the compact JSON of their sorted imports.

Imports use path, line, column, kind, module and replacement order.
Strings use UTF-8 byte order, numbers use numeric order, and null precedes known values.
The [inspection design](../architecture/inspection.md#report-version-1) defines the complete version `"1"` contract.

An invalid module, load error, incomplete inventory or cancellation produces no report.
Operational diagnostics exclude raw errors and arguments.
An output error can leave part of a report, so consumers must check the exit status.

See [safe operation](check-module.md#inspect-the-current-build) before inspecting an untrusted build.
Inventory reports disclose package names, module paths and relative file names, so control access to them.

### Ownership candidates

`starchart inspect -suggest` shows candidate layers, component owners and package groups from production imports for the active build.
It reads no default model.

With `-model path`, the file must be a regular file below the module root.
No segment can be a symbolic link.
The command checks the schema, semantic rules and module path before the build.

The report starts with `query` (`"suggest"`), `version` (`"2"`), `scope`, `gaps` and `model` (true for an explicit model).
The following lists complete the report.

| Field | Contents |
| --- | --- |
| `assignments` | Each observed package with its declared layer and component IDs |
| `ownershipGaps` | Packages without a layer or component in the explicit model |
| `candidates` | One directory, layer ID, exact package list and reason per directory group. A null ID indicates a new layer. |
| `unresolved` | Invalid directories or paths, and conflicts with declared layers |
| `groups` | Candidate package groups from production imports, with members, reasons, internal imports, external neighbors, model limits and alternatives (with cycle and model limits) for shared heads |
| `connections` | Directed imports between candidate groups with physical source sites |
| `differences` | Where import groups span or split directories or declared components, with supporting import sites |
| `cycles` | Connected cycles between directories or component boundaries, with `join`, `joinLimits`, `divide` and import sites |
| `packages` | The inventory with separate test variants and observed imports |

Without a model, version 2 rules apply to candidates, so the root package gets a candidate with directory `.`.
With a version 1 model, a root package gives a `missing-layer` gap and an `invalid-directory` unresolved item.
Change the model to version 2 to give the root package an owner.

A gap or unresolved package permits status 0.
An `unknown` import kind or a main-module import without a source site stops the report with status 1 and `starchart inspect: incomplete package inventory`.
Invalid arguments give status 2 with `starchart inspect: invalid arguments` and help.

A model error gives status 1 with `starchart inspect: check the architecture model`.
A module mismatch gives status 1 with `starchart inspect: model module does not match go.mod`.
The common inventory errors apply.

See the [ownership report](../architecture/inspection.md#ownership-report-version-2) for grouping rules, reasons, field order and text output.

### Model generation

`starchart inspect -generate FILE [-model path]` makes a model from the decisions in `FILE` and the packages of the module.
It writes the model to standard output and a list of open choices to standard error.
It changes no file and does not read the default model.

Without `-model`, the result is a new version 2 model.

With `-model`, the result is that model with the new entries. The existing values, comments and format version stay the same.
Blank lines and line breaks in long text can change.

See [Generate a model](check-module.md#generate-a-model) for the procedure.

#### Decisions file

The file contains one YAML document of 1 MiB or less.
The [decisions schema](../schema/decisions.schema.json) defines the format.

| Field | Content |
| --- | --- |
| `version` | The integer `1`. This field is mandatory. |
| `system` | The system of a new model. It is mandatory without `-model` and not valid with `-model`. |
| `people`, `external_systems`, `relationships`, `containers` | New entries with the fields of the [model](#contents). |
| `layers` | New layers with `id`, `directory` and `description`. |
| `components` | New components with `id`, `containers`, `description`, and either `candidate` or `group`. |
| `permissions` | Approved permissions with `field`, `id`, `value` and `reason`. |

`candidate` is the directory of a candidate in the [ownership report](#ownership-candidates), and `group` is the ID of an import group.
The component gets the exact paths of the packages in the selection.
The selections include test variants, as `-suggest -tests` does.

A layer or a component cannot contain a permission. Each permission needs one of these entries:

| `field` | `id` | `value` |
| --- | --- | --- |
| `layers.uses` | Layer | Layer that it can import |
| `layers.external` | Layer | Import path of an external package. Only this field has a `reason`, which is mandatory. |
| `components.depends_on` | Component | Component that it can import |
| `components.modules` | Component | Path of an external module |
| `test_modules` | None | Path of an external module that each test file can import |

#### Open choices

The list on standard error has the scope and the gaps of the build and then these lines:

| Line | Meaning |
| --- | --- |
| `proposal FIELD ID VALUE` | A permission that can allow an import and that the model does not have |
| `  import PATH at FILE:LINE` | An import that the proposal above it can permit |
| `  test import PATH at FILE:LINE` | The same for an import in a test file |
| `unresolved LOCATION RULE MESSAGE FIX` | A different finding of the [code checks](#code-checks), for example a package without an owner |

A test import of an external package has two alternatives:

- `layers.external` and `components.modules` permit it only for that layer and component, but also in production files.
- `test_modules` permits the module only in test files, but for each layer and component.

An import never adds a permission to the model.
The proposals use the same evidence as the ordinary check, which includes files for other targets.
The candidates and groups use only the active build.

The list does not include the results of [path, call path and method checks](#path-call-path-and-method-checks), [exported APIs](#exported-apis) or design records.

#### Conflicts

Status `0` means that the model is valid. The list can still contain open choices.

These conditions give status `1`, a diagnostic and no model:

- A selection that is not a candidate or group of the build
- An approved permission that does not equal a proposal, for example an external pattern
- A permission that is in the file more than one time
- A second relationship with the same `from` and `to`
- A model that breaks the [model checks](#model-checks), for example with a repeated ID or an overlapping package
- An existing model that is not valid, that has a YAML alias or that describes a different module

### Import reports

`starchart inspect -report UNIT -revision REV [-bind JSON]...` writes one import report for `starchart system`.
See [Make a Go import report](check-system.md#make-a-go-import-report) for the steps.
The [system reference](system.md#go-import-reports) gives the resolution rules.

`-report` accepts `-tests`. It rejects `-json` and each other query.

| Condition | Status | Message |
| --- | --- | --- |
| Binding that is not valid, for a different consumer or language, or for a module that already has one | `2` | `invalid binding` |
| Other usage error | `2` | `invalid arguments` |
| Unknown target, build tags or cgo setting | `1` | `set GOOS, GOARCH and CGO_ENABLED, clear GOEXPERIMENT, GOFIPS140 and settings such as GOAMD64, and omit -race, -msan, -asan and -compiler from GOFLAGS` |
| Name or size outside the report format | `1` | `a name or size does not fit import report version 1` |

Help follows each message with status `2`.
The common inventory errors apply.

### Declaration and type queries

A selector is `import/path.Name`.
`-symbol`, `-callers`, `-callees` and `-to` also accept `import/path.Receiver.Method`.
Use Go identifiers, including private names.

Do not use `_`, a pointer star or type arguments.
A package member cannot have the name `init`.
A method can.

A dot in an import path can give two symbol candidates.
The build must identify one declaration by path, kind, receiver and name.
Different declarations give an ambiguity error.

Matching test variants retain separate results, even at the same source site.

String flag values can follow a space or `=`.
Empty selectors, operands, mixed queries and `-type` without `-interface` give status `2` before loading.
Use `-type` with `-interface` and with tests disabled.

The final value `-tests=false` is permitted.

The symbol query accepts package functions, variables, constants, types and aliases.
It also accepts explicit concrete methods and explicit interface methods.
It excludes local objects, fields, promoted declarations and inherited interface members.

It rejects selectors that use an alias as a receiver.

A method declared through an alias belongs to the named base type.
Use that base type in the selector.
The declaration and its enclosing `from` context use the base type as the receiver.

Promoted uses refer to the actual declaring receiver.
Generic uses refer to the original declaration, without type arguments in the report.

Each reference uses typed object identity and an original module source file.
Its site points to the identifier, with the physical coordinates defined above.
A dependency or standard-library declaration has a null site and adds `site` to `gaps`.

References from dependencies stay out of the report.

| `use` | Evidence |
| --- | --- |
| `call` | A direct function or concrete method call that `StaticCallee` resolves |
| `dynamic-call` | A call through the selected function variable or interface member with an unknown runtime target |
| `value` | A function, concrete method or interface member used as a value |
| `reference` | Another use of a variable, constant or type, including a conversion |

A stored function value does not prove a later call to the original function.
Deferred calls and goroutines use the same rules.
The nearest function or method declaration supplies `from`, including inside function literals.

Name sites distinguish repeated `init` functions.
An initializer outside a function uses `package`, including its function literals.

The comparison keeps both selected names, including aliases.
It checks value and pointer satisfaction separately with `types.Implements` in one production build.
False is a complete answer.

Unresolved type parameters or an interface that is not a method set give two null results and the gap `types`.
An invalid or incomplete type stops the query, even for an empty interface.
Satisfaction proves no call or runtime target.

To list all implementations, use the [implementation query](#implementation-query).

Original cgo files without typed original syntax add `syntax` and supply no references.
Declarations available only in compiler-generated inputs have a null site and add `site`.
An empty reference list with `syntax` cannot prove absence of uses in those files.

Each query has its own version `"1"` schema, identified by `query` and `version`.
All fields are mandatory, in the order below.
The common encoding and scope rules above apply.

| Report element | Fields in order |
| --- | --- |
| Symbol report | `version`, `query` (`"symbol"`), `scope`, `gaps`, `results` |
| Result | `declaration`, `references` |
| Comparison report | `version`, `query` (`"implements"`), `scope`, `gaps`, `type`, `interface`, `value`, `pointer` |
| Declaration | `package`, `kind`, `receiver`, `name`, `site` |
| Identity | `path`, `variant`, `forTest` |
| Site | `file`, `line`, `column` |
| Reference | `package`, `site`, `use`, `from` |
| From | `kind`, `receiver`, `name`, `line`, `column` |

Declaration kinds are `func`, `var`, `const`, `type`, `method` and `interface-method`.
Only methods and interface members have a non-null receiver.
Both comparison operands have kind `type`.

`value` and `pointer` are Boolean or null.

The `from` kind is `func`, `method` or `package`.
For `package`, all other `from` fields are null.
Functions and methods have a name, line and column.

Only a method has a non-null receiver.

Results sort by declaration identity, kind, receiver, name and site.
References sort by identity, site, use and all `from` fields in schema order.
Identities and sites compare in schema order, with the string, number and null rules above.

Equal records keep their multiplicity.
Gaps are unique and sorted.

Both text queries start with these lines.
Each placeholder is the compact JSON value of its field.

```text
query <query> version=<version>
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=<tests>
gaps <gaps>
```

A symbol result uses these lines, with one reference line for each use.

```text
declaration <package> <kind> <receiver> <name> <site>
  reference <package> <site> <use> from=<from>
```

A comparison uses these lines.

```text
type <type>
interface <interface>
value <value> pointer <pointer>
```

A valid selection with no uses gives status `0` and `references: []`.
Unsupported comparisons also give status `0` with the explicit gap.
The following selection errors give status `1` and no report.

Each diagnostic starts with `starchart inspect: ` and ends with a line feed.

| Condition | Diagnostic |
| --- | --- |
| No declaration, or a non-type for `-type` | `no matching declaration in the active build` |
| Different declarations match | `ambiguous declaration` |
| A selected interface name is not an interface | `interface selector names no interface` |

The type resolves before the interface.
Missing required semantic evidence uses `incomplete package inventory`.
Common load, cancellation and write rules stay the same.

Reports disclose private names, receivers, source sites, uses, enclosing declarations and satisfaction results.
They exclude source bodies, signatures, constant values, absolute host paths and environment values other than the build settings in `scope`.

Only the implementation query discloses type arguments, which can contain the fields and tags of a struct type.
Control access to both formats.

The queries keep no persistent index.

### Implementation query

`-interface` without `-type` lists the types of the module that implement one interface.
It uses the [selectors, evidence rules and encoding](#declaration-and-type-queries) of the declaration query.
The interface can also be in a dependency, for example `io.Reader`.

A match and a use are separate evidence.

| Evidence | Meaning |
| --- | --- |
| Type with an empty `uses` list | The type implements the interface. No known site requires it. |
| Type with `uses` | Each site needs this type to satisfy the interface. |
| `otherUses` | A site needs a type that is not in the list, for example a dependency type, a local type or a type without a name. |
| `unresolved` | A call or value of an interface method. It does not identify the type that runs. |

The list has each matching package-level type of the module. It has no interfaces, aliases or local types.
`value` and `pointer` have the same meaning as in the comparison.

A pointer-only implementation has `value=false` and `pointer=true`.

`methods` gives the declaration that supplies each interface method.
For an embedded type, `receiver` and `site` identify the type that declares the method.
`declaration` is null if no package declares the receiver.

A generic type that matches for all type arguments has one item with empty `typeArguments`.
Otherwise, each matching instance in the module source has one item.

| Use | Source sites |
| --- | --- |
| `assignment` | Assignment, range clause that assigns to existing variables, variable declaration with a type, element or key of a composite literal, and channel send |
| `argument` | Argument of a function, method or builtin function |
| `return` | Operand of a return statement |
| `conversion` | Explicit conversion |
| `type-argument` | Explicit or inferred type argument of a generic function or type. The site is the identifier of the function or type. |

A site counts if its destination is the interface, an interface that embeds it, or a type definition from it.
For a type argument, the destination is the constraint with the type arguments of the instance.

An interface with the same methods but without this relation does not count.
A different instance of a generic interface does not count.

These cases give no record:

- A source that is an interface or a type parameter
- Type assertions, type switches, comparisons and the key of a map index expression
- A destination that is available only through the constraint of a type parameter
- For a selected instance, a site or call whose interface type contains a type parameter of the enclosing generic declaration
- Code in dependencies, reflection, assembly or `go:linkname`

These gaps can occur, together with the common gaps:

| Gap | Meaning |
| --- | --- |
| `types` | The interface has unresolved type parameters or type elements. The lists are empty and prove nothing. |
| `instances` | A generic type can match with type arguments that the source does not name. Or, for a selected instance, a site or call in generic code can need the interface for some type arguments. |
| `syntax` | A file has no typed original syntax and supplies no uses. |
| `site` | The interface or a listed type has no original source site. |

To select an instance of a generic interface, declare an alias in the module, for example `type IntStore = Store[int]`.

With `-tests`, each variant of the interface gives a separate result.
A type and an interface match only if one build can contain both package copies.

| Report element | Fields in order |
| --- | --- |
| Implementation report | `version` (`"1"`), `query` (`"implementations"`), `scope`, `gaps`, `results` |
| Implementation result | `interface`, `types`, `otherUses`, `unresolved` |
| Type | `declaration`, `typeArguments`, `value`, `pointer`, `methods`, `uses` |
| Method | `name`, `declaration` |

`interface` is a declaration. `uses` and `otherUses` have references.
`unresolved` has the calls of the [call report](#call-queries).

Results sort by `interface`. Types sort by `declaration`, `typeArguments`, `methods` and `uses`.
Methods sort by name and then by declaration.

Text starts with the three common lines.
Each result then uses these lines. `uses` is the number of use lines.

```text
interface <interface>
  type <declaration> typeArguments=<typeArguments> value=<value> pointer=<pointer> uses=<count>
    method <name> <declaration>
    use <package> <site> <use> from=<from>
  other <package> <site> <use> from=<from>
  unresolved <package> <site> <use> from=<from> callee=<callee>
```

The declaration query errors apply.

### Call queries

`-callers` and `-callees` follow direct calls through all packages of the module.
They use the [selectors, evidence rules and encoding](#declaration-and-type-queries) of the declaration query.

| Flags | Result |
| --- | --- |
| `-callees A` | Each direct call that starts at `A` or at a declaration that `A` reaches |
| `-callers B` | Each direct call that leads to `B` |
| `-callees A -to B` or `-callers B -to A` | One shortest path of direct calls from `A` to `B` |

Each selector must name a function or method.
An interface method cannot be the caller of a path.
The caller must be in the module, but a path can end at a function of a dependency.

Only a call with the use `call` is a direct call.
The report keeps all other evidence in `unresolved`, because its runtime target is unknown.

| Source | `use` | `callee` |
| --- | --- | --- |
| Call of an interface method | `dynamic-call` | The interface method |
| Call of a function value, or a range over one | `dynamic-call` | Null |
| Function or method that is used as a value | `value` | The function or method |

`callee` is also null for a method of a local interface, an interface literal or the predeclared `error`.

`unresolved` has the uses in the source of the declarations that the search reached.
For a path, it has only the uses in the source of the declarations on the path.

For `-callers` without `-to`, it has the uses of the declarations that the search reached.

It also has each interface method use that can lead to one of these methods.
Such a method has the same name and the same numbers of parameters and results.
The type can still be a type that does not implement the interface.

A direct call is source evidence and does not prove that the program runs the call.
A call in a function literal belongs to the enclosing declaration.

Calls to different instances of a generic function lead to the original declaration.

The search does not see calls in dependencies, reflection, assembly or `go:linkname`.

A file without typed original syntax adds the gap `syntax`.
Only a selected declaration without a site adds the gap `site`.

Each path stays in one build.
With `-tests`, each matching variant gives a separate result, and `-to` gives a result for each pair of variants.
A path cannot go from production code to a test copy, or between the copies of two tests.

All fields are mandatory, in the order below.

| Report element | Fields in order |
| --- | --- |
| Call report | `version` (`"1"`), `query` (`"callers"` or `"callees"`), `scope`, `gaps`, `results` |
| Call result | `declaration`, `to`, `found`, `calls`, `unresolved` |
| Call | `package`, `site`, `use`, `from`, `callee` |

`declaration` is the first selector.
`to` is the `-to` selector. Without `-to`, `to` and `found` are null.

`package` and `from` identify the caller.

Results sort by `declaration` and `to`.
Calls and unresolved uses sort as references, and then by `callee`.
With `-to`, `calls` has the order of the path from the caller to the callee.

For equal paths, the search takes the calls of each declaration in order of callee and then of site.
The first shortest path wins.

Text starts with the three common lines.
Each result then uses these lines. The `to` line occurs only with `-to`.

```text
declaration <package> <kind> <receiver> <name> <site>
  to <to> found=<found>
  call <package> <site> <use> from=<from> callee=<callee>
  unresolved <package> <site> <use> from=<from> callee=<callee>
```

No path gives status `0`, `found=false` and an empty `calls` list.
The same declaration at both ends gives `found=true` and an empty `calls` list.

The declaration query errors apply, and the first selector resolves before `-to`.
These errors also give status `1` and no report.

| Condition | Diagnostic |
| --- | --- |
| A selector names a variable, constant or type, or the caller is an interface method | `a call query needs functions or methods, and an interface method cannot be the caller` |
| The caller is outside the module | `source package not in module inventory` |

### Import path reports

The first selector is the source and the second is the target.
A path alone selects the production identity, even with `-tests`.
A test selector requires `-tests` and all fields in `PATH:VARIANT:FORTEST`.

The test variants are `internal`, `external` and `recompiled`.
`FORTEST` names the package under test.
Selectors compare exact bytes without normalization.

Each path must pass the inventory path checks.
Each slash-separated element contains only ASCII letters, digits, dot, underscore, tilde or hyphen.

An empty element or a final dot in an element is invalid.
A path that starts with a hyphen or contains `...` is invalid.

Patterns, traversal elements, controls and invalid UTF-8 are invalid.
Selectors never become loader patterns, flags or file paths.

Only selected-module inventory entries can be sources or supply outgoing edges.
Direct imports from those entries can also be targets, except `C` and synthetic packages.
These targets include dependencies, workspace peers, replacements, standard packages and imports with unknown ownership.

The search stops at such targets outside the inventory.
Packages that occur only behind these targets are absent from the graph.

The search follows actual typed imports from one build.
Each step must start at the exact preceding target identity.
Different test copies cannot exchange edges, and component membership supplies no edges.

The search selects one shortest directed path.
It orders neighbors by path, variant and `forTest`.
It then orders repeated sites by file, line and byte column.

The first discovered shortest identity sequence wins.
The inventory retains every import occurrence.

Both formats use one ordered result with the same scope and gaps as inventory version `"1"`.
Unknown build settings do not invalidate proven connectivity.
Missing or conflicting required evidence prevents both positive and negative reports.

| Report element | Fields in order |
| --- | --- |
| Report | `version` (`"2"`), `scope`, `gaps`, `from`, `to`, `found`, `steps`. |
| Endpoint | `path`, `variant`, `forTest`, `kind`. |
| Step | `to` (endpoint), `file`, `line`, `column`. |

Each site belongs to the source of that step.
The last step ends at `to`.
Physical coordinates, escaping, empty arrays and final line feeds follow the inventory contract.

Text starts with the scope and gaps lines, then uses these templates.
Each field in angle brackets uses compact JSON escaping.

```text
from <path> <variant> <forTest> <kind>
to <path> <variant> <forTest> <kind> found=<found>
  step <path> <variant> <forTest> <kind> at <file>:<line>:<column>
```

Present endpoints without a directed connection give `found=false` and `steps=[]`, with status `0`.
The same eligible identity gives `found=true` and `steps=[]`, with status `0`.
A real Go import cycle fails the load.

Diagnostics start with `starchart inspect: ` and use these fixed messages.
Operational errors give status `1`.
Invalid arguments give status `2`, then inspection help.

Help alone gives status `2`.
A failed diagnostic or help write gives status `1`.

| Condition | Message |
| --- | --- |
| Invalid arguments | `invalid arguments` |
| Root or module declaration error | `check go.mod in the current directory` |
| Selected Go toolchain not available | `the selected Go toolchain is not available: run "go list ./..." in the module directory for the cause` |
| Go load or package error | `check the Go build and its dependencies` |
| Missing or conflicting evidence | `incomplete package inventory` |
| Missing or ineligible source | `source package not in module inventory` |
| Missing or ineligible target | `target package not in import graph` |
| Cancellation | `inspection canceled` |
| Report encoding or write error | `cannot write report` |

Evidence checks finish before endpoint selection.
The source check precedes the target check.
The [inspection design](../architecture/inspection.md#path-report-version-2) defines the version `"2"` contract.

### Component reports

`starchart inspect -components` reads and validates `architecture/model.yaml`, then loads one production build.
It measures the observed imports. It does not check them against the permitted dependencies.

The command assigns each production package to its component with the [ownership patterns](#matching).
It excludes test files, packages in `test_support`, the standard library, external modules and `C`.

Each pair of different components with an import gives one directed edge.
The edge keeps all its package pairs and import sites.

The incoming count is the number of components with an edge to this component.
The outgoing count is the number of components that this component has an edge to.
Repeated imports do not change a count.

An isolated component, or a component without packages in this build, has two zero counts.

The outgoing ratio is the outgoing count divided by the sum of the two counts.
The value is from `0` to `1`. It is `null` if the sum is zero.

The groups are the connected packages of one component.
An import between two packages of the component puts them in the same group.

A package without such an import is a group with one package.
A component without packages in this build has no groups.

| Measure | Effect of direction | Limit |
| --- | --- | --- |
| Counts | Each direction has its own count. | A count does not show the number of imports. |
| Outgoing ratio | A neighbor in both directions adds one to each count. A reversed edge changes the ratio. | One neighbor and ten neighbors can give the same ratio. Read it with the counts. |
| Groups | A reversed import keeps the groups. | A connection through a different component or a test support package does not join packages. |

The ratio and the groups do not show a common purpose or give a quality grade.

`-component` selects one component after the calculation.
The report keeps its row, each edge with that component at either end, its cycle, and all assignments.

JSON fields are mandatory and have the order below.
Empty collections are arrays.

| Report element | Fields |
| --- | --- |
| Report | `query` (`"components"`), `version` (`"4"`), `scope`, `gaps`, `testSupport`, `component`, `assignments`, `components`, `edges`, `internal`, `cycles`. |
| Assignment | `package`, `component`. |
| Component | `id`, `incoming`, `outgoing`, `outgoingRatio`, `incomingFrom`, `outgoingTo`, `groups`. |
| Edge, internal item | `from`, `to`, `imports`. |
| Cycle | `members` with component IDs, `path` with edges. |
| Package import | `from`, `to`, `sites`. |
| Site | `file`, `line`, `column`. |

`internal` gives the imports between packages of one component.
These imports do not change a count or the ratio. They are the edges of the groups.

`groups` is a list of groups. Each group is a list of package paths.
Packages are in path order, and groups are in the order of their first packages.

A cycle is a largest set of components in which each component has a path to each other component.
`path` starts and ends at the same component. It is one example and can omit members.

A component cycle does not prove a Go import cycle.

`scope` and `gaps` have the same meaning as in the [inventory](#inspection).

`testSupport` gives the `test_support` patterns of the model.
The report field `component` gives the selected ID, or `null` without a filter.

Text gives the same data with one record on each line.
Both formats sort strings in UTF-8 byte order and sites by file, line and byte column.

Each of these conditions gives status `1` and no report.

| Condition | Message |
| --- | --- |
| Model file error | `cannot read architecture/model.yaml` |
| Model decode error | `cannot parse architecture/model.yaml` |
| No components in the model | `model has no components` |
| Unknown component ID | `component not in model` |
| Different module paths in the model and `go.mod` | `model module does not match go.mod` |
| Production package without a component | `package has no component; run starchart for details` |
| Unknown ownership or missing evidence for an import | `incomplete package inventory` |

The [load, cancellation and write errors](#import-path-reports) also apply.
If the model breaks a rule, the command prints the same findings as `starchart`.

The report shows package names, file names and ownership, so control access to it.
The [inspection design](../architecture/inspection.md#component-report-version-4) defines the complete contract.

### Component comparison

`-base FILE` compares the current build with the unchanged JSON output of `starchart inspect -components -json`.

`FILE` must be a regular file of at most 8 MiB below the current directory.
The command rejects symbolic links.

The file name must be a relative path with forward slashes.
Each part of the name has only letters, digits, `_`, `.` and `-`.

JSON fields are mandatory and have the order below.

| Report element | Fields |
| --- | --- |
| Report | `query` (`"component-comparison"`), `version` (`"4"`), `scope`, `gaps`, `testSupport`, `packages`, `imports`, `edges`, `cycles`, `components`. |
| Packages | `added`, `removed` with `package` and `component`. `reassigned` with `package`, `from` and `to`. |
| Imports | `added`, `removed` with package imports. `changed` with changed imports. |
| Changed import | `from`, `to`, `base` and `current` with the numbers of sites, `added` and `removed` with sites. |
| Edges | `added` with `edge` and `returnPath`. `removed` with edges. |
| Cycle item | `change`, `cause`, `base` with cycles, `current` with a cycle or `null`. |
| Component | `id`, `base`, `current`, `trend`, `ownershipChanged`, `incoming`, `outgoing`, `groups`. |
| Base, current | `incoming`, `outgoing`, `groups` with the number of groups, `outgoingRatio`. |
| Trend | `incoming`, `outgoing`. |
| Incoming, outgoing | `added`, `removed` with component IDs. |
| Groups | `added`, `removed` with groups. |

`imports` compares package pairs without their owners.

`changed` has only package pairs that both reports contain and that gained or lost an import site.
The removal of the final site of a pair is an import in `removed`.
A changed site does not change an edge, a neighbor or a count of neighbors.

The command matches the sites of each file in line order, so a moved line alone is not a change.
A move to a different file, or a new file name, gives one removed site and one added site for each import.

A file can import one package more than once. If its lines also move, the report can give a different site of that file as the new site.

If a file loses one import of a package and gains another import of the same package, the report shows no change.
The numbers of sites stay correct.

`returnPath` is a shortest path of edges from the target of a new edge back to its source.
Between equal paths, the first sequence of component IDs applies.
An empty list means that the edge closes no cycle.

`cycles` has an item for each current cycle and for each resolved base cycle.
`base` gives each base cycle that shares a component with the current cycle.

| `change` | Meaning |
| --- | --- |
| `existing` | A base cycle has the same components. |
| `new` | No component of the cycle was in a base cycle. |
| `expanded` | The cycle has more components than the base cycle, joins base cycles or has a new member after a split. |
| `split` | The cycle has only a part of the components of one base cycle. |
| `resolved` | No component of the base cycle is in a current cycle. |

`cause` is `null` except for `new` and `expanded`.
The value `ownership` shows that the current owners make the cycle without the imports in `imports.added`.
The value `code` shows that the cycle needs one or more of these imports.

The path of a new or expanded cycle starts with a new edge that makes or expands the cycle.
The other current paths start with the first edge of the cycle. Each base path comes from the base report.

`-reject-new-cycles` gives status `1` if an item is `new` or `expanded`, for both causes.
The command writes the complete report first, then the message `component cycles are new or expanded`.

A renamed component has a new ID, so it is a new member of its cycle.
A new edge between the members of an `existing` cycle passes. `edges` shows this edge.

`components` has only components with a changed neighbor, a changed group, an ownership change or an absent side.
A group with different packages is one removed group and one added group.

`trend` is the difference of the neighbor counts. The ratio and the groups have no trend.
It is `null` if a component is absent from one report, or if a changed package owner affects its measures.

If owners and imports change together, the report does not assign a changed group to one of the two causes.

`-edge FROM:TO` gives the report `component-edge` with version `"1"`.
Its fields are `query`, `version`, `scope`, `gaps`, `testSupport`, `edge` and `returnPath`.

Each of these conditions gives status `1` and no report, in addition to the conditions for component reports.

| Condition | Message |
| --- | --- |
| Base file that the command cannot read or does not permit | `cannot read base report` |
| Base file larger than 8 MiB | `base report exceeds 8 MiB` |
| Changed, damaged or inconsistent base report | `base report is malformed; write it again with starchart inspect -components -json` |
| Other report or version | `base report is incompatible: not component report version 4` |
| Base report with a filter | `base report is incomplete: component filter` |
| Unknown setting in the base report | `base report is incomplete: unknown` and the field name |
| Unknown setting in the current build | `current report is incomplete: unknown` and the field name |
| Other missing evidence | `base report is incomplete: evidence gap` or `current report is incomplete: evidence gap` |
| Different setting | `base report is incompatible: different` and the field name |
| No dependency between the components of `-edge` | `component dependency not found` |

The [comparison design](../architecture/component-comparison.md) defines the complete contract.

### Component breaks

The `-breaks` query uses the same complete production build as a [trial](#component-trial).
The JSON report has `query` equal to `"component-breaks"` and `version` equal to `"1"`.

| Field | Value |
| --- | --- |
| `scope`, `gaps`, `testSupport`, `unevaluated` | The build and limits of the trial. |
| `selection` | `component` or the dependency from `from` to `to`. Other fields are null. |
| `search` | The number of sets examined, the set limit, the option limit and `complete`. |
| `findings` | All direct findings before the trial. |
| `path` | One closed path through the selection, or an empty list for no cycle. |
| `omissions` | Each pair on that path once, with its sites, the result `breaks` and one `remaining` path if the cycle stays. |
| `options` | Each set with its `pairs` and `sites` counts, dependencies to `remove`, remaining `cycles` and changes to `findings`. |

Each removed dependency gives all package pairs and source sites. Each remaining path of an omission shows one supporting pair per dependency.

The trial gives all remaining cycles, including cycles outside the selection. Findings outside the changes stay the same.

The order is by number of pairs, then number of sites, then dependencies in report order.
The search examines at most 1000 sets because the number of sets can increase exponentially.
It gives at most 10 options because each option includes cycles and findings.

If sets remain, `complete` is false. The order does not measure the cost of a code change.

See the [search design](../architecture/component-breaks.md) for the algorithm, fields and text format.

### Component trial

`-components` with `-omit PATH:PATH` or `-model path` compares two views of one production build.

The first view is the current build with `architecture/model.yaml`.
The second view has one assumption:

- `-omit` hides each direct import of the second package in the first package.
- `-model` applies the owners and permissions of a second model to the same packages.

`-edge FROM:TO` is optional and selects a cycle.
The command writes only the report. The ordinary check does not use a trial.

The second model must be a valid model below the module root.
It must have the `version`, `module` and `test_support` of the current model.

It must give each production package a component. This rule excludes test support packages.

The JSON report has the fields of a [component comparison](#component-comparison), with the `query` value `"component-trial"` and version `"4"` for one omission or a model.

For two or more omissions, version `"5"` adds `pairs` to the assumption. Both `omitted` and `model` are null.
The list gives the imports with sites in package pair order.

`base` is the first view and `current` is the second view.
The `changed` list of `imports` is always empty.

These fields follow in the order below.

| Report element | Fields |
| --- | --- |
| Report | `assumption`, `unevaluated`, `support`, `cycle`, `permissions`, `restrictions`, `findings`. |
| Assumption | In version 4, `omitted` with the package import and its sites, or `model` with the path. The other field is `null`. |
| Support | `from`, `to`, `added`, `removed` with package imports. |
| Cycle | `from`, `to`, `before`, `after`. The value is `null` without `-edge`. |
| Before, after | `found`, `sites`, `forwardPath`, `returnPath`. |
| Permissions, restrictions | `added`, `removed` with `field`, `id` and `value`. |
| Findings | `added`, `removed` with `location`, `rule`, `message` and `fix`. |

`support` has the dependencies that both views contain with different package imports.

`forwardPath` is a shortest path from the first component of `-edge` to the second. `returnPath` is a shortest path back.

`found` is true only when both paths exist.
`sites` is the number of different import sites on the two paths.

`permissions` compares the fields of the two models that permit a dependency.
`restrictions` compares the fields that forbid a dependency or apply a rule to more code.
Both lists include the fields that only an unevaluated check uses.

An added permission or a removed restriction makes the policy wider.
A removed permission or an added restriction makes it narrower.

When only one model has a rule, `restrictions` also gives its exceptions and its permitted packages.
These entries name the parts that the rule does not restrict.

If only one of the two models has a list in the scope of a rule, the other model gives the value `*` for that list.

The [trial design](../architecture/component-trial.md#permissions-and-restrictions) gives the fields of each list.

`findings` covers the layer, test support, component, external module and `forbid_imports` checks.

`unevaluated` lists the checks that the trial does not make:

- Compilation, tests and runtime behavior.
- The symbol, import path and method rules.
- The declared interfaces of exported APIs.
- Test files and files outside this build.
- Component patterns without a package, unused dependencies, and the owners of test support packages.
- Design records.

A complete report gives status `0`, also with a new finding.
Each of these conditions gives status `1` and no report, in addition to the conditions for component reports.

| Condition | Message |
| --- | --- |
| Second model that the command cannot read, does not permit or finds invalid | `check the proposed model; run starchart with -model for its findings` |
| Different value in the second model | `proposed model is incompatible: different` and `version`, `module` or `test_support` |
| Production package without a component in the second model | `proposed model is incomplete: package has no component` |
| Unknown setting in the build | `current report is incomplete: unknown` and the field name |
| Other missing evidence | `current report is incomplete: evidence gap` |
| No dependency between the components of `-edge` | `component dependency not found` |
| No import for `-omit` in the build | `package import not found` |

The [trial design](../architecture/component-trial.md) defines the complete contract.

### Component moves

`-components -propose ID` evaluates each move of one package or one connected group of component `ID` to each other component.
Permissions stay fixed, and no source or model file changes.

The JSON report has `query` `"component-moves"` and version `"1"`.

| Report element | Fields |
| --- | --- |
| Report | `query`, `version`, `scope`, `gaps`, `testSupport`, `component`, `unevaluated`, `useful`, `moves`, `rejected`. |
| Move | `id`, `useful`, `packages`, `edges`, `cycles`, `components`, `findings`, `grants`. |
| Rejected | `id`, `reason`, `fromLayer`, `toLayer`, `grants`. |
| Grant | `field`, `id`, `value`, `imports`. |
| Import | `path`, `file`, `line`, `test`. |

`id` has the form `KIND:PATH:OWNER`, where `KIND` is `package` or `group`, `PATH` is the package or first sorted package of the group, and `OWNER` is the target component ID.

`grants` lists each missing `components.depends_on` or `components.modules` permission that has a new denied import site across all loaded files.
Each grant includes only those new sites, including test files and other targets.

`useful` is `true` only when the move resolves or splits a cycle or removes a `component-dependency` or `component-module` finding.
It must add no new or expanded cycle, add no new finding, need no grant and drop no model rule.

`reason` is `different-layer`, `empty-component` or `isolated-layer`.

Add `-select KIND:PATH:OWNER` to write the proposed model to standard output without grants.
The command verifies that the written model is valid and has the same structure as the evaluated move.

Each of these conditions gives status `1` and no output, in addition to the conditions for component reports.

| Condition | Message |
| --- | --- |
| Unread source files in the module | `current report is incomplete: unread files` |
| Model file larger than 1 MiB for `-select` | `model exceeds 1 MiB` |
| Move not in the current build | `component move not found` |
| Selected move is rejected | `component move is not permitted: <reason>` |
| Model with a YAML alias | `the model has a YAML alias: write its value in each location` |
| Written model fails validation | `proposed model is invalid` |
| Written model differs from the evaluated move | `proposed model differs from the evaluated move; run the command again` |

The [component moves design](../architecture/component-moves.md) defines the complete contract.

### Package impact

`-snapshot REVISION` writes the inventory of one build with its tests, a commit ID and, with `-model path`, the package owners.
It also writes the exported functions, methods and types of the production packages, with their uses in the module.

The output is always JSON. Its limit is 32 MiB.

| Report element | Fields |
| --- | --- |
| Snapshot | `query` (`"snapshot"`), `version` (`"2"`), `revision`, `scope`, `gaps`, `model`, `assignments`, `packages`, `declarations`, `interfaceUses`. |
| Assignment | `package`, `component`. |
| Declaration | `package`, `kind`, `receiver`, `name`, `signature`, `typeParameters`, `parameters`, `results`, `site`, `uses`. |
| Interface use | `name`, `parameters`, `results`, `uses`. |
| Uses | `file`, `use`, `sites`. Each site is a pair of line and column. |

A snapshot discloses these names, signatures and source positions. It contains no function bodies.

The command does not read a version `"1"` snapshot. Write both snapshots with the same Starchart version.

`-impact` reads unchanged snapshots. The name and link rules of a [base report](#component-comparison) apply to each snapshot and to the changed file list.
The size limits are different, as the table below shows.

The list has the output format of `git diff --name-only -z --no-renames`. Each name ends with a NUL byte.
The command compares the names with the snapshots and does not open them.

| Report element | Fields |
| --- | --- |
| Report | `query` (`"impact"`), `version` (`"2"`), `proposal`, `scope`, `gaps`, `base`, `head`, `unknown`. |
| Base, head | `revision`, `model`, `affected`, `declarations`, `consumers`, `tests`. |
| Affected package | `package`, `owner`, `evidence`, `reasons`, `files`. |
| Declaration | `package`, `kind`, `receiver`, `name`, `evidence`, `reasons`, `signature`, `site`, `uses`. |
| Use | `path`, `variant`, `forTest`, `owner`, `evidence`, `use`, `file`, `line`, `column`. |
| Consumer, test | `path`, `variant`, `forTest`, `owner`, `evidence`, `reason`, `steps`. |
| Unknown item | `side`, `kind`, `name`, `reason`. |

`proposal` gives the package of `-package` or of the `-symbol` declaration, and `head` is then `null`.
Each step has the fields of an [import path report](#import-path-reports).

An affected package has one or more of these reasons.

| Reason | Meaning |
| --- | --- |
| `changed-file` | The package has a listed file at this revision. |
| `added`, `removed` | Only the head, or only the base, has the package. |
| `reassigned` | The two models give different owners. |
| `changed-declaration` | An exported declaration of the package changed. |
| `proposed` | `-package` selects the package, or `-symbol` selects its declaration. |

`consumers` gives production packages. `tests` gives internal and external test packages.
A package is not a consumer if a change affects its production variant.

Each item has one shortest path to an affected package in the same revision.

`evidence` is `possible` for an import path.
It is `known` for each affected package.
It is also `known` for an affected test variant, with the reason `affected-package` and no steps.

A listed file affects only the variants that contain it. All other reasons affect all variants of the package.

`declarations` compares the exported functions, methods and types of the production packages.
It is empty for `-package`. Each declaration has one of these reasons.

| Declaration reason | Meaning |
| --- | --- |
| `added`, `removed` | Only the head, or only the base, has the declaration. |
| `signature` | The text of a type parameter, a parameter type or a result type differs. |
| `parameter-names` | Only the names of parameters or results differ. |
| `proposed` | `-symbol` selects the declaration. |

The base side keeps the site and the uses of a removed declaration.
The `evidence` of a use separates references from unresolved calls.

| Use evidence | Meaning |
| --- | --- |
| `known` | The source at this site refers to the declaration. |
| `unknown` | The site uses an interface method with the same name and the same number of parameters and results. The target is not resolved, and the site can have no relation to the declaration. |

`consumers` and `tests` still show import paths. A package can thus be a `possible` importer and also have a `known` use.

A `known` test variant belongs to the affected package. It can have no use of the declaration.

No reason states that a change is compatible, or that it has a runtime effect.
The report does not detect or explain these changes:

- A function body or a comment.
- The definition of a type that both revisions have.
- A constant, a variable, an unexported declaration or an exported method of an unexported type.
- A change between a value receiver and a pointer receiver.

The report also gives no use for these sites:

- An assignment or a conversion of a type to an interface.
- A call through a function value. Only the use that takes the value is known.
- A file that imports `C`.

The types can be identical when `signature` differs only in the name of a type parameter or in an alias.

| Unknown reason | Meaning |
| --- | --- |
| `outside-inventory` | Neither snapshot has the listed file. |
| `not-in-changes` | The snapshots show a different file that the list does not contain. |
| `no-supported-change` | The listed production file contains no declaration of the report. |
| `no-typed-syntax` | The file imports `C`, so the report finds no uses in it. |
| `no-component` | The model gives no component for the package. |

A null `side` applies to both revisions.
A snapshot has no content hash, so the report cannot find an omitted file with the same imports and import sites.

`gaps` always has `dynamic-use`, `external-consumer`, `other-build` and `unsupported-change`.
A proposal adds `head`. A snapshot without a model adds `base-model` or `head-model`.

A proposal permits unknown settings. A comparison requires two complete snapshots with equal settings.

Each of these conditions gives status `1` and no report. `<side>` is `base` or `head`.

| Condition | Message |
| --- | --- |
| File that the command cannot read or does not permit | `cannot read <side> report` or `cannot read changed file list` |
| Snapshot larger than 32 MiB, or list larger than 8 MiB | `<side> report exceeds 32 MiB` or `changed file list exceeds 8 MiB` |
| Changed or damaged snapshot | `<side> report is malformed; write it again with starchart inspect -snapshot REVISION` |
| Other report or version | `<side> report is incompatible: not snapshot report version 2` |
| Unknown setting | `<side> report is incomplete: unknown` and the field name |
| Other missing evidence | `<side> report is incomplete: evidence gap` |
| Commit ID that differs from `-revisions` | `<side> report has a different revision` |
| Different setting | `head report is incompatible: different` and the field name |
| Incorrect list format | `changed file list is malformed; write it with git diff --name-only -z --no-renames` |
| Package that the base snapshot does not have | `package not in base report` |
| `-symbol` declaration that the base snapshot does not have or support | `exported function, method or type not in base report` |
| Selector with two different matches | `ambiguous declaration` |
| More than 250,000 uses on one side | `impact report exceeds 250000 declaration uses` |
| More than 250,000 steps on one side | `impact report exceeds 250000 path steps` |
| Snapshot larger than 32 MiB during capture | `snapshot exceeds 32 MiB` |

The report does not permit you to omit tests.
See [Trace a package change](check-module.md#trace-a-package-change) for the steps.
The [package design](../architecture/package-impact.md) and the [declaration design](../architecture/declaration-impact.md) define the complete contract.

## View command

`starchart view` writes one validated model as HTML on standard output.
Use `-format json` for the equivalent JSON report.
The default model path is `architecture/model.yaml` and the default format is `html`.

The model path must be a relative file path with no `..` segment and must differ from `.`.
The command rejects unknown flags and flags for check or reserve.

Only `-path` accepts positional arguments.
The last value of a flag applies.

Format names are case-sensitive.

Use `starchart view -help` for help on standard error.

Status `0` means that the command wrote a complete report.
Status `1` means a model finding, file error, inspection error, cancellation, rendering error or output error.
Status `2` means incorrect usage or a request for help.

Diagnostics and help go only to standard error.
An output failure or late cancellation can leave partial or complete bytes on standard output.
The command does not retry a write.

Cancellation cannot interrupt a blocked reader or writer.

The report shows system context, directed runtime relationships, containers, layers and components.
It includes every container membership, package pattern and owner layer.
It shows layer isolation, permitted layer uses, external grants and reasons, permitted component dependencies and module permissions.

Each permission is one condition for an import.
Runtime relationships do not grant import permission.
Test policy and custom rules are validated but excluded from the declarations.

In the default report, observed imports, findings and resolved package lists are unavailable.

The default JSON report has `report_version: 1`, the model's `model_version`, and `scope: "declared"`.
The root also has `module`, `system`, `people`, `external_systems`, `relationships`, `containers`, `layers` and `components`.
The [report design](architecture-views.md#report-format) defines all object fields.

JSON lists preserve declaration order, including parallel relationships.
Reverse component memberships preserve component order.
Empty collections are `[]`.

HTML groups relationships by source in order of first occurrence.
Rows within each source group preserve declaration order.

Absent relationship technology is `""` and absent isolation is `false`.
IDs retain their model values. Reference fields identify their target namespace.

HTML and JSON use the same report data.
Decoded JSON preserves descriptive values.

The report version is independent of the model version.
An incompatible report change requires a new report version.

The same program and inputs produce the same bytes, with a final newline for JSON.
For an observed report, the inputs include the source, the dependencies and the build settings.

The command creates no files and starts no browser.
The caller selects output file permissions and must protect private paths and descriptions.
Treat strings from JSON as untrusted data.

A symbolic link can reach outside the working directory.
Trust the selected file location.

Large models and buffered output can exhaust host memory.
Host resource limits apply.

### Observed build

| Flag | Meaning |
| --- | --- |
| `-observed` | Loads the current Go build and adds its imports and findings. |
| `-tests` | Includes test variants. Requires `-observed`. |
| `-path FROM TO` | Adds one shortest import path. Requires `-observed`. |

The `-path` flag uses the selectors of [import path reports](#import-path-reports).
Put both selectors after all flags.

The report compares packages and imports with the owners, layers, permissions, test support and custom import rules.
It includes only the current build.
The ordinary check also examines other targets, unread files, patterns without packages, unused dependencies, symbols, path and method rules, exported APIs, and design records.

The JSON report has `report_version: 2`, `scope: "observed"` and the additional object `observations`.
This object has `build`, `gaps`, `packages` and `path`.
The [report design](architecture-views.md#json-version-2) defines the fields.

| Evidence | Result |
| --- | --- |
| Import without a finding | HTML label “Observed” and an empty `findings` list. This is not a permission. |
| Import with a finding | HTML label “Observed, Prohibited” and the location, rule, message and fix of each finding. |
| Permitted component dependency without an import | “No observed import in this build.” |
| Package without a component | `owner: null` and “Owner unavailable”. |
| Unknown build setting | A null value, a name in `gaps` and “Unavailable”. |
| Build without a `-tags` list | An empty `tags` list and “None”. |
| Known packages without a path | `found: false`, no steps and “Unreachable in this build.” |

All these results give status `0`.
Missing necessary evidence gives status `1` and no report.

The diagnostic is `starchart: observations unavailable: ` and an [inspection message](#import-path-reports).
A model for a different module gives `starchart: model module does not match go.mod`.

## System interface checks

Each module keeps its own model and check result.
Use [the system command](check-system.md) to compare reports from separate units.
A system permission cannot suppress a local finding.
