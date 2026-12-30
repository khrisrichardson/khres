<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# alpinelinux/apk-tools

`alpinelinux/apk-tools` is a KRM function that keeps Alpine and Wolfi package
pins at their newest version. It reads each repository's signed index with
apko's Go implementation of APK, for the pin's architecture: for Alpine, from
the `dl-cdn.alpinelinux.org` mirror, in the branch and repository the pin names;
for Wolfi, from its one rolling repository. It runs no `apk`, so it needs no
distribution beneath it.

| Path                                               | What it is                                                        |
| :------------------------------------------------- | :---------------------------------------------------------------- |
| [`api/v1alpha1`](api/v1alpha1)                     | The `Transformer` API and its CRD, which [`api`](api) embeds      |
| [`cmd/transform`](cmd/transform)                   | The KRM function                                                  |
| [`internal/provider/keys`](internal/provider/keys) | The Alpine and Wolfi signing keys every index is verified against |

<!-- BEGIN library -->

| Package                                          | What it does                                                                                                                                                       | Plain Go |
| :----------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/locked`](pkg/locked)                       | Reads the files of a package an apko lock file holds, with no apk and nothing installed, so a program can take a tool out of the package a module installs it from | yes      |
| [`pkg/locked/lockedtest`](pkg/locked/lockedtest) | Makes packages in apk's format, and the locks that name them, for the tests of what reads them with locked                                                         | yes      |

<details><summary>go get modules/alpinelinux/apk-tools</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/alpinelinux/apk-tools@$COMMIT" \
	"$at/git/git@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/locked</summary>

Package locked reads the files of a package an apko lock file holds, with no apk
and nothing installed, so a program can take a tool out of the package a module
installs it from.

A lock names each package by its URL and checksum. Find returns what it holds of
one, and Open the package itself. Open refuses one whose bytes are not those the
lock names, by the checks apk makes: the lock's checksum is of the package's
control section, which holds the checksum of its data. The files are read from
the bytes that were checked.

It rests on golang/go/pkg/fetch.

</details>

<!-- END library -->

## How a run works

It runs as every pin transformer does, through the KRM library: see
[how a run works](../../kubernetes-sigs/kustomize#how-a-run-works). What is its
own is its source, and how it picks a version from it:

```mermaid
flowchart LR
    setter["a setter names a package,<br/>its branch and repository"] --> index["fetch the APKINDEX<br/>for the pin's architecture"]
    index --> verify{"signed by an<br/>embedded key?"}
    verify -->|no| fail["fail the run"]
    verify -->|yes| pick["filter, then apk's<br/>version ordering;<br/>gitRef caps the versions"]
    pick --> write["write the version,<br/>or a part of the URL"]
```

## Setters

<details><summary>Setter forms</summary>

| Setter             | Example     |
| :----------------- | :---------- |
| `${<url>}`         | `2.52.1-r0` |
| `${<url>?version}` | `2.52.1-r0` |
| `${<url>?name}`    | `git`       |
| `${<url>?branch}`  | `v3.23`     |
| `${<url>?repo}`    | `main`      |
| `${<url>?arch}`    | `x86_64`    |

</details>

A setter is a repository URL whose query names the branch, the repository and
the package:

```yaml
PKGS_ALPINELINUX_ORG_PACKAGES_BRANCH_V3_23_REPO_MAIN_NAME_GIT: 2.52.1-r0 # kpt-set: ${https://pkgs.alpinelinux.org/packages?branch=v3.23&repo=main&name=git}
```

A Wolfi setter names only the package, since Wolfi has no branches or repository
sections:

```yaml
PACKAGES_WOLFI_DEV_OS_NAME_GIT: 2.56.1-r3 # kpt-set: ${https://packages.wolfi.dev/os?name=git}
```

Each index's signature is checked against the keys the function embeds, in
[`internal/provider/keys`](internal/provider/keys), never against keys from
where it runs: Wolfi's public key, which matches both the copy Wolfi serves and
the copy in the `wolfi-dev/os` repository, and Alpine's for every architecture,
from `main/alpine-keys` in Alpine's aports repository, which match the copies
Alpine's images ship. An index that cannot be fetched, or that no embedded key
verifies, fails the run rather than reading as a package with no versions, which
would leave a stale pin looking current. [`providertest`](internal/providertest)
serves an index signed with a key of its own, so the tests run the same
verification without the network.

A `+` in a package name, as in `libstdc++`, is kept as it is.

Alpine versions such as `10.2_p1-r1` are not SemVer, so by default the winner is
the highest stable version in apk's own ordering, or the highest version when
none is stable. The ordering is apko's, which follows apk-tools' rules, and a
test holds it to answers from `apk version -t`: `1.0` is newer than `1.0_rc1`,
and `6.6.20261121-r0` is newer than `6.6_p20251230-r7`, both of which Wolfi
publishes for ncurses.

## Transformer

A `Transformer` resource adds a filter or a Git ceiling; apk's own ordering
picks among what is left, so it takes no policy. Its `metadata.name` is the
setter it drives, so to give a package's setter a Transformer's configuration,
name the Transformer after the package URL, as below; a setter naming a package
no Transformer is named after gets the package's defaults:

```yaml
apiVersion: apk-tools.alpinelinux.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://pkgs.alpinelinux.org/packages?branch=v3.23&repo=main&name=openssh-client-default
spec:
  filter:
    regexp:
      expr: ^10\.
