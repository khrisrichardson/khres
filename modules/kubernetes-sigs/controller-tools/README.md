<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# kubernetes-sigs/controller-tools

<!-- BEGIN modules -->

| Module                     | Path                                       | What it is                                                                                                                      |
| :------------------------- | :----------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------ |
| `controller-gen`           | [`cmd/controller-gen`](cmd/controller-gen) | A Dagger module for controller-gen, from the Wolfi package pinned in pinned.go, with a method per generator and per output rule |
| `controller-gen-transform` | [`cmd/transform`](cmd/transform)           | A Dagger module that writes the workspace's CustomResourceDefinitions from their Go types with controller-gen                   |

<!-- END modules -->

`controller-gen-transform/crds` runs `go generate`, with the pinned
controller-gen on the `PATH`, in each package that has a
`//go:generate controller-gen` directive, and writes its CRDs from its Go types:

```bash
dagger generate --generator=controller-gen-transform/crds -y
```

Each CRD goes beside the API version it is of: in the package whose
`groupversion_info.go`, the file kubebuilder writes, names the group and
version. So a directive writes to its own directory:

```go
//go:generate controller-gen crd paths=./... output:crd:dir=.
```

A repository that keeps its CRDs elsewhere, such as in `config/crd/bases`, where
a kubebuilder project's Makefile puts them, cannot use this generator until it
moves them. A directive that writes there fails, naming the file and what to
change, and so does one that writes anything but CRDs. A Makefile that runs
controller-gen is not read.

The generator fails when it finds no directive, since its search may be broken:
a workspace with none leaves this module out of its `dagger.toml`.

## Running it

<!-- BEGIN running -->

| Command                                                                                        | What it does                                                         |
| :--------------------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call controller-gen --help`](cmd/controller-gen)                                      | lists the functions of `controller-gen`                              |
| [`dagger call controller-gen-transform --help`](cmd/transform)                                 | lists the functions of `controller-gen-transform`                    |
| [`dagger generate --generator=controller-gen-transform/crds -y`](cmd/transform/main.go#L67)    | writes every CustomResourceDefinition from its Go types              |
| [`dagger generate --generator=controller-gen/bindings -y`](cmd/controller-gen/bindings.go#L41) | regenerates commands.gen.go from the pinned controller-gen           |
| `dagger generate --generator=controller-gen/wolfi-lock -y`                                     | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package                        | Pinned by               | Verified by                                    | Value       |
| :----------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/controller-gen` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.23.0-r3` |

<!-- END running -->
