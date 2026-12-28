<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 2. Pins are setters, bound by name

## Context

Every version the workspace depends on has to be written down, kept current, and
moved only as far as someone chose. The values come in many shapes and live in
many files: a Talos release is a tag in a schematic, the tag inside an installer
image reference, `major.minor` in a documentation URL and a commit in a source
build; an image is `tag@digest`; a Wolfi package is an exact `version-rN`. Some
of the files are Kubernetes resources, most are not: `env.yaml` files, Talos
machine-config patches, GitHub workflows.

Three forces are in tension. The rule that moves a value should sit where a
reader sees the value, not in a central file. One resolution should feed every
shape of the same version, or the shapes drift apart. And a policy, such as
"allow betas", must move only the values that asked for it.

## Decision

Every pinned value carries a `# kpt-set` comment whose setter names where it
comes from, `${https://github.com/siderolabs/talos.git}` or
`${cgr.dev/chainguard/wolfi-base}`, and the comment's ending chooses the shape
the value takes. KRM functions, one per kind of source, resolve each setter once
and write every value that names it, so one setter cannot write two values.

A setter **binds by name**. One that names a source gets that source's defaults.
A `Transformer` resource is named by the source it reads, so a setter that names
it, such as `${https://github.com/kubernetes/kubernetes.git}`, gets its policy,
in any file. A second policy for one source adds a qualifier to the name, as
`${https://github.com/siderolabs/talos.git?next}` does, and a setter binds to
the longest name it starts with. A setter names either a source or a file, so no
bare word can be read as either. A source is not joined to a Transformer by what
it points at. Sources can be tied together: an image Transformer with `gitRef`
caps the image's tags at that Git Transformer's version, so an image is not
ahead of the source it is built from. A value can join a setter with its own
extensions: a source build's tag and commit, `${S}@sha1:${S?ref/hash/string}`,
are one value of `S`. A pin's key is the upper-cased setter, so the key also
says where the value comes from.

In the weekly update the functions only find versions. What they find of every
pin is one report, in the form of Renovate's `report.json`, and one writer moves
the pins from it, each found by the `# pin:` marker beside its setter, which
names its package. The writer trusts no version it is given: it asks the pin's
source again, and refuses one that does not exist, is not newer, or has other
content than the report says. All the pins move or none does, so an update never
leaves a pin behind unseen. A version held for its age, its signature or its
policy, or because its publisher withdrew it, is no failure: the pin stays, and
the pull request says why. Anything that writes such a report can take the
functions' place, and the writer and its checks stay.

A setter that no function can read fails the run. Writing changes only the
scalar that moved, in the file's own text, so comments, layout and quoting stay
as written.

## Alternatives

- **Renovate or Dependabot.** Their best case is the dependencies of package
  managers and formats they know, as pull requests, with a large ecosystem
  behind them; Renovate reaches further with regex managers. They resolve per
  file pattern, configured centrally, so one version in four shapes is four
  rules that can resolve differently, and a value whose rule lives elsewhere is
  one a reader cannot see.
- **A workspace-wide join of setters to Transformers.** Its best case is
  brevity: a pin names only its source, and whatever Transformer governs that
  source applies. It lets one Transformer's policy move pins that did not ask
  for it: a Transformer that admits Talos betas would move every Talos pin to a
  beta.
- **The functions write the pins themselves in the update**, as they do under
  kustomize. Its best case is one step, and less time. A wrong answer is then
  written as it came, and a function that finds a version can't be replaced
  without replacing what writes it.
- **Skipping an unreadable setter**, as a tolerant tool would. Its best case is
  a run that finishes. The pin it skips looks current while it goes stale, and
  nothing says so.

## Costs

- **Setters are this workspace's convention**, and a contributor must learn
  their grammar. Each transformer's README lists its forms, and an unreadable
  setter fails with the forms it expected.
- **Updates come weekly, in one pull request.** Resolving a setter reads the
  network, so no stale check moves a pin; `upgrade.yaml` runs the transformers
  each week and keeps one pull request of everything that moved. A release
  between runs waits for the next, and a move that fails a check holds back the
  others in the same pull request until it is fixed or held, as a pull request
  per dependency would not.
- **Each move is looked up twice**, to find it and to confirm it, so an update
  takes longer, and a source that changes in between fails the run, which then
  has to be run again.
- **A value derived from a file of the workspace** is written by the generator
  that derives it, not by the pin transformers, so two kinds of writer set pins.
  Each declares the setters it owns, and `reconcile/conflicts` fails when two
  own one
  ([a change runs what it affects](0009-a-change-runs-what-it-affects.md)).

## Evidence

- The functions run under Dagger, under anyone's kustomize as exec or container
  functions, and with `kustomize fn run`: updating pins is a step of a manifest
  pipeline, not a service.

## Revisit when

- Renovate, or a successor, resolves one version once for every shape it takes
  and keeps its rule beside the value. The setters would then be a format for it
  to read, not a tool to keep.
- Pins concentrate in package manifests that Renovate already understands
  better, such as many `package.json` files.
