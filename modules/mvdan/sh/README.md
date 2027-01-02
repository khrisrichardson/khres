<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# mvdan/sh

<!-- BEGIN modules -->

| Module            | Path                             | What it is                                                                                 |
| :---------------- | :------------------------------- | :----------------------------------------------------------------------------------------- |
| `shfmt`           | [`cmd/shfmt`](cmd/shfmt)         | A Dagger module for shfmt, from the Wolfi package shfmt pinned in pinned.go                |
| `shfmt-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that formats the workspace's shell, in scripts and in Markdown, with shfmt |

<!-- END modules -->

`shfmt -w` formats shell scripts. `shfmt -f` lists them as shfmt itself finds
them, by extension or by a shebang that names a shell, so a script needs no
`.sh` to be formatted; `pkg/script` reads that list:

```bash
dagger call shfmt --source=. --args=-f,. run
dagger call shfmt --source=. --args=-d,scripts/example.sh check
```

## Formatting shell

`shfmt-transform/format` formats every hand-written shell script, and
`shfmt-transform/markdown` the shell blocks of every hand-written Markdown file,
those whose fence names `bash`, `sh` or `shell`. Both leave alone the files a
`.gitattributes`, at any depth, marks `linguist-generated` or
`gitlab-generated`, and fail on shell that does not parse, naming its file and
line:

```bash
dagger generate --generator=shfmt-transform/format -y
dagger generate --generator=shfmt-transform/markdown -y
```

A generator that finds nothing to format could not run, and its stale check
fails, since its search may be broken. In a workspace with no scripts, or no
shell in its Markdown, leave that generator out. A change that removes the last
of them leaves it out too:

```toml
[modules.shfmt-transform]
generate.skip = ["format"]
```

Other formatters lay out Markdown too.
[`reconcile`](../../khrisrichardson/khres/cmd/reconcile) runs each on what the
last wrote. A plain `dagger generate` runs them at once, and when two of them
change one file, it refuses with `conflict between changesets` and writes
nothing. There, run them one at a time, each with its own `--generator`.

## Library

<!-- BEGIN library -->

| Package                    | What it does                                                                                                                                                                                                                                                                    | Plain Go |
| :------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | :------- |
| [`pkg/script`](pkg/script) | Registers the workspace's shell scripts with the engine's discovery: Patterns, a stand-in for every file shfmt -f may take for a script, by a shell's extension or a shebang, and Files, the hand-written ones as a collection, each script an item a check runs for on its own | no       |

<details><summary>go get modules/mvdan/sh/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/mvdan/sh/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT"
```

</details>

<details><summary>pkg/script</summary>

Package script registers the workspace's shell scripts with the engine's
discovery: Patterns, a stand-in for every file shfmt -f may take for a script,
by a shell's extension or a shebang, and Files, the hand-written ones as a
collection, each script an item a check runs for on its own. It states too
ShellBlockLanguages, the languages a fenced block of Markdown names when it
holds a shell script, and reads shfmt's own list of scripts: Find, the arguments
that print it, and Listed, the paths in it.

It rests on the engine's declaration, discovery, git attributes and tree
packages, and its finders read a tree.Tree, with no Dagger in it.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                    | What it does                                                         |
| :----------------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call shfmt --help`](cmd/shfmt)                                                    | lists the functions of `shfmt`                                       |
| [`dagger call shfmt-transform --help`](cmd/transform)                                      | lists the functions of `shfmt-transform`                             |
| [`dagger generate --generator=shfmt-transform/format -y`](cmd/transform/main.go#L43)       | formats every hand-written shell script with shfmt                   |
| [`dagger generate --generator=shfmt-transform/markdown -y`](cmd/transform/markdown.go#L51) | formats the shell blocks of every hand-written Markdown file         |
| [`dagger generate --generator=shfmt/version -y`](cmd/shfmt/main.go#L444)                   | writes version.json: the first of --version, -version and version    |
| `dagger generate --generator=shfmt/wolfi-lock -y`                                          | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package               | Pinned by               | Verified by                                    | Value       |
| :-------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/shfmt` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `3.15.0-r1` |

<!-- END running -->
