# clusters

The workspace's Talos clusters, written twice from one set of patches: once as
an Omni cluster template, and once as a fleet of plain Talos machine
configurations for clusters Omni does not manage.

| Path                                               | What it is                                                                                                                                  |
| :------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------ |
| [`khres.yaml`](khres.yaml)                         | An Omni cluster template, whose Talos and Kubernetes versions are setters                                                                   |
| [`kubernetes.yaml`](kubernetes.yaml)               | The Transformer of Kubernetes's repository: its tags, within the range the pinned Talos supports, which `talos-transform/kubernetes` writes |
| [`kubernetes-images.yaml`](kubernetes-images.yaml) | The Transformers of the images a node runs at that Kubernetes version, which `talos-transform/kubernetes` writes from what Talos runs       |
| [`patches/cluster`](patches/cluster)               | What every machine gets, one typed Talos document each: time sync with NTS, KubeSpan, and the image verification rules Sidero documents     |
| [`patches/workers`](patches/workers)               | What every worker gets: the build cache volume                                                                                              |
| [`lab`](lab)                                       | A fleet of three control plane nodes and two workers, as kustomize bases and overlays over the same patches                                 |

## The lab fleet

| Directory                 | Holds                                                                                                                                                                         |
| :------------------------ | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `base`                    | What every node gets: time sync, KubeSpan, the image signature policy, and the installer and kubelet images, whose tags pin the Talos and Kubernetes versions through setters |
| `controlplane`, `workers` | `base`, plus the control plane component images, kube-proxy's included, or the workers' build cache volume                                                                    |
| `nodes/<role>/<node>`     | Its role, plus the node's hostname and address                                                                                                                                |
| `schematic.yaml`          | The Image Factory schematic of every node's images, whose ID `talos-transform/schematic` writes into the installer reference                                                  |

## Kustomize over Talos documents

The fleet's layers do what Omni does with a template's sections: `base` is what
every node gets, a role adds its own, and a node adds its hostname and address.
The patches are shared with the Omni template, so the two can only differ in
what Omni itself manages.

Each node's directory is the root of one build, so building it builds every
layer beneath it, and `kustomize-validate/build` fails on a kustomization no
node builds on.

## metadata.name, only for the build

Kustomize identifies a resource by its kind and its `metadata.name`, and it
cannot load one without a name. Talos documents have none: Talos identifies a
document by its kind, and by its own `name` field for the kinds that can appear
more than once, such as `LinkConfig`. So `talos-transform/render` writes that
identity as a `metadata.name` for the build, such as `LinkConfig.enp1s0`, and
strips it from what the build writes.

Because the name is Talos's own identity, kustomize and Talos agree on what is
one document: a document two layers both add is a duplicate kustomize rejects,
as Talos would. The files at rest keep Talos's shape, so the setters on them
keep working and they read as Talos's documentation writes them. The rendered
files are committed, so a review shows exactly what each node gets.

Layers here compose whole documents and patch scalar fields at most: kustomize
merges without Talos's schema, so a strategic merge patch replaces a list where
Talos would append to it.

```bash
dagger generate --generator=talos-transform/render -y
dagger check kustomize-validate/build
```

[`siderolabs/talos`](../toolchains/siderolabs/talos#fleets-kustomize-for-talos-without-omni)
describes the render.
