# 0012: Derive ownership candidates from Go packages

Date: 2026-12-19. Proposal for [issue #117](https://github.com/OpenRAE/go-archcheck/issues/117).

Record [0023](0023-root-package-ownership.md) replaces the rule for the root package.
Record [0025](0025-model-generation.md) replaces the manual copy of the candidates.

## User journeys

- A maintainer starts with a Go module and no model. They need a first list of layers and owners and a reason for each suggestion.
- A coding agent compares a partial model with the package list. It must keep existing owners and flag packages that fit no layer.
- A supervising agent reviews a proposed boundary. It follows each import to source and asks the maintainer which dependencies the model must allow.
- CI repeats discovery for a fixed build and compares the results. A load error or an incomplete inventory must never look like an empty module.

## Decision

Add a discovery view to the [inspection command](https://github.com/OpenRAE/go-archcheck/issues/116).
Use its package inventory, build scope, source sites and status codes.
Discovery needs no declarations, call graph or index.

[Issue #203](https://github.com/autarchy-ai/starchart/issues/203) adds groups from the observed imports.
A directory gives only the location of a package, so the report compares the groups with the directories.

```mermaid
flowchart LR
    inventory[Active build] --> code[internal/code]
    model[Optional validated model] --> code
    code --> cli[cmd/starchart]
    cli --> review[Directory candidates, import groups and their differences]
    review --> person[Maintainer]
    person --> yaml[(Reviewed model)]
```

### From directories to candidates

Use [Go module layout](https://go.dev/doc/modules/layout) as a starting point.
For each non-root package, suggest its first directory as a layer.
Under `cmd` and `internal`, use the first two segments when available.

If the parent contains a package, use the parent for the group to prevent overlapping layers.
For example, `internal/code` and `internal/model` give two candidates unless `internal` itself has a package.
List root packages and directories outside the [schema](../../schema/model.schema.json) as unresolved with the reason.

Suggest one component per group with exact package paths.
A directory is evidence of location only. The maintainer can split a group or change its name before adoption.

With an explicit model, check the module and validate the model first.
Use [LayerOf](../../internal/model/validate.go) and [MatchPattern](../../internal/model/match.go) to show existing assignments.

List gaps separately without changing a declared boundary. Reject an invalid model.

### From imports to groups

Put a package in the group of its importers if all its importers are in one group.
Start a new group for all other packages.

A `main` package or the root package takes no other package into its group.
These packages assemble the program and import most of its parts.

The groups can span directories, and one directory can contain more than one group.
They have no cycles, so each connection between groups shows one layer direction.

Report these results with the source sites of the imports:

- The packages, reasons and internal and external connections of each group.
- The differences from the directories and from the declared components.
- For a shared package, each group that it can join, and the cycle that this causes.
- For a cycle between directories or components, the boundaries to join and the groups that divide them.
- The conditions that prevent a direct declaration in the model, for example packages without a common layer.

Use production imports only. Test imports stay in the inventory with their variants.

Keep each declared owner. A difference is a question for the maintainer.

The [ownership report](../../architecture/inspection.md#ownership-report-version-2) gives the exact rules.

### Review and adoption

Show the module and candidate `layers[].directory` and `components[].packages` values in text and JSON.
List observed imports separately with source sites, target modules and test scope.
Report an unresolved candidate as a review item even when discovery succeeds.

For example, an import from `internal/code` to `internal/model` raises two questions.
Does the source layer need `uses`? Does the component need `depends_on`?

An external import also needs review of the layer reason and component module grant.

The maintainer starts with the [tutorial](../tutorial.md#create-the-module) and supplies IDs, descriptions, C4 context and containers.
They select the groups and decide each permission and test exception.

`starchart inspect -generate` makes the model from these decisions.
They run the [model and code checks](../check-module.md#run-the-check) and follow the existing record process.

`-suggest` writes only its report to standard output. It never writes a model, grants access or reserves a number.
The ordinary checker can find more files on other targets.

## Alternatives and consequences

[go list](https://pkg.go.dev/cmd/go#hdr-List_packages_or_modules) can list imports.
The existing loader already uses the Go command and retains file locations.
A SCIP index adds a producer without evidence of intended ownership.

A clustering algorithm with a score can need a threshold or a random start.
Its groups can then change without a clear reason.
The importer rule gives one reason for each package.

Groups of all connected packages are too large, because a `main` package connects most of a module.

A YAML generator without decisions must guess mandatory container and system data.
Explicit decisions and a review list keep one [source of intent](0001-one-model-for-structure-and-checks.md).

## Verification

Use a module with a root package, sibling directories, a nested module, a test import and an existing owner.
Check deterministic candidates, unresolved reasons and unchanged input files.

For the import groups, keep the directories and change the imports.
Check a group that spans directories and a directory with two independent groups.
Also check a shared package, a cycle between directories, an isolated package and a test import.

Adopt one group in a fixture and confirm that the ordinary checker still reports an import without permission.
