# siderolabs/talemu

<!-- BEGIN modules -->

| Module   | Path                       | What it is                                                                                                                                               |
| :------- | :------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `talemu` | [`cmd/talemu`](cmd/talemu) | A Dagger module for talemu, the Talos machine emulator, built from source at the commit of the branch pinned in env.yaml, with one method per subcommand |

<!-- END modules -->

The module builds `talemu` from its repository's `main` branch, at the commit
[a Transformer](krm/transformers/khres.dev/git/git/resources.yaml) moves to the
branch's head. talemu's one release, v1.0.0, predates its emulation of recent
Talos versions and KubeSpan, and its images are not signed, so the module builds
from `main`.

The omni module's `cluster` runs talemu in an exec rather than as a service:
nothing binds it, since its machines dial Omni, and the join token it needs
stays in that one process. Its machines each set up a SideroLink WireGuard
interface, so the exec runs with root capabilities.

## Running it

<!-- BEGIN running -->

| Command                                                                        | What it does                                       |
| :----------------------------------------------------------------------------- | :------------------------------------------------- |
| [`dagger call talemu --help`](cmd/talemu)                                      | lists the functions of `talemu`                    |
| [`dagger generate --generator=talemu/bindings -y`](cmd/talemu/bindings.go#L38) | regenerates commands.gen.go from the pinned talemu |

| Pin                                        | Pinned by                      | Verified by                                   | Value                                                |
| :----------------------------------------- | :----------------------------- | :-------------------------------------------- | :--------------------------------------------------- |
| `https://github.com/siderolabs/talemu.git` | `git/git`, a branch, by commit | the commit it names, which a build checks out | `main@sha1:c6f858875dbb16f7768f6446ae0f1f43ce4aa6aa` |

<!-- END running -->
