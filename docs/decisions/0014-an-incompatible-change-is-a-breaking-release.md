<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 14. An incompatible change is a breaking release

## Context

Another repository uses this one in two ways: it imports a library module's Go
packages, and it calls a Dagger module's functions. A Go consumer pins a commit,
which Go turns into a pseudo-version. A Dagger consumer pins the commit
directly. The release notes name the commit of each module's version (decision
14). There is one version, the release's, and no tag per module. Until Dagger
can load a module from an image, each module's version is a layerless OCI
pointer that names that commit.

Go's compatibility promise rests on semantic import versioning. Within a major
version, a newer release builds whatever the older one built, and a v2 module
has a path of its own. Go reads that promise from a module's own version tags. A
module here has none, so every pseudo-version Go computes for it is v0, which
promises nothing. Dagger has no promise of its own for function signatures.

So the one version a consumer can read is the release's, and the one signal of a
break is the release notes. The decision
[releases are cut weekly, from the commits](0012-releases-are-cut-weekly-from-the-commits.md)
already moves the major version on a breaking change, or the minor while the
major is 0. It knows a change is breaking only when the commit header says so,
and nothing checks the header against the change.

## Decision

An incompatible change to what a consumer uses is a breaking change, at every
version, 0.x included, and a check holds each commit to it.

- **What a consumer uses.**
  - The exported Go API of each library module, found by the rule of
    [a library names the oldest Go its dependencies allow](0013-a-library-names-the-oldest-go-its-dependencies-allow.md).
    `internal` packages are left out, since no other module can import them.
  - Each Dagger module's interface: its objects and their functions, fields,
    arguments, types and defaults. Checks and generators are included, since a
    consumer runs them by name.
- **What is incompatible.**
  - For Go, what `golang.org/x/exp/apidiff` reports as incompatible: a removed
    or renamed identifier, a changed signature, a method added to an interface.
  - For Dagger: a removed or renamed module, object, function, field or
    argument; a changed argument or return type; an optional argument made
    required, or a new required argument; a changed default.
  - A default that a setter writes is a pin. Pins move with every upgrade, so
    moving one is not incompatible. Every other default is part of the
    interface.
- **What the check compares.** It compares the change against the newest release
  tag's commit, the base `release plan` reads. An incompatible change fails
  unless its commit is marked breaking, with `!` in the header or a
  `BREAKING CHANGE:` footer. The mark is what moves the version under the
  decision
  [releases are cut weekly, from the commits](0012-releases-are-cut-weekly-from-the-commits.md).
  A change that adds without removing passes unmarked.
- **What consumers get.** They read a break in the release notes before they
  move a pin. Breaking changes are listed whole, so a consumer reads each one's
  summary. Nothing breaks silently between two releases with the same major
  version, or the same minor while the major is 0.

There is no deprecation window. A break is announced by the release that makes
it, not one or more releases ahead of it.

## Alternatives

- **The promise from 1.0 only**, as semantic versioning allows. Its best case is
  free change while the interfaces settle. A first consumer would arrive before
  1.0 and meet breaks the notes never named, which is the migration the promise
  exists to prevent. Marking a break at 0.x costs a `!`.
- **`gorelease`.** Its best case is Go's own report, with the suggested next
  version. It reads the base from a version of the module itself, so it needs
  the tag per module this repository does without. `apidiff`, which it runs
  underneath, compares two trees directly.
- **A version per module.** Its best case is that a break in one module moves
  only that module's version. It needs a tag per module per release, or module
  images Dagger can't load yet
  ([dagger/dagger#11072](https://github.com/dagger/dagger/issues/11072)).
- **A deprecation window.** Its best case is a consumer that moves before the
  old form goes. Each removal waits a release, and old and new forms have to be
  kept working side by side. With weekly releases and notes that list each
  break, that cost buys little until consumers ask for it.

## Costs

- **One module's break moves every module's version.** A consumer of an
  untouched module still sees a major or minor bump, and reads in the notes that
  it doesn't apply to them.
- **A rename is a break.** Renaming a package into whole words (#204), or a
  function, has to be marked. Grouping renames reduces the count but doesn't
  remove the cost.
- **The check reads the commit header.** A breaking change whose commit header,
  the one that lands, lacks `!` fails, and is fixed by amending the commit.
- **Two comparisons per change.** The check compares the Go API of each library
  module the change affects, and the Dagger interface of each Dagger module it
  affects.

## Evidence

- [Go 1 and the Future of Go Programs](https://go.dev/doc/go1compat), and
  [module version numbering](https://go.dev/doc/modules/version-numbers): v0
  makes no stability or backward-compatibility guarantees, and a v2+ module has
  a path of its own.
- [Pseudo-versions](https://go.dev/ref/mod#pseudo-versions): without a tag, Go
  computes `v0.0.0-<time>-<commit>`.
- [Semantic Versioning 2.0.0](https://semver.org), item 4: anything may change
  at any time in major version zero.
- [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/):
  a breaking change is marked with `!` or a `BREAKING CHANGE:` footer.
- 20 library modules here by the rule of
  [a library names the oldest Go its dependencies allow](0013-a-library-names-the-oldest-go-its-dependencies-allow.md),
  and 67 Dagger modules.

## Revisit when

- Dagger loads modules from images
  ([dagger/dagger#11072](https://github.com/dagger/dagger/issues/11072)), so
  each module can have its own version.
- The first outside consumer asks for a deprecation window.
- The images move to 1.0.0.
