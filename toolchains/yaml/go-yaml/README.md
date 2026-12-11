# yaml/go-yaml

[`pkg/inplace`](pkg/inplace) edits YAML in its own text, on top of
[go-yaml](https://github.com/yaml/go-yaml), the parser the workspace reads YAML
with. It replaces a scalar where the parser read it, rendered as the encoder
writes it in the scalar's style and tag, so the rest of the file, layout and
comments included, stays as written: a pin update changes only the pinned value.
The [setters library](../../kptdev/krm-functions-catalog) writes setters with
it, the [KRM library](../../kubernetes-sigs/kustomize) writes back what a KRM
function changed with it, and the [talos transform](../../siderolabs/talos)
writes a Kubernetes constraint with it. It imports nothing of Dagger.

<!-- BEGIN library -->

| Package                      | What it does                                                                                                                                                                                                |
| :--------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`pkg/inplace`](pkg/inplace) | Edits YAML in its own text: it replaces a scalar where the parser read it, rendered as the encoder writes it in the scalar's style, so the rest of the file, layout and comments included, stays as written |

<!-- END library -->

```bash
cd toolchains/yaml/go-yaml/pkg && go test ./...
```
