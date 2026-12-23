# rhysd/actionlint

<!-- BEGIN modules -->

| Module                | Path                               | What it is                                                                           |
| :-------------------- | :--------------------------------- | :----------------------------------------------------------------------------------- |
| `actionlint`          | [`cmd/actionlint`](cmd/actionlint) | A Dagger module for actionlint, from the Wolfi package actionlint pinned in env.yaml |
| `actionlint-validate` | [`cmd/validate`](cmd/validate)     | A Dagger module that checks every workflow in .github/workflows with actionlint      |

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

```bash
dagger check actionlint-validate/workflows
dagger check actionlint-validate/workflows --actionlint-validate-workflow=.github/workflows/check.yaml
```

## Library

<!-- BEGIN library -->

| Package                        | What it does                                                   | Plain Go |
| :----------------------------- | :------------------------------------------------------------- | :------- |
| [`pkg/workflow`](pkg/workflow) | Registers GitHub Actions workflows with the engine's discovery | yes      |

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

| Command                                                                            | What it does                                                             |
| :--------------------------------------------------------------------------------- | :----------------------------------------------------------------------- |
| [`dagger call actionlint --help`](cmd/actionlint)                                  | lists the functions of `actionlint`                                      |
| [`dagger call actionlint-validate --help`](cmd/validate)                           | lists the functions of `actionlint-validate`                             |
| [`dagger check actionlint-validate/workflows/lint`](cmd/validate/main.go#L98)      | fails when actionlint finds a problem in the workflow or cannot check it |
| [`dagger generate --generator=actionlint/version -y`](cmd/actionlint/main.go#L398) | writes version.json: the first of --version, -version and version        |
| `dagger generate --generator=actionlint/wolfi-lock -y`                             | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,      |

| Pin                                             | Pinned by               | Verified by                                    | Value        |
| :---------------------------------------------- | :---------------------- | :--------------------------------------------- | :----------- |
| `https://packages.wolfi.dev/os?name=actionlint` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.7.12-r14` |

<!-- END running -->
