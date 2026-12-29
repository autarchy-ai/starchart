# Check a small Go module

In this tutorial, you will run a check that passes. Then you will change one Go file and see a finding.
In the last part, you will generate a model for a module that has code but no model.

Use a POSIX shell and [install `starchart` from the checkout](check-module.md#install-from-a-source-checkout).
This tutorial requires no GitHub token.

## Create the module

Make a temporary directory for the exercise.
Create a Go module with one package directory and one model directory.

```sh
demo_dir=$(mktemp -d) &&
    cd "$demo_dir" &&
    go mod init example.com/m &&
    mkdir -p internal/core architecture
```

After these commands succeed, create the model and the Go file.

```sh
cat > architecture/model.yaml <<'EOF'
version: 1
module: example.com/m
system:
  id: m
  name: M
  description: A system.
people: []
external_systems: []
relationships: []
containers:
  - id: app
    name: App
    technology: Go
    description: The application.
layers:
  - id: core
    directory: internal/core
    description: The core.
    uses: []
    external: []
components: []
test_modules: []
rules:
  - id: no-env
    description: The core reads no environment variable.
    scope:
      layers: [core]
      test_files: false
    forbid_symbols: [os.Getenv]
    fix: Pass the value in.
EOF
cat > internal/core/core.go <<'EOF'
package core

// Name returns the name of the core.
func Name() string { return "core" }
EOF
```

The `core` layer contains the `internal/core` package. The `no-env` rule forbids uses of `os.Getenv` in this layer.

## Run a check that passes

Run the checker from the directory with `go.mod`.

```sh
starchart
```

The checker exits with status `0` and prints this line to standard output.

```text
starchart: no findings
```

## Make the checker report a finding

Replace `internal/core/core.go` with a file that calls `os.Getenv`.

```sh
cat > internal/core/core.go <<'EOF'
package core

import "os"

// Name returns the name from the environment.
func Name() string { return os.Getenv("NAME") }
EOF
```

Run the checker again. Print its exit status.

```sh
status=0
starchart || status=$?
printf '%s\n' "$status"
```

The checker prints the file and line, the rule ID, the fix message, and the finding count to standard error.

```text
internal/core/core.go:6: no-env: use of os.Getenv breaks the rule: The core reads no environment variable.
	fix: Pass the value in.
starchart: 1 finding
```

The final command prints `1`, the exit status of `starchart`.

## Generate a model for existing code

Make a second module. Its root package imports a package in `internal/store`.

```sh
shop_dir=$(mktemp -d) &&
    cd "$shop_dir" &&
    go mod init example.com/shop &&
    mkdir -p internal/store architecture
cat > shop.go <<'EOF'
// Package shop lists the items of a shop.
package shop

import "example.com/shop/internal/store"

// Items returns the names of the items.
func Items() []string { return store.Names() }
EOF
cat > internal/store/store.go <<'EOF'
// Package store keeps the items.
package store

// Names returns the names of the items.
func Names() []string { return []string{"tea"} }
EOF
```

Show the candidates for owners.

```sh
starchart inspect -suggest | grep '^candidate'
```

```text
candidate "." null ["example.com/shop"] "root-package"
candidate "internal/store" null ["example.com/shop/internal/store"] "second-directory"
```

### Write the decisions

The file selects the two candidates and supplies the details that the code does not show.
It approves the import between the layers, but not the import between the components.

```sh
cat > decisions.yaml <<'EOF'
version: 1
system: {id: shop, name: Shop, description: Lists the items of a shop.}
containers:
  - {id: library, name: Library, technology: Go, description: The Go library.}
layers:
  - {id: root, directory: ., description: The public package.}
  - {id: store, directory: internal/store, description: Keeps the items.}
components:
  - {id: shop-api, containers: [library], description: The public package., candidate: .}
  - {id: store, containers: [library], description: Keeps the items., candidate: internal/store}
permissions:
  - {field: layers.uses, id: root, value: store}
EOF
```

Generate the model and the list of open choices.

```sh
starchart inspect -generate decisions.yaml > architecture/model.yaml 2> review.txt
cat review.txt
```

The last two lines of the list show the permission that you did not approve and the import that needs it.

```text
proposal "components.depends_on" "shop-api" "store"
  import "example.com/shop/internal/store" at "shop.go":4
```

### Check the generated model

The model is valid without changes.

```sh
starchart -code=false
```

```text
starchart: no findings
```

The full check reports the same import.

```sh
starchart || printf '%s\n' "$?"
```

```text
shop.go:4: component-dependency: component "shop-api" imports "example.com/shop/internal/store" of component "store", but the model does not list that dependency
	fix: Use a component that "shop-api" depends on, or add the dependency in a design step.
starchart: 1 finding
1
```

### Approve the permission

Add only this permission to the end of the decisions. Then generate the model again.

```sh
cat >> decisions.yaml <<'EOF'
  - {field: components.depends_on, id: shop-api, value: store}
EOF
starchart inspect -generate decisions.yaml > architecture/model.yaml 2> review.txt
starchart
```

```text
starchart: no findings
```

### Extend the model

Add a command to the module.

```sh
mkdir -p cmd/shop
cat > cmd/shop/main.go <<'EOF'
// Command shop prints the items.
package main

import (
	"fmt"

	"example.com/shop"
)

func main() { fmt.Println(shop.Items()) }
EOF
```

Write only the new decisions.

```sh
cat > more.yaml <<'EOF'
version: 1
containers:
  - {id: program, name: Program, technology: Go, description: The shop command.}
layers:
  - {id: command, directory: cmd/shop, description: Prints the items.}
components:
  - {id: command, containers: [program], description: Prints the items., candidate: cmd/shop}
permissions:
  - {field: layers.uses, id: command, value: root}
  - {field: components.depends_on, id: command, value: shop-api}
EOF
```

Generate the result in a new file. The shell empties the target file before the command reads the existing model.

```sh
starchart inspect -generate more.yaml -model architecture/model.yaml > next.yaml 2> review.txt &&
    mv next.yaml architecture/model.yaml
starchart
```

The model keeps its existing entries, and the check passes.

```text
starchart: no findings
```

### See a conflict

Run the last decisions again. The model already has their entries.

```sh
starchart inspect -generate more.yaml -model architecture/model.yaml > next.yaml ||
    printf '%s\n' "$?"
```

The command prints the conflicts, writes no model and gives the status `1`.

To check your own module, see the [task guide](check-module.md).
