<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# google/go-licenses

<!-- BEGIN modules -->

| Module                 | Path                                 | What it is                                                                                                              |
| :--------------------- | :----------------------------------- | :---------------------------------------------------------------------------------------------------------------------- |
| `go-licenses`          | [`cmd/go-licenses`](cmd/go-licenses) | A Dagger module for go-licenses, from the Wolfi package go-licenses pinned in pinned.go, with one method per subcommand |
| `go-licenses-validate` | [`cmd/validate`](cmd/validate)       | A Dagger module that checks the licenses of the workspace's Go dependencies with go-licenses                            |

<!-- END modules -->

[go-licenses](https://github.com/google/go-licenses) finds the license of every
library a Go package builds from. `go-licenses-validate/modules/licenses` runs
it on each Go module of the workspace, its tests included, and fails when a
dependency has no license, one the check does not know, or one that is not
allowed.

```bash
dagger check go-licenses-validate/modules/licenses
```

The licenses allowed are the module's `allowed` setting, by SPDX identifier, so
each can carry its reason in `dagger.toml`:

```toml
[modules.go-licenses-validate.settings]
allowed = [
  # Asks only that its notice is kept.
  "MIT",
]
```

The check can't run without the setting. The workspace's own modules are left
out, since the repository's license is theirs.

go-licenses says nothing of a library whose license is allowed, nor of one it
did not read. So the check has it allow no license, which makes it name every
library, and compares the licenses with the setting itself. A dependency it
doesn't name fails the check.

go-licenses knows a license by its full text. Some projects' license file holds
only the notice that they are under one, which go-licenses' classifier
recognizes and go-licenses passes over. The check asks the classifier again for
those, so the license is still read from the dependency at its version.

It reads Go code only. An assembly file or a library linked from C is not
followed, nor are the packages an image installs.

[`generate`](../../../.dagger/modules/generate) wrote the `go-licenses` module.
It installs `go-licenses` from Wolfi's `go-licenses` package, at the version
pinned in [`cmd/go-licenses/pinned.go`](cmd/go-licenses/pinned.go).

## Running it

<!-- BEGIN running -->

| Command                                                                                  | What it does                                                         |
| :--------------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call go-licenses --help`](cmd/go-licenses)                                      | lists the functions of `go-licenses`                                 |
| [`dagger call go-licenses-validate --help`](cmd/validate)                                | lists the functions of `go-licenses-validate`                        |
| [`dagger check go-licenses-validate/modules/licenses`](cmd/validate/main.go#L144)        | fails when a dependency's license is missing, unknown or not allowed |
| [`dagger check go-licenses-validate/planted`](cmd/validate/planted.go#L49)               | fails when a check of this module misses a planted problem           |
| [`dagger generate --generator=go-licenses/bindings -y`](cmd/go-licenses/bindings.go#L39) | regenerates commands.gen.go from the pinned go-licenses              |
| `dagger generate --generator=go-licenses/wolfi-lock -y`                                  | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package                     | Pinned by               | Verified by                                    | Value       |
| :-------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/go-licenses` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.0.1-r20` |

<!-- END running -->
