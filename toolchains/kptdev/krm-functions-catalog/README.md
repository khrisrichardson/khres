# kptdev/krm-functions-catalog

<!-- BEGIN modules -->

| Module                           | Path                           | What it is                                                                                                                                                                    |
| :------------------------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `krm-functions-catalog-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's kpt setters: that each names where its value comes from and writes one value, and that each pinned value's key mirrors its setter |

<!-- END modules -->

A setter is how this workspace pins a value: a `# kpt-set` comment on a YAML
scalar, whose template is the value with each part a setter writes as
`${setter}`, as kpt's `apply-setters` function in the KRM functions catalog
reads it:

```yaml
image: example.com/app:v1.2.0@sha256:5f3a # kpt-set: example.com/app:${example.com/app}@${example.com/app@digest}
```

[`pkg/setters`](pkg/setters) reads and writes them, in plain Go that imports
nothing of Dagger, so a KRM function and a Dagger module that read setters
through it cannot disagree on what a value's setters hold. A value matches its
template only whole, with every setter writing something.

[`pkg/krmignore`](pkg/krmignore) reads a package's `.krmignore`, kpt's file for
what of a package a KRM function leaves alone, with the gitignore matcher kyaml
reads it with, so whatever reads a package through it skips what a KRM function
skips.

`setters.Write` writes each value in place with
[`inplace`](../../yaml/go-yaml/pkg/inplace), so the rest of the file stays as
written.

<!-- BEGIN library -->

<details><summary>7 library</summary>

| Function                                                 | What it does                                                                                                                                                                                                                                             |
| :------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`New(contents)`](pkg/krmignore/krmignore.go#L27)        | Returns the Matcher of a .krmignore whose contents are contents                                                                                                                                                                                          |
| [`Names(template)`](pkg/setters/setters.go#L44)          | Returns the setters template names, each once, in the order it first names them                                                                                                                                                                          |
| [`Render(template, values)`](pkg/setters/setters.go#L92) | Returns template with each setter replaced by its value in values, and false when values has none for a setter template names                                                                                                                            |
| [`Template(lineComment)`](pkg/setters/setters.go#L34)    | Returns the setter template a scalar's line comment holds, and false when the comment is not a setter's                                                                                                                                                  |
| [`Values(template, value)`](pkg/setters/setters.go#L60)  | Returns what each setter of template writes in value, read as kpt's apply-setters reads the values of the setters it is not given, so whatever writes one setter keeps the others: the value matched against the template, each setter a greedy wildcard |
| [`Walk(node, fn)`](pkg/setters/setters.go#L179)          | Calls fn on node and then on every node under it, depth first, in the order the document holds them                                                                                                                                                      |
| [`Write(contents, values)`](pkg/setters/setters.go#L110) | Returns contents, a YAML file, with every scalar whose template names a setter of values written from values, the template's other setters keeping what the scalar holds, in place and in the scalar's own style, and the lines it wrote                 |

</details>

<!-- END library -->

```bash
cd toolchains/kptdev/krm-functions-catalog/pkg && go test ./...
```

## Running it

<!-- BEGIN running -->

| Command                                                                              | What it does                                                       |
| :----------------------------------------------------------------------------------- | :----------------------------------------------------------------- |
| [`dagger call krm-functions-catalog-validate --help`](cmd/validate)                  | lists the functions of `krm-functions-catalog-validate`            |
| [`dagger check krm-functions-catalog-validate/keys`](cmd/validate/keys.go#L33)       | fails when a pinned value's key does not mirror its kpt-set setter |
| [`dagger check krm-functions-catalog-validate/setters`](cmd/validate/setters.go#L34) | fails when a kpt-set setter names neither its source nor a file    |
| [`dagger check krm-functions-catalog-validate/values`](cmd/validate/values.go#L36)   | fails when a kpt-set setter writes two values                      |

<!-- END running -->
