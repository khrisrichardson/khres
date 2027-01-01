<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 15. Repositories couple only through pins

## Context

Another repository uses this one by importing a library module's Go packages and
by calling a Dagger module's functions. Inside this repository, every version
that moves is a pin: a value a setter writes, bound by name, which a pin
transformer resolves and an upgrade moves (the decision
[pins are setters, bound by name](0002-pins-are-setters-bound-by-name.md)).
Between repositories, the same rule applies, or a consumer holds something no
transformer can see or move.

A version has to name exact code, stay findable, and cost the producing
repository little. Go gives a module in a subdirectory a version only through a
VCS tag prefixed with its directory. Dagger documents the same convention for a
repository of modules. Either way, that means a tag per module per release: with
about 85 modules and a weekly release, a few hundred tags a month beside the
release tags. Dagger can't yet load a module from an OCI image
([dagger/dagger#11072](https://github.com/dagger/dagger/issues/11072)), which
would give each module a versioned artifact without a tag.

## Decision

A consumer reaches this repository's code only through a pin, and the pin is a
commit.

- **One version per release.** A release is one `v<semver>` tag for the whole
  repository (the decision
  [releases are cut weekly, from the commits](0012-releases-are-cut-weekly-from-the-commits.md)).
  No module has a tag of its own.
- **The pin is a commit.** A Go consumer requires `<module>@<commit>`, which Go
  turns into a pseudo-version and `go.sum` makes exact. A Dagger consumer
  installs `<repo>/<dir>@<commit>`.
- **A release's tag names its commit, and nothing else is published for that.**
  A consumer's update tool finds the newest release among the repository's tags
  and writes its commit, so a weekly upgrade moves a module's pin the way it
  moves any other.
- **The release notes give the pin.** They name the commit once, with the form a
  Go and a Dagger consumer write, and each module that moved or went since the
  last release (#235). A library's README names every library of this repository
  it needs, since a consumer requires each at the same commit.
- **Only through pins.** A submodule, a subtree merge or a Git LFS pointer
  couples repositories outside the pins, and a check refuses each one (not yet:
  #266).
- **One direction.** Pins between two repositories point one way, and a check
  refuses a cycle (not yet: #266). An upgrade moves only the modules whose
  content changed, not every module pinned to the same commit (not yet: #266).

A module's image, pinned by digest, takes the commit's place once Dagger loads
modules from images.

## Alternatives

- **A Git tag per module per release**, as Go and Dagger document for a
  repository of modules. Its best case is that Go and Dagger resolve a version
  with nothing added. It adds a few hundred tags a month, and the release tags
  are lost among them.
- **An OCI artifact per module that names the commit**, tagged with the version
  and signed. Its best case is a version for each module that a registry lists,
  with no tag in Git. It says nothing that the release's tag doesn't, since
  every module of a release has the same version and commit. It makes a public
  package for each of over a hundred modules, whose name follows the module's
  directory and is hard to change later. An update tool gets the artifact's
  digest from it, not the commit.
- **The version as a Dagger consumer's pin**, `<repo>/<dir>@v<semver>`. Its best
  case is a pin a reader understands. Dagger writes the tag's commit to
  `dagger.lock` and loads that one, and says nothing when the tag names another
  by then. Without the lock, the pin is whatever the tag names that day.
- **A floating reference**, such as a branch. Its best case is no upgrade step.
  The same reference names different code from one day to the next, and nothing
  records which code a run used.
- **A submodule or vendored copy.** Its best case is a consumer that builds with
  no network. Neither is a pin, so no transformer moves it and nothing checks
  that it matches a release.

## Costs

- **A pin is a commit, not a version.** A reader who sees one looks up its
  version among the release tags, or in the comment an update tool keeps beside
  it.
- **A Go consumer names libraries it doesn't import.** The `replace` directives
  that join this repository's libraries hold only inside it, so a consumer
  requires each one that a library it uses needs, all at one commit.
- **A module that moves breaks its pin.** A pin holds the module's directory, so
  a consumer changes it by hand, from what the release notes say.

## Evidence

- [Mapping versions to commits](https://go.dev/ref/mod#vcs-version): a module in
  a subdirectory is versioned by tags prefixed with that subdirectory.
- [Pseudo-versions](https://go.dev/ref/mod#pseudo-versions): a commit with no
  tag resolves to `v0.0.0-<time>-<commit>`.
- [`replace` directives](https://go.dev/ref/mod#go-mod-file-replace) apply only
  in the main module's `go.mod`.
- [dagger/dagger#11072](https://github.com/dagger/dagger/issues/11072): loading
  a module from an artifact.

## Revisit when

- Dagger loads modules from images.
- Go versions a nested module by something other than a VCS tag.
