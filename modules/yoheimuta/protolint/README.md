# yoheimuta/protolint

<!-- BEGIN modules -->

| Module      | Path                             | What it is                                                                                                                       |
| :---------- | :------------------------------- | :------------------------------------------------------------------------------------------------------------------------------- |
| `protolint` | [`cmd/protolint`](cmd/protolint) | A Dagger module for protolint, which lints Protocol Buffers files, built from source at the commit of the tag pinned in env.yaml |

<!-- END modules -->

## Running it

<!-- BEGIN running -->

| Command                                                                          | What it does                                                      |
| :------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call protolint --help`](cmd/protolint)                                  | lists the functions of `protolint`                                |
| [`dagger generate --generator=protolint/version -y`](cmd/protolint/main.go#L277) | writes version.json: the first of --version, -version and version |

| Pin                                          | Pinned by            | Verified by                                   | Value                                                   |
| :------------------------------------------- | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `https://github.com/yoheimuta/protolint.git` | `git/git`, by commit | the commit it names, which a build checks out | `v0.59.1@sha1:16197ccc0462ba1fb4084435d788bdf05f52b5b5` |

<!-- END running -->
