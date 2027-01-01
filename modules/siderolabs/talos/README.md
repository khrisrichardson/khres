<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# siderolabs/talos

<!-- BEGIN modules -->

| Module            | Path                             | What it is                                                                                                                                                                            |
| :---------------- | :------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `talos`           | [`cmd/talos`](cmd/talos)         | A Dagger module that boots Talos Linux nodes as Dagger services, with nothing but Dagger on the host                                                                                  |
| `talos-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that renders Talos fleets, trees of Talos machine configuration documents composed with kustomize, one overlay per node, and keeps them in step with the pinned Talos |
| `talos-validate`  | [`cmd/validate`](cmd/validate)   | A Dagger module that checks the workspace's Talos machine configuration with talosctl                                                                                                 |
| `talosctl`        | [`cmd/talosctl`](cmd/talosctl)   | A Dagger module for talosctl, the Talos Linux CLI, from the siderolabs/talos signed release assets pinned in pinned.go, with one method per subcommand                                |

<!-- END modules -->

Besides its modules:

- [`pkg`](pkg): Go packages: Talos's Kubernetes compatibility, the Talos
  releases a workspace pins, fleets, and the marks of ports of Talos code

[`generate`](../../../.dagger/modules/generate) wrote the `talosctl` module:

```bash
dagger call generate tool --repo=github.com/siderolabs/talos \
	--pkg=cmd/talosctl --about="the Talos Linux CLI" -y
```

The module installs `talosctl` from the Talos release that
[`cmd/talosctl/pinned.go`](cmd/talosctl/pinned.go) pins, and runs it in the
pinned Wolfi image. `generate/installs` chooses how. Talos signs its release
assets, so the module installs them while their binary reaches no vulnerability
that a tagged release fixes. While it reaches one, the module builds `talosctl`
from source at the tag's commit, raising the modules that fix it, as its
[`tool.yaml`](cmd/talosctl/tool.yaml) records, and `pinned.go` says why. The
record also names the files Talos's own build writes for `talosctl` to embed:
its tag, its commit, and the registry user of the default installer image.

## talos-validate

The checks on the Talos configuration in the workspace: that of every Omni
cluster template, and that of every node of a Talos fleet, and on the releases
they run:

<!-- BEGIN checks -->

<details><summary>11 checks</summary>

| Check                                                     | What it does                                                                                   |
| :-------------------------------------------------------- | :--------------------------------------------------------------------------------------------- |
| [`talos-validate/patches`](cmd/validate/main.go#L341)     | Patches fails when a Talos config patch is not a single typed document                         |
| [`talos-validate/planted`](cmd/validate/planted.go#L77)   | Planted fails when a check of this module misses a planted problem                             |
| [`talos-validate/ports`](cmd/validate/ports.go#L45)       | Ports fails when Talos has changed a file a port copies since the release it was compared with |
| [`talos-validate/releases`](cmd/validate/releases.go#L44) | Releases fails when talosctl or the boot image is not the clusters' newest Talos               |
| `<generator>/stale`                                       | Fails when the generator would change a committed file                                         |

</details>

<!-- END checks -->

Each cluster template and each fleet is checked by checks of its own, so one
that changes reruns its own checks alone. A template is keyed by its path, and a
fleet by its root directory:

```bash
dagger check talos-validate/clusters/config --talos-validate-cluster-template=clusters/a.yaml
```

`clusters/config` renders a control plane and a worker config with
`talosctl gen config`, at the template's versions and with its cluster, control
plane and worker patches, then checks both with
`talosctl validate --mode metal --strict`. `talosctl validate` checks Kubernetes
compatibility only on a running node, so the check also asks the compatibility
package of the template's own Talos version, built from its tag:

```text
version of Kubernetes 1.38.0 is too new to be used with Talos 1.14.7
```

Omni does not check that the Talos version supports the Kubernetes version;
`clusters/config` does.

`patches` holds the configuration to the current standard. Talos 1.14 deprecates
nearly every field of the v1alpha1 config in favour of typed documents, such as
`TimeSyncConfig` or `KubeletConfig`, but warns about only a few of the fields it
deprecates, even with `--strict`. So every patch must be one typed document,
with an `apiVersion` and a `kind`, which also keeps each one small.

`clusters/next` and `fleets/next` build `talosctl` at the newest Talos tag of
any kind, betas included, pinned with its commit in
[`cmd/validate/pinned.go`](cmd/validate/pinned.go), and validate the template or
the fleet the way its `config` does, at that version, so a deprecation or a
narrower Kubernetes range fails before the release ships. With v1.15.0-beta.1 as
the next release, a Kubernetes v1.32 cluster passes `clusters/config` but fails
`clusters/next`: "version of Kubernetes 1.32.10 is too old to be used with Talos
1.15.0-beta.1".

The receipt of each notes the release it judged by. A template or a node at a
later release than that could not be judged: take a later version of this
module.

## Generators

These generators keep facts Sidero owns from being copied by hand. The first two
read the Talos release the workspace pins, the value of every pin, in YAML or
Go, that names the Talos repository: `kubernetes` through
[`pkg/compat`](pkg/compat), which builds a small program inside Talos's
machinery module at that tag, and `port` from that tag's `go.mod`.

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
- `talos-transform/kubernetes-versions` writes the same range into the rules of
  `update-policy.yaml`, for the pins of the files that its `clusters` setting
  names, one pattern a cluster. It only narrows what the rules before it allow.
  The rules stand between two comments, after the last rule someone wrote:

  ```yaml
  # BEGIN talos-transform/kubernetes-versions
  # END talos-transform/kubernetes-versions
  ```

- `talos-transform/port` holds a Go module that ports Talos code, marked
  `//talos:ports github.com/siderolabs/talos@<release>`, at the versions the
  pinned release builds with: every module its imports reach from the publishers
  of the modules it imports directly, and every module the Go module reaches
  only through those. It fails when the pins name more than one Talos release,
  since a port matches one.
