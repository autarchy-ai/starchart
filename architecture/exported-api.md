# Exported APIs and declared interfaces

[Decision 0021](../docs/decisions/0021-declared-go-interfaces.md) gives the reasons for this check.
The [module check design](module-check.md) describes the other inputs and loads of the ordinary check.

## Components

The [architecture model](model.yaml) needs no new component, dependency or permission.

| Component | Responsibility |
| --- | --- |
| `schema` | Constrains `api_configurations` in model version 2. |
| `model` | Decodes the configurations, requires unique IDs and compares them between two models. |
| `code` | Loads each configuration, renders the interfaces, reads the declared text and compares the two. |
| `command` | Gives the module file system to the check and prints the actual interfaces. |

`code.CheckAPI` returns findings or an error.
`code.InspectAPI` returns the text for one configuration.
Both functions use the same load and the same renderer, so the printed text and the compared text cannot differ.

## Data flow

```mermaid
flowchart LR
    User([Developer or CI])
    subgraph Files["File boundary"]
        Model[(Model)]
        Declared[(Interface files)]
        Source[(Module source)]
    end
    subgraph Process["Starchart process"]
        Validate([Validate model])
        Load([Load one configuration])
        Render([Render exported API])
        Compare([Compare interfaces])
        Report([Sort and print])
        Validate -->|Configurations| Load
        Load -->|Typed packages| Render
        Load -->|Error| Report
        Render -->|Actual interfaces| Compare
        Render -->|Text for inspect -api| Report
        Compare -->|Findings| Report
    end
    subgraph Toolchain["Go toolchain boundary"]
        Go[Go command]
    end
    User -->|Flags| Validate
    Model -->|YAML| Validate
    Declared -->|Declared interfaces| Compare
    Source -->|Go files| Load
    Source -->|Build inputs| Go
    Load -->|Fixed pattern, target and tags| Go
    Go -->|Package metadata and export data| Load
    Report -->|Standard streams and exit status| User
```

No data flows from the process to the file boundary.

## Configurations

```yaml
api_configurations:
  - id: linux-amd64
    goos: linux
    goarch: amd64
    tags: [integration]
```

The list must have one or more entries.
The `tags` field is optional.

Each load uses the pattern `./...` without tests.
It sets `GOOS`, `GOARCH`, `CGO_ENABLED=0` and `GOPACKAGESDRIVER=off`.
It always gives the `-tags` flag, also for an empty list, so the tags of `GOFLAGS` do not apply.

The other Go settings of the caller still apply, for example `GOWORK` and `GOAMD64`.

## Interface format

The file for a configuration is `api/ID.txt` in the directory of the model.
The ID pattern permits no path separator.

```text
package example.com/m/api
name api
const Limit untyped int = 10
func Open(dir string) (*handle, error)
method (*handle) Close() error
type Options struct{Name string "json:\"name\""}
type handle struct{}
```

A `package` line starts the interface of one package.
The other lines follow in byte order, and packages follow in path order.
The comparison ignores the order of lines in a package.

| Line | Content |
| --- | --- |
| `name` | The package name. Thus a package with no exported declaration also has an interface. |
| `const` | The type and the exact value. |
| `var`, `func` | The type or the signature with its parameter names. |
| `type` | The type parameters and the underlying type, or the target of an alias. |
| `field` | An exported field that an embedded type supplies, with its tag. |
| `method` | A method in the method set of the type or of its pointer. Promoted methods are included. |

`go/types` formats each type.
A type from a different package has its full import path.

These rules separate the exported API from the private implementation:

- A struct shows only its exported fields. This rule also applies to a struct type without a name.
- A struct type without a name also shows the private types that it embeds, because it has no `field` and `method` lines.
- An interface shows its exported methods, with the methods of embedded interfaces. The method `_()` shows that it also has private methods.
- A private alias does not occur. The interface shows the type that it names.
- A private type of the package has lines only when a line of the interface uses it. Callers can use its exported members.
- The type parameters of a receiver have the names from the type declaration.

