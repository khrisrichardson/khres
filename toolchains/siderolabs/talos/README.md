# siderolabs/talos

<!-- BEGIN modules -->

| Module            | Path                             | What it is                                                                                                                                                                            |
| :---------------- | :------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `talos`           | [`cmd/talos`](cmd/talos)         | A Dagger module that boots Talos Linux nodes as Dagger services, with nothing but Dagger on the host                                                                                  |
| `talos-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that renders Talos fleets, trees of Talos machine configuration documents composed with kustomize, one overlay per node, and keeps them in step with the pinned Talos |
| `talosctl`        | [`cmd/talosctl`](cmd/talosctl)   | A Dagger module for talosctl, the Talos Linux CLI, from the siderolabs/talos signed release assets pinned in env.yaml, with one method per subcommand                                 |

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

## Generators

These generators keep facts Sidero owns from being copied by hand. The first two
read the Talos release the workspace pins, the value of every pin whose setter
names the Talos repository: `kubernetes` through [`pkg/compat`](pkg/compat),
which builds a small program inside Talos's machinery module at that tag, and
`port` from that tag's `go.mod`.

- `talos-transform/kubernetes` keeps Kubernetes within what each pinned Talos
  release supports, in two files:
  - In `kubernetes.yaml`, the SemVer constraint of every Git Transformer of
    `kubernetes/kubernetes`, from the release's own compatibility package, as
    `>= <minimum>, < <bound>`: Talos 1.14 gives `>= 1.32.0, < 1.37.99`. A Talos
    upgrade moves the Kubernetes range with it.
  - In `kubernetes-images.yaml`, an image Transformer for each image a node runs
    at that Kubernetes version, as the release's configuration generator tags
    them. The Kubernetes Transformer's version caps each, so an image Talos adds
    is pinned with no list to edit here.
- `talos-transform/port` holds a Go module that ports Talos code, marked
  `//khres:ports github.com/siderolabs/talos@<release>`, at the versions the
  pinned release builds with: every module its imports reach from the publishers
  of the modules it imports directly. It fails when the pins name more than one
  Talos release, since a port matches one.
- `talos-transform/schematic` writes the `${schematic.yaml}` setter, the ID of
  an Image Factory schematic, into every reference to an image built from it,
  such as an installer:
  `factory.talos.dev/metal-installer/${schematic.yaml}:${https://github.com/siderolabs/talos.git}`.
  The ID is the sha256 of the schematic's canonical YAML, computed with Image
  Factory's own `schematic` package from the nearest `schematic.yaml` at or
  above the reference. An Image Factory reference whose template does not derive
  its ID fails, so does a setter with no schematic above it, and so does a
  schematic Image Factory would refuse. A custom schematic must also be
  registered with Image Factory once, by posting it to `/schematics`, before its
  images can be pulled.

Their stale checks fail when a cap, a held version or a schematic ID differs
from what Talos or Image Factory says.

## Fleets: kustomize for Talos, without Omni

Without Omni, Talos has no way to say "every node gets this, control plane nodes
also get that, and cp-1 is 10.10.0.11". kustomize does, with bases, overlays and
components, but it cannot load a document without a `metadata.name`, and Talos
documents have none. `talos-transform/render` adds each document's Talos
identity, its kind and its own name, as a `metadata.name` for the build, strips
it from the output, and writes one rendered file per node.

```bash
dagger generate --generator=talos-transform/render -y
```

Each rendered file is a patch:
`talosctl gen config --with-secrets secrets.yaml --config-patch @rendered/controlplane/cp-1.yaml`
gives that node's machine config.

So a patch in the wrong place is invalid: kube-proxy's image belongs in the
control plane's patches, not in `base`, since Talos allows `KubeProxyConfig`
only on control plane machines, and `talosctl validate` fails a worker that
carries one.

## Booting a cluster

Booting a cluster runs its configuration: the nodes run inside Dagger, with
nothing else on the host.

### The talos module

