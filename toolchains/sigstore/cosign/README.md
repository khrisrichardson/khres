# sigstore/cosign

<!-- BEGIN modules -->

| Module   | Path                       | What it is                                                                                                                                                |
| :------- | :------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cosign` | [`cmd/cosign`](cmd/cosign) | A Dagger module for cosign, which signs and verifies container images, from the Wolfi package cosign-3 pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

[`dagger-generate`](../../dagger/dagger) wrote the `cosign` module.

[`pkg/sigstore`](pkg/sigstore) reads a Sigstore bundle: who signed an artifact
keyless, from the bundle published beside it, under the suffixes projects use,
and whether that signer is a GitHub Actions workflow of the project, run for the
release's tag.

Its `sign-image` signs an image by digest, with a key or keyless with an OIDC
identity token, and attaches an SPDX SBOM, a CycloneDX bill of materials, such
as a CBOM, and an OpenVEX document as signed attestations. It also makes and
checks keys with nothing but `dagger` on the host:

```bash
dagger call cosign ctr \
	with-secret-variable --name=COSIGN_PASSWORD --secret=env://COSIGN_PASSWORD \
	with-workdir --path=/keys \
	with-exec --args=generate-key-pair --use-entrypoint \
	directory --path=/keys export --path=.

dagger call cosign --source=. verify \
	with-exec --args=--key,cosign.pub,--insecure-ignore-tlog,$REF stdout
```
