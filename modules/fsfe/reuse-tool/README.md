<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# fsfe/reuse-tool

<!-- BEGIN modules -->

| Module           | Path                           | What it is                                                                                                                          |
| :--------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------------- |
| `reuse`          | [`cmd/reuse`](cmd/reuse)       | A Dagger module for reuse, which checks that every file says what license it is under, from the image its project publishes         |
| `reuse-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks, with reuse, that every file of the workspace says who holds its copyright and what license it is under |

<!-- END modules -->

[reuse](https://github.com/fsfe/reuse-tool) checks a project against the
[REUSE Specification](https://reuse.software/spec-3.3/): every file says who
holds its copyright and what license it is under, and `LICENSES` holds the text
of each license. `reuse-validate/licenses` runs it on the whole workspace.

```bash
dagger check reuse-validate/licenses
```

A file says both in a comment:

<!-- REUSE-IgnoreStart -->

```go
// Copyright 2026 Jane Doe
// SPDX-License-Identifier: Apache-2.0
```

<!-- REUSE-IgnoreEnd -->

One that takes no comment, or that a tool writes, is named in `REUSE.toml` at
the root of the workspace. So is a file that comes from another project, with
that project's license. List the files there by the narrowest pattern that names
them: a file a broad one takes in passes without a header of its own.

Code that only mentions such a line, as a pattern that looks for one does, goes
between the comments `REUSE-IgnoreStart` and `REUSE-IgnoreEnd`.

The check judges that a file names a license, not that it names the right one.

## Running it

<!-- BEGIN running -->

| Command                                                              | What it does                                                        |
| :------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call reuse --help`](cmd/reuse)                              | lists the functions of `reuse`                                      |
| [`dagger call reuse-validate --help`](cmd/validate)                  | lists the functions of `reuse-validate`                             |
| [`dagger check reuse-validate/licenses`](cmd/validate/main.go#L39)   | fails when a file does not say its copyright holder and its license |
| [`dagger check reuse-validate/planted`](cmd/validate/planted.go#L41) | fails when a check of this module misses a planted problem          |

| Package                                             | Pinned by                     | Verified by                                                         | Value                                                                           |
| :-------------------------------------------------- | :---------------------------- | :------------------------------------------------------------------ | :------------------------------------------------------------------------------ |
| `pkg:oci/reuse?repository_url=docker.io/fsfe/reuse` | `google/go-containerregistry` | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L88) | `6.3.0@sha256:2748d04c2adeb747c9a44831bc99a9cbfd7bf7ff6fc371a4b63204944e3e47b6` |

<!-- END running -->
