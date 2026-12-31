<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# golang/tools

<!-- BEGIN modules -->

| Module           | Path                           | What it is                                                                                                          |
| :--------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------ |
| `deadcode`       | [`cmd/deadcode`](cmd/deadcode) | A Dagger module for deadcode, built from source at the commit of the tag pinned in pinned.go                        |
| `tools-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Go modules with deadcode for functions nothing in the workspace reaches |

<!-- END modules -->

`tools-validate/unreachable` counts tests as callers, and analyzes together the
libraries that require one another, through one `go.work`, so a call from
another library counts; it reports a library's function only when every Dagger
module that loads it finds it unreachable too.

deadcode loads the packages of required modules too, so `tools-validate` takes
the [private ones](../go/README.md#private-modules) by its `private` and
`privateModules` settings.

deadcode is built with the [`golang`](../go) tool module and runs in it, since
it loads packages.

## Running it

<!-- BEGIN running -->

| Command                                                                        | What it does                                                      |
| :----------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call deadcode --help`](cmd/deadcode)                                  | lists the functions of `deadcode`                                 |
| [`dagger call tools-validate --help`](cmd/validate)                            | lists the functions of `tools-validate`                           |
| [`dagger check tools-validate/planted`](cmd/validate/planted.go#L44)           | fails when a check of this module misses a planted problem        |
| [`dagger check tools-validate/unreachable`](cmd/validate/main.go#L80)          | fails when deadcode finds a function that nothing reaches         |
| [`dagger generate --generator=deadcode/version -y`](cmd/deadcode/main.go#L448) | writes version.json: the first of --version, -version and version |

| Package                   | Pinned by            | Verified by                                   | Value                                                   |
| :------------------------ | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `pkg:github/golang/tools` | `git/git`, by commit | the commit it names, which a build checks out | `v0.54.0@sha1:840f0b128bba02bc898c33841327542134e2b421` |

<!-- END running -->
