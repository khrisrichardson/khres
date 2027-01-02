<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# golangci/golangci-lint

<!-- BEGIN modules -->

| Module                    | Path                                     | What it is                                                                                                                                                                                          |
| :------------------------ | :--------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `golangci-lint`           | [`cmd/golangci-lint`](cmd/golangci-lint) | A Dagger module for golangci-lint, built from source at the commit of the tag pinned in pinned.go, with the workspace's linters and Go toolchain, with a cache volume and one method per subcommand |
| `golangci-lint-transform` | [`cmd/transform`](cmd/transform)         | A Dagger module that formats the workspace's Go with the formatters its golangci-lint configuration enables                                                                                         |
| `golangci-lint-validate`  | [`cmd/validate`](cmd/validate)           | A Dagger module that runs golangci-lint in every Go module of the workspace, with the workspace's configuration                                                                                     |

<!-- END modules -->

The workspace's configuration, [`.golangci.yml`](../../../.golangci.yml),
reports every finding: there is no per-linter or same-issue cap, and every
finding on a line is shown, not just the first. Pointed at another repository,
the check uses that repository's configuration:

```bash
dagger check -W github.com/example/project -m ./modules/golangci/golangci-lint/cmd/validate
```

A Go module with no configuration, in its directory or above it, could not run,
in the lint check and in the formatter alike: golangci-lint would use its
defaults without a word, and a pass would say little. To use the defaults, say
so in golangci-lint's own file, one that sets nothing and gives the reason in a
comment:

```yaml
# The standard linters are enough for these examples.
version: "2"
```

JSON has no comments, so that file has to be YAML or TOML. The check cannot tell
whether a comment is a reason.

The configuration also says how long the lint of one module may take:

```yaml
run:
  timeout: 15m
```

A run that is not done by then is ended, and could not run. golangci-lint itself
reads `run.timeout` only once its linters have ended, so on its own it never
stops one that hangs. With no `run.timeout` there is no limit.

`golangci-lint-validate/modules/suppressions` holds a `//nolint` comment meant
to be removed later to its date. Such a comment says so in its reason, by any of
`pending:`, `owner:` and `exp:`, and must then have all three. It fails after
its date:

```go
//nolint:staticcheck // pending: #123 owner:name exp:2027-03-01
```

A reason with none of them stands for good, as nothing can tell that it is of a
temporary comment. ShellCheck's directives are held to
[the same rule](../../koalaman/shellcheck), by the same package,
[`suppression`](../../khrisrichardson/khres/suppression). The check runs no
linter and runs again each day, as the date passes with no change to a file.
golangci-lint's own `nolintlint`, which knows no date, is what holds every
comment to the linters it names, a reason and something to hide.

## Formatting Go

`golangci-lint-transform/format` runs `golangci-lint fmt`, the formatters the
configuration enables, without a lint run. It formats every hand-written Go
file, and leaves alone the files a `.gitattributes`, at any depth, marks
`linguist-generated` or `gitlab-generated`:

```bash
dagger generate --generator=golangci-lint-transform/format -y
```

Each file is formatted with the configuration nearest it, as the lint check
reads it, where `golangci-lint fmt` alone uses one for all the files it is
given.

`golangci-lint fmt` walks no directory whose name starts with a dot, such as
`.dagger`, so the generator names every file. Leave gofumpt out of the
configuration's formatters: golangci-lint gives it no module path, so it takes
every import of a `dagger/<name>` module for the standard library's.
[`gofumpt-transform`](../../mvdan/gofumpt) runs gofumpt on its own.

golangci-lint only warns of a file a formatter cannot read, such as one that
does not parse, and exits 0, so the generator reads its warnings and fails
naming the file. Each run also formats a small file that does not parse, apart
from the workspace, and fails when it does not know the warning, as after an
upgrade that words it differently.

When it finds no Go file to format it could not run, and its stale check fails,
since its search may be broken. A workspace with no hand-written Go leaves this
module out of its `dagger.toml`, and so does a change that removes the last Go
file.

`gofumpt-transform` and `go fix` write Go files too.
[`reconcile`](../../khrisrichardson/khres/cmd/reconcile) runs each on what the last
wrote. A plain `dagger generate` runs them at once, and when two of them change
one file, it refuses with `conflict between changesets` and writes nothing.
There, run them one at a time, each with its own `--generator`.

## The workspace's linters

