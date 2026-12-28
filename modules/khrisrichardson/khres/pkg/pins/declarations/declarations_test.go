// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package declarations_test holds the pins' parts to what their generators
// declare. It lives apart from the pins package because it rests on the
// engine's ownership package: Go tidies a module with the tests of the packages
// it imports, so a test of the pins package would bring ownership into every
// module that imports it.
package declarations_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// The generators the tests hold to what they declare, each by its name.
const (
	pinsGenerator      = "pins"
	schematicGenerator = "schematic"
	formatGenerator    = "format"
	installsGenerator  = "installs"
	engineGenerator    = "engine"
	otherGenerator     = "other"
	renderGenerator    = "render"
)

// shared declares an output of part in the files paths match.
func shared(paths []string, part declaration.Part) model.Files {
	return model.Files{Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: paths, Part: part,
	}}}
}

// change is a change a generator makes to a file, and whether it may make it.
type change struct {
	name, generator, after string
	ok                     bool
}

// checkChanges checks each of changes, by declarations, to file, whose
// content before them is before.
func checkChanges(
	t *testing.T, declarations ownership.Declarations, file, before string, changes []change,
) {
	t.Helper()

	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			cs := tree.Diff{From: tree.Files{file: before}, To: tree.Files{file: c.after}}

			err := declarations.Check(t.Context(), c.generator, cs)
			if (err == nil) != c.ok {
				t.Errorf("Check = %v, want ok %v", err, c.ok)
			}
		})
	}
}

// installer is one value that three setters write: two the schematic's
// generator derives from schematic.yaml, and one a pin transformer resolves.
const installer = "spec:\n  image: factory.talos.dev/metal-installer/%s:%s@%s # kpt-set: " +
	"factory.talos.dev/metal-installer/${schematic.yaml}:" +
	"${https://github.com/siderolabs/talos.git}@${schematic.yaml@digest}\n"

// image returns installer with the values of its three setters.
func image(schematic, talos, digest string) string {
	return fmt.Sprintf(installer, schematic, talos, digest)
}

// Generators that write different setters of one value each own only their
// own, and the layout's owner owns neither.
func TestSettersOfOneValue(t *testing.T) {
	declarations := ownership.Declarations{
		pinsGenerator:      shared(declaration.YAMLFiles, pins.SourceSetters()),
		schematicGenerator: shared(declaration.YAMLFiles, pins.FileSetters("schematic.yaml")),
		formatGenerator:    shared(declaration.YAMLFiles, declaration.Layout()),
	}
	before := image("aaa", "v1.14.7", "sha256:111")
	checkChanges(t, declarations, "installer.yaml", before, []change{
		{"pins moves its setter", pinsGenerator, image("aaa", "v1.14.8", "sha256:111"), true},
		{"pins moves the schematic's", pinsGenerator, image("bbb", "v1.14.8", "sha256:111"), false},
		{
			"schematic moves its two", schematicGenerator,
			image("bbb", "v1.14.7", "sha256:222"), true,
		},
		{
			"schematic moves the pin", schematicGenerator,
			image("aaa", "v1.14.8", "sha256:111"), false,
		},
		{"pins changes the key", pinsGenerator, strings.Replace(image("aaa", "v1.14.8", "sha256:111"),
			"image:", "img:", 1), false},
		{
			"format quotes the value", formatGenerator, strings.Replace(strings.Replace(before,
				"image: ", `image: "`, 1), " # kpt", `" # kpt`, 1), true,
		},
		{"format moves a pin", formatGenerator, image("aaa", "v1.14.8", "sha256:111"), false},
	})
}

