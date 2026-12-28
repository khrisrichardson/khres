<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# yaml/go-yaml

<!-- BEGIN library -->

| Package                      | What it does                                                                                                                                                                                                | Plain Go |
| :--------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/inplace`](pkg/inplace) | Edits YAML in its own text: it replaces a scalar where the parser read it, rendered as the encoder writes it in the scalar's style, so the rest of the file, layout and comments included, stays as written | yes      |

<!-- END library -->

```bash
cd modules/yaml/go-yaml/pkg && go test ./...
```
