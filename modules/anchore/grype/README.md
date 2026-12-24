# anchore/grype

<!-- BEGIN modules -->

| Module           | Path                           | What it is                                                                                                                     |
| :--------------- | :----------------------------- | :----------------------------------------------------------------------------------------------------------------------------- |
| `grype`          | [`cmd/grype`](cmd/grype)       | A Dagger module for grype, from the Wolfi package grype pinned in env.yaml, with one method per subcommand                     |
| `grype-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the KRM function images this repository publishes for known vulnerabilities with a fix, with grype |

<!-- END modules -->

The check scans each image's SPDX SBOM, the one a signed `publish` attaches,
with `--only-fixed`: any severity fails, but only when a fixed version exists,
since an unfixed vulnerability is no update away from gone.

Each image holds only what its function runs, on the
[static runtime](../../kubernetes-sigs/kustomize#minimal-images). The check
covers every pin transformer the
[kustomize module](../../kubernetes-sigs/kustomize#pin-transformers) finds.

## The vulnerability database

grype scans with the newest database, so its verdict follows the day as well as
the commit, which is what a daily run wants. The database is cached between runs
and refreshed when a newer one is out; a run that cannot tell whether one is
ends as could not run.

A check that decides whether one change may land can scan with a database the
workspace pins instead, an archive of those
[grype's listing](https://grype.anchore.io/databases/v6/latest.json) names:

```toml
[modules.grype-validate.settings]
database = "https://grype.anchore.io/databases/v6/<archive>?checksum=sha256:<digest>"
```

grype then asks for no other, however old that one is. An address with no
digest, or whose file is another or no such archive, ends the check as could not
run. Either way the receipt names the database: when it was built, where it is
from, and the digest of the one given.

## Running it

<!-- BEGIN running -->

| Command                                                                           | What it does                                                        |
| :-------------------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call grype --help`](cmd/grype)                                           | lists the functions of `grype`                                      |
| [`dagger call grype-validate --help`](cmd/validate)                               | lists the functions of `grype-validate`                             |
| [`dagger check grype-validate/images/vulnerabilities`](cmd/validate/main.go#L114) | fails when the image has a vulnerability with a fix                 |
| [`dagger generate --generator=grype/bindings -y`](cmd/grype/bindings.go#L39)      | regenerates commands.gen.go from the pinned grype                   |
| `dagger generate --generator=grype/wolfi-lock -y`                                 | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins, |

| Package               | Pinned by               | Verified by                                    | Value        |
| :-------------------- | :---------------------- | :--------------------------------------------- | :----------- |
| `pkg:apk/wolfi/grype` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.124.0-r0` |

<!-- END running -->
