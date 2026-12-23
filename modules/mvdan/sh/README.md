# mvdan/sh

<!-- BEGIN modules -->

| Module  | Path                     | What it is                                                                 |
| :------ | :----------------------- | :------------------------------------------------------------------------- |
| `shfmt` | [`cmd/shfmt`](cmd/shfmt) | A Dagger module for shfmt, from the Wolfi package shfmt pinned in env.yaml |

<!-- END modules -->

`shfmt -w` formats shell scripts. `shfmt -f` lists them as shfmt itself finds
them, by extension or by a shebang that names a shell, so a script needs no
`.sh` to be formatted; `pkg/script` reads that list:

```bash
dagger call shfmt --source=. --args=-f,. run
dagger call shfmt --source=. --args=-d,scripts/example.sh check
```

## Library

<!-- BEGIN library -->

| Package                    | What it does                                                                                                                                                                                                                                                                    | Plain Go |
| :------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | :------- |
| [`pkg/script`](pkg/script) | Registers the workspace's shell scripts with the engine's discovery: Patterns, a stand-in for every file shfmt -f may take for a script, by a shell's extension or a shebang, and Files, the hand-written ones as a collection, each script an item a check runs for on its own | no       |

<details><summary>pkg/script</summary>

Package script registers the workspace's shell scripts with the engine's
discovery: Patterns, a stand-in for every file shfmt -f may take for a script,
by a shell's extension or a shebang, and Files, the hand-written ones as a
collection, each script an item a check runs for on its own. It states too
ShellBlockLanguages, the languages a fenced block of Markdown names when it
holds a shell script, and reads shfmt's own list of scripts: Find, the arguments
that print it, and Listed, the paths in it.

It rests on the engine's discovery, tree and workspace packages, and reads a
tree.Tree, with no Dagger in it.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                  | What it does                                                        |
| :----------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call shfmt --help`](cmd/shfmt)                                  | lists the functions of `shfmt`                                      |
| [`dagger generate --generator=shfmt/version -y`](cmd/shfmt/main.go#L398) | writes version.json: the first of --version, -version and version   |
| `dagger generate --generator=shfmt/wolfi-lock -y`                        | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins, |

| Pin                                        | Pinned by               | Verified by                                    | Value       |
| :----------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=shfmt` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `3.15.0-r1` |

<!-- END running -->
