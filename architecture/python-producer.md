# Python import producer

This design specifies the Python producer of [decision 0016](../docs/decisions/0016-system-boundaries.md).
The producer writes one [import report](system-boundaries.md#import-report) for one Python import package.
With a client map, the report also contains the [service operations](#service-operations) of [decision 0029](../docs/decisions/0029-python-service-calls.md).

## Components

`producers/starchart_python.py` is the `python-producer` container in the [model](model.yaml).
[Grimp](https://grimp.readthedocs.io/en/stable/usage.html) finds the modules and resolves the imports.
The Python standard library supplies the syntax tree, the relative name rules and the command parser.

The Go checker never starts the producer.
The Go module gets no Python dependency.
The two parts share only the JSON report.

[Jedi](https://jedi.readthedocs.io/en/latest/docs/api.html) infers the types of client objects when the caller gives a client map.

The file states its Python version and its dependencies as [inline script metadata](https://packaging.python.org/en/latest/specifications/inline-script-metadata/).
Thus `uv run` installs them in a separate environment without a build of this repository.
The documented command uses `--no-config`, so uv does not read configuration files from a checkout.

The design uses Grimp 3.21.
It supports Python 3.11 through 3.15, has wheels for CPython and has the BSD 2-Clause license.
Grimp has no other Python dependencies.

The design uses Jedi 0.20.2 and its dependency Parso 0.8.8.
They have the MIT license.

## Data flow

```mermaid
flowchart LR
    CI[CI operator]
    subgraph Checkouts["Untrusted checkout boundary"]
        C[(Consumer source)]
        P[(Provider source)]
        CM[(Client map)]
    end
    subgraph Producer["Producer process boundary"]
        Locate([Locate packages and files]) -->|package names| Graph([Build Grimp graph])
        Graph -->|edges and lines| Map([Map targets and sites])
        Trace([Trace client operations])
    end
    CI -->|unit, revisions, package names and source directories| Locate
    C -->|source bytes| Locate
    P -->|source bytes| Locate
    C -->|source bytes| Graph
    P -->|source bytes| Graph
    C -->|source bytes| Map
    CM -->|class, service and method names| Trace
    C -->|source bytes| Trace
    P -->|source bytes| Trace
    Trace -->|operations and unresolved uses| Map
    Map -->|JSON report on stdout| R[(Report file)]
    Map -->|gaps and errors on stderr| CI
    R -->|untrusted bytes| Check([starchart system])
```

## Command

```text
starchart_python.py --package PACKAGE --unit UNIT --revision REV
  [--source DIR]... [--provider PACKAGE=REV]... [--client-map FILE]
```

| Flag | Value |
| --- | --- |
| `--package` | Root import package of the unit. |
| `--unit` | Unit ID in the system model. |
| `--revision` | Full commit ID of the consumer checkout. |
| `--source` | Directory that contains an import package. The default is the current directory. |
| `--provider` | Root import package of a provider and the full commit ID of its checkout. |
| `--client-map` | One [client map](#client-map). Without it, the report has version 1 and no service operations. |
| `-h`, `--help` | Help on stdout with status 0. |

The caller supplies each identity and revision.
The producer reads no Git data and does not verify a revision.

Help states the default source, the exit codes and the limit for dynamic imports.

| Exit | Condition | Streams |
| --- | --- | --- |
| 0 | Report written, with complete or incomplete coverage | Report on stdout, gaps on stderr |
| 1 | Lookup, source, client map or write failure | Error on stderr |
| 2 | Usage error | Usage and error on stderr |

The command writes nothing to stdout before the report is complete.
Each error starts with `starchart_python:` and names the package or file that needs a correction.

An incomplete report has status 0 because `starchart system` rejects it with `incomplete-coverage`.

## Package lookup

The script first removes its own directory from the Python search path.
Thus a file beside the script cannot replace a library module.

The producer looks for each package as a directory with `__init__.py` below the source directories.
Exactly one source directory must contain it.

It then adds the source directories to the end of the Python search path for Grimp.
If the search path gives another copy of the package, the producer gives an error.

A root with dots must be in namespace packages only.
The producer rejects a root below a regular package, because the lookup by Grimp can run that parent package.
Package roots must not overlap.

A symbolic link in a package gives an error, because Grimp follows links out of the checkout.

## Report fields

| Field | Source |
| --- | --- |
| `version` | `"2"` with a client map, and `"1"` without it. |
| `producer` | The name `starchart-python` and the release version of Starchart. |
| `unit`, `revision` | The command flags. |
| `scope` | The interpreter version and platform of the producer process. `tests` is true. |
| `coverage` | The file comparison in [Coverage](#coverage). |
| `source` | The Grimp importer, or its package for a [numbered module](#numbered-modules). |
| `target` | The Grimp target after it resolves relative imports. |
| `site` | The Grimp line, with the file and column of the import statement. |
| `resolution` | `kind: python`, the package root, the detail and the provider revision. |

Release Please updates the version in the producer file.

The scope includes each module of the import package, also test modules.
Tests outside the import package belong to no unit.
The report includes imports below conditions, in functions and below `TYPE_CHECKING`.

The path of a site is relative to the source directory, for example `shop/client.py`.

Grimp gives no column and omits some imports without an error.

The producer reads each import statement with the standard `ast` module.
It compares the names in the statement with the Grimp targets at the same line.
The site has the line and column of the statement.

The Python version that runs the producer must support the syntax of the source.

The package root is the unit package or the provider package that contains the target.
For other targets, it is the target itself.
Only provider targets have a revision in the resolution.

[Service operations](#service-operations) gives the additional fields of version 2.

### Numbered modules

The name of a Django migration file can start with a digit, for example `migrations/0001_initial.py`.
Grimp reads the file and resolves its imports, but version 1 has no valid name for the module.

The producer gives the package of the file as the source, for example `shop.migrations`.
The site gives the file.
The target and detail rules stay the same.

This rule applies only to a `.py` file in the graph.
The file name before `.py` must match `[0-9][A-Za-z0-9_]*`, and its package must have a valid version 1 name.

## Target detail

Grimp gives module names inside the packages that the caller supplies.
It collapses each other package to one name.
If a submodule is absent, Grimp gives its nearest known parent.

| Condition | Detail |
| --- | --- |
| Grimp collapsed the target | `collapsed` |
| Grimp gave no target for the statement | `collapsed`, with the name from the statement |
| The statement names a submodule that Grimp did not find | `collapsed` |
| The statement imports a submodule with a name that version 1 does not permit | `collapsed` |
| The statement imports a name that matches a file that Grimp did not scan | `collapsed` |
| The statement imports `*` from a package with submodules | `collapsed` |
| Otherwise | `exact` |

For example, Grimp gives no target for `import team` when `team` is the namespace of a unit.
The report then has the collapsed target `team`.

Without `--provider`, an import of another unit is collapsed.
The system check then gives `insufficient-detail`.

The [resolution rules](system-boundaries.md#resolution-alternatives) specify when a collapsed target needs a submodule.

## Coverage

Grimp ignores some importable files without an error.
Examples are extension modules and directories without `__init__.py` in a regular package.
The version 1 name rules also exclude some file names.

The producer ignores only the cache files of Python in `__pycache__`.

Two files can also have the same module name, for example `x.py` and `x/__init__.py`.

The producer compares the importable files of the unit package with the graph.
Each file without its own module in the graph gives the `unscanned-file` gap.
A module name that is not valid in version 1 also gives this gap, except for a [numbered module](#numbered-modules).

A directory that the producer cannot read gives an error.
An import statement gives the `unsupported-import` gap in two cases:

- Its module name is not a valid version 1 Python name, for example `café`.
- It is a relative import that goes above the top package.

The command also writes each gap and its relative path to stderr.
The checker applies the size limits of the report format.

The report cannot show these uses:

- Calls to `importlib.import_module` or `__import__`, and changes to the search path.
- An attribute of an imported package that gives access to a submodule.
- Requests to a service. An import of an HTTP library and a use of a client method are not evidence of a request.

Complete coverage applies only to import statements in the scope.
The system model declares a service link, and the check shows it separately from imports.

## Service operations

### Client map

The client map is one JSON document in the consumer repository.

```json
{"version": "1", "clients": [{
  "class": "shop.stock_client.StockClient",
  "service": "contracts/stock/v1",
  "methods": {"get_item": "getItem", "list_items": "listItems"}
}]}
```

| Field | Value |
| --- | --- |
| `class` | Full name of a class at the top level of a module in the `--package` package. Each class occurs once. |
| `service` | Contract reference in the system model. Several classes can have the same reference. |
| `methods` | Each method name and its `operationId`. |

All fields are mandatory, and other fields are invalid.
The body of the class must define each method in the map.
The map path must be a regular file with no symbolic links.

The producer gives an error for a repeated key, an invalid value, or a class or method that it cannot find.
Thus an incorrect name cannot give an empty list of operations.

### Uses

The producer examines each loaded attribute on a mapped client or subclass, and each attribute with a mapped method name on an unknown receiver.
It ignores special methods, for example `__init__`, data attributes, and assignment targets.
In the body of a client class, it omits only uses of that same client class, because that code implements those operations.

Jedi gives the definitions of the attribute.

| Definitions | Result |
| --- | --- |
| One mapped method | The operation of that method |
| Only names outside the client classes | No use |
| A method of the class that is not in the map | Unresolved use |
| A mapped method and a different definition | Unresolved use |
| None, because the type of the receiver is unknown | Unresolved use for each service with that method name |

A use is a call of the method or a reference to it.
Thus `load = client.get_item` is a use of `getItem`.
An import, an annotation or a new client object is not a use.

`getattr` on a client object is an unresolved use.
`getattr` with a literal method name on an unknown object is also an unresolved use.

Jedi reads only the source directories and its own stubs of the standard library.
Thus the type of an object from a different library is unknown.

An override in a subclass is a different definition.
Its body gives a use if it calls the method of the client class.

### Report fields of version 2

| Field | Value |
| --- | --- |
| `services` | Each `service` value of the client map. |
| `operations` | One entry for each use, with `service`, `site` and, for a resolved use, `operation`. |

The line and column of a site give the method name, or the start of a `getattr` call.
An unresolved use does not change the coverage, because import decisions stay valid.
The comparison gives an [`unresolved-operation`](system-boundaries.md#observed-operations) gap for it.

### Limits of the trace

The report cannot show these uses:

- `getattr` with a variable name on an object that Jedi cannot identify as a client object or subclass, for example an untyped parameter.
- Special methods of a client class, for example `__exit__` or `__call__`, invoked implicitly by syntax.
- An unannotated parameter that one call site passes as a client and another call site passes as an unknown value.
- Other indirect access, for example `operator.methodcaller` or `vars`.
- Requests without the client class.

The client check supports Python 3.11 through 3.14.
A later version gives an error with `--client-map`, because Jedi does not read its full syntax.

## Protection and verification

| Boundary and asset | Threat | Control | Verification |
| --- | --- | --- | --- |
| Checkout to producer, CI process | Source code runs during analysis | No import of a regular package, no script directory in the search path, and source directories last | Put statements with side effects in the packages, and library names in the checkout and beside the script |
| Checkout to producer, host files | A link gives access to other files | Rejection of symbolic links before the graph | Link a file and a directory |
| Checkout to report, evidence integrity | A private import has the name of a public parent | Exact detail only for a complete match | Import an absent submodule and an extension module |
| Checkout to report, coverage | Grimp ignores a file or an import statement | File and statement comparison, and an error for an unreadable directory | Add each type of ignored file and statement, and deny access to a directory |
| Environment to producer, evidence integrity | An installed copy replaces the checkout | Source directory comparison | Request a package outside the source directories |
| Checkout to log, terminal and host paths | Grimp diagnostics contain raw file names and absolute paths | No Grimp log or exception text, and ASCII escapes in diagnostics | Use a file name with a control character and a file with a syntax error |
| Checkout to uv, CI process | A configuration file in the checkout selects another package index | `--no-config` in the documented command | Run the documented command in a checkout with such a file |
| Checkout to Jedi, CI process | Jedi imports an extension module or package of the checkout | Restore `sys.path`, remove checkout modules from `sys.modules`, and use an explicit Jedi project with an empty environment search path | Add a dotted package with an extension module and an `__init__.py` that writes a file |
| Checkout to log, terminal and host paths | Jedi emits warnings with host paths | Suppress warnings during the trace and use fixed messages | Trigger a Jedi warning and check stderr |
| Host cache to Jedi, evidence integrity | An old syntax tree replaces the source | New temporary cache directory for each run | Change a file but keep its path and modification time |
| Client map to report, evidence integrity | An incorrect class or method name hides the uses | Error for each name without a definition | Use an absent class, an absent method and a repeated key |
| Checkout to report, evidence integrity | A use has an unknown or ambiguous target | Unresolved use at its site | Use `getattr`, an untyped receiver, a method outside the map and two possible classes |
| Client map to log, confidentiality | Text of the file goes to the log | Fixed messages with valid names only | Put control characters in each field |
| Package index to producer, CI process | A dependency changes | Exact dependency versions, and lock file hashes in CI | Compare the two version declarations |

A client map can connect a method to an incorrect operation.
The producer does not compare the map with the HTTP request in the method.
A review of the consumer must include the map.

A caller can supply an incorrect revision or change a checkout during analysis.
CI controls the checkouts and flags, and supplies independent expectations and bindings to the checker.

## Alternatives

- A numbered name in `source` changes the version 1 name rules. Earlier checkers then reject the report.
- A parser without Grimp duplicates module discovery and import resolution.
- A Python package adds a build and a second release. One file needs neither.
- A Go command that starts Python breaks the process rule of the [model](model.yaml).
