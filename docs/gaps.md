# Gaps

What the [principles](../README.md#principles) do not yet hold, and what no
check covers, each with the reason and what stands in for it.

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
  source", and the comment above its pin in `env.yaml` says why. The table below
  is generated from those comments.

<!-- BEGIN sources -->

| Tool                                                                  | Why it is built from source                                                                                                                                                                              |
| :-------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`betterleaks`](../modules/betterleaks/betterleaks/cmd/betterleaks)   | it signs only a checksums file for its archives                                                                                                                                                          |
| [`cbomkit-theia`](../modules/cbomkit/cbomkit-theia/cmd/cbomkit-theia) | it publishes no binaries                                                                                                                                                                                 |
| [`conform`](../modules/siderolabs/conform/cmd/conform)                | its releases carry checksum files alone, unsigned                                                                                                                                                        |
| [`deadcode`](../modules/golang/tools/cmd/deadcode)                    | x/tools publishes no binaries, and Wolfi packages only goimports and gonew from it                                                                                                                       |
| [`importvet`](../modules/siderolabs/importvet/cmd/importvet)          | it has tags but no releases                                                                                                                                                                              |
| [`omnictl`](../modules/siderolabs/omni/cmd/omnictl)                   | Omni's release binaries carry checksum files alone, unsigned                                                                                                                                             |
| [`protolint`](../modules/yoheimuta/protolint/cmd/protolint)           | its releases carry a checksums file alone, unsigned                                                                                                                                                      |
| [`talemu`](../modules/siderolabs/talemu/cmd/talemu)                   | its one release predates its emulation of recent Talos versions and KubeSpan. Omni's own integration tests run the head of its main branch, so it is built from there, as `transform/pins` last moved it |
| [`talosctl`](../modules/siderolabs/talos/cmd/talosctl)                | its v1.14.8 release reaches GO-2026-7051, which golang.org/x/net v0.64.0 fixes                                                                                                                           |
| [`zot`](../modules/project-zot/zot/cmd/zot)                           | it publishes no signed binary or image                                                                                                                                                                   |

<!-- END sources -->

- A function's binary records its own module, and the workspace modules it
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
  passed can fail later: `grype-validate/images/vulnerabilities` and the two
  `vuln-validate` checks read vulnerability databases, which is their purpose,
  `cosign-validate/signatures` reads each pin's signatures from its registry,
  `generate/engine`, which every reconcile runs, resolves the engine image's
  digest from Dagger's, `talos-transform/schematic` reads the digest Image
  Factory serves for each pinned installer, `vuln-transform/accepted` reads the
  vulnerability databases, and `generate/installs` reads Wolfi, GitHub's
  releases and the vulnerability database to choose each tool module's install
  form.
- CI keeps only an engine's cache volumes between runs: Go's build caches, the
  modules Go downloaded, and the other volumes a module mounts, as main's
  reconcile last left them, a cache for each module that mounts them and for
  each of the SDK's own. A check job restores the SDK's and those of the modules
  its module reaches through its clients, so one that never builds Go skips
  Go's, three quarters of the whole; the plan restores none, since its build
  took less than restoring them. A Go build cache is a cache of its own, and a
  check job on main keeps of each its working set, the entries its builds read
  or wrote, Go's test results and race builds among them, which no reconcile
  builds: its later runs restore that in place of the reconcile's whole Go build
  cache, of which the longest jobs read a fifth or less, and a cold `go test` of
  `modules/khrisrichardson/khres/engine` took 417s, and 5s with its results
  cached. A job marks every entry it restores from the reconcile unused, so it
  keeps only the ones Go marks used; a run that builds only what a change
  reaches also keeps its whole set, so a narrower run never shrinks it, and the
  nightly run, which builds all of main, marks its set unused too, so each set
  is exactly what main needs again. An entry a set lacks is built again. Of its
  other namespaces, a job keeps those of its own module and its clients that its
  checks grew by 256 MB or more, such as golangci-lint's analysis, and restores
  those over the reconcile's. The reconcile restores and saves every namespace,
  so the volumes of a module that is gone stay until they are deleted by hand,
  as does a job's own cache once its module is gone; the save step's table lists
  each. A job's own cache is a full copy of its namespace, so it counts in full
  against what GitHub keeps for a repository, which evicts the least recently
  used beyond it; after each run on main, a job that alone may delete caches
  deletes those a newer one of the same namespace and job supersedes, so what is
  kept is the newest of each, and a job that runs seldom keeps its own. A run
  that lists the caches while another prunes them may find one gone, and starts
  that namespace cold. The engine's own cache starts empty, so a job still
  builds each tool and image from pinned inputs, one module's checks to a job.
  The lint and the tests of every Go module, when a change reaches all of them,
  run in a job for each shard of the modules, ranges of their sorted
  directories, each shard with cache volumes of its own: one runner took 15 to
  20 minutes to lint all of them. The checks that read the Git history, which
  every change reaches, run together in one job. A pull request runs only the
  checks its change reaches, a push to main those its change since main last
  passed reaches, or none when its pull request's run already checked the same
  tree, and the nightly run every one. A job's time is bounded only by its
  timeout
  ([concurrency is bounded once, at the engine](../docs/decisions/0003-concurrency-is-bounded-once-at-the-engine.md)).
  GitHub scopes a cache to the branch that saved it, so a pull request saves
  only for its own later runs, even with its workflow edited, and at worst
  evicts main's, which leaves the next jobs cold. What can write main's cache is
  code run by a job on main: reviewed code, the tools it pins, and the weekly
  upgrade, since the token that saves a cache reaches every step of a job,
  whatever its permissions, and GitHub records no signer for a cache. Such an
  entry could change what a check compiles, so that a check passes that should
  fail, but not what is shipped: a publish shares no cache
  ([reproducible builds, attested by a workflow that runs none of them](../docs/decisions/0008-reproducible-and-attested-by-an-isolated-workflow.md)),
  and Go checks each module it extracts against `go.sum`.
