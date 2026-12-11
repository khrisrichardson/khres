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

<details><summary>4 library</summary>

| Function                                            | What it does                                                                                                                                                                                                       |
| :-------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`Fix(p, vulns)`](pkg/osv/osv.go#L234)              | Returns the smallest version of p above its own that none of vulns affects, from the versions their ranges fix p at, and false when no fix clears every one of vulns that affects p's version                      |
| [`FixedAt(ctx, client, pkgs)`](pkg/osv/osv.go#L129) | Returns, for each of pkgs that a known vulnerability affects, the ID of each vulnerability affecting it, with the versions its record says fix the package, as osv.dev writes them, in any ecosystem osv.dev knows |
| [`Fixes(ctx, client, pkgs)`](pkg/osv/osv.go#L98)    | Returns, for each of pkgs that a known vulnerability affects, the smallest version above its own that none of the vulnerabilities affecting it affects, as osv.dev writes it, without a leading v                  |
| [`Known(ctx, client, pkgs)`](pkg/osv/osv.go#L73)    | Returns, for each of pkgs that a known vulnerability affects, the IDs of the vulnerabilities affecting it, as osv.dev decides by the version order of the package's ecosystem, in any ecosystem it knows           |

</details>

<!-- END library -->

```bash
cd toolchains/google/osv.dev/pkg && go test ./...
```
