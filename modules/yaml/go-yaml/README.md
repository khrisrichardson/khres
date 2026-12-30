<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# yaml/go-yaml

<!-- BEGIN library -->

| Package                      | What it does                                                                                                                                                                                                | Plain Go |
| :--------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/inplace`](pkg/inplace) | Edits YAML in its own text: it replaces a scalar where the parser read it, rendered as the encoder writes it in the scalar's style, so the rest of the file, layout and comments included, stays as written | yes      |

<details><summary>go get modules/yaml/go-yaml/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<!-- END library -->

```bash
cd modules/yaml/go-yaml/pkg && go test ./...
```
