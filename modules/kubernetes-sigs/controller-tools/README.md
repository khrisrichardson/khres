# kubernetes-sigs/controller-tools

<!-- BEGIN modules -->

| Module           | Path                                       | What it is                                                                                                                     |
| :--------------- | :----------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- |
| `controller-gen` | [`cmd/controller-gen`](cmd/controller-gen) | A Dagger module for controller-gen, from the Wolfi package pinned in env.yaml, with a method per generator and per output rule |

<!-- END modules -->

The workspace's `transform/crds` generator runs `go generate`, with the pinned
controller-gen on the `PATH`, in each package that has a
`//go:generate controller-gen` directive, and writes its CRD from its Go types:

```bash
dagger generate --generator=transform/crds -y
```

## Running it

<!-- BEGIN running -->

| Command                                                                                        | What it does                                                        |
| :--------------------------------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call controller-gen --help`](cmd/controller-gen)                                      | lists the functions of `controller-gen`                             |
| [`dagger generate --generator=controller-gen/bindings -y`](cmd/controller-gen/bindings.go#L41) | regenerates commands.gen.go from the pinned controller-gen          |
| `dagger generate --generator=controller-gen/wolfi-lock -y`                                     | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins, |

| Pin                                                 | Pinned by               | Verified by                                    | Value       |
| :-------------------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=controller-gen` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.23.0-r3` |

<!-- END running -->
