<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 11. A check holds what it reads

## Context

The decision
[a change runs what it affects](0009-a-change-runs-what-it-affects.md) plans by
check: a change affects a check or it doesn't, and a check that is affected runs
whole. Most checks are small, so whole is cheap. Two are not.
`golangci-lint-validate/lint` and `go-validate/test` each go through every Go
module of the workspace, 78 of them then, for any change to any Go file, and
they set how long a pull request waits: 831 s and 567 s on pull request 5.

Nothing inside a check knows the change. A check receives the whole workspace
and narrows it to what it declares, so it can't tell which of its modules a
change touched. Two ways are known to tell it:

- **Arguments from a runner outside the engine.** A runner works out the changed
  files from Git on the host and passes each tool its share, as `--files` or
  `--package-path`.
- **The engine compares the check itself.**
  [dagger/dagger#15325](https://github.com/dagger/dagger/pull/15325) proposes
  `dagger check --since=REV`. The engine makes each check's object twice,
  without the change and with it, and runs the ones that differ. A check is
  selected by what it holds: one that takes the whole workspace is selected by
  every change, and a collection's items are selected one by one.

## Decision

A check holds what it reads, and work done once per unit is a collection with
one item per unit.

- **An item's object is made from its declaration.** The source a collection's
  item reads is `directory.Resolved` of its declaration, given to the object
  that holds its check, not read from a `Workspace` the check function takes.
  Two workspaces that agree on what an item reads make the same check. A check
  that is not an item still takes the `Workspace` and resolves its declaration
  itself.
- **Per-unit work is a collection.** golangci-lint and `go test` become one item
  per Go module, keyed by the module's path (`+collection`, `+keys`, `+get`). An
  item holds its module. Of the modules of the repository its `go.mod` replaces
  by their directories, it holds the `go.mod` and `go.sum` and the packages that
  its own packages and tests import, directly or through others, since those are
  what it builds and lints against. Each item is a check of its own.
- **`reconcile plan` selects items as it selects checks**, from what each item
  holds, and lists the items it selects. A change to one Go package runs the
  items of its module and those of the modules that import it.
- **The plan selects, until the engine is measured to do it as well.** CI
  selects checks with `dagger check --since` only once it is in a release the
  workspace pins and a measurement on the same changes shows it at least as fast
  as the plan and as fine-grained, item for item (#145). `reconcile plan` keeps
  what the engine does not do either way: ordering generators for a reconcile,
  and the reconciled check. Until that measurement, the plan selects from the
  declarations, which the objects match.
- **The nightly run still runs every check and every item.**

## Alternatives

- **The scope as arguments, from a runner outside the engine.** Its best case is
  a runner outside the engine that already knows the change. `dagger check`
  passes a check no arguments, and a scope the engine cannot see means #15325
  would select every such check.
- **A base ref that the check reads**, written by CI as `refs/khres/base`, for
  the check to diff against. Its best case is that no check changes shape. A
  check that reads the history is affected by every change, under the plan and
  under #15325 alike, and it narrows itself where neither can see it.
- **One generated check function per module.** Its best case is that it needs no
  collections. It means a function per Go module for each tool, whose names
  change as modules come and go, which is what a collection's keys already do.
- **Blocking only findings on lines the change adds**, as golangci-lint's
  `--new-from-rev` does. It complements this decision rather than replacing it,
  and buys little while main lints clean. It stays open.

## Costs

- **A change to a package that most modules import still affects most items**,
  as one to the engine's `tree` does. So does a change to a shared module's
  `go.mod`, which every item that replaces the module holds.
- **What a package imports is read from its lines, not from Go.** A line that
  quotes a path of the repository's modules counts as an import, whatever build
  constraint its file has, so an item may hold a package that it doesn't build
  with. It never lacks one that it does.
- **An item is judged with its module alone.** A finding that only a whole lint
  of a dependent module would show, such as an unused export, waits for the
  nightly run, as a declaration that misses a read does under the decision
  [a change runs what it affects](0009-a-change-runs-what-it-affects.md).
- **Making a check's object reads the workspace**: discovering the modules, and
  resolving each item's source. A plan pays that for every listed check.
- **The engine selects a collection whole.** As #15325 has it, the engine
  identifies an item by its whole collection and its key, so a change to any
  item's files makes every item a different object. Until items are identified
  by what each holds, the plan narrows to items and the engine does not, and a
  collection selected by `dagger check --since` runs every item.
- **Items run in a dagger check of their own.** An item filter, such as
  `--golangci-lint-validate-go-module=<path>`, narrows the whole command, so a
  CI job runs its items apart from its other checks.
- **A collection holds its keys and one root, not each item's files.** The
  engine narrows a collection to some items by narrowing its keys alone, so a
  field beside them, read by a key's position, would hand an item another item's
  files. Each item finds its files from its key instead, by the collection's
  discovery run on the root: the discovery runs once per item.

## Evidence

Measured in CI on the pull requests that followed, by each check's own time,
against pull request 5's 831 s of lint and 567 s of tests:

- **An edit to one leaf Go module runs that module's items.** Pull request 10
  changed `cosign-validate` alone, and lint ran its one item in 111 s. Pull
  request 12 changed two leaf modules, and the tests ran their two items in 132
  s. Its lint ran whole, since it also changed `.golangci.yml`, which every item
  reads.
- **An edit to a module that most others replace runs the items that import what
  it changes.** The 44 commits before this was measured, those that left
  `.golangci.yml` alone, affect 837 items by the packages each module imports.
  They would affect 2,475 if an item held every package of the modules it
  replaces, as it did in pull request 11, whose lint ran 67 items in 680 s.
- **An edit to an engine package nearly every module builds runs each collection
  whole.** Pull request 13 changed one, and lint took 1,043 s and the tests 531
  s. Whole lint runs took 741 s to 1,043 s across these pull requests, on the
  same kind of runner.
- **`dagger check -l` lists every item the plan named**, given the same item
  filters: 1, 67 and 2 keys for pull requests 10, 11 and 12. Given a key that no
  item has, `dagger check -l` lists nothing and exits 0, but `dagger check`
  fails, finding no check to run, so a plan that named a stale key would fail
  its job.

## Revisit when

- #15325 lands, which starts the measurement; or it lands in another shape, or
  is closed, and the plan stays the selector or follows what replaces it.
- The Go SDK's collections change their pragmas or their identity rules.
- Lint findings on main become common enough that blocking only those on lines a
  change adds is worth its own decision.
