# Inputs and trust boundaries of the module check

This design describes the ordinary check, which is `starchart` without a subcommand.
The [architecture model](model.yaml) names the user, the checker and the Go command.
The [command reference](../docs/model.md#command) gives the flags and all exit statuses.

Related designs describe the other boundaries:

- [Decision 0005](../docs/decisions/0005-design-number-reservations.md#data-flow) describes the reservation tags and the token of `starchart reserve`. Decision [0020](../docs/decisions/0020-issue-numbers-as-design-numbers.md) keeps that mechanism. The ordinary check reads no token.
- [Path, call and method rules](architecture-policy.md#data-flow) describes the additional load for one active build.
- [Exported APIs](exported-api.md#data-flow) describes the loads for the declared build configurations.

## Data flow

```mermaid
flowchart LR
    User([Developer or CI])
    subgraph Files["File boundary"]
        Current[(Model and design records)]
        Base[(Base model, base record list and reservations file)]
        Source[(go.mod, go.work and Go source)]
    end
    subgraph Process["Starchart process"]
        Validate([Check model and records])
        Load([Package loader])
        Compare([Compare code with model])
        Report([Sort and print])
        Validate -->|Valid model| Compare
        Validate -->|Findings or error| Report
        Load -->|Packages and unread paths| Compare
        Load -->|Error| Report
        Compare -->|Findings| Report
    end
    subgraph Toolchain["Go toolchain boundary"]
        Go[Go command or package driver]
        Cache[(Go caches)]
    end
    Services[Module proxy, checksum database and source hosts]
    User -->|Flags| Validate
    User -->|Go environment| Load
    Current -->|YAML and Markdown| Validate
    Base -->|Files that the caller prepares| Validate
    Source -->|Module path, file names and Go source| Load
    Source -->|Build inputs| Go
    Load -->|Package patterns and target| Go
    Go -->|Package metadata and file lists| Load
    Cache -->|Modules and build data| Go
    Cache -->|Export data of dependencies| Load
    Go -->|Downloads and build data| Cache
    Go -->|Requests| Services
    Services -->|Modules, checksums and toolchains| Go
    Report -->|Standard streams and exit status| User
```

In this check, Starchart writes no project files and makes no network requests. The Go command can do both.

In this repository, the model rule `no-file-changes` prohibits the standard library functions and methods that change files.
[Design 0158](designs/0158-no-file-changes.md) gives the limits of this rule.

## Inputs

| Input | Source | What the caller must trust |
| --- | --- | --- |
| Model and design records | `-model` and `-designs`, below the module root | The check follows symbolic links, so a link can select a file outside the module. |
| Interface files | `api` in the directory of the model | The same as for the model. A change to a file accepts an API change, so review must include these files. |
| Base model and base record list | `-base-model` and `-base-designs`, at any path | The files must come from the correct base revision. The checker does not read Git. |
| Reservation tags | `-reservations`, at any path | The caller must fetch the tags from the correct remote. |
| Module files and source | The working directory | `go.mod` must be in this directory. The check rejects loaded source that a link puts outside the module. |
| Go environment | The process, the user's Go settings and the Go installation | These settings select the Go command, target, tags, workspace and dependency services. |

## Dependency resolution

The Go command resolves dependencies from `go.mod`, `go.sum`, an active `go.work` file, a `vendor` directory and the module cache.
Settings such as `GOPROXY`, `GOSUMDB`, `GOTOOLCHAIN`, `GOWORK` and `GOFLAGS` control this work.
The checker keeps these settings, but it rejects a source overlay in `GOFLAGS`.

If the Go command cannot get the [toolchain that the module selects](inspection.md#toolchain-selection), the check stops with a fixed message.

For the ordinary load, `GOPACKAGESDRIVER` or a `gopackagesdriver` program in `PATH` can replace the Go command.

The caller must trust that program. Set `GOPACKAGESDRIVER=off` to prevent its use.
The load for path, call and method rules and the loads for exported APIs always set this value.

## Target selection

The first load uses the target and tags of the Go environment, with test files.
The [code checks](../docs/model.md#code-checks) describe the additional loads for files that this target excludes.

Those loads change only `GOOS`, `GOARCH` and `CGO_ENABLED`. They do not try other build tags.

The path, call and method rules use only the active target.
The comparison of exported APIs uses only the [declared configurations](exported-api.md#configurations).
[Check each target](../docs/check-module.md#check-each-target) gives the commands for more targets.

## Root package ownership

A version 2 model can give the package at the module root to a layer with the directory `.`.
[Decision 0023](../docs/decisions/0023-root-package-ownership.md) gives the format and the reasons.

`model.LayerOf` finds the layer of a package for each check and report.
The checker, the component reports and the trials use one lookup for the component of a package.
Thus all commands apply the same rule, and the data flow stays the same.

The protected asset is the correct owner of each package.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Model file: the root layer takes a child directory | The directory `.` matches only the root package | A child package without a layer gives a `layer` finding |
| Model file: `example.com/m/...` takes packages in other layers | The pattern is not in exactly one layer | The model check gives a finding before the package load |
| Model file: two owners claim the root package | The overlap checks apply to layers and to components | Each duplicate gives a `model` finding |
| Model file: a different text form selects the root or a parent directory | The schema accepts only the exact value `.` | The values `./`, `..`, `./api` and `/` give schema findings |
| Model file: a version 1 model gets a new meaning | The version 1 schema stays unchanged | A version 1 model with `.` gives a schema finding |
| Source: a nested module looks like a child package | The inventory contains only the active module | A nested module gives no package and no finding |

The maintainer can still select an incorrect owner or permit too many dependencies.
A review of the model and its design record must find such an error.

## Unused dependencies

The comparison also reports each `depends_on` and `external` entry without a use in the loaded files.
[Decision 0022](../docs/decisions/0022-unused-dependencies.md) gives the reasons.

The comparison uses the packages, imports and unread paths that the package loader supplies. It needs no other load, input or process.

The protected asset is the agreement between the model and the code.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Model file: an entry permits more than the design needs | Each entry must have a use | An unused component and an unused external path each give a finding with status `1` |
| Package loader: one target hides the only use | The files of all loads count | A use for a different port gives no finding |
| Package loader: an unread file hides the only use | The comparison omits these findings and keeps the `unread-path` finding | An unread file gives status `1` and no `unused-dependency` finding |
| Source: a test import makes a component dependency look necessary | Test files do not count for `depends_on` | An entry that only test files use gives a finding |
| Source: a nested module makes an external entry look necessary | The match stops at the module boundary, as for permissions | An import from a nested module gives a finding for the parent entry |
| Source: an import looks like a use because only its path matches | The module of the import decides if it is internal or external | A nested module import is no use of a component. An internal import is no use of an external entry |

Test files need no `depends_on` entry. The `uses` list of the layer still limits their imports.

An import that has no purpose, for example a blank import, still counts as a use. Review of the source is the control.

## Errors and incomplete coverage

| Condition | Result |
| --- | --- |
| The check cannot read an input file | One error on standard error and status `1`. The check prints no findings, also when it found some before the error. |
| A model or the reservations file has a syntax error | The same as above. |
| The base model breaks the schema, or a package load fails | The same as above. |
| The model has a finding | Findings on standard error and status `1`. The check does not load the code. |
| A design record has a defect, for example incorrect front matter | A finding and status `1`. The check continues with the code. |
| A Go file exists that no load reads, or the check cannot list a directory | An `unread-path` finding and status `1`. |
| A `depends_on` or `external` entry has no use in the code | An `unused-dependency` finding and status `1`. |
| The module has no Go files | No packages to check. Component packages, `depends_on` entries and `external` entries in the model still give findings. |
| The build for path, call and method rules is incomplete | An error and status `1`. |
| An interface file is malformed, or a load for a declared configuration fails | An error and status `1`. |
| A call path rule reaches a call without a known target | A separate list on standard error. Status stays `0` by default, or `1` with `-fail-on-unresolved`. |
| The check is complete and has no findings | `starchart: no findings` on standard output and status `0`. |

These limits give no finding and no message:

- `-code=false` skips all code checks.
- A `-designs` directory that does not exist counts as a directory with no records.
- Without `api_configurations` in the model, the check does not compare exported APIs.
- Without the base flags, the check does not compare the model with a base revision.
- Without `-reservations`, the check does not compare record numbers with issues or tags.
- The check skips `vendor` and `testdata` directories, nested modules, and names that start with `.` or `_`.
- The check does not follow a symbolic link to a directory of Go source.
- The check does not examine files that are not Go files, for example assembly files.
- The path, call and method rules do not examine other targets.
- The call path rules do not examine calls that a dependency, reflection or assembly makes.

Thus status `0` applies only to the selected flags and Go environment.

## Assumptions for local runs

- The developer trusts the module, its dependencies and the Go installation. The Go command can run build tools with the permissions of the developer.
- The files do not change during the check, because the check can load them more than once.
- The user's Go settings, a parent `go.work` file and the module cache can make a result different from the CI result.
- In this repository, `make arch` fetches the reservation tags. It compares with a base revision only when `BASE_REV` names a revision that contains the model.

## Assumptions for CI runs

- The job supplies the base files and the reservations file. An incorrect base revision can hide a structural change.
- The job selects each target that the path, call and method rules must protect.
- A job for code that is not trusted needs isolation, no credentials and limited network access. The [inspection controls](inspection.md#data-flow-and-protection) give the reasons.
- A pull request can change the model, the `Makefile` and the workflow that check it. Review of these files is a necessary control.

In this repository, the `Check` job gets the full Git history and sets `BASE_REV` to the base commit of the pull request.
For a push, a manual run or a promotion from `dev` to `main`, it compares the commit with itself.

The job also runs `make metrics`, which reports the changed component dependencies.
[Decision 0021](../docs/decisions/0021-starchart-in-this-repository.md) gives its data flow and its effect on the build.

The job does not keep the checkout credentials.
