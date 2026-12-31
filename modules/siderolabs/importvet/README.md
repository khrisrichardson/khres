<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# siderolabs/importvet

<!-- BEGIN modules -->

| Module                | Path                             | What it is                                                                                                                                                                                   |
| :-------------------- | :------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `importvet`           | [`cmd/importvet`](cmd/importvet) | A Dagger module for importvet, Sidero Labs' linter for the import paths a Go package may depend on, directly or transitively, built from source at the commit of the tag pinned in pinned.go |
| `importvet-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that writes the import rules of the KRM functions' layering, which importvet-validate enforces                                                                               |
| `importvet-validate`  | [`cmd/validate`](cmd/validate)   | A Dagger module that checks the workspace's packages against its import rules with importvet                                                                                                 |

<!-- END modules -->

importvet follows imports transitively: a package that imports an allowed
package, which imports a denied one, is reported with the chain. The rules live
in `.importvet.yaml` files, and every rule file on a package's path applies, so
a file in a subdirectory adds to its parent's.

`importvet-transform/rules` writes the rules that guard the layering of the KRM
functions, from the pin transformers
[`kustomize`](../../kubernetes-sigs/kustomize) finds, so a new one is ruled with
no file written by hand. They follow what the functions import, package by
package, as `go list -deps -test` finds it in each pin transformer's module:

- **Every package a KRM function reaches**, its `cmd/transform` and Transformer
  API, and everything they import, their tests' imports included, never depends
  on Dagger: a function builds with plain `go build`, outside any Dagger module.
  It depends on this workspace's code only through the other packages the
  functions reach.
- **The KRM libraries** are the reached packages outside every pin transformer's
  module, such as those of
  [`kubernetes-sigs/kustomize`](../../kubernetes-sigs/kustomize) a function
  imports. **Each Transformer API**, in `*/*/api`, which consumers import for
  the types, may depend on this workspace's code only through them. Its tests
  may import the API too, since they use it from outside.
- **A package no function reaches** is not ruled, even in a library's module, so
  it may depend on Dagger, as a package that registers a concept with the engine
  does.

The rules sit in each function's `cmd/transform` and each `api` directory, since
importvet checks what a package imports transitively: from there they reach
exactly the packages the functions import. A rule file in a library's directory
would also rule every package below it, reached or not. Within one file the last
rule that matches decides; across files, any file can deny. The allowed packages
are listed by name, so a function that starts to import another of the
workspace's packages fails the check until the rules are written again, and the
new reach shows in their diff. What the rules add is the line Go cannot draw,
between a module's API and its own internals, and Dagger, a published module any
of them could require.

importvet reads the rule files at and below the directory it runs in, so the
check runs it in each Go module that holds one, and fails on a rule file that
lies in no module, since that file would govern nothing. importvet ignores a key
it does not know in a rule file without a word, so the check reads each file
into importvet's own configuration type first, and could not run when one holds
such a key.

importvet follows imports into required modules, so `importvet-validate` takes
the [private ones](../../golang/go/README.md#private-modules) by its `private`
and `privateModules` settings.

## Building it

importvet v0.2.0 requires `golang.org/x/tools` v0.17.0, which does not compile
with this workspace's Go. [`tool.yaml`](cmd/importvet/tool.yaml) raises it to
v0.26.0, under `requires`: it is a minimum, not a pin, so nothing moves it, and
importvet reports the same imports with it as with a later one.
`generate/installs` drops it once a release requires that version itself.

With the raised x/tools, importvet's own tests fail: it records each package's
imports as analysis facts that hold `*types.Package` pointers, which cannot be
serialized, and the test harness serializes every fact. So would
`go vet -vettool`. Its own command keeps facts in memory and enforces the rules,
transitive chains included, so the module runs the command directly.

## Running it

<!-- BEGIN running -->

| Command                                                                                  | What it does                                                       |
| :--------------------------------------------------------------------------------------- | :----------------------------------------------------------------- |
| [`dagger call importvet --help`](cmd/importvet)                                          | lists the functions of `importvet`                                 |
| [`dagger call importvet-transform --help`](cmd/transform)                                | lists the functions of `importvet-transform`                       |
| [`dagger call importvet-validate --help`](cmd/validate)                                  | lists the functions of `importvet-validate`                        |
| [`dagger check importvet-validate/imports`](cmd/validate/main.go#L76)                    | fails when a package imports a path an .importvet.yaml rule denies |
| [`dagger check importvet-validate/planted`](cmd/validate/planted.go#L47)                 | fails when a check of this module misses a planted problem         |
| [`dagger generate --generator=importvet-transform/rules -y`](cmd/transform/rules.go#L71) | writes the import rules of the KRM functions and their library     |
| [`dagger generate --generator=importvet/version -y`](cmd/importvet/main.go#L450)         | writes version.json: the first of --version, -version and version  |

| Package                           | Pinned by            | Verified by                                   | Value                                                  |
| :-------------------------------- | :------------------- | :-------------------------------------------- | :----------------------------------------------------- |
| `pkg:github/siderolabs/importvet` | `git/git`, by commit | the commit it names, which a build checks out | `v0.2.0@sha1:901eb124ac95761a4b6ad1999cbe2654c5ba53de` |

<!-- END running -->
