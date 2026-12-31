# Component comparison and return paths

This design compares two component reports, classifies the changes of component cycles and explains one component dependency.
It applies the rules in [decision 0013](../docs/decisions/0013-structural-metrics.md).

[Inspection](inspection.md) defines the build, the [component report](inspection.md#component-report-version-4), the common streams and the help text.
The [model](model.yaml) gives the component boundaries.

## Command interface

| Command | Result |
| --- | --- |
| `starchart inspect -components -base base.json` | The changes from the base report to the current build |
| `starchart inspect -components -base base.json -reject-new-cycles` | The same changes, with status 1 for a new or expanded cycle |
| `starchart inspect -components -edge api:store` | The dependency of `api` on `store`, with its return path |

All commands accept `-json`.

`-edge` needs `-components`.
`-base` needs `-components`, or `-impact` for a [package snapshot](package-impact.md).
`-reject-new-cycles` needs `-components` with `-base`.

The command rejects `-edge` with `-base`, and each of them with `-component`.
`-edge` can also select the cycle of a [component trial](component-trial.md) or of a search for [component breaks](component-breaks.md).

A comparison already explains each new edge and shows all components.

A colon separates the two component IDs of `-edge`.
An empty file name, an empty ID or an absent colon is a usage error.
These argument checks precede file access and give status 2.

The base file is the unchanged JSON output of `starchart inspect -components -json` in the base checkout.
The caller copies it below the current directory.

The command writes no file and never starts a build of the base revision.

Without `-reject-new-cycles`, a complete comparison gives status 0, also when it shows a new cycle.
[Rule for new cycles](#rule-for-new-cycles) gives the status with the flag.

## Components and interfaces

| Component | Responsibility |
| --- | --- |
| `command` | Reads the flags, the model and the bytes of the base file. Writes the reports and diagnostics, and applies the rule for new cycles. |
| `code` | Validates the base report, measures the current build, compares the reports, finds return paths and classifies the cycles. |

`code.CompareComponents(ctx, dir, m, base)` accepts the base bytes and gives one comparison or an error category.
`code.ExplainComponentEdge(ctx, dir, m, from, to)` gives one edge report or an error category.
The command keeps the file access, so the code package receives no file name.

Both functions use the complete current measurement of `code.InspectComponents`.
The dependencies between components and layers stay the same.

## Base report

### Read

The command reuses `systemReader` from the [system command](system-boundaries.md).

- The name must be a relative path with forward slashes.
  Each segment has only letters, digits, `_`, `.` and `-`, and must differ from `.` and `..`.
- Each parent must be a directory and the target must be a regular file. The reader rejects symbolic links.
- `os.Root` keeps the open operation below the current directory.
- The limit is `model.ReportLimit`, 8 MiB. The reader stops one byte after the limit.

The command opens only the name from `-base`.
File and package names in the report are data for comparison and output.

### Validation

The producer writes one canonical byte sequence for each result.
Thus, validation can rebuild the report and compare bytes.

1. Decode the JSON into the version 4 report type. Ignore unknown fields until the last step.
2. Check the query name and the version.
3. Check that the evidence is complete.
4. Check the values that no other part of the report repeats.
   - The module path and each package path are valid Go import paths, and each package is in the module.
   - The Go version is valid, and the target is a known Go target.
   - Each component ID occurs once, and each owner has a component row.
   - No package matches a test support pattern.
   - Each import joins two different assigned packages.
   - Each site has a file name, and a line and a column of at least one.
5. Build the report again from these values with the code that measures a build.
   This gives the sorted tags and patterns, the owners of each edge and the neighbors.
   It also gives the counts, the ratios, the package groups and the cycles.
6. Encode the new report. It must equal the input, byte for byte.

The last step rejects unknown, missing, repeated and reordered fields, a second JSON value, invalid UTF-8, repeated items, false measures, false groups and false cycles.
A separate JSON schema cannot check the measures or the owners, so it adds nothing here.
The byte check also rejects a report after a tool changes its format.

### Completeness

A report is complete when all these conditions are true.

- No scope field is null.
- `gaps` has no items.
- `component` is null, because a filtered report omits edges.

The current report must also be complete.
The caller sets `GOOS`, `GOARCH` and `CGO_ENABLED` explicitly, because host defaults leave gaps.
[Build settings](inspection.md#build-settings) gives the conditions for a known Go version and tag list.

### Compatibility

Both reports must agree on each item that decision 0013 names.

| Item in decision 0013 | Evidence | Control |
| --- | --- | --- |
| Report semantics | `query`, `version` | Exact values |
| Module | `scope.module` | Equal values |
| Go toolchain | `scope.goVersion` | Equal values |
| Target | `scope.goos`, `scope.goarch` | Equal values |
| Build tags | `scope.tags` | Equal lists |
| Cgo | `scope.cgo` | Equal values |
| Test scope | `scope.tests` | Equal values |
| Test support patterns | `testSupport` | Equal lists |
| Workspace and dependency selection | Not in the report | The caller uses the same procedure for both builds |

The command cannot verify the last item.
The report excludes workspace peers and external modules.
A different workspace or dependency version thus adds no import to the report.

A workspace can select a different toolchain, but `goVersion` records that change.

Settings such as `-race`, `GOEXPERIMENT` and `GOAMD64` add build tags that are not in a `-tags` list.
Each of them leaves `tags` unknown, so the command refuses the comparison.

## Comparison

The command compares the complete reports in this order.

1. Compare the assignments by package path.
   A package is added, removed or reassigned to a different component.
2. Compare the package pairs in `edges` and `internal` together, without their owners.
   A pair is an added or a removed import.
   A pair in both reports can have [changed sites](#changed-sites).
3. Compare the component edges by their two IDs.
   An edge is new or removed.
4. Find a return path in the current report for each new edge.
5. Compare the [cycles](#cycles) of the two reports.
6. Compare the neighbors, the counts and the package groups of each component.
   A group with the same packages in both reports is not a change.
   A split into two groups thus gives one removed group and two added groups.

An ownership change without a code change gives reassigned packages and no changed imports.
It can still give new edges, removed edges and return paths.

### Changed sites

A dependency can spread or contract while its package pairs stay the same.
For each package pair in both reports, the comparison matches the sites in this order:

1. A site with the same file, line and column in both reports is the same site.
2. In each file, the remaining sites match in line order. Such a match is a shift.
3. A current site without a match is an added site. A base site without a match is a removed site.

A pair with an added or removed site is a changed import, with its number of sites in each report.
The difference of the two numbers equals the number of added sites minus the number of removed sites.

| Change in the code | Result |
| --- | --- |
| One more file imports the same package | Changed import with one added site and a larger number |
| One of several sites disappears | Changed import with one removed site and a smaller number |
| The final site of the pair disappears | Removed import, and no changed import |
| An import moves in its file | No change |
| An import moves to a different file of the package, or its file gets a new name | Changed import with one removed site and one added site, and equal numbers |
| An import moves to a different package | A site or an import disappears from one pair and occurs in the other pair |
| A package gets a different owner | No change |

A file can import one package more than once with different names.
If the lines of such a file also shift, the report cannot identify the new site.

It then gives the last sites without a match.

If a file loses one import of a package and gains another import of the same package, the report shows no change.
The numbers stay correct in each case.

Changed sites are evidence for the imports only.
They change no edge, neighbor, count of neighbors, ratio, group or trend, and they add no component row.

### Withheld trends

The trend of a component is the difference of its two neighbor counts.
The ratio and the groups have no trend. The report gives both ratios, both numbers of groups and the changed groups.

An ownership change affects these components:

- The old owner and the new owner of each reassigned package.
- The owner at each end of each import from or to a reassigned package, in each report.

The second rule includes a component that only imports the reassigned package.
Its count can change without a change in its code.

The first rule is sufficient for the groups, because a new owner changes only the groups of the old owner and the new owner.

For an affected component, `ownershipChanged` is true and `trend` is null.
The report still shows all measures, the changed neighbors and the changed groups, because each value is correct for its revision.

Added and removed packages do not withhold a trend. `packages` shows them separately.
If an owner and an import change together, the report does not assign a changed group to one of the two causes.

A component ID that occurs in only one report is an addition or a removal.
The absent side is null, and `trend` is null.
A new ID for the same packages thus gives one removed component, one added component and reassigned packages.

## Return paths

An edge from A to B closes a cycle when B also has a path to A in the graph.
The search uses `edges` of the complete current report and never `internal`.

It reuses the shortest path search of the [import path query](inspection.md#shortest-path) without a change.
Each component ID takes the place of a package path.
The edges are in ID order, so the first ID sequence in UTF-8 byte order wins between equal paths.

Each step gives the complete component edge with all its package pairs and sites.
The reader needs all the sites, because one remaining import keeps the dependency.
Several steps can repeat an edge in different return paths, so the output grows with the number of new edges.

A return path through components does not prove a Go import cycle.
Two packages of one component can supply the two ends.

```mermaid
flowchart LR
    subgraph api
        A1[api/v1]
        A2[api/types]
    end
    subgraph store
        S[store]
    end
    A1 -->|Selected edge| S
    S -->|Return path| A2
```

## Cycles

A cycle is a largest set of two or more components in which each component has a path to each other component.
The [component report](inspection.md#component-report-version-4) lists the cycles of one build.
A component is in one cycle at most.

### Changes

The comparison uses the component IDs of the members.
Each current cycle, and each base cycle without a member in a current cycle, gives one item.

| `change` | Condition |
| --- | --- |
| `existing` | The current cycle has the same members as a base cycle. |
| `new` | No member of the current cycle was in a base cycle. |
| `expanded` | A member was in a base cycle, but no one base cycle contains all the members. |
| `split` | The members are only a part of one base cycle. The other members are in other cycles or in no cycle. |
| `resolved` | No member of the base cycle is in a current cycle. |

Exactly one condition is true for each item.
`base` gives each base cycle that shares a member with the current cycle.

- Two base cycles that join give one `expanded` item with two base cycles.
- A split cycle that also gets a new member gives an `expanded` item.
- A new component ID is a new member, because an ID identifies a component. A renamed member thus gives an `expanded` or a `new` item.
- An `existing` cycle can have a new edge between its members. Its members do not change, and `edges` shows the edge.

### Paths

Each cycle has one closed path with all the package pairs and sites of each step.

For an `existing` or `split` cycle and for each base cycle, the path is the path of the component report.
It starts with the first edge of the cycle in ID order and continues with the return path of that edge.

For a `new` or `expanded` cycle, the path shows the change.
It starts with the first new edge that joins two members, if no base cycle contains both.

Such an edge always exists. Without one, all members were in one base cycle.

`-edge` with the first step of a path gives the same path again in the checkout of that report.
The path is one witness and can omit members. `edges` in each component report gives all connections.

### Cause

`cause` separates a changed boundary from a new code dependency for a `new` or `expanded` cycle.
It is null for all other changes.

The comparison removes each new package pair in `imports` from the current graph.
It then finds the cycles of this graph with the current owners.

| `cause` | Condition |
| --- | --- |
| `ownership` | One cycle of this graph contains all members. The cycle needs no new import. |
| `code` | No cycle of this graph contains all members. The cycle needs one or more new imports. |

With `code`, owners can also change. `packages` shows each changed owner and `imports` shows each new import.

### Rule for new cycles

`-reject-new-cycles` rejects each `new` and `expanded` item, for both causes.
It permits `existing`, `split` and `resolved` items.

An ownership change can thus fail the rule. `cause` then shows that no new import is necessary.
The rule does not accept this cause, because the next base report then contains the cycle.

| Result | Standard output | Standard error | Status |
| --- | --- | --- | --- |
| Complete comparison without the flag | Report | Empty | 0 |
| No `new` or `expanded` cycle | Report | Empty | 0 |
| A `new` or `expanded` cycle | Complete report | `component cycles are new or expanded` | 1 |
| Incomplete, incompatible or malformed evidence | Empty | One message of [Failures](#failures) | 1 |

The command writes the complete report before it applies the rule.
The report is the same with and without the flag.
A failed write gives the write error instead of the rule message.

The message separates a rule failure from missing evidence. Status 1 already has this meaning for findings and errors in all commands.

### Cost

The search examines each edge and reuses `explainEdges` and the connected sets of [ownership candidates](inspection.md#cycles).
Its time increases with the number of edges multiplied by the size of the graph.
It checks for cancellation.

## Reports

`Scope`, `Assignment`, `Edge`, `Pair`, `Site`, null values, escaping, order and line endings follow the [component report](inspection.md#output).
All fields are mandatory.
Empty lists are `[]`.

### Component comparison version 4

```text
Report     = {query: "component-comparison", version: "4", scope: Scope, gaps: [string],
              testSupport: [string],
              packages: {added: [Assignment], removed: [Assignment], reassigned: [Reassigned]},
              imports: {added: [Pair], removed: [Pair], changed: [Sites]},
              edges: {added: [Explained], removed: [Edge]},
              cycles: [CycleChange], components: [Change]}
Reassigned = {package: string, from: string, to: string}
Sites      = {from: string, to: string, base: integer, current: integer,
              added: [Site], removed: [Site]}
Explained  = {edge: Edge, returnPath: [Edge]}
CycleChange = {change: string, cause: string?, base: [Cycle], current: Cycle?}
Cycle      = {members: [string], path: [Edge]}
Change     = {id: string, base: Measures?, current: Measures?, trend: Count?,
              ownershipChanged: bool, incoming: Neighbors, outgoing: Neighbors, groups: Groups}
Measures   = {incoming: integer, outgoing: integer, groups: integer, outgoingRatio: number?}
Count      = {incoming: integer, outgoing: integer}
Neighbors  = {added: [string], removed: [string]}
Groups     = {added: [[string]], removed: [[string]]}
```

One `scope` applies to both builds.
`gaps` is always empty.
Removed items give the sites of the base report, and added items give the current sites.

The first step of `returnPath` starts at the target of `edge`, and the last step ends at its source.
An empty list means that no return path exists.

In `Measures`, `groups` is the number of package groups.
In `Change`, `groups` gives the packages of each changed group.
`imports` gives the sites of the imports that join or divide a group.

In `Sites`, `from` and `to` are package paths. `base` and `current` are the numbers of sites in the two reports.
`changed` has the order of the package pairs, and its sites have the order of file, line and column.

`components` has a row only for a component that has a changed neighbor or group, has an ownership change or occurs in one report.
All other components have equal measures, neighbors and groups.

`cycles` has the items with a current cycle in the order of their members, then the `resolved` items in the same order.
`base` is empty only for a `new` item. `current` is null only for a `resolved` item.

Members are in ID order.

Version 1 had no package groups and no ratio.
Version 2 had no `changed` list in `imports`.
Version 3 had no `cycles`.

```text
query "component-comparison" version="4"
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=false
gaps []
testSupport <testSupport>
package added <package> <component>
package removed <package> <component>
package reassigned <package> from=<from> to=<to>
import added <from> <to>
    site <file>:<line>:<column>
import removed <from> <to>
    site <file>:<line>:<column>
import changed <from> <to> base=<base> current=<current>
    site added <file>:<line>:<column>
    site removed <file>:<line>:<column>
edge added <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
returnPath found=<found>
return <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
edge removed <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
cycleChange <change> cause=<cause>
baseCycle <members>
path <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
currentCycle <members>
path <from> <to>
  import <from> <to>
    site <file>:<line>:<column>
component <id> base=<base> current=<current> trend=<trend> ownershipChanged=<ownershipChanged> incomingAdded=<added> incomingRemoved=<removed> outgoingAdded=<added> outgoingRemoved=<removed> groupsAdded=<added> groupsRemoved=<removed>
```

The first four lines always occur.
`returnPath` follows each new edge, and one `return` line follows for each step.

Each `baseCycle` or `currentCycle` line follows its `cycleChange` line. One `path` line follows for each step.

### Component edge version 1

```text
Report = {query: "component-edge", version: "1", scope: Scope, gaps: [string],
          testSupport: [string], edge: Edge, returnPath: [Edge]}
```

Text starts with the same four lines.
The `edge`, `returnPath` and `return` lines follow in the same form, without the word `added`.

This query needs one build only, so unknown settings stay in `gaps` and permit status 0.

## Failures

The first failure in this section stops the command with status 1 and no report.
Each message has the prefix `starchart inspect: ` and one line feed.
The errors of the [component report](inspection.md#failures) also apply.

The model check comes first.
The base checks follow in the order below and precede the load.

| Class | Condition | Message |
| --- | --- | --- |
| Read | Unsafe name, absent file, link, special file or read error | `cannot read base report` |
| Read | More than 8 MiB | `base report exceeds 8 MiB` |
| Malformed | Text that does not decode into the report type | `base report is malformed; write it again with starchart inspect -components -json` |
| Incompatible | Other query name or version | `base report is incompatible: not component report version 4` |
| Incomplete | Filter | `base report is incomplete: component filter` |
| Incomplete | Null scope field | `base report is incomplete: unknown <field>` |
| Incomplete | Other gap | `base report is incomplete: evidence gap` |
| Malformed | Failure of a later validation step | The same message as above |

The other new messages follow.

| Condition | Message |
| --- | --- |
| Null scope field in the current build of a comparison | `current report is incomplete: unknown <field>` |
| Other gap in the current build of a comparison | `current report is incomplete: evidence gap` |
| Different scope value or test support list | `base report is incompatible: different <item>` |
| No current edge between the two components of `-edge` | `component dependency not found` |

`<field>` is the first unknown field in the order `goVersion`, `goos`, `goarch`, `tags`, `cgo`.
`<item>` is the first difference in this fixed list: `module`, `goVersion`, `goos`, `goarch`, `tags`, `cgo`, `tests`, `testSupport`.
An unknown ID in `-edge` gives `component not in model` before the load.

No message contains a file name, an argument or report data.
Cancellation gives `inspection canceled` at each stage.

## Data flow and protection

```mermaid
flowchart LR
    Caller[Developer or CI]
    BaseJob[Base checkout job]
    subgraph Workspace[Workspace boundary]
        BaseFile[(Base report)]
        Model[(Model file)]
        Source[(Module files)]
    end
    subgraph Process[Starchart process]
        CLI[Command]
        Reader[Bounded reader]
        Validate[Base validation]
        Measure[Current measurement]
        Compare[Comparison]
        Rule[Rule for new cycles]
        Search[Component path search]
    end
    Go[Go toolchain]
    BaseJob -->|Component report| BaseFile
    Caller -->|Flags and base name| CLI
    CLI -->|Base name| Reader
    BaseFile -->|Bytes up to the limit| Reader
    Reader -->|Bytes| Validate
    Validate -->|Complete base report| Compare
    Model -->|YAML| CLI
    CLI -->|Valid model| Measure
    Source -->|Source| Measure
    Go -->|Build evidence| Measure
    Measure -->|Complete current report| Compare
    Measure -->|Edges| Search
    Compare -->|New edges| Search
    Search -->|Return paths| Compare
    Compare -->|Comparison or error category| CLI
    Compare -->|Cycle changes| Rule
    Rule -->|Accepted or rejected| CLI
    CLI -->|Report on stdout| Caller
    CLI -->|Diagnostics on stderr and exit status| Caller
```

For an `-edge` query, the measurement supplies the search directly and no base file exists.

The protected assets are the integrity of the comparison, the files outside the workspace and the private names in reports.
The base report crosses a trust boundary, because a different job or revision writes it.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| The base name selects a private or special file | Safe relative names, no links, regular files only, `os.Root` | Parent paths, absolute paths, links, directories and pipes give the read error |
| Report data selects a file | The code package receives bytes and opens no name from them | A report with an outside file name gives the same result without that file |
| A large report exhausts memory | Read limit before the decoder | One byte over the limit stops the command |
| A changed or partial report gives a false result | Repeated measurement and byte comparison | Changes to counts, ratios, groups, owners, order, fields and length all stop the command |
| A false cycle in the base report hides a new cycle | The validation finds the base cycles again from the imports | A base report with an added, removed or changed cycle stops the command |
| Missing evidence passes the rule | The base and scope checks precede the comparison, and each failure gives status 1 | Each unusable base and each incompatible build gives status 1 with the flag and no report |
| A model change hides or adds a cycle | The rule applies to both causes, and `packages` shows each changed owner | An ownership change that makes a cycle fails the rule with the cause `ownership` |
| Unknown settings hide a different build | Complete evidence in both reports and equal scope | Each null field and each different item stops the command |
| A boundary change looks like a code change | Imports compared without owners, trends withheld | An ownership change alone gives no import change and no trend for affected components |
| A line shift looks like growth | Sites match in each file before the comparison lists them | A shift alone gives no change, and a shift with a new file gives only the new site |
| A filter hides evidence | A base report with a filter is incomplete, and a comparison has no filter | A filtered base report stops the command |
| Report names add terminal lines or leak through errors | JSON fields and fixed messages | Control characters stay escaped, and marker text never reaches standard error |

A valid report can still state false facts, because it has no signature.
The caller must take the base report from a trusted job.
The caller also controls the match between the report and its revision.

A large base report can make the cycle search long. The caller must limit the time of the job.

The base file must stay unchanged while the command reads it.
Reports disclose package names, file names and ownership, so the caller must protect both files and the output.
