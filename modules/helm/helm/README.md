<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# helm/helm

<!-- BEGIN library -->

| Package                | What it does                                                                                                                                        | Plain Go |
| :--------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/pins`](pkg/pins) | Registers how the version a Helm chart is pinned at is looked up, so a program that moves pins asks the chart's server when it imports this package | no       |

<details><summary>go get modules/helm/helm/pkg/pins</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/helm/helm/pkg/pins@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<!-- END library -->

```bash
cd modules/helm/helm/pkg/pins && go test ./...
```
