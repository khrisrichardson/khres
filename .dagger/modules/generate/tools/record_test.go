// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"strings"
	"testing"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// A module written again from its record renders as when it was first written.
func TestRecordRoundTrip(t *testing.T) {
	for _, install := range []string{
		record.InstallWolfi, record.InstallRelease, record.InstallSource, "branch", record.InstallNpm,
	} {
		for _, framework := range []string{record.Cobra, record.Flag} {
			if install == record.InstallNpm && framework != record.Flag {
				continue
			}

			var first *Tool

			pkg, name := widgetPkg, ""

			switch install {
			case "branch":
				first = renderable(t, framework, framework == record.Flag, record.InstallSource)
				first.Ref, first.Branch = mainBranch, mainBranch
			case record.InstallNpm:
				// An npm CLI is no Go package, so its module is named.
				first = renderable(t, framework, true, install)
				pkg, name = ".", widget
			default:
				first = renderable(t, framework, framework == record.Flag, install)
			}

			if framework == record.Cobra {
				first.FlagTypes, first.DockerConfig = signingKeys, true
			}

			out, err := record.Marshal(RecordOf(first, pkg, name, true))
			if err != nil {
				t.Fatal(err)
			}

			r, err := record.Parse(out)
			if err != nil {
				t.Fatalf("%s/%s: %v", install, framework, err)
			}

			again, err := FromRecord(r, project, target)
			if err != nil {
				t.Fatalf("%s/%s: %v", install, framework, err)
			}

			rendersAlike(t, install+"/"+framework, first, again)
		}
	}
}

// rendersAlike checks that again, first written again from its record, renders as first does.
func rendersAlike(t *testing.T, module string, first, again *Tool) {
	t.Helper()

	for _, name := range []string{mainTmpl, flagTmpl, commandTmpl, "bindings.go.tmpl"} {
		want, werr := Render(name, first)

		got, gerr := Render(name, again)
		if werr != nil || gerr != nil || got != want {
			t.Errorf("%s: %s renders differently from its record: %v %v", module, name, werr, gerr)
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
	cobra := renderable(t, record.Cobra, false, record.InstallRelease)
	cobra.FlagTypes = signingKeys

	got, err := Render("bindings.go.tmpl", cobra)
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

	plain := renderable(t, record.Cobra, false, record.InstallRelease)
	if got, err := Render("bindings.go.tmpl", plain); err != nil || strings.Contains(got, "Types") {
		t.Errorf("bindings.go of a record setting no types = %v, mentions Types:\n%s", err, got)
	}

	for name, flags := range map[string][]record.FlagType{
		"kingpin": signingKeys,
		"invalid": {{Name: "key", Type: "secret"}},
	} {
		framework := record.Cobra
		if name == "kingpin" {
			framework = record.Kingpin
		}

		r := RecordOf(renderable(t, framework, false, record.InstallRelease), widgetPkg, "", true)
		r.CLI.Flags = flags

		if _, err := FromRecord(r, project, target); err == nil {
			t.Errorf("%s: fromRecord accepted flag types %+v", name, flags)
		}
	}
}

// A module whose record says its CLI reads a Docker configuration takes one, any
// other does not, and a record that says so of a CLI with no subcommands, whose
// module would ignore it, is refused.
func TestDockerConfig(t *testing.T) {
	cobra := renderable(t, record.Cobra, false, record.InstallWolfi)

	for _, takes := range []bool{false, true} {
		cobra.DockerConfig = takes

		got, err := Render(mainTmpl, cobra)
		if err != nil {
			t.Fatal(err)
		}

		for _, part := range []string{
			") WithDockerConfig(", `WithMountedSecret(dockerConfig+"/config.json", config)`,
			`WithEnvVariable("DOCKER_CONFIG", dockerConfig)`,
		} {
			if strings.Contains(got, part) != takes {
				t.Errorf("DockerConfig %t: main.go has %q is %t:\n%s", takes, part, !takes, got)
			}
		}
	}

	r := RecordOf(renderable(t, record.Flag, true, record.InstallWolfi), widgetPkg, "", true)
	r.CLI.DockerConfig = true

	if _, err := FromRecord(r, project, target); err == nil {
		t.Error("FromRecord accepted a Docker configuration for a CLI with no subcommands")
	}
}