- `talos-transform/schematic` writes the `${schematic.yaml}` setter, the ID of
  an Image Factory schematic, into every reference to an image built from it,
  such as an installer:
  `factory.talos.dev/metal-installer/${schematic.yaml}:${https://github.com/siderolabs/talos.git}`.
  The ID is the sha256 of the schematic's canonical YAML, computed with Image
  Factory's own `schematic` package from the nearest schematic at or above the
  reference: a YAML file of Image Factory's schema, a `customization` and an
  optional `overlay`, whatever it is named. An Image Factory reference whose
  template does not derive its ID fails, so does a setter with no schematic
  above it or two in one directory, and so does a schematic Image Factory would
  refuse. A custom schematic must also be registered with Image Factory once, by
  posting it to `/schematics`, before its images can be pulled.

Their stale checks fail when a cap, a held version or a schematic ID differs
from what Talos or Image Factory says.

## Fleets: kustomize for Talos, without Omni

Without Omni, Talos has no way to say "every node gets this, control plane nodes
also get that, and cp-1 is 10.10.0.11". kustomize does, with bases, overlays and
components, but it cannot load a document without a `metadata.name`, and Talos
documents have none. `talos-transform/render` adds each document's Talos
identity, its kind and its own name, as a `metadata.name` for the build, strips
it from the output, and writes one rendered file per node. The document that
sets a node's role has no kind either, and gets one for the build the same way.

A node is a kustomization that no other includes and whose resources and
components reach Talos documents, as Talos's `machinery/config` reads them,
wherever it is kept. Its role is the `machine.type` those documents set, and a
node that sets none fails; its name is its directory's. Talos has no typed
document for the role, so `talos-validate/fleets/config` accepts a v1alpha1
document that sets it and nothing else. That check judges every document a node
reaches, wherever it is kept, and no other file. A node's configuration goes to
`rendered/<role>/<node>.yaml` three directories above its kustomization, as
`<fleet>/nodes/<role>/<node>` puts it at `<fleet>/rendered`, and the nodes that
render to one directory are a fleet, in which two nodes of one name fail. A base
that nothing includes any longer but that sets `machine.type` is read as a node:
nothing in the files tells it from one.

```bash
dagger generate --generator=talos-transform/render -y
```

kustomize alone cannot build a fleet's nodes, so
`talos-transform/built-elsewhere` writes the fleets' directories into the
`builtElsewhere` setting of `kustomize-validate`, whose checks leave them out.
For a fleet at the workspace's root it writes its nodes' directories instead, so
every other kustomization is still built.

Each rendered file is a patch:
`talosctl gen config --with-secrets secrets.yaml --config-patch @rendered/controlplane/cp-1.yaml`
gives that node's machine config.

So a patch in the wrong place is invalid: kube-proxy's image belongs in the
control plane's patches, not in `base`, since Talos allows `KubeProxyConfig`
only on control plane machines, and `talosctl validate` fails a worker that
carries one.

## Booting a cluster

Booting a cluster runs its configuration: the nodes run inside Dagger, with
nothing else on the host, and an integration suite runs against them.

### The talos module

[`cmd/talos`](cmd/talos) runs Talos Linux nodes as Dagger services, from the
image pinned by digest in [`cmd/talos/pinned.go`](cmd/talos/pinned.go), which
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

### talos-validate/clusters/boot

