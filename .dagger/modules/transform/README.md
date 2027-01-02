<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# transform

One of the workspace's own modules: the generators that span every project, each
returning one diff over the whole Dagger workspace. Every other module lives
under the project it wraps, in [`modules`](../../../modules).

<!-- BEGIN generators -->

<details><summary>4 generators</summary>

| Generator                                         | What it does                                                                  |
| :------------------------------------------------ | :---------------------------------------------------------------------------- |
| [`transform/attributes`](attributes.go#L44)       | Attributes marks in .gitattributes each file a generator writes whole         |
| [`transform/docs`](docs.go#L76)                   | Docs writes the READMEs' reference tables from the code and the accepted list |
| [`transform/pins`](main.go#L127)                  | Pins brings every pinned version in the workspace up to date                  |
| [`transform/registrations`](registrations.go#L60) | Registrations writes the one list of packages that register with the engine   |

</details>

<!-- END generators -->

`transform/pins` moves the pins in two steps: `lookup`, and then `apply` of the
[`pins`](../../../modules/khrisrichardson/khres/cmd/pins) module. The lookup
finds the version of each pin and writes a report. `apply` confirms each version
in the report at its source, and writes it. That module's
[README](../../../modules/khrisrichardson/khres/cmd/pins/README.md) says what
`update-policy.yaml`, at the workspace's root, lets each pin move to, and has a
lookup of its own, with Renovate.

The lookup runs every pin transformer the
[kustomize module](../../../modules/kubernetes-sigs/kustomize) finds, each on
the previous one's output, after those its module depends on, over a copy of the
workspace. What they write there is only read, so one report covers every pin.

`transform/pins` moves every pin that has a new version or none at all. When a
pin could not be looked up, when `apply` could not confirm one, or when a source
does not have what the report says, it fails, and its error names each. A pin
that is held is no failure, and the others still move.

A pin whose new image or GitHub release asset its signature rule rejects, such
as a release published unsigned, is held. The lookup asks
[`cosign-validate`](../../../modules/sigstore/cosign)'s `unverified`, the
signature check's own verification, about each pin that would move. A pin whose
new version its publisher withdrew, as npm deprecates and crates.io yanks, is
held too, and so is one whose publisher withdrew every version. The next run
asks again, so the pin moves once its release passes.

A pin moves only to a release that was published long enough before the day
`transform/pins` runs, 3 days unless `minimumReleaseAge` in `update-policy.yaml`
says otherwise: a compromised release is usually found and pulled within days,
so the floor keeps one out of the weekly upgrade. A release with no known date
waits too. Each pin transformer gets the cutoff and moves its pin to the newest
release published by then, as the
[kustomize module](../../../modules/kubernetes-sigs/kustomize) describes.

`transform` passes its settings on to `pins`. `transform/pins` fails on a rule
of the policy, or a name in one, that no pin matches, and on two rules that tell
apart pins of one source, since it looks a source up once. It takes none of the
moves when `apply` could not judge every pin.

`transform/pins` and `pins/advisories` read the network, as
[`go-generate/update`](../../../modules/golang/go) and
[`dagger-generate/lock`](../../../modules/dagger/dagger) do, so their output
changes over time without any change to the repository. Their stale checks are
off, and a reconcile runs them only with `--network`, as
[`upgrade.yaml`](../../../.github/workflows/upgrade.yaml) does each week,
keeping one pull request of what moved.

`transform/pins` prints a `pin` record in JSON for each pin it moves or holds:
its source, the release it was at and the one it moved to, and why. The reason
is the one its transformer reports: the newest release, the newest past the
floor, a release that fixes a known vulnerability, or a release another pin
names. A pin that stays is held: by its signature rule, by its publisher, who
withdrew the new version or every version, or by the floor, when the only newer
releases are too new or have no known date. `transform/upgrade-notes` reads the
records from a reconcile's log and writes a Markdown table for each reason,
which `upgrade.yaml` puts in its pull request.

`transform`'s `lookup` says of every marked pin whether it is current, and
changes nothing. It is the first step of `transform/pins`, so it says what that
would do: `dagger call transform lookup report export --path report.json`. The
report is Renovate's `report.json`, the form that `pins`'s `apply` reads. A pin
held for its release's age or by its signature rule has the version held back,
with `pendingChecks` set and the reason in `prBodyNotes`. One whose publisher
withdrew every version has that in `deprecationMessage`. One whose source could
not be read has a warning that says why, and never reads as current: the others
are reported, and the outcome is could not run.

`transform`'s `compare-lookups` has the `pins` module compare what this lookup
finds with what its own does. `upgrade.yaml` puts the table in its run's summary
before it moves anything.

`transform/pins` reads `GITHUB_TOKEN` from the environment, as the module's
settings in [`dagger.toml`](../../../dagger.toml) name it, for the transformers
that call GitHub: `cli/cli` for its releases, and `git/git` to authenticate to
github.com remotes.

No generator here formats files. Each formatter has a module of its own:
[`gofumpt-transform`](../../../modules/mvdan/gofumpt) and
[`golangci-lint-transform`](../../../modules/golangci/golangci-lint) for Go,
[`shfmt-transform`](../../../modules/mvdan/sh) for shell,
[`dprint-transform`](../../../modules/dprint/dprint) for TOML,
[`kustomize-transform`](../../../modules/kubernetes-sigs/kustomize) for YAML,
and [`prettier-transform`](../../../modules/prettier/prettier) for Markdown.

`transform/docs` writes each project README's tables of its modules, of the Go
packages of its `pkg` directory, and of the commands that run them, between
`BEGIN` and `END` markers, and draws the dependency graph of `modules/README.md`
from the clients `dagger.toml` records. It writes only between markers a README
holds, and adds none: `validate/layout` fails on a project without a README, or
whose README lacks a section the project can fill.

[`dagger-generate/docs`](../../../modules/dagger/dagger) writes a table of
checks or generators wherever a README marks a place for one.

[`reconcile`](../../../modules/khrisrichardson/khres/cmd/reconcile) runs these
generators, with every other module's, to a fixed point.
