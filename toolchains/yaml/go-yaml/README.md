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

<details><summary>2 library</summary>

| Function                                          | What it does                                                                                                                                 |
| :------------------------------------------------ | :------------------------------------------------------------------------------------------------------------------------------------------- |
| [`Replace(text, rs)`](pkg/inplace/inplace.go#L47) | Returns text with each replacement made in place, so the rest of the text, layout and comments included, stays as written                    |
| [`Scalar(node)`](pkg/inplace/inplace.go#L22)      | Returns node, a scalar, as a YAML encoder writes it in its style and tag, without its comments, and false when that takes more than one line |

</details>

<!-- END library -->

```bash
cd toolchains/yaml/go-yaml/pkg && go test ./...
```
