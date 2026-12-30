# 0013: Measure changes in component dependencies

Date: 2026-12-19. Proposal for [issue #118](https://github.com/OpenRAE/go-archcheck/issues/118).

[Issue #206](https://github.com/autarchy-ai/starchart/issues/206) adds the package groups and the outgoing ratio.
[Issue #207](https://github.com/autarchy-ai/starchart/issues/207) adds the cycles and the rule for new cycles.
[Issue #208](https://github.com/autarchy-ai/starchart/issues/208) adds the changed import sites.

## User journeys

- A reviewer sees one new component dependency in a pull request. They need the import sites and the return path if it closes a cycle.
- A reviewer compares two components with the same neighbor counts. They need the packages that form separate groups and the components that mainly use others.
- A reviewer compares two revisions with the same package pairs. They need the import sites that show where a dependency spreads or contracts.
- A coding agent selects a component before a move. It needs to see which owners depend on it and which owners it uses.
- A supervising agent compares two revisions. It must distinguish a boundary change from a new import and question a change in build scope.
- A team has component cycles. It must keep this debt separate from new regressions.
- CI keeps the two reports with the review. An incomplete report or a different target must stop the comparison.

## Decision

Measure the observed dependencies of components in one production build.
Use the [inspection inventory](https://github.com/OpenRAE/go-archcheck/issues/116) with a validated [model](../model.md#contents).
Keep conformance in the ordinary checker.

```mermaid
flowchart LR
    facts[Imports and sites] --> code[internal/code]
    model[Component ownership] --> code
    code --> cli[cmd/archcheck]
    cli --> report[Component report]
    base[(Local base report)] --> cli
```

### Measurement

Map package paths to components with the [existing ownership rules](../../internal/code/check.go).
Exclude test files, test support packages, standard library packages and external modules.
Require a unique owner for every included package.

Keep one directed edge per distinct pair of different owners.
Retain all supporting package imports and their source sites.
Show a component filter after the calculation so that it cannot hide neighbors.

| Measure | Calculation | Review question |
| --- | --- | --- |
| Incoming coupling | Count distinct source owners for this target. | Which other components depend directly on this one? |
| Outgoing coupling | Count distinct target owners for this source. | Which dependencies must a move preserve? |
| Outgoing ratio | Divide the outgoing count by the sum of both counts. | Does this component mainly use others, or do others mainly use it? |
| Package groups | Join two packages of one component if one of them imports the other. | Which packages have no import connection in this component? |
| Cycle | Find each largest set of components with a path between all its members in both directions. | Which components and sites keep this dependency circular? |

For a selected or new edge and for each cycle, reuse the inspection path search on component IDs.
Return one shortest witness with stable tie order.

A component cycle can contain edges between different packages in each component. It does not prove a Go import cycle.

For example, three files in A that import B add one outgoing neighbor to A.
Removal of two sites leaves that count unchanged.
A reverse edge from B to A creates a cycle even if both counts stay small.

### Direction and limits

| Measure | Effect of direction | Limit |
| --- | --- | --- |
| Neighbor counts | Each direction has its own count. | A count does not show the number of imports. |
| Outgoing ratio | A neighbor in both directions adds one to each count. A reversed edge changes the ratio. | One neighbor and ten neighbors can give the same ratio, so the report also gives the counts. |
| Package groups | An import joins its two packages in both directions. A reversed import keeps the groups. | A connection through a different component or test support does not join packages. |

A source has the ratio 1 and a sink has the ratio 0.
A component without neighbors has no ratio, because the denominator is zero.

A component with one package has one group. A component without packages has no group.
Repeated import sites change no measure.

Separate groups do not prove separate purposes, and one group does not prove a common purpose.
No measure is a quality grade.

### Change over time

CI runs inspection in each checkout and labels the results with the commit IDs.
The command accepts an optional local base report and produces text or versioned JSON.

Validate the report before comparison. Never open paths from report data.

Require complete evidence, the same report semantics, module, Go toolchain, target, build tags, cgo and test scope, including test support patterns.
Use the same workspace and dependency selection procedure.
Reject incompatible results with a diagnostic and status 1.

Compare package pairs and owner assignments before component edges.
Report new and removed edges, changed neighbors, changed package groups and a cycle witness for each new edge that has a return path.

Report each existing, new, expanded, split and resolved cycle with its members and one path.
List added, removed and reassigned packages separately.

For a package pair in both reports, give the added and removed import sites and the number of sites in each report.
Keep this evidence with the imports, separate from the neighbor counts, because more sites add no neighbor.

Do not identify a site by its line alone, because an edit above an import changes the line.
Match the sites in each file first, so that a line shift is not a change.

Show a move to a different file as one removed site and one added site with equal numbers.
The report does not join the two sites, because the import path alone does not prove a move.

If a shared package changes owner, show both assignments and withhold the numerical trend for affected components.

Show the ratio of each revision without a trend, because the difference of two ratios hides the changed counts.
Treat changed component IDs as removal and addition.
An absent component has no measurement.

### New cycles

A comparison sets no limit by default.
With an explicit option, CI rejects each new cycle and each cycle with a new member.
The base report holds the accepted debt, so the option needs no list of exceptions.

The option also rejects a cycle that only an ownership change causes.
The report gives the cause, so a reviewer can separate a changed boundary from a new import.
It does not accept this cause, because the next base report then contains the cycle as debt.

A new edge between two members of an existing cycle passes, because the cycle does not grow.
The report shows this edge.

Missing evidence is never a pass. An incomplete or incompatible comparison gives status 1 and no report.
A rejected cycle also gives status 1, but with the complete report and its own message.

## Alternatives and consequences

The [instability ratio](https://www.ndepend.com/docs/code-metrics#Instability) divides outgoing coupling by total coupling.
The outgoing ratio uses this formula with components as the unit.

It hides the difference between one neighbor and ten, so it always occurs with the counts and names.
The report does not use the name instability, because the ratio does not measure how often a component changes.

[Relational cohesion](https://www.ndepend.com/docs/code-metrics#RelationalCohesion) compares the number of internal relations with the number of types.
Such a density needs a recommended range and does not show which packages are separate.

The package groups give the packages and need no range.
Neither measure can establish a shared responsibility.

The [import groups](0012-architecture-discovery.md#from-imports-to-groups) suggest owners from the importers of each package.
They can span components, so they do not show the connections in one declared component.

Treat a new cycle or unexplained dependency as a reason to investigate erosion. Set no score or numerical threshold.

[ArchUnit](https://www.archunit.org/userguide/html/000_Index.html) checks cycles between package groups in Java.
Here, the [model cycle check](../../internal/model/validate.go) finds the first cycle in declarations.
A return path answers the review question for a specific observed edge without another graph library.

## Verification

Compare hand-counted fixtures with duplicate imports, an isolated component and a cycle across owners.
Compare two components with equal neighbor counts, one with one group and one with two groups.
Check the ratio of a source, a sink, a component with both directions and an isolated component.

Compare an existing, a new, an expanded, a split, a joined and a resolved cycle, with and without the option.

Change ownership alone, then change one import.

Add a site to an existing package pair, remove one site, then remove the final site.
Shift the lines alone, and move an import to a different file.

Check stable results, incompatible targets, incomplete inputs and a malformed base report.