For a template whose Talos version is the image's, `boot` renders a control
plane and a worker config the way `clusters/config` does, with the template's
patches, from fresh secrets each run. A template that pins another Talos could
not run, and is no finding: the template is not wrong, the image only cannot
boot it. One more patch points both at a
[discovery service](../discovery-service) of their own, in place of the public
one, so a run registers nowhere outside it. The nodes and the discovery service
run as Dagger services, and the suite runs in a container bound to the nodes. A
cluster that boots but does not pass the suite is a finding at its template,
naming the tests that failed; a node that cannot be started could not run:

```bash
dagger check talos-validate/clusters/boot
```

It takes minutes, so a pull request runs it only when it changes what it reads,
the Omni cluster templates and the patches they name, `.gitattributes` and the
integration suite, or the modules that boot the clusters. A push to main runs it
when its change since main last passed does, and the nightly run every time.

### The integration suite

[`internal/integration`](internal/integration) is a testify suite. Its setup
bootstraps etcd when given `-talos.bootstrap`, as `boot` gives it, then waits
for `talosctl health`, Sidero's own definition of a healthy cluster; if the
cluster never gets there, it logs what Kubernetes sees: each kube-system pod's
phase, its waiting and terminated containers, and the namespace's warnings. Its
tests assert what the template's patches configure, through the Talos and
Kubernetes APIs: every clock synced over NTS, the system volumes ready and the
workers' build-cache volume declared, KubeSpan enabled, every kube-system pod
running past image verification, and every node Ready. Where Talos can start
KubeSpan, a peer must also be up for every other node. Talos derives a node's
KubeSpan identity from its first physical link, and a node in a container, under
Dagger or Docker, has only a veth link, so there the peer test is skipped, by
Talos's own condition.

`boot` starts the cluster and runs the suite against it. The suite itself needs
only a reachable cluster, not Dagger. Without flags it skips, so `go test ./...`
still builds it. Against any other cluster, such as one
`talosctl cluster create` started, with `TALOSCONFIG` pointing at its client
config:

```bash
go -C internal/integration test -v ./... -args -talos.endpoint="$ENDPOINT" \
	-talos.controlplanes="$CONTROL_PLANES" -talos.workers="$WORKERS"
```

## Library

<!-- BEGIN library -->

| Package                        | What it does                                                                                                                                                                                                                                | Plain Go |
| :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | :------- |
| [`pkg/bounds`](pkg/bounds)     | Keeps the Kubernetes a cluster pins within what its Talos supports, by rules of the update policy                                                                                                                                           | no       |
| [`pkg/compat`](pkg/compat)     | Asks a Talos release which Kubernetes versions it supports, with Talos's own compatibility package, and which images a node of it runs at the Kubernetes version, with Talos's own configuration generator, so nothing here restates either | yes      |
| [`pkg/fleet`](pkg/fleet)       | Finds the workspace's Talos fleets by their documents, not by where they are kept                                                                                                                                                           | no       |
| [`pkg/port`](pkg/port)         | Reads the marks of the Go files that port Talos code                                                                                                                                                                                        | no       |
| [`pkg/releases`](pkg/releases) | Finds the Talos releases a workspace pins, in YAML and Go                                                                                                                                                                                   | no       |

<details><summary>go get modules/siderolabs/talos/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/siderolabs/talos/pkg@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/bounds</summary>

Package bounds keeps the Kubernetes a cluster pins within what its Talos
supports, by rules of the update policy.

A Talos release supports a range of Kubernetes versions, and says so itself. It
reads the Talos releases that a cluster's files pin, and limits writes the
rules.

</details>

<details><summary>pkg/compat</summary>

Package compat asks a Talos release which Kubernetes versions it supports, with
Talos's own compatibility package, and which images a node of it runs at the
Kubernetes version, with Talos's own configuration generator, so nothing here
restates either.

Each question is a small program built inside Talos's machinery module at the
Talos tag in question, the module that holds the answer for that release.

</details>

<details><summary>pkg/fleet</summary>

Package fleet finds the workspace's Talos fleets by their documents, not by
where they are kept. A node is a kustomization that no other includes and whose
resources and components reach Talos machine configuration, as Talos's own
machinery/config reads it; its role is the machine.type that configuration sets,
and its name is its directory's. An Image Factory schematic is a YAML file of
Image Factory's schema, whatever its name, and a node's rendered configuration
is a file that carries the renderer's header. The transformer that renders
fleets and the checks that validate and verify them all find fleets here, so the
rules are stated once. BuiltElsewhere names the directories of the
kustomizations that are the fleets' to build, which kustomize alone cannot.

It is a Go package, not a Dagger module, like the declaration package of
modules/khrisrichardson/khres/engine. Its types are the core API's, which every
module's unified client bindings alias.

</details>

<details><summary>pkg/port</summary>

Package port reads the marks of the Go files that port Talos code.

A port's mark names the Talos release it was last compared with, and the Talos
files it ports, one to a line below it:

```text
//talos:ports github.com/siderolabs/talos@v1.14.7
// internal/pkg/containers/image/verify/verify.go
```

