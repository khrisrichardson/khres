<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# rhysd/actionlint

<!-- BEGIN modules -->

| Module                | Path                               | What it is                                                                                                                |
| :-------------------- | :--------------------------------- | :------------------------------------------------------------------------------------------------------------------------ |
| `actionlint`          | [`cmd/actionlint`](cmd/actionlint) | A Dagger module for actionlint, from the Wolfi package actionlint pinned in pinned.go                                     |
| `actionlint-validate` | [`cmd/validate`](cmd/validate)     | A Dagger module that checks every workflow in .github/workflows, and the steps of every composite action, with actionlint |

<!-- END modules -->

`actionlint-validate/workflows` checks the workflows actionlint takes, the YAML
files of `.github/workflows`. Each workflow is a check of its own, keyed by its
path, which holds only the workflow and the local actions, so a caller that
checks only what a change touched selects those workflows, with
`--actionlint-validate-workflow=<path>`, and a workflow's check runs again only
when the workflow or a local action changes.

actionlint type-checks expressions, so `${{ github.evnt_name }}` fails the
check. It checks the inputs of a local action, such as
[`.github/actions/dagger`](../../../.github/actions/dagger), from its
`action.yml`, but of a remote one only when it knows it by version, so a typo in
an input of an action pinned to a commit, such as `actions/checkout`, gets
through.

actionlint also checks the shell of each `run:` step with ShellCheck, but only
when it finds `shellcheck` on its PATH, and skips that silently when it does
not. So each workflow's check puts the
[pinned ShellCheck](../../koalaman/shellcheck) there, and `rm -rf $DIR/*` in a
step fails it.

actionlint checks no step of a composite action, so
`actionlint-validate/composite-actions` gives it a workflow of one job that has
the action's steps, and places each problem where it is in the action. It
examines every `action.yml` and `action.yaml` of the workspace that runs using
`composite`, each a check of its own. An action's steps have to be a block
sequence, each step on lines of its own. The check does not find what a
workflow's step may do and an action's may not, such as leave out its `shell` or
read a secret.

Both hold each `# shellcheck disable=` in a `run:` step to three rules, by a
check named `suppressions`: it names each rule it silences, gives its reason
after a `#` on the same line, and hides a finding actionlint would otherwise
report. A script with such a directive has to be a literal block, `run: |`, as
only then is each of its lines a line of the file. A temporary one has an owner
and a date, as [in a script](../../koalaman/shellcheck).

```bash
dagger check actionlint-validate/workflows
dagger check actionlint-validate/workflows --actionlint-validate-workflow=.github/workflows/check.yaml
dagger check actionlint-validate/composite-actions
```

## Library

<!-- BEGIN library -->

| Package                        | What it does                                                   | Plain Go |
| :----------------------------- | :------------------------------------------------------------- | :------- |
| [`pkg/action`](pkg/action)     | Presents a composite GitHub action to actionlint               | yes      |
| [`pkg/workflow`](pkg/workflow) | Registers GitHub Actions workflows with the engine's discovery | yes      |

<details><summary>go get modules/rhysd/actionlint/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/rhysd/actionlint/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT"
```

</details>

<details><summary>pkg/action</summary>

Package action presents a composite GitHub action to actionlint.

actionlint reads workflows, and of an action only its inputs and outputs, so it
checks no step of a composite action. Read returns a workflow of one job that
has the action's steps, which actionlint checks as any other's, and that says
where in the action's file a place in that workflow is.

It registers the composite actions of the workspace with the engine's discovery
too, as Files, a collection, each action an item a check runs for on its own.

It rests on the engine's discovery and tree packages, and reads a tree.Tree,
with no Dagger in it.

</details>

<details><summary>pkg/workflow</summary>

Package workflow registers GitHub Actions workflows with the engine's discovery.

It registers them as actionlint finds them: Files, the workflows as a
collection, each workflow an item a check runs for on its own, and Actions, the
local actions any workflow may use. It names actionlint's configuration too.

It rests on the engine's discovery and tree packages, and reads a tree.Tree,
with no Dagger in it.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                            | What it does                                                                     |
| :--------------------------------------------------------------------------------- | :------------------------------------------------------------------------------- |
| [`dagger call actionlint --help`](cmd/actionlint)                                  | lists the functions of `actionlint`                                              |
| [`dagger call actionlint-validate --help`](cmd/validate)                           | lists the functions of `actionlint-validate`                                     |
| `dagger check actionlint-validate/composite-actions/lint`                          | fails when actionlint finds a problem in the action's steps or cannot check them |
| `dagger check actionlint-validate/composite-actions/suppressions`                  | fails when a ShellCheck directive has no rule, no reason or nothing to hide      |
| [`dagger check actionlint-validate/planted`](cmd/validate/planted.go#L70)          | fails when a check of this module misses a planted problem                       |
| `dagger check actionlint-validate/workflows/lint`                                  | fails when actionlint finds a problem in the workflow or cannot check it         |
| `dagger check actionlint-validate/workflows/suppressions`                          | fails when a ShellCheck directive has no rule, no reason or nothing to hide      |
| [`dagger generate --generator=actionlint/version -y`](cmd/actionlint/main.go#L440) | writes version.json: the first of --version, -version and version                |
| `dagger generate --generator=actionlint/wolfi-lock -y`                             | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,             |

| Package                    | Pinned by               | Verified by                                    | Value        |
| :------------------------- | :---------------------- | :--------------------------------------------- | :----------- |
| `pkg:apk/wolfi/actionlint` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.7.12-r14` |

<!-- END running -->
