# 13. A library builds with both supported Go releases

## Context

Go supports its two newest minor releases: each gets security fixes until the
release two after it ships. A module's `go` directive is the oldest Go that may
build it, and since Go 1.21 an older toolchain refuses the module outright.

Every Go module here takes its `go` directive from the pinned toolchain, which
the update generator writes. That is right for a Dagger module or a command:
only the pinned Go ever builds them, through the Dagger SDK, which builds each
Dagger module with the Go its directive names. A Go module another repository
imports is different: the importing repository's Go builds it, and a directive
at the newest patch release forces every consumer onto that release the day this
repository moves.

## Decision

- **Which modules.** A library module is a Go module that another Go module
  requires: what a Dagger module here replaces with a directory, and what
  another repository requires by its path. It is found from the `require` and
  `replace` directives of the repository's `go.mod` files, never from a path.
- **Their directive.** A library module's `go` directive is the oldest supported
  minor release, at its first patch: `go 1.26.0` while Go 1.27 is the newest.
  Code in it uses only what that release has.
- **Everything else** keeps the pinned toolchain's version, as the update
  generator writes it.
- **Held by a check.** A library module whose directive names a newer release
  than the oldest supported one fails, and so does one that no longer builds
  with that release's toolchain.
- **Moved with Go.** When a Go release ships, the upgrade that moves the pinned
  toolchain also moves every library module's directive to the new oldest
  supported release. The directive moves even while the pinned toolchain's own
  move waits for golangci-lint to be built with the new release (#302): the
  directive needs only the oldest supported release, which the pinned toolchain
  already builds, so the wait never leaves a library module on a release Go no
  longer supports.

## Alternatives

- **The pinned toolchain's version everywhere.** Its best case is one rule and
  the newest language features in every module. It makes every consumer upgrade
  Go whenever this repository does, including on a patch release.
- **The oldest release any dependency allows.** Its best case is the widest
  reach. It supports Go releases that no longer get security fixes, and it moves
  only when a dependency forces it, so nothing says when.

## Costs

- **Two Go versions to test against.** A library module builds and tests with
  the pinned toolchain and with the oldest supported release.
- **Newer language features wait** up to one release in library modules.

## Evidence

- [Go's release policy](https://go.dev/doc/devel/release#policy): "Each major Go
  release is supported until there are two newer major releases."
- [Go toolchains](https://go.dev/doc/toolchain): since Go 1.21 the `go` line is
  a minimum requirement, and an older toolchain refuses the module or switches
  to a newer one.
- All 89 Go modules here name `go 1.27.5`, the pinned toolchain's version.

## Revisit when

- Go changes how long it supports a release.
- No repository outside this one imports a library module, so no consumer's Go
  builds one.
