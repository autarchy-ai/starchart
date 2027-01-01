# 0029: Trace Python client calls to service operations

Date: 2027-01-01.

Decision for [issue #217](https://github.com/autarchy-ai/starchart/issues/217).
This record extends [0016](0016-system-boundaries.md) and [0028](0028-service-operation-contracts.md).
See the [producer design](../../architecture/python-producer.md#service-operations) and the [comparison design](../../architecture/system-boundaries.md#observed-operations).

## Context

The system check compares declared operations with a contract.
It has no evidence of the operations that the Python source uses.
An import of an HTTP library does not identify a service or an operation.

## Decision

### Client pattern

Support one pattern: a Python class in the consumer package with one method for each operation.
A client map in the consumer repository connects each mapped method to an `operationId` of a service contract.

The producer reports each use of a mapped method that it can identify.
If it cannot identify the operation, it reports an unresolved use.

### Evidence

Add import report version 2 with the lists `services` and `operations`.
The producer writes version 2 only when the caller gives a client map.
Version 1 reports and their results do not change.

### Comparison

The checker applies the rules of decision 0028 to each observed operation.
It also denies an operation that the service link of the consumer does not declare.
An unresolved use is a gap, and a gap prevents success.

Observed operations stay separate from declared requirements.
Neither list shows a request.

### Type inference

Use [Jedi](https://jedi.readthedocs.io/en/latest/docs/api.html) version 0.20.2.

- `Script.goto` and `Script.infer` are documented functions for static analysis.
- It follows aliases, annotations, attributes, inheritance and imports between modules.
- It has the MIT license. It has one dependency, Parso, which has the same license.

Jedi can import a compiled module from the Python search path or a parent package in `sys.modules`.
Thus the producer removes checkout directories from `sys.path` and checkout modules from `sys.modules` before the trace.
It also gives Jedi an explicit project with `smart_sys_path=False` and an environment with an empty search path.

Jedi 0.20.2 reads source with the Python 3.14 grammar or an older one.
Thus the producer rejects a client map on a newer Python version.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| Compare URLs and HTTP methods with the contract | Clients build URLs from variables, so most calls stay unresolved. |
| Resolve names with the `ast` module only | Starchart must then contain its own type inference. |
| mypy | The documented `mypy.api` gives messages and no types of expressions. |
| Put the client map in the system model | The system owner must then maintain the Python names of each consumer. |
| Add the lists to report version 1 | An absent list then does not show if the producer examined the source. |

## Consequences

A consumer must use a client class and maintain its client map.
An incorrect map gives incorrect operations, so a review of the consumer must include the map.

A receiver without a known type gives a gap if its method name occurs in a mapped class.
The consumer can correct this gap with a type that the producer can read.
