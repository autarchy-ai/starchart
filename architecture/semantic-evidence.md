# Semantic evidence for one Go build

[Inspection](inspection.md) defines the command help, common diagnostics, build, scope and physical sites.
This design covers the declaration, type, implementation and call queries of [proposal 0011](../docs/decisions/0011-semantic-evidence.md).
The command keeps the exact version 1 inventory when the caller gives no query flag.

## Query selection

These queries accept a string after each query flag or after `=`.
Each value must be a valid selector.
The last value of each flag applies.

| Query flags | Result |
| --- | --- |
| `-symbol selector` | One declaration with a result for each matching variant. The caller can set `-tests`. |
| `-type selector -interface selector` | One comparison. The caller must omit `-symbol` and must not set `-tests` to true. |
| `-interface selector` | The module types that implement one interface, with their methods and known uses. The caller can set `-tests`. |
| `-callers selector` | The direct calls that lead to one function or method. The caller can set `-tests`. |
| `-callees selector` | The direct calls that start at one function or method. The caller can set `-tests`. |
| `-callers selector -to selector` or `-callees selector -to selector` | One shortest path of direct calls between the two declarations. |

With `-impact`, `-symbol` selects a declaration in a snapshot and starts no load.
[Declaration impact](declaration-impact.md) defines this selection.

