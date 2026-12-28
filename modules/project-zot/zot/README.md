<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# project-zot/zot

<!-- BEGIN modules -->

| Module | Path                 | What it is                                                                                                                               |
| :----- | :------------------- | :--------------------------------------------------------------------------------------------------------------------------------------- |
| `zot`  | [`cmd/zot`](cmd/zot) | A Dagger module for zot, an OCI registry, built from source at the commit of the tag pinned in pinned.go, with one method per subcommand |

<!-- END modules -->

[zot](https://zotregistry.dev) is an OCI registry, which serves the OCI
distribution API 1.1, referrers included. The module holds the CLI alone: a
service needs a configuration, a certificate and a name to serve at, so the
module that wants one makes it from `binary`, as
[`image-factory`](../../siderolabs/image-factory) does.

zot publishes no signed binary or image, so the module builds zot from the
source pinned in [`cmd/zot/pinned.go`](cmd/zot/pinned.go), by tag and the commit
it names, which the git transformer keeps current, with this workspace's Go. It
is a default build, without zot's extensions.

## Running it

<!-- BEGIN running -->

| Command                                                                  | What it does                                    |
| :----------------------------------------------------------------------- | :---------------------------------------------- |
| [`dagger call zot --help`](cmd/zot)                                      | lists the functions of `zot`                    |
| [`dagger generate --generator=zot/bindings -y`](cmd/zot/bindings.go#L39) | regenerates commands.gen.go from the pinned zot |

| Package                      | Pinned by            | Verified by                                   | Value                                                   |
| :--------------------------- | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `pkg:github/project-zot/zot` | `git/git`, by commit | the commit it names, which a build checks out | `v2.1.24@sha1:03c9d02098a5a632d6a022bc4efb631bdf271bd4` |

<!-- END running -->
