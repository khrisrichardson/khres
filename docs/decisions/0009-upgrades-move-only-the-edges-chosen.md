# 9. Upgrades move only the edges chosen

## Context

A Go module's requirements form a graph, and an upgrade decides which edges of
it move. The common tools move too much or too little. `go get -u ./...` moves
every edge to the newest release, including the indirect ones, which their
direct requirements were not built or tested against. Leaving the graph alone
leaves known fixes unapplied. Two edges here must not move on their own at all:
the Dagger SDK, which must match the engine the modules are generated for, and
the libraries of a port of Talos code, which must match what Talos builds with.

## Decision

`transform/update` moves each Go module's **direct** requirements, each to
`@upgrade`: its newest release, or the version required now when that is newer,
so a module on a prerelease is not moved back. The indirect requirements follow
what the direct ones declare. Two edges are held:

- `dagger.io/dagger` moves to the release `targetVersion` in `dagger.toml`
  names, the one the Go SDK generates the modules for. `@upgrade` would never
  move it: its releases are prereleases, newer than any release, so the version
  required now always wins.
- A module marked `//khres:ports github.com/siderolabs/talos` holds the
  libraries its port reaches at the versions the pinned Talos release requires,
  written by `talos-transform/port`, which `transform/update` cannot move.

Then `govulncheck` runs in each module, and every dependency whose vulnerability
the module's code reaches moves to the version that fixes it.

## Alternatives

- **`go get -u ./...`**, every edge to its newest. Its best case is the freshest
  graph in one command. It moves `k8s.io/kube-openapi` past the release
  `k8s.io/apimachinery` was built with, to one built for the next Kubernetes
  release, which `apimachinery` does not compile against.
- **Pinning everything, moving nothing until it breaks.** Its best case is a
  build that does not change under you. Fixes then arrive only when someone
  looks, which a supply-chain check cannot wait for.
- **`@latest` for the direct edges.** Its best case is simplicity. It moves a
  module on a prerelease, such as the Dagger SDK, back to the last release.

## Costs

- **Indirect dependencies lag** until a direct dependency moves them, so a fix
  in an indirect module waits for a release of the module that requires it. The
  vulnerability pass closes that gap for every vulnerability the code reaches,
  and only those.
- **A held edge is a decision to stay behind.** The Talos port keeps Talos's
  versions of the libraries it ports, so it carries any defect Talos carries, as
  a Talos node does; that is the point of the port (decision 7).

## Evidence

- With direct edges only, `k8s.io/apimachinery` keeps the `k8s.io/kube-openapi`
  it was released with, and every module of the workspace builds and is tidy
  after an update.
- The `replace` block `talos-transform/port` writes carries the reason the
  replaces check asks of every `replace`, so the held versions explain
  themselves where they are written.

## Revisit when

- Go's tooling grows a way to upgrade a graph's direct edges and hold named
  ones, making the script a command.
- An indirect dependency's lag costs a fix that the vulnerability pass does not
  catch, such as one govulncheck has no data for.
