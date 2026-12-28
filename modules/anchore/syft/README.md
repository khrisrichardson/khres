<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# anchore/syft

<!-- BEGIN modules -->

| Module | Path                   | What it is                                                                                                                                             |
| :----- | :--------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `syft` | [`cmd/syft`](cmd/syft) | A Dagger module for syft, which generates software bills of materials, from the Wolfi package syft pinned in pinned.go, with one method per subcommand |

<!-- END modules -->

[`generate`](../../../.dagger/modules/generate) wrote the module.

It runs the tool and adds nothing to it. The SPDX SBOM of an image that
[`kustomize`](../../kubernetes-sigs/kustomize) publishes is built there, with
this module's container.

## Running it

<!-- BEGIN running -->

| Command                                                                    | What it does                                                         |
| :------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call syft --help`](cmd/syft)                                      | lists the functions of `syft`                                        |
| [`dagger generate --generator=syft/bindings -y`](cmd/syft/bindings.go#L45) | regenerates commands.gen.go from the pinned syft                     |
| `dagger generate --generator=syft/wolfi-lock -y`                           | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package              | Pinned by               | Verified by                                    | Value       |
| :------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/syft` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.58.0-r0` |

<!-- END running -->
