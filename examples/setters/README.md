<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Setters

Every value in [`deployment.yaml`](deployment.yaml) and
[`versions.yaml`](versions.yaml) is out of date on purpose. Each carries a
`# kpt-set` comment that names its source and, through the comment's ending,
which part of the resolved version it takes. The workspace's own pin updates
skip this directory (see [`.krmignore`](../../.krmignore)), so running a
transformer here shows a change whenever its source has moved. Each transformer
is run by name, as
[`kubernetes-sigs/kustomize`](../../modules/kubernetes-sigs/kustomize#pin-transformers)
lists them, such as `github.com/khrisrichardson/khres/modules/git/git`:

```bash
dagger call kustomize function \
	--name=github.com/khrisrichardson/khres/modules/git/git \
	changes --source=examples/setters
```

## One source, many shapes

These are the values one run of the transformers wrote; a later run moves each
to the newest release its policy allows.

**A Git repository,** `https://github.com/siderolabs/talos.git`, resolved to
`v1.14.7`:

| Setter comment                                                          | Before                                     | After                                       |
| :---------------------------------------------------------------------- | :----------------------------------------- | :------------------------------------------ |
| `${…talos.git}`                                                         | `v1.0.0`                                   | `v1.14.7`                                   |
| `ghcr.io/siderolabs/installer:${…talos.git}`                            | `ghcr.io/siderolabs/installer:v1.0.0`      | `ghcr.io/siderolabs/installer:v1.14.7`      |
| `https://www.talos.dev/v${…talos.git?semver/major.minor}/introduction/` | `https://www.talos.dev/v1.0/introduction/` | `https://www.talos.dev/v1.14/introduction/` |
| `${…talos.git?semver/major}`                                            | `1`                                        | `1`                                         |
| `${…talos.git?semver/minor}`                                            | `0`                                        | `14`                                        |
| `${…talos.git?semver/string}`                                           | `1.0.0`                                    | `1.14.7`                                    |
| `${…talos.git?ref/hash/string}`                                         | `0000000000…`                              | `55021d7c274f6bc207bf18efa2a684a31a35cd9f`  |
| `${…talos.git?ref/hash/short}`                                          | `0000000`                                  | `55021d7`                                   |

The run also reported `latest available: v1.15.0-beta.1`. The default policy
takes stable releases only, and says when a newer pre-release exists.

**An image,** `docker.io/alpine`, resolved to `3.24.4` and the digest of that
tag:

| Setter comment                        | Before                                 | After                                      |
| :------------------------------------ | :------------------------------------- | :----------------------------------------- |
| `${docker.io/alpine}`                 | `3.20.0@sha256:0000…`                  | `3.24.4@sha256:f59abe65…`                  |
| `${docker.io/alpine:tag}`             | `3.20.0`                               | `3.24.4`                                   |
| `${docker.io/alpine@digest}`          | `sha256:0000…`                         | `sha256:f59abe65…`                         |
| `${docker.io/alpine?name:tag}`        | `docker.io/alpine:3.20.0`              | `docker.io/alpine:3.24.4`                  |
| `${docker.io/alpine?name:tag@digest}` | `docker.io/alpine:3.20.0@sha256:0000…` | `docker.io/alpine:3.24.4@sha256:f59abe65…` |

**An Alpine package,** `git` in the `v3.23` `main` repository:

| Setter comment         | Before          | After           |
| :--------------------- | :-------------- | :-------------- |
| `git=${…&name=git}`    | `git=2.40.0-r0` | `git=2.52.1-r0` |
| `${…&name=git?branch}` | `v3.0`          | `v3.23`         |

**An npm package,** at the version its `latest` dist-tag names:

| Setter comment                              | Before           | After             |
| :------------------------------------------ | :--------------- | :---------------- |
| `${…/package/markdownlint-cli2}`            | `0.10.0`         | `0.24.2`          |
| `prettier@${…/package/prettier}`            | `prettier@3.0.0` | `prettier@3.10.2` |
| `${…/package/@commitlint/cli}`              | `17.0.0`         | `21.3.0`          |
| `${…/package/@commitlint/cli?semver/major}` | `17`             | `21`              |

**A crate,** at the highest stable version crates.io has not yanked:

| Setter comment                       | Before  | After    |
| :----------------------------------- | :------ | :------- |
| `${…/crates/taplo-cli}`              | `0.5.0` | `0.10.0` |
| `${…/crates/taplo-cli?semver/minor}` | `5`     | `10`     |

Text outside `${…}` in a setter comment is kept as written, so a version can sit
inside any string: an image reference, a URL, an `apk add` spec.
