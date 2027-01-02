<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 10. The Go SDK comes from a fork that mounts Go caches

## Context

Every Dagger module here is a Go SDK module, and each builds its own process
before it runs. Its generated entrypoint builds it one of two ways. dagger/go,
the SDK's default, builds it package by package. Without dagger/go, it is one
`go build` in a fresh Go container, which the SDK mounts Go module and build
cache volumes around only for a target older than dagger/go's floor. This
workspace targets a newer Dagger, so a module built without dagger/go builds
every dependency from nothing, and the dozens of modules here share most of
them: the Dagger client, OpenTelemetry, genqlient.

Before it builds a module, the SDK generates the module's code from its scope:
the files the module reads and the clients it binds. As released, it reads the
scope through each client's module source, whose ID differs every run, so every
reconcile generates every scope again, whether or not a change affected it.

dagger/go does not suit this workspace. Its cold check was slower here, it
follows `replace` directives inside dependency modules, which the go command
ignores, and it builds with the patch of Go its image pins, older than the patch
these modules' `go.mod` files name (dagger/go#114).

## Decision

The Go SDK comes from `khrisrichardson/go-sdk`, pinned in `dagger.toml` by
commit: v1.16.0 with two changes. The first mounts the cache volumes around the
build of every module built without dagger/go, whatever its target
(dagger/go-sdk#122), as proposed upstream in dagger/go-sdk#123. The second
generates each scope from its files, read once, and from what generation reads
of each client (its schema file, ref, pin and kind), not from the client's
module source, so a scope whose inputs are unchanged is a cache hit
(dagger/go-sdk#130). Modules keep `daggerGo = false`. The fork is dropped, not
maintained, once a release carries both.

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
  reaches here only when the fork's changes are replayed onto it, on a branch of
  its own, and the pin names the new commit, or when the fork is dropped.
- **A fork to trust.** The pin names a commit of a fork, not a release of the
  SDK; its two changes are reviewed here, and the rest is the release.

## Evidence

- A traced `reconcile dagger-workspace --all` took 369s without the volumes, of
  which module builds held about 270s on its critical path: its widest batch ran
  twelve generators that each spent about 68s building and under a second
  running. With them, the same reconcile, rebuilding every module, took 180s,
  and that batch's builds took about 2s each.
- After a comment-only change to one module, a reconcile took 166s with the
  second change, against 214s without it: 67 of 69 scope generations were cache
  hits, against none, and generation's summed time fell to 79s.
- With 88 modules, `generate --go-sdk` after an edit of a README that no module
  reads took 17.7s and generated no scope again. Reading the files outside a
  module from a directory below the root, where the engine adds every file of
  that directory once `.gitignore` applies, it took 73.9s and generated 77.
- dagger/go-sdk#122's reproduction rebuilds a module in 1.3s after an edit with
  the volumes, against 10.4s without.

## Revisit when

- A go-sdk release mounts the volumes for a module built without dagger/go and
  generates a scope from what it reads: pin `github.com/dagger/go-sdk` again and
  drop the fork.
- dagger/go builds these modules, and a cold check with it is no slower: turn
  `daggerGo` back on, and the fork has nothing left to do.
