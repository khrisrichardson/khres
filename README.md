# khres

[![check](https://github.com/khrisrichardson/khres/actions/workflows/check.yaml/badge.svg?branch=main)](https://github.com/khrisrichardson/khres/actions/workflows/check.yaml?query=branch%3Amain)

khres is the build of a Go and Kubernetes repository and of the Talos clusters
it describes, written as [Dagger](https://dagger.io) modules: small Go programs,
each of which runs one tool in a container built from pinned inputs. One
command, `dagger check`, runs every check on a laptop; CI runs the checks a
change reaches, one module's to a job, and holds every generated file to what
its generator writes. It fails when a Talos release is coming that the clusters
would not survive, an image is one no node would accept, a pin floats, or a
generated file drifts from its source. This repository is the one it builds.

It shares ground with [kres](https://github.com/siderolabs/kres), Sidero Labs'
tool that renders a repository's build from one `.kres.yaml`, and the name nods
to it. Where the two meet, khres follows kres's conventions: gofumpt, Talos's
commit policy, and checks that pass on kres's own repository unchanged. Another
repository adopts a module by naming it in a `dagger.toml` of its own, and can
try one first with no change to it
([the demo](docs/demo#2-khres-runs-against-kres)). Why Dagger, and at what cost,
is the decision
[the build is Dagger modules](docs/decisions/0001-the-build-is-dagger-modules.md).

Nothing but `dagger` and a container runtime is needed on the host. Every tool,
from the Go toolchain to golangci-lint and talosctl, runs at a version pinned
here, and every image published here is signed, rebuilt bit-for-bit, and
attested with its SBOM, CBOM, VEX and SLSA provenance. It builds on:

<!-- BEGIN versions -->

- Dagger: v1.0.0-beta.32
- Go: 1.27.5
- Talos: v1.14.8

<!-- END versions -->

## How it is organized

An arrow leads from each part to a part it uses:

```mermaid
flowchart TD
    ci["CI<br/>plan, check, reconcile, then publish"]
    checks["checks<br/>*-validate, */stale"]
    transform["transform<br/>pins, update, format, crds, docs"]
    clusters["clusters<br/>Talos and Omni configuration"]
    krm["KRM library and pin transformers<br/>kustomize, git, apk-tools, ..."]
    toolchains["toolchains and services<br/>golang, golangci-lint, cosign, talosctl, omni, ..."]
    writers["writers<br/>dagger-generate, cobra, kingpin"]
    wolfi["Wolfi containers<br/>wolfi-dev/os"]
    lib["workspace library<br/>dagger/dagger/pkg"]
    setters["setters library<br/>kptdev/krm-functions-catalog/pkg"]
    ci -->|runs| checks
    ci -->|publishes the images of| krm
    checks -->|validate| clusters
    checks --> toolchains
    transform -->|moves the pins of| clusters
    transform --> krm
    transform --> toolchains
    lib --> krm
    toolchains -->|bindings written by| writers
    toolchains --> wolfi
    toolchains --> lib
    lib --> setters
    krm --> setters
```

The top level holds what the workspace manages and how:

- [`modules/`](modules), every module, under the upstream project it wraps;
- [`.dagger/modules/transform`](.dagger/modules/transform), one of the
  workspace's own modules, with the generators that span every project, such as
  `transform/docs` and `transform/format`;
- [`.dagger/modules/reconcile`](.dagger/modules/reconcile), the other, which
  runs every module's generators to a fixed point and plans the checks a change
  reaches;
- [`clusters/`](clusters), the Talos and Omni configuration;
- [`examples/setters/`](examples/setters), setters of every kind, out of date on
  purpose, to run a pin transformer on;
- [`docs/decisions/`](docs/decisions), the decisions that shape it, with what
  each was weighed against;
- [`docs/demo/`](docs/demo), each part at work;
- [`docs/gaps.md`](docs/gaps.md), what no check holds yet;
- [`docs/glossary.md`](docs/glossary.md), one word for each concept, and where
  each comes from;
- [`docs/threat-model.md`](docs/threat-model.md), what the engine trusts, and
  what holds each boundary;
- [`.devcontainer/`](.devcontainer), a dev container with the pinned Dagger CLI;
- [`.github/workflows/`](.github/workflows), CI, which runs the checks a change
  reaches, the cluster boot among them, reconciles the generated files, creates
  the Omni cluster and publishes the KRM function images.

Inside `modules/`, each project, such as `golang/go` or `siderolabs/talos`,
holds in `cmd/` one module per job, named by the kind of job:

| Kind      | Module                                                                                    | What it does                                                                                                      | Runs as                                                         |
| :-------- | :---------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------- | :-------------------------------------------------------------- |
| Toolchain | `cmd/<tool>`, e.g. `cosign`, `talosctl`                                                   | The tool itself, built or installed at a pinned version, with one method per subcommand where it has them         | `dagger call <tool> ...`                                        |
| Service   | `cmd/<server>`, e.g. `dex`, `omni`                                                        | A server at a pinned version, which other modules bind                                                            | `dagger call <server> service up`, or bound by another module   |
| Check     | `cmd/validate`, e.g. `go-validate`                                                        | Fails when the workspace breaks a rule                                                                            | `dagger check`                                                  |
| Generator | `cmd/transform`, e.g. `talos-transform`, or `cmd/transform/.dagger` beside a KRM function | Returns a diff that brings files up to date; its `*/stale` check, or in CI a reconcile, is its validation         | `dagger generate`                                               |
| Writer    | `cmd/generate`, e.g. `cobra-generate`                                                     | Writes code for other modules: a toolchain's bindings, or, for `dagger-generate`, whole modules and `dagger.toml` | `dagger call`, `dagger generate`, or another module's generator |

The [modules README](modules) gives each kind's contract, which the `daggerkind`
linter checks, and how a project lays out its modules and its pins.

The words used here:

- **Check**: a Dagger function marked `+check`; `dagger check` runs them all.
- **Generator**: a function marked `+generate`, which returns the changes that
  bring files up to date; `dagger generate` applies them. Each but those that
  read the network has a **stale check**, `<generator>/stale`, which fails when
  it would change a committed file.
- **Pin**: a value in a YAML file, such as an image's tag and digest, with a
  `# kpt-set` comment, its **setter**, that names where the value comes from.
- **Pin transformer**: a KRM function, a program kustomize runs over YAML, that
  resolves each setter of one kind of source, such as Git tags or images, and
  rewrites the value. `transform/pins` runs them all.
- **Wolfi**: the Linux distribution every toolchain runs on, whose packages are
  pinned by exact version.
- **SBOM, CBOM, VEX**: what each published image is attested with: its packages,
  the cryptography it can run, and which known vulnerabilities affect it.

## What to read first

Each of these stands alone, with its tests:

- [`talos-validate`](modules/siderolabs/talos#talos-validate): every cluster's
  machine configuration, validated with Talos's own code, at the pinned release
  and the next one.
- [`cosign-validate`](modules/sigstore/cosign#cosign-validate): every image the
  clusters run, verified as a Talos node verifies it, before any node does.
- [The KRM library](modules/kubernetes-sigs/kustomize#the-krm-library) and the
  [`git/git`](modules/git/git) transformer: pins kept current by typed, fuzzed
  Go that runs with `go test` alone.

Six parts carry the design: the workspace library, the toolchain generator and
the workspace's layout, the KRM library, the `git/git` transformer, `transform`,
and CI. The rest follow one of them: each pin transformer is laid out as
`git/git` is, and each toolchain as the [modules README](modules) says.

[Principles](#principles) lists what every check holds, and
[the decisions](docs/decisions) why, each against the option it was weighed
with.

About a third of the files are a generator's output, which GitHub collapses in a
diff: [`.gitattributes`](.gitattributes) marks them `linguist-generated`, and a
stale check fails when one no longer matches its sources. This lists the rest,
the files written by hand:

```bash
git ls-files | git check-attr --stdin linguist-generated |
	awk -F': ' '$3 == "unspecified" { print $1 }'
```

## Getting started

Install the Dagger CLI of the release listed above, the one `targetVersion` in
[`dagger.toml`](dagger.toml) names: the modules are generated for it, and a CLI
of another release may not speak to them. Dagger runs its engine in a container,
so the host needs Docker, or another container runtime Dagger supports. Then,
from a clone:

```bash
dagger check -l                                  # list every check
dagger check                                     # run them all
dagger check golangci-lint-validate/modules/lint # run one
```

A check or generator is named `<module>/<function>`, as `dagger check -l` and
`dagger generate -l` list them, and
`dagger generate --generator=transform/docs -y` runs one generator and applies
its changes without asking. The first run downloads and builds every pinned
tool, which takes about 40 minutes on a 12-CPU machine; later runs redo only
what a change touched. No check needs credentials: they read public registries
and sources, and a few read vulnerability databases and signatures as they run
(see [the gaps](docs/gaps.md)).

Or open the repository in its [dev container](.devcontainer), which has the
Dagger CLI of that release and starts the engine CI pins beside it.

### Without Dagger

Much of the logic is plain Go, in modules that depend on none of Dagger's code,
as the [importvet rules](modules/siderolabs/importvet) enforce for the KRM
functions and their library. Each builds and tests with a Go toolchain alone, as
`go list` finds them:

<!-- BEGIN plaingo -->

| Go module                                                                                                              |
| :--------------------------------------------------------------------------------------------------------------------- |
| [`modules/alpinelinux/apk-tools`](modules/alpinelinux/apk-tools)                                                       |
| [`modules/cli/cli`](modules/cli/cli)                                                                                   |
| [`modules/coderabbitai/coderabbit`](modules/coderabbitai/coderabbit)                                                   |
| [`modules/conventional-commits/conventionalcommits.org/pkg`](modules/conventional-commits/conventionalcommits.org/pkg) |
| [`modules/git/git`](modules/git/git)                                                                                   |
| [`modules/golang/go/pkg`](modules/golang/go/pkg)                                                                       |
| [`modules/golang/vuln/pkg`](modules/golang/vuln/pkg)                                                                   |
| [`modules/golangci/golangci-lint/cmd/golangci-lint/linters`](modules/golangci/golangci-lint/cmd/golangci-lint/linters) |
| [`modules/google/go-containerregistry`](modules/google/go-containerregistry)                                           |
| [`modules/google/osv.dev/pkg`](modules/google/osv.dev/pkg)                                                             |
| [`modules/khrisrichardson/khres/pkg`](modules/khrisrichardson/khres/pkg)                                               |
| [`modules/kptdev/krm-functions-catalog/pkg`](modules/kptdev/krm-functions-catalog/pkg)                                 |
| [`modules/kubernetes-sigs/kustomize/cmd/transform`](modules/kubernetes-sigs/kustomize/cmd/transform)                   |
| [`modules/kubernetes-sigs/kustomize`](modules/kubernetes-sigs/kustomize)                                               |
| [`modules/npm/cli`](modules/npm/cli)                                                                                   |
| [`modules/open-telemetry/opentelemetry-collector`](modules/open-telemetry/opentelemetry-collector)                     |
| [`modules/rust-lang/cargo`](modules/rust-lang/cargo)                                                                   |
| [`modules/siderolabs/talos/internal/integration`](modules/siderolabs/talos/internal/integration)                       |
| [`modules/yaml/go-yaml/pkg`](modules/yaml/go-yaml/pkg)                                                                 |

<!-- END plaingo -->

A [pin transformer](modules#pin-transformer), with the KRM library it is built
on:

```bash
cd modules/git/git && go test ./...
```

A pin transformer also runs under your own kustomize, as an exec function built
with `go build ./cmd/transform`, or as the container function CI publishes, to
hydrate a package: it rewrites the pins in the files, for review and a commit,
as `transform/pins` does here. See [`git/git`](modules/git/git#running-it). What
needs Dagger is the rest: the toolchains, the checks that run them, and the
generators.

## Principles

Three properties, each held by a check rather than by convention. A claim here
that no check enforces is listed, with why, in [the gaps](docs/gaps.md).

### Immutable

- Every input is pinned to one exact artifact: images by tag and digest, Wolfi
  packages by exact version, GitHub release assets by tag and digest, npm
  packages by integrity hash, crates by version and the index checksum with
  `cargo install --locked`, Go modules by `go.sum`. `transform/pins` moves the
  pins; nothing floats between runs, and `cosign-validate/signatures` fails on
  an image or release asset pinned by tag alone.
- `kustomize-validate/reproducible` builds every KRM function image as it
  ordinarily builds and again from scratch, sharing no cache, and fails unless
  the binaries and the images are identical. So a published image can be rebuilt
  from its source and compared.
- What is published is consumed by digest. The example package pins the
  `git/git` function's image by the digest its source builds, and
  `kustomize-transform/examples/stale` fails when the two differ. CI publishes
  every function's image to ghcr.io with each weekly release, signed keyless as
  its workflow, so the example runs without anything built.
- Talos machine configuration is rendered from typed documents and patches, not
  edited: `talos-transform/render/stale` fails when a rendered node differs from
  what its sources render.

### Declarative

- A pin's rule sits on the line it updates: the `# kpt-set` setter names the
  source and the part of the version it takes. Explicit `Transformer` resources
  are typed, with a CRD whose schema they are validated against.
- The clusters are Talos 1.14 typed documents and Omni cluster templates,
  validated by Talos's and Omni's own code: `talos-validate/clusters`,
  `talos-validate/patches`, `talos-validate/fleets` and
  `omni-validate/templates`. `talos-validate/next` checks them against the next
  Talos release before it ships.
- Files only a generator writes are marked in `.gitattributes`, as well as in
  their generator's `workspace.Files`. Each is held by its generator, and the
  formatters and linters skip them.
- The layering of the transformer APIs and the shared KRM library is written
  into each module's `.importvet.yaml` by `importvet-transform/rules`, from the
  pin transformers kustomize finds, and enforced, transitively, by
  `importvet-validate/imports`.

### Secure by default

- The KRM function images hold the function and CA certificates and nothing
  else: no shell, no package manager. `grype-validate/images` fails on any
  vulnerability with a fix. Every toolchain runs on one base, Wolfi, chosen on
  that scan.
- The images are signed by digest, with their SPDX SBOM, a CycloneDX CBOM of
  their cryptography and an OpenVEX document as signed attestations, and with
  SLSA build provenance that GitHub's attestation service signs for the reusable
  workflow that built them. The clusters require signed images through Talos's
  `ImageVerificationConfig`, and `cosign-validate/signatures` verifies every
  image a node runs the way Talos does. It also holds every image and GitHub
  release asset the workspace pins to one policy of who may sign it, and fails
  on one no rule names a signer or reason for.
- Every install is verified:

  | Install                       | Verified against                                                                                                                         |
  | :---------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------- |
  | Wolfi packages                | Wolfi's signing keys, which apk trusts from the wolfi-base image, pinned by digest                                                       |
  | npm packages                  | their registry signatures and provenance; no lifecycle script runs                                                                       |
  | crates                        | the index checksums                                                                                                                      |
  | Go modules                    | `go.sum`, each new line of which is checked against Go's checksum database when `transform/update` moves a pin                           |
  | talosctl, a GitHub release    | its pinned digest, whose keyless signature by Talos CI at a release tag `cosign-validate/signatures` verifies once, not on every install |
  | the Dagger CLI and ShellCheck | their pinned digests alone, since their makers sign neither, as [the gaps](docs/gaps.md) say                                             |

  The `apk-tools` transformer, which resolves each package pin, trusts only keys
  this repository embeds, each checked against its upstream copy.

- `vuln-validate/binaries` reads every prebuilt binary the pins name, and fails
  on a reachable vulnerability a tagged release fixes. The few no release fixes
  are accepted with a reason, in
  [`accepted.yaml`](modules/golang/vuln/accepted.yaml), whose table
  [`golang/vuln`](modules/golang/vuln) shows.
- `vuln-validate/modules/vulnerabilities` and
  `golangci-lint-validate/modules/lint`, whose linters include gosec, run on
  every Go module, and `go-validate/replaces` fails on a `replace` without its
  reason.
- `betterleaks-validate/secrets` fails on a secret in any file Git would commit,
  printing where it is with the secret redacted.

So trust runs one way: every input is verified against who must have made it
before it runs, and every output is signed as the workflow that made it, for
whoever runs it next.

## Pins

Every version the workspace pins, one row per setter, read from the `# kpt-set`
comments. `transform/pins` moves them, but for those derived from a file of the
workspace, which the generator that derives them writes:
`dagger-generate/engine` from `dagger.toml`, and `talos-transform/schematic`
from `schematic.yaml`.

<!-- BEGIN pins -->

<details><summary>70 pins</summary>

| Pin                                                                                                      | Pinned by                                           | Verified by                                                                                                                    | Value                                                                                                                                                             | In                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| :------------------------------------------------------------------------------------------------------- | :-------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cgr.dev/chainguard/wolfi-base`                                                                          | `google/go-containerregistry`                       | [keyless, by `chainguard-images/images`'s `release.yaml`](modules/sigstore/cosign/policy.yaml#L18)                             | `latest@sha256:349d1adbd25aa286f696c7b98fecf82e61949dffb6bc10f408958125ef678464`                                                                                  | [`modules/wolfi-dev/os/cmd/wolfi/env.yaml`](modules/wolfi-dev/os/cmd/wolfi/env.yaml)                                                                                                                                                                                                                                                                                                                                                                             |
| `cgr.dev/chainguard/wolfi-base?name:tag@digest`                                                          | `google/go-containerregistry`                       | [keyless, by `chainguard-images/images`'s `release.yaml`](modules/sigstore/cosign/policy.yaml#L18)                             | `cgr.dev/chainguard/wolfi-base:latest@sha256:349d1adbd25aa286f696c7b98fecf82e61949dffb6bc10f408958125ef678464`                                                    | [`.devcontainer/compose.yaml`](.devcontainer/compose.yaml)                                                                                                                                                                                                                                                                                                                                                                                                       |
| `dagger.toml`                                                                                            | derived from `dagger.toml`                          | its source, `dagger.toml`                                                                                                      | `v1.0.0-beta.32`                                                                                                                                                  | [`.devcontainer/compose.yaml`](.devcontainer/compose.yaml), [`.devcontainer/install.yaml`](.devcontainer/install.yaml), [`.github/workflows/check.yaml`](.github/workflows/check.yaml), [`.github/workflows/omni.yaml`](.github/workflows/omni.yaml), [`.github/workflows/publish.yaml`](.github/workflows/publish.yaml), [`.github/workflows/release.yaml`](.github/workflows/release.yaml), [`.github/workflows/upgrade.yaml`](.github/workflows/upgrade.yaml) |
| `dagger.toml@digest`                                                                                     | an image digest, derived from `dagger.toml`         | its source, `dagger.toml`                                                                                                      | `sha256:ac2122a679df84de06ab841a92a4255580e6b1262538a8b684b3087b4c483ee3`                                                                                         | [`.devcontainer/compose.yaml`](.devcontainer/compose.yaml), [`.github/workflows/check.yaml`](.github/workflows/check.yaml), [`.github/workflows/omni.yaml`](.github/workflows/omni.yaml), [`.github/workflows/publish.yaml`](.github/workflows/publish.yaml), [`.github/workflows/release.yaml`](.github/workflows/release.yaml), [`.github/workflows/upgrade.yaml`](.github/workflows/upgrade.yaml)                                                             |
| `dagger.toml@linux/amd64`                                                                                | a CLI archive's SHA-256, derived from `dagger.toml` | its source, `dagger.toml`                                                                                                      | `ca856b5ef26d4c5e425c4cdc276d7112128022ca327d0442bd3743eec61da021`                                                                                                | [`.devcontainer/install.yaml`](.devcontainer/install.yaml), [`.github/workflows/check.yaml`](.github/workflows/check.yaml), [`.github/workflows/omni.yaml`](.github/workflows/omni.yaml), [`.github/workflows/publish.yaml`](.github/workflows/publish.yaml), [`.github/workflows/release.yaml`](.github/workflows/release.yaml), [`.github/workflows/upgrade.yaml`](.github/workflows/upgrade.yaml)                                                             |
| `dagger.toml@linux/arm64`                                                                                | a CLI archive's SHA-256, derived from `dagger.toml` | its source, `dagger.toml`                                                                                                      | `0df8f23f40218a8b3f475a7c439af0e40dfe6cddbbb129b02e0b97e71408513d`                                                                                                | [`.devcontainer/install.yaml`](.devcontainer/install.yaml)                                                                                                                                                                                                                                                                                                                                                                                                       |
| `ghcr.io/dexidp/dex`                                                                                     | `google/go-containerregistry`                       | [keyless, by `dexidp/dex`'s `artifacts.yaml`](modules/sigstore/cosign/policy.yaml#L30)                                         | `v2.46.1@sha256:65b72ca0f4b0bf6d4ada84ec21da8851782563404ac7b8f926923d27ceced9ab`                                                                                 | [`modules/dexidp/dex/cmd/dex/env.yaml`](modules/dexidp/dex/cmd/dex/env.yaml)                                                                                                                                                                                                                                                                                                                                                                                     |
| `ghcr.io/open-telemetry/opentelemetry-collector-releases/opentelemetry-collector?name:tag@digest`        | `google/go-containerregistry`                       | [keyless, by `open-telemetry/opentelemetry-collector-releases`'s `base-release.yaml`](modules/sigstore/cosign/policy.yaml#L51) | `ghcr.io/open-telemetry/opentelemetry-collector-releases/opentelemetry-collector:0.167.0@sha256:5aa3a4501ec3748a48ec7bc1558ce8803d8250f3f859cd8fbc789f3f771dac83` | [`.github/actions/dagger/action.yml`](.github/actions/dagger/action.yml)                                                                                                                                                                                                                                                                                                                                                                                         |
| `ghcr.io/siderolabs/discovery-service`                                                                   | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L13)                          | `v1.1.4@sha256:fea20481e880be858e2695bb913f102b34c099f2d1c66bcbcc1c62989201e36e`                                                                                  | [`modules/siderolabs/discovery-service/cmd/discovery-service/env.yaml`](modules/siderolabs/discovery-service/cmd/discovery-service/env.yaml)                                                                                                                                                                                                                                                                                                                     |
| `ghcr.io/siderolabs/image-factory`                                                                       | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L13)                          | `v1.8.0@sha256:f281a1e56195c0fb5bac8e8fd584613f9693796324691d64ce6df1861593454c`                                                                                  | [`modules/siderolabs/image-factory/cmd/image-factory/env.yaml`](modules/siderolabs/image-factory/cmd/image-factory/env.yaml)                                                                                                                                                                                                                                                                                                                                     |
| `ghcr.io/siderolabs/kubelet?name:tag@digest`                                                             | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L13)                          | `ghcr.io/siderolabs/kubelet:v1.37.4@sha256:fd044185da778d850533eb5b5c5ce0fde12c5265efea8b3f9857cc3c301cb87a`                                                      | [`clusters/lab/base/kubelet.yaml`](clusters/lab/base/kubelet.yaml)                                                                                                                                                                                                                                                                                                                                                                                               |
| `ghcr.io/siderolabs/omni`                                                                                | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L13)                          | `v1.14.2@sha256:aac37fed053b1a99646b90c355bea3b8c623ea314477d3e44033ccbd2ca7bdad`                                                                                 | [`modules/siderolabs/omni/cmd/omni/env.yaml`](modules/siderolabs/omni/cmd/omni/env.yaml)                                                                                                                                                                                                                                                                                                                                                                         |
| `ghcr.io/siderolabs/talos`                                                                               | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L13)                          | `v1.14.8@sha256:3d5d3cc018e576651eeaa7e8175bce485baa96d522d17676510d3ec17b8d87b5`                                                                                 | [`modules/siderolabs/talos/cmd/talos/env.yaml`](modules/siderolabs/talos/cmd/talos/env.yaml)                                                                                                                                                                                                                                                                                                                                                                     |
| `https://cli.coderabbit.ai/releases/latest/coderabbit-linux-arm64.zip`                                   | `coderabbitai/coderabbit`                           | [unsigned: its digest alone](modules/sigstore/cosign/policy.yaml#L61)                                                          | `0.9.9@sha256:3e0118d8d73710e5f287ae81e6be38448d79e2dc7c3c5521a2f1d11f708cb03e`                                                                                   | [`modules/coderabbitai/coderabbit/cmd/coderabbit/env.yaml`](modules/coderabbitai/coderabbit/cmd/coderabbit/env.yaml)                                                                                                                                                                                                                                                                                                                                             |
| `https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip`                                     | `coderabbitai/coderabbit`                           | [unsigned: its digest alone](modules/sigstore/cosign/policy.yaml#L61)                                                          | `0.9.9@sha256:c3ad77b04571e74ae76649bbd861fb5f74a0167f567365f39ff13f7df09c0e2d`                                                                                   | [`modules/coderabbitai/coderabbit/cmd/coderabbit/env.yaml`](modules/coderabbitai/coderabbit/cmd/coderabbit/env.yaml)                                                                                                                                                                                                                                                                                                                                             |
| `https://crates.io/crates/taplo-cli`                                                                     | `rust-lang/cargo`                                   | the checksum the crates                                                                                                        | `0.10.0`                                                                                                                                                          | [`modules/tamasfe/taplo/cmd/taplo/env.yaml`](modules/tamasfe/taplo/cmd/taplo/env.yaml)                                                                                                                                                                                                                                                                                                                                                                           |
| `https://github.com/actions/attest.git?ref/hash/string`                                                  | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `1e69f48acb82d1966a394da916b4c1698aa569d6`                                                                                                                        | [`.github/workflows/publish.yaml`](.github/workflows/publish.yaml)                                                                                                                                                                                                                                                                                                                                                                                               |
| `https://github.com/actions/cache.git?ref/hash/string`                                                   | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `55cc8345863c7cc4c66a329aec7e433d2d1c52a9`                                                                                                                        | [`.github/actions/dagger/action.yml`](.github/actions/dagger/action.yml), [`.github/actions/dagger/save/action.yml`](.github/actions/dagger/save/action.yml)                                                                                                                                                                                                                                                                                                     |
| `https://github.com/actions/checkout.git?ref/hash/string`                                                | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `3d3c42e5aac5ba805825da76410c181273ba90b1`                                                                                                                        | [`.github/workflows/check.yaml`](.github/workflows/check.yaml), [`.github/workflows/codeql.yaml`](.github/workflows/codeql.yaml), [`.github/workflows/omni.yaml`](.github/workflows/omni.yaml), [`.github/workflows/publish.yaml`](.github/workflows/publish.yaml), [`.github/workflows/release.yaml`](.github/workflows/release.yaml), [`.github/workflows/upgrade.yaml`](.github/workflows/upgrade.yaml)                                                       |
| `https://github.com/actions/create-github-app-token.git?ref/hash/string`                                 | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `f418cff399f7aef4c2f0ad47e25ca7a6abbdd6fc`                                                                                                                        | [`.github/workflows/upgrade.yaml`](.github/workflows/upgrade.yaml)                                                                                                                                                                                                                                                                                                                                                                                               |
| `https://github.com/actions/download-artifact.git?ref/hash/string`                                       | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `9000827ccba6bdab643e8b6fd33ac0654aef8333`                                                                                                                        | [`.github/workflows/check.yaml`](.github/workflows/check.yaml)                                                                                                                                                                                                                                                                                                                                                                                                   |
| `https://github.com/actions/upload-artifact.git?ref/hash/string`                                         | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `cf430e030ddbb5b0abf93d22962f4752f3646cd9`                                                                                                                        | [`.github/actions/dagger/traced/action.yml`](.github/actions/dagger/traced/action.yml), [`.github/workflows/check.yaml`](.github/workflows/check.yaml)                                                                                                                                                                                                                                                                                                           |
| `https://github.com/betterleaks/betterleaks.git`                                                         | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v1.10.1@sha1:39d5bdcf34db54e944facac5cf6e8b03db5e2b99`                                                                                                           | [`modules/betterleaks/betterleaks/cmd/betterleaks/env.yaml`](modules/betterleaks/betterleaks/cmd/betterleaks/env.yaml)                                                                                                                                                                                                                                                                                                                                           |
| `https://github.com/cbomkit/cbomkit-theia.git`                                                           | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v1.3.0@sha1:387eaa419b7c810c34677c7e7ea2f0ae5623eb25`                                                                                                            | [`modules/cbomkit/cbomkit-theia/cmd/cbomkit-theia/env.yaml`](modules/cbomkit/cbomkit-theia/cmd/cbomkit-theia/env.yaml)                                                                                                                                                                                                                                                                                                                                           |
| `https://github.com/github/codeql-action.git?ref/hash/string`                                            | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `819595899d1cfe1cc8699600736abce75d59edb3`                                                                                                                        | [`.github/workflows/codeql.yaml`](.github/workflows/codeql.yaml)                                                                                                                                                                                                                                                                                                                                                                                                 |
| `https://github.com/github/codeql-action/releases/latest/download/codeql-bundle-actions-linux64.tar.zst` | `cli/cli`                                           | [unsigned: its digest alone](modules/sigstore/cosign/policy.yaml#L45)                                                          | `codeql-bundle-v2.27.6@sha256:3cbe676d1ed731d0befbdc9fb6637c8957e8e3ac389adbc3d75a6cb9f2cc20cc`                                                                   | [`modules/github/codeql-action/cmd/codeql/env.yaml`](modules/github/codeql-action/cmd/codeql/env.yaml)                                                                                                                                                                                                                                                                                                                                                           |
| `https://github.com/github/codeql-action/releases/latest/download/codeql-bundle-go-linux64.tar.zst`      | `cli/cli`                                           | [unsigned: its digest alone](modules/sigstore/cosign/policy.yaml#L45)                                                          | `codeql-bundle-v2.27.6@sha256:518c5c2797288c133f5f55126f5f456b9f5ad059ba326413171c7bf139ad23d5`                                                                   | [`modules/github/codeql-action/cmd/codeql/env.yaml`](modules/github/codeql-action/cmd/codeql/env.yaml)                                                                                                                                                                                                                                                                                                                                                           |
| `https://github.com/golang/tools.git`                                                                    | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v0.54.0@sha1:840f0b128bba02bc898c33841327542134e2b421`                                                                                                           | [`modules/golang/tools/cmd/deadcode/env.yaml`](modules/golang/tools/cmd/deadcode/env.yaml)                                                                                                                                                                                                                                                                                                                                                                       |
| `https://github.com/koalaman/shellcheck/releases/latest/download/shellcheck-*.linux.aarch64.tar.gz`      | `cli/cli`                                           | [unsigned: its digest alone](modules/sigstore/cosign/policy.yaml#L39)                                                          | `v0.12.0@sha256:67c620344c90f87fe229844d537bc45499c9e6bb93efeb136d0ccf05b6f51aed`                                                                                 | [`modules/koalaman/shellcheck/cmd/shellcheck/env.yaml`](modules/koalaman/shellcheck/cmd/shellcheck/env.yaml)                                                                                                                                                                                                                                                                                                                                                     |
| `https://github.com/koalaman/shellcheck/releases/latest/download/shellcheck-*.linux.x86_64.tar.gz`       | `cli/cli`                                           | [unsigned: its digest alone](modules/sigstore/cosign/policy.yaml#L39)                                                          | `v0.12.0@sha256:11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e`                                                                                 | [`modules/koalaman/shellcheck/cmd/shellcheck/env.yaml`](modules/koalaman/shellcheck/cmd/shellcheck/env.yaml)                                                                                                                                                                                                                                                                                                                                                     |
| `https://github.com/kubernetes/kubernetes.git`                                                           | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `v1.37.4`                                                                                                                                                         | [`clusters/khres.yaml`](clusters/khres.yaml)                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `https://github.com/project-zot/zot.git`                                                                 | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v2.1.24@sha1:03c9d02098a5a632d6a022bc4efb631bdf271bd4`                                                                                                           | [`modules/project-zot/zot/cmd/zot/env.yaml`](modules/project-zot/zot/cmd/zot/env.yaml)                                                                                                                                                                                                                                                                                                                                                                           |
| `https://github.com/siderolabs/conform.git`                                                              | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v0.1.0-alpha.33@sha1:18598907d4315be915a0c446fdd8aa9b47ba2c22`                                                                                                   | [`modules/siderolabs/conform/cmd/conform/env.yaml`](modules/siderolabs/conform/cmd/conform/env.yaml)                                                                                                                                                                                                                                                                                                                                                             |
| `https://github.com/siderolabs/importvet.git`                                                            | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v0.2.0@sha1:901eb124ac95761a4b6ad1999cbe2654c5ba53de`                                                                                                            | [`modules/siderolabs/importvet/cmd/importvet/env.yaml`](modules/siderolabs/importvet/cmd/importvet/env.yaml)                                                                                                                                                                                                                                                                                                                                                     |
| `https://github.com/siderolabs/omni.git`                                                                 | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v1.14.2@sha1:2ffc7193a5bcd69c345f0247207e0d9c4296e329`                                                                                                           | [`modules/siderolabs/omni/cmd/omnictl/env.yaml`](modules/siderolabs/omni/cmd/omnictl/env.yaml)                                                                                                                                                                                                                                                                                                                                                                   |
| `https://github.com/siderolabs/talemu.git`                                                               | `git/git`, a branch, by commit                      | the commit it names, which a build checks out                                                                                  | `main@sha1:389d2e44f7e1b27086394a3824ec65c4e7897d10`                                                                                                              | [`modules/siderolabs/talemu/cmd/talemu/env.yaml`](modules/siderolabs/talemu/cmd/talemu/env.yaml)                                                                                                                                                                                                                                                                                                                                                                 |
| `https://github.com/siderolabs/talos.git`                                                                | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v1.14.8`, `v1.14.8@sha1:e3d06c54ff647f9d532478881b710e6d02f25853`                                                                                                | [`clusters/khres.yaml`](clusters/khres.yaml), [`clusters/lab/base/installer.yaml`](clusters/lab/base/installer.yaml), [`modules/siderolabs/talos/cmd/talosctl/env.yaml`](modules/siderolabs/talos/cmd/talosctl/env.yaml)                                                                                                                                                                                                                                         |
| `https://github.com/siderolabs/talos.git?next`                                                           | `git/git`                                           | the commit it names, which a build checks out                                                                                  | `v1.15.0-rc.0`                                                                                                                                                    | [`modules/siderolabs/talos/cmd/validate/env.yaml`](modules/siderolabs/talos/cmd/validate/env.yaml)                                                                                                                                                                                                                                                                                                                                                               |
| `https://github.com/yoheimuta/protolint.git`                                                             | `git/git`, by commit                                | the commit it names, which a build checks out                                                                                  | `v0.59.1@sha1:16197ccc0462ba1fb4084435d788bdf05f52b5b5`                                                                                                           | [`modules/yoheimuta/protolint/cmd/protolint/env.yaml`](modules/yoheimuta/protolint/cmd/protolint/env.yaml)                                                                                                                                                                                                                                                                                                                                                       |
| `https://packages.wolfi.dev/os?name=actionlint`                                                          | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1.7.12-r14`                                                                                                                                                      | [`modules/rhysd/actionlint/cmd/actionlint/env.yaml`](modules/rhysd/actionlint/cmd/actionlint/env.yaml)                                                                                                                                                                                                                                                                                                                                                           |
| `https://packages.wolfi.dev/os?name=bash`                                                                | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `5.3-r15`                                                                                                                                                         | [`.devcontainer/install.yaml`](.devcontainer/install.yaml)                                                                                                                                                                                                                                                                                                                                                                                                       |
| `https://packages.wolfi.dev/os?name=buf`                                                                 | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1.76.0-r2`                                                                                                                                                       | [`modules/bufbuild/buf/cmd/buf/env.yaml`](modules/bufbuild/buf/cmd/buf/env.yaml)                                                                                                                                                                                                                                                                                                                                                                                 |
| `https://packages.wolfi.dev/os?name=build-base`                                                          | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1-r11`                                                                                                                                                           | [`modules/wolfi-dev/os/cmd/wolfi/env.yaml`](modules/wolfi-dev/os/cmd/wolfi/env.yaml)                                                                                                                                                                                                                                                                                                                                                                             |
| `https://packages.wolfi.dev/os?name=controller-gen`                                                      | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `0.23.0-r3`                                                                                                                                                       | [`modules/kubernetes-sigs/controller-tools/cmd/controller-gen/env.yaml`](modules/kubernetes-sigs/controller-tools/cmd/controller-gen/env.yaml)                                                                                                                                                                                                                                                                                                                   |
| `https://packages.wolfi.dev/os?name=cosign-3`                                                            | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `3.1.6-r3`                                                                                                                                                        | [`modules/sigstore/cosign/cmd/cosign/env.yaml`](modules/sigstore/cosign/cmd/cosign/env.yaml)                                                                                                                                                                                                                                                                                                                                                                     |
| `https://packages.wolfi.dev/os?name=curl`                                                                | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `8.24.0-r0`                                                                                                                                                       | [`.devcontainer/install.yaml`](.devcontainer/install.yaml)                                                                                                                                                                                                                                                                                                                                                                                                       |
| `https://packages.wolfi.dev/os?name=docker-cli`                                                          | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `29.10.2-r0`                                                                                                                                                      | [`.devcontainer/install.yaml`](.devcontainer/install.yaml)                                                                                                                                                                                                                                                                                                                                                                                                       |
| `https://packages.wolfi.dev/os?name=git`                                                                 | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `2.56.1-r4`                                                                                                                                                       | [`.devcontainer/install.yaml`](.devcontainer/install.yaml), [`modules/betterleaks/betterleaks/cmd/betterleaks/env.yaml`](modules/betterleaks/betterleaks/cmd/betterleaks/env.yaml), [`modules/coderabbitai/coderabbit/cmd/coderabbit/env.yaml`](modules/coderabbitai/coderabbit/cmd/coderabbit/env.yaml), [`modules/golang/go/cmd/golang/env.yaml`](modules/golang/go/cmd/golang/env.yaml)                                                                       |
| `https://packages.wolfi.dev/os?name=go-1.27`                                                             | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1.27.5-r0`                                                                                                                                                       | [`modules/golang/go/cmd/golang/env.yaml`](modules/golang/go/cmd/golang/env.yaml)                                                                                                                                                                                                                                                                                                                                                                                 |
| `https://packages.wolfi.dev/os?name=gofumpt`                                                             | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `0.12.0-r5`                                                                                                                                                       | [`modules/mvdan/gofumpt/cmd/gofumpt/env.yaml`](modules/mvdan/gofumpt/cmd/gofumpt/env.yaml)                                                                                                                                                                                                                                                                                                                                                                       |
| `https://packages.wolfi.dev/os?name=golangci-lint`                                                       | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `2.16.0-r0`                                                                                                                                                       | [`modules/golangci/golangci-lint/cmd/golangci-lint/env.yaml`](modules/golangci/golangci-lint/cmd/golangci-lint/env.yaml)                                                                                                                                                                                                                                                                                                                                         |
| `https://packages.wolfi.dev/os?name=govulncheck`                                                         | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1.11.0-r0`                                                                                                                                                       | [`modules/golang/vuln/cmd/govulncheck/env.yaml`](modules/golang/vuln/cmd/govulncheck/env.yaml)                                                                                                                                                                                                                                                                                                                                                                   |
| `https://packages.wolfi.dev/os?name=grype`                                                               | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `0.122.1-r2`                                                                                                                                                      | [`modules/anchore/grype/cmd/grype/env.yaml`](modules/anchore/grype/cmd/grype/env.yaml)                                                                                                                                                                                                                                                                                                                                                                           |
| `https://packages.wolfi.dev/os?name=kustomize`                                                           | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `5.8.3-r4`                                                                                                                                                        | [`modules/kubernetes-sigs/kustomize/cmd/kustomize/env.yaml`](modules/kubernetes-sigs/kustomize/cmd/kustomize/env.yaml)                                                                                                                                                                                                                                                                                                                                           |
| `https://packages.wolfi.dev/os?name=libstdc++`                                                           | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `16.2.0-r5`                                                                                                                                                       | [`.devcontainer/install.yaml`](.devcontainer/install.yaml)                                                                                                                                                                                                                                                                                                                                                                                                       |
| `https://packages.wolfi.dev/os?name=nodejs-26`                                                           | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `26.15.0-r0`                                                                                                                                                      | [`modules/npm/cli/cmd/npm/env.yaml`](modules/npm/cli/cmd/npm/env.yaml)                                                                                                                                                                                                                                                                                                                                                                                           |
| `https://packages.wolfi.dev/os?name=npm-12`                                                              | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `12.2.3-r5`                                                                                                                                                       | [`modules/npm/cli/cmd/npm/env.yaml`](modules/npm/cli/cmd/npm/env.yaml)                                                                                                                                                                                                                                                                                                                                                                                           |
| `https://packages.wolfi.dev/os?name=rust-1.100`                                                          | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1.100.1-r1`                                                                                                                                                      | [`modules/rust-lang/cargo/cmd/cargo/env.yaml`](modules/rust-lang/cargo/cmd/cargo/env.yaml)                                                                                                                                                                                                                                                                                                                                                                       |
| `https://packages.wolfi.dev/os?name=shfmt`                                                               | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `3.15.0-r1`                                                                                                                                                       | [`modules/mvdan/sh/cmd/shfmt/env.yaml`](modules/mvdan/sh/cmd/shfmt/env.yaml)                                                                                                                                                                                                                                                                                                                                                                                     |
| `https://packages.wolfi.dev/os?name=syft`                                                                | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1.58.0-r0`                                                                                                                                                       | [`modules/anchore/syft/cmd/syft/env.yaml`](modules/anchore/syft/cmd/syft/env.yaml)                                                                                                                                                                                                                                                                                                                                                                               |
| `https://packages.wolfi.dev/os?name=zstd`                                                                | `alpinelinux/apk-tools`                             | its repository's signing key, which apk checks                                                                                 | `1.6.0-r0`                                                                                                                                                        | [`modules/github/codeql-action/cmd/codeql/env.yaml`](modules/github/codeql-action/cmd/codeql/env.yaml)                                                                                                                                                                                                                                                                                                                                                           |
| `https://www.npmjs.com/package/markdownlint-cli2`                                                        | `npm/cli`                                           | the npm registry's signature, which npm audit signatures checks                                                                | `0.24.2`                                                                                                                                                          | [`modules/davidanson/markdownlint-cli2/cmd/markdownlint/env.yaml`](modules/davidanson/markdownlint-cli2/cmd/markdownlint/env.yaml)                                                                                                                                                                                                                                                                                                                               |
| `https://www.npmjs.com/package/markdownlint-rule-relative-links`                                         | `npm/cli`                                           | the npm registry's signature, which npm audit signatures checks                                                                | `5.1.4`                                                                                                                                                           | [`modules/davidanson/markdownlint-cli2/cmd/markdownlint/env.yaml`](modules/davidanson/markdownlint-cli2/cmd/markdownlint/env.yaml)                                                                                                                                                                                                                                                                                                                               |
| `https://www.npmjs.com/package/prettier`                                                                 | `npm/cli`                                           | the npm registry's signature, which npm audit signatures checks                                                                | `3.10.2`                                                                                                                                                          | [`modules/prettier/prettier/cmd/prettier/env.yaml`](modules/prettier/prettier/cmd/prettier/env.yaml)                                                                                                                                                                                                                                                                                                                                                             |
| `registry.k8s.io/kube-apiserver?name:tag@digest`                                                         | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L9)                           | `registry.k8s.io/kube-apiserver:v1.37.4@sha256:f5047cb8d8f62ba5839d6bdff81857c87674f456f32137c98d7e76265b3ed62f`                                                  | [`clusters/lab/controlplane/kube-apiserver.yaml`](clusters/lab/controlplane/kube-apiserver.yaml)                                                                                                                                                                                                                                                                                                                                                                 |
| `registry.k8s.io/kube-controller-manager?name:tag@digest`                                                | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L9)                           | `registry.k8s.io/kube-controller-manager:v1.37.4@sha256:4346f683d7ae1593d4a256cf6adb18acb80bacc99a147a10c1bab03d591c7c58`                                         | [`clusters/lab/controlplane/kube-controller-manager.yaml`](clusters/lab/controlplane/kube-controller-manager.yaml)                                                                                                                                                                                                                                                                                                                                               |
| `registry.k8s.io/kube-proxy?name:tag@digest`                                                             | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L9)                           | `registry.k8s.io/kube-proxy:v1.37.4@sha256:17f827b6639526fe989761cc7604025506189ed31cd16c9400c711cdf6bdce7f`                                                      | [`clusters/lab/controlplane/kube-proxy.yaml`](clusters/lab/controlplane/kube-proxy.yaml)                                                                                                                                                                                                                                                                                                                                                                         |
| `registry.k8s.io/kube-scheduler?name:tag@digest`                                                         | `google/go-containerregistry`                       | [keyless, by an `accounts.google.com` identity](clusters/patches/cluster/image-verification.yaml#L9)                           | `registry.k8s.io/kube-scheduler:v1.37.4@sha256:30b53ba2fbd7bfc563614875be6d6f7c17816c4203f4fcee4ce6224e26d5566e`                                                  | [`clusters/lab/controlplane/kube-scheduler.yaml`](clusters/lab/controlplane/kube-scheduler.yaml)                                                                                                                                                                                                                                                                                                                                                                 |
| `schematic.yaml`                                                                                         | derived from `schematic.yaml`                       | its source, `schematic.yaml`                                                                                                   | `376567988ad370138ad8b2698212367b8edcb69b5fd68c80be1f2ec7d603b4ba`                                                                                                | [`clusters/lab/base/installer.yaml`](clusters/lab/base/installer.yaml)                                                                                                                                                                                                                                                                                                                                                                                           |
| `schematic.yaml@digest`                                                                                  | an image digest, derived from `schematic.yaml`      | its source, `schematic.yaml`                                                                                                   | `sha256:7d226f055d7d7ef57d3334960fa770a0e88f385442c3c3bae2bca86b258c4b5d`                                                                                         | [`clusters/lab/base/installer.yaml`](clusters/lab/base/installer.yaml)                                                                                                                                                                                                                                                                                                                                                                                           |

</details>

<!-- END pins -->

## Checks and generators

```bash
dagger check -l                               # list the checks
dagger check                                  # run them all
dagger check talos-validate/clusters          # run one, by name
dagger check --talos-validate                 # run one module's
dagger generate -l                            # list the generators
dagger generate --no-apply                    # show what they would change
dagger generate -y                            # apply every change
dagger generate --generator=transform/docs -y # apply one, by name
dagger call reconcile workspace -y            # run what local changes reach
```

The [modules README](modules#checks) lists every toolchain's checks and
generators, with what each holds or writes, and
[transform's](.dagger/modules/transform) lists the workspace's own, and
[reconcile's](.dagger/modules/reconcile) says how a reconcile runs the
generators a change reaches.

## Demo

[The demo](docs/demo) shows each part at work, from generating a toolchain to
fuzzing the parsers that read untrusted input.

## License

[Apache 2.0](LICENSE), except
[`cosign-validate`'s `talos.go`](modules/sigstore/cosign/cmd/validate/talos.go),
which ports Talos's image verification and so stays under Talos's license,
[MPL-2.0](https://mozilla.org/MPL/2.0/).
