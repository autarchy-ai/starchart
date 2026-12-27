# 0021: Compare exported Go APIs with declared interfaces

Date: 2026-12-27. Decision for [issue 192](https://github.com/autarchy-ai/starchart/issues/192). See the [detailed design](../../architecture/exported-api.md).

## Context

A project must review a change to the exported API of its packages.
The ordinary check gave no finding for a new exported function.

The API of a package can be different in each Go build.
Thus one declared interface must apply to one build configuration.

## Decision

Model version 2 gets the optional list `api_configurations`.
Each entry has an ID, an operating system, an architecture and optional build tags.

The file `api/ID.txt` in the directory of the model declares the interfaces of all packages for one configuration.
The ordinary check loads each configuration and compares each package with that file.

`starchart inspect -api ID` prints the actual interfaces in the format of the file.
Starchart never writes the file.

### Models without configurations

A model without `api_configurations` declares no build configuration.
The check does no additional load for it and gives the same result as before.
A package without a declared interface gives a finding only when the model declares a configuration.

This rule keeps each current model valid.
A project selects the comparison when it adds its first configuration.

### Model version

[Decision 0001](0001-one-model-for-structure-and-checks.md#consequences) requires a new version for a format change.
No release contains model version 2, so the new field becomes part of that version.
Version 1 stays unchanged and rejects the field.

### Design records

The structural comparison includes each configuration, because its removal removes a check.
A change to an interface file is not a structural change of the model.
The diff of that file shows the API change for review.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| Interfaces in the YAML model | Go declarations need quotation marks in YAML. Large interfaces hide the structure of the model. |
| One interface file for each package and configuration | It needs more files and paths. One file is the exact output of one command. |
| [`apidiff`](https://pkg.go.dev/golang.org/x/exp/apidiff) | It compares two typed packages. The declared side is then compiled export data, which a person cannot review. |
| The `cmd/api` program of Go | It is a test of the Go repository, so another module cannot import it. |
| Only the active build | The result then depends on the environment of the caller and not on the declared configurations. |

## Consequences

Starchart renders types with `go/types`.
It needs custom code only to omit private members and to find private types that the API uses.

A private field is not part of the interface, also when it has an effect on other packages.
This rule lets each change of the private implementation pass.

The check compares only the declared configurations.
A file that none of them builds has no comparison, so a private file for a different target gives no finding.

A parameter name is part of the declared signature, so a new name gives a finding.
Each configuration adds one package load to the check.
