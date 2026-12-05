# siderolabs/talos

<!-- BEGIN modules -->

| Module     | Path                           | What it is                                                                                                                                            |
| :--------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `talosctl` | [`cmd/talosctl`](cmd/talosctl) | A Dagger module for talosctl, the Talos Linux CLI, from the siderolabs/talos signed release assets pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

Besides its modules:

- [`pkg`](pkg): Go packages: Talos's Kubernetes compatibility, fleets, and the
  marks of ports of Talos code

[`dagger-generate`](../../dagger/dagger) wrote the `talosctl` module:

```bash
dagger call dagger-generate toolchain --repo=github.com/siderolabs/talos --pkg=cmd/talosctl -y
```

The module installs `talosctl` from the Talos release asset pinned by tag and
digest in [`cmd/talosctl/env.yaml`](cmd/talosctl/env.yaml), and runs it in the
pinned Wolfi image.
[`cosign-validate/signatures`](../../sigstore/cosign#every-pin) verifies the
asset's Sigstore bundle against the Talos CI workflow
[`policy.yaml`](../../sigstore/cosign/policy.yaml) names, so the binary is the
one Talos CI built, not merely the one GitHub served.

## Running it

<!-- BEGIN running -->

| Command                                                                            | What it does                                         |
| :--------------------------------------------------------------------------------- | :--------------------------------------------------- |
| [`dagger call talosctl --help`](cmd/talosctl)                                      | lists the functions of `talosctl`                    |
| [`dagger generate --generator=talosctl/bindings -y`](cmd/talosctl/bindings.go#L38) | regenerates commands.gen.go from the pinned talosctl |

| Pin                                                                                 | Pinned by | Verified by                                                                         | Value                                                                             |
| :---------------------------------------------------------------------------------- | :-------- | :---------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------- |
| `https://github.com/siderolabs/talos.git?next`                                      | `git/git` | the commit it names, which a build checks out                                       | `v1.15.0-beta.1`                                                                  |
| `https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-amd64` | `cli/cli` | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L21) | `v1.14.7@sha256:823deb86e20d79f08d000b266e63e4bffc772ee80364ce405bad5659bcacfb18` |
| `https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-arm64` | `cli/cli` | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L21) | `v1.14.7@sha256:b5537c9e59ab60c763bee9ab476bf936ecd400799ff670e1f1e8e19182f8233a` |

<!-- END running -->
