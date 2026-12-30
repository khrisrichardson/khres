<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# google/go-containerregistry

`google/go-containerregistry` is a KRM function that keeps container image pins
at the newest tag and digest that match a filter and policy.

| Path                             | What it is                                                                                                 |
| :------------------------------- | :--------------------------------------------------------------------------------------------------------- |
| [`api/v1alpha1`](api/v1alpha1)   | The `Transformer` API and its CRD, which [`api`](api) embeds                                               |
| [`cmd/transform`](cmd/transform) | A KRM function that keeps container image pins at the newest tag and digest that match a filter and policy |

It lists tags and resolves digests with go-containerregistry's
[`pkg/crane`](https://pkg.go.dev/github.com/google/go-containerregistry/pkg/crane)
library, in process, authenticated from the Docker config by the default
keychain, as the crane CLI is. So it runs no crane binary, and there is none to
pin, build or scan.

## How a run works

It runs as every pin transformer does, through the KRM library: see
[how a run works](../../kubernetes-sigs/kustomize#how-a-run-works).

## Setters

<details><summary>Setter forms</summary>

| Setter                        | Example                            |
| :---------------------------- | :--------------------------------- |
| `${<image>}`                  | `3.23.8@sha256:…`                  |
| `${<image>:tag}`              | `3.23.8`                           |
| `${<image>@digest}`           | `sha256:…`                         |
| `${<image>:tag@digest}`       | `3.23.8@sha256:…`                  |
| `${<image>?name}`             | `docker.io/alpine`                 |
| `${<image>?name:tag}`         | `docker.io/alpine:3.23.8`          |
| `${<image>?name@digest}`      | `docker.io/alpine@sha256:…`        |
| `${<image>?name:tag@digest}`  | `docker.io/alpine:3.23.8@sha256:…` |
| `${<image>?annotation/<key>}` | `0123abc…`, the manifest's `<key>` |

</details>

A setter names the image, and the transformer writes `tag@digest`:

```yaml
DOCKER_IO_ALPINE: 3.23.8@sha256:469c9ea4… # kpt-set: ${docker.io/alpine}
```

The digest is the one the registry reports for the winning tag: the index's, for
a multi-platform tag. When that lookup fails, or the image's tags cannot be
listed, the run fails, and the pin is never downgraded to a bare tag.

A `?annotation/<key>` setter writes one annotation of the manifest the winning
tag names, read by its digest: the index's, for a multi-platform tag. So a
layerless artifact can stand for a version of something an image can't carry,
such as a commit:

```yaml
source: github.com/owner/name/module@0123abc… # kpt-set: github.com/owner/name/module@${ghcr.io/owner/name/modules/module?annotation/org.opencontainers.image.revision}
```

The manifest is read only when a setter names one of its annotations, and a
manifest that doesn't carry the annotation fails the run.

A commit carries no tag, so a pointer whose tag is moved would go unseen. Pin
the pointer itself beside it, as `tag@digest`, and a moved tag fails the run as
a moved image tag does:

```yaml
pointer: v0.2.0@sha256:… # kpt-set: ${ghcr.io/owner/name/modules/module}
```

## Transformer

By default, the transformer tracks the newest `major.minor.patch` tag, with an
optional `v`, and falls back to the newest pre-release when an image has nothing
else. A `Transformer` resource changes that:

```yaml
apiVersion: go-containerregistry.google.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: docker.io/golang
spec:
  filter:
    regexp:
      expr: ^(?P<major>0|[1-9]\d*)\.(?P<minor>0|[1-9]\d*)\.(?P<patch>0|[1-9]\d*)-trixie$
  policy:
    semver:
      constraints: ">= 1.27.0"
  gitRef: https://github.com/golang/go.git
```

Its [CRD](api/v1alpha1/go-containerregistry.google.khres.dev_transformers.yaml),
which controller-gen writes from the Go types, gives its fields. The filter,
policy and target fields every pin transformer shares are listed once, in
[the KRM library](../../kubernetes-sigs/kustomize#fields-every-transformer-shares):

<!-- BEGIN fields -->

<details><summary>7 fields</summary>

| Field                     | Type            | Description                                                                                                                                                                                                                                                                                                                 |
| :------------------------ | :-------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `spec.filter`             | object          | Filter limits which tags are candidates, by regular expression or exact match. The default is a SemVer regular expression with named groups for each component.                                                                                                                                                             |
| `spec.gitRef`             | string          | GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved version is the highest tag allowed.                                                                                                                                                                                                        |
| `spec.mutableTags`        | boolean         | MutableTags lets a pinned tag name another digest than the one pinned, for a tag its publisher moves on purpose, such as an image published only as latest. Without it, a tag that names another digest than when it was pinned fails the run, since it no longer names what was reviewed; a new tag is an update as usual. |
| `spec.ociRepository`      | object          | OciRepository is the image whose tags are read.                                                                                                                                                                                                                                                                             |
| `spec.ociRepository.name` | string          | Name is the image name, e.g. gcr.io/distroless/base. The default is the name of the Transformer.                                                                                                                                                                                                                            |
| `spec.paths`              | list of strings | Paths lists the YAML fields to set to the selected tag and digest, in KRM path format.                                                                                                                                                                                                                                      |
| `spec.policy`             | object          | Policy chooses the winning tag among the candidates. The default is SemVer with the constraints "\*".                                                                                                                                                                                                                       |

</details>

<!-- END fields -->

`gitRef` names a Git Transformer, or a Git repository URL, whose resolved
version caps the image's tags absolutely: every tag above that version is
dropped, whatever its major version. Only a Transformer sets one: an image's
path does not name the repository it is built from.

A pinned `tag@digest` fails the run when its tag names another digest later,
unless its Transformer sets `mutableTags: true`, as
[`wolfi-base`](../../wolfi-dev/os/krm/transformers/khres.dev/google/go-containerregistry/resources.yaml)
does: Chainguard publishes it only as `latest`.

## Library

<!-- BEGIN library -->

| Package                      | What it does                                                                                                                                              | Plain Go |
| :--------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/created`](pkg/created) | Reads the build date a container image states from its registry                                                                                           | yes      |
| [`pkg/image`](pkg/image)     | Reads the setters that pin an OCI image: the image one names, its suffix, and the reference by digest it is pinned to                                     | yes      |
| [`pkg/login`](pkg/login)     | Reads the registry logins of a Docker configuration, and gives them to what asks a registry by the context of the call, so none is ever written to a file | yes      |
| [`pkg/pins`](pkg/pins)       | Registers how the build date of an image that a pin moves to is read, so a program that moves pins asks the image's registry when it imports this package | no       |

<details><summary>go get modules/google/go-containerregistry</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/google/go-containerregistry@$COMMIT" \
	"$at/git/git@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/google/go-containerregistry/pkg/pins</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/google/go-containerregistry/pkg/pins@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/go-containerregistry@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/image</summary>

Package image reads the setters that pin an OCI image: the image one names, its
suffix, and the reference by digest it is pinned to. It imports the standard
library alone and reads no network.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                                                         | What it does                                                                  |
| :------------------------------------------------------------------------------------------------------------------------------ | :---------------------------------------------------------------------------- |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/google/go-containerregistry changes --source=.` | runs the KRM function on the workspace, and asks before applying its changes  |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/google/go-containerregistry digest`             | prints the digest of the function's image, which its reproducible build fixes |

<!-- END running -->

Run directly, it reads credentials from `~/.docker/config.json` and its
credential helpers.
