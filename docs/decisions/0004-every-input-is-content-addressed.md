<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 4. Every input is content-addressed and committed

## Context

Dagger caches each step by the digest of its inputs, so whether a run redoes
work depends on whether its inputs are byte for byte what they were. That makes
two properties one. A build is reproducible when the same commit gives the same
inputs, and it is cheap when the same commit gives the same cache keys; both
fail together when an input is resolved at run time rather than read from the
commit. A mutable tag, a checksum fetched beside the file it checks, a list
whose order depends on a map, and a directory git cannot store are all such
inputs, and each looks harmless on its own.

## Decision

Every input a run uses is fixed by the commit, by content.

- **Images by digest.** An image is pinned by `tag@sha256:…`, and the digest is
  what is pulled. `wolfi-base` is published only as `latest`, so its pin is
  `latest@sha256:…`.
- **Packages by exact version.** A Wolfi package is pinned at its `version-rN`,
  so a rebuild of the package is a change in review.
- **Sources by commit.** A build from source pins its tag with the tag's commit,
  `v0.2.0@sha1:901eb12…`, as an image is pinned by `tag@sha256:…`, and checks
  out the commit, so a tag moved upstream changes the pin in review, not the
  build behind it.
- **A moved tag fails.** When a pinned tag names another digest or commit than
  the one pinned, resolving it fails the run and names both, unless the pin is
  declared mutable, as `wolfi-base`'s `latest` must be. A GitHub Action is
  pinned by its commit alone, so before moving it the run checks that a tag
  naming a full version, such as `v4.2.2`, still names the pinned commit: a
  release leaves it tagged, and a tag moved off it leaves it untagged, whatever
  floating tag such as `v4` stays behind.
- **Checksums committed, not fetched.** A downloaded archive is verified against
  a SHA-256 committed here, not against a checksum downloaded beside it, which
  whoever can replace the archive can replace too.
- **Dagger's own resolutions in `dagger.lock`.** Dagger records what it resolves
  for itself, such as its SDK helpers' version and the commit of each tag a
  module builds from, in `dagger.lock`, which is committed. A command that
  resolves something new adds it; only a deliberate upgrade moves what is there.
  The Go SDK, from a fork, is pinned by commit in `dagger.toml` itself
  ([the Go SDK comes from a fork that mounts Go caches](0010-the-go-sdk-from-a-fork-with-go-caches.md)).
- **Inputs in a stable order.** Wolfi packages are installed sorted by name, so
  `apk add`, and the cache key Dagger derives from it, is the same however a
  file orders them.
- **No empty directories.** A checkout holds none.
- **Generated inputs only from their generator.** `.gitattributes` marks every
  generated file, and the formatters and linters read the workspace without
  them, through `git/attributes`, so a generated file differs only when its
  generator's output does.

## Alternatives

- **Tags, resolved at run time.** Their best case is freshness with no pin
  maintenance. Every run on a moved tag is a different build, with a different
  cache key, and nothing records which one ran.
- **Checksums from the release**, downloaded beside the artifact. Their best
  case is no file to keep. They detect corruption, not substitution.
- **An uncommitted lock**, as a local cache. Its best case is a quieter diff.
  Each clone then resolves the SDK on its own, and two clones of one commit can
  run two builds.
- **The commit in `dagger.lock` alone**, with the tag in the pin. Its best case
  is a pin a reader recognises as a version. Dagger writes the lock for its own
  lookups, so a moved tag shows as a lock refresh nobody reads as an upgrade,
  and a build reads two files to know what it checks out.

## Costs

- **Pins to keep current**, through their setters (the decision
  [pins are setters, bound by name](0002-pins-are-setters-bound-by-name.md)),
  and diffs that change a digest whenever a mutable tag moves.
- **Upgrades of `wolfi-base` are not versions.** Wolfi is rolling, so the pin
  follows the tag's digest, which names no release. The weekly upgrade's pull
  request lists the packages a moved digest moved, as `wolfi base-changes` reads
  them from each image's apk database, but no notes say why they moved.

## Evidence

- Dagger keys a directory by its whole tree, empty directories included, and git
  stores none, so a checkout holding an empty directory is a different input
  from every clone of the same commit: the empty directories an SDK code
  generator leaves behind cost a fresh clone of an unchanged commit the cache of
  nearly every check.

## Revisit when

- Dagger ignores empty directories in its cache keys, or git stores them; the
  check is then redundant.
- Wolfi publishes versioned `wolfi-base` tags; the pin should then follow a
  version, as every other image does.
