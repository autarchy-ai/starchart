# 0021: Use Starchart capabilities in this repository

Date: 2026-12-27. Decision for [issue #158](https://github.com/autarchy-ai/starchart/issues/158).

## Context

The self-check of this repository uses a version 1 model and the ordinary check only.
Starchart also has path and method rules, component metrics, trials, change impact, local views and system checks.

## Decision

| Capability | Use | Effect on the build |
| --- | --- | --- |
| Method rules | `make arch`, with the rule `no-file-changes` in the [model](../../architecture/model.yaml) | A finding fails the build. |
| Path rules | Not used | None |
| Component metrics and cycle comparison | `make metrics`, also in `make ci-check` and CI | Reports only. An unknown base revision or an incomplete report fails the build. |
| Refactoring evaluation | Contributor command | None |
| Change impact | `make impact` | None. CI always runs all tests. |
| HTML and JSON views | `make views` | None. The files stay in `.cache`. |
| System check | Not used | None |

### Method and path rules

The documents of the checker state that it writes no files.
The code reads files through `os.Root`, which also has methods that change files.

A version 1 model accepts a call of `os.Root.WriteFile`. A version 2 method rule finds it.
[Design 0158](../../architecture/designs/0158-no-file-changes.md) gives the rule.

A path rule has no boundary to protect here.
The permitted component dependencies give only three pairs with an indirect path and no direct permission.
They are `command`, `code` and `record` to `schema`, through `model`.

Each of these paths is necessary to read a model.
The direct permissions already prohibit all other paths.

### Metrics

The ordinary check already rejects a component dependency without a permission and a cycle of permissions.
Thus the metrics need no limit. They show a reviewer which edges, neighbors and return paths changed.

`make metrics` compares the working tree with the merge base of `HEAD` and `BASE_REV`.
The default of `BASE_REV` is `origin/dev`, as for `make regression`.
The current Starchart measures both builds with the same toolchain and target.

A change of the module path or of the test support makes the two reports incompatible.
The target then prints the diagnostic and the current report. Such a change must stay possible.

All other errors stop the target. The log of the CI job keeps the report.

### Impact and views

`make impact` compares two commits, so it does not include changes without a commit.
It stops when the branch has no commit after the merge base.
The views show one build and become stale after each change, so the repository does not contain them.

### System check

A trial on commit `a203834` used the Go module, `scripts` and `tests` as units.
It passed with five imports from `tests` to `scripts`. This decision does not enable the check, for these reasons:

- No import can connect the Go module and the Python code. Their connection is the JSON report format.
  `tests/test_python_system.py` already runs both commands on that format.
- `tests` is the only Python consumer, and it needs each module of `scripts`. Thus the permission must include all of `scripts`, and it prohibits nothing.
- The producer is one script in a directory without `__init__.py`, so it cannot be a unit.
  Only `tests/test_starchart_python.py` imports it.
  `tests/test_python_system.py` runs it outside the repository, where an import of repository code fails.
- All units have the same revision, so the revision checks compare equal values.

Examine this decision again when the repository gets a second Go module with source code, or a Python package that another package imports.

## Data flow

```mermaid
flowchart LR
    User([Contributor or CI])
    subgraph Local["Checkout"]
        Git[(Git objects)]
        Tree[(Working tree)]
        Cache[(.cache: base tree and reports)]
    end
    subgraph Process["Make, Starchart and Go toolchain"]
        Extract([Extract commits])
        Measure([Inspect builds])
        Compare([Compare reports])
    end
    User -->|BASE_REV| Extract
    Git -->|Commit trees| Extract
    Extract -->|Files of the commits| Cache
    Tree -->|Go source and model| Measure
    Cache -->|Go source and model| Measure
    Measure -->|Reports, snapshots and views| Cache
    Cache -->|Base and head reports| Compare
    Compare -->|Text report| User
```

| Threat | Control | Verification |
| --- | --- | --- |
| An incorrect `BASE_REV` gives a comparison with no meaning. | `git merge-base` must find a commit, or the target fails. | Make tests with an unknown revision and with a flag as the value. |
| An error in a report looks like an incompatible base. | Only the message for an incompatible base permits the current report without a comparison. | Make tests with other errors. |
| A tracked symbolic link in `.cache` moves a write out of the checkout. | Each Make target stops when Git tracks a path in `.cache`. | A Make test with tracked links. |
| Files of an earlier base change the result. | Each extracted tree has its own directory, with the commit ID as the name. A new run writes all files again. | A Make test with a partial tree. |
| A code change writes to the checkout of a user. | The rule `no-file-changes`. | A Go test with a prohibited method. |
| A person uses the impact report to omit tests. | CI does not read the report. | Review of `ci-check`. |

The targets use no credentials. Starchart inspects the base source but does not run it.
The [inspection controls](../../architecture/inspection.md#data-flow-and-protection) apply to each Go load.

## Alternatives and consequences

- A Git worktree for the base changes the Git state of the contributor. `git archive` does not.
- A limit on metrics fails useful changes and finds no prohibited dependency that the ordinary check omits.
- Generated views in the repository cause conflicts and need one more check.

`make arch` does one more Go load for the method rule.
The rule finds direct uses in this module only. It cannot find a call through an interface, or a write in a dependency or in the Go command.
