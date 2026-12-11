# google/osv.dev

[`pkg/osv`](pkg/osv) asks [osv.dev](https://osv.dev), the vulnerability database
osv-scanner reads and OpenSSF Scorecard counts, which known vulnerabilities
affect a list of package versions, and finds the smallest version of each
package that fixes all of them. It sends one batch query per 1,000 packages and
reads each vulnerability found once. The weekly update moves each Go requirement
a vulnerability affects with it, whether the code reaches the vulnerability or
not, as
[decision 9](../../../docs/decisions/0009-upgrades-move-only-the-edges-chosen.md)
says. It imports nothing of Dagger, and takes the HTTP client to send with from
its caller.

<!-- BEGIN library -->

| Package              | What it does                                                                                                                                                                                      |
| :------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [`pkg/osv`](pkg/osv) | Finds the known vulnerabilities of package versions in osv.dev, the database osv-scanner reads, and so the one OpenSSF Scorecard counts, and the smallest version of each package that fixes them |

<!-- END library -->

```bash
cd toolchains/google/osv.dev/pkg && go test ./...
```
