# siderolabs/omni

<!-- BEGIN modules -->

| Module          | Path                           | What it is                                                                                                                               |
| :-------------- | :----------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------- |
| `omni`          | [`cmd/omni`](cmd/omni)         | A Dagger module that runs Sidero Labs' Omni, which creates and manages Talos clusters, as a Dagger service                               |
| `omni-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Omni cluster templates with omnictl                                                          |
| `omnictl`       | [`cmd/omnictl`](cmd/omnictl)   | A Dagger module for omnictl, the Omni CLI, built from source at the commit of the tag pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

Besides its modules:

- [`pkg`](pkg): Go packages that read Omni cluster templates

[`dagger-generate`](../../dagger/dagger) wrote the `omnictl` module:

```bash
dagger call dagger-generate toolchain --repo=github.com/siderolabs/omni \
	--pkg=cmd/omnictl -y
```

The module builds `omnictl` with the workspace's Go toolchain and runs it in the
pinned Wolfi image.

## omni

The `omni` module runs the Omni image pinned in
[`cmd/omni/env.yaml`](cmd/omni/env.yaml) as a service. Omni runs only once its
[End User License Agreement](https://siderolabs.com/eula/) is accepted, with a
name and an email the caller passes; the email is a secret, so it stays out of
logs. A run depends on nothing outside it: Omni keeps its etcd embedded,
encrypted with a PGP key made for the run, serves its API at
`https://<host>:8099` with a certificate made for the run, and signs its users
in through a [Dex](../../dexidp/dex) bound beside it. It creates an initial
service account with the Admin role, which `omnictl` signs in as, trusting that
certificate alone:

```bash
dagger call omni --eula-name="$OMNI_EULA_NAME" \
	--eula-email=env://OMNI_EULA_EMAIL \
	omnictl with-exec --use-entrypoint --args=get,machines stdout
```

`cluster` creates the cluster a template describes, such as `cluster.yaml`, and
waits until it is ready. [talemu](../talemu) emulates one Talos machine for each
machine the template names, at the Talos version it names, joined to Omni over
SideroLink. The emulated machines have IDs of their own, so `cluster` syncs a
copy of the template beside it that names theirs in place of its own, in order.
It runs talemu in the same exec as the `omnictl` that syncs the cluster, rather
than as a service, so the join token talemu needs, which the script reads from
Omni, stays in that one process:

```bash
dagger call omni --eula-name="$OMNI_EULA_NAME" \
	--eula-email=env://OMNI_EULA_EMAIL \
	cluster --source=. --template=cluster.yaml
```

SideroLink's WireGuard interface needs the network administration capability, so
Omni, and talemu with it, run with the engine's root capabilities.

CI's [`omni.yaml`](../../../.github/workflows/omni.yaml) creates the cluster
[`clusters/khres.yaml`](../../../clusters/khres.yaml) describes this way, with
the name and email in the repository's `OMNI_EULA_NAME` and `OMNI_EULA_EMAIL`
secrets.

## omni-validate

The `omni-validate/templates` check runs `omnictl cluster template validate` on
every Omni cluster template in the workspace: a YAML file whose first document
is a `kind: Cluster` with no `apiVersion`. It checks the template's structure
and version formats, and each config patch it names, which must load as Talos
configuration and must not set anything Omni manages itself, such as the install
image or the cluster's secrets. omnictl validates offline; nothing talks to an
Omni instance.

## Library

<!-- BEGIN library -->

| Package                                      | What it does                                                                                                                                                                        | Plain Go |
| :------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/clustertemplate`](pkg/clustertemplate) | Finds and reads Omni cluster templates in this workspace, so that what makes a YAML file a template, and what a template holds, is stated once, here, for every check of a template | no       |

<details><summary>pkg/clustertemplate</summary>

Package clustertemplate finds and reads Omni cluster templates in this
workspace, so that what makes a YAML file a template, and what a template holds,
is stated once, here, for every check of a template.

It is a Go package, not a Dagger module, like the workspace package of
toolchains/dagger/dagger/pkg. Its types are the core API's, which every module's
unified client bindings alias.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                          | What it does                                                            |
| :------------------------------------------------------------------------------- | :---------------------------------------------------------------------- |
| [`dagger call omni --help`](cmd/omni)                                            | lists the functions of `omni`                                           |
| [`dagger call omni service up`](cmd/omni/main.go#L175)                           | runs `omni` on its own, reachable from the host on the ports it exposes |
| [`dagger call omni-validate --help`](cmd/validate)                               | lists the functions of `omni-validate`                                  |
| [`dagger call omnictl --help`](cmd/omnictl)                                      | lists the functions of `omnictl`                                        |
| [`dagger check omni-validate/templates`](cmd/validate/main.go#L37)               | fails when an Omni cluster template breaks Omni's rules                 |
| [`dagger generate --generator=omnictl/bindings -y`](cmd/omnictl/bindings.go#L38) | regenerates commands.gen.go from the pinned omnictl                     |

| Pin                                      | Pinned by                     | Verified by                                                                                                    | Value                                                                             |
| :--------------------------------------- | :---------------------------- | :------------------------------------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------- |
| `ghcr.io/siderolabs/omni`                | `google/go-containerregistry` | [keyless, by an `accounts.google.com` identity](../../../clusters/patches/cluster/image-verification.yaml#L13) | `v1.14.2@sha256:aac37fed053b1a99646b90c355bea3b8c623ea314477d3e44033ccbd2ca7bdad` |
| `https://github.com/siderolabs/omni.git` | `git/git`, by commit          | the commit it names, which a build checks out                                                                  | `v1.14.2@sha1:2ffc7193a5bcd69c345f0247207e0d9c4296e329`                           |

<!-- END running -->
