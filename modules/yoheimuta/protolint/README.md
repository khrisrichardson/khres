<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# yoheimuta/protolint

<!-- BEGIN modules -->

| Module      | Path                             | What it is                                                                                                                        |
| :---------- | :------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------- |
| `protolint` | [`cmd/protolint`](cmd/protolint) | A Dagger module for protolint, which lints Protocol Buffers files, built from source at the commit of the tag pinned in pinned.go |

<!-- END modules -->

## Running it

<!-- BEGIN running -->

| Command                                                                          | What it does                                                      |
| :------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call protolint --help`](cmd/protolint)                                  | lists the functions of `protolint`                                |
| [`dagger generate --generator=protolint/version -y`](cmd/protolint/main.go#L441) | writes version.json: the first of --version, -version and version |

| Package                          | Pinned by            | Verified by                                   | Value                                                   |
| :------------------------------- | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `pkg:github/yoheimuta/protolint` | `git/git`, by commit | the commit it names, which a build checks out | `v0.60.0@sha1:337e451903e1ee13dc20858bb10422627dd452b3` |

<!-- END running -->