// A generator that chooses which pins an env.yaml holds may add a pin or drop
// one, with its comment, but not move one it keeps; a formatter may do
// neither.
func TestPinLines(t *testing.T) {
	const (
		source = "# Built from source: why.\n" +
			"GITHUB_COM_EXAMPLE_WIDGET_GIT: v1.0.0@sha1:0123 # kpt-set: " +
			"${https://github.com/example/widget.git}@sha1:" +
			"${https://github.com/example/widget.git?ref/hash/string}\n"
		runtime = "GIT: 2.52.0-r0 # kpt-set: ${apk://wolfi/git}\n"
		release = "GITHUB_COM_EXAMPLE_WIDGET_WIDGET_LINUX_AMD64: v1.0.0@sha256:4567 # kpt-set: " +
			"${https://github.com/example/widget/releases/latest/download/widget-linux-amd64}\n"
	)

	paths := []string{"**/env.yaml"}
	declarations := ownership.Declarations{
		pinsGenerator:     shared(paths, pins.SourceSetters()),
		installsGenerator: shared(paths, pins.PinLines()),
		formatGenerator:   shared(paths, declaration.Layout()),
	}
	before := source + runtime
	checkChanges(t, declarations, "env.yaml", before, []change{
		{"installs switches the form", installsGenerator, release + runtime, true},
		{
			"installs moves a pin it keeps", installsGenerator,
			source + strings.Replace(runtime, "r0", "r1", 1), false,
		},
		{"a formatter drops a pin", formatGenerator, runtime, false},
	})
}

// The same generator chooses which pins a pinned.go holds, as it does an env.yaml's,
// whose values are the pin transformers' too.
func TestPinLinesInGo(t *testing.T) {
	const (
		head   = "package main\n\nconst (\n"
		source = "\t// Built from source: why.\n" +
			"\twidgetPin = \"v1.0.0@sha1:0123456789abcdef0123456789abcdef01234567\"" +
			" // pin: pkg:github/example/widget\n"
		runtime = "\tgitPin = \"2.52.0-r0\" // pin: pkg:apk/wolfi/git\n"
		wolfi   = "\twidgetPin = \"1.0.0-r0\" // pin: pkg:apk/wolfi/widget\n"
	)

	paths := []string{"**/pinned.go"}
	declarations := ownership.Declarations{
		pinsGenerator:     shared(paths, pins.GoPins()),
		installsGenerator: shared(paths, pins.PinLines()),
	}
	checkChanges(t, declarations, "a/pinned.go", head+source+runtime+")\n", []change{
		{"installs switches the form", installsGenerator, head + wolfi + runtime + ")\n", true},
		{
			"installs moves a pin it keeps", installsGenerator,
			head + source + strings.Replace(runtime, "r0", "r1", 1) + ")\n", false,
		},
		{
			"a transformer moves a pin", pinsGenerator,
			head + source + strings.Replace(runtime, "r0", "r1", 1) + ")\n", true,
		},
		{"a transformer drops a pin", pinsGenerator, head + runtime + ")\n", false},
	})
}

// Setters conflict when two generators own the same one, and not when they
// own different setters of a file, of either kind; a part of the setters
// conflicts with a write of the whole file.
func TestSettersConflict(t *testing.T) {
	const file = "a.yaml"

	source := tree.Files{
		file: "image: ghcr.io/a:v1 # kpt-set: ghcr.io/a:${https://github.com/a/a.git}\n" +
			"engine: v2 # kpt-set: ${dagger.toml}\n",
	}
	paths := []string{file}
	sources := shared(paths, pins.SourceSetters())
	engine := shared(paths, pins.FileSetters(declaration.Config))
	whole := model.Files{
		Outputs: []declaration.Output{{Kind: declaration.Exclusive, Paths: paths}},
	}

	for _, tc := range []struct {
		name         string
		declarations ownership.Declarations
		want         string
	}{
		{
			"disjoint setters",
			ownership.Declarations{pinsGenerator: sources, engineGenerator: engine},
			"",
		},
		{
			"the same setter",
			ownership.Declarations{pinsGenerator: sources, otherGenerator: sources},
			"other and pins both own the setter https://github.com/a/a.git of a.yaml, at line 1",
		},
		{
			"whole and part",
			ownership.Declarations{engineGenerator: engine, renderGenerator: whole},
			"render writes a.yaml whole, and engine claims FileSetters(dagger.toml) of it",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, found, err := tc.declarations.Conflicts(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}

			messages := make([]string, 0, len(found))
			for _, c := range found {
				messages = append(messages, c.Message)
			}

			if got := strings.Join(messages, "\n"); got != tc.want {
				t.Errorf("Conflicts = %q, want %q", got, tc.want)
			}
		})
	}
}
