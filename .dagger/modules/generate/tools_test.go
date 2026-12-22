// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// Every stand-in Tools reads is registered by a package this module imports,
// so the Go packages it tidies a new module with are found, not left out.
func TestToolsFilesStandInsRegistered(t *testing.T) {
	if err := discovery.Unregistered(toolsFiles.Inputs); err != nil {
		t.Error(err)
	}
}

// A module written again from its record renders as when it was first written.
func TestRecordRoundTrip(t *testing.T) {
	for _, install := range []string{
		installWolfi, installRelease, installSource, "branch", installNpm,
	} {
		for _, framework := range []string{frameworkCobra, frameworkFlag} {
			if install == installNpm && framework != frameworkFlag {
				continue
			}

			var first *tool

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

			if framework == frameworkCobra {
				first.FlagTypes = signingKeys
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
				"main.go.tmpl", flagTmpl, commandTmpl, "bindings.go.tmpl",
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

// signingKeys are flag types a Cobra CLI's record sets: a private key, by
// command, and a token in a variable, for every command.
var signingKeys = []record.FlagType{
	{Command: "sign", Name: "key", Type: record.TypeSecret},
	{
		Name: "token", Type: record.TypeSecret, Env: "WIDGET_TOKEN",
		Source: "https://example.com/widget/env",
	},
}

// A Cobra module's bindings pass the types its record sets, and a record that
// sets them for another framework, or sets one invalid, is refused.
func TestFlagTypes(t *testing.T) {
	cobra := renderable(t, frameworkCobra, false, installRelease)
	cobra.FlagTypes = signingKeys

	got, err := render("bindings.go.tmpl", cobra)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"Types: bindingsTypes,\n\t\t})",
		"var bindingsTypes = []string{\n\t\"sign --key=Secret\",\n\t\"--token=Secret:WIDGET_TOKEN\",\n}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindings.go lacks %q:\n%s", want, got)
		}
	}

	plain := renderable(t, frameworkCobra, false, installRelease)
	if got, err := render("bindings.go.tmpl", plain); err != nil || strings.Contains(got, "Types") {
		t.Errorf("bindings.go of a record setting no types = %v, mentions Types:\n%s", err, got)
	}

	for name, flags := range map[string][]record.FlagType{
		"kingpin": signingKeys,
		"invalid": {{Name: "key", Type: "secret"}},
	} {
		framework := frameworkCobra
		if name == "kingpin" {
			framework = frameworkKingpin
		}

		r := recordOf(renderable(t, framework, false, installRelease), widgetPkg, "", true)
		r.CLI.Flags = flags

		if _, err := fromRecord(r, "modules/example/widget"); err == nil {
			t.Errorf("%s: fromRecord accepted flag types %+v", name, flags)
		}
	}
}

// A module's .gitattributes names each file Tools writes, from the module's
// root, in order, and nothing else.
func TestAttributes(t *testing.T) {
	got := attributes([]string{"main.go", ".gitignore", "tool.yaml"})

	const want = "# generate/tools writes these files, from its templates and\n" +
		"# tool.yaml; its stale check fails when one drifts. Edit the templates.\n" +
		"/.gitignore " + generatedAttribute + " " + mergeAttribute + "\n" +
		"/main.go " + generatedAttribute + " " + mergeAttribute + "\n" +
		"/tool.yaml " + generatedAttribute + " " + mergeAttribute + "\n"
	if got != want {
		t.Errorf("attributes = %q, want %q", got, want)
	}
}
