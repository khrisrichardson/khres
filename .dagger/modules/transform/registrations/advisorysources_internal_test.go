// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registrations

import (
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
)

// advisoriesTree is a workspace with the advisories registry, three sources of
// advisories, two of which name only the same variables of another package, and a
// consumer's Dagger module that applies them.
func advisoriesTree() tree.Files {
	registry := reflect.TypeFor[advisories.Source]().PkgPath()
	module := strings.TrimSuffix(registry, "/advisories")

	return tree.Files{
		"khres/pkg/go.mod": "module " + module + "\n",
		"khres/pkg/advisories/registry.go": "package advisories\n\n" +
			"func Register(any) {}\n\nfunc Raise() {}\n",
		"tools/go.mod":           "module example.com/tools\n",
		"tools/shared/shared.go": "package shared\n\nvar Files, Outputs = 1, 2\n",
		"tools/lang/lang.go": "package lang\n\nimport \"" + registry + "\"\n\n" +
			"var Files, Floors = 1, 2\n\n" +
			"func init() { advisories.Register(advisories.Source{Files: Files, Outputs: Floors}) }\n",
		"tools/distro/distro.go": "package distro\n\nimport (\n\t\"" + registry + "\"\n" +
			"\t\"example.com/tools/shared\"\n)\n\n" +
			"func init() {\n\tadvisories.Register(advisories.Source{\n" +
			"\t\tFiles: shared.Files, Outputs: shared.Outputs,\n\t})\n}\n",
		"tools/registry/registry.go": "package registry\n\nimport (\n\t\"" + registry + "\"\n" +
			"\t\"example.com/tools/shared\"\n)\n\n" +
			"func init() {\n\tadvisories.Register(advisories.Source{\n" +
			"\t\tFiles: shared.Files, Outputs: shared.Outputs,\n\t})\n}\n",
		".dagger/modules/apply/go.mod":             "module dagger/apply\n",
		".dagger/modules/apply/dagger-module.toml": "name = \"apply\"\n",
		".dagger/modules/apply/main.go": mainPackage + "\nimport \"" + registry + "\"\n\n" +
			"func floors() { advisories.Raise() }\n",
	}
}

func TestAdvisorySources(t *testing.T) {
	got, err := registrations(t.Context(), advisoriesTree())
	if err != nil {
		t.Fatal(err)
	}

	file, ok := got[".dagger/modules/apply/"+AdvisorySourcesFile]
	if !ok {
		t.Fatalf("registrations wrote %v, want the advisories file of the module that applies them", got)
	}

	for _, want := range []string{
		"\t_ \"example.com/tools/distro\"\n",
		"\t_ \"example.com/tools/registry\"\n",
		"\t\"example.com/tools/lang\"\n",
		"\t\"example.com/tools/shared\"\n",
		"var advisorySourceFiles = slices.Concat(shared.Files, lang.Files)\n",
		"var advisorySourceOutputs = slices.Concat(shared.Outputs, lang.Floors)\n",
		"var advisorySourceLocks []string\n",
	} {
		if !strings.Contains(file, want) {
			t.Errorf("the advisories file lacks %q:\n%s", want, file)
		}
	}
}

// The lock files of the one source that has any are joined, and its package is imported by
// name for them.
func TestAdvisorySourcesLocks(t *testing.T) {
	files := advisoriesTree()

	const distro = "tools/distro/distro.go"

	files[distro] = strings.Replace(files[distro], "Outputs: shared.Outputs,",
		"Outputs: shared.Outputs, Locks: Locks,", 1) + "\nvar Locks = 3\n"

	got, err := registrations(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	file := got[".dagger/modules/apply/"+AdvisorySourcesFile]
	for _, want := range []string{
		"\t\"example.com/tools/distro\"\n", "var advisorySourceLocks = slices.Concat(distro.Locks)\n",
	} {
		if !strings.Contains(file, want) {
			t.Errorf("the advisories file lacks %q:\n%s", want, file)
		}
	}
}

func TestAdvisorySourcesRefusesALiteral(t *testing.T) {
	files := advisoriesTree()

	const lang = "tools/lang/lang.go"

	files[lang] = strings.Replace(files[lang], "Outputs: Floors", "Outputs: 2", 1)

	_, err := registrations(t.Context(), files)
	if err == nil || !strings.Contains(err.Error(), "Outputs") {
		t.Errorf("registrations = %v, want a refusal naming the field", err)
	}
}