```

Its [CRD](api/v1alpha1/apk-tools.alpinelinux.khres.dev_transformers.yaml), which
controller-gen writes from the Go types, gives its fields. The filter, policy
and target fields every pin transformer shares are listed once, in
[the KRM library](../../kubernetes-sigs/kustomize#fields-every-transformer-shares):

<!-- BEGIN fields -->

<details><summary>10 fields</summary>

| Field                       | Type            | Description                                                                                                                                                                                                                                                                |
| :-------------------------- | :-------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `spec.apkRepository`        | object          | ApkRepository is the package and repository to read versions from.                                                                                                                                                                                                         |
| `spec.apkRepository.arch`   | string          | Arch is the architecture whose index is read, which the ?arch setter reports; the default is x86_64.                                                                                                                                                                       |
| `spec.apkRepository.branch` | string          | Branch is the Alpine Linux release branch, e.g. "v3.23" or "edge". With Repo, it selects the repository, and an Alpine package needs both. Wolfi, at <https://packages.wolfi.dev/os>, has neither.                                                                         |
| `spec.apkRepository.name`   | string          | Name is the package name.                                                                                                                                                                                                                                                  |
| `spec.apkRepository.repo`   | string          | Repo is the repository section, e.g. "main", "community" or "testing".                                                                                                                                                                                                     |
| `spec.apkRepository.url`    | string          | URL is the repository URL, e.g. <https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git>; its branch, repo, name and arch query parameters fill those fields when they are empty. It is also the setter name. The default is the name of the Transformer.   |
| `spec.filter`               | object          | Filter limits which versions are candidates, by regular expression or exact match. When unset, every version of the package is a candidate.                                                                                                                                |
| `spec.gitRef`               | string          | GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved version is the highest version allowed.                                                                                                                                                   |
| `spec.paths`                | list of strings | Paths lists the YAML fields to set to the selected version, in KRM path format.                                                                                                                                                                                            |
| `spec.policy`               | object          | Policy must be unset: the highest stable version wins by apk's own version ordering, or the highest version when none is stable. apk versions such as 1.1.1w-r1 are not SemVer, and no policy orders them as apk does, so filter and gitRef narrow the candidates instead. |

</details>

<!-- END fields -->

A `gitRef` caps the package version absolutely, whatever its major version. An
Alpine package needs both a branch and a repo: there is no fallback to the
repositories of the image the function runs in, so the pin alone decides where
its versions come from.

## Running it

<!-- BEGIN running -->

| Command                                                                                                                   | What it does                                                                  |
| :------------------------------------------------------------------------------------------------------------------------ | :---------------------------------------------------------------------------- |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools changes --source=.` | runs the KRM function on the workspace, and asks before applying its changes  |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools digest`             | prints the digest of the function's image, which its reproducible build fixes |

<!-- END running -->
