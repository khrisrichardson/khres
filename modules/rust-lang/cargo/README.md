<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# rust-lang/cargo

`rust-lang/cargo` is a [KRM function](cmd/transform), configured by its
[`Transformer` API](api/v1alpha1), that keeps crate pins at the version
`cargo install` takes, and the `cargo` module that installs them.

<!-- BEGIN modules -->

| Module  | Path                     | What it is                                                                                                                       |
| :------ | :----------------------- | :------------------------------------------------------------------------------------------------------------------------------- |
| `cargo` | [`cmd/cargo`](cmd/cargo) | A Dagger module for cargo, the Rust package manager, on the pinned Wolfi image's build-base layer with the pinned Rust toolchain |

<!-- END modules -->

## How a run works

It runs as every pin transformer does, through the KRM library: see
[how a run works](../../kubernetes-sigs/kustomize#how-a-run-works).

## Setters

<details><summary>Setter forms</summary>

| Setter                   | Example     |
| :----------------------- | :---------- |
| `${<page>}`              | `0.10.0`    |
| `${<page>?name}`         | `taplo-cli` |
| `${<page>?semver/minor}` | `10`        |

</details>

A setter names the crate by its page on crates.io, and the transformer writes
its version:

```yaml
CRATES_IO_CRATES_TAPLO_CLI: 0.10.0 # kpt-set: ${https://crates.io/crates/taplo-cli}
```

The other `?semver/` parts are the ones the [Git transformer](../../git/git)
documents. That is the only form it reads: a setter that names crates.io any
other way, such as the index or a trailing slash, fails the run and names the
file.

## Transformer

It reads the crate's file from the crates.io sparse index, the one cargo reads,
and takes the highest stable version that is not yanked, as `cargo install`
would; with no stable version, the newest pre-release. A newer version than the
one taken is reported in the results. A crate whose every version is yanked
keeps its pins, and the results report them as `held-all-withdrawn`. A
`Transformer` resource changes the choice:

```yaml
apiVersion: cargo.rust-lang.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://crates.io/crates/taplo-cli
spec:
  policy:
    semver:
      constraints: ">= 0.10.0, < 0.11.0"
  gitRef: https://github.com/tamasfe/taplo.git
```

Its [CRD](api/v1alpha1/cargo.rust-lang.khres.dev_transformers.yaml), which
controller-gen writes from the Go types, gives its fields. The filter, policy
and target fields every pin transformer shares are listed once, in
[the KRM library](../../kubernetes-sigs/kustomize#fields-every-transformer-shares):

<!-- BEGIN fields -->

<details><summary>7 fields</summary>

| Field             | Type            | Description                                                                                                                                                                    |
| :---------------- | :-------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `spec.crate`      | object          | Crate is the crate to read versions of.                                                                                                                                        |
| `spec.crate.name` | string          | Name is the crate name.                                                                                                                                                        |
| `spec.crate.url`  | string          | URL is the crate's page, e.g. <https://crates.io/crates/taplo-cli>. It is also the setter name, and gives Name when Name is empty. The default is the name of the Transformer. |
| `spec.filter`     | object          | Filter limits which versions are candidates, by regular expression or exact match. When unset, every version crates.io has not yanked is a candidate.                          |
| `spec.gitRef`     | string          | GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved version is the highest version allowed.                                                       |
| `spec.paths`      | list of strings | Paths lists the YAML fields to set to the selected version, in KRM path format.                                                                                                |
| `spec.policy`     | object          | Policy chooses the winning version among the candidates. When unset, the highest stable version wins, as cargo install would choose it.                                        |

</details>

<!-- END fields -->

A crate whose versions cannot be read fails the run, as do setters that cannot
be written.

## cargo

`cargo` runs on the pinned Rust toolchain, `rust-1.100`, on the wolfi module's
build-base layer, which crates whose build scripts compile C need, with its
registry and build directories in shared cache volumes, so a build the engine's
cache misses recompiles only what changed since the volumes last filled. Its
`install` function runs `cargo install --locked --version =<version> <crate>`:
the exact version, since cargo reads a bare version as `^version`, built with
exactly the dependencies the `Cargo.lock` published in the crate pins, and
checked against the checksum in the index:

```bash
dagger call cargo install --crate=taplo-cli --version=0.10.0 --bin=taplo export --path=taplo
```

The Rust pin names its minor line, `rust-1.100`, so a new line is a deliberate
change.

## Library

<!-- BEGIN library -->

| Package                            | What it does                                                                                                                                               | Plain Go |
| :--------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/crate`](pkg/crate)           | Names a crate of crates.io: its page, its file in the index and each version's download                                                                    | yes      |
| [`pkg/lock`](pkg/lock)             | Reads which crates the Cargo.lock published in a crate locks, each at the one version that cargo install --locked builds the crate with                    | yes      |
| [`pkg/pins`](pkg/pins)             | Registers how the version a crate is pinned at is looked up, so a program that moves pins asks the crates.io index when it imports this package            | no       |
| [`pkg/pins/order`](pkg/pins/order) | Registers the order of the versions of crates, which are semantic ones, so a program that holds a floor to rises has it when it imports this package alone | no       |

<details><summary>go get modules/rust-lang/cargo</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/rust-lang/cargo@$COMMIT" \
	"$at/git/git@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/rust-lang/cargo/pkg/pins</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/rust-lang/cargo/pkg/pins@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/rust-lang/cargo@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/crate</summary>

Package crate names a crate of crates.io: its page, its file in the index and
each version's download. It imports the standard library alone and reads no
network.

</details>

<details><summary>pkg/lock</summary>

Package lock reads which crates the Cargo.lock published in a crate locks, each
at the one version that cargo install --locked builds the crate with.

It downloads the crate from crates.io and checks it against the index. A
published version never changes, so what it locks is known once and for all. It
is a Go package, not a Dagger module, so whoever asks a database about those
crates and whoever judges them by its answer read a lock the same way.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                                             | What it does                                                                  |
| :------------------------------------------------------------------------------------------------------------------ | :---------------------------------------------------------------------------- |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/rust-lang/cargo changes --source=.` | runs the KRM function on the workspace, and asks before applying its changes  |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/rust-lang/cargo digest`             | prints the digest of the function's image, which its reproducible build fixes |
| [`dagger call cargo --help`](cmd/cargo)                                                                             | lists the functions of `cargo`                                                |
| `dagger generate --generator=cargo/wolfi-lock -y`                                                                   | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,          |

| Package                    | Pinned by               | Verified by                                    | Value        |
| :------------------------- | :---------------------- | :--------------------------------------------- | :----------- |
| `pkg:apk/wolfi/rust-1.100` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.100.1-r1` |

<!-- END running -->
