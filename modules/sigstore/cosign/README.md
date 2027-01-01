<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# sigstore/cosign

<!-- BEGIN modules -->

| Module             | Path                             | What it is                                                                                                                                                 |
| :----------------- | :------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cosign`           | [`cmd/cosign`](cmd/cosign)       | A Dagger module for cosign, which signs and verifies container images, from the Wolfi package cosign-3 pinned in pinned.go, with one method per subcommand |
| `cosign-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that keeps the signature policy cosign-validate enforces to what the workspace pins                                                        |
| `cosign-validate`  | [`cmd/validate`](cmd/validate)   | A Dagger module that checks signatures with cosign's verification code                                                                                     |

<!-- END modules -->

[`generate`](../../../.dagger/modules/generate) wrote the `cosign` module.

It runs cosign with nothing but `dagger` on the host, so it makes and checks
keys and signatures through its container:

```bash
dagger call cosign ctr \
	with-secret-variable --name=COSIGN_PASSWORD \
	--secret=env://COSIGN_PASSWORD \
	with-workdir --path=/keys \
	with-exec --args=generate-key-pair --use-entrypoint \
	directory --path=/keys export --path=.

dagger call cosign --source=. verify \
	with-exec --args=--key,cosign.pub,--insecure-ignore-tlog,"$REF" stdout
```

## cosign-validate

The `cosign-validate/signatures` check verifies every image a Talos node is
configured to pull against that node's own image verification policy, and every
image, GitHub release asset and other file the workspace pins against
[`policy.yaml`](policy.yaml), each digest once per rule, with Sigstore's trusted
root fetched once for the run. Talos nodes enforce an `ImageVerificationConfig`
document on every pull. A fleet carries the rules Sidero documents: Kubernetes
images signed by the Kubernetes release engineering service account, Sidero
images by Sidero, and Image Factory installers by the Image Factory. The check
reads each rendered node's rules and images and applies them as Talos does. The
first rule whose glob matches the image's normalized registry and repository
decides, a `keyless` rule is verified against its issuer and subject, and an
image no rule matches is allowed, so the nodes' last rule denies every other
image. So a pin that no node would accept fails before it lands.

A registry that wants a login gets one from a Docker configuration, the
`config.json` that `docker login` writes, which must hold the logins themselves:

```toml
[modules.cosign-validate.settings]
dockerConfig = "file:///home/reader/.docker/config.json"
```

