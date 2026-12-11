# 12. The Go SDK comes from a fork that mounts Go caches

## Context

Every Dagger module here is a Go SDK module, and each builds its own process
before it runs. Its generated entrypoint builds it one of two ways. dagger/go,
the SDK's default, builds it package by package. Without dagger/go, it is one
`go build` in a fresh Go container, which the SDK mounts Go module and build
cache volumes around only for a target older than dagger/go's floor. This
workspace targets a newer Dagger, so a module built without dagger/go builds
every dependency from nothing, and the dozens of modules here share most of
them: the Dagger client, OpenTelemetry, genqlient.

dagger/go does not suit this workspace. Its cold check was slower here, it
follows `replace` directives inside dependency modules, which the go command
ignores, and it builds with the patch of Go its image pins, older than the patch
these modules' `go.mod` files name (dagger/go#114).

## Decision

The Go SDK comes from `khrisrichardson/go-sdk`, pinned in `dagger.toml` by
commit: v1.13.0 with one change, which mounts the cache volumes around the build
of every module built without dagger/go, whatever its target
(dagger/go-sdk#122). Modules keep `daggerGo = false`. The change is the one
proposed upstream, in dagger/go-sdk#123, so the fork is dropped, not maintained,
once a release carries it.

## Alternatives

- **The SDK as released.** Its best case is no fork to follow. Every module then
  builds its dependencies from nothing, after every change to it.
- **dagger/go, as the SDK intends.** Its best case is the SDK's own caching, per
  package. It fails on the `go.mod` files here and was slower cold.
- **A patch applied at generation**, rewriting the entrypoint the SDK writes.
  Its best case is the upstream SDK's source. A generated file would then differ
  from its generator's output, and the reconcile would fail it.

## Costs

- **The SDK moves by hand.** The weekly upgrade moves `dagger.lock`, but a
  source pinned by commit names no newer release, so a new go-sdk release
  reaches here only when the fork's one change is replayed onto it, on a branch
  of its own, and the pin names the new commit, or when the fork is dropped.
- **A fork to trust.** The pin names a commit of a fork, not a release of the
  SDK; its one change is reviewed here, and the rest is the release.

## Evidence

- A traced `transform reconcile --all` took 369s without the volumes, of which
  module builds held about 270s on its critical path: its widest batch ran
  twelve generators that each spent about 68s building and under a second
  running. With them, the same reconcile, rebuilding every module, took 180s,
  and that batch's builds took about 2s each.
- dagger/go-sdk#122's reproduction rebuilds a module in 1.3s after an edit with
  the volumes, against 10.4s without.

## Revisit when

- A go-sdk release mounts the volumes for a module built without dagger/go: pin
  `github.com/dagger/go-sdk` again and drop the fork.
- dagger/go builds these modules, and a cold check with it is no slower: turn
  `daggerGo` back on, and the fork has nothing left to do.
