<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 22. A library module meets the bar it ships

## Context

The library asks every repository that adopts it to hold its code to the
admission bar. A consumer imports the library's code into its own build, so a
fault there becomes the consumer's fault: a race, a leaked goroutine, a test
that passes by luck, a parser that panics on input it didn't expect, a license
the consumer can't accept. The library can't ask more of its consumers than of
itself.

## Decision

Every library module meets these requirements, each held by its own check, or
not yet where it says so, and tracked by the issue named.

- **Races and leaks.** Every `go test` runs with `-race`, and every package that
  starts a goroutine itself and has tests verifies at exit that it leaked none
  (#166).
- **Hermetic unit tests.** A unit test reaches no network and reads nothing
  outside its package and the module cache. It runs where a network call fails
  (not yet: #167). A test that needs a registry or an engine is an integration
  test, behind a build tag.
- **No flakes, and no retries.** A test that fails and then passes on the same
  commit leaves the required run and gets an issue that names it, and the
  quarantine list is a file a check reads (not yet: #168). Nothing retries a
  failed test: CI runs a command again only when its errors name the network and
  no Go test failed in it.
- **Benchmarks on the hot paths.** Planning, ownership and discovery are
  benchmarked over generated trees of increasing size, and a significant
  regression fails the change (not yet: #169).
- **No panic** outside tests and test-support packages. Code returns errors, so
  a caller decides what a failure means.
- **Licenses**, a dependency allowlist and a header on every file, as the
  decision
  [Apache-2.0, with a DCO sign-off on every commit](0024-apache-2-with-a-dco-sign-off.md)
  sets them (#171).
- **Fuzzed parsers.** Every parser of external text has a fuzz test seeded with
  real inputs. It never panics, and round trips hold where it has an inverse
  (#162).
- **Mutation testing on a sample.** A sample of the engine's model packages is
  mutated, and each surviving mutant is killed by a new test or explained (not
  yet: #161).
- **The compatibility promise**, at every version, as the decision
  [an incompatible change is a breaking release](0014-an-incompatible-change-is-a-breaking-release.md)
  sets it.

## Alternatives

- **A coverage percentage.** Its best case is one number to watch. Tests that
  can't fail satisfy it. Mutation testing measures what coverage stands in for,
  and the README's Declined list records why the percentage is declined.
- **Retrying flaky tests.** Its best case is a green run despite a flaky test. A
  retry hides a race or an order dependence that will fail a consumer.
- **A leak check in every package with tests.** Its best case is a goroutine
  that a library started for a package that starts none. In 201 such packages it
  finds one fault, and only on a machine with an SSH agent, which CI doesn't
  have. For that, each package would carry a `TestMain` and each module goleak.
- **The bar for consumers only.** Its best case is less work here. A library
  that doesn't meet its own bar can't show that the bar is achievable.

## Costs

- **Slower test runs.** The race detector multiplies run time and memory.
- **A leak check per package that starts goroutines**, and a fuzz corpus per
  parser to keep.
- **Quarantined tests need owners.** A flaky test leaves the required run but
  stays a debt until fixed or deleted.

## Evidence

- [The Go race detector](https://go.dev/doc/articles/race_detector).
- [goleak](https://github.com/uber-go/goleak): `VerifyTestMain` fails a package
  whose tests leave goroutines running.
- [Go fuzzing](https://go.dev/doc/security/fuzz/).
- `.golangci.yml`, forbidigo: `panic` refused outside tests and test-support
  packages.

## Revisit when

- Go's test tooling detects leaks or flakes itself, so a check of our own is no
  longer needed.
- A goroutine leak reaches a consumer from a package that starts none itself.
