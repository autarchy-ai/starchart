# 0011: Report Go declarations, references and dependency paths

Date: 2026-12-19. Proposal for [issue #116](https://github.com/OpenRAE/go-archcheck/issues/116).

## User journeys

- A developer selects a method and follows its uses to source. Two receivers with the same method name must give separate results.
- A coding agent checks a proposed API change. It needs to distinguish a direct call from a stored function value or an interface call.
- A reviewer follows a proposed change through its callers or callees. Each step needs its source site, and an interface call must stay unresolved.
- A maintainer changes an interface. They need the types that implement it, the declaring type of each method and the sites that require it.
- A supervising agent asks how one package reaches another. It needs an import site for each step and rejects paths across incompatible builds.
- CI saves facts for a revision without a model. A failed load must stop the job. A successful search with no matches must state its scope.

## Decision

Add a read-only `archcheck inspect` command for one module and one active Go build.
Keep the [version 1 checks](../model.md#code-checks), symbol rules, exit codes and `reserve` unchanged.

The current [loader](../../internal/code/load.go) keeps the first copy of each file across ports.
That union cannot prove a path in one build.

```mermaid
flowchart LR
    root[(Module)] --> loader[go/packages]
    loader --> facts[internal/code]
    facts --> command[cmd/archcheck]
    command --> report[Text or JSON]
```

Reuse the typed load in [go/packages](https://pkg.go.dev/golang.org/x/tools/go/packages) before files from different loads mix.

Use production packages by default. Keep optional test variants separate and identify the package under test.
Exclude synthetic test mains and mark source positions outside the module as unavailable.

### Evidence

- Keep package paths, file membership and direct imports with target modules and physical source sites.
  Use module-relative paths and one-based lines and byte columns from unadjusted positions.
- Read [go/types](https://pkg.go.dev/go/types#Info) definitions, uses and selections for package declarations and methods.
  Identify each declaration by package, kind, receiver if applicable, and name. Include the declaration site for repeated names such as `init`.
- Associate uses with their declaration and enclosing function or package initializer.
  Use [StaticCallee](https://pkg.go.dev/golang.org/x/tools/go/types/typeutil#StaticCallee) for direct calls.
  A method on an interface identifies the interface member. Its runtime target stays unknown.
- For a selected named type and basic interface, check the value and pointer separately with [Implements](https://pkg.go.dev/go/types#Implements).
  Require valid types in the same load. Report unsupported generic inputs as unknown. Satisfaction alone proves no call.

### Queries and limits

The command returns the inventory or filters it by declaration, type pair, interface, call direction or directed package pair.

For a package pair, return one shortest import path with sorted neighbors and a site per step.
Stop at external packages. A path through two components requires connected package edges.

For an interface, list the module types that implement it and the methods that satisfy it.
Show the sites that require each type to satisfy the interface apart from the match.
A call through the interface stays unresolved and proves no use of a type.

For a function or method, follow direct calls to its callers or callees.
For a pair, return one shortest call path in one compatible build.

List interface calls, function values and method values as unresolved, apart from the direct calls.

Use one result for text and versioned JSON on standard output.
Include module, Go version, target, build tags, cgo setting, test scope and coverage gaps.

The caller supplies the revision identity and controls the workspace and dependencies.
Keep environment values, source bodies and absolute host paths out of reports.

Sort facts by identity and site. Reject ambiguous selections.

Return status 0 for a complete answer, 1 for incomplete input or operational failure, and 2 for usage errors.
Send diagnostics to standard error. Treat a failed write as a failure.

## Alternatives and consequences

[SCIP](https://github.com/sourcegraph/scip) supports exchange of indexed occurrences.
A separate index needs a producer and a freshness check for each build.
The current loader already has the required facts.

A whole-program [call graph](https://pkg.go.dev/golang.org/x/tools/go/callgraph) adds assumptions about entry points and dynamic dispatch.
Its static form omits the unresolved calls and needs a second representation of the program.
The typed syntax of the load already gives the direct calls with their sites.

The package [satisfy](https://pkg.go.dev/golang.org/x/tools@v0.53.0/refactor/satisfy) finds types that must satisfy an interface.
It gives no source positions.
The typed syntax gives the same facts with their sites.

Record direct calls only. Leave reflection, function values and possible runtime targets unresolved.

Keep the data in memory for one invocation.
Use the same Go toolchain and dependency trust boundary as an ordinary load.
Run analysis of untrusted modules in an isolated job without credentials.

## Verification

Use small modules with aliases, promoted methods, pointer receivers, generic calls, test variants and mutually exclusive files.
Check exact sites with a `//line` directive. Compare repeated JSON results and exercise load errors.

Run existing command tests to confirm that the new evidence changes no version 1 finding.