A registry whose certificate is of an authority of your own needs that
authority's root, in a folder with the layout of Docker's
[`certs.d`](https://docs.docker.com/engine/security/certificates/), as
`certs.d/registry.example.com:5000/ca.crt`:

```toml
[modules.cosign-validate.settings]
registryCertificates = "./certs.d"
```

Each root counts for the host and the port that its folder names, beside the
public ones, and for no host that the registry redirects to: one that serves its
blobs from another such host needs a folder for that host too. A client's
certificate is not supported.

A node that names images and has no such policy fails: nothing would demand a
signature of any. To leave a node unverified on purpose, say so in its own
policy, with a rule that skips every image and the reason beside it:

```yaml
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
# This lab node pulls from a registry that signs nothing.
- image: "*"
  skip: true
```

An image no rule matches, or that one skips, passes. So that a narrow policy
does not look like a full one, the check notes how many of each node's images
are held to a signature. It notes each pin that a rule skips too, with the
policy file, and how many pins are held to a signature. A check that passes
prints no notes; its report has them:

```bash
dagger call cosign-validate signatures-report contents
```

The verification is Talos's own, ported in
[`cmd/validate/talos.go`](cmd/validate/talos.go) from the pinned Talos release.
Its mark, `//talos:ports github.com/siderolabs/talos@<release>`, names the Talos
release it was last compared with and, below it, the Talos files it ports. The
file is built against the libraries Talos builds with (sigstore-go, rekor,
timestamp-authority, go-containerregistry and the rest) at the versions the
pinned release's `go.mod` requires, and its header lists each place it differs
from Talos. How a rule's pattern matches an image is ported in
[`pkg/policy/imageref.go`](pkg/policy/imageref.go). Like their source, both
files are under the MPL-2.0. A node tries, in order, Sigstore bundles attached
as OCI referrers, then a bundle stored under the `sha256-<digest>` tag, then the
legacy `sha256-<digest>.sig`. When there are bundle referrers, one of them must
verify, and nothing else is tried.

That order matters. With it, the Kubernetes v1.37.3 images every node pulls
verify, as they do on a node, while it still fails an image no node would
accept: with the rule's subject changed to one that never signed, every
Kubernetes image fails with "no valid bundle referrer". The `cosign verify` CLI
tries another order, and fails those images.

Since v1.37.2, Kubernetes attaches attestations, signed by
`krel-trust@k8s-releng-prod.iam.gserviceaccount.com`, to its images as Sigstore
bundle referrers, beside the legacy signature. `cosign verify` v3.1.6 treats any
bundle referrer as a sign to verify bundles only: it finds attestations rather
than a signature, reports "no matching signatures exist", and does not try the
legacy signature, which is valid. A Talos node verifies the attestation bundle
against the image digest and the rule's identity, and accepts the image. This is
v3's documented model: the bundle format is the default, and legacy signatures
are an opt-in, with the deprecated `--new-bundle-format=false`. Cosign's `main`,
on its way to v4, goes further: built from it, the CLI verifies no legacy
signature at all, so it rejects v1.37.1 too. sigstore/cosign#5155, open, makes
the CLI fall back to the legacy signature when no bundle referrer is a
signature; built from it, the CLI verifies v1.37.1 and v1.37.3
([measured](https://github.com/sigstore/cosign/pull/5155#issuecomment-7419229113)).
Kubernetes plans bundle-format image signatures
(kubernetes-sigs/promo-tools#1972).

### Every pin

`cosign-validate/signatures` holds every image the workspace pins to the same
kind of rule. It finds the images from the setters, in every YAML file outside
`examples/` and `testdata/`, and reads who may sign each from every hand-written
`ImageVerificationConfig` outside those directories: here
[`policy.yaml`](policy.yaml), and in a workspace with nodes, the nodes' own
rules, applied with the same code. So a rule for an image a node pulls is
declared once, where the node enforces it, and `policy.yaml` holds only the
rest. Within a file, the first rule that matches an image decides. When several
files have one, each must hold, and a file that skips an image waives nothing
that another asks of it. So a node's rule that denies all of `ghcr.io/*` also
refuses a pin of an image there that no node pulls, whatever signer
`policy.yaml` names: narrow the node's rule, or have it deny `*`. A rule that
denies or skips every image is a node's alone: it names no image, so it governs
no pin. It is stricter than a node in two ways. An image must be pinned by
digest, the one immutable reference. And an image no rule matches fails rather
than passing: a signature alone proves nothing, since anyone can sign an image
keylessly as themselves, so a rule must name the signer, or skip an unsigned
image with a comment saying why. `wolfi-base`, the base of the tool modules,
must be signed by Chainguard's release workflow.

`cosign-validate`'s `unverified` function asks the same question of a workspace
as it would be, for the setters it is given: which of their values pin an image
or a release asset that its rule rejects, and why. A value whose template writes
an image around its setters counts against each setter it names.

A GitHub release asset is held to the same policy, matched by its repository,
`github.com/<owner>/<repo>`. The check fetches the Sigstore bundle the release
publishes beside the asset (`.sigstore.json` or `.bundle`), unpinned, since it
is verified against the pinned digest and Sigstore's trusted root, and requires
a keyless signature by the rule's signer. With no rule for the repository, it
fails and names the bundle's signer: the rule to add, once that is the signer
the project says it is. An install then needs only the pinned digest.

Any other file, pinned as `pkg:generic/<file>?download_url=<address>`, is
matched by its address without `https://`, as `dl.example.com/latest/tool.zip`,
so one rule can govern a host's files with `dl.example.com/*`. The check looks
for no Sigstore bundle beside such a file, so it requires a rule that skips it,
and fails on none or on one that names a signer. A CodeRabbit CLI archive, which
[`coderabbitai/coderabbit`](../../coderabbitai/coderabbit) pins, is matched by
its release directory, `cli.coderabbit.ai/releases`.

No pin of an image or a file is passed over. The check could not run, and names
the line, when an image is written as `pkg:docker` or with no `repository_url`,
or when a file's marker gives no `https` address: no rule can govern either. A
package of any other kind, such as `pkg:pypi` or `pkg:npm`, is neither, so the
check says nothing of it. With no image and no file pinned it could not run.

`cosign-transform/policy` keeps the workspace's policy to what it governs. The
policy is the hand-written `ImageVerificationConfig` whose comment at the top
has the line `# Kept by cosign-transform/policy`, here
[`policy.yaml`](policy.yaml), wherever a workspace keeps it. With none it
changes nothing, so the rules that Talos nodes enforce stay as they are written,
whether or not a pin matches them: `signatures-report` names each file that has
such a rule and not that line, with how many there are. With several it fails.
It drops a rule, with the comment above it, once it is the first rule to match
no pin, either because nothing it matches is pinned or because an earlier rule
takes each pin it would match. Its stale check fails on such a rule. One rule
may govern no pin and stay: the rule for the GitHub release of a tool module
whose install form was chosen among those that qualify, as talosctl's is while
it is built from source. That CLI goes back to its release once one qualifies,
and who must sign the release is declared here, never read from its signature.

## Library

<!-- BEGIN library -->

| Package                              | What it does                                                                                                                                                                                                                           | Plain Go |
| :----------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/attestation`](pkg/attestation) | Reads what cosign verify-attestation prints: a DSSE envelope to a line, each holding an in-toto statement whose predicate is the attested document                                                                                     | yes      |
| [`pkg/identity`](pkg/identity)       | Reads the identity Sigstore's Fulcio certifies for an OIDC token, which a keyless signature is verified by                                                                                                                             | yes      |
| [`pkg/policy`](pkg/policy)           | Reads who may sign each image, GitHub release asset and other file the workspace pins, from rules in the format of Talos's ImageVerificationConfig, and matches each pin to the rule that governs it, as a Talos node matches an image | no       |
| [`pkg/sigstore`](pkg/sigstore)       | Reads and verifies Sigstore bundles: who signed an artifact, keyless, from the bundle published beside it, as a GitHub release publishes one beside each asset                                                                         | yes      |

<details><summary>go get modules/sigstore/cosign/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/sigstore/cosign/pkg@$COMMIT" \
	"$at/cli/cli@$COMMIT" \
	"$at/coderabbitai/coderabbit@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/go-containerregistry@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/attestation</summary>

Package attestation reads what cosign verify-attestation prints: a DSSE envelope
to a line, each holding an in-toto statement whose predicate is the attested
document. It is plain Go.

</details>

<details><summary>pkg/identity</summary>

Package identity reads the identity Sigstore's Fulcio certifies for an OIDC
token, which a keyless signature is verified by. It is plain Go.

</details>

<details><summary>pkg/policy</summary>

Package policy reads who may sign each image, GitHub release asset and other
file the workspace pins, from rules in the format of Talos's
ImageVerificationConfig, and matches each pin to the rule that governs it, as a
Talos node matches an image. A check that verifies each pin against that rule
and the READMEs' pins tables that name its signer share one reading, so the two
cannot disagree.

</details>

<details><summary>pkg/sigstore</summary>

Package sigstore reads and verifies Sigstore bundles: who signed an artifact,
keyless, from the bundle published beside it, as a GitHub release publishes one
beside each asset.

It finds the bundle under the suffixes projects use, and verifies that its
signer is the one expected, or a GitHub Actions workflow of the project, run for
the release's tag: a release the project's own CI signed.

It is a Go package, not a Dagger module, so every module that reads a bundle
shares one reading of it.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                 | What it does                                                         |
| :-------------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call cosign --help`](cmd/cosign)                                               | lists the functions of `cosign`                                      |
| [`dagger call cosign-transform --help`](cmd/transform)                                  | lists the functions of `cosign-transform`                            |
| [`dagger call cosign-validate --help`](cmd/validate)                                    | lists the functions of `cosign-validate`                             |
| [`dagger check cosign-validate/planted`](cmd/validate/planted.go#L53)                   | fails when a check of this module misses a planted problem           |
| [`dagger check cosign-validate/signatures`](cmd/validate/main.go#L100)                  | fails when a pin or a node's image is not signed by whom it must be  |
| [`dagger generate --generator=cosign-transform/policy -y`](cmd/transform/policy.go#L54) | drops from the workspace's policy every rule that governs nothing    |
| [`dagger generate --generator=cosign/bindings -y`](cmd/cosign/bindings.go#L47)          | regenerates commands.gen.go from the pinned cosign                   |
| `dagger generate --generator=cosign/wolfi-lock -y`                                      | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package                  | Pinned by               | Verified by                                    | Value      |
| :----------------------- | :---------------------- | :--------------------------------------------- | :--------- |
| `pkg:apk/wolfi/cosign-3` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `3.1.7-r0` |

<!-- END running -->
