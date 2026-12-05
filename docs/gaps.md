# Gaps

What the [principles](../README.md#principles) do not yet hold, and what no
check covers, each with the reason and what stands in for it.

- Dagger signs neither its engine image nor its CLI, stable or pre-release, and
  publishes no attestation or SBOM for either. CI and the dev container name the
  engine by digest and check the CLI archive against its SHA-256, both derived
  from `targetVersion` in `dagger.toml` by `dagger-generate/engine`, so they are
  immutable, but nothing verifies who built them. A rule in `policy.yaml` skips
  the engine's signature and says why.
- ShellCheck signs no release, and Wolfi packages neither it nor a Haskell
  compiler to build it with, so it is installed from its release by digest
  alone, with a rule in `policy.yaml` that skips its signature and says why. See
  [`koalaman/shellcheck`](../toolchains/koalaman/shellcheck).
- A tool with no Wolfi package at its newest release, and no binary its CI signs
  keyless, is built here from source, verified only by its pinned commit and
  `go.sum`: its module's description, in its project's README, says "built from
  source".

  | Tool          | Why it is built from source                                                                        |
  | :------------ | :------------------------------------------------------------------------------------------------- |
  | buf           | it signs with minisign                                                                             |
  | betterleaks   | it signs only a checksums file for its archives                                                    |
  | cbomkit-theia | it publishes no binaries                                                                           |
  | zot           | it publishes no signed binary or image                                                             |
  | talemu        | it has no release: it is built from the head of its main branch, as `transform/pins` last moved it |

- A function's binary records its own module, and the workspace modules it
  builds with, as `(devel)`: Go reads a main module's version from version
  control, and the function is built from the workspace, which holds no `.git`.
  Stamping the commit into the build would make the checkout, not only its
  files, an input that `kustomize-validate/reproducible` compares. The SBOM and
  CBOM that `publish.yaml` attests name those modules at the commit's
  pseudo-version instead, given as `--version`; without it, syft writes
  `UNKNOWN` and the CBOM `(devel)`.
- The SBOM names no supplier for any package, as syft reads none from a Go
  binary, so it does not meet the NTIA minimum elements. A
  `kustomize-validate/sbom` check of those elements would fail on this; it waits
  on a supplier read from a source rather than guessed from a module path.
- One test is a function that `dagger check` does not run:
  `talos-validate boot`, which boots every cluster and takes minutes. CI runs it
  when a change reaches what it reads, and nightly, but it gates no merge
  ([decision 8](../docs/decisions/0008-boot-the-cluster-inside-dagger.md)).
- Five checks read data no pin fixes, so a commit that passed can fail later:
  `grype-validate/images` and the two `vuln-validate` checks read vulnerability
  databases, which is their purpose, `cosign-validate/signatures` reads each
  pin's signatures from its registry, and the stale check of
  `dagger-generate/engine` resolves the engine image's digest from Dagger's.
- CI keeps no cache between runs, so every job is cold: it builds what its
  module needs from pinned inputs, one module's checks to a job. The checks that
  run a step in every Go module are the slowest, and a job's time is bounded
  only by its timeout
  ([decision 3](../docs/decisions/0003-concurrency-is-bounded-once-at-the-engine.md)).
