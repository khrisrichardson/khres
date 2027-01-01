<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# pypi/warehouse

<!-- BEGIN library -->

| Package                                | What it does                                                                                                                                                                                   | Plain Go |
| :------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/pins`](pkg/pins)                 | Registers how the version a Python package is pinned at is looked up, and what knows its vulnerabilities, so a program that moves pins asks PyPI and osv.dev when it imports this package      | no       |
| [`pkg/pins/version`](pkg/pins/version) | Reads and orders the versions of Python packages, as PEP 440 does, and registers that order for their pins, so a program that holds a floor to rises has it when it imports this package alone | no       |

<details><summary>go get modules/pypi/warehouse/pkg/pins</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/pypi/warehouse/pkg/pins@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<!-- END library -->

```bash
cd modules/pypi/warehouse/pkg/pins && go test ./...
```
