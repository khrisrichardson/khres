<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# bufbuild/buf

<!-- BEGIN modules -->

| Module | Path                 | What it is                                                                                                                                                                                |
| :----- | :------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `buf`  | [`cmd/buf`](cmd/buf) | A Dagger module for buf, which lints, formats and generates Protocol Buffers and detects breaking changes, from the Wolfi package buf pinned in pinned.go, with one method per subcommand |

<!-- END modules -->

## Running it

<!-- BEGIN running -->

| Command                                                                  | What it does                                                         |
| :----------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call buf --help`](cmd/buf)                                      | lists the functions of `buf`                                         |
| [`dagger generate --generator=buf/bindings -y`](cmd/buf/bindings.go#L49) | regenerates commands.gen.go from the pinned buf                      |
| `dagger generate --generator=buf/wolfi-lock -y`                          | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package             | Pinned by               | Verified by                                    | Value       |
| :------------------ | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/buf` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.76.0-r2` |

<!-- END running -->