Each package directory of
[`cmd/golangci-lint/linters`](cmd/golangci-lint/linters), one Go module whose
`internal` packages the linters share, is a golangci-lint module plugin, found
there and built in, and enabled by name in the workspace configuration, so
another repository's configuration runs without them:

- `daggercontrol`: a Dagger check that is given something to judge, the
  workspace or an item of a collection, has a control, a planted input on which
  it must end as the control says, so a check that can find nothing is not taken
  for one that found nothing. A check that plants its own inputs needs none. A
  control that names no check of its module is reported too.
- `daggerdoc`: a Dagger check or generator opens its doc comment with a one-line
  summary, the line Dagger shows. The file that declares a module's main object
  opens with its package doc, which Dagger shows as the module's description,
  and the license header follows the package clause.
- `daggerkind`: a Dagger module keeps the contract of its role, read from what
  it declares, as [the modules README](../../README.md#contracts) gives them,
  and a check or generator of any module reads the workspace only through the
  `declaration.Files` it declares. A generator's first statement defers
  `hold.Changes` with those Files, so it refuses a change outside them however
  it runs.
- `layout`: library code names neither a top-level directory of the repository's
  own layout, which the repository lists, nor the repository: a string literal
  whose first path element is one of those directories is reported, and so is
  one holding the repository's name as a word, given its path, but for its own
  import paths. Struct tags are left alone. The repository's configuration says
  which files are library code.
- `naming`: a package name is whole words, with the import path carrying the
  domain, as `encoding/json` does; a name that runs words together is reported
  with the split it suggests. A package's words come from its own comments and
  identifiers, and a repository adds terms of its own, each with a reason that
  starts `upstream:`, `initialism:`, `convention:` or `domain:`. It also reports
  names that say nothing (`util`, `common`, `misc`), and any path element or
  identifier over 80 characters.

## Library

<!-- BEGIN library -->

| Package                                  | What it does                                                                     | Plain Go |
| :--------------------------------------- | :------------------------------------------------------------------------------- | :------- |
| [`pkg/configuration`](pkg/configuration) | Tells which configuration golangci-lint uses, and whether a repository chose one | yes      |

<details><summary>go get modules/golangci/golangci-lint/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/golangci/golangci-lint/pkg@$COMMIT"
```

</details>

<details><summary>pkg/configuration</summary>

Package configuration tells which configuration golangci-lint uses, and whether
a repository chose one.

With no configuration golangci-lint runs on its defaults without a word, so a
check that passes then held the code to almost nothing. A repository that means
to use the defaults says so in golangci-lint's own file: one that sets nothing,
with a comment that gives the reason.

It reads the time a repository gives a run too, for what runs golangci-lint to
stop it then.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                        | What it does                                                           |
| :--------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------- |
| [`dagger call golangci-lint --help`](cmd/golangci-lint)                                        | lists the functions of `golangci-lint`                                 |
| [`dagger call golangci-lint-transform --help`](cmd/transform)                                  | lists the functions of `golangci-lint-transform`                       |
| [`dagger call golangci-lint-validate --help`](cmd/validate)                                    | lists the functions of `golangci-lint-validate`                        |
| [`dagger check golangci-lint-validate/configured`](cmd/validate/configured.go#L60)             | fails when a linter that needs settings is on without them             |
| [`dagger check golangci-lint-validate/modules/lint`](cmd/validate/main.go#L149)                | fails when golangci-lint reports anything in the module, or cannot run |
| [`dagger check golangci-lint-validate/modules/suppressions`](cmd/validate/suppressions.go#L51) | fails when a //nolint comment meant to be temporary is past its date   |
| [`dagger check golangci-lint-validate/planted`](cmd/validate/planted.go#L66)                   | fails when a check of this module misses a planted problem             |
| [`dagger generate --generator=golangci-lint-transform/format -y`](cmd/transform/main.go#L57)   | runs golangci-lint's formatters on every hand-written Go file          |
| [`dagger generate --generator=golangci-lint/bindings -y`](cmd/golangci-lint/bindings.go#L32)   | regenerates commands.gen.go from the pinned golangci-lint              |

| Package                             | Pinned by            | Verified by                                   | Value                                                   |
| :---------------------------------- | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `pkg:github/golangci/golangci-lint` | `git/git`, by commit | the commit it names, which a build checks out | `v2.16.0@sha1:4142a21e995c290ebc506d2009f7d12be660f01d` |

<!-- END running -->
