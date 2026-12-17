# mvdan/sh

<!-- BEGIN modules -->

| Module  | Path                     | What it is                                                                 |
| :------ | :----------------------- | :------------------------------------------------------------------------- |
| `shfmt` | [`cmd/shfmt`](cmd/shfmt) | A Dagger module for shfmt, from the Wolfi package shfmt pinned in env.yaml |

<!-- END modules -->

`shfmt -w` formats shell scripts. Its `files` finds the scripts as shfmt itself
does, by extension or by a shebang that names a shell, so a script needs no
`.sh` to be formatted:

```bash
dagger call shfmt files --source=.
dagger call shfmt --source=. --args=-d,scripts/example.sh check
```

## Library

<!-- BEGIN library -->

| Package                    | What it does                                                                                                                                                     | Plain Go |
| :------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/script`](pkg/script) | States the workspace's hand-written shell scripts as a collection, each script an item a check runs for on its own, and registers it with the engine's discovery | no       |

<details><summary>pkg/script</summary>

Package script states the workspace's hand-written shell scripts as a
collection, each script an item a check runs for on its own, and registers it
with the engine's discovery. A shell script is a file shfmt -f may take for one,
by a shell's extension or a shebang, as the engine's discovery.ShellScripts
finds them.

It rests on the engine's discovery, tree and workspace packages, and reads a
tree.Tree, with no Dagger in it.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                 | What it does                   |
| :-------------------------------------- | :----------------------------- |
| [`dagger call shfmt --help`](cmd/shfmt) | lists the functions of `shfmt` |

| Pin                                        | Pinned by               | Verified by                                    | Value       |
| :----------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=shfmt` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `3.15.0-r1` |

<!-- END running -->
