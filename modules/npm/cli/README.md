<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# npm/cli

`npm/cli` is a [KRM function](cmd/transform), configured by its
[`Transformer` API](api/v1alpha1), that keeps npm package pins at the version
`npm install` takes, and the `npm` module that installs them.

<!-- BEGIN modules -->

| Module | Path                 | What it is                                                                                                            |
| :----- | :------------------- | :-------------------------------------------------------------------------------------------------------------------- |
| `npm`  | [`cmd/npm`](cmd/npm) | A Dagger module for npm, the Node.js package manager, on the pinned Wolfi image with Node.js from the active LTS line |

<!-- END modules -->

The `npm` module's `package` writes a lockfile for the npm packages a tool's
`pinned.go` pins, and its `install` installs from it, never running install
scripts.

## How a run works

It runs as every pin transformer does, through the KRM library: see
[how a run works](../../kubernetes-sigs/kustomize#how-a-run-works).

## Setters

<details><summary>Setter forms</summary>

| Setter                   | Example           |
| :----------------------- | :---------------- |
| `${<page>}`              | `21.3.0`          |
| `${<page>?name}`         | `@commitlint/cli` |
| `${<page>?semver/major}` | `21`              |

</details>

A setter names the package by its page on npmjs.com, and the transformer writes
its version:

```yaml
WWW_NPMJS_COM_PACKAGE_MARKDOWNLINT_CLI2: 0.24.2 # kpt-set: ${https://www.npmjs.com/package/markdownlint-cli2}
WWW_NPMJS_COM_PACKAGE_COMMITLINT_CLI: 21.3.0 # kpt-set: ${https://www.npmjs.com/package/@commitlint/cli}
WWW_NPMJS_COM_PACKAGE_PRETTIER: 3.10.2 # kpt-set: ${https://www.npmjs.com/package/prettier}
```

A setter can also sit inside a longer value, such as `prettier@${…}`.

The other `?semver/` parts are the ones the [Git transformer](../../git/git)
documents.

That is the only form it reads. A setter that names npm any other way, such as
`registry.npmjs.org/<name>`, `/packages/<name>`, a trailing slash or `npm.js`,
fails the run and names the file.

## Transformer

By default, the transformer takes the version the `latest` dist-tag names, the
one `npm install` chooses. It never takes a deprecated version. When the
`latest` version is filtered out, or deprecated, it takes the newest stable
version left, and with no stable version, the newest pre-release. A newer
version than the one taken is reported in the results. A package whose every
version is deprecated keeps its pins, and the results report them as
`held-all-withdrawn`, with the publisher's message. A `Transformer` resource
changes the choice:

```yaml
apiVersion: cli.npm.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://www.npmjs.com/package/prettier
spec:
  policy:
    semver:
      constraints: ">= 3.0.0, < 4.0.0"
  gitRef: https://github.com/prettier/prettier.git
```

Its [CRD](api/v1alpha1/cli.npm.khres.dev_transformers.yaml), which
controller-gen writes from the Go types, gives its fields. The filter, policy
and target fields every pin transformer shares are listed once, in
[the KRM library](../../kubernetes-sigs/kustomize#fields-every-transformer-shares):

<!-- BEGIN fields -->

<details><summary>7 fields</summary>

| Field                  | Type            | Description                                                                                                                                                                                                                                  |
| :--------------------- | :-------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `spec.filter`          | object          | Filter limits which versions are candidates, by regular expression or exact match. When unset, every version the registry has not deprecated is a candidate.                                                                                 |
| `spec.gitRef`          | string          | GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved version is the highest version allowed.                                                                                                                     |
| `spec.npmPackage`      | object          | NpmPackage is the package to read versions of.                                                                                                                                                                                               |
| `spec.npmPackage.name` | string          | Name is the package name, scoped or not.                                                                                                                                                                                                     |
| `spec.npmPackage.url`  | string          | URL is the package's page, e.g. <https://www.npmjs.com/package/markdownlint-cli2> or <https://www.npmjs.com/package/@scope/name>. It is also the setter name, and gives Name when Name is empty. The default is the name of the Transformer. |
| `spec.paths`           | list of strings | Paths lists the YAML fields to set to the selected version, in KRM path format.                                                                                                                                                              |
| `spec.policy`          | object          | Policy chooses the winning version among the candidates. When unset, the version the package's latest dist-tag names wins, as npm install would choose it.                                                                                   |

</details>

<!-- END fields -->

With a policy, the policy decides and the dist-tag is not consulted. A package
whose versions cannot be read fails the run, as do setters that cannot be
written.

## Registries and tokens

It reads the registry's abbreviated metadata, the document `npm install` reads,
in process, with [`pkg/registry`](pkg/registry). The registry is
`npm_config_registry`, or `NPM_CONFIG_REGISTRY`, when set, as for npm itself;
otherwise `https://registry.npmjs.org`. `NPM_TOKEN`, when set, is sent as a
bearer token.

## npm

`install` runs `npm audit signatures` after `npm ci`, so every installed package
must carry a valid npm registry signature, and a valid provenance attestation
where it publishes one, or the install fails.

## Library

<!-- BEGIN library -->

| Package                            | What it does                                                                                                                                                           | Plain Go |
| :--------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/lock`](pkg/lock)             | Reads which packages the package-lock.json files of a tree lock, each at the one version that npm installs from it, and which of them are from npm's own registry      | yes      |
| [`pkg/pins`](pkg/pins)             | Registers how the version an npm package is pinned at is looked up, so a program that moves pins asks npm's registry when it imports this package                      | no       |
| [`pkg/pins/order`](pkg/pins/order) | Registers the order of the versions of npm packages, which are semantic ones, so a program that holds a floor to rises has it when it imports this package alone       | no       |
| [`pkg/registry`](pkg/registry)     | Reads an npm package's install metadata from an npm registry                                                                                                           | yes      |
| [`pkg/settings`](pkg/settings)     | Reads npm's settings file, an .npmrc, as npm does, and gives the tokens it holds to what asks a registry by the context of the call, so none is ever written to a file | yes      |

<details><summary>go get modules/npm/cli</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/npm/cli@$COMMIT" \
	"$at/git/git@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/npm/cli/pkg/pins</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/npm/cli/pkg/pins@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/npm/cli@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/lock</summary>

Package lock reads which packages the package-lock.json files of a tree lock,
each at the one version that npm installs from it, and which of them are from
npm's own registry.

It is a Go package, not a Dagger module, so whoever asks a database about those
packages and whoever judges them by its answer read a lock the same way.

</details>

<details><summary>pkg/registry</summary>

Package registry reads an npm package's install metadata from an npm registry.

It is a Go package, not a Dagger module, so Go code that decides from a
package's versions reads them in process, with no Dagger call.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                                     | What it does                                                                  |
| :---------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/npm/cli changes --source=.` | runs the KRM function on the workspace, and asks before applying its changes  |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/npm/cli digest`             | prints the digest of the function's image, which its reproducible build fixes |
| [`dagger call npm --help`](cmd/npm)                                                                         | lists the functions of `npm`                                                  |
| `dagger generate --generator=npm/wolfi-lock -y`                                                             | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,          |

| Package                   | Pinned by               | Verified by                                    | Value        |
| :------------------------ | :---------------------- | :--------------------------------------------- | :----------- |
| `pkg:apk/wolfi/nodejs-26` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `26.15.1-r0` |
| `pkg:apk/wolfi/npm-12`    | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `12.2.3-r7`  |

<!-- END running -->
