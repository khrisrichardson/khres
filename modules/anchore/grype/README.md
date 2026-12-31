<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# anchore/grype

<!-- BEGIN modules -->

| Module           | Path                           | What it is                                                                                                                     |
| :--------------- | :----------------------------- | :----------------------------------------------------------------------------------------------------------------------------- |
| `grype`          | [`cmd/grype`](cmd/grype)       | A Dagger module for grype, from the Wolfi package grype pinned in pinned.go, with one method per subcommand                    |
| `grype-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the KRM function images this repository publishes for known vulnerabilities with a fix, with grype |

<!-- END modules -->

The check scans each image's SPDX SBOM, the one a signed `publish` attaches,
with `--only-fixed`: any severity fails, but only when a fixed version exists,
since an unfixed vulnerability is no update away from gone.

Each image holds only what its function runs, on the
[static runtime](../../kubernetes-sigs/kustomize#minimal-images). The check
covers every pin transformer the
[kustomize module](../../kubernetes-sigs/kustomize#pin-transformers) finds.

## What the code never reaches

An SBOM says which versions an image holds, not what its code calls. So the
check gives grype [govulncheck's](../../golang/vuln) OpenVEX statements about
the function's binary, and a vulnerability the binary holds but never reaches is
no finding. The receipt has a note for each one left out, so a pass shows what
it rests on.

A statement counts only for a module that the function's own binary, and nothing
else in the image, was built with, by the Package URL the SBOM gives it. A
statement like that is true inside the one image alone, so it is never
published.

grype looks for a statement by the ID it reports, often a GitHub advisory's,
which the Go vulnerability database may not name yet. So when a statement names
every ID that grype's own database relates to that one, such as its CVE, the
check adds grype's ID to it and scans again. When it names only some of them,
the others may be vulnerabilities it says nothing about, and the finding stays.

What govulncheck says nothing of stays a finding:

- a vulnerability of another operating system, such as one in Windows' files, of
  which it writes no statement for a Linux binary
- a package that is not a Go module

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

govulncheck reads Go's newest database either way, so a pinned grype database
does not by itself fix the verdict: a statement may be made or withdrawn later.

## Running it

<!-- BEGIN running -->

| Command                                                                           | What it does                                                         |
| :-------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call grype --help`](cmd/grype)                                           | lists the functions of `grype`                                       |
| [`dagger call grype-validate --help`](cmd/validate)                               | lists the functions of `grype-validate`                              |
| [`dagger check grype-validate/images/vulnerabilities`](cmd/validate/main.go#L121) | fails when the image has a vulnerability with a fix                  |
| [`dagger check grype-validate/planted`](cmd/validate/planted.go#L54)              | fails when a check of this module misses a planted problem           |
| [`dagger generate --generator=grype/bindings -y`](cmd/grype/bindings.go#L39)      | regenerates commands.gen.go from the pinned grype                    |
| `dagger generate --generator=grype/wolfi-lock -y`                                 | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package               | Pinned by               | Verified by                                    | Value        |
| :-------------------- | :---------------------- | :--------------------------------------------- | :----------- |
| `pkg:apk/wolfi/grype` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `0.124.0-r0` |

<!-- END running -->
