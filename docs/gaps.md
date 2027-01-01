<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Gaps

What the [principles](../README.md#principles) do not yet hold, and what no
check covers, each with the reason and what stands in for it. What a decision
asks for and nothing holds yet is in its [record](decisions/README.md), marked
"not yet" with the issue that tracks it.

- Dagger signs neither its engine image nor its CLI, stable or pre-release, and
  publishes no attestation or SBOM for either. CI and the dev container name the
  engine by digest and check the CLI archive against its SHA-256, both derived
  from `targetVersion` in `dagger.toml` by `generate/engine`, so they are
  immutable, but nothing verifies who built them. A rule in `policy.yaml` skips
  the engine's signature and says why.
- ShellCheck signs no release, and Wolfi packages neither it nor a Haskell
  compiler to build it with, so it is installed from its release by digest
  alone, with a rule in `policy.yaml` that skips its signature and says why. See
  [`koalaman/shellcheck`](../modules/koalaman/shellcheck).
- CodeQL, which `codeql-action-validate` runs, is not open source: its terms
  allow it on open-source code, which this is, so a fork that is not open source
  cannot run those analyses. It is installed from `codeql-action`'s bundle
  releases by digest alone, since GitHub's attestation of an asset says only
  that it belongs to an immutable release, with a rule in `policy.yaml` that
  skips its signature and says why, and for `linux/amd64` alone. See
  [`github/codeql-action`](../modules/github/codeql-action).
- The CodeRabbit CLI, which `coderabbit`'s `review` runs, is not open source,
  and a review runs on CodeRabbit's service, under its terms, with an API key.
  It is installed from CodeRabbit's release directory by digest alone, since
  CodeRabbit signs its checksums with keys only its install script publishes,
  with a rule in `policy.yaml` that skips its signature and says why. No check
  or CI job runs it. See
  [`coderabbitai/coderabbit`](../modules/coderabbitai/coderabbit).
- A tool with no Wolfi package at its newest release, and no binary its CI signs
  keyless, is built here from source, verified only by its pinned commit and
  `go.sum`: its module's description, in its project's README, says "built from
  source", and the comment above its pin in `pinned.go` says why. The table
  below is generated from those comments.

<!-- BEGIN sources -->

| Tool                                                                   | Why it is built from source                                                                                              |
| :--------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------- |
| [`apidiff`](../modules/golang/exp/cmd/apidiff)                         | x/exp publishes no binaries, and has no tag, so its pin follows the head of master                                       |
| [`betterleaks`](../modules/betterleaks/betterleaks/cmd/betterleaks)    | it signs only a checksums file for its archives                                                                          |
| [`cbomkit-theia`](../modules/cbomkit/cbomkit-theia/cmd/cbomkit-theia)  | it publishes no binaries                                                                                                 |
| [`deadcode`](../modules/golang/tools/cmd/deadcode)                     | x/tools publishes no binaries, and Wolfi packages only goimports and gonew from it                                       |
| [`golangci-lint`](../modules/golangci/golangci-lint/cmd/golangci-lint) | it is rebuilt with this repository's own linters, which no published binary holds                                        |
| [`importvet`](../modules/siderolabs/importvet/cmd/importvet)           | it has tags but no releases                                                                                              |
| [`omnictl`](../modules/siderolabs/omni/cmd/omnictl)                    | Omni's release binaries carry checksum files alone, unsigned                                                             |
| [`protolint`](../modules/yoheimuta/protolint/cmd/protolint)            | its releases carry a checksums file alone, unsigned                                                                      |
| [`validate`](../modules/siderolabs/talos/cmd/validate)                 | it is the next release's talosctl, which no pin holds as a binary, and only the clusters' and fleets' next checks run it |
| [`zot`](../modules/project-zot/zot/cmd/zot)                            | it publishes no signed binary or image                                                                                   |

<!-- END sources -->

- No check scans the `talosctl` that `talos-validate/clusters/next` and
  `talos-validate/fleets/next` build at the next Talos release for
  vulnerabilities: `validate/source-builds` finds a build by its module's
  `tool.yaml`, and this one has none. Only those checks run it, on the
  workspace's own machine configs, and it is never installed or published. This
  workspace has no cluster, so it skips the checks.
- No check scans golangci-lint for vulnerabilities, for the same reason: its
  module has no `tool.yaml`, and `vuln-validate/binaries` reads prebuilt
  binaries alone. It runs only in a container, on the code being linted, and is
  never installed or published.
- A function's binary records its own module, and the repository's modules it
  builds with, as `(devel)`: Go reads a main module's version from version
  control, and the function is built from the workspace, which holds no `.git`.
  Stamping the commit into the build would make the checkout, not only its
  files, an input that `kustomize-validate/functions/reproducible` compares. The
  SBOM and CBOM that `publish.yaml` attests name those modules at the commit's
  pseudo-version instead, given as `--version`; without it, syft writes
  `UNKNOWN` and the CBOM `(devel)`.
- The SBOM names no supplier for any package, as syft reads none from a Go
  binary, so it does not meet the NTIA minimum elements. A
  `kustomize-validate/sbom` check of those elements would fail on this; it waits
  on a supplier read from a source rather than guessed from a module path.
- Four tools built from their source report no version of their own: betterleaks
  says `dev`, protolint `master(latest)`, and deadcode and cbomkit-theia have no
  version command, since a build from a checkout stamps none. What runs is still
  the pinned commit, which the build checks out.
- Four checks, and four generators, read data no pin fixes, so a commit that
  passed can fail later: `grype-validate/images/vulnerabilities` and the
  `vuln-validate` checks of Go modules and of prebuilt binaries read
  vulnerability databases, which is their purpose, `cosign-validate/signatures`
  reads each pin's signatures from its registry, `generate/engine`, which every
  reconcile runs, resolves the engine image's digest from Dagger's,
  `talos-transform/schematic` reads the digest Image Factory serves for each
  pinned installer, `vuln-transform/accepted` reads the vulnerability databases,
  and `generate/installs` reads Wolfi, GitHub's releases and the vulnerability
  database to choose each tool module's install form.
- CI keeps only an engine's cache volumes between runs: Go's build caches, the
  modules Go downloaded, and the other volumes a module mounts, as main's
  reconcile last left them, a cache for each module that mounts them and for
  each of the SDK's own. A check job restores the SDK's and those of the modules
  its module reaches through its clients, so one that never builds Go skips
  Go's, three quarters of the whole; the plan restores none, since its build
  took less than restoring them. A Go build cache is a cache of its own, and a
  check job on main keeps of each its working set, the entries its builds read
  or wrote, race builds among them, which no reconcile builds: its later runs
  restore that in place of the reconcile's whole Go build cache, of which the
  longest jobs read a fifth or less. It saves the builds alone, since each check
  runs its tests again: the short tests of
  `modules/khrisrichardson/khres/engine` took 66s with an empty cache and 44s
  with a full one, on a 24-core machine. A job marks every entry it restores
  from the reconcile unused, so it keeps only the ones Go marks used; a run that
  builds only what a change affects also keeps its whole set, so a narrower run
  never shrinks it, and the nightly run, which builds all of main, marks its set
  unused too, so each set is exactly what main needs again. An entry a set lacks
  is built again. The nightly run also keeps of each Go module cache only the
  modules its builds used, which are those Go extracted, since a job restores
  none extracted; a module a cache lacks is downloaded again. Of its other
  namespaces, a job keeps those of its own module and its clients that its
  checks grew by 256 MB or more, such as golangci-lint's analysis, and restores
  those over the reconcile's. The reconcile restores and saves every namespace,
  so the volumes of a module that is gone stay until they are deleted by hand,
  as does a job's own cache once its module is gone; the save step's table lists
  each. The caches are images of one ghcr.io package, one tag for each namespace
  and job, which a job on main that builds nothing pushes, each in place of the
  one before it, since what this repository keeps is close to the 10 GB beyond
  which GitHub's own cache evicts. The nightly run deletes the replaced ones a
  day after their push. A job saves no cache a tenth or less of which changed
  since its last one, and builds the rest again: most change by a few percent
  from run to run, too little to compress and push a new copy for. A cache that
  cannot be downloaded starts that namespace cold. The engine's own cache starts
  empty, so a job still builds each tool and image from pinned inputs, one
  module's checks to a job. The lint, the tests and the vulnerability scan of
  every Go module, when a change affects more of them than one shard holds, run
  in a job for each shard of the modules, ranges of their sorted directories,
  each shard with cache volumes of its own: one runner did not lint 110 of them
  in its 30 minutes. The checks that read the Git history, which every change
  affects, run together in one job. A pull request runs only the checks its
  change affects, a push to main those its change since main last passed
  affects, or none when its pull request's run already checked the same tree,
  and the nightly run every one. A job's time is bounded only by its timeout
  ([concurrency is bounded once, at the engine](../docs/decisions/0003-concurrency-is-bounded-once-at-the-engine.md)).
  A pull request saves no cache, and one from a fork gets a token that cannot
  push one, even with its workflow edited. What can write main's cache is code
  run by a job on main: reviewed code and the tools it pins, since that job
  hands over the volumes the publish job pushes, which nothing signs. Such a
  cache could change what a check compiles, so that a check passes that should
  fail, but not what is shipped: a publish shares no cache
  ([reproducible builds, attested by a workflow that runs none of them](../docs/decisions/0008-reproducible-and-attested-by-an-isolated-workflow.md)),
  and Go checks each module it extracts against `go.sum`.
