# anchore/syft

<!-- BEGIN modules -->

| Module | Path                   | What it is                                                                                                                                            |
| :----- | :--------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `syft` | [`cmd/syft`](cmd/syft) | A Dagger module for syft, which generates software bills of materials, from the Wolfi package syft pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

[`generate`](../../../.dagger/modules/generate) wrote the module.

Its `spdx` returns an SPDX SBOM of a container image, read from the image
itself.

## Running it

<!-- BEGIN running -->

| Command                                                                    | What it does                                                        |
| :------------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call syft --help`](cmd/syft)                                      | lists the functions of `syft`                                       |
| [`dagger generate --generator=syft/bindings -y`](cmd/syft/bindings.go#L39) | regenerates commands.gen.go from the pinned syft                    |
| `dagger generate --generator=syft/wolfi-lock -y`                           | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins, |

| Pin                                       | Pinned by               | Verified by                                    | Value       |
| :---------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=syft` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.58.0-r0` |

<!-- END running -->
