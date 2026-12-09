# 14. Releases are cut weekly, from the commits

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
`conform-validate/commits` fails on any other, and squash merges make one commit
of each pull request, its body the pull request's prose.

## Decision

`release.yaml` runs each Wednesday, after Monday's upgrade has had time to
merge, and on demand. It releases main's newest commit, once its check run has
passed, and `release plan` reads the commits since the newest `v<semver>` tag:

- **Whether.** A release is due when one of them is a feature, a fix, a
  performance change or a breaking change, as its header says. Documentation,
  tests, refactors and chores alone are not released.
- **Its version.** Semantic versioning from `v0.1.0`: a breaking change moves
  the major version, or the minor while the major is 0; a feature the minor; a
  fix or a performance change the patch.
- **Its notes.** A section for each kind of change, each entry a commit's scope
  and description, then the first paragraph of its body: the pull request's own
  summary, not a log.
- **Its images.** Only a release publishes: `publish.yaml` builds the commit's
  images, signs and attests them, and tags each with the version. A push to main
  checks, and publishes nothing.
- **Its assets.** Each image's SLSA provenance, as `publish.yaml` signed it, and
  the notes name each image by digest.

The weekly upgrade's commit is a `fix(deps)`, since what it moves is what the
images are built from, so a week whose only change is the upgrade is released.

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
- **The notes are as good as the commit bodies.** A pull request whose first
  paragraph says little gives an entry that says little; the commit check does
  not judge prose.
- **Every upgrade is released,** even a week that moved only a tool's patch
  version, since the commit cannot tell a fix that matters from one that does
  not.

## Evidence

- `release plan` over main's 109 commits up to `eb70dbb` gives `v0.1.0`, with 96
  entries under Features and Fixes, and leaves out the documentation and chores.
- `gh attestation download` reads the provenance of each of the six images
  main's `e6e5878` published, by the name and digest `publish.yaml` returns.

## Revisit when

- A user needs an older release fixed, which would ask for release branches and
  backports.
- The images move to 1.0.0, from which a breaking change moves the major
  version.
