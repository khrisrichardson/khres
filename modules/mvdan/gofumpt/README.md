<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# mvdan/gofumpt

<!-- BEGIN modules -->

| Module              | Path                             | What it is                                                                      |
| :------------------ | :------------------------------- | :------------------------------------------------------------------------------ |
| `gofumpt`           | [`cmd/gofumpt`](cmd/gofumpt)     | A Dagger module for gofumpt, from the Wolfi package gofumpt pinned in pinned.go |
| `gofumpt-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that formats the workspace's Go with gofumpt                    |

<!-- END modules -->

`gofumpt -w` is the stricter gofmt kres enforces. gofumpt runs on its own, not
as a golangci-lint formatter, because it reads the module path from go.mod,
which golangci-lint does not give it.

gofumpt exits zero even when it lists files to change, so the module's `check`
fails when it prints anything:

```bash
dagger call gofumpt --source=https://github.com/example/project --args=-l,. check
```

## Formatting Go

`gofumpt-transform/format` formats every hand-written Go file, and leaves alone
the files a `.gitattributes`, at any depth, marks `linguist-generated` or
`gitlab-generated`:

```bash
dagger generate --generator=gofumpt-transform/format -y
```

When it finds no Go file to format it could not run, and its stale check fails,
since its search may be broken. A workspace with no hand-written Go leaves this
module out of its `dagger.toml`, and so does a change that removes the last Go
file.

`golangci-lint fmt` and `go fix` write Go files too.
[`reconcile`](../../khrisrichardson/khres/cmd/reconcile) runs each on what the last
wrote. A plain `dagger generate` runs them at once, and when two of them change
one file, it refuses with `conflict between changesets` and writes nothing.
There, run them one at a time, each with its own `--generator`.

## Running it

<!-- BEGIN running -->

| Command                                                                                | What it does                                                         |
| :------------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call gofumpt --help`](cmd/gofumpt)                                            | lists the functions of `gofumpt`                                     |
| [`dagger call gofumpt-transform --help`](cmd/transform)                                | lists the functions of `gofumpt-transform`                           |
| [`dagger generate --generator=gofumpt-transform/format -y`](cmd/transform/main.go#L37) | formats every hand-written Go file with gofumpt, the stricter gofmt  |
| [`dagger generate --generator=gofumpt/version -y`](cmd/gofumpt/main.go#L445)           | writes version.json: the first of --version, -version and version    |
| `dagger generate --generator=gofumpt/wolfi-lock -y`                                    | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package                 | Pinned by               | Verified by                                    | Value       |
| :---------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/gofumpt` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.12.0-r5` |

<!-- END running -->
