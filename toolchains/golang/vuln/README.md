# golang/vuln

<!-- BEGIN modules -->

| Module          | Path                                 | What it is                                                                                                                    |
| :-------------- | :----------------------------------- | :---------------------------------------------------------------------------------------------------------------------------- |
| `govulncheck`   | [`cmd/govulncheck`](cmd/govulncheck) | A Dagger module for govulncheck, from the Wolfi package govulncheck pinned in env.yaml                                        |
| `vuln-validate` | [`cmd/validate`](cmd/validate)       | A Dagger module that checks the workspace's Go code and every prebuilt tool binary for known vulnerabilities with govulncheck |

<!-- END modules -->

## OpenVEX

`openvex` runs `govulncheck -mode binary -format openvex` on a Go executable:
for each known vulnerability of a module the binary includes, whether its code
is reachable. One it includes but never calls is `not_affected`,
`vulnerable_code_not_in_execute_path`, which a scanner that reads only an SBOM's
versions cannot tell. govulncheck reads the binary, not whatever ships it, so it
names its product as unknown; `openvex` names the product it is given instead,
such as the image's `pkg:oci` purl, and the author, through the OpenVEX
project's own [`go-vex`](https://github.com/openvex/go-vex) types.

## Prebuilt binaries

Most tools come prebuilt: from Wolfi packages, or from a signed GitHub release.
Each was built with the Go and dependencies its packager chose, so
`vuln-validate/binaries` runs `govulncheck -mode binary` on each binary, as its
module installs it, and reads which vulnerable functions its symbol table
reaches. A reachable vulnerability that a tagged release fixes fails: the binary
is updated, or built here instead. One that only an untagged commit fixes is
listed in [`accepted.yaml`](accepted.yaml) with a reason. The check fails on an
entry a tagged release now fixes, and on one no binary reaches any more. The
table below is generated from that list:

<!-- BEGIN vulnerabilities -->

| Binary                 | Vulnerability                                        | Why it is accepted                                                                                                                                                                                                              |
| :--------------------- | :--------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `cosign`               | [GO-2026-6225](https://pkg.go.dev/vuln/GO-2026-6225) | In github.com/chrismellard/docker-credential-acr-env, the credential helper cosign uses for Azure Container Registry, which has no fixed version. It runs only for azurecr.io registries, and this workspace uses none.         |
| `grype`                | [GO-2026-6905](https://pkg.go.dev/vuln/GO-2026-6905) | In github.com/blakesmith/ar, the reader of Debian .deb archives, which has no fixed version: a malformed archive makes it panic. The images grype scans here are built on Wolfi and hold no .deb archives.                      |
| `syft`                 | [GO-2026-6905](https://pkg.go.dev/vuln/GO-2026-6905) | In github.com/blakesmith/ar, the reader of Debian .deb archives, which has no fixed version: a malformed archive makes it panic. The images syft catalogs here are built on Wolfi and hold no .deb archives.                    |
| `grype`                | [GO-2026-7043](https://pkg.go.dev/vuln/GO-2026-7043) | In github.com/blakesmith/ar, the reader of Debian .deb archives, which has no fixed version: an archive member with a negative size makes it panic. The images grype scans here are built on Wolfi and hold no .deb archives.   |
| `syft`                 | [GO-2026-7043](https://pkg.go.dev/vuln/GO-2026-7043) | In github.com/blakesmith/ar, the reader of Debian .deb archives, which has no fixed version: an archive member with a negative size makes it panic. The images syft catalogs here are built on Wolfi and hold no .deb archives. |
| `talosctl-linux-amd64` | [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932) | In golang.org/x/crypto/openpgp, deprecated as unsafe by design, and fixed only in an untagged x/crypto commit that no release carries yet. talosctl built here with the workspace's Go from the same release reaches it too.    |
| `talosctl-linux-arm64` | [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932) | In golang.org/x/crypto/openpgp, deprecated as unsafe by design, and fixed only in an untagged x/crypto commit that no release carries yet. talosctl built here with the workspace's Go from the same release reaches it too.    |

<!-- END vulnerabilities -->

## Running it

<!-- BEGIN running -->

| Command                                                                  | What it does                                                                  |
| :----------------------------------------------------------------------- | :---------------------------------------------------------------------------- |
| [`dagger call govulncheck --help`](cmd/govulncheck)                      | lists the functions of `govulncheck`                                          |
| [`dagger call vuln-validate --help`](cmd/validate)                       | lists the functions of `vuln-validate`                                        |
| [`dagger check vuln-validate/binaries`](cmd/validate/binaries.go#L58)    | fails when a pinned prebuilt binary reaches a known, unaccepted vulnerability |
| [`dagger check vuln-validate/vulnerabilities`](cmd/validate/main.go#L30) | fails when Go code reaches a known vulnerability                              |

| Pin                                              | Pinned by               | Verified by                                    | Value       |
| :----------------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=govulncheck` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.10.0-r1` |

<!-- END running -->
