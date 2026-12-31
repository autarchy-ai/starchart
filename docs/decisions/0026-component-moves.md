# 0026: Propose component moves from observed imports

Date: 2026-12-31.

Decision for [issue #212](https://github.com/autarchy-ai/starchart/issues/212).
This record extends [0015](0015-refactoring.md).
See the [detailed design](../../architecture/component-moves.md).

## Context

A trial compares the current model with a second model.
The maintainer must select a move and write that model before the first comparison.

The component report already shows the connected package groups of each component.
It does not show which other component can own a group.

## Decision

Add the query `starchart inspect -components -propose ID [-select MOVE]`.

Without `-select`, the command evaluates each move of one package or one connected group to each other component.
It uses one production build and the comparison of the trial.

With `-select`, the command writes the model with that move to standard output.
The maintainer examines this model with the existing trial and the ordinary check.

### Permissions

A move changes only the `packages` lists of two components. All permissions stay the same.
The report lists each additional permission that the move needs, with its import sites.

### Useful moves

A move is useful when these conditions are true:

- It removes or divides a cycle, or removes a component finding.
- It causes no new cycle, no larger cycle and no new finding.
- It needs no additional permission.
- No moved package loses a model rule that applied to it.

The report also shows the other moves, because their evidence explains why they are not useful.
The report can show that no move is useful.

A smaller number of neighbors does not make a move useful.
A move into a neighbor component usually gives this result, and it does not show a common purpose.

### Rejected moves

The command rejects a move that contradicts a layer or that leaves the component without a package.
It gives the reason for each rejected move.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| Evaluate all sets of packages | The number of sets increases exponentially, and most sets divide connected packages. |
| Give each move one score | A score hides the tradeoff between a removed cycle and a new violation. |
| Add the necessary permissions to the proposed model | A wider policy can then look like an improvement. |
| Write a patch | A patch needs a diff implementation. The maintainer can compare the two model files with standard tools. |
| Write the model file | The rule `no-file-changes` of the [model](../../architecture/model.yaml) prohibits file changes. |
| Add moves to `-suggest` | That report describes a module without a complete model, and it does not check permissions. |

## Consequences

A move of some packages of a `/...` pattern replaces the pattern with exact paths.
A later package below that path then needs an explicit owner.

The command does not propose a new component, because it cannot know the ID, purpose or containers of that component.
