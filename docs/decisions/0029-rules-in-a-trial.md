# 0029: Apply the model rules to a trial

Date: 2027-01-01.

Decision for [issue #213](https://github.com/autarchy-ai/starchart/issues/213).
This record extends [0015](0015-refactoring.md).
See the [detailed design](../../architecture/component-trial.md).

## Context

A trial of an import removal or an ownership change listed the symbol, path, call and method rules as unevaluated.
An ownership change can remove a package from a rule or from its exception while the source stays the same.
The maintainer then saw the result only in the ordinary check, after the change of the model.

## Decision

Apply the symbol, import path, call path and method rules to both views of a trial.
Use the one production build of the trial and the rule checks of the [ordinary check](0014-architecture-policy.md).

Show these facts in separate parts of the report:

- The changed permissions and restrictions.
- The observed uses, which the source keeps in both views.
- The changed findings, which are the effect of the assumption.

An omission hides an import only from the import checks.
It removes no symbol use, no method use and no call.

A path finding with a different path to the same target is a changed finding.

List each uncertain check with its rule and its cause.
An uncertain check does not stop the trial.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| Remove the calls that the hidden import supplies | The command cannot know the source after the edit. |
| Load the build with tests | The component views use production files only. The ordinary check loads the tests. |
| Run the ordinary check with each model | It makes more loads, joins files of different ports and cannot hide an import. |
| Stop at a file without typed syntax | One cgo file then hides all other results of the trial. |

## Consequences

The trial report has version `"5"`.

A trial does not replace the ordinary check, which also reads the test files and the other ports.
The [component moves](0027-component-moves.md) keep their report and do not apply these rules.
