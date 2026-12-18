// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	record "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/cli"
)

// A module written again from its record renders as when it was first written.
func TestRecordRoundTrip(t *testing.T) {
	for _, install := range []string{
		installWolfi, installRelease, installSource, "branch", installNpm,
	} {
		for _, framework := range []string{frameworkCobra, frameworkFlag} {
			if install == installNpm && framework != frameworkFlag {
				continue
			}

			var first *toolchain

			pkg, name := widgetPkg, ""

			switch install {
			case "branch":
				first = renderable(t, framework, framework == frameworkFlag, installSource)
				first.Ref, first.Branch = mainBranch, mainBranch
			case installNpm:
				// An npm CLI is no Go package, so its module is named.
				first = renderable(t, framework, true, install)
				pkg, name = ".", widget
			default:
				first = renderable(t, framework, framework == frameworkFlag, install)
			}

			out, err := record.Marshal(recordOf(first, pkg, name, true))
			if err != nil {
				t.Fatal(err)
			}

			r, err := record.Parse(out)
			if err != nil {
				t.Fatalf("%s/%s: %v", install, framework, err)
			}

			again, err := fromRecord(r, "modules/example/widget")
			if err != nil {
				t.Fatalf("%s/%s: %v", install, framework, err)
			}

			for _, name := range []string{
				"main.go.tmpl", flagTmpl, "command.go.tmpl", "bindings.go.tmpl",
			} {
				want, werr := render(name, first)

				got, gerr := render(name, again)
				if werr != nil || gerr != nil || got != want {
					t.Errorf("%s/%s: %s renders differently from its record: %v %v",
						install, framework, name, werr, gerr)
				}
			}
		}
	}
}

// A module's .gitattributes names each file Toolchains writes, from the module's
// root, in order, and nothing else.
func TestAttributes(t *testing.T) {
	got := attributes([]string{"main.go", ".gitignore", "toolchain.yaml"})

	const want = "# dagger-generate/toolchains writes these files, from its templates and\n" +
		"# toolchain.yaml; its stale check fails when one drifts. Edit the templates.\n" +
		"/.gitignore " + generatedAttribute + " " + mergeAttribute + "\n" +
		"/main.go " + generatedAttribute + " " + mergeAttribute + "\n" +
		"/toolchain.yaml " + generatedAttribute + " " + mergeAttribute + "\n"
	if got != want {
		t.Errorf("attributes = %q, want %q", got, want)
	}
}
