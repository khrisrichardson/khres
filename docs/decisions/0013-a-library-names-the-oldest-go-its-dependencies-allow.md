<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 13. A library names the oldest Go its dependencies allow

## Context

Go supports its two newest minor releases: each gets security fixes until the
release two after it ships. A module's `go` line is the oldest Go that may build
it, and since Go 1.21 an older toolchain refuses the module outright. A module's
`go` line is at least the `go` line of every module in its graph, which
`go mod tidy` raises it to.

A Dagger module or a command is built only by the pinned toolchain: the Dagger
SDK builds each Dagger module with the Go its `go` line names. A Go module
another module requires, here or in another repository, is different: the
requiring module's Go builds it, and a `go` line at the newest patch release
forces every consumer onto that release the day this repository moves.

## Decision

- **Which modules.** A library module is a Go module that another module of this
  repository requires or replaces a requirement with, or one that has no program
  and has a package another repository can import. It is found from the
  repository's `go.mod` and Go files, never from a list or a setting. A program
  that no build includes, as one under `//go:build ignore`, does not count, and
  nor does a package that is a test or `internal`.
- **A module with both**, a program and such packages, is a library only when
  another module here requires it. The check names each of the others in a note,
  since one may be published as a library.
- **Their `go` line** is the higher of two floors: the oldest supported minor
  release at its first patch, `go 1.26.0` while Go 1.27 is the newest, and the
  highest `go` line in the module's graph. Code in it uses only what that
  release has.
- **Everything else** names the pinned toolchain's version.
- **No `toolchain` line.** The pinned toolchain, the newest Go release, builds
  every module here, and it runs with `GOTOOLCHAIN=local`, which ignores a
  `toolchain` line, as every consumer's build does for a module it requires.
- **Held by a check.** `go-validate directives` fails a library module whose
  `go` line is not its floor, naming the module of its graph that sets the
  floor, and any other module whose `go` line is not the pinned toolchain's
  version.
- **Moved with Go.** The weekly update derives the first floor from the pinned
  toolchain, sets each library module's `go` line to it, and lets `go mod tidy`
  raise it to the second. When the pinned toolchain moves to a new minor
  release, the floor moves with it.

## Alternatives

- **The pinned toolchain's version everywhere.** Its best case is one rule and
  the newest language features in every module. It makes every consumer upgrade
  Go whenever this repository does, including on a patch release.
- **Only a module that another here requires is a library.** Its best case is
  that `go.mod` files alone decide. A repository that publishes one library has
  none by it, so that library names the newest Go and nothing compares its API
  between releases.
- **A setting that names the published libraries.** Its best case is that a
  library with a program of its own counts as one. It is a list to keep, and the
  note says which module would need it.
- **The oldest supported release alone.** Its best case is that a consumer on
  either supported release can build every library. A module cannot name a `go`
  line below its dependencies', so 15 of the 20 library modules cannot meet it.
- **The oldest any dependency allows, with no supported floor.** Its best case
  is the widest reach. It claims Go releases that no longer get security fixes,
  which nothing here builds or tests with.
- **A `toolchain` line naming the pinned toolchain.** Its best case is that a
  local `go` command switches to the pinned release. It is a second pin of the
  toolchain beside the Wolfi package, read by no build here, and ignored by
  every consumer.

## Costs

- **The `go` line is a promise only the pinned toolchain tests.** Nothing here
  builds a library module with the release its `go` line names.
- **Newer language features wait** in a library module until its dependencies or
  the supported floor reach their release.
- **A dependency raises the line.** When a dependency moves to a newer `go`
  line, every library module whose graph holds it follows.

## Evidence

- [Go's release policy](https://go.dev/doc/devel/release#policy): "Each major Go
  release is supported until there are two newer major releases."
- [Go toolchains](https://go.dev/doc/toolchain): since Go 1.21 the `go` line is
  a minimum requirement, a module's `go` line is at least each dependency's, and
  `GOTOOLCHAIN=local` always runs the bundled toolchain; a `toolchain` line has
  effect only in the main module.
- 20 library modules here. With every `go` line set to `go 1.26.0` and tidied, 5
  keep it, and 15 rise: to `go 1.27` for `dagger.io/dagger`, to `go 1.27.0` for
  `k8s.io/kube-openapi` and `sigs.k8s.io/kustomize/kyaml`, and to `go 1.27.3`
  for `github.com/sigstore/sigstore-go`.
- The `golang` module sets `GOTOOLCHAIN=local` in every Go container.

## Revisit when

- Go changes how long it supports a release.
- No repository outside this one requires a library module, so no consumer's Go
  builds one.
