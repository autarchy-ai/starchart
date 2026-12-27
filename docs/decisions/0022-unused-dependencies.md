# 0022: Report declared dependencies that the code does not use

Date: 2026-12-27.

Decision for [issue #193](https://github.com/autarchy-ai/starchart/issues/193).

## Context

A model lists the dependencies that the code can have.
The check reported an import without a permission, but it did not report a permission without an import.
Thus a model with excess permissions passed the check.

## Decision

The ordinary check reports an `unused-dependency` finding for each of these entries:

- A component in `depends_on` that no production file of the source component imports.
- An `external` entry that matches no import in the packages of its layer.

The [model reference](../model.md#unused-dependencies) gives the exact rules.

### All models

The check applies to model versions 1 and 2, and it has no setting.
The issue requires the check to fail and gives no condition.

A setting or a new model version leaves each existing model without the check.
It also adds a field to the schema that no acceptance criterion needs.

The model format does not change. Each valid model stays valid, and `-code=false` gives the same result.

### Production files

For `depends_on`, a production file is each file whose name does not end in `_test.go`.
This includes the files of test support packages, because the `component-dependency` check requires an entry for their imports.

For `external`, test files also count.
The `external-import` check requires an entry for an import in a test file, unless `test_modules` lists the module.

### Test files

The `component-dependency` check no longer applies to test files.
Before this decision, it required an entry for each import of a different component in a test file.

The new check rejects an entry that only test files use. Together, the two checks reject each such module.

The `layer-use`, `external-import` and `component-module` checks still apply to test files.
The files of test support packages still need an entry.

### Evidence

The check uses the files of all loads together, because one import on one port is a sufficient use.
Decision [0014](0014-architecture-policy.md#validation-and-enforcement) prohibits this only for import paths.

If the check cannot read a path, that path can contain the only use of an entry.
If `go.mod` states a different module, the packages have no owner in the model.

In these two conditions, the check omits the `unused-dependency` findings.
The `unread-path` or `module-path` finding still gives status `1`.

## Alternatives

- Use the component report of `starchart inspect`. It reads one port only, so a dependency of a different port gives a false finding.
- Count test files as a use of `depends_on`. This does not agree with the acceptance criterion, which names production code.
- Keep the `component-dependency` check for test files. A module with an import that only test files contain then cannot pass.

## Consequences

A module that passed the check can fail after an update of Starchart. The correction is to remove the entry.

The removal of an entry is a structural change, so with the base flags it needs a design record.

A test file can import a package of a different component in the same layer, also in an isolated layer, without a finding.
Between layers, the `uses` list is the only limit for test files.

The check does not report unused entries in `uses`, `modules`, `test_modules` or `test_support`.
