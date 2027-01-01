# Check system interface permissions

Use this procedure to compare local import reports from separate repositories.
Each module must also pass its own architecture check.

A system permission cannot change a local result.

## Prepare the inputs

1. Put the system model and reports below the working directory.
2. Define each Go module or Python import package as one unit.
3. List the exact public imports in each provider interface.
4. Add an import permission for each consumer that needs that interface.
5. Put service declarations in `services`.
6. To check the operations of a service, [declare its operations](#check-service-operations).

The [system reference](system.md) specifies the input and result formats.
The [example files](../cmd/starchart/testdata/system) contain version 1 fixtures.

`starchart system` does not make reports.
For a Go module, [make the report with `starchart inspect`](#make-a-go-import-report).
For a Python package, [create the report with the Python producer](#create-a-python-report).

CI must supply the expected revisions, build scopes and dependency bindings independently of the reports.
Use full Git object IDs from the checked source revisions.

For each dependency, include the exact selection, replacement and provider revision in its binding.
Keep the input files stable while the command runs.

## Make a Go import report

Do these steps for each Go unit in its own checkout.

1. Go to the module root.
2. Set `GOOS`, `GOARCH` and `CGO_ENABLED` for the configuration to check.
3. Write one binding for each declared unit that the module imports.
4. Run the command with the unit ID, the checkout revision and the bindings.
5. Put the output file below the working directory of the comparison.

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 starchart inspect \
  -report shop -revision aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
  -bind '{"consumer":"shop","provider":"stock","resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}' \
  > consumer.json
```

Use the same binding values for `starchart system`.
Add `-tests` to include the test files.

If a `replace` directive selects a local directory, add the provider ID to the binding.
Make sure that the directory is the checkout of that provider at the bound revision.

```json
{"consumer":"shop","provider":"stock","resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","replacement":{"local":"stock"},"revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}
```

The command can run Go build tools.
Read [safe operation](check-module.md#inspect-the-current-build) before you use it on an untrusted module.

An import without an equal binding stays in the report without a revision.
The comparison then gives `unresolved-provider` at the import site.

The report contains module paths, relative file names and unit IDs. It contains no checkout directory.

## Create a Python report

The Python producer is one script, [`starchart_python.py`](../producers/starchart_python.py).
It uses [Grimp](https://grimp.readthedocs.io/en/stable/usage.html) to read the imports of one package.
It never runs the package.

You need [uv](https://docs.astral.sh/uv/) and a Python version that supports the syntax of the source.

1. Copy the script from the Starchart release that you use.
2. Check out the consumer and each Python provider at the revisions that you want to compare.
3. Run the script one time for each Python unit:

```sh
uv run --no-config --no-build --script starchart_python.py \
  --package shop --unit shop --revision "$SHOP_REVISION" --source shop/src \
  --provider "stock=$STOCK_REVISION" --source stock/src > shop.json
```

The option `--no-config` prevents the use of uv configuration files from a checkout.

Give `--source` for each directory that contains a package.
Give `--provider` for each Python unit that the package imports.
Without it, Grimp gives only a collapsed name, and the comparison reports `insufficient-detail`.

Get the revisions from CI, not from a report.
For each imported provider, add this binding to the comparison:

```json
{"consumer":"shop","provider":"stock","resolution":{"kind":"python","package":"stock","detail":"exact","revision":"STOCK_REVISION"}}
```

The script writes each coverage gap to stderr.
An incomplete report has status 0, and the comparison then rejects it.

| Gap | Corrective action |
| --- | --- |
| `unscanned-file` | Remove the file from the package, or give it a name and location that Grimp can read. |
| `unsupported-import` | Use an ASCII module name, and keep relative imports in the top package. |

Extension modules, directories without `__init__.py` and two files with one module name also cause `unscanned-file`.

### Limits of the Python evidence

Without `--client-map`, the report shows import statements only.
Complete coverage does not include these uses:

- Dynamic imports, for example `importlib.import_module` or `__import__`.
- Access to a submodule through an attribute of an imported package.
- Requests to a service. An import of an HTTP library and a use of a client method are not evidence of a request.

Declare each service link in the system model.
To trace mapped client method uses in Python source, [give a client map](#trace-python-client-calls).

## Run the comparison

From the directory that contains the example files, run:

```sh
starchart system -model system.yaml \
  -report shop=consumer.json -report stock=provider.json \
  -expect shop=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
  -expect stock=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb \
  -bind '{"consumer":"shop","provider":"stock","resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}'
```

This run checks the revisions but not the build configurations.
To check them also, [give the expected build scopes](#check-the-build-configuration).

Add `-format json` for a machine-readable result.
Use `starchart system -help` to see the flags and exit codes.

CI must accept only a complete result with status 0.

The command reads explicit local files only.
`starchart system` does not load packages, run adapters, download contracts or read credentials.

Paths in reports and service references are data.

## Check the build configuration

Two builds of one revision can import different packages.
Thus a report can have the expected revision but not show an import of the build that you release.

1. Get the build settings of each unit from the CI configuration, not from its report.
2. Write them as the [expected build scope](system.md#expected-build-scope) of the unit.
3. Add one `-expect-scope` for each unit, including units with only services.

For a Go unit, use the Go release that CI installs, for example `go1.27.5`, as `goVersion`.
Two Go releases can select different files, because each release sets build tags such as `go1.27`.

Also use the values of `GOOS`, `GOARCH`, `CGO_ENABLED` and the `-tags` list in `GOFLAGS`.
Set `tests` to `true` only if the report command has `-tests`.

For a Python unit, use the full interpreter version and the `sys.platform` value, for example `win32` for Windows.
The Python producer always includes test modules, so set `tests` to `true`.

### Check two configurations

Make the reports and run the comparison separately for each configuration.
In this example, `GO_RELEASE` contains the Go release, and the module `shop` has builds for Linux and Windows. Only the Linux build imports `stock`.

Make one report for each target in the checkout of each unit:

```sh
for os in linux windows; do
  GOOS=$os GOARCH=amd64 CGO_ENABLED=0 starchart inspect \
    -report shop -revision "$SHOP_REVISION" -bind "$STOCK_BINDING" > "shop-$os.json"
done
```

Do the same for `stock` without `-bind`.
Put the four reports and the system model in one directory, then compare each target:

```sh
status=0
for os in linux windows; do
  scope='{"language":"go","goVersion":"'$GO_RELEASE'","goos":"'$os'","goarch":"amd64","tags":[],"cgo":false,"tests":false}'
  set --
  if [ "$os" = linux ]; then set -- -bind "$STOCK_BINDING"; fi
  starchart system -model system.yaml \
    -report "shop=shop-$os.json" -report "stock=stock-$os.json" \
    -expect "shop=$SHOP_REVISION" -expect "stock=$STOCK_REVISION" \
    -expect-scope "shop=$scope" -expect-scope "stock=$scope" "$@" || status=1
done
exit "$status"
```

Give only the bindings that the selected build uses, because an unused binding is a gap.
Accept the system only if each comparison has status 0.

If CI gives the Windows report of `shop` to the Linux comparison, the result has this gap:

```text
scope-mismatch shop: The comparison lacks valid evidence.
expected: {"language":"go","goVersion":"go1.27.5","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"tests":false}
actual: {"language":"go","goVersion":"go1.27.5","goos":"windows","goarch":"amd64","tags":[],"cgo":false,"tests":false}
fix: Create the report again with the expected build scope.
```

## Check service operations

Use an OpenAPI 3.0 or 3.1 contract to make sure that a provider offers the operations that a consumer requires.
The provider and the consumer can use different languages.

1. Change the `version` value of the system model to `"2"`.
2. In the service interface of the provider, list the public operations by `operationId`.
3. In the service link of the consumer, list the operations that the consumer requires.
4. Add a permission for the consumer and that interface.
5. Copy the contract from the provider checkout at the expected revision.
6. If the contract has more than one file, bundle it into one file.
7. Add the contract to the comparison with the `service` value as its reference.

```yaml
version: "2"
units:
  - {id: shop, repo: team/shop, language: python, root: shop}
  - {id: stock, repo: team/stock, language: go, root: example.org/stock}
interfaces:
  - {owner: stock, id: http, service: contracts/stock/v1, operations: [getItem, listItems]}
permissions:
  - {consumer: shop, provider: stock, interface: http}
services:
  - {consumer: shop, provider: stock, interface: http, operations: [getItem]}
```

```sh
starchart system -model system.yaml \
  -report shop=shop.json -report stock=stock.json \
  -expect "shop=$SHOP_REVISION" -expect "stock=$STOCK_REVISION" \
  -contract contracts/stock/v1=openapi.yaml
```

The section `Declared requirements` gives the decision for each operation.
It shows the consumer, the provider, the contract revision and the operation.

These decisions compare declarations.
They do not show that the source code calls an operation or that a request occurred.

### Trace Python client calls

Use a client map in the consumer repository to trace Python client method uses to provider operations.
The consumer must put each service client in a top-level class of its package, with one method for each operation.

1. Write a client map JSON file in the consumer repository.
2. Map each client class to its `service` reference and each public method to its `operationId`.
3. Run the Python producer with `--client-map FILE` on Python 3.11 through 3.14.
4. Run `starchart system` with the resulting version 2 report.

```json
{"version": "1", "clients": [{
  "class": "shop.stock_client.StockClient",
  "service": "contracts/stock/v1",
  "methods": {"get_item": "getItem", "list_items": "listItems"}
}]}
```

```sh
uv run --no-config --no-build --script starchart_python.py \
  --package shop --unit shop --revision "$SHOP_REVISION" \
  --source shop/src --client-map shop/client_map.json > shop.json
```

The section `Observed operations` gives the decision for each resolved method use, with its file, line, column and revisions.
An observed operation is a source use, not evidence of a network request.

If a receiver has no type annotation, or uses a pattern that static analysis cannot infer, add a type annotation for the client class.
Examples are `isinstance` narrowing, `match` class patterns, bounded type parameters and `x or StockClient()`.

The [system reference](system.md#service-operations) gives the rules, the limits and the compatibility with service links.

## Correct a failure

| Rule | Corrective action |
| --- | --- |
| `private-import` | Import an exact public name from the provider. |
| `missing-permission` | Add the specified permission after the architecture review. |
| `missing-operation` | Require an operation of the contract, or restore the operation in the provider. |
| `private-operation` | Require a public operation, or add the operation to the interface after the architecture review. |
| `undeclared-operation` | Remove the client call, or add the operation to the service link after the architecture review. |
| `unresolved-operation` | Call a mapped method on a receiver with an explicit client type annotation. |
| `unmapped-service` | Add the declared service and its client class to the client map. |
| `unknown-service` | Remove the unknown or same-unit service from the client map, or add its provider interface with `operations` to the model. |
| `missing-contract`, `unknown-contract` | Give one `-contract` for each interface with `operations`. Use its `service` value. |
| `external-reference` | Bundle the contract into one file. |
| `ambiguous-operation` | Give each operation a different `operationId`, and each path a different template. |
| `invalid-contract` | Correct the document and its local references. Move each entry of `components.pathItems` to `paths`. |
| `missing-report` | Supply a report for the named unit, including a unit with only services. |
| `missing-expectation` | Supply the independent expected revision. |
| `revision-mismatch` | Generate the report at the expected revision. |
| `missing-scope` | Supply the expected build scope of the named unit. |
| `invalid-scope` | Supply all build settings for the language of the unit. |
| `scope-mismatch` | Compare the `expected` and `actual` scopes, then create the report with the expected settings. If the actual Go scope has no `goVersion`, clear `GOROOT` or use a current Starchart release. |
| `missing-binding`, `invalid-binding` | Supply the exact selection and provider revision from CI. |
| `incomplete-coverage` | Correct the coverage gaps that the producer gives, then create the report again. |
| `insufficient-detail` | Supply a report with exact import targets. For Python, add `--provider` and import an exact submodule. |
| `unresolved-provider` | Give the exact provider selection and revision in the report. For a Go report, add the binding to `starchart inspect`. |
| `duplicate-input`, `unknown-unit` | Correct duplicate inputs or unit references. |
| `invalid-model`, `invalid-report` | Correct the input against the schema of its version. |
| `unsupported-version` | Use a version 1 or 2 report, or an OpenAPI 3.0 or 3.1 contract. |
| `input-error` | Use a readable regular file below the working directory. |
| `resource-limit` | Reduce the input size or split the comparison. |

Service declarations and required operations show intent only.
They do not prove observed service traffic or give import permission.

Reports do not authenticate producers or prove dynamic imports or API compatibility.
CI must protect producers, policy, expected scopes, bindings, contracts and checkout contents.
