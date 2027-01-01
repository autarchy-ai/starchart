# 0028: Check declared service operations against a local OpenAPI contract

Date: 2026-12-31.

Decision for [issue #216](https://github.com/autarchy-ai/starchart/issues/216).
This record extends [0016](0016-system-boundaries.md).
See the [detailed design](../../architecture/system-boundaries.md#service-operations).

## Context

A service link in the system model names a contract, and the checker never opens that contract.
Thus the check cannot find an operation that the provider removed or keeps private.

The version 1 model and its result have closed shapes.
Existing models and result readers must continue to work.

## Decision

### Model version 2

Add system model version 2.
A service interface can list the `operations` that the provider exposes.
A link in `services` to that interface lists the `operations` that the consumer requires.

An entry in `permissions` lets the consumer use the exposed operations.
Thus the three declarations stay separate, as they do for imports.

| Declaration | Owner | Location |
| --- | --- | --- |
| Exposed operation | Provider | `interfaces[].operations` |
| Required operation | Consumer | `services[].operations` |
| Permission | System owner | `permissions[]` |

An operation in the contract that the interface does not list is private.
The `operationId` of the contract identifies an operation.

A service interface without `operations` stays an opaque link that states intent only.

### Contract input

CI gives each contract with `-contract REFERENCE=FILE`.
The file is one self-contained OpenAPI 3.0 or 3.1 document below the working directory.
The checker refuses each `$ref` to a different document and never opens a link.

The SHA-256 digest of the file bytes identifies the contract revision.
The result gives this digest with the consumer and provider revisions.

### OpenAPI reader

Use [`kin-openapi`](https://github.com/getkin/kin-openapi) version 0.154.0.

- It has the MIT license, frequent releases and support for OpenAPI 3.0 and 3.1.
- Its loader [refuses external references](https://pkg.go.dev/github.com/getkin/kin-openapi/openapi3#Loader) by default, with a typed error.
- It validates the document and gives a typed error for a duplicate `operationId`.
- It uses the JSON Schema validator that Starchart already has.
- It adds three indirect modules and approximately 1 MB to the command.

The library has no limit for the time to resolve references.
A document of 2 KB can take more than 2 seconds, and each more level of references doubles this time.

Thus Starchart stops after 10 seconds for all contracts.

Versions before 0.149.0 have [known defects](https://pkg.go.dev/vuln/GO-2026-6785) that stop the process on hostile schemas.
`make security` examines the version that the module uses.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| Add the fields to model version 1 | One version then has two shapes, and an older checker rejects some version 1 models. |
| Add a separate list of required operations | Each consumer then declares the same link two times. |
| Mark private operations in the contract | The contract then needs an extension that only Starchart reads. |
| Use `info.version` as the revision | An author can change the contract and keep this value. |
| Resolve references to other local files | The checker then opens files that CI did not name. |
| [`libopenapi`](https://github.com/pb33f/libopenapi) | It needs a second module for document validation and adds its own YAML library. |
| [`speakeasy-api/openapi`](https://github.com/speakeasy-api/openapi) | It adds more modules, and this check needs none of its other functions. |

## Consequences

A provider with several contract files must bundle them before the check.
An operation without an `operationId` cannot be a declared operation.
OpenAPI 2.0 and 3.2 contracts give an `unsupported-version` gap.

The library rejects `components.pathItems` of OpenAPI 3.1, so a contract with this field is invalid.

A link without `operations` stays opaque, so a provider can add `operations` before its consumers do.

The check compares declarations only.
It does not show that source code calls an operation, or that a request occurs.
It does not compare parameters or schemas.
