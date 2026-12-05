# bufbuild/buf

<!-- BEGIN modules -->

| Module | Path                 | What it is                                                                                                                                                                                               |
| :----- | :------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `buf`  | [`cmd/buf`](cmd/buf) | A Dagger module for buf, which lints, formats and generates Protocol Buffers and detects breaking changes, built from source at the commit of the tag pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

## Running it

<!-- BEGIN running -->

| Command                                                                  | What it does                                    |
| :----------------------------------------------------------------------- | :---------------------------------------------- |
| [`dagger call buf --help`](cmd/buf)                                      | lists the functions of `buf`                    |
| [`dagger generate --generator=buf/bindings -y`](cmd/buf/bindings.go#L30) | regenerates commands.gen.go from the pinned buf |

| Pin                                   | Pinned by            | Verified by                                   | Value                                                   |
| :------------------------------------ | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `https://github.com/bufbuild/buf.git` | `git/git`, by commit | the commit it names, which a build checks out | `v1.76.0@sha1:494aebd61a97f37ecc89458445b1a659d9d23633` |

<!-- END running -->
