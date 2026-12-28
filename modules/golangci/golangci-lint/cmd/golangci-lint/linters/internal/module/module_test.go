// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module_test

import (
	"go/types"
	"testing"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/internal/module"
)

// Name tells a Dagger module by its path, its name and the client it imports.
func TestName(t *testing.T) {
	const (
		planted = "dagger/planted"
		program = "main"
		client  = "/internal/dagger"
	)

	for name, c := range map[string]struct {
		path, pkg, imports string
		want               string
	}{
		"a module":          {planted, program, planted + client, "planted"},
		"another path":      {"example.com/planted", program, "example.com/planted" + client, ""},
		"a library of one":  {planted, "planted", planted + client, ""},
		"no client":         {planted, program, "fmt", ""},
		"another's clients": {planted, program, "dagger/other" + client, ""},
	} {
		pkg := types.NewPackage(c.path, c.pkg)
		pkg.SetImports([]*types.Package{types.NewPackage(c.imports, "dagger")})

		if got, ok := module.Name(pkg); got != c.want || ok != (c.want != "") {
			t.Errorf("%s: Name = %q, %v; want %q", name, got, ok, c.want)
		}
	}
}
