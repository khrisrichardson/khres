<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# cbomkit/cbomkit-theia

<!-- BEGIN modules -->

| Module          | Path                                     | What it is                                                                                                                                                                                                                                                      |
| :-------------- | :--------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cbomkit-theia` | [`cmd/cbomkit-theia`](cmd/cbomkit-theia) | A Dagger module for cbomkit-theia, which finds the certificates, keys and cryptographic configuration in a container image or directory and adds them to a CBOM, built from source at the commit of the tag pinned in pinned.go, with one method per subcommand |

<!-- END modules -->

cbomkit-theia publishes no release binaries and Wolfi does not package it, so it
is built here.

Its `dir` command reads an image's filesystem, with a CBOM such as the one the
[CBOM library](../../golang/go/pkg/cbom) reads from a binary given as `--bom`.
cbomkit-theia keeps those components and adds what it finds in the files: the
certificates of the CA bundle, with their keys and signature algorithms.

## Running it

<!-- BEGIN running -->

| Command                                                                                      | What it does                                              |
| :------------------------------------------------------------------------------------------- | :-------------------------------------------------------- |
| [`dagger call cbomkit-theia --help`](cmd/cbomkit-theia)                                      | lists the functions of `cbomkit-theia`                    |
| [`dagger generate --generator=cbomkit-theia/bindings -y`](cmd/cbomkit-theia/bindings.go#L39) | regenerates commands.gen.go from the pinned cbomkit-theia |

| Package                            | Pinned by            | Verified by                                   | Value                                                  |
| :--------------------------------- | :------------------- | :-------------------------------------------- | :----------------------------------------------------- |
| `pkg:github/cbomkit/cbomkit-theia` | `git/git`, by commit | the commit it names, which a build checks out | `v1.3.0@sha1:387eaa419b7c810c34677c7e7ea2f0ae5623eb25` |

<!-- END running -->