The command also supports the separate [import path query](inspection.md#command-interface).
It rejects `-path` with `-symbol`, `-type`, `-interface`, `-callers`, `-callees` or `-to` before the load.
Without `-path`, no operands are valid.

The command rejects other combinations, empty selectors and syntax errors before the load.
It writes `starchart inspect: invalid arguments` and the inspection help to standard error.
Status 2 and the common help and write rules apply.

The pure function `code.ParseSelector` takes the string and the permitted form.
It returns a comparable selector with up to two candidates or a syntax error.
It reads no files and starts no load.

1. Split at the last dot after the last slash for `path.Name`.

2. For `-symbol`, `-callers`, `-callees` and `-to`, also try the preceding dot after that slash for `path.Receiver.Method`.

3. Check each candidate separately. Require `inspectionPath` for the import path and `token.IsIdentifier` for each Go name.

4. Exclude `_` as a Go name and `init` as a package member. Exclude pointer stars and type arguments.

5. Reject the input if no candidate remains.

The import path can contain dots.
A dot in the path does not introduce a Go name.
A type query always treats the entire prefix before the last dot as its path.

Go code cannot refer to `_` or to a package function `init`.
A method can have the name `init`.
An unqualified name such as `error` gives a syntax error.

Match each candidate against actual declarations in the build.
For example, `a/b.c.M` can name package member `M` in `a/b.c` or method `M` of `c` in `a/b`.
Two matches for different declarations give an ambiguity error.

## Command results

The command writes one of these lines to standard error with status 1.
Each line ends with one line feed.
No selection error gives a report.

| Condition | Exact line |
| --- | --- |
| No matching declaration | `starchart inspect: no matching declaration in the active build` |
| Different declarations match | `starchart inspect: ambiguous declaration` |
| The interface name resolves to a declaration other than an interface | `starchart inspect: interface selector names no interface` |
| A call selector names a variable, constant or type, or the calling end names an interface method | `starchart inspect: a call query needs functions or methods, and an interface method cannot be the caller` |
| The calling end is outside the module | `starchart inspect: source package not in module inventory` |

Resolve the type before the interface, and the first call selector before `-to`.
A non-type for `-type` gives no matching declaration.
An absent interface name also gives no matching declaration.

Missing required semantic evidence gives `ErrInspectionIncomplete`.
The common diagnostic is `starchart inspect: incomplete package inventory`.
A valid selection with no uses gives status 0, the scope and an empty reference list.

## Component and load boundary

The command keeps `code.Inspect(ctx, dir, tests)`.
For a query, it calls one of these functions:

- `code.InspectSymbol(ctx, dir, tests, selector)`
- `code.InspectImplements(ctx, dir, typ, iface)`
- `code.InspectImplementations(ctx, dir, tests, iface)`
- `code.InspectCalls(ctx, dir, tests, query)`

Each function returns its report or an error category.

The code package shares `loadInspection` across inventory, declaration, type, implementation, call and path queries.
It keeps the graph, physical root, module identity and build scope until the report is complete.
This gives both operands and all references the same Go type identities.

Keep the fixed `./...` pattern, environment checks, load mode, root checks and graph traversal.
Inventory and path queries enable the optional `std` ownership lookup.
Declaration, type, implementation and call queries omit it.

The shared loader accepts optional `inspectionEvidence` for the path query.
No selector supplies a pattern, file name, build flag or environment setting.

Reuse the package, variant, source and import checks in `inspectionEntries` before the query.
Keep the association between each module source and its typed package during validation.
Use the same scope rules, including the [build settings](inspection.md#build-settings) and the evidence from an import of `C`.

Check selected dependency paths and test identities with the same path and variant rules.
Exclude synthetic test programs and empty placeholders.
Reject duplicate public identities for different package objects.

Before semantic work, require a valid package with `IllTyped` false, `Types`, `Fset` and `TypesInfo`.
Require non-nil `Types`, `Defs`, `Uses`, `Selections` and `Instances` maps in that information.
Apply these checks to each package that supplies evidence before `StaticCallee` or `Implements`.

The loader rejects package errors, including errors in dependencies.
A missing required use or definition entry, or a selection conflict, stops the query.

Go omits selections for qualified package names.
Some identifiers, such as a package clause name, denote no object.

Check cancellation between packages, during source traversal and before output.
Scan module uses once for all matching variants.
Keep only the selected objects and report facts in addition to the load data.

The checker retains its port union, `fileOf`, `symbolName` and exact version 1 rule matching.
Both load paths exclude synthetic test programs, including those in a cache inside the module.
The model permits only one new package in the code layer.

The existing component permission covers its module.

The queries add no model fields, rules, processes or services.
The model schema and the component and deployment boundaries stay the same.
The separate `-path` query uses its own variant edges as specified in [inspection](inspection.md).

## Declaration identity

Search package scopes in the full typed graph, including dependencies and the standard library.
Accept exported and unexported declarations.
Exclude builtins, fields and local objects.

| Kind | Declaration |
| --- | --- |
| `func`, `var`, `const`, `type` | Package function, variable, constant or type name, including a type alias |
| `method` | Explicit concrete method on a named base type or its pointer |
| `interface-method` | Explicit method of a named interface |

Use the package scope and `Defs` for declarations.
For a method, check the named type's own methods or the interface's explicit methods.
Check the original method's declared receiver against the selected named type.

Use `Named.NumMethods` and `Named.Method` for concrete methods.
Use `Interface.NumExplicitMethods` and `Interface.ExplicitMethod` for interface members.
The underlying interface alone cannot establish which type declares a member.

Use the base name without a pointer star or type arguments.
An alias gives no new declaring receiver.
Use `types.Unalias` on the declared receiver before removing a pointer and on the pointer element.

Then use the named type's origin as the declaring receiver.
Methods declared through an alias belong to that base type.
Reject selectors that use the alias as a receiver.

Promotion, embedding and a type definition that inherits an interface method give no new declaration.

The selector identifies one declaration across variants by path, kind, receiver and name.
Each matching variant retains its own object and references, even at identical sites.
Never combine or discard copies.

Use object identity within the load to associate a use with a declaration.
Use `Func.Origin()` and `Var.Origin()` for functions and variables.
Compare type names and constants directly.

Generic instances refer to the original declaration.
Keep each use site without printing type arguments.
Spelling and position alone never establish an object match.

## Source and call evidence

Only original `GoFiles` of the selected module supply references.
Use `inspectionSyntax` and `sourcePath` to match physical files.
Anchor each site at the identifier with `PositionFor(pos, false)`.

Use slash paths relative to the module and one-based physical lines and byte columns.
An external declaration has a null site and adds the gap `site`.
An invalid module site or a link outside the root stops the report.

An original file that imports `C` can lack typed original syntax.
The imports-only fallback adds the gap `syntax` and supplies no references.
A declaration available only through cgo compilation has a null site and adds `site`.

Never report compiler positions or substitute generated references.
An empty list with the gap `syntax` cannot prove absence in those files.
Missing ordinary syntax stops the query.

Read `Uses` for identifiers, including qualified names, dot imports and embedded type uses.
For field and method selections, check `Selection.Obj()` against the use.
The expression receiver can differ from the declaring receiver.

Classify only the identifier that denotes the called expression as a possible call.
Look through parentheses and generic instantiation with Go type information.
An ordinary index, an argument or a nested operand does not acquire the enclosing call.

| Use | Evidence in priority order |
| --- | --- |
| `call` | `typeutil.StaticCallee` returns the selected function or concrete method origin. |
| `dynamic-call` | The callee denotes the selected interface member or function variable. The runtime target stays unknown. |
| `value` | The use takes a function, concrete method or interface member as a value. This includes uncalled method expressions. |
| `reference` | All other uses of variables, constants and types, including conversions and assignments. |

Use the same rules for deferred calls and goroutines.
A nil static callee alone proves no dynamic call.
A later call through a stored value gives no call to the original function.

Use `typeutil.Callee` to identify a named variable or interface member when the static callee is nil.
Match the callee identifier itself even when an argument refers to the same object.

The nearest enclosing function or method declaration supplies `from`, including inside nested function literals.
Use its name site in the reference file to distinguish repeated `init` functions.
Package declarations and initializers outside a function declaration use `package`, including their function literals.

## Type comparison

Use production types from one load to prevent comparisons across test variants.
Keep the selected type names for the report.
Check alias parameters before `types.Unalias` and follow aliases for the comparison.

Require a valid underlying interface for the second operand.
Require each selected unaliased type to be non-nil and different from `types.Typ[types.Invalid]` before the empty interface shortcut.

A package-level type name can have unresolved parameters only through its own type parameters.
An alias with type parameters is unresolved.

For a named type after `types.Unalias`, compare its parameter count with its argument count.
An alias of a complete instantiation remains valid.

Unresolved parameters on either operand or a target interface with `IsMethodSet()` false give two null results.
Add the gap `types` and return status 0.
Do not call `Implements` for these inputs.

For type T and interface I, compute `value` with `types.Implements(T, I)`.
Compute `pointer` separately with `types.Implements(types.NewPointer(T), I)`.
A false result gives status 0.

Satisfaction proves no call or runtime target.
The comparison lists no other implementations.
The [implementation query](#implementation-query) lists them.

## Implementation query

`-interface` without `-type` lists the module types that implement one interface.
It shows the methods that satisfy the interface and the source sites that require it.

Satisfaction and use are separate evidence.

Without the gaps `instances` and `syntax`, a listed type without a use is a complete answer for the module source of the build.
The sites without a record are the exception. [Known uses](#known-uses) lists them.

### Interface selection

The selector accepts a named interface or an alias, also from a dependency.
Each matching variant of the interface gives a separate result.

The [type comparison](#type-comparison) rules decide if the query supports the interface.
For an interface with unresolved type parameters or with type elements, the result has empty lists.
The report then has the gap `types`, and the empty lists prove nothing.

An alias of a complete instance, for example `type IntStore = Store[int]`, selects that instance.

### Matching types

Read the package scope of each module package variant.
Examine each declared type that is not an interface and not an alias.
An alias declares no new type.

Compute `value` and `pointer` as for the type comparison.
List the type if one of them is true.
Thus a pointer-only implementation has `value=false` and `pointer=true`.

Compare only a type and an interface that one build can contain.
The call query uses the [same rule](#unresolved-calls) for package copies.

The query lists no interface type, because an interface has no implementation of its methods.
It also lists no local type and no type of a dependency.
It omits the `_C` names that cgo generates.

A generic type has no method set before instantiation.
Use `types.Instantiate` with the type parameters of the declaration as arguments.

- If this instance implements the interface, all instances do. The report has one item with empty `typeArguments`.
- If it does not, the report has one item for each different instance that implements the interface.
  The instances come from `Info.Instances` and from the types at the use sites in the module source.
  An instance with a type parameter in an argument is not an item.
  For an argument that is an interface literal, only the method signatures count, as for Go type identity.
  `typeArguments` has the text of each argument with full package paths.
  Identical arguments have one text. It uses the original type of an alias and all methods of an interface literal.

A generic type can match with type arguments that the source does not name.
This is possible if it has all methods of the interface, and each different signature depends on a type parameter.
The report then has the gap `instances`.

### Satisfying methods

For each method of the interface, find the method in the method set of the pointer type.
`types.NewMethodSet` applies the Go rules for embedded fields and promotion.

`declaration` identifies the method origin, its declaring receiver and its site.

For a promoted method, the receiver differs from the listed type.
For an embedded interface, the declaration has the kind `interface-method`.
The declaration is null if no package declares the receiver, for example for an embedded alias of an interface literal.

A method that a dependency declares has a null site.
This null site is sufficient and adds no gap.

### Known uses

A known use is a source site that needs a type to satisfy the selected interface.
The site has a destination type and a source type.

| Use | Source sites |
| --- | --- |
| `assignment` | Assignment, range clause that assigns to existing variables, variable declaration with a type, element or key of a composite literal, and channel send |
| `argument` | Argument of a function, method or builtin function, also in a variadic call or from a call with more than one result |
| `return` | Operand of a return statement, also in a function literal |
| `conversion` | Explicit conversion to the interface |
| `type-argument` | Explicit or inferred type argument whose constraint requires the interface |

The destination requires the selected interface in these cases:

- The destination type is identical to the interface.
- The destination is a type definition from an interface that requires it, for example `type Local Saver`.
- The destination is an interface that embeds an interface that requires it.

A type definition does not keep its source type. Thus the query reads the type declarations of the build.

The query applies the type arguments of an instance to its constraints and to the source type of its definition.
For example, `Load[int](v)` with the constraint `Store[E]` requires `Store[int]`.

Different instances are different types. Thus `Store[string]` does not require `Store[int]`.

Two interface literals with equal methods are one Go type.
Inside the type arguments of a generic type, the query cannot separate them by their embedded interfaces.

Equal methods are not sufficient.

For example, `io.ReadWriteCloser` does not embed `io.ReadWriter`, so its sites are not uses of `io.ReadWriter`.

A type parameter is not an interface destination, although its underlying type is an interface.
The `type-argument` site shows the requirement of its constraint.

Remove one pointer from the source type and match the named type by object identity.
An instance matches its item by `types.Identical`, or the item for all instances.

| Source type | Record |
| --- | --- |
| Listed type or its pointer | `uses` of the type |
| Other concrete type: a predeclared type, a dependency type, a local type, a type without a name or an instance with a type parameter | `otherUses` of the interface |
| Interface, type parameter or `nil` | No record. The site names no concrete type. |

The site is the start of the source expression. For a range clause, it is the start of the range operand.
For a type argument, it is the identifier of the generic function or type.

A call with more than one result supplies all its values at one site.

These sites give no record:

- Type assertions, type switches, comparisons and the cases of an expression switch
- The key of a map index expression
- A destination that is available only through the constraint of a type parameter
- For a selected instance, a site or call whose interface type contains a type parameter of the enclosing generic declaration
- Code in dependencies, reflection, assembly and `go:linkname`

A site or call adds the gap `instances` when some type arguments of its enclosing declaration make it need the selected instance.
An example is an assignment to `Store[A]` in a generic function, when the selected interface is `Store[int]`.
A site for `Store[string]` or `Store[[]A]` adds no gap, because no type argument makes it identical to `Store[int]`.

The query does not examine the constraints of the type parameters or the callers of the declaration.

Original files without typed syntax add the gap `syntax`, as for a declaration query.

### Unresolved uses

`unresolved` has each `dynamic-call` and `value` record of a method of the selected interface.
This includes a method that the interface embeds, for example `Close` of `io.Closer`.
For an instance, the receiver instance must also be identical.

It also includes the methods with the same names in an interface that requires the selected interface.

The [use names](#source-and-call-evidence) and `callee` have the same meaning as in a call query.

An interface call does not identify the type that runs.
Thus the record belongs to the interface and never to a listed type.

### Output size

The query scans each package variant one time.
For each interface variant, a source site gives a maximum of one record for each value or type argument.

Each record belongs to one list. The report thus grows with the source and needs no limit.

### Reason for the site scan

| Option | Result |
| --- | --- |
| Destination and source types from the loaded syntax | It gives the physical site and the kind of use. It extends the reference scanner and needs no new package. |
| [`refactor/satisfy`](https://pkg.go.dev/golang.org/x/tools@v0.53.0/refactor/satisfy) | It gives pairs of types without source positions. |
| `MakeInterface` instructions in SSA | Only an explicit conversion has a source position. SSA also needs a second program representation. |

## Call queries

`-callers` and `-callees` follow direct calls from one selected declaration.
`-to` selects the other end of a path.
The flag of the first selector gives its position: `-callees A -to B` and `-callers B -to A` give the same path from `A` to `B`.

### Call evidence

The query scans the original source of each module package variant one time.
It uses the reference scanner and the use names of [source and call evidence](#source-and-call-evidence).
It keeps the caller object, the callee object and the site of each use of a function or method.

Only a `call` use supplies an edge.
Thus `typeutil.StaticCallee` must return the callee, and the callee is the generic origin.
Different instances of one generic function are one declaration, and each call keeps its own site.

All other call evidence is unresolved.

| Source | Unresolved record |
| --- | --- |
| Call of an interface method, also through a type parameter or an embedded interface | `dynamic-call` with the interface method as `callee` |
| Call of a function value from a variable, field, element or result | `dynamic-call` with a null `callee` |
| Range over a function value | `dynamic-call` with a null `callee` |
| Function, method value or method expression that is not called | `value` with the function or method as `callee` |

The `callee` is also null for a method of an interface without a package declaration.
Examples are the predeclared `error`, a local interface and an interface literal.

A call without a callee identifier has its site at the opening parenthesis of the call.
A range has its site at the `range` keyword.
For a type parameter, the constraint gives the type of the value.

A conversion or a call of a builtin function gives no record.
An immediate call of a function literal also gives none, because the calls in its body belong to the enclosing declaration.

A call in a function literal belongs to the enclosing declaration, even if the literal runs later or never runs.
A direct call shows source evidence.
It does not prove that the program runs the call.

### Compatible builds

Each package variant has its own type objects.
The nodes of the graph are the `types.Func` origins, not their names.
An edge thus always leads to the package copy that the caller imports.

A path cannot go from a production package to a test copy, or between the copies of two tests.
One load supplies one target, one set of build tags and one cgo setting.

A selector can match more than one variant with `-tests`.
Each variant of the first selector gives a separate result.
With `-to`, each pair of variants gives a separate result, also when no path connects the pair.

### Search

Without `-to`, a breadth-first search finds each declaration that direct calls connect to the selected one.
The result gives all direct calls of the callers or callees that the search finds.
A recursive call gives one record at its site, and the search visits each declaration one time.

With `-to`, the search always goes from the caller to the callee.
Thus both flag forms give the same steps for equal paths.
The search orders the calls of each declaration by callee and then by site.

The first shortest sequence of declarations in this order wins.
For repeated calls, the first site wins.
The same declaration at both ends gives `found=true` and no calls.

The search reuses the breadth-first search of the [import path query](inspection.md#shortest-path).
The [call path rules](architecture-policy.md#call-path-evidence) use the same graph with their own sources, targets and limits.

Only module source supplies edges.
A call to a dependency can be the last step, but the search does not continue into the dependency.
The calling end must be in the module.

### Unresolved calls

A result includes the unresolved records that can hide a caller or callee.

| Result | Unresolved records |
| --- | --- |
| `-callees`, or `-to` with no path | Each record in the source of a declaration that the search reached |
| `-to` with a path | Each record in the source of a declaration on the path |
| `-callers` | Each `value` or `dynamic-call` record with a reached declaration as `callee`, and each possible interface use of a reached concrete method |

An interface use is a `dynamic-call` or `value` record of an interface method.
It is possible for a concrete method if these conditions are true:

- The names and the numbers of parameters and results are equal. For a private name, the package paths are also equal.
- One build can contain the package copy of the use and the package copy of the method.

This comparison uses the method shape of [declaration impact](declaration-impact.md).
It is necessary but not sufficient, so the record never names the concrete method.
No record names a possible runtime target.

One build cannot contain copies for two different tests.
If a test has its own copy of a package, its build does not contain the production package.

The query cannot see these callers:

- Code in dependencies, for example a sort function that calls a method of the module.
- Reflection, assembly and `go:linkname`.

A file without typed original syntax supplies no calls and adds the gap `syntax`.
Only a selected declaration without a site adds the gap `site`.
For a callee in a dependency, the null `site` is sufficient.

### Reason for typed syntax

| Option | Result |
| --- | --- |
| `typeutil.StaticCallee` on the loaded syntax | It gives the callee and its generic origin. The query keeps the physical site and the unresolved calls. No new package is necessary. |
| [`callgraph/static`](https://pkg.go.dev/golang.org/x/tools@v0.53.0/go/callgraph/static) on SSA | It contains only static call edges, so a second scan must find the unresolved calls. It also needs a second program representation of the full build. |
| [`cha`, `rta` or `vta`](https://pkg.go.dev/golang.org/x/tools@v0.53.0/go/callgraph) on SSA | They add possible runtime targets. The query must not report such a target as a direct call. |

## Query reports

Each query has its own version 1 contract.
The call query uses the name `callers` or `callees`.

The pair of `query` and `version` identifies the schema.
The inventory has no `query` field.

Use the [inventory encoding and Scope](inspection.md#report-version-1).
All fields occur in the order below.
A question mark permits null.

```text
Symbol      = {version: "1", query: "symbol", scope: Scope, gaps: [string], results: [Result]}
Result      = {declaration: Declaration, references: [Reference]}
Implements  = {version: "1", query: "implements", scope: Scope, gaps: [string],
               type: Declaration, interface: Declaration, value: bool?, pointer: bool?}
Implementations = {version: "1", query: "implementations", scope: Scope, gaps: [string],
               results: [ImplementationResult]}
ImplementationResult = {interface: Declaration, types: [Implementation],
               otherUses: [Reference], unresolved: [Call]}
Implementation = {declaration: Declaration, typeArguments: [string], value: bool, pointer: bool,
               methods: [Method], uses: [Reference]}
Method      = {name: string, declaration: Declaration?}
Calls       = {version: "1", query: "callers" | "callees", scope: Scope, gaps: [string],
               results: [CallResult]}
CallResult  = {declaration: Declaration, to: Declaration?, found: bool?,
               calls: [Call], unresolved: [Call]}
Call        = {package: Identity, site: Site, use: string, from: From, callee: Declaration?}
Declaration = {package: Identity, kind: string, receiver: string?, name: string, site: Site?}
Identity    = {path: string, variant: string, forTest: string?}
Site        = {file: string, line: integer, column: integer}
Reference   = {package: Identity, site: Site, use: string, from: From}
From        = {kind: string, receiver: string?, name: string?, line: integer?, column: integer?}
```

Both operands have kind `type`.

`declaration` is the first call selector, and `to` is the `-to` selector.
Without `-to`, `to` and `found` are null.
`package` and `from` identify the caller, and `site` gives its file.

Each item of `calls` has the use `call` and a callee.
No item of `unresolved` has the use `call`.

Only methods and interface members have a receiver.
The `from` kind is `func`, `method` or `package`.

For `package`, all other `from` fields are null.
A function or method always has a name, line and column.
Only production has null `forTest`.

Include unknown scope field names and the applicable query gaps once each.
Sort gap names in ascending UTF-8 byte order.
Use empty arrays for empty lists.

Sort results by declaration package identity, kind, receiver, name and site.
Sort references by package identity, site, use and all `from` fields in schema order.

Sort implementation results by `interface`.
Sort types by `declaration`, `typeArguments`, `methods` and `uses`.
Sort methods by name and declaration, and sort `uses` and `otherUses` as references.

Sort call results by `declaration` and then by `to`.
Sort calls and unresolved records as references, and then by `callee`.
With `-to`, keep `calls` in the order of the path, from the caller to the callee.

Compare identities and sites in schema order.

Use ascending UTF-8 byte order for strings and numeric order for integers.
Null comes first.
Equal records keep their multiplicity.

The command reuses `writeInspection`, `inspectionLine` and `inspectFailure`.
The command supplies the report renderer to the common writer to keep one cancellation and flush check.
The text reports start with these three lines.

```text
query <query> version=<version>
scope <module> go=<goVersion> goos=<goos> goarch=<goarch> tags=<tags> cgo=<cgo> tests=<tests>
gaps <gaps>
```

For each symbol result, write one declaration line and one indented line per reference.

```text
declaration <package> <kind> <receiver> <name> <site>
  reference <package> <site> <use> from=<from>
```

For a comparison, write these lines once.

```text
type <type>
interface <interface>
value <value> pointer <pointer>
```

For each implementation result, write one interface line.
Write one line per type, method, use, other use and unresolved record.

```text
interface <interface>
  type <declaration> typeArguments=<typeArguments> value=<value> pointer=<pointer> uses=<count>
    method <name> <declaration>
    use <package> <site> <use> from=<from>
  other <package> <site> <use> from=<from>
  unresolved <package> <site> <use> from=<from> callee=<callee>
```

`<count>` is the number of items in `uses`. A type with `uses=0` has no observed use.

For each call result, write one declaration line and one indented line per call and per unresolved record.

```text
declaration <package> <kind> <receiver> <name> <site>
  to <to> found=<found>
  call <package> <site> <use> from=<from> callee=<callee>
  unresolved <package> <site> <use> from=<from> callee=<callee>
```

Omit the `to` line without `-to`.

Except for `<count>`, each placeholder uses the compact JSON value of its field, including objects and nulls.
Use the same order in both formats.
End each line with one line feed.

## Query data flows and protection

The [inspection data flow](inspection.md#data-flow-and-protection) supplies the workspace, Go driver, caches and dependency services.
This diagram expands the query path inside the same process.

```mermaid
flowchart LR
    Caller[Developer or CI]
    subgraph Process[Starchart process]
        Cmd[Command]
        subgraph Code[Code package]
            Parse[Selector parser]
            Load[Shared inspection load]
            Graph[(Typed graph in memory)]
            Query[Declaration, type, implementation or call query]
            Search[Shared path search]
            Load -->|Validated build and scope| Graph
            Graph -->|Objects and original syntax| Query
            Query -->|Direct calls and two objects| Search
            Search -->|Reached objects and steps| Query
        end
        Cmd -->|Selector strings and form| Parse
        Parse -->|Candidates or syntax error| Cmd
        Cmd -->|Context, directory and tests| Load
        Load -->|Load error category| Cmd
        Cmd -->|Context and candidates| Query
        Query -->|Sorted report or error category| Cmd
    end
    Caller -->|Flags| Cmd
    Cmd -->|Report on stdout| Caller
    Cmd -->|Help or diagnostic on stderr| Caller
```

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Caller input can change the Go query or expose arguments. | Parse selectors in memory. Keep fixed load patterns and diagnostics. | Try flag text, traversal and private markers. Check both streams and the load inputs. |
| A workspace can supply conflicting names or false targets. | Require distinct variant identities and typed object matches. | Check dotted collisions, shadowing, promotion and stored values. |
| Missing type data can cause a panic or a false result. | Check maps and types before library calls. | Remove each required map. Compare an invalid type with an empty interface. |
| A possible runtime target can appear as a direct call. | Only `StaticCallee` supplies an edge. Other calls go to `unresolved`. | Call through an interface, a type parameter and a method value. No path uses these calls. |
| A path can mix the copies of different tests. | Use type objects as graph nodes. | Try a path from production code to a test copy. The result is `found=false`. |
| A matching type can appear as a used type, or an interface call as a call of that type. | Keep `uses`, `otherUses` and `unresolved` apart. | Match a type without a use site and call the interface method. The type has no use, and the call is in `unresolved`. |
| A type of one test build can match an interface of a different build. | Compare only compatible package copies. | Compare the copies of a package with and without its test. |
| An unsupported interface can appear to have no implementations. | Add the gap `types` or `instances`. | Select a constraint with type elements and a generic interface. |
| An empty caller list can hide a caller. | Report values, possible interface calls and gaps. | Select a method that only an interface call uses. The interface call is in `unresolved`. |
| Reports can expose private code and relationships. | Limit output to the schema. Escape every text field as JSON. | Check both formats for markers in bodies, signatures, constants and host paths. |
| Large source trees can delay cancellation. | Check the context during traversal. Keep no persistent index. | Cancel a scan and repeat it with a new context. |

Reports disclose private names, declaring receivers, source sites, uses, call relationships, enclosing declarations and satisfaction results.
The implementation query also discloses type arguments.

The caller must restrict access to both formats.
The Go toolchain still inherits the build environment and needs the isolation in the inspection design.
