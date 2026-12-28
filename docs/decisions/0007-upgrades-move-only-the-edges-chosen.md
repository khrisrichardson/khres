<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 7. Upgrades move only the edges chosen

## Context

A Go module's requirements form a graph, and an upgrade decides which edges of
it move. The common tools move too much or too little. `go get -u ./...` moves
every edge to the newest release, including the indirect ones, which their
direct requirements were not built or tested against. Leaving the graph alone
leaves known fixes unapplied. Two edges here must not move on their own at all:
the Dagger SDK, which must match the engine the modules are generated for, and
the libraries of a port of Talos code, which must match what Talos builds with.

## Decision

`go-generate/update` moves each Go module's **direct** requirements, each to
`@upgrade`: its newest release, or the version required now when that is newer,
so a module on a prerelease is not moved back. A version the module proxy says
was published after the release-age floor's cutoff, the one the pins wait for,
gives way to the newest older one. The indirect requirements follow what the
direct ones declare. Two edges are held:

- `dagger.io/dagger` moves to the release `targetVersion` in `dagger.toml`
  names, the one the Go SDK generates the modules for. `@upgrade` would never
  move it: its releases are prereleases, newer than any release, so the version
  required now always wins.
- A module marked `//talos:ports github.com/siderolabs/talos` holds the
  libraries its port reaches at the versions the pinned Talos release requires,
  written by `talos-transform/port`, which `go-generate/update` cannot move.

Then every requirement of each module, direct or indirect, that a vulnerability
[osv.dev](https://osv.dev) knows still affects moves to the smallest version
that fixes it, whether the module's code reaches the vulnerability or not: the
smallest move that clears it, not the newest release. The fix is a floor, not a
pin: another fix's release may require a newer version, as `golang.org/x/net`
v0.64.0 requires `golang.org/x/crypto` v0.60.0 where v0.59.0 fixes x/crypto, so
a requirement already at or past its fix stays where it is. A fix osv.dev names
as an untagged commit waits for the first tagged release at or above it. The
held edges stay where they are.

A fix also waits when a rule of `update-policy.yaml` states that the requirement
may not go there: a range that leaves the fix out, or that someone approves the
move first. So does one whose release needs another requirement past such a
rule, in this module or in one that reads it from its directory. The requirement
still takes the part of the fix that the rules allow. With no rule, the fix is
taken, across a minor or a major version too. `transform/floors` writes these
moves and goes on, and `transform/held-fixes` fails and names each fix that a
rule keeps out, with the vulnerability and the rule. Wolfi's packages follow the
same rules.

An npm tool's lock takes the same two steps. Its direct edges are the packages
its `pinned.go` pins, which the pin transformers move to their newest releases.
Each version in the lock that a vulnerability osv.dev knows affects is then
replaced by the smallest version that fixes it. The tool's `overrides`
generator, which runs with the weekly update, writes those replacements to
`overrides.json`, each keyed by the vulnerable version alone, and `lock` writes
them into `package.json`'s `overrides`. The generator reads the lock npm
resolves without overrides, so a replacement lasts only while the version it
replaces would otherwise be installed.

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
- **Taking every fix, whatever a rule says.** Its best case is that nothing
  stays vulnerable. But a rule states why its pin stays, such as a version that
  nothing here can use yet, and a floor that ignores it moves the pin past that
  reason with nothing said.
- **Failing the generator on a fix a rule keeps out.** Its best case is one
  place that both moves and reports. It would stop every reconcile, so no other
  fix could land until the rule changed.
- **Fixing only what the code reaches,** from govulncheck. Its best case is the
  fewest moves: a vulnerability in code nothing calls changes nothing at run
  time. But govulncheck sees only the modules a module's packages load, so a
  requirement go.mod names for version selection alone stays at a vulnerable
  version that osv-scanner, and OpenSSF Scorecard with it, counts against the
  repository. `vuln-validate` still fails on what the code reaches.

## Costs

- **Indirect dependencies lag** until a direct dependency moves them, but for a
  known vulnerability, which the vulnerability pass moves past at once. An
  indirect requirement moved that way runs at a version its direct dependency
  was not released with; the fix is the smallest that clears the vulnerability,
  and the checks build and test every module against it.
- **An npm override can install a version outside the range its dependent
  declares,** as KaTeX 0.18.2 is installed for `micromark-extension-math`, which
  asks for `^0.16.0`. npm installs it without complaint, and the tool's checks
  run against the result.
- **A rule can keep a known vulnerability in.** `transform/held-fixes` fails
  until the rule or the pin changes. A new advisory can make it fail on a change
  that has nothing to do with it, so a workspace may skip it there and run it on
  a schedule.
- **A held edge is a decision to stay behind.** The Talos port keeps Talos's
  versions of the libraries it ports, so it carries any defect Talos carries, as
  a Talos node does; that is the point of the port.

## Evidence

- With direct edges only, `k8s.io/apimachinery` keeps the `k8s.io/kube-openapi`
  it was released with, and every module of the workspace builds and is tidy
  after an update.
- govulncheck, in its default scan and in `-scan module`, reports nothing for
  `golang.org/x/net` v0.61.0, which syft's go.mod requires and osv.dev lists two
  vulnerabilities in: none of the 40 modules syft's packages load is it.
- osv.dev lists one vulnerability in the 90 packages of markdownlint-cli2's
  lock: KaTeX 0.16.47, fixed in 0.18.2, which `micromark-extension-math` brings
  in with `^0.16.0`. Its newest release still asks for `^0.16.0`, so no move of
  a direct edge clears it.
- The `replace` block `talos-transform/port` writes carries the reason the
  replaces check asks of every `replace`, so the held versions explain
  themselves where they are written.

## Revisit when

- Go's tooling grows a way to upgrade a graph's direct edges and hold named
  ones, making the script a command.
- A vulnerability fix breaks a direct dependency built against the older
  indirect version, which would make the smallest fix too large to take alone.
