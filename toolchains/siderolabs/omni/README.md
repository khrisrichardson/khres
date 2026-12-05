# siderolabs/omni

<!-- BEGIN modules -->

| Module          | Path                           | What it is                                                                                                                               |
| :-------------- | :----------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------- |
| `omni-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Omni cluster templates with omnictl                                                          |
| `omnictl`       | [`cmd/omnictl`](cmd/omnictl)   | A Dagger module for omnictl, the Omni CLI, built from source at the commit of the tag pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

Besides its modules:

- [`pkg`](pkg): Go packages that read Omni cluster templates

[`dagger-generate`](../../dagger/dagger) wrote the `omnictl` module:

```bash
dagger call dagger-generate toolchain --repo=github.com/siderolabs/omni --pkg=cmd/omnictl -y
```

The module builds `omnictl` with the workspace's Go toolchain and runs it in the
pinned Wolfi image.

## omni-validate

The `omni-validate/templates` check runs `omnictl cluster template validate` on
every Omni cluster template in the workspace: a YAML file whose first document
is a `kind: Cluster` with no `apiVersion`. It checks the template's structure
and version formats, and each config patch it names, which must load as Talos
configuration and must not set anything Omni manages itself, such as the install
image or the cluster's secrets. omnictl validates offline; nothing talks to an
Omni instance.

## Running it

<!-- BEGIN running -->

| Command                                                                          | What it does                                            |
| :------------------------------------------------------------------------------- | :------------------------------------------------------ |
| [`dagger call omni-validate --help`](cmd/validate)                               | lists the functions of `omni-validate`                  |
| [`dagger call omnictl --help`](cmd/omnictl)                                      | lists the functions of `omnictl`                        |
| [`dagger check omni-validate/templates`](cmd/validate/main.go#L37)               | fails when an Omni cluster template breaks Omni's rules |
| [`dagger generate --generator=omnictl/bindings -y`](cmd/omnictl/bindings.go#L38) | regenerates commands.gen.go from the pinned omnictl     |

| Pin                                      | Pinned by            | Verified by                                   | Value                                                   |
| :--------------------------------------- | :------------------- | :-------------------------------------------- | :------------------------------------------------------ |
| `https://github.com/siderolabs/omni.git` | `git/git`, by commit | the commit it names, which a build checks out | `v1.14.2@sha1:2ffc7193a5bcd69c345f0247207e0d9c4296e329` |

<!-- END running -->
