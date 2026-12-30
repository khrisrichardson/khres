<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# kptdev/krm-functions-catalog

<!-- BEGIN modules -->

| Module                           | Path                           | What it is                                                                                                                                                                    |
| :------------------------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `krm-functions-catalog-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's kpt setters: that each names where its value comes from and writes one value, and that each pinned value's key mirrors its setter |

<!-- END modules -->

A setter is how this workspace pins a value: a `# kpt-set` comment on a YAML
scalar, whose template is the value with each part a setter writes as
`${setter}`, as kpt's `apply-setters` function in the KRM functions catalog
reads it:

```yaml
image: example.com/app:v1.2.0@sha256:5f3a # kpt-set: example.com/app:${example.com/app}@${example.com/app@digest}
```

[`pkg/setters`](pkg/setters) reads and writes them, so a KRM function and a
Dagger module that read setters through it cannot disagree on what a value's
setters hold. A value matches its template only whole, with every setter writing
something.

[`pkg/krmignore`](pkg/krmignore) reads a package's `.krmignore`, kpt's file for
what of a package a KRM function leaves alone, with the gitignore matcher kyaml
reads it with, so whatever reads a package through it skips what a KRM function
skips.

`setters.Write` writes each value in place with
[`inplace`](../../yaml/go-yaml/pkg/inplace), so the rest of the file stays as
written.

<!-- BEGIN library -->

| Package                          | What it does                                                                                                                                                                                                                | Plain Go |
| :------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/krmignore`](pkg/krmignore) | Reads a package's .krmignore as kyaml's LocalPackageReader does when a KRM function reads the package, with the gitignore matcher kyaml reads it with, so whatever looks for what the functions change skips what they skip | yes      |
| [`pkg/setters`](pkg/setters)     | Reads and writes setters: a YAML scalar's line comment, # \<key>: \<template>, whose template is the value with each part a setter writes as ${setter}, as kpt's apply-setters function reads them                          | yes      |

<details><summary>go get modules/kptdev/krm-functions-catalog/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/setters</summary>

Package setters reads and writes setters: a YAML scalar's line comment, #
\<key>: \<template>, whose template is the value with each part a setter writes
as ${setter}, as kpt's apply-setters function reads them. A Marker is the key;
Default is kpt's, kpt-set. One library reads and writes them, so every caller
agrees on what a value's setters hold.

A line may hold other comments beside a setter's, as in # why # \<key>:
\<template>. apply-setters itself, by its source at v0.3.2, reads only a setter
comment that comes first, and takes the rest of the line as its template, so it
would write a comment that follows into the value. Put other comments before the
setter's: apply-setters then leaves the line alone.

</details>

<!-- END library -->

```bash
cd modules/kptdev/krm-functions-catalog/pkg && go test ./...
```

## Running it

<!-- BEGIN running -->

| Command                                                                              | What it does                                                       |
| :----------------------------------------------------------------------------------- | :----------------------------------------------------------------- |
| [`dagger call krm-functions-catalog-validate --help`](cmd/validate)                  | lists the functions of `krm-functions-catalog-validate`            |
| [`dagger check krm-functions-catalog-validate/keys`](cmd/validate/keys.go#L42)       | fails when a pinned value's key does not mirror its kpt-set setter |
| [`dagger check krm-functions-catalog-validate/planted`](cmd/validate/planted.go#L50) | fails when a check of this module misses a planted problem         |
| [`dagger check krm-functions-catalog-validate/setters`](cmd/validate/setters.go#L53) | fails when a kpt-set setter names no source, file or known policy  |
| [`dagger check krm-functions-catalog-validate/values`](cmd/validate/values.go#L44)   | fails when a kpt-set setter writes two values                      |

<!-- END running -->
