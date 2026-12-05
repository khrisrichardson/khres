# cbomkit/cbomkit-theia

<!-- BEGIN modules -->

| Module          | Path                                     | What it is                                                                                                                                                                                                                                                     |
| :-------------- | :--------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cbomkit-theia` | [`cmd/cbomkit-theia`](cmd/cbomkit-theia) | A Dagger module for cbomkit-theia, which finds the certificates, keys and cryptographic configuration in a container image or directory and adds them to a CBOM, built from source at the commit of the tag pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

cbomkit-theia publishes no release binaries and Wolfi does not package it, so it
is built here.

Its `dir` command reads an image's filesystem, with a CBOM such as the one the
[CBOM library](../../golang/go#the-cbom-library) reads from a binary given as
`--bom`. cbomkit-theia keeps those components and adds what it finds in the
files: the certificates of the CA bundle, with their keys and signature
algorithms.

## Running it

<!-- BEGIN running -->

| Command                                                                                      | What it does                                              |
| :------------------------------------------------------------------------------------------- | :-------------------------------------------------------- |
| [`dagger call cbomkit-theia --help`](cmd/cbomkit-theia)                                      | lists the functions of `cbomkit-theia`                    |
| [`dagger generate --generator=cbomkit-theia/bindings -y`](cmd/cbomkit-theia/bindings.go#L30) | regenerates commands.gen.go from the pinned cbomkit-theia |

| Pin                                            | Pinned by            | Verified by                                   | Value                                                  |
| :--------------------------------------------- | :------------------- | :-------------------------------------------- | :----------------------------------------------------- |
| `https://github.com/cbomkit/cbomkit-theia.git` | `git/git`, by commit | the commit it names, which a build checks out | `v1.1.2@sha1:dcd95ac86d1cbe6e867ff3ee059b9ef77bac6a59` |

<!-- END running -->
