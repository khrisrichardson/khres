<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 12. Releases are cut weekly, from the commits

## Context

Each push to main published its images, signed and attested, tagged with the
commit they were built from. Nothing marked a version or said what changed
between two of them, though the pin transformers' images are published for
others to run under their own kustomize. A user of them had no version to name,
no notes to read before moving to the next, and no signal of which commits fixed
something, and the registry gathered an image for nearly every merge. OpenSSF's
Best Practices badge asks for release notes of each release a project's users
reuse, and Scorecard's Signed-Releases check for provenance on its releases.

Every commit on main is already a Conventional Commit:
`commitlint-validate/commits` fails on any other, and a pull request holds one
commit, which a squash merge lands with its own message.

## Decision

`release.yaml` runs each Wednesday, after Monday's upgrade has had time to
merge, and on demand. It releases main's newest commit, once its check run has
passed, and `release plan` reads the commits since the newest `v<semver>` tag:

- **Whether.** A release is due when one of them is a feature, a fix, a
  performance change or a breaking change, as its header says. Documentation,
  tests, refactors and chores alone are not released.
- **Its scan.** Before anything is published, `validate release-adds` scans the
  images the commit builds. A release stops when they reach a vulnerability that
  a tagged release fixes and the release before doesn't reach. One that both
  reach stops nothing, since its users have it already.
- **Its version.** Semantic versioning from `v0.1.0`: a breaking change moves
  the major version, or the minor while the major is 0; a feature the minor; a
  fix or a performance change the patch.
- **Its notes.** A line of counts, then a section for each kind of change, laid
  out as Talos's release notes are. Breaking changes are listed whole, each with
  the first paragraph of its body, the commit's own summary, and the text of its
  `BREAKING CHANGE:` footers, which says what a user changes to upgrade, under
  its scope. The other sections group their commits by the Conventional Commits
  scope of their headers, the scope the commit check already holds to lower
  case, the larger groups first. Every group is collapsed under its scope and
  count, so the notes open as an outline of what the release changed, and each
  entry gives the commit's description and hash, which GitHub links; the commits
  with no scope follow the groups, listed open. The contributors close the
  notes, authors and co-authors by name, and a mention in a commit's prose is
  put in a code span, so the notes credit and notify nobody they do not mean to.
- **Its source.** An archive of the commit's files, whose SLSA provenance
  `release.yaml` signs with no key to keep. The provenance names the commit, the
  workflow and the archive, and the archive's name holds the version. So what
  vouches for a tag is signed, and needs no image, nor GitHub's API to read it.
- **Its images.** Only a release publishes: `publish.yaml` builds the commit's
  images, signs and attests them, and tags each with the version. A push to main
  checks, and publishes nothing. A release with no image to publish is made all
  the same.
- **Its assets.** The archive and its signed provenance, and each image's SLSA
  provenance, as `publish.yaml` signed it; the notes name each image by digest.
  The release is a draft until it holds them all and the archive verifies from
  it, so a run that breaks publishes none.
- **Its tags are written once.** The release is immutable, as the repository's
  setting makes every release, so its Git tag and assets cannot change, and a
  ruleset forbids moving or deleting any `v*` tag. The registry has no such
  setting, so `Publish` reads which image a release tag already names before it
  pushes: the image this build gives, as on a rerun, is not pushed again, and
  any other fails rather than move the tag.

Weekly is the cadence of the published version, for those who take releases. A
repository built on this one does not wait for it: it pins a commit, as the
decision
[repositories couple only through pins](0015-repositories-couple-only-through-pins.md)
has it, and moves when it chooses. A break is found by the compatibility check
of
[an incompatible change is a breaking release](0014-an-incompatible-change-is-a-breaking-release.md),
which requires the breaking mark on the commit that makes it, so the version a
release takes rests on the check, not on the mark alone.

The weekly upgrade's commit is a `fix(deps)`, since what it moves is what the
images are built from, so a week whose only change is the upgrade is released.
One that moves only the day the advisories were asked for is a `chore(deps)`:
nothing that is published differs.

## Alternatives

- **A release per merge.** Its best case is a version for every image main
  publishes. Nearly every pull request would be a release, each with notes one
  commit long, which say no more than the commit does.
- **Publishing each push to main, and releasing weekly.** Its best case is a fix
  in the images the moment it merges. Most of those images no release ever
  names, so a user picks among commits with no notes, and each is signed and
  stored all the same.
- **Releases only when asked.** Its best case is the fewest releases, each
  chosen. A fix can then sit unreleased until someone remembers, which a user
  waiting on it cannot see.
- **One flat list per section.** Its best case is notes that need no rule to
  read. Most releases hold dozens of changes across several dozen tool modules,
  and a flat list gives a reader no way to skip to the part they use.
- **The archives GitHub makes of a tag.** Their best case is nothing to attach.
  GitHub does not promise that their bytes stay the same, so a signature of one
  can stop matching.
- **A signed tag.** Its best case is that `git` itself checks it. It takes a key
  to keep, or a tool each reader must install, and says who tagged, not what
  built the release.
- **Notes written by hand.** Their best case is prose shaped for the release.
  Each pull request's summary is already prose, and written when the change was
  understood best; a second account of it costs time each week and can drift
  from the first.

## Costs

- **A fix waits up to a week** for an image, since only a release publishes one.
  A release cut by hand closes the gap when it matters.
- **A commit's images are first built for publishing when it is released.** The
  checks have built them from that commit, and the build is reproducible, so the
  digests match what was checked; a failure in publishing itself, such as a
  registry outage, shows only then, and delays the release.
- **A release can wait for a fix.** One that clears a vulnerability but adds
  another stops until `main` has the fix to the second.
- **The notes are as good as the commit headers.** A header that says little
  gives an entry that says little; the commit check does not judge prose.
- **A commit is listed under the one scope its header names,** however many
  projects it changes, and a commit with no scope under none: the notes group
  only as well as the headers name their scopes.
- **Every upgrade is released,** even a week that moved only a tool's patch
  version, since the commit cannot tell a fix that matters from one that does
  not.

## Evidence

- `release plan` over the commits `v0.2.0` released gives 14 breaking changes,
  41 features, 26 fixes and 7 performance changes across 26 scopes, in 31
  collapsed groups, the largest 10 `dagger` features; 5 of the commits name no
  scope. It leaves out the documentation and chores.
- `gh attestation download` reads the provenance of each of the six images
  main's `e6e5878` published, by the name and digest `publish.yaml` returns.

## Revisit when

- A user needs an older release fixed, which would ask for release branches and
  backports.
- The images move to 1.0.0, from which a breaking change moves the major
  version.
