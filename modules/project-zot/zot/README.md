# project-zot/zot

<!-- BEGIN modules -->

| Module | Path                 | What it is                                                                                                                                                            |
| :----- | :------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `zot`  | [`cmd/zot`](cmd/zot) | A Dagger module that runs zot, an OCI registry built from source at the commit of the tag pinned in env.yaml, as a Dagger service, with nothing stored beyond the run |

<!-- END modules -->

[zot](https://zotregistry.dev) is an OCI registry. The module's `service` serves
the OCI distribution API 1.1, referrers included, over TLS, without
authentication, at the `URL` its `host` names, and keeps what is pushed to it in
its own container, so every service starts empty. `New` makes a certificate for
that host, which a client trusts through `cert`, and reads the registry's
address from its `URL`.

zot publishes no signed binary or image, so the module builds zot from the
source pinned in [`cmd/zot/env.yaml`](cmd/zot/env.yaml), by tag and the commit
it names, which the git transformer keeps current, with this workspace's Go, and
raises the modules `floors` in [`cmd/zot/main.go`](cmd/zot/main.go) names past
known vulnerabilities. A default build, without zot's extensions, serves
everything a run here needs. zot is a static Go binary, so its container holds
it alone, with its configuration and a `/tmp`: no shell and no package manager.

## Running it

<!-- BEGIN running -->

| Command                                             | What it does                                                           |
| :-------------------------------------------------- | :--------------------------------------------------------------------- |
| [`dagger call zot --help`](cmd/zot)                 | lists the functions of `zot`                                           |
| [`dagger call zot service up`](cmd/zot/main.go#L95) | runs `zot` on its own, reachable from the host on the ports it exposes |

| Pin                                      | Pinned by            | Verified by                                   | Value                                                   |
| :--------------------------------------- | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `https://github.com/project-zot/zot.git` | `git/git`, by commit | the commit it names, which a build checks out | `v2.1.24@sha1:03c9d02098a5a632d6a022bc4efb631bdf271bd4` |

<!-- END running -->
