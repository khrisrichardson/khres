# 7. Verify signatures as the node verifies them

## Context

A Talos node refuses to pull an image its `ImageVerificationConfig` does not
allow: each rule names an image pattern and who must have signed it, keyless by
issuer and subject or by a public key, and the first matching rule decides. The
workspace also pins images and release assets of its own tools, and those should
be held to a signer too.

The question is where verification happens and whose code does it. If the
workspace verifies with its own tool and its own rules, a pin can pass here and
be refused on a node, or the reverse, and the first anyone hears of it is a node
that will not boot. If every install verifies, the same signature is checked on
every run, by every module, each with its own idea of the signer.

## Decision

- **One policy, in the node's format.** Who must sign what is declared in the
  format of the Talos `ImageVerificationConfig`: the workspace's own tools in
  [`policy.yaml`](../../toolchains/sigstore/cosign/policy.yaml), and what nodes
  pull in the rules the nodes are given, which end in a rule that denies every
  image no earlier rule names. `cosign-validate/signatures` reads `policy.yaml`
  first, then every other file of that kind, without a catch-all, and fails on
  any pin no rule names a signer, or a reason to skip, for.
- **The node's own code.** The check runs a port of the pinned Talos release's
  verifier, its verification order and every verification call, so it accepts
  exactly the images a node would. The libraries that decide what the port
  accepts, those from the publishers of the modules it imports directly, stay at
  the versions that Talos release builds with, and move only when the Talos pin
  moves. General libraries it also reaches, such as grpc or golang.org/x, keep
  their own versions and fixes.
- **Once per digest.** Each immutable digest is verified once per run against
  each distinct rule that governs it, with Sigstore's trusted root fetched once,
  as a node keeps it. Installs then verify only the pinned digest.

## Alternatives

- **cosign's CLI, or a Kubernetes policy controller**, with policy in its own
  format. Their best case is a maintained tool and a familiar policy language.
  They answer "is this signed as my policy says", not "will a Talos node pull
  this", and the two policies can disagree.
- **Importing Talos's verifier.** Its best case is no copy. It lives under
  Talos's `internal/` packages, which Go does not let another module import.
- **Verifying at every install.** Its best case is a check at the moment of use.
  It repeats one verification on every run, in every installing module.

## Costs

- **A port to keep current.** When the Talos pin moves to a release that changes
  the Talos files the port copies, the port must be compared with them and
  updated. Its mark, `//khres:ports`, names those files and the release it was
  last compared with, and `talos-validate/ports` fails with Talos's change to
  them until the mark names the pinned release. The file keeps Talos's MPL-2.0
  license.
- **Held libraries.** The libraries that decide what the port accepts stay at
  Talos's versions, so it carries whatever defects they carry, as a node does.
- **Two policy files** where one might seem enough: the nodes' rules can name
  only what nodes pull, and a node must not be told to allow the workspace's
  tools.
- **Not every signer can be proved.** A publisher that signs nothing, as Dagger
  signs neither its engine image nor its CLI, is skipped with that reason
  written beside its rule.

## Evidence

- A node's deny-all rule is applied by the node but left out by the check, which
  instead fails on any pin no rule covers, so the workspace learns of an
  uncovered image at check time, not at boot.
- Registry access goes through go-containerregistry rather than containerd, and
  Talos's tag-fetch fallback for registries whose replicas disagree is left out;
  the port's header names both differences.

## Revisit when

- Talos exports its verifier as an importable package; the port should then be
  replaced by the import.
- The workspace's nodes stop being Talos, or stop verifying images; the policy
  should then move to whatever format the new admission point reads.
