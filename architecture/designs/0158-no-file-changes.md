---
design: 158
issue: 158
title: Prohibit file changes in the checker
---

# Design 0158: Prohibit file changes in the checker

## Problem

The checker reads files and writes only to its standard streams.
The model does not state this limit, so no check finds a new file write.

A version 1 rule can prohibit functions such as `os.WriteFile`.
It cannot prohibit the methods of `os.Root`, and the checker uses this type to read files.

## Design

Change the model to version 2.
Add the rule `no-file-changes` for the production files of each layer.

The rule prohibits the functions of the `os` package that create, change or delete files.
It prohibits the methods of `os.Root` with the same effect, and `Chmod`, `Chown` and `Truncate` of `os.File`.

It also prohibits `os.NewFile` and the packages `io/ioutil` and `syscall`.
Other changes through `os.File` need a file that these functions or methods open for writing.

The rule does not find a call through an interface, a write in a dependency or a write by the Go command.

Test files stay outside the rule, because tests create fixtures.
The layers, components and permissions do not change.

All production files are in the build for Linux on AMD64, which CI checks.
A file for another target needs one more check, because method rules examine only the active build.

## Alternatives

- Prohibit only the functions in version 1. A write through `os.Root` then gives no finding.
- Use `forbidigo` in the lint configuration. The architecture limit is then outside the model.
- Add a path rule. The [decision](../../docs/decisions/0021-starchart-in-this-repository.md#method-and-path-rules) gives the reason against it.
