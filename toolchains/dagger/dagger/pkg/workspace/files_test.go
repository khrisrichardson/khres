// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// change is a generator's change to a file: the file after it, the
// generator's outputs and the other generators' that name the file, and
// whether the change is the generator's to make.
type change struct {
	name, after string
	outputs     []Output
	others      map[string][]Output
	ok          bool
}

// checkChanges checks each of changes to file, which is before before it.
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
	pins      = []Output{{Kind: Shared, Paths: YAMLFiles, Part: SourceSetters()}}
	schematic = []Output{{Kind: Shared, Paths: YAMLFiles, Part: FileSetters("schematic.yaml")}}
	format    = []Output{{Kind: Shared, Paths: YAMLFiles, Part: Layout()}}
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
			map[string][]Output{pinsGen: pins, "schematic": schematic},
			true,
		},
		{
			"format moves a pin", image("aaa", "v1.14.8", "sha256:111"), format,
			map[string][]Output{pinsGen: pins, "schematic": schematic},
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
	docs := []Output{{Kind: Shared, Paths: []string{"**/README.md"}, Part: Regions()}}
	prettier := []Output{{Kind: Shared, Paths: []string{"**/*.md"}, Part: Layout()}}
	before := readme("Intro.", "| a |")
	checkChanges(t, "README.md", before, []change{
		{"docs writes its table", readme("Intro.", "| b |"), docs, nil, true},
		{"docs writes the intro", readme("Intro, edited.", "| a |"), docs, nil, false},
		{
			"format wraps the intro", readme("Intro\nwrapped.", "| a |"), prettier,
			map[string][]Output{docsGen: docs},
			true,
		},
		{
			"format changes the table", readme("Intro.", "| a  |"), prettier,
			map[string][]Output{docsGen: docs},
			false,
		},
	})
	if _, err := Regions().mask("<!-- BEGIN x -->\nno end\n"); err == nil {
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
	examples := []Output{{
		Kind: Shared, Paths: []string{"**/transformer.yaml"},
		Part: Field("metadata", "annotations", "config.kubernetes.io/function"),
	}}
	before := transformer("ghcr.io/x@sha256:111", "")
	checkChanges(t, "transformer.yaml", before, []change{
		{"examples moves the digest", transformer("ghcr.io/x@sha256:222", ""), examples, nil, true},
		{
			"examples adds a path", transformer("ghcr.io/x@sha256:222", "\n  - data.other"),
			examples, nil, false,
		},
		{
			"format adds a path", transformer("ghcr.io/x@sha256:111", "\n  - data.other"),
			format,
			map[string][]Output{"examples": examples},
			true,
		},
		{
			"format moves the digest", transformer("ghcr.io/x@sha256:222", ""),
			format,
			map[string][]Output{"examples": examples},
			false,
		},
	})
}

// A formatter may not touch a file another generator writes whole.
func TestLayoutYieldsToExclusive(t *testing.T) {
	crds := []Output{{Kind: Exclusive, Paths: []string{"**/*_transformers.yaml"}}}
	err := checkChange("format", "a_transformers.yaml", format,
		map[string][]Output{"crds": crds}, "a: 1\n", "a:  1\n")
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
	update := []Output{
		{Kind: Shared, Paths: []string{GoMods}, Part: GoRequires()},
		{Kind: Shared, Paths: []string{GoMods}, Part: Tidy()},
	}
	port := []Output{
		{Kind: Shared, Paths: []string{GoMods}, Part: GoReplaces()},
		{Kind: Shared, Paths: []string{GoMods}, Part: Tidy()},
	}
	others := func(name string, o []Output) map[string][]Output { return map[string][]Output{name: o} }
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
source = "toolchains/golang/go/cmd/golang"

[sdks.go.scopes."toolchains/golang/go/cmd/golang"]
is-module = true
name = "golang"
clients = [
  "./toolchains/spf13/cobra/cmd/generate",
  "./toolchains/wolfi-dev/os/cmd/wolfi",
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
	keys := Output{
		Kind: Shared, Paths: []string{"dagger.toml"},
		Part: TOMLKeys("modules.*.source", "sdks.go.scopes.*.*"),
	}
	owner := []Output{keys}
	edited := func(from, to string) string {
		if !strings.Contains(config, from) {
			t.Fatalf("the fixture has no %q", from)
		}
		return strings.Replace(config, from, to, 1)
	}
	added := config + `
[modules.cosign]
source = "toolchains/sigstore/cosign/cmd/cosign"

[sdks.go.scopes."toolchains/sigstore/cosign/cmd/cosign"]
is-module = true
name = "cosign"
`
	checkChanges(t, "dagger.toml", config, []change{
		{"config adds a module", added, owner, nil, true},
		{"config orders the clients", edited(`  "./toolchains/spf13/cobra/cmd/generate",
  "./toolchains/wolfi-dev/os/cmd/wolfi",`, `  "./toolchains/wolfi-dev/os/cmd/wolfi",
  "./toolchains/spf13/cobra/cmd/generate",`), owner, nil, true},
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
  "./toolchains/spf13/cobra/cmd/generate",
  "./toolchains/wolfi-dev/os/cmd/wolfi",
]`, `clients = ["./toolchains/spf13/cobra/cmd/generate", "./toolchains/wolfi-dev/os/cmd/wolfi"]`),
			format,
			map[string][]Output{byConfig: owner},
			true,
		},
		{
			"format changes a scope", edited(`name = "golang"`, `name = "go"`),
			format,
			map[string][]Output{byConfig: owner},
			false,
		},
	})
}

// A cleanup may remove a file whatever else claims it, and a seed may create
// one, and neither may do anything else to it; neither owns anything a
// formatter must leave alone.
func TestCleanup(t *testing.T) {
	cleanup := []Output{{Kind: Shared, Paths: []string{"**"}, Part: Cleanup()}}
	seed := []Output{{Kind: Shared, Paths: []string{"**"}, Part: Seed()}}
	for _, c := range []struct {
		name    string
		outputs []Output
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
	err := checkChange("format", "a.yaml", format, map[string][]Output{byConfig: cleanup},
		"a: 1\n", "a:  1\n")
	if err != nil {
		t.Errorf("a formatter yielded to a cleanup: %v", err)
	}
}

// A module's own outputs are named in its directory, which InDir gives them,
// and are the only files its module writers write.
func TestInModule(t *testing.T) {
	lock := Files{Writes: []Output{{
		Kind: Exclusive, InModule: true, Paths: []string{"package.json", "package-lock.json"},
	}}}
	if !lock.writesInModule("package-lock.json") || lock.writesInModule("main.go") {
		t.Error("writesInModule does not follow the declared outputs")
	}
	placed := lock.InDir("toolchains/npm/cli/cmd/npm")
	want := []string{
		"toolchains/npm/cli/cmd/npm/package.json", "toolchains/npm/cli/cmd/npm/package-lock.json",
	}
	if o := placed.Writes[0]; o.InModule || !slices.Equal(o.Paths, want) {
		t.Errorf("InDir = %+v, want %v", o, want)
	}
	if lock.Writes[0].Paths[0] != "package.json" {
		t.Error("InDir changed the Files it was given")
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
