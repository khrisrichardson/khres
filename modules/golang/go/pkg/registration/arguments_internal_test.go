// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registration

import (
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The fields each source states its files and outputs in.
const (
	files   = "Files"
	outputs = "Outputs"
)

// sources is a workspace whose packages register sources, each with the
// variables it states its files and outputs in.
func sources(one string) tree.Files {
	return tree.Files{
		engineModule:                  engineModuleFile,
		"engine/registry/registry.go": "package registry\n\ntype Source struct{ Files, Outputs any }\n",
		toolsModule:                   toolsModuleFile,
		"tools/one/one.go":            one,
		"tools/one/one_test.go":       "package one\n",
		"tools/shared/shared.go":      "package shared\n\nvar Outputs = 1\n",
		"tools/two/two.go":            twoSource,
	}
}

// oneSource registers by the address of a literal, with its own variables.
const oneSource = `package one

import r "example.com/engine/registry"

var Files, Outputs = 1, 2

func init() { r.Register(&r.Source{Files: Files, Outputs: Outputs, Other: 3}) }
`

// twoSource registers with a variable of its own and one of another package.
const twoSource = `package two

import (
	"example.com/engine/registry"
	"example.com/tools/shared"
)

var Patterns = 1

func init() {
	registry.Register(registry.Source{Files: Patterns, Outputs: shared.Outputs})
}
`

func TestRegistrations(t *testing.T) {
	got, err := Registrations(t.Context(), sources(oneSource),
		Function{Package: registry, Name: register}, files, outputs)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 {
		t.Fatalf("Registrations = %+v, want two", got)
	}

	want := []map[string]Reference{
		{
			files:   {Package: "example.com/tools/one", Name: files},
			outputs: {Package: "example.com/tools/one", Name: outputs},
		},
		{
			files:   {Package: "example.com/tools/two", Name: "Patterns"},
			outputs: {Package: "example.com/tools/shared", Name: outputs},
		},
	}
	for i, r := range got {
		if !maps.Equal(r.Fields, want[i]) {
			t.Errorf("Registrations[%d].Fields = %v, want %v", i, r.Fields, want[i])
		}
	}
}

func TestRegistrationsRefuses(t *testing.T) {
	for name, c := range map[string]struct{ source, want string }{
		"a literal value": {
			source: strings.Replace(oneSource, "Files: Files", "Files: 1", 1),
			want:   "sets Files to no package-level variable",
		},
		"an unexported variable": {
			source: strings.Replace(oneSource, "Files: Files", "Files: files", 1),
			want:   "sets Files to no package-level variable",
		},
		"a field left out": {
			source: strings.Replace(oneSource, "Files: Files, ", "", 1),
			want:   "sets no Files",
		},
		"no struct literal": {
			source: strings.Replace(oneSource,
				"&r.Source{Files: Files, Outputs: Outputs, Other: 3}", "nil", 1),
			want: "registers no struct literal",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Registrations(t.Context(), sources(c.source),
				Function{Package: registry, Name: register}, files, outputs)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Registrations = %v, want an error containing %q", err, c.want)
			}
		})
	}
}

// An optional field is read of a call that sets it, left out of one that does not, and
// refused, as any other, when it names no variable.
func TestRegistrationsWith(t *testing.T) {
	const other = "Other"

	fn := Function{Package: registry, Name: register}
	named := strings.Replace(oneSource, "Other: 3", "Other: Files", 1)

	got, err := RegistrationsWith(t.Context(), sources(named), fn, []string{files}, []string{other})
	if err != nil || len(got) != 2 {
		t.Fatalf("RegistrationsWith = %+v, %v; want two", got, err)
	}

	if ref := got[0].Fields[other]; ref != got[0].Fields[files] {
		t.Errorf("the first sets %s to %v, want the variable that Files has", other, ref)
	}

	if ref, ok := got[1].Fields[other]; ok {
		t.Errorf("the second sets %s to %v, want it left out", other, ref)
	}

	_, err = RegistrationsWith(t.Context(), sources(oneSource), fn, []string{files}, []string{other})
	if err == nil || !strings.Contains(err.Error(), "sets Other to no package-level variable") {
		t.Errorf("RegistrationsWith of a literal = %v, want it refused", err)
	}
}

func TestRegistrationsRefusesNoField(t *testing.T) {
	fn := Function{Package: registry, Name: register}
	if _, err := Registrations(t.Context(), sources(oneSource), fn); err == nil {
		t.Error("Registrations of no field succeeded")
	}
}
