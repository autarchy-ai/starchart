# System comparison reference

`starchart system` compares local version 1 or 2 import reports with a separate system model.
It also compares declared and observed service operations with local OpenAPI contracts.
The [component and detailed design](../architecture/system-boundaries.md) specifies the evidence rules and data flow.

For operating instructions, see [Check system interface permissions](check-system.md).

## Command

```text
starchart system -model FILE [-format text|json]
  [-report UNIT=FILE]... [-expect UNIT=REV]... [-expect-scope UNIT=JSON]... [-bind JSON]...
  [-contract REFERENCE=FILE]...
```

| Flag | Value |
| --- | --- |
| `-model` | Required system model file. |
| `-format` | `text` by default, or `json`. |
| `-report` | One `UNIT=FILE` per unit. |
| `-expect` | One independent `UNIT=REV` per unit. |
| `-expect-scope` | One independent `UNIT=JSON` per unit. See [Expected build scope](#expected-build-scope). |
| `-bind` | One JSON selection per ordered consumer and provider pair. |
| `-contract` | One OpenAPI file per service interface with `operations`. `REFERENCE` is its `service` value. |
| `-h`, `-help` | Help on stderr with status 2. |

Repeated singleton flags and positional arguments are usage errors.
Missing reports and expectations are data errors.

Duplicate units, files, expectations and bindings cause gaps.
Conflicting or unused bindings also cause gaps.
A binding gives no unused gap if other evidence of its consumer or provider is invalid.

All explicit files must be regular files below the working directory.
Paths use forward slashes and segments that match `[A-Za-z0-9_.-]+`.

Empty segments, `.` and `..`, symbolic links, absolute paths and drive paths are invalid.
The checker never opens a report site, replacement ID or service reference.

## Model

The [system schema](../schema/system.schema.json) is the authority for document structure.
The model is one YAML document with string version `"1"` or `"2"`.
[Service operations](#service-operations) gives the additions of version 2.

All five top-level fields are required.
Objects are closed: undeclared fields are invalid.

| Field | Contents |
| --- | --- |
| `units` | From 1 to 256 entries with `id`, `repo`, `language` and native `root`. |
| `interfaces` | Owner-local `owner` and `id`, with either nonempty exact `imports` or one opaque `service` reference. |
| `permissions` | Unique `consumer`, `provider`, `interface` triples for imports in the same language. |
| `services` | Unique triples for declared service use, including use across languages. |

IDs match `[a-z][a-z0-9_-]{0,62}`.
Repository and contract references contain slash-separated IDs.

Unit IDs, native owners, public names and service references must be unambiguous.
Consumer and provider must differ.

Cycles between units are permitted.

The deepest Go module root owns an import.
A parent module cannot expose a nested module's packages.

Go public imports exclude wildcards and the `internal` path segment.
Python names use ASCII identifiers separated by dots and exclude hard keywords.

Python roots cannot overlap at a dot boundary.
Public imports need both exact exposure and a consumer permission.

Aliases, anchors, merge keys, explicit tags, duplicate keys and extra YAML documents are invalid.
JSON input rejects duplicate names, including escaped equivalents, invalid UTF-8 and trailing values.

Control characters and unsafe names are invalid.

## Service operations

Model version 2 has all the version 1 fields and optional `operations` lists.
The [version 2 schema](../schema/system-v2.schema.json) is the authority for its structure.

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

| Location | Meaning |
| --- | --- |
| `interfaces[].operations` | The public operations of the provider. The interface must have `service`. |
| `services[].operations` | The operations that the consumer requires. The interface must have `operations`. |
| `permissions[]` | Permission for one consumer to use all public operations of the interface. The languages can differ. |

Each list has at least one entry and no duplicates.
An operation is an `operationId` that matches `[A-Za-z0-9_][A-Za-z0-9_./:-]{0,127}`.
Put quotation marks around an ID that contains only digits.

The comparison makes one decision for each required operation.
The first applicable rule gives the denial.

| Order | Rule | Condition |
| --- | --- | --- |
| 1 | `missing-operation` | The contract does not have the operation. |
| 2 | `private-operation` | The contract has the operation, but the interface does not list it. |
| 3 | `missing-permission` | The consumer has no permission for the interface. |

For each resolved operation in a version 2 report, the comparison applies the three rules above, then this rule:

| Order | Rule | Condition |
| --- | --- | --- |
| 4 | `undeclared-operation` | The service link of the consumer does not list the operation, or the consumer has no service link. |

These gaps apply to observed operations and prevent success:

| Gap rule | Condition |
| --- | --- |
| `unresolved-operation` | A version 2 report has a use without an `operation`. The gap gives its site. |
| `unmapped-service` | A version 2 report omits a service whose operations the consumer declares. |
| `unknown-service` | A version 2 report names a service with no provider interface with `operations` in a different unit. |

A declared operation without a source use gives no finding.

### Contract input

A contract is one OpenAPI 3.0 or 3.1 document in YAML or JSON.
Each `$ref` must have its target in the same document.
A local `$ref` starts at the root of the document, also in a schema with `$id`.

The command never opens a different file or an address.
It refuses each `$ref` to a different document.
It keeps other links, for example `externalValue`, as data.

The contract revision is `sha256:` and the SHA-256 digest of the file.
The digest does not prove that the file belongs to the provider revision.

These parts of a contract are not provider operations:

- An operation without an `operationId`
- An operation in `webhooks` or `callbacks`, also if its ID occurs two times

These gaps apply to contracts.
They prevent success and block the decisions for that contract only.

| Gap rule | Condition |
| --- | --- |
| `missing-contract` | An interface with `operations` has no `-contract` input. |
| `unknown-contract` | The reference has no interface with `operations`. |
| `unsupported-version` | The document is not OpenAPI 3.0 or 3.1. |
| `external-reference` | A `$ref` names a different document. |
| `ambiguous-operation` | Two operations have one `operationId`, or two paths differ only in the names of their parameters. |
| `invalid-contract` | The document is invalid, a local reference has no target, or `components.pathItems` occurs. |

`duplicate-input`, `input-error` and `resource-limit` also apply.

### Compatibility with service links

- A version 1 model gives the same result as before. It accepts no `-contract` input.
- To use version 2, change only the `version` value. Existing service links stay valid.
- A link without `operations` states intent only and gives no decision, also when its interface has `operations`.
- A version 2 model gives a version 2 result. Older commands reject a version 2 model.

## Report and binding

The [report schema](../schema/import-report.schema.json) specifies version 1, and the [version 2 schema](../schema/import-report-v2.schema.json) specifies version 2.
Each report has string `version` (`"1"` or `"2"`), `producer`, `unit`, `revision`, `scope`, `coverage` and `imports`.

Version 2 also requires `services` (distinct contract references that the producer examined) and `operations` (each with `service`, `site`, and optional `operation`).
Each `operations[].service` must occur in `services`.
An entry without `operation` is an unresolved use.

A producer has a name ID and a separate version string.
Revisions contain 40 or 64 lowercase hexadecimal digits and cannot be null object IDs.

Go scope records `language`, optional `goVersion`, `goos`, `goarch`, distinct `tags`, `cgo` and `tests`.
Python scope records `language`, `interpreter`, `platform` and `tests`.

`goVersion` is the release of the Go installation, for example `go1.27.5`.
`starchart inspect` omits it if it [cannot prove the release](model.md#inspection). Older reports also omit it.

Each comparison uses one configuration per unit.
Run separate comparisons for other configurations.
Without `-expect-scope`, the command does not check the configuration, so CI must check it.

The host configuration has no effect.

Complete coverage has an empty `gaps` list.
Incomplete coverage has one or more gap IDs and prevents success.

Every unit needs a report, including units with only service interfaces.
A complete empty report is valid evidence of no imports in that scope.

Each import has native `source`, `target`, physical `site` and `resolution`.
Sites have a relative `path`, and integer `line` and byte `column` from 1 through 2147483647.

| Resolution kind | Fields |
| --- | --- |
| `go` | Original `module`, selected `version`, optional `replacement`, optional `revision`. |
| `standard` | No other fields. Valid Go standard-library target only. |
| `python` | Import `package`, `detail` (`exact` or `collapsed`), optional `revision`. |
| `unknown` | No other fields. Always a coverage gap. |

Go selections use a module version or `local`.
A replacement has either `local: ID` or `module` and `version`.

A local ID must equal the resolved provider unit ID.
CI maps that ID to the actual build input without host paths.
A different unit ID or an unknown ID gives an `unresolved-provider` gap.

The original module determines the import namespace.

A local replacement for an external module cannot establish provider evidence.
A collapsed Python target gives `insufficient-detail` when it names a different unit or a parent of a unit root.
Other collapsed targets need no submodule for an interface rule, so they give no gap.

A binding has `consumer`, `provider` and the exact `resolution` object, including its provider revision.
Only Go and exact Python resolutions qualify.

Same-unit imports use the report revision.
A supplied revision must agree.

Cross-unit imports need a matching CI binding and valid provider evidence at the independently expected revision.
Invalid unit evidence blocks dependent decisions.

An invalid binding blocks only its ordered consumer and provider pair.
An unknown provider in a binding cannot block other pairs.

Independent checks continue.
External imports remain subject to local checks.

## Expected build scope

`-expect-scope UNIT=JSON` gives the build that CI requests for one unit.
The value is the `scope` object of a report, for example:

```json
{"language":"go","goVersion":"go1.27.5","goos":"linux","goarch":"amd64","tags":["netgo"],"cgo":false,"tests":true}
```

```json
{"language":"python","interpreter":"3.14.0","platform":"linux","tests":true}
```

All fields of the language are required, also `goVersion`.
If one unit has a value, each unit must have one. Different units can have different values.

Each field must equal the field of the report.
Thus a report without `goVersion` gives `scope-mismatch`.
The order of `tags` has no meaning, and repeated tags are invalid.

| Rule | Cause |
| --- | --- |
| `missing-scope` | A different unit has a value, but this unit has none. |
| `invalid-scope` | The value has an omitted, unknown or invalid field, or the language of the unit is different. |
| `scope-mismatch` | A field of the report is different, or a Go report omits `goVersion`. |
| `invalid-report` | The report omits a different field. |

Each of these gaps blocks the decisions that depend on the unit.

## Go import reports

`starchart inspect -report UNIT -revision REV [-bind JSON]...` makes the report of one Go build.
The [inspection reference](model.md#import-reports) gives the flags and messages.

The report uses the module that Go selected for each import.
A nested module is thus a separate provider.

| Selected module | Resolution |
| --- | --- |
| Standard library | `standard` |
| Report module or workspace module | `go` with version `local` |
| Versioned module | `go` with the selected version |
| Versioned replacement | `go` with the original module, its version and the replacement module and version |
| Local replacement | `go` with the original module, its version and the provider ID of the binding |

A binding adds its revision only if its module, version and replacement equal the build selection.
Without an equal binding, a local replacement gives `unknown`. Other selections have no revision.

A local replacement also gives `unknown` in these cases:

- The `go.mod` file of the directory declares a different module path.
- The build uses the `vendor` directory, so Go gives no module directory.

The report has complete coverage in all these cases.
The comparison gives an `unresolved-provider` gap for each `unknown` import.
It gives the same gap for an import from a declared unit without a revision.

The source of an external test package is the package under test.
The report omits the pseudo-import `C`.

The producer version is `devel` for a build without a module version.
The command writes only a report that the comparison accepts.

## Python producer

`starchart_python.py` writes one Python import report to stdout.
The [producer design](../architecture/python-producer.md) specifies its evidence rules.
For instructions, see [Create a Python report](check-system.md#create-a-python-report).

```text
starchart_python.py --package PACKAGE --unit UNIT --revision REV
  [--source DIR]... [--provider PACKAGE=REV]... [--client-map FILE]
```

| Flag | Value |
| --- | --- |
| `--package` | Required root import package of the unit. |
| `--unit` | Required unit ID in the system model. |
| `--revision` | Required full commit ID of the checkout of the unit. |
| `--source` | Directory that contains an import package. The default is the current directory. |
| `--provider` | Root import package of a provider and the full commit ID of its checkout. |
| `--client-map` | Client map JSON file. Produces a version 2 report with `services` and `operations`. |
| `-h`, `--help` | Help on stdout with status 0. |

The client map is a regular JSON file with no symbolic links:

```json
{"version": "1", "clients": [{
  "class": "shop.stock_client.StockClient",
  "service": "contracts/stock/v1",
  "methods": {"get_item": "getItem", "list_items": "listItems"}
}]}
```

Each `class` must be a top-level class in the `--package` package, and its body must define each mapped method.
`--client-map` supports Python 3.11 through 3.14 and rejects newer versions.

Package roots must not overlap.
Each parent of a dotted root must be a namespace package.
A package cannot contain symbolic links.

| Status | Meaning |
| --- | --- |
| 0 | Report written, with complete or incomplete coverage. |
| 1 | Lookup, source, client map or write failure. No complete report. |
| 2 | Usage error. |

The detail is `exact` only when Grimp finds the full target in a package from `--package` or `--provider`.
The coverage gaps are `unscanned-file` and `unsupported-import`.
A `.py` file name that matches `[0-9][A-Za-z0-9_]*` uses its package as `source`, and `site.path` identifies the file.

## Results and limits

Text has four sections: `Observed imports`, `Declared services`, `Findings` and `Coverage gaps`.
If any parsed report has version 2, `Observed operations` comes after `Observed imports`.

A version 2 result also has `Declared requirements` after `Declared services`.
Empty sections show `none`.

If a valid report has an expected scope, the section `Build scopes` comes first.
Each of its lines has the format `UNIT expected JSON actual JSON`.
A `scope-mismatch` gap has the two scopes on separate `expected:` and `actual:` lines.

Import lines include both unit IDs and revisions, site, target and decision.
Diagnostics include a rule, location, message and repair.

Import gaps include the consumer, provider when known, and physical site.
The location format is `CONSUMER -> PROVIDER PATH:LINE:COLUMN`.
An unknown provider omits ` -> PROVIDER`.

A requirement line includes both unit IDs and revisions, the interface, the contract and its revision, the operation and the decision.
An operation line includes the same fields and the site after the operation.

The location of a requirement denial is `CONSUMER -> PROVIDER CONTRACT@REVISION OPERATION`.
The location of an operation denial is `CONSUMER -> PROVIDER PATH:LINE:COLUMN CONTRACT@REVISION OPERATION`.

The location of a contract gap is `PROVIDER CONTRACT`.
An `unresolved-operation` gap gives `CONSUMER -> PROVIDER PATH:LINE:COLUMN CONTRACT`, and an `unmapped-service` gap gives `CONSUMER -> PROVIDER CONTRACT`.

JSON has string `version: "1"` and five arrays, including empty arrays.
For a version 2 model, it has `version: "2"` and the additional array `requirements`.

If any parsed report has version 2, it also has the array `operations`.
Each array removes only identical entries and uses compact deterministic JSON byte order, except for a final overflow gap.

| Array | Entry fields |
| --- | --- |
| `reports` | `unit`, `revision`, `producer`, `scope`, optional `expectedScope`, `coverage`. |
| `imports` | `consumer`, `provider`, both `consumerRevision` and `providerRevision`, `source`, `target`, `site`, `resolution`, optional `interface`, `decision`. |
| `operations` | `consumer`, `provider`, both `consumerRevision` and `providerRevision`, `interface`, `contract`, `contractRevision`, `operation`, `site`, `decision`. Present when any parsed report has version 2. |
| `services` | `consumer`, `provider`, `interface`, `service`. |
| `requirements` | `consumer`, `provider`, both `consumerRevision` and `providerRevision`, `interface`, `contract`, `contractRevision`, `operation`, `decision`. Version 2 only. |
| `findings` | Full `observation`, full `requirement`, or full `operation`, plus `rule`, `message`, `fix`. |
| `gaps` | `rule`, optional `unit`, `provider`, `contract`, `site`, `expectedScope` and `actualScope`, plus `message` and `fix`. |

Only verified cross-unit imports appear in `imports`.
Their decision is `allow` or `deny`.

Only private imports omit `interface`.
Service declarations come from valid policy, separately from import evidence.

Requirements also come from policy.
The decision `allow` does not show that source code calls the operation or that a request occurred.

| Limit | Maximum |
| --- | --- |
| Model | 1 MiB |
| Report | 8 MiB |
| Binding | 4 KiB |
| Expected scope | 4 KiB |
| Contract | 8 MiB |
| Time for all contracts | 10 seconds |
| Aggregate input | 32 MiB |
| Container depth | 16 |
| Units | 256 |
| Imports and operations across all reports | 100000 |
| String | 512 bytes |
| Result entries | 1000, including the final overflow gap |

All bytes read count toward the aggregate limit, including a single extra byte to detect excess data.
This includes bytes read before a size or read error.
An exhausted aggregate budget prevents further reads.

Exactly 1000 distinct results are valid.
A 1001st distinct result gives 999 retained entries and a final overflow gap.

Binding and expected scope limits give `resource-limit`, as do the contract time limit and the model, report and contract byte limits.

| Status | Meaning |
| --- | --- |
| 0 | Complete evidence with no denials or gaps. |
| 1 | Denial, gap, invalid data or operational failure. |
| 2 | Help or usage error. |

Results use stdout, including JSON results for data errors.
Operational errors use the `starchart:` prefix on stderr.

Cancellation and short or failed writes force status 1.
A broken stream can contain a partial result.
