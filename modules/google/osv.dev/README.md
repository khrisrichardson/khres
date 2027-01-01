<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# google/osv.dev

<!-- BEGIN library -->

| Package              | What it does                                                                                                                                                                                      | Plain Go |
| :------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | :------- |
| [`pkg/osv`](pkg/osv) | Finds the known vulnerabilities of package versions in osv.dev, the database osv-scanner reads, and so the one OpenSSF Scorecard counts, and the smallest version of each package that fixes them | yes      |

<details><summary>go get modules/google/osv.dev/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/google/osv.dev/pkg@$COMMIT"
```

</details>

<details><summary>pkg/osv</summary>

Package osv finds the known vulnerabilities of package versions in osv.dev, the
database osv-scanner reads, and so the one OpenSSF Scorecard counts, and the
smallest version of each package that fixes them. Known finds them in any
ecosystem osv.dev knows, since osv.dev itself decides which versions a
vulnerability affects, and FixedAt adds the versions each record says fix it,
for the caller to order. Fixes orders versions here, as semantic versions, which
is how osv.dev orders those of Go modules, npm packages and crates, so it takes
only those. An Order does the same for records of another ecosystem that its
caller has, by the order that it is.

It asks osv.dev in one batch query per 1,000 packages and reads each
vulnerability found once, with the HTTP client its caller gives it. OfPackage
instead reads all that is known of one package in a request for each page. A
query is a POST, which it marks as safe to repeat as net/http documents, so a
client that retries can send it again.

</details>

<!-- END library -->

```bash
cd modules/google/osv.dev/pkg && go test ./...
```
