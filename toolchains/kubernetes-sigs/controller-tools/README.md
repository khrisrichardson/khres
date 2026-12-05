# kubernetes-sigs/controller-tools

<!-- BEGIN modules -->

| Module           | Path                                       | What it is                                                                                                                     |
| :--------------- | :----------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- |
| `controller-gen` | [`cmd/controller-gen`](cmd/controller-gen) | A Dagger module for controller-gen, from the Wolfi package pinned in env.yaml, with a method per generator and per output rule |

<!-- END modules -->

`go generate`, with the pinned controller-gen on the `PATH`, writes the CRD of a
package that has a `//go:generate controller-gen` directive from its Go types:

```bash
dagger generate --generator=controller-gen/bindings -y # after the pinned version changes
```

## Running it

<!-- BEGIN running -->

| Command                                                                                        | What it does                                               |
| :--------------------------------------------------------------------------------------------- | :--------------------------------------------------------- |
| [`dagger call controller-gen --help`](cmd/controller-gen)                                      | lists the functions of `controller-gen`                    |
| [`dagger generate --generator=controller-gen/bindings -y`](cmd/controller-gen/bindings.go#L32) | regenerates commands.gen.go from the pinned controller-gen |

| Pin                                                 | Pinned by               | Verified by                                    | Value       |
| :-------------------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=controller-gen` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.23.0-r2` |

<!-- END running -->
