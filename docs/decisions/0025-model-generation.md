# 0025: Generate a model from explicit decisions

Date: 2026-12-29.

Decision for [issue #204](https://github.com/autarchy-ai/starchart/issues/204).
This record extends [0012](0012-architecture-discovery.md).
See the [detailed design](../../architecture/model-generation.md).

## Context

`starchart inspect -suggest` shows candidate owners and import groups.
The maintainer must then copy the candidates and write the model by hand.

A generator cannot know the system context, the containers or the purpose of a layer.
It also cannot know which observed imports agree with the intended architecture.

## Decision

Add the query `starchart inspect -generate FILE [-model path]`.
`FILE` contains the decisions of the maintainer.
The decisions select candidates, supply the missing details and approve permissions.

The command writes the model to standard output.
It writes the withheld permissions and the unresolved choices to standard error.
It changes no file, as the rule `no-file-changes` of the [model](../../architecture/model.yaml) requires.

### Permissions

An observed import gives a proposal and never a permission.
The model gets a permission only when the decisions contain its field, its ID and its value.

A withheld permission stays out of the model, and the list shows its import sites.
The ordinary check then reports the same import.

An approval without an import that needs it is an error.
Thus an incorrect approval cannot stay unnoticed.

### Existing models

With `-model`, the decisions can only add entries to the model.
The existing values and comments stay in the result.
A decision that contradicts an existing entry stops the command, and it writes no model.

### Evidence

The list uses the evidence and the import checks of the ordinary check.
A second implementation of the permission rules can give a different answer.

## Alternatives

| Option | Reason it was not selected |
| --- | --- |
| Write the model file | The command can then replace a reviewed model. The model of this repository prohibits file changes. |
| Approve all observed imports | The current structure then becomes policy without a review. |
| Put the withheld permissions in the model as comments | The list is then not separate from the model. |
| Ask questions in the terminal | CI and agents cannot repeat the answers. |
| One flag for each decision | The system details and the descriptions are too long for flags. |
| Accept a partial model as the decisions | A `uses` entry in it then looks like an existing permission and not like an approval. |

## Consequences

The decisions file is a new input format with its own version.
A new model uses model version 2, because only that version can own the root package.

The YAML encoder removes blank lines and can change line breaks and indentation.
A model with YAML aliases gives an error, because an addition to a shared list changes each use of it.

The decisions cannot change or remove an existing entry.
For such a change, the maintainer edits the model.
