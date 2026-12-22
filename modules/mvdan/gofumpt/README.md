# mvdan/gofumpt

<!-- BEGIN modules -->

| Module    | Path                         | What it is                                                                     |
| :-------- | :--------------------------- | :----------------------------------------------------------------------------- |
| `gofumpt` | [`cmd/gofumpt`](cmd/gofumpt) | A Dagger module for gofumpt, from the Wolfi package gofumpt pinned in env.yaml |

<!-- END modules -->

`gofumpt -w` is the stricter gofmt kres enforces. gofumpt runs on its own, not
as a golangci-lint formatter, because it reads the module path from go.mod,
which golangci-lint does not give it.

gofumpt exits zero even when it lists files to change, so the module's `check`
fails when it prints anything:

```bash
dagger call gofumpt --source=https://github.com/example/project --args=-l,. check
```

## Running it

<!-- BEGIN running -->

| Command                                                                      | What it does                                                        |
| :--------------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call gofumpt --help`](cmd/gofumpt)                                  | lists the functions of `gofumpt`                                    |
| [`dagger generate --generator=gofumpt/version -y`](cmd/gofumpt/main.go#L392) | writes version.json: the first of --version, -version and version   |
| `dagger generate --generator=gofumpt/wolfi-lock -y`                          | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins, |

| Pin                                          | Pinned by               | Verified by                                    | Value       |
| :------------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=gofumpt` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.12.0-r5` |

<!-- END running -->
