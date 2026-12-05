# sigstore/cosign

[`pkg/sigstore`](pkg/sigstore) reads a Sigstore bundle: who signed an artifact
keyless, from the bundle published beside it, under the suffixes projects use,
and whether that signer is a GitHub Actions workflow of the project, run for the
release's tag.
