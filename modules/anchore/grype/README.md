# anchore/grype

<!-- BEGIN modules -->

| Module           | Path                           | What it is                                                                                                                    |
| :--------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------- |
| `grype`          | [`cmd/grype`](cmd/grype)       | A Dagger module for grype, from the Wolfi package grype pinned in env.yaml, with one method per subcommand                    |
| `grype-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the KRM function images this workspace publishes for known vulnerabilities with a fix, with grype |

<!-- END modules -->

The check scans each image's SPDX SBOM, the one a signed `publish` attaches,
with `--only-fixed --fail-on negligible`: any severity fails, but only when a
fixed version exists, since an unfixed vulnerability is no update away from
gone. grype's database is cached between runs.

Each image holds only what its function runs, on the
[static runtime](../../kubernetes-sigs/kustomize#minimal-images). The check
covers every pin transformer the
[kustomize module](../../kubernetes-sigs/kustomize#pin-transformers) finds.

## Running it

<!-- BEGIN running -->

| Command                                                                      | What it does                                                             |
| :--------------------------------------------------------------------------- | :----------------------------------------------------------------------- |
| [`dagger call grype --help`](cmd/grype)                                      | lists the functions of `grype`                                           |
| [`dagger call grype-validate --help`](cmd/validate)                          | lists the functions of `grype-validate`                                  |
| [`dagger check grype-validate/images`](cmd/validate/main.go#L44)             | fails when a published KRM function image has a vulnerability with a fix |
| [`dagger generate --generator=grype/bindings -y`](cmd/grype/bindings.go#L39) | regenerates commands.gen.go from the pinned grype                        |
| `dagger generate --generator=grype/wolfi-lock -y`                            | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,      |

| Pin                                        | Pinned by               | Verified by                                    | Value        |
| :----------------------------------------- | :---------------------- | :--------------------------------------------- | :----------- |
| `https://packages.wolfi.dev/os?name=grype` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.122.1-r2` |

<!-- END running -->