[`cmd/talos`](cmd/talos) runs Talos Linux nodes as Dagger services, from the
image pinned by digest in [`cmd/talos/env.yaml`](cmd/talos/env.yaml), which
`cosign-validate/signatures` verifies Sidero Labs signed. `talos pinned` prints
the pinned image's Talos version, and `talos node` returns a node for a machine
config and a hostname, to bind to the services it needs and then start.

A node runs the way `talosctl cluster create` runs one on Docker, in
`pkg/provision/providers/docker/node.go` of Talos: on the container platform,
its machine config in `USERDATA`, with root capabilities, tmpfs at `/run`,
`/system` and `/tmp`, and fresh EPHEMERAL and STATE directories. Docker also
mounts volumes over `/opt`, `/etc/cni` and the other directories Talos overlays,
but only because its root filesystem is read-only, and Docker fills a new volume
with the image's files. A Dagger mount starts empty and would hide the image's
`/opt`, with the CNI plugins in it, so those directories stay as the image has
them, on Dagger's writable root filesystem. Docker writes `/etc/hostname` and
Dagger does not, so the node is given one.

Dagger binds a service to a container as an `/etc/hosts` entry, but Talos
replaces `/etc/hosts` with its own, built from its machine config, so a node
would resolve no service it is bound to. So the node's entrypoint is
[`userdata`](cmd/talos/userdata), a small program in front of Talos's
`/sbin/init`: it appends a `StaticHostConfig` document to the config in
`USERDATA` for each binding, and one that names the node itself, then executes
`/sbin/init` in its place, as PID 1. A node therefore reaches a service by the
alias it is bound under: a config names `http://discovery-service:3000` or
`https://controlplane:6443`, and the node is bound to a service under that name.

## Running it

<!-- BEGIN running -->

| Command                                                                                        | What it does                                                                          |
| :--------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------ |
| [`dagger call talos --help`](cmd/talos)                                                        | lists the functions of `talos`                                                        |
| [`dagger call talos-transform --help`](cmd/transform)                                          | lists the functions of `talos-transform`                                              |
| [`dagger call talosctl --help`](cmd/talosctl)                                                  | lists the functions of `talosctl`                                                     |
| [`dagger generate --generator=talos-transform/kubernetes -y`](cmd/transform/kubernetes.go#L85) | caps each Kubernetes Transformer, and the images following it, at what Talos supports |
| [`dagger generate --generator=talos-transform/port -y`](cmd/transform/port.go#L54)             | holds each module that ports Talos code at the versions Talos builds with             |
| [`dagger generate --generator=talos-transform/render -y`](cmd/transform/main.go#L59)           | writes each node's configuration for every Talos fleet in the workspace               |
| [`dagger generate --generator=talos-transform/schematic -y`](cmd/transform/schematic.go#L67)   | writes each Image Factory schematic's ID into its images' setters                     |
| [`dagger generate --generator=talosctl/bindings -y`](cmd/talosctl/bindings.go#L38)             | regenerates commands.gen.go from the pinned talosctl                                  |

| Pin                                                                                 | Pinned by                     | Verified by                                                                                                    | Value                                                                             |
| :---------------------------------------------------------------------------------- | :---------------------------- | :------------------------------------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------- |
| `ghcr.io/siderolabs/talos`                                                          | `google/go-containerregistry` | [keyless, by an `accounts.google.com` identity](../../../clusters/patches/cluster/image-verification.yaml#L13) | `v1.14.7@sha256:cf23135c4dc42f4031f6e68af92e312f2a1540c4071005d47ed82dbd58201cc3` |
| `https://github.com/siderolabs/talos.git?next`                                      | `git/git`                     | the commit it names, which a build checks out                                                                  | `v1.15.0-beta.1`                                                                  |
| `https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-amd64` | `cli/cli`                     | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L21)                            | `v1.14.7@sha256:823deb86e20d79f08d000b266e63e4bffc772ee80364ce405bad5659bcacfb18` |
| `https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-arm64` | `cli/cli`                     | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L21)                            | `v1.14.7@sha256:b5537c9e59ab60c763bee9ab476bf936ecd400799ff670e1f1e8e19182f8233a` |

<!-- END running -->
