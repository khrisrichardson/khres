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

## Running it

<!-- BEGIN running -->

| Command                                 | What it does                   |
| :-------------------------------------- | :----------------------------- |
| [`dagger call shfmt --help`](cmd/shfmt) | lists the functions of `shfmt` |

| Pin                                        | Pinned by               | Verified by                                    | Value       |
| :----------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=shfmt` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `3.15.0-r0` |

<!-- END running -->
