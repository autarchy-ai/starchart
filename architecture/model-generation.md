# Model generation from explicit decisions

This design specifies the query `-generate` in [decision 0025](../docs/decisions/0025-model-generation.md).
[Inspection](inspection.md) defines the build, the candidates and the common errors.
The [model](model.yaml) gives the component boundaries.

## Command interface

```text
starchart inspect -generate FILE [-model path]
```

| Stream | Content with status 0 |
| --- | --- |
| Standard output | One complete model in YAML |
| Standard error | The withheld permissions and the unresolved choices |

`FILE` and `path` obey the path rules of [model input](inspection.md#model-input).
Each file has a limit of 1 MiB.

Without `-model`, the command makes a new version 2 model and reads no default model.
With `-model`, it adds the decisions to that model and keeps the version of the model.

`-generate` rejects `-tests`, `-json` and each other query with status 2.

## Decisions format

```yaml
version: 1
system: {id: shop, name: Shop, description: Sells items.}
people: []
external_systems: []
relationships: []
containers:
  - {id: program, name: Shop, technology: Go, description: The shop program.}
layers:
  - {id: root, directory: ., description: The public package.}
  - {id: store, directory: internal/store, description: Keeps the items.}
components:
  - id: library
    containers: [program]
    description: The public package.
    candidate: .
  - id: store
    containers: [program]
    description: Keeps the items.
    group: example.com/shop/internal/store
permissions:
  - {field: layers.uses, id: root, value: store}
  - {field: components.depends_on, id: library, value: store}
```

| Field | Rule |
| --- | --- |
| `version` | The integer `1` |
| `system` | Mandatory without `-model` and prohibited with `-model` |
| `people`, `external_systems`, `relationships`, `containers` | New entries in the [model format](../docs/model.md#contents) |
| `layers` | New layers with `id`, `directory` and `description` |
| `components` | New components with `id`, `containers`, `description` and one package selection |
| `permissions` | The approved permissions |

A component has exactly one of these selections:

| Selection | Packages |
| --- | --- |
| `candidate` | The packages of the directory candidate with this `directory` |
| `group` | The packages of the import group with this ID |

The candidates include directories with only test files.
They do not include a package that only a different target builds. The list shows this package as `unresolved`.

The [decisions schema](../schema/decisions.schema.json) states this structure.
It refers to the version 2 model schema for the shared values, so the two formats cannot differ.

A layer or a component cannot contain a permission, because unknown fields give an error.

### Permission entries

`field`, `id` and `value` have the meaning of a permission entry in a [component trial](component-trial.md).

| `field` | `id` | `value` | `reason` |
| --- | --- | --- | --- |
| `layers.uses` | Layer | Layer | Prohibited |
| `layers.external` | Layer | Import path | Mandatory |
| `components.depends_on` | Component | Component | Prohibited |
| `components.modules` | Component | Module path | Prohibited |
| `test_modules` | Omitted | Module path | Prohibited |

## Components and interfaces

| Component | Responsibility |
| --- | --- |
| `command` | Reads the files. Writes the model, the list and the diagnostics. |
| `code` | Resolves the selections, compares the model with the code and gives the proposals |
| `model` | Decodes the decisions, adds entries to a YAML document and validates the result |

`model.ParseDecisions(data, location)` checks one document against the schema and decodes it.
`model.Extend(document, decisions)` adds the elements, layers and components to a model document.
`model.Permit(document, permissions)` adds the approved permissions.

Each function decodes its result and compares it with the node tree. A difference is an error.

The two functions change a YAML node tree, because a node tree keeps the comments and the order of the fields.
A comment on the line of an empty list moves above its field when the list gets its first entry.

Without `-model`, `model.NewDocument(module, system)` gives the first document.
It is a version 2 document with the system, empty lists and the module path of the inventory.

`code.InspectGenerate(ctx, dir, input)` gives the model with its list, or the findings that prevent the model.

| Existing part | Use |
| --- | --- |
| `readInspectInputs` | Reads each input one time, with the path and size checks |
| `InspectSuggest` | Gives the candidates and the groups |
| `model.Parse`, `model.Validate` | Check the existing model and each generated model |
| `Load`, `Check` | Give the code and the findings of the ordinary check |
| `PolicyEntry` | Identifies one permission |
| `writeFindings`, `inspectionLine` | Write findings and report lines with escaping |

`checker.checkInternal` and `checker.checkExternal` record each missing permission that can allow the import with its finding.
Thus one implementation supplies the ordinary findings and the proposals.

The dependencies between components and layers stay the same.
Only descriptions change in the model, so the change needs no design record.

## Sequence

```mermaid
flowchart TD
    read[Read the decisions and the optional model] --> load[Load the code for the ordinary check]
    load --> suggest[Get the candidates and the groups]
    suggest --> resolve[Resolve each selection]
    resolve --> extend[Add the entries without permissions]
    extend --> valid{Valid model?}
    valid -->|No| refuse[Findings, status 1 and no model]
    valid -->|Yes| propose[Compare the code and get the proposals]
    propose --> match{Is each approval a proposal?}
    match -->|No| refuse
    match -->|Yes| grant[Add the approved permissions]
    grant --> again{Valid model?}
    again -->|No| refuse
    again -->|Yes| write[Compare again, then write the list and the model]
```

Each denied import gives all the entries that can permit it.
Thus one comparison finds all the proposals, and the order of the approvals has no effect.

The command makes the complete result in memory before it writes a byte.
It writes the list first. If this write fails, it writes no model.

## Proposals

| Missing permission | Evidence |
| --- | --- |
| `layers.uses` | Imports of a different layer, also in test files |
| `components.depends_on` | Imports of a different component in production files |
| `layers.external` | Imports of an external package that the layer does not permit |
| `components.modules` | Imports of an external module that the component does not list |
| `test_modules` | Imports of an external package in test files |

An import without its `layers.external` entry also gives the proposal for `components.modules`.
The maintainer can thus approve the two entries in one step.

For a test import, `test_modules` replaces these two entries.
The two entries apply to one layer and component, but also to its production files.
`test_modules` applies only to test files, but in each layer.

The list shows each entry, and the maintainer selects the alternative.
`test_modules` gives no proposal for an import that it already permits.

The findings of the ordinary check do not change.

`components.depends_on` between two layers also needs `layers.uses`.
The model validator rejects an approval of the first permission without the second.

The list has this text format. Each value has JSON escaping.

```text
query "generate" version="1"
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=true
gaps <gaps>
proposal <field> <id> <value>
  import <path> at <file>:<line>
  test import <path> at <file>:<line>
unresolved <location> <rule> <message> <fix>
```

Proposals sort by field, ID and value. Their imports sort by file, line and path.

An `unresolved` line is each other finding of the code check.
Examples are a package without an owner, a file that the check cannot read and a broken rule.
The location of a finding about the model is `generated model`.

The scope applies to the candidates and the groups.
The proposals also include files for other targets, as the ordinary check does.

The list does not include path and method rules, exported APIs or design records.
The ordinary check examines them after the maintainer saves the model.

## Failure behavior

Each condition gives status 1, no output on standard output and a diagnostic on standard error.

| Condition | Diagnostic |
| --- | --- |
| Decisions that are not one YAML document | A fixed diagnostic without the input text |
| Decisions that the schema rejects | A `model` finding with the location of the decisions file and the JSON pointer |
| Unknown candidate or group | A `model` finding that names the component |
| `system` with `-model`, or no `system` without it | A `model` finding |
| A relationship with the same `from` and `to` as another relationship | A `model` finding that names the two ends |
| Approval without a proposal, a repeated approval, or an incorrect `reason` | A `model` finding that names the permission |
| Existing model with a YAML alias | A fixed diagnostic |
| Missing details, duplicate IDs, overlapping layers or packages, or a cycle | The findings of `Parse` or `Validate` for `generated model` |
| File, existing model, module, build and write errors | The fixed diagnostics of [inspection](inspection.md#model-input) |

A shell redirection can leave an empty file after an error. The model reader rejects an empty file.

The shell also empties the target file before the command starts.
The procedure thus writes to a new file and never to the model that `-model` names.

A second run needs no recovery, because the command keeps no state.
The same inputs, build and version give the same bytes.

## Data flow and protection

```mermaid
flowchart LR
    Maintainer[Maintainer]
    subgraph Workspace[Workspace boundary]
        Decisions[(Decisions file)]
        Existing[(Existing model)]
        Source[(Module source)]
    end
    subgraph Process[Starchart process]
        CLI[Command]
        Generate[Generation in internal/code]
        Document[YAML document in internal/model]
        Validate[Schema and semantic checks]
        Check[Ordinary code check]
    end
    subgraph Build[Go toolchain boundary]
        Go[Go driver and build tools]
    end
    Maintainer -->|Selections, details and approvals| Decisions
    Maintainer -->|Arguments| CLI
    Decisions -->|Decision bytes| CLI
    Existing -->|Model bytes| CLI
    CLI -->|Decoded decisions and valid model| Generate
    Source -->|Source files| Go
    Go -->|Packages, imports and sites| Generate
    Generate -->|New entries and approved permissions| Document
    Document -->|Model bytes| Validate
    Validate -->|Valid model or findings| Generate
    Generate -->|Model and imports| Check
    Check -->|Proposals and findings| Generate
    Generate -->|Model, list or findings| CLI
    CLI -->|Model on stdout| Maintainer
    CLI -->|List or diagnostic on stderr| Maintainer
```

The protected assets are the intent in the existing model, the source files and the correct relation between approval and permission.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| An observed import becomes policy | Only a `permissions` entry adds a permission | A model without approvals contains none, and the ordinary check reports each import |
| An approval permits more than the maintainer read | Each approval must equal one proposal | An approval of an unknown value or an existing permission gives status 1 |
| The decisions replace existing intent | The document accepts additions only. Duplicate IDs and relationships fail. | A conflict gives status 1 and an empty standard output |
| A shared YAML list gets a permission in two places | An alias in the existing model stops the command | A model with an alias gives status 1 |
| Text in a decision adds YAML structure | The YAML encoder writes each value as a node, and the result is compared with the nodes | A description with line breaks, `#` and `: ` returns unchanged |
| Hostile YAML has unknown fields, two documents or too many aliases | Known fields, one document, a size limit and the alias limit of the decoder | Each input fails, and a fuzz test finds no panic |
| A path selects a foreign file | Root file system, regular file check and no symbolic links | A traversal, a link and a flag as the value fail |
| The command changes the source or the model | The rule `no-file-changes` | The files are equal before and after each run |
| An incomplete build looks complete | Load errors stop the command, and unread files are in the list | A type error gives no model, and an excluded file gives an `unresolved` line |
| Names corrupt the list | JSON escaping | A value with a line break stays on one line |

The list and the findings disclose package names, file names, and IDs and values of the decisions.
The caller controls access to them.

These risks remain:

- The Go command can run build tools. [Inspection](inspection.md#data-flow-and-protection) gives the limits.
- A change to the source between the two loads can give mixed evidence. A stable checkout is necessary.
- A maintainer can approve a proposal without a review.