The release is a review's record: it moves when someone has compared the port
with what those files hold at a newer release.

</details>

<details><summary>pkg/releases</summary>

Package releases finds the Talos releases a workspace pins, in YAML and Go.

A YAML pin is read by its setter, since a value that names a cluster's Talos may
have no marker, as an Image Factory installer whose schematic a file decides. A
pin with no setter, as a Go constant, is read by its marker.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                               | What it does                                                                             |
| :---------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------- |
| [`dagger call talos --help`](cmd/talos)                                                               | lists the functions of `talos`                                                           |
| [`dagger call talos-transform --help`](cmd/transform)                                                 | lists the functions of `talos-transform`                                                 |
| [`dagger call talos-validate --help`](cmd/validate)                                                   | lists the functions of `talos-validate`                                                  |
| [`dagger call talosctl --help`](cmd/talosctl)                                                         | lists the functions of `talosctl`                                                        |
| [`dagger check talos-validate/patches`](cmd/validate/main.go#L341)                                    | fails when a Talos config patch is not a single typed document                           |
| [`dagger check talos-validate/planted`](cmd/validate/planted.go#L77)                                  | fails when a check of this module misses a planted problem                               |
| [`dagger check talos-validate/ports`](cmd/validate/ports.go#L45)                                      | fails when Talos has changed a file a port copies since the release it was compared with |
| [`dagger check talos-validate/releases`](cmd/validate/releases.go#L44)                                | fails when talosctl or the boot image is not the clusters' newest Talos                  |
| [`dagger generate --generator=talos-transform/built-elsewhere -y`](cmd/transform/elsewhere.go#L54)    | writes the Talos fleets' directories into kustomize-validate's setting                   |
| [`dagger generate --generator=talos-transform/kubernetes -y`](cmd/transform/kubernetes.go#L93)        | caps each Kubernetes Transformer, and the images following it, at what Talos supports    |
| [`dagger generate --generator=talos-transform/kubernetes-versions -y`](cmd/transform/versions.go#L45) | holds each cluster's Kubernetes to the versions its Talos supports                       |
| [`dagger generate --generator=talos-transform/port -y`](cmd/transform/port.go#L64)                    | holds each module that ports Talos code at the versions Talos builds with                |
| [`dagger generate --generator=talos-transform/render -y`](cmd/transform/main.go#L82)                  | writes each node's configuration for every Talos fleet in the workspace                  |
| [`dagger generate --generator=talos-transform/schematic -y`](cmd/transform/schematic.go#L73)          | writes each Image Factory schematic's ID into its images' setters                        |
| [`dagger generate --generator=talosctl/bindings -y`](cmd/talosctl/bindings.go#L48)                    | regenerates commands.gen.go from the pinned talosctl                                     |

| Package                                                       | Pinned by                     | Verified by                                                                            | Value                                                                             |
| :------------------------------------------------------------ | :---------------------------- | :------------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------- |
| `pkg:github/siderolabs/talos#cmd/talosctl`                    | `git/git`, by commit          | the commit it names, which a build checks out                                          | `v1.16.0-alpha.0@sha1:88a74ecb3a85a105b670854ca3c70f1c618b35f5`                   |
| `pkg:github/siderolabs/talos?file_name=talosctl-darwin-amd64` | `cli/cli`                     | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L29)    | `v1.15.0@sha256:159d7bc16ed1bf167b695bbf452037293d9cdc5b12621b22ff3b7666e6d4b4a7` |
| `pkg:github/siderolabs/talos?file_name=talosctl-darwin-arm64` | `cli/cli`                     | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L29)    | `v1.15.0@sha256:09128abdc02211ad46ff4061fddb35e677f899b01cb4d27eb88029a0a9fe88e6` |
| `pkg:github/siderolabs/talos?file_name=talosctl-linux-amd64`  | `cli/cli`                     | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L29)    | `v1.15.0@sha256:609de34d0484df86edd70c75b6718e5de7260f11ca7b55cd68bc629d8fccd8da` |
| `pkg:github/siderolabs/talos?file_name=talosctl-linux-arm64`  | `cli/cli`                     | [keyless, by `siderolabs/talos`'s `ci.yaml`](../../sigstore/cosign/policy.yaml#L29)    | `v1.15.0@sha256:039f7b831dabb96a7811d9e7330a974e9cbf16d6e6f81406a54b1a47ec146399` |
| `pkg:oci/talos?repository_url=ghcr.io/siderolabs/talos`       | `google/go-containerregistry` | [keyless, by an `accounts.google.com` identity](../../sigstore/cosign/policy.yaml#L36) | `v1.15.0@sha256:07e884678628418eb209d0345b7163bc71613cfc174ee3efd0fa36ba3608373d` |

<!-- END running -->
