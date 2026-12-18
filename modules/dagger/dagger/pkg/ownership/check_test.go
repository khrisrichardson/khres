// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
)

// change is a generator's change to a file: the file after it, the
// generator's outputs and the other generators' that name the file, and
// whether the change is the generator's to make.
type change struct {
	name, after string
	outputs     []declaration.Output
	others      map[string][]declaration.Output
	ok          bool
}

// checkChanges checks each of changes to file, whose content before them is before.
func checkChanges(t *testing.T, file, before string, changes []change) {
	t.Helper()

	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			err := checkChange("g", file, c.outputs, c.others, before, c.after, every)
			if (err == nil) != c.ok {
				t.Errorf("checkChange = %v, want ok %v", err, c.ok)
			}
		})
	}
}

// format lays out the workspace's YAML files.
var format = []declaration.Output{{
	Kind: declaration.Shared, Paths: declaration.YAMLFiles, Part: declaration.Layout(),
}}

// A region's owner may change only what its markers hold, and a formatter that
// lays out the file around the region may not change what it holds.
func TestRegions(t *testing.T) {
	readme := func(intro, table string) string {
		return intro + "\n\n<!-- BEGIN checks -->\n\n" + table + "\n\n<!-- END checks -->\n\nEnd.\n"
	}
	docs := []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/README.md"}, Part: declaration.Regions(),
	}}
	prettier := []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/*.md"}, Part: declaration.Layout(),
	}}
	before := readme("Intro.", "| a |")
	checkChanges(t, "README.md", before, []change{
		{"docs writes its table", readme("Intro.", "| b |"), docs, nil, true},
		{"docs writes the intro", readme("Intro, edited.", "| a |"), docs, nil, false},
		{
			"format wraps the intro", readme("Intro\nwrapped.", "| a |"), prettier,
			map[string][]declaration.Output{docsGen: docs},
			true,
		},
		{
			"format changes the table", readme("Intro.", "| a  |"), prettier,
			map[string][]declaration.Output{docsGen: docs},
			false,
		},
	})

	if _, err := declaration.Regions().Mask("<!-- BEGIN x -->\nno end\n"); err == nil {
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
	examples := []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/transformer.yaml"},
		Part: declaration.Field("metadata", "annotations", "config.kubernetes.io/function"),
	}}
	// spec.paths is a sequence whose items sit at its key's own indent.
	paths := []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/transformer.yaml"},
		Part: declaration.Field("spec", "paths"),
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
			map[string][]declaration.Output{"examples": examples},
			true,
		},
		{
			"format moves the digest", transformer("ghcr.io/x@sha256:222", ""),
			format,
			map[string][]declaration.Output{"examples": examples},
			false,
		},
	})
}

// A formatter may not touch a file another generator writes whole.
func TestLayoutYieldsToExclusive(t *testing.T) {
	crds := []declaration.Output{
		{Kind: declaration.Exclusive, Paths: []string{"**/*_transformers.yaml"}},
	}

	err := checkChange("format", "a_transformers.yaml", format,
		map[string][]declaration.Output{"crds": crds}, "a: 1\n", "a:  1\n", every)
	if err == nil {
		t.Error("format changed a file crds writes whole")
	}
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
	keys := declaration.Output{
		Kind: declaration.Shared, Paths: []string{"dagger.toml"},
		Part: declaration.TOMLKeys("modules.*.source", "sdks.go.scopes.*.*"),
	}
	owner := []declaration.Output{keys}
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
			map[string][]declaration.Output{byConfig: owner},
			true,
		},
		{
			"format changes a scope", edited(`name = "golang"`, `name = "go"`),
			format,
			map[string][]declaration.Output{byConfig: owner},
			false,
		},
	})
}

// A cleanup may remove a file whatever else claims it, and a seed may create
// one, and neither may do anything else to it; neither owns anything a
// formatter must leave alone.
func TestCleanup(t *testing.T) {
	cleanup := []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{everyFile}, Part: declaration.Cleanup(),
	}}

	seed := []declaration.Output{
		{Kind: declaration.Shared, Paths: []string{everyFile}, Part: declaration.Seed()},
	}
	for _, c := range []struct {
		name    string
		outputs []declaration.Output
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

	err := checkChange("format", "a.yaml", format, map[string][]declaration.Output{byConfig: cleanup},
		"a: 1\n", "a:  1\n", every)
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
