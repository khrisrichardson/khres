<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 8. Reproducible builds, attested by a workflow that runs none of them

## Context

This repository publishes container images, one per pin transformer, that other
people's kustomizations run. A consumer of such an image wants to know two
things: that it was built from this source, and by what. A signature answers
neither on its own. It proves who held the key, and a signing job that also runs
the build signs whatever the build produced, including anything a compromised
dependency or step put there. SLSA names the properties that close the gap: a
build platform the build cannot tamper with, and provenance the build does not
write. Reproducibility closes it from the other side: anyone with the source can
rebuild the image and compare.

## Decision

- **Reproducible, and checked.** `kustomize-validate/functions/reproducible`
  builds each function from scratch and fails unless the binary is byte for byte
  the one its ordinary build gives, and the two images, on the same runtime,
  have the same digest. "From scratch" is enforced, not hoped for: that build
  has a salt that gives it a cache key of its own, so Dagger cannot reuse
  another build's result, and compiles with `go build -a`, so Go's build cache
  cannot either. The ordinary build may come from either cache, built at another
  time and in another run, so a match also shows that the caches give what the
  source gives. File and image timestamps are fixed to a source date epoch.
- **Images in a canonical form.** An image is published as go-containerregistry
  writes it from the files of its layers and its configuration, with no history,
  not as Dagger exports it: Dagger's history names each layer by what its cache
  holds, so the same files gave two digests as the cache stood.
- **Digests known before publishing.** Because the build is reproducible, the
  digest an image will have is that of its canonical form, known without pushing
  it, so a consumer, and this workspace's own examples, can pin it first.
- **Built alike on two machines before a release.** `release.yaml` builds the
  images in one job, and `publish.yaml` builds them again in another, on a
  machine and an engine of its own. It pushes nothing unless every digest is the
  same. One engine cannot show this: a difference that comes from the machine or
  from what its cache holds is the same in both of its builds.
- **Published by a reusable workflow, attested by a job that builds nothing.**
  [`publish.yaml`](../../.github/workflows/publish.yaml) is a reusable workflow
  that `release.yaml` calls for each release, on a commit of `main` that passed
  every check. One job builds, pushes and signs the images, keyless, with their
  SBOM, CBOM and VEX attested. A second job, which runs none of the build's code
  and receives only the images' digests, attests their SLSA build provenance
  through GitHub's attestation service.

## Alternatives

- **Signing in `check.yaml`.** Its best case is one workflow. A keyless
  signature names the workflow that ran it, so the signatures would name
  `check.yaml`, and trusting them would mean trusting everything it runs,
  including every check.
- **Provenance written by the build**, such as a provenance generator run as a
  step. Its best case is richer provenance. A build that writes its own
  provenance can write anything into it.
- **Reproducibility assumed**, from Go's reputation for it. Its best case is one
  build instead of two. A timestamp in a layer, a cache hit that masks a
  non-deterministic step, or a build path in a binary each breaks it silently,
  and only a rebuild that shares nothing finds it.

## Costs

- **One more build of every function** on each run of the check, from scratch
  and sharing no cache, beside the cached one everything else uses. It is among
  the most expensive checks in the workspace, and the price of the property. A
  pull request runs it only when it changes what the functions are built from
  ([a change runs what it affects](0009-a-change-runs-what-it-affects.md)), a
  push to main when its change since main last passed does, and the nightly run
  always.
- **GitHub is part of the trust root**: its OIDC tokens, its attestation
  service, and its hosted runners as the build platform. Verifying names the
  workflow, `gh attestation verify --signer-workflow`, and a consumer who does
  not trust GitHub has the rebuild instead.

## Evidence

- Both signatures name `publish.yaml`, not its caller: the Fulcio certificate of
  a reusable workflow's job carries the workflow's own path. A consumer that
  trusts `publish.yaml@refs/heads/main` trusts exactly its steps, however a
  caller is edited. That is what SLSA v1 Build Level 3 asks of the platform, and
  what GitHub's guide to it prescribes.
- The reproducible check is what lets `kustomize-transform/examples` pin each
  function's image by digest in the same change that alters it, before anything
  is pushed.

## Revisit when

- Dagger, or the build, can produce provenance from a platform the build cannot
  influence without GitHub, such as a separate signing service; the second job
  would then move there.
- The cost of the second, from-scratch build outweighs what it protects, such as
  when no one consumes the images; the check would then run on publish only.
