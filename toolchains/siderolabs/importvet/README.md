# siderolabs/importvet

<!-- BEGIN modules -->

| Module                | Path                             | What it is                                                                                                                                                                                  |
| :-------------------- | :------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `importvet`           | [`cmd/importvet`](cmd/importvet) | A Dagger module for importvet, Sidero Labs' linter for the import paths a Go package may depend on, directly or transitively, built from source at the commit of the tag pinned in env.yaml |
| `importvet-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that writes the import rules of the KRM functions' layering, which importvet-validate enforces                                                                              |
| `importvet-validate`  | [`cmd/validate`](cmd/validate)   | A Dagger module that checks the workspace's packages against its import rules with importvet                                                                                                |

<!-- END modules -->

importvet follows imports transitively: a package that imports an allowed
package, which imports a denied one, is reported with the chain. The rules live
in `.importvet.yaml` files, and every rule file on a package's path applies, so
a file in a subdirectory adds to its parent's.

`importvet-transform/rules` writes the rules that guard the layering of the KRM
functions, from the pin transformers
[`kustomize`](../../kubernetes-sigs/kustomize) finds, so a new one is ruled with
no file written by hand:

- **Every module a KRM function is built from**, its own and those its `go.mod`
  replaces, never depends on Dagger: a function builds with plain `go build`,
  outside any Dagger module. The rule sits at the module's root, so it covers
  the function's `cmd/transform` and `internal` packages, not only its API.
- **The KRM libraries**, the replaced modules that are not themselves functions,
  such as [`kubernetes-sigs/kustomize`](../../kubernetes-sigs/kustomize), may
  depend on no other code of this workspace than each other.
- **Each Transformer API**, in `*/*/api`, which consumers import for the CRDs,
  may depend on this workspace's code only through those libraries.

Within one file the last rule that matches decides; across files, any file can
deny. A rule saying which of the workspace's own modules a module may import
would add nothing its `go.mod` does not already say: their code is reachable
only through a `replace`. What the rules add is the line Go cannot draw, between
a module's API and its own internals, and Dagger, a published module any of them
could require.

importvet reads the rule files at and below the directory it runs in, so the
check runs it in each Go module that holds one, and fails on a rule file that
lies in no module, since that file would govern nothing.

## Building it

importvet v0.2.0 requires `golang.org/x/tools` v0.17.0, which does not compile
with this workspace's Go. The module raises it to the tag
[`golang/tools`](../../golang/tools) pins for deadcode, which it reads from the
`deadcode` module's `Pinned` function, so the workspace pins x/tools once. Once
a release requires a version that compiles, the raise changes nothing and can
go.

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
| [`dagger check importvet-validate/imports`](cmd/validate/main.go#L41)                    | fails when a package imports a path an .importvet.yaml rule denies |
| [`dagger generate --generator=importvet-transform/rules -y`](cmd/transform/rules.go#L63) | writes the import rules of the KRM functions and their library     |

| Pin                                           | Pinned by            | Verified by                                   | Value                                                  |
| :-------------------------------------------- | :------------------- | :-------------------------------------------- | :----------------------------------------------------- |
| `https://github.com/siderolabs/importvet.git` | `git/git`, by commit | the commit it names, which a build checks out | `v0.2.0@sha1:901eb124ac95761a4b6ad1999cbe2654c5ba53de` |

<!-- END running -->