The first private method of an interface prevents its implementation in other packages, so `_()` is part of the interface.

A private field can also have an effect on other packages.
For example, the first private field of a struct prevents a literal without field names.
The interface does not show this effect, because a private field is part of the implementation.

## Comparison

| Condition | Result |
| --- | --- |
| A line is only in the actual interface or only in the declared interface | One finding for each line |
| The configuration builds a package that the file does not declare | One finding for the package |
| The file does not exist | The same finding for each package that the configuration builds |
| The file declares a package that the configuration does not build | One finding for the package |
| A line comes before the first `package` line, or a package occurs two times | An error |
| The file cannot be read, a load fails, or a configuration builds no package | An error that names the configuration |

Each finding has the rule `exported-api` and names the package and the configuration.
Its location is the interface file.

The fix gives the `inspect -api` command with the model path and tells the user to correct the code or the declared interface.
An error stops the check with status `1` and no findings.

The Go load gives an error for an unknown architecture.
It gives no error and no packages for an unknown operating system or an unsupported pair.
Thus a configuration that builds no package must be an error.

## Actual interface

`starchart inspect -api ID [-model path]` prints the complete file content for one configuration.
The default model is `architecture/model.yaml`.
The query accepts no other query, `-tests` or `-json`.

An unknown ID gives a fixed error and status `1`.

## Protection and verification

The assets are the declared interfaces, the result of the check and the environment of the caller.

| Boundary and threat | Control | Verification |
| --- | --- | --- |
| Model to toolchain: a value adds a flag, a tag or an environment entry. | Closed schema with patterns for `goos`, `goarch` and tags. Each value is a part of one argument or entry. | Try a comma, a space, a quotation mark and a leading hyphen in each field. |
| Model to files: an ID selects a file in a different directory. | The ID pattern permits only lowercase letters, digits and hyphens. | Try `../x` as an ID. |
| Environment to load: `GOFLAGS` or a package driver changes the build. | The load sets the target, tags and driver. It rejects a source overlay. | Set different tags in `GOFLAGS` and compare the output. |
| Model to load: an incorrect target gives an empty build that passes. | A configuration that builds no package gives an error. | Use an unknown operating system, an unknown architecture and an unsupported pair, each together with a correct configuration. |
| Source to load: a link supplies source from outside the module. | Check the physical path of each file. | Link a source file to a different directory. |
| Files to comparison: missing text hides an API change. | A missing file or package gives a finding. Malformed text gives an error with only the line number. | Remove the file and one package. Use malformed text. |
| Source to output: a tag or a constant adds a line or a control character. | `go/types` and `go/constant` quote each string. The command filters findings. | Use a line feed in a tag and in a constant. |
| Process to files: the command accepts its own output. | Starchart has no write operation for interface files. | Compare the file bytes before and after both commands. |

These risks remain:

- A pull request can change the code and the interface file together. Review of the file is the necessary control.
- The check follows a symbolic link to an interface file, as it does for the model.
- A caller must protect the output, because it contains private type names and constant values.

## Limits

- The check does not show that a private field changes the effect of `==` or of a literal without field names.
- Settings of the caller, such as `GOAMD64` and `GOEXPERIMENT`, can add build tags. Set them to the same values for each check.
- An update of the Go toolchain or a dependency can change promoted members, and thus the interface.
- The `inspect -api` query accepts only the [model paths](../docs/model.md#inspection) of the other queries, and no symbolic link.
- The check compares only the declared configurations. The exported API of a file that none of them builds has no comparison.
- The loads disable cgo. A file that needs cgo has no comparison.
- The load for imports does not use the declared tags. A file that needs a tag also needs that tag in `GOFLAGS`, or it gives an `unread-path` finding. No value of `GOFLAGS` is correct for two files that need opposite values of one tag.
- The check does not decide if a change is compatible.
