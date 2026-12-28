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
- **A pointer per module names that commit.** Each release pushes, for every
  Dagger module and Go library module, a layerless OCI artifact tagged with the
  release version, such as `.../modules/<name>:v0.2.0`. Its
  `org.opencontainers.image.revision` and `org.opencontainers.image.source`
  annotations name the commit and the directory. It is signed and attested like
  the release's images, and its tag is never moved.
- **The pointer is resolved like any pin.** A consumer's setter names the
  pointer, and the image transformer's annotation form writes the commit it
  names, so a weekly upgrade moves a module's pin the way it moves any other.
- **The release notes name each pin.** For each module: its pointer by version
  and digest, and the commit it resolves to (#235).
- **Only through pins.** A submodule, a subtree merge or a Git LFS pointer
  couples repositories outside the pins, and a check refuses each one (#266).
- **One direction.** Pins between two repositories point one way, and a check
  refuses a cycle. An upgrade moves only the modules whose content changed, not
  every module pinned to the same commit.

The pointers are a bridge. When Dagger loads modules from images, module images
take over the same names, and the pointers and the annotation form are deleted.

## Alternatives

- **A Git tag per module per release**, as Go and Dagger document for a
  repository of modules. Its best case is that Go and Dagger resolve a version
  with nothing added. It adds a few hundred tags a month, and the release tags
  are lost among them.
- **Loading a module from the pointer image.** Its best case is a module that
  needs no Git checkout. A consumer's bindings are generated from a dependency
  declared as a Git or local reference, so this means vendoring images into
  local paths before every run, or a reference form Dagger doesn't know, which
  every consumer would migrate off again.
- **A floating reference**, such as a branch. Its best case is no upgrade step.
  The same reference names different code from one day to the next, and nothing
  records which code a run used.
- **A submodule or vendored copy.** Its best case is a consumer that builds with
  no network. Neither is a pin, so no transformer moves it and nothing checks
  that it matches a release.

## Costs

- **A pin is a commit, not a version.** A reader who sees a pin looks up its
  version in the release notes or the pointer's tag.
- **One pointer per module per release** in the registry. A registry keeps tags
  per repository, so they bury no other tags.
- **The annotation form is code to delete.** It exists only until Dagger loads
  modules from images.

## Evidence

- [Mapping versions to commits](https://go.dev/ref/mod#vcs-version): a module in
  a subdirectory is versioned by tags prefixed with that subdirectory.
- [Pseudo-versions](https://go.dev/ref/mod#pseudo-versions): a commit with no
  tag resolves to `v0.0.0-<time>-<commit>`.
- [OCI image annotations](https://github.com/opencontainers/image-spec/blob/main/annotations.md):
  `org.opencontainers.image.revision` and `org.opencontainers.image.source`.
- [dagger/dagger#11072](https://github.com/dagger/dagger/issues/11072): loading
  a module from an artifact.

## Revisit when

- Dagger loads modules from images.
- Go versions a nested module by something other than a VCS tag.
