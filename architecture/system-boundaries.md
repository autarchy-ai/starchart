# System interface checks

This design specifies the local comparison in [decision 0016](../docs/decisions/0016-system-boundaries.md).
It also specifies the operation checks in [decision 0028](../docs/decisions/0028-service-operation-contracts.md) and [decision 0029](../docs/decisions/0029-python-service-calls.md).
Each Go module keeps its own model and check result.

Each local check and the system check must pass in CI.
A system permission cannot change a local result.

## Components

```mermaid
flowchart TD
    C[cmd/starchart] -->|files and CI inputs| M[internal/model]
    C -->|validated inputs and context| K[internal/code]
    C -->|unit, revision, bindings and build directory| K
    M -->|document values| S[schema]
    M -->|contract bytes| O[kin-openapi]
    K -->|types and native names| M
```

The command selects `system` before the module and reservation commands.
It controls file access, cancellation and output.
The comparison has no package loader, adapter, credential lookup, network request or subprocess.

The comparison accepts reports from separate producers.
`starchart inspect -report` is the [producer for Go](#go-report-producer).
The [Python producer](python-producer.md) supplies reports for Python packages.

The producers do not start the comparison.

The schema package compiles each embedded schema with its own identifier.
It shares the compiler and the sorted leaf errors with the module check.
The model package validates references.

It also reads OpenAPI contracts and returns only a digest and the operation IDs.

The code package builds indexes for owners, public names and permissions.

The code package compares reports with these indexes.
Its result uses separate `Denial` and `Gap` types with structured evidence.

The local check keeps `finding.Finding` and its schema error conversion.
The system parsers return fixed `InputError` rules.
They do not copy schema error text into the result.

This boundary prevents input values and host paths in diagnostics.
The schema package shares validation logic, but the system path does not use the local finding conversion.

The comparison checks input counts before it builds indexes.
It bounds input gaps and service declarations before it adds results.

Each required operation and each observed operation counts toward the result limit.

Owner indexes use native name segments for Go and Python.
The comparison builds these indexes once per check.

The checker keeps the packages, dependencies and process rules of [the architecture model](model.yaml).
[Design 0139](designs/0139-python-producer.md) adds the container for the Python producer.
The schema package has no process operations.

## Data flow

```mermaid
flowchart LR
    subgraph Build["Trusted CI boundary"]
        CI[CI operator] -->|approved policy| Policy[(System YAML)]
        Git[(Build inputs and checkout revisions)] -->|selections and commits| CI
        Go[Go command]
    end
    subgraph Evidence["Producer boundary"]
        G([starchart inspect -report]) -->|validated import observations| R[(Local JSON reports)]
        ClientMap[(Consumer client map)] -->|class, service and method names| A
        A[Python producer] -->|import and operation observations| R
        Spec[(Provider OpenAPI contracts)]
    end
    subgraph Local["Checker process boundary"]
        Read([Read and validate]) -->|units, grants and reports| Compare([Compare evidence and permissions])
        Read -->|contract digests and operation IDs| Compare
        Embedded[(Embedded schemas)] -->|shape rules| Read
        Read -->|input gaps| Write([Format result])
        Compare -->|observations, declarations, requirements, operations, gaps and denials| Write
    end
    CI -->|unit, revision and bindings| G
    Go -->|packages, module selections and directories| G
    Policy -->|intent| Read
    CI -->|paths, contract references, expected revisions, expected scopes and bindings| Read
    R -->|untrusted bytes| Read
    Spec -->|untrusted bytes| Read
    Write -->|stdout result and exit status| CI
    Write -->|stderr diagnostics| User[Local operator]
```

## Document conventions

The schemas use [JSON Schema 2020-12](https://json-schema.org/draft/2020-12).
Each object has only the fields that its definition lists.
All fields are mandatory unless the definition specifies an alternative or an optional field.

Each scalar is a nonempty string unless the definition gives a different type.
Lists are arrays and can be empty unless a minimum applies.
Comparisons use exact case.

An ID matches `[a-z][a-z0-9_-]{0,62}` in full.
A repository or contract reference has one or more slash-separated ID segments.
A revision is a full Git object ID with 40 or 64 lowercase hexadecimal digits.

The null object ID is invalid.
All regular expressions apply to the complete string.
A version field for a document contains the string `"1"`.

A system model, its result and an import report can also have version `"2"`.

Producer versions and dependency versions have separate meanings.

## System model

`schema/system.schema.json` specifies one YAML document of version 1.
This example gives the complete version 1 shape.
[Service operations](#service-operations) gives the additions of version 2.

```yaml
version: "1"
units:
  - {id: shop, repo: team/shop, language: go, root: example.org/shop}
  - {id: stock, repo: team/stock, language: go, root: example.org/stock}
interfaces:
  - {owner: stock, id: read, imports: [example.org/stock/api]}
  - {owner: stock, id: http, service: contracts/stock/v1}
permissions:
  - {consumer: shop, provider: stock, interface: read}
services:
  - {consumer: shop, provider: stock, interface: http}
```

- `units` has at least one entry. Each ID identifies one unit. A repository reference can have several units.
- `language` is `go` or `python`. Each language and root pair has one owner.
- Each owner and interface ID pair occurs once. Exactly one of `imports` and `service` occurs.
- `imports` lists one or more exact public names. Each name occurs once per language across all interfaces. Wildcards give no access.
- `service` is an opaque contract reference. Each reference has one interface. The checker never opens the reference.
- Each grant list has unique triples. The consumer and provider IDs must differ. All units and provider interfaces must exist.
- `permissions` accepts only import interfaces in the consumer language. `services` accepts only service interfaces and permits different languages.
- A service grant declares intent only. It gives no import permission. Cycles between units are valid.

For Go, [module.CheckPath and module.CheckImportPath](https://pkg.go.dev/golang.org/x/mod/module) validate roots and import names respectively.
`model.Within` compares complete path segments.
The deepest declared root owns a public name.

A parent cannot publish a nested unit's package.
Public names exclude the Go path segment `internal`.

Python names use dots between [identifiers](https://docs.python.org/3/reference/lexical_analysis.html#identifiers).
Version 1 accepts the ASCII subset `[A-Za-z_][A-Za-z0-9_]*` except Python 3 hard keywords.
This subset avoids Unicode normalization conflicts.

[PEP 8](https://peps.python.org/pep-0008/#package-and-module-names) gives style guidance only.
Equal roots and roots that contain another root at a dot boundary cause an ownership error.
Public names must equal the owner root or start with that root and a dot.

## Service operations

System model version 2 has all the version 1 fields and an optional `operations` list on service interfaces.
`schema/system-v2.schema.json` specifies it and refers to the version 1 schema for the shared parts.
The version 1 schema does not change.

```yaml
version: "2"
units:
  - {id: shop, repo: team/shop, language: python, root: shop}
  - {id: stock, repo: team/stock, language: go, root: example.org/stock}
interfaces:
  - {owner: stock, id: http, service: contracts/stock/v1, operations: [getItem, listItems]}
permissions:
  - {consumer: shop, provider: stock, interface: http}
services:
  - {consumer: shop, provider: stock, interface: http, operations: [getItem]}
```

- `operations` on an interface lists the public operations of the provider. It needs `service`.
- `operations` on a service link lists the operations that the consumer requires.
- Each list has at least one entry and no duplicates.
- An operation ID matches `[A-Za-z0-9_][A-Za-z0-9_./:-]{0,127}`.
- A link can have `operations` only if its interface has `operations`. Otherwise the model gives `invalid-model`.
- A link without `operations` stays opaque and gives no decision, also when its interface has `operations`.
- `permissions` also accepts a service interface with `operations`, for each pair of languages.

A required operation that the interface does not list is valid policy data.
The comparison reports it, because the consumer and the provider can change independently.

### Contract evidence

CI supplies one `-contract REFERENCE=FILE` for each interface with `operations`.
`REFERENCE` is the `service` value of that interface.

`model.ParseContract` does these steps:

1. Reject more than 8 MiB of data and text that is not UTF-8.
2. Read the `openapi` field and reject a second YAML document.
3. Accept OpenAPI 3.0 and 3.1 only.
4. Load the bytes with the default `openapi3.Loader`, which refuses each `$ref` to a different document.
5. Validate the document without the checks of examples, default values and patterns.
6. Return the SHA-256 digest of the bytes and the set of `operationId` values below `paths`.

The size limit does not limit the time to resolve references.
A small document with nested references can take an exponential time.
Thus the command gives all contracts together 10 seconds, and then the result has a `resource-limit` gap.

The loader keeps other external links, for example `externalValue` and `operationRef`, as data.
It never opens them.

The omitted checks do not affect operation identity.
The pattern check rejects valid expressions that the Go regular expression package does not support.

Webhooks and callbacks are requests that the provider sends.
Thus their operations are not in the set, and the check for duplicate IDs does not include them.

The library does not read `components.pathItems` of OpenAPI 3.1.
A contract with this field gives `invalid-contract`.
The library resolves each local `$ref` from the root of the document, also in a schema with `$id`.

A contract gap names the provider and the contract reference.
It names no unit, because a gap with a unit blocks all decisions of that unit.
It blocks the operation decisions for that contract, but it does not block import decisions.

| Gap rule | Condition |
| --- | --- |
| `missing-contract` | An interface with `operations` has no contract input. |
| `unknown-contract` | An input names no interface with `operations`. This gap has no names, because the reference is unverified input. |
| `unsupported-version` | The document is not OpenAPI 3.0 or 3.1. |
| `external-reference` | A `$ref` names a different document. |
| `ambiguous-operation` | Two operations have one `operationId`, or two paths differ only in the names of their parameters. |
| `invalid-contract` | The document is invalid, or a local reference has no target. |

`duplicate-input`, `input-error` and `resource-limit` also apply to contracts.

### Operation decisions

The comparison makes one decision for each required operation.
It needs valid evidence for the consumer, the provider and the contract.
The first applicable rule gives the denial.

| Order | Condition | Rule | Repair |
| --- | --- | --- | --- |
| 1 | The contract does not have the operation. | `missing-operation` | Require an operation of the contract, or restore the operation. |
| 2 | The interface does not expose the operation. | `private-operation` | Require an exposed operation, or expose this operation after a review. |
| 3 | The consumer has no permission for the interface. | `missing-permission` | Add the permission after a review. |

Each decision gives the consumer and provider revisions, the contract reference, the contract revision and the operation.
The contract revision is `sha256:` and the hexadecimal digest.

The digest identifies the bytes that the checker read.
It does not prove that the contract belongs to the provider revision.
CI must take the file from the provider checkout at the expected revision.

### Observed operations

A [version 2 report](#report-version-2) gives the operations that the consumer source uses.
The comparison makes one decision for each use with an `operation`.

It applies the three rules for [required operations](#operation-decisions) first, then this rule:

| Order | Condition | Rule | Repair |
| --- | --- | --- | --- |
| 4 | The service link of the consumer does not list the operation. | `undeclared-operation` | Remove the use, or add the operation to the service link after a review. |

A consumer without a service link, or with a link without `operations`, also gets this denial.
A decision needs valid evidence for the consumer, the provider and the contract.

A required operation without a use stays a declaration.
It gives no finding, because source evidence cannot show that the operation is unnecessary.

These gaps name the consumer and, when known, the provider:

| Gap rule | Condition | Repair |
| --- | --- | --- |
| `unresolved-operation` | The report has a use without an `operation`. The gap gives its site. | Call a mapped method on a receiver with the client type. |
| `unmapped-service` | A version 2 report omits a service, but the service link of the consumer lists its operations. | Add the service to the client map. |
| `unknown-service` | The report names a service that has no interface with `operations` in a different unit. | Correct the client map or the system model. |

A version 1 report gives no `unmapped-service` gap, because its producer does not examine service operations.
The result then shows only the declared requirements.

### Compatibility

| Input | Result |
| --- | --- |
| Version 1 model | The same result as before, with result version `"1"`. |
| Version 1 model with `operations` | `invalid-model` |
| Version 1 model with a `-contract` input | `unknown-contract` |
| Version 2 model without `operations` | The same decisions as for version 1, with result version `"2"`. Each service link stays opaque. |
| Version 1 reports only | The same result as before, without `operations`. |
| Version 2 report with a version 1 model | `unknown-service` for each service of the report |
| Version 2 model with `operations` | One decision for each required operation and an independent list of declared services. |

To change a version 1 model to version 2, change only its `version` value.

## Import report

`schema/import-report.schema.json` specifies one JSON object per unit.
The example shows one complete Go build.

```json
{
  "version": "1",
  "producer": {"name": "inventory", "version": "0.1.0"},
  "unit": "shop",
  "revision": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "scope": {"language": "go", "goos": "linux", "goarch": "amd64",
            "tags": [], "cgo": false, "tests": true},
  "coverage": {"status": "complete", "gaps": []},
  "imports": [{
    "source": "example.org/shop",
    "target": "example.org/stock/api",
    "site": {"path": "main.go", "line": 8, "column": 2},
    "resolution": {"kind": "go", "module": "example.org/stock",
                   "version": "v1.2.0", "revision": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
  }]
}
```

The producer name is an ID.
Its version matches `[A-Za-z0-9][A-Za-z0-9._+-]{0,63}`.
The unit ID and scope language must agree with the model.

Each source belongs to the report unit.
Each target gives the absolute native import name after relative import resolution.

A site gives a unit-relative file and physical line and UTF-8 byte column.
Both numbers are integers from 1 through 2147483647.

For Python, the path starts at the directory that contains the root import package.

Go scope has an optional `goVersion`, OS and architecture IDs, distinct build tags, and Boolean `cgo` and `tests` fields.
`goVersion` is the release of the Go installation, for example `go1.27.5`. Older reports omit it.

Each tag matches `[A-Za-z0-9_.]+`.
Python scope has only `language: python`, `interpreter` (a producer version string), `platform` (an ID) and `tests` (Boolean).

Each report covers one configuration.
CI gives the [expected scope](#expected-build-scope) of each unit and runs separate comparisons for other configurations.
The host configuration has no effect.

`complete` means that the producer checked every applicable file and import in that scope.
It has an empty gap list.
`incomplete` has one or more gap IDs.

An incomplete report gives a gap even with no imports.
All units must have reports, including units with only service interfaces.
Only complete evidence can establish an empty import set.

### Report version 2

`schema/import-report-v2.schema.json` specifies version 2 and refers to the version 1 schema for the shared parts.
Version 2 has all the version 1 fields and two mandatory lists.

```json
{
  "version": "2",
  "services": ["contracts/stock/v1"],
  "operations": [
    {"service": "contracts/stock/v1", "operation": "getItem",
     "site": {"path": "shop/app.py", "line": 14, "column": 12}},
    {"service": "contracts/stock/v1",
     "site": {"path": "shop/app.py", "line": 20, "column": 5}}
  ]
}
```

The example shows only the changed fields.

- `services` gives the contract references that the producer examined, without duplicates.
- `operations` gives the uses in the source. Each `service` must occur in `services`.
- `operation` has the syntax of an [operation ID](#service-operations). A use without it is unresolved.
- `site` has the same rules as the site of an import.

An empty `operations` list shows that the producer found no use of the examined services.
It does not show that no request occurs.

`starchart inspect -report` writes version 1.

### Resolution alternatives

| `kind` | Other fields | Meaning |
| --- | --- | --- |
| `go` | `module`, `version`, optional `replacement`, optional `revision` | Original module path and selected version |
| `standard` | None | Go standard library |
| `python` | `package`, `detail`, optional `revision` | Import package root and target detail |
| `unknown` | None | Coverage gap |

The resolution kind must agree with the language unless it is `unknown`.
A Go selection uses a canonical module version or `local` for a workspace or main module.
`module.Check` validates each version and path pair for a remote module.

A replacement has either `{local: ID}` or `{module: PATH, version: VERSION}`.
The local ID must equal the resolved provider unit ID.
CI maps that unit ID to the actual build input without a host path.

A remote replacement has a canonical version.

The [original module](https://go.dev/ref/mod#go-mod-file-replace) determines the import namespace.
The replacement determines the source selection for the binding.

The target must belong to the resolved root at a segment boundary.
A declared Go module must agree with the deepest matching unit.
A different selection under a declared root gives a gap.

A local replacement that names a different unit or an unknown ID gives an `unresolved-provider` gap.
A remote replacement that names a different declared unit also gives a gap.

For a standard import, `model.IsStandard` must return true without a matching unit.
For Python, `package` gives the import root, independent of the distribution name.

`detail` is `exact` or `collapsed`.
A collapsed target gives a gap when an interface rule needs its submodule.
This applies to a target that names a different unit or a parent of a declared Python root.

If the package and a unit overlap, their roots must agree.

Other collapsed targets stay with the local check, for example a standard library package.
A collapsed target in the same unit has no interface rule.

A missing or inconsistent resolution gives a gap.
An exact target outside all unit roots stays with the local check if its resolution is consistent.
Version 1 cannot verify a local replacement for an external module.

That selection gives an `unresolved-provider` gap.

A same-unit import uses the report revision.

Any supplied same-unit revision must agree.
Each cross-unit import must have a provider revision and a CI binding.

## Go report producer

`starchart inspect -report UNIT -revision REV [-bind JSON]...` gives the import report of one Go build.
[Inspection](inspection.md#command-interface) specifies the flags, messages and exit codes.
The command uses the load, inventory and source evidence of that design.

The caller supplies the facts that the build cannot prove.
These are the unit ID, the checkout revision and the provider revisions.
The build supplies all other facts.

### Bindings

The producer accepts the same JSON value as `starchart system -bind`.
Thus CI writes each binding once and gives it to both commands.
`model.ParseBinding` checks each value.

The producer also rejects these bindings before the load:

- A consumer that is not the report unit
- A resolution kind that is not `go`
- A second binding for the same original module

A binding adds a revision only if its full selection equals the selection from the build.
The comparison includes the original module, version and replacement.

The producer ignores a binding that agrees with no import.
The system check reports that binding as unused.

### Selection rules

The resolution comes from the module of the package that Go selected for the import.
A nested module thus keeps its own identity, although its path starts with the path of its parent.

| Build evidence | Resolution without a revision |
| --- | --- |
| Standard package | `standard` |
| Package of the report module | `go`, module path, version `local` |
| Workspace peer, which is a main module | `go`, module path, version `local` |
| Versioned module | `go`, module path, selected version |
| Module with a versioned replacement | As for a versioned module, plus the replacement module and version |
| Module with a local replacement | As for a versioned module, plus `local` with the provider ID of the binding |
| Unknown owner, or no version for a module that is not a main module | `unknown` |

Imports from the report module never use a binding.
The comparison uses the report revision for them.

For a local replacement, the module path in the `go.mod` file of the selected directory must equal the original path.
Go accepts a different path, but then the code comes from a different module.
The caller must make sure that the provider ID names that directory.

A selection without an equal binding stays in the report.

| Selection without an equal binding | Report entry | System result |
| --- | --- | --- |
| Version or workspace peer, with or without a versioned replacement | `go` without `revision` | `unresolved-provider` for a declared unit |
| Local replacement | `unknown` | `unresolved-provider` |

A report cannot give a local replacement without a unit ID.
Without its replacement, the entry gives a false selection. Thus the producer gives `unknown`.

The same rule applies if the `go.mod` file is missing or gives a different path.
In a vendored build, Go compiles the copy in `vendor` and gives no module directory.
Thus a vendored local replacement also gives `unknown`.

These entries are observed imports with their sites.
Coverage thus stays `complete`, and the system check can name each site.

### Report contents

The producer name is `starchart`.
Its version is the main module version in the Go build information.
An empty version or `(devel)` gives `devel`.

Each source is the path of the importing package.
An external test package gives the path of the package under test.
Its own path can be outside the module root.

Several test variants can contain one file.
The producer removes identical entries and uses the entry order of the [comparison result](#result-contract).
The report omits the pseudo-import `C`, because it names no package.

The scope needs explicit or proven `goos`, `goarch`, `tags` and `cgo` values.
An unknown value stops the report.

The producer also gives the `goVersion` that inspection records. It omits a version that inspection cannot read.

The producer reads no directory name into the report.
Sites are relative to the module root, and a local replacement gives only the unit ID.

The producer encodes the report once.
It gives these bytes and the final line feed to `model.ParseImportReport`, which is the parser of the system check.

Only accepted bytes go to standard output.
This applies the [report schema](../schema/import-report.schema.json), the native name rules and the size limits.

## Command and evidence

```text
starchart system -model FILE [-format text|json]
  [-report UNIT=FILE]... [-expect UNIT=REV]... [-expect-scope UNIT=JSON]... [-bind JSON]...
  [-contract REFERENCE=FILE]...
```

The flags `-h` and `-help` show help.
Help lists these flags, the default text format, the local file boundary and all exit codes.
The main help lists `system`.


Each binding is one JSON argument.
For the example above, CI supplies this value.

```json
{"consumer":"shop","provider":"stock","resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}
```

CI obtains each binding from the build inputs independently of the reports.
It maps local IDs to actual checkouts.
The binding contains the exact resolution object with the revision.

Only Go and exact Python resolutions qualify.
Each ordered unit pair has at most one selection per run.
Several imports can share that binding.

### Expected build scope

An expected revision does not identify a build.
Two builds of one revision can have different files and thus different imports.
CI gives the expected scope of a unit independently of its report.

```sh
-expect-scope 'shop={"language":"go","goVersion":"go1.27.5","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"tests":true}'
-expect-scope 'tool={"language":"python","interpreter":"3.14.0","platform":"linux","tests":true}'
```

The value is the `scope` object of the [import report](#import-report).
It uses the same type, schema part and strict JSON rules.
A separate flag keeps the `-expect` syntax and lets different units use different configurations.

All settings of the language are mandatory in the value.
An optional setting can hide a difference that nobody checked.

The Go release sets build tags such as `go1.27`, so two releases can select different files for one target.
The report schema permits a scope without `goVersion`, because older version 1 reports do not have it.
The expected scope must have it, so such a report gives `scope-mismatch`.

| Condition | Rule | Affected unit |
| --- | --- | --- |
| No `-expect-scope` in the run | None | The scope stays unverified |
| `-expect-scope` for some units only | `missing-scope` | Each unit without a value |
| Invalid value, or a language that differs from the model | `invalid-scope` | The named unit |
| Second value for one unit | `duplicate-input` | The named unit |
| Undeclared unit | `unknown-unit` | None |
| Value without a valid unit ID | `input-error` | None |
| Value above the size limit | `resource-limit` | The named unit |
| Different setting in the report | `scope-mismatch` | The named unit |
| Setting that the report omits, except `goVersion` | `invalid-report` | The named unit |

The check of the scope is optional for a run, because callers of version 1 use the command without it.
One value makes the check mandatory for all units, so CI cannot omit a unit by accident.
This also applies when the checker rejects that value.

A unit with a rejected value gets only the gap of that value, not `missing-scope`.
A unit without a report gets `missing-report` and no `scope-mismatch`, because it has no actual scope.

The comparison is exact for each setting except the order of `tags`.
Tags are a set, because the [go command](https://pkg.go.dev/cmd/go#hdr-Build_constraints) gives their order no meaning.
The schema rejects repeated tags in the report and in the expected scope.

A scope mismatch blocks dependent decisions, as a revision mismatch does.
Imports from a different build cannot support an `allow` or `deny` decision for the requested build.

### Comparison sequence

1. Validate the model before you index any reports.
2. Make sure that each unit has exactly one report path and one expected revision.
3. Reject unknown units, duplicate keys, repeated files and duplicate bindings.
4. Compare the report ID and revision with the CI unit and expected revision.
5. If the run has an expected scope, compare the report scope of each unit with its expected scope.
6. Compare the provider report with its own expected revision.
7. Compare the full selection and revision with the binding and the provider evidence.
8. For each verified cross-unit import, find the exact public name.
9. Make sure that a grant exists for that consumer, provider and interface.

Gap rules for units and imports are `invalid-model`, `invalid-report`, `unsupported-version`, `missing-report`, `missing-expectation`, `duplicate-input`, `unknown-unit`, `revision-mismatch`, `missing-scope`, `invalid-scope`, `scope-mismatch`, `incomplete-coverage`, `insufficient-detail`, `unresolved-provider`, `invalid-binding`, `missing-binding`, `input-error` and `resource-limit`.
A report with a different unit ID gives `invalid-report`.

A collapsed target that needs a submodule gives `insufficient-detail`.
The repair directs the user to a report with exact targets for the provider.

A missing provider revision gives `unresolved-provider`.
Its repair is `Give the exact provider selection and revision in the report. For a Go report, use starchart inspect -bind.`
A conflicting or unused binding also gives a gap.

If the consumer or provider is blocked, the checker cannot know that a binding is unused.
Thus it gives no gap for that binding.
Invalid policy stops comparison.

Invalid unit evidence blocks decisions that depend on that unit.
An invalid binding blocks only its ordered consumer and provider pair.
An unknown provider in a binding cannot block other pairs.

Other independent checks continue.
A private target gives `private-import`.

A public target without permission gives `missing-permission`.
For private imports, the repair directs the consumer to a public interface.
For missing grants, it identifies the necessary permission.

## Result contract

Text has four sections in order.
They are `Observed imports`, `Declared services`, `Findings` and `Coverage gaps`.

Version 2 adds `Declared requirements` after `Declared services`.
If any parsed report in `reports` has version 2, `Observed operations` comes after `Observed imports`.
Empty sections show `none`.

If a valid report has an expected scope, the section `Build scopes` comes first.

Scope, import and service entries use one line each.
Diagnostics use two lines each.
A scope mismatch has two more lines for the expected and actual scopes.

Scope lines give the unit, the expected scope and the actual scope of each valid report.
The text shows each scope as compact JSON.

Import lines give both units and revisions, site, target and decision.
Service lines give the consumer, provider, interface and contract.

Requirement lines give both units and revisions, interface, contract, contract revision, operation and decision.

Operation lines give the same fields and the site after the operation.

Diagnostics give a rule, location, message and repair.
Import gaps include the consumer, provider when known, and physical site.

The location format is `CONSUMER -> PROVIDER PATH:LINE:COLUMN`.
An unknown provider omits ` -> PROVIDER`.

A requirement denial uses the location `CONSUMER -> PROVIDER CONTRACT@REVISION OPERATION`.
The denial of an observed operation uses the location `CONSUMER -> PROVIDER PATH:LINE:COLUMN CONTRACT@REVISION OPERATION`.
A contract gap uses the location `PROVIDER CONTRACT`.
For example:

```text
missing-report shop: The comparison lacks valid evidence.
fix: Supply -report shop=FILE.
```

A report for a different target gives this gap:

```text
scope-mismatch shop: The comparison lacks valid evidence.
expected: {"language":"go","goVersion":"go1.27.5","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"tests":true}
actual: {"language":"go","goVersion":"go1.27.5","goos":"windows","goarch":"amd64","tags":[],"cgo":false,"tests":true}
fix: Create the report again with the expected build scope.
```

JSON has the following closed shape.
Brackets indicate arrays in this type definition.
A question mark indicates an optional field.

```text
Result = {version:"1", reports:[ReportInfo], imports:[Observation],
          services:[Declaration], findings:[Denial], gaps:[Gap]}
ReportInfo = {unit, revision, producer, scope, expectedScope?, coverage}
Observation = {consumer, provider, consumerRevision, providerRevision,
               source, target, site, resolution, interface?, decision}
Declaration = {consumer, provider, interface, service}
Denial = {observation:Observation, rule, message, fix}
Gap = {rule, unit?, provider?, site?, expectedScope?, actualScope?, message, fix}
```

Result version 2 has these additions.
A denial has either an observation or a requirement.

```text
Result = {version:"2", ..., requirements:[Requirement]}
Requirement = {consumer, provider, consumerRevision, providerRevision,
               interface, contract, contractRevision, operation, decision}
Denial = {observation:Observation | requirement:Requirement, rule, message, fix}
Gap = {..., contract?}
```

If any parsed report in `reports` has version 2, the result also has these fields.

```text
Result = {..., operations:[Operation]}
Operation = {all fields of Requirement, site}
Denial = {operation:Operation, rule, message, fix}
```

These fields do not change the result version, because version 1 reports never give them.

`requirements` contains declarations only, and `imports` and `operations` contain observations only.
A decision `allow` for a requirement does not show source use or traffic.

If the checker cannot read the model, the result has version `"1"`.

Fields with input names keep their input types.
Both revision fields use the revision type.
Other scalar fields are strings.

`reports` gives the valid report headers.

`expectedScope` occurs in a report header only when CI gives an expected scope.
Only a `scope-mismatch` gap has `expectedScope` and `actualScope`.
These fields do not change the result version, because a run without `-expect-scope` never has these fields.

`imports` contains verified cross-unit observations with decision `allow` or `deny`.
Only private imports omit the interface.

Each denial contains its full observation or requirement.
Service declarations come only from valid policy.
Gaps identify the affected units and site when available.

Empty arrays stay present.
Sort each array by the byte order of its compact deterministic JSON entries, except for a final overflow gap.
Remove only identical result entries after input checks.

| Exit | Condition | Streams |
| --- | --- | --- |
| 0 | Complete evidence without denials | Result on stdout |
| 1 | Denial, gap, invalid data or operational failure | Result on stdout when possible |
| 2 | Help, missing model flag, bad flag syntax, format error or positional argument | Help or usage on stderr |

A repeated singleton flag gives a usage error.
A missing report or expectation gives status 1 even without any repeatable flags.
Data errors include malformed bindings.

JSON mode emits one result for data errors.
Operational errors use the `starchart:` prefix on stderr.
Examine the context between reads, during comparison and before and after output.

Cancellation and short or failed writes force status 1.
A broken stream can contain a partial result.
CI accepts only a complete result with status 0.

## Protection and verification

CI controls the working directory and keeps its files stable during comparison.
The checker treats all file contents as untrusted data.
It accepts only regular input files below the working directory.

Each path uses forward slashes and matches `[A-Za-z0-9_.-]+` per segment.
Empty segments, `.` and `..` are invalid.
Examine each component with `Root.Lstat` to reject symbolic links.

Use [os.OpenRoot](https://pkg.go.dev/os#OpenRoot) for confined access.
Report sites follow the same syntax without file access.

| Boundary and asset | Threat | Control | Verification |
| --- | --- | --- | --- |
| CI to checker, policy integrity | Duplicate or hidden fields | Strict decoding before indexing | Repeat escaped keys and add unknown fields |
| Producer to checker, evidence integrity | Wrong owner or stale selection | Independent expectations and bindings | Change a replacement, nested root or commit |
| Producer to checker, evidence integrity | Report for a different build of the expected revision | Expected scope from CI for each unit | Change each setting and compare two builds of one revision |
| CI to checker, evidence integrity | Unit without an expected scope in a checked run | `missing-scope` gap | Omit the value of one unit |
| Build to Go producer, evidence integrity | Local replacement by a different module | Comparison with the declared module path | Replace a module with a directory that declares a different path |
| Caller to Go producer, evidence integrity | Revision for a different selection | Equal full selections before a revision applies | Bind a different version |
| Go producer to report, host data | Absolute replacement or checkout path | No directory fields in the report type, relative sites and strict path syntax | Use an absolute replacement path and search the report |
| Files to checker, host data | Path escape or implicit access | Confined explicit reads only | Try links, drive paths, traversal and network paths |
| Files to checker, availability | Excessive work or output | Input and result limits | Test each limit and one more |
| Contract to checker, host data and network | External reference to a file or a server | Loader without external references | Refer to a local file and to a test server that records requests |
| Contract to checker, policy integrity | Two meanings for one operation | Rejection of duplicate keys, duplicate IDs and extra documents | Repeat a key, an `operationId` and a YAML document |
| Contract to checker, availability | Alias expansion, deep, recursive or nested references | Byte limit, library limits and one time limit for all contracts | Use an alias bomb, a recursive schema and nested references |
| Contract to log, confidentiality | Terminal commands in contract text | Output of model values and the digest only | Put control codes in the contract title |
| Producer to checker, evidence integrity | A report omits a declared service or hides an unresolved use | `unmapped-service` and `unresolved-operation` gaps | Remove a service from a version 2 report, and remove an `operation` |
| Producer to checker, policy integrity | A report names a service outside the policy | `unknown-service` gap without the name | Name an unknown service and a service of the same unit |
| Checker to log, confidentiality | Terminal commands or host paths | Fixed diagnostics and safe fields | Inject control codes and absolute paths |
| Checker to CI, result integrity | False success | Checked writes and context | Cancel and simulate a short write |

Use [encoding/json/v2](https://pkg.go.dev/encoding/json/v2) with strict defaults and `RejectUnknownMembers` for typed input.
The default decoder rejects duplicate names and invalid UTF-8.
Use `jsontext` tokens to measure depth before conversion.

For YAML, inspect one `yaml.Node` tree before conversion.
Use unique string keys and ordinary string scalars for the model.
Reject aliases, anchors, merge keys, explicit tags and extra documents.

These checks preserve information that a map conversion can lose.
Validate the resulting values against the embedded schemas before typed decoding.

The size limits are 1 MiB per model, 8 MiB per report and 8 MiB per contract.

The time limit is 10 seconds for all contracts together.
The other limits are 4 KiB per binding, 4 KiB per expected scope and 32 MiB for all inputs together.
Read one extra byte to detect excess data.

Charge all bytes read, including the extra byte, before you return a size or read error.
Stop further reads when the aggregate budget is exhausted.

Allow 16 container levels, 256 units, 100000 imports and operations in total and 512 bytes per string.
Allow a maximum of 1000 distinct entries.
Remove duplicates during comparison and sort once at the end.

If a 1001st distinct entry occurs, retain 999 entries and add a final overflow gap.

Resource limits force status 1.
Binding and expected scope limits give `resource-limit`, as do model and report byte limits.

Use fixed messages without raw errors, unknown keys, environment values or file arguments.
Reject control characters and unsafe names before output.

A dishonest producer can omit imports.
A dishonest producer can also give a false scope.
CI must protect producers, policy, expected scopes, bindings, contracts and checkout contents.

Without `-expect-scope`, the checker does not compare the build configuration.
CI must then compare the scopes itself.

The checker cannot authenticate revisions or detect dynamic imports or service traffic.
An observed operation is a use in the source, not a request.

It does not compare the parameters or schemas of API versions.
CI must isolate special files and prevent changes during file access.

## Acceptance test cases

Two offline Go repositories pass their independent module checks.
The same fixtures give a system denial for a private import.
A public import needs the exact grant even with a service declaration.

A system grant leaves a local denial intact.
Tests cover complete empty reports, missing evidence, Python detail and replacement identity.

The Go producer makes reports for two offline modules.
The system check allows the public package and denies the private package.
Tests cover a nested module, both replacement forms and a version without a binding.

Two builds of one consumer revision have different imports, and only one imports a private package.
With an expected scope, the report of the other build gives a `scope-mismatch` gap.
Tests change each Go and Python setting, change the tag order and omit the value of one unit.

They also omit the Go release from a report.

A mixed Go and Python system passes with a different scope for each unit.

A Go provider and a Python consumer in separate source trees use one OpenAPI contract.
The check allows a public operation with a permission.

It denies a removed operation, a private operation and a missing permission.

The Python client in the same test uses one declared operation and one undeclared operation.
The check allows the first and denies the second, and gives the site and the revisions of each.

Tests cover an alias, an unrelated method with the same name, an unused import, a declared service without a use and a dynamic target.
Version 1 fixtures give the same bytes as before.

Command tests compare both streams and all exit codes.
Parser fuzz tests verify strict decoding and bounded failure.
