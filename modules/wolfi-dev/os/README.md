<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# wolfi-dev/os

<!-- BEGIN modules -->

| Module  | Path                     | What it is                                            |
| :------ | :----------------------- | :---------------------------------------------------- |
| `wolfi` | [`cmd/wolfi`](cmd/wolfi) | A Dagger module providing the pinned Wolfi base image |

<!-- END modules -->

Its image is `cgr.dev/chainguard/wolfi-base`, with optional pinned packages,
installed through an apk cache every install shares. The cache is mounted only
while apk runs, so a container the module returns holds no lock on it, and a
service started from one does not wait on an exec that holds it.

Its `buildBase` adds `build-base`, Wolfi's C toolchain, as a layer of its own,
and the given packages on top. Whatever compiles C, such as cgo for the race
detector or a crate's build script, builds on that one layer, so the C toolchain
is installed once, and `build-base` brings the glibc headers that match the base
image's glibc. One distribution means one set of packages to pin, scan and
trust.

The layer installs exactly what
[`cmd/wolfi/apk.lock.json`](cmd/wolfi/apk.lock.json) locks: the closure of the
packages `pinned.go` pins on the pinned `wolfi-base`, each package at its
version, with its checksum, for x86_64 and aarch64, in apko's lock format. The
module's `lock` generator resolves it with apko's resolver from the image's own
repositories, signing keys and pinned packages, as the image's apk would, and
keeps every version the lock holds that the pins still allow. So a dependency
moves only with a pin, and the reconcile that follows the pin transformers moves
it; the generator's stale check fails when a pin moved and the lock did not, or
when the lock lacks a package the closure needs, and `buildBase` fails on a lock
resolved for other pins.

A module names each Wolfi package it installs once, in the marker beside its
version in `pinned.go`, such as `// pin: pkg:apk/wolfi/git`, and
[`pkg/wolfios`](pkg/wolfios) reads them as the `name=version` list `apk add`
takes, sorted, so the install and its cache key are the same however the file
orders them.

Its `apk` installs a package in the pinned image and reports what Wolfi ships:
the version, empty when Wolfi has no such package, and the files:

```bash
dagger call wolfi apk --name=cosign-3 version
```

Wolfi is rolling, and Chainguard publishes `wolfi-base` only as `latest`. So the
pin in [`cmd/wolfi/pinned.go`](cmd/wolfi/pinned.go) is that tag's digest, and
the Transformer in [`krm/transformers`](krm/transformers) says to follow
`latest` rather than order versions:

```go
wolfiBasePin = "latest@sha256:…" // pin: pkg:oci/wolfi-base?repository_url=cgr.dev/chainguard/wolfi-base
```

A moved digest names no release, so `wolfi base-changes` lists, from `FROM`, the
`pinned.go` the pin was moved from, each package the move added, removed or
changed the version of:

```bash
dagger call wolfi base-changes --from="$FROM"
```

Grype finds no vulnerability with a fix in `wolfi-base`, where Alpine's newest
image has some. Wolfi is glibc-based, so Go's race detector, which needs cgo,
works on it, and Node.js runs in its first support tier.

## Library

<!-- BEGIN library -->

| Package                                  | What it does                                                                                                                                                                                                    | Plain Go |
| :--------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/install`](pkg/install)             | Installs on a Linux host, with no apk and no container, the tools whose modules install them from a Wolfi package                                                                                               | no       |
| [`pkg/vulnerability`](pkg/vulnerability) | Registers with the advisories package the source of the known vulnerabilities of the Wolfi packages a workspace pins, and reads the versions that fix them: from osv.dev and from Wolfi's own security database | no       |
| [`pkg/wolfios`](pkg/wolfios)             | Reads the Wolfi packages a module pins, in YAML or Go: the pins whose marker names a package of Wolfi, as # pin: pkg:apk/wolfi/git                                                                              | no       |

<details><summary>go get modules/wolfi-dev/os/pkg/install</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/wolfi-dev/os/pkg/install@$COMMIT" \
	"$at/alpinelinux/apk-tools@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/wolfi-dev/os/pkg@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/wolfi-dev/os/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/wolfi-dev/os/pkg@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/install</summary>

Package install installs on a Linux host, with no apk and no container, the
tools whose modules install them from a Wolfi package. It takes the binary out
of the package the module's lock names, so it is the one the module runs.

It is a Go module of its own, so what only reads Wolfi's pins does not depend on
what reads its packages.

It rests on wolfios, apk-tools' locked, the pins, and the host's runner.

</details>

<details><summary>pkg/vulnerability</summary>

Package vulnerability registers with the advisories package the source of the
known vulnerabilities of the Wolfi packages a workspace pins, and reads the
versions that fix them: from osv.dev and from Wolfi's own security database.

It stands apart from wolfios, which reads the pins, so that what only installs
Wolfi packages is not built from the lookup of their vulnerabilities.

</details>

<details><summary>pkg/wolfios</summary>

Package wolfios reads the Wolfi packages a module pins, in YAML or Go: the pins
whose marker names a package of Wolfi, as # pin: pkg:apk/wolfi/git. A module
installs what they pin, on the pinned Wolfi image, so a package is named once,
beside its version.

It is a Go package, not a Dagger module, so every module that installs Wolfi
packages reads them the same way.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                              | What it does                                                          |
| :------------------------------------------------------------------- | :-------------------------------------------------------------------- |
| [`dagger call wolfi --help`](cmd/wolfi)                              | lists the functions of `wolfi`                                        |
| [`dagger generate --generator=wolfi/lock -y`](cmd/wolfi/lock.go#L78) | writes apk.lock.json, the closure of the build base's pinned packages |

| Package                                                           | Pinned by                     | Verified by                                                                                      | Value                                                                            |
| :---------------------------------------------------------------- | :---------------------------- | :----------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------- |
| `pkg:apk/wolfi/build-base`                                        | `alpinelinux/apk-tools`       | its repository's signing key, which apk checks                                                   | `1-r11`                                                                          |
| `pkg:oci/wolfi-base?repository_url=cgr.dev/chainguard/wolfi-base` | `google/go-containerregistry` | [keyless, by `chainguard-images/images`'s `release.yaml`](../../sigstore/cosign/policy.yaml#L23) | `latest@sha256:b21adfae7b9dbb0d111b082ad484b38ec007d86b3bdc5b67b2bdeafbeebb82d1` |

<!-- END running -->
