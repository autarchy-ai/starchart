---
design: 216
issue: 216
title: Read OpenAPI contracts in the model layer
---

# Design 0216: Read OpenAPI contracts in the model layer

## Problem

The system check cannot compare declared service operations with a contract.
No layer has permission to import an OpenAPI reader.

## Design

Let the `model` layer import `github.com/getkin/kin-openapi/openapi3`.
This layer already reads the other untrusted input documents of the system check.

It gives the `code` layer only a digest and a set of operation IDs.
Thus no other layer uses the types of the library.

The layers, the components and their dependencies stay the same.
The [detailed design](../system-boundaries.md#service-operations) specifies the checks.
[Decision 0027](../../docs/decisions/0027-service-operation-contracts.md) gives the reasons for the library.

## Alternatives

- Add a component for the contract reader. It then has one caller and one function, and it repeats the input error type.
- Read the contract in the `command` layer. The parser is then separate from the other input parsers and their limits.
