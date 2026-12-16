// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// change is a generator's change to a file: the file after it, the
// generator's outputs and the other generators' that name the file, and
// whether the change is the generator's to make.
type change struct {
	name, after string
	outputs     []workspace.Output
	others      map[string][]workspace.Output
	ok          bool
}

// checkChanges checks each of changes to file, whose content before them is before.
func checkChanges(t *testing.T, file, before string, changes []change) {
	t.Helper()

	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			err := checkChange("g", file, c.outputs, c.others, before, c.after)
			if (err == nil) != c.ok {
				t.Errorf("checkChange = %v, want ok %v", err, c.ok)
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

var (
	pins = []workspace.Output{{
		Kind: workspace.Shared, Paths: workspace.YAMLFiles, Part: workspace.SourceSetters(),
	}}
	schematic = []workspace.Output{{
		Kind: workspace.Shared, Paths: workspace.YAMLFiles, Part: workspace.FileSetters("schematic.yaml"),
	}}
	format = []workspace.Output{{
		Kind: workspace.Shared, Paths: workspace.YAMLFiles, Part: workspace.Layout(),
	}}
)

// Generators that write different setters of one value each own only their
// own, and the layout's owner owns neither.
func TestSettersOfOneValue(t *testing.T) {
	before := image("aaa", "v1.14.7", "sha256:111")
	checkChanges(t, "installer.yaml", before, []change{
		{"pins moves its setter", image("aaa", "v1.14.8", "sha256:111"), pins, nil, true},
		{"pins moves the schematic's", image("bbb", "v1.14.8", "sha256:111"), pins, nil, false},
		{"schematic moves its two", image("bbb", "v1.14.7", "sha256:222"), schematic, nil, true},
		{"schematic moves the pin", image("aaa", "v1.14.8", "sha256:111"), schematic, nil, false},
		{"pins changes the key", strings.Replace(image("aaa", "v1.14.8", "sha256:111"),
			"image:", "img:", 1), pins, nil, false},
		{
			"format quotes the value", strings.Replace(strings.Replace(before,
				"image: ", `image: "`, 1), " # kpt", `" # kpt`, 1), format,
			map[string][]workspace.Output{pinsGen: pins, "schematic": schematic},
			true,
		},
		{
			"format moves a pin", image("aaa", "v1.14.8", "sha256:111"), format,
			map[string][]workspace.Output{pinsGen: pins, "schematic": schematic},
			false,
		},
	})
}

// A region's owner may change only what its markers hold, and a formatter that
// lays out the file around the region may not change what it holds.
func TestRegions(t *testing.T) {
	readme := func(intro, table string) string {
		return intro + "\n\n<!-- BEGIN checks -->\n\n" + table + "\n\n<!-- END checks -->\n\nEnd.\n"
	}
	docs := []workspace.Output{{
		Kind: workspace.Shared, Paths: []string{"**/README.md"}, Part: workspace.Regions(),
	}}
	prettier := []workspace.Output{{
		Kind: workspace.Shared, Paths: []string{"**/*.md"}, Part: workspace.Layout(),
	}}
	before := readme("Intro.", "| a |")
	checkChanges(t, "README.md", before, []change{
		{"docs writes its table", readme("Intro.", "| b |"), docs, nil, true},
		{"docs writes the intro", readme("Intro, edited.", "| a |"), docs, nil, false},
		{
			"format wraps the intro", readme("Intro\nwrapped.", "| a |"), prettier,
			map[string][]workspace.Output{docsGen: docs},
			true,
		},
		{
			"format changes the table", readme("Intro.", "| a  |"), prettier,
			map[string][]workspace.Output{docsGen: docs},
			false,
		},
	})

	if _, err := workspace.Regions().Mask("<!-- BEGIN x -->\nno end\n"); err == nil {
		t.Error("a region with no END masked")
	}
}

// A field's owner may change its value, a block of lines included, and nothing
// else; a formatter may lay it out again without changing what it holds.
func TestField(t *testing.T) {
	transformer := func(image, extra string) string {
		return `apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://github.com/siderolabs/talos.git
  annotations:
    config.kubernetes.io/function: |
      container:
        image: ` + image + `
        network: true
spec:
  paths:
  - data.version` + extra + "\n"
	}
	examples := []workspace.Output{{
		Kind: workspace.Shared, Paths: []string{"**/transformer.yaml"},
		Part: workspace.Field("metadata", "annotations", "config.kubernetes.io/function"),
	}}
	// spec.paths is a sequence whose items sit at its key's own indent.
	paths := []workspace.Output{{
		Kind: workspace.Shared, Paths: []string{"**/transformer.yaml"},
		Part: workspace.Field("spec", "paths"),
	}}
	before := transformer("ghcr.io/x@sha256:111", "")
	checkChanges(t, "transformer.yaml", before, []change{
		{"paths adds a path", transformer("ghcr.io/x@sha256:111", "\n  - data.other"), paths, nil, true},
		{"paths moves the digest", transformer("ghcr.io/x@sha256:222", ""), paths, nil, false},
		{"examples moves the digest", transformer("ghcr.io/x@sha256:222", ""), examples, nil, true},
		{
			"examples adds a path", transformer("ghcr.io/x@sha256:222", "\n  - data.other"),
			examples, nil, false,
		},
		{
			"format adds a path", transformer("ghcr.io/x@sha256:111", "\n  - data.other"),
			format,
			map[string][]workspace.Output{"examples": examples},
			true,
		},
		{
			"format moves the digest", transformer("ghcr.io/x@sha256:222", ""),
			format,
			map[string][]workspace.Output{"examples": examples},
			false,
		},
	})
}

// A formatter may not touch a file another generator writes whole.
func TestLayoutYieldsToExclusive(t *testing.T) {
	crds := []workspace.Output{{Kind: workspace.Exclusive, Paths: []string{"**/*_transformers.yaml"}}}

	err := checkChange("format", "a_transformers.yaml", format,
		map[string][]workspace.Output{"crds": crds}, "a: 1\n", "a:  1\n")
	if err == nil {
		t.Error("format changed a file crds writes whole")
	}
}

// Generators that each tidy a module may change what tidying derives, but not
// a direct requirement another owns, or a version another holds.
func TestGoModuleParts(t *testing.T) {
	b, err := os.ReadFile("testdata/port.go.mod")
	if err != nil {
		t.Fatal(err)
	}

	before := string(b)

	const (
		direct = "\tdagger.io/dagger v1.0.0-beta.31\n"
		held   = "\tgithub.com/google/uuid => github.com/google/uuid v1.6.0\n"
	)

	update := []workspace.Output{
		{Kind: workspace.Shared, Paths: []string{workspace.GoMods}, Part: workspace.GoRequires()},
		{Kind: workspace.Shared, Paths: []string{workspace.GoMods}, Part: workspace.Tidy()},
	}
	port := []workspace.Output{
		{Kind: workspace.Shared, Paths: []string{workspace.GoMods}, Part: workspace.GoReplaces()},
		{Kind: workspace.Shared, Paths: []string{workspace.GoMods}, Part: workspace.Tidy()},
	}
	others := func(name string, o []workspace.Output) map[string][]workspace.Output {
		return map[string][]workspace.Output{name: o}
	}
	moved := func(from, to string) string {
		if !strings.Contains(before, from) {
			t.Fatalf("the fixture has no %q", from)
		}

		return strings.Replace(before, from, to, 1)
	}
	checkChanges(t, "go.mod", before, []change{
		{
			"update moves a direct requirement",
			moved(direct, "\tdagger.io/dagger v1.0.0-beta.32\n"), update, others("port", port), true,
		},
		{
			"update moves a held version",
			moved(held, "\tgithub.com/google/uuid => github.com/google/uuid v1.6.1\n"),
			update, others("port", port), false,
		},
		{
			"port moves a held version",
			moved(held, "\tgithub.com/google/uuid => github.com/google/uuid v1.6.1\n"),
			port, others("update", update), true,
		},
		{
			"port moves a direct requirement",
			moved(direct, "\tdagger.io/dagger v1.0.0-beta.32\n"), port, others("update", update), false,
		},
		{
			"port tidies in a direct requirement",
			moved(direct, direct+"\tgo.opentelemetry.io/otel v1.48.0\n"), port,
			others("update", update), true,
		},
		{
			"port tidies out a direct requirement",
			moved(direct, ""), port, others("update", update), true,
		},
		{
			"port tidies an indirect requirement",
			moved("sigs.k8s.io/yaml v1.6.0 // indirect", "sigs.k8s.io/yaml v1.6.1 // indirect"),
			port, others("update", update), true,
		},
	})
}

// byConfig names the generator that writes dagger.toml in tests.
const byConfig = "config"

// config is a dagger.toml in which Config writes each module's source and each
// scope, and the rest is written by hand.
const config = `[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[modules.go-sdk.settings]
targetVersion = "v1.0.0-beta.31"

[modules.golang]
source = "modules/golang/go/cmd/golang"

[sdks.go.scopes."modules/golang/go/cmd/golang"]
is-module = true
name = "golang"
clients = [
  "./modules/spf13/cobra/cmd/generate",
  "./modules/wolfi-dev/os/cmd/wolfi",
]

[modules.transform]
source = ".dagger/modules/transform"
# pins and update follow upstream releases.
check.skip = ["pins/stale"]

# pins reads GitHub's API.
[modules.transform.settings]
githubToken = "env://GITHUB_TOKEN"
`

// The owner of a dagger.toml's module sources and scopes may add a module and
// order its clients, but not change a line written by hand, nor move one to
// another table; a formatter may lay a scope out again, but not change it.
func TestTOMLKeys(t *testing.T) {
	keys := workspace.Output{
		Kind: workspace.Shared, Paths: []string{"dagger.toml"},
		Part: workspace.TOMLKeys("modules.*.source", "sdks.go.scopes.*.*"),
	}
	owner := []workspace.Output{keys}
	edited := func(from, to string) string {
		if !strings.Contains(config, from) {
			t.Fatalf("the fixture has no %q", from)
		}

		return strings.Replace(config, from, to, 1)
	}
	added := config + `
[modules.cosign]
source = "modules/sigstore/cosign/cmd/cosign"

[sdks.go.scopes."modules/sigstore/cosign/cmd/cosign"]
is-module = true
name = "cosign"
`
	checkChanges(t, "dagger.toml", config, []change{
		{"config adds a module", added, owner, nil, true},
		{"config orders the clients", edited(`  "./modules/spf13/cobra/cmd/generate",
  "./modules/wolfi-dev/os/cmd/wolfi",`, `  "./modules/wolfi-dev/os/cmd/wolfi",
  "./modules/spf13/cobra/cmd/generate",`), owner, nil, true},
		{"config moves a source", edited(`source = ".dagger/modules/transform"`,
			`source = ".dagger/modules/other"`), owner, nil, true},
		{"config edits a setting", edited(`check.skip = ["pins/stale"]`,
			`check.skip = []`), owner, nil, false},
		{"config moves a setting to another table", edited(`check.skip = ["pins/stale"]
`, "") + `check.skip = ["pins/stale"]
`, owner, nil, false},
		{"config edits a comment", edited("# pins reads GitHub's API.",
			"# pins reads GitHub."), owner, nil, false},
		{
			"format lays out a scope", edited(`clients = [
  "./modules/spf13/cobra/cmd/generate",
  "./modules/wolfi-dev/os/cmd/wolfi",
]`, `clients = ["./modules/spf13/cobra/cmd/generate", "./modules/wolfi-dev/os/cmd/wolfi"]`),
			format,
			map[string][]workspace.Output{byConfig: owner},
			true,
		},
		{
			"format changes a scope", edited(`name = "golang"`, `name = "go"`),
			format,
			map[string][]workspace.Output{byConfig: owner},
			false,
		},
	})
}

// A cleanup may remove a file whatever else claims it, and a seed may create
// one, and neither may do anything else to it; neither owns anything a
// formatter must leave alone.
func TestCleanup(t *testing.T) {
	cleanup := []workspace.Output{{
		Kind: workspace.Shared, Paths: []string{everyFile}, Part: workspace.Cleanup(),
	}}

	seed := []workspace.Output{
		{Kind: workspace.Shared, Paths: []string{everyFile}, Part: workspace.Seed()},
	}
	for _, c := range []struct {
		name    string
		outputs []workspace.Output
		was, is bool
		ok      bool
	}{
		{"cleanup removes", cleanup, true, false, true},
		{"cleanup writes", cleanup, true, true, false},
		{"cleanup creates", cleanup, false, true, false},
		{"seed creates", seed, false, true, true},
		{"seed writes", seed, true, true, false},
		{"seed removes", seed, true, false, false},
		{"both remove", slices.Concat(seed, cleanup), true, false, true},
	} {
		if err := comesOrGoes(byConfig, "a/x.go", c.outputs, c.was, c.is); (err == nil) != c.ok {
			t.Errorf("%s: comesOrGoes = %v, want ok %v", c.name, err, c.ok)
		}
	}

	err := checkChange("format", "a.yaml", format, map[string][]workspace.Output{byConfig: cleanup},
		"a: 1\n", "a:  1\n")
	if err != nil {
		t.Errorf("a formatter yielded to a cleanup: %v", err)
	}
}

// A directory the engine lists with the files added to or removed from it is
// declared when one of them is, and not otherwise.
func TestBeyondDeclared(t *testing.T) {
	beyond := []string{"m/other/", "m/other/x.go", "m/empty/"}
	every := slices.Concat([]string{
		"m/internal/", "m/internal/dagger/", "m/internal/dagger/dagger.gen.go",
	}, beyond)
	undeclared := slices.Concat([]string{"m/internal/", "m/internal/dagger/"}, beyond)
	got := beyondDeclared(undeclared, every)

	want := beyond
	if !slices.Equal(got, want) {
		t.Errorf("beyondDeclared = %v, want %v", got, want)
	}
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

	before := source + runtime
	paths := []string{"**/env.yaml"}
	pins := []workspace.Output{{Kind: workspace.Shared, Paths: paths, Part: workspace.SourceSetters()}}
	installs := []workspace.Output{{Kind: workspace.Shared, Paths: paths, Part: workspace.PinLines()}}
	format := []workspace.Output{{Kind: workspace.Shared, Paths: paths, Part: workspace.Layout()}}
	others := map[string][]workspace.Output{"pins": pins}
	checkChanges(t, "env.yaml", before, []change{
		{"installs switches the form", release + runtime, installs, others, true},
		{
			"installs moves a pin it keeps", source + strings.Replace(runtime, "r0", "r1", 1),
			installs, others, false,
		},
		{"a formatter drops a pin", runtime, format, others, false},
	})
}
