// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// change is a generator's change to a file: the file after it, the
// generator's outputs and the other generators' that name the file, and
// whether the change is the generator's to make.
type change struct {
	name, after string
	outputs     []model.Output
	others      map[string][]model.Output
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
var format = []model.Output{{
	Kind: model.Shared, Paths: model.YAMLFiles, Part: model.Layout(),
}}

// A region's owner may change only what its markers hold, and a formatter that
// lays out the file around the region may not change what it holds.
func TestRegions(t *testing.T) {
	readme := func(intro, table string) string {
		return intro + "\n\n<!-- BEGIN checks -->\n\n" + table + "\n\n<!-- END checks -->\n\nEnd.\n"
	}
	docs := []model.Output{{
		Kind: model.Shared, Paths: []string{"**/README.md"}, Part: model.Regions(),
	}}
	prettier := []model.Output{{
		Kind: model.Shared, Paths: []string{"**/*.md"}, Part: model.Layout(),
	}}
	before := readme("Intro.", "| a |")
	checkChanges(t, "README.md", before, []change{
		{"docs writes its table", readme("Intro.", "| b |"), docs, nil, true},
		{"docs writes the intro", readme("Intro, edited.", "| a |"), docs, nil, false},
		{
			"format wraps the intro", readme("Intro\nwrapped.", "| a |"), prettier,
			map[string][]model.Output{docsGen: docs},
			true,
		},
		{
			"format changes the table", readme("Intro.", "| a  |"), prettier,
			map[string][]model.Output{docsGen: docs},
			false,
		},
	})

	if _, err := model.Regions().Mask("<!-- BEGIN x -->\nno end\n"); err == nil {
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
	examples := []model.Output{{
		Kind: model.Shared, Paths: []string{"**/transformer.yaml"},
		Part: model.Field("metadata", "annotations", "config.kubernetes.io/function"),
	}}
	// spec.paths is a sequence whose items sit at its key's own indent.
	paths := []model.Output{{
		Kind: model.Shared, Paths: []string{"**/transformer.yaml"},
		Part: model.Field("spec", "paths"),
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
			map[string][]model.Output{"examples": examples},
			true,
		},
		{
			"format moves the digest", transformer("ghcr.io/x@sha256:222", ""),
			format,
			map[string][]model.Output{"examples": examples},
			false,
		},
	})
}

// A comment is in a field's value when a line of the value follows it, wherever on its
// line it is, so the field's owner may change that line, and the comment. One that only
// the next key follows is not.
func TestFieldAroundComments(t *testing.T) {
	const before = "rules:\n# one\n- 1\n# two\n- 2\n# next\nnext: 3\n"

	rules := []model.Output{{
		Kind: model.Shared, Paths: []string{ownedYAML}, Part: model.Field("rules"),
	}}
	edited := func(from, to string) string { return strings.Replace(before, from, to, 1) }

	checkChanges(t, ownedYAML, before, []change{
		{"rules changes an item", edited("- 2", "- 4"), rules, nil, true},
		{"rules drops an item with its comment", edited("# one\n- 1\n", ""), rules, nil, true},
		{"rules drops the last item with its comment", edited("# two\n- 2\n", ""), rules, nil, true},
		{"rules drops every item", edited("\n# one\n- 1\n# two\n- 2\n", " []\n"), rules, nil, true},
		{"rules changes the next key's comment", edited("# next", "# last"), rules, nil, false},
		{"rules drops the next key's comment", edited("# next\n", ""), rules, nil, false},
		{"rules changes the next key", edited("next: 3", "next: 4"), rules, nil, false},
	})
}

// A comment after the last line of a field that is the file's last is not the field's.
func TestFieldAboveLastComment(t *testing.T) {
	const before = "rules:\n- 1\n# two\n- 2\n# end\n"

	rules := []model.Output{{
		Kind: model.Shared, Paths: []string{ownedYAML}, Part: model.Field("rules"),
	}}

	checkChanges(t, ownedYAML, before, []change{
		{"rules drops the last item", "rules:\n- 1\n# end\n", rules, nil, true},
		{"rules drops the last comment", "rules:\n- 1\n# two\n- 2\n", rules, nil, false},
	})
}

// A formatter may not touch a file another generator writes whole.
func TestLayoutYieldsToExclusive(t *testing.T) {
	crds := []model.Output{
		{Kind: model.Exclusive, Paths: []string{"**/*_transformers.yaml"}},
	}

	err := checkChange("format", "a_transformers.yaml", format,
		map[string][]model.Output{"crds": crds}, "a: 1\n", "a:  1\n", every)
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
	keys := model.Output{
		Kind: model.Shared, Paths: []string{"dagger.toml"},
		Part: model.TOMLKeys("modules.*.source", "sdks.go.scopes.*.*"),
	}
	owner := []model.Output{keys}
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
			map[string][]model.Output{byConfig: owner},
			true,
		},
		{
			"format changes a scope", edited(`name = "golang"`, `name = "go"`),
			format,
			map[string][]model.Output{byConfig: owner},
			false,
		},
	})
}

// A comment after a table's header is not its keys' owner's, as one above it is not:
// the owner may write its keys, and may not touch the comment, nor drop the table with it.
func TestTOMLHeaderComment(t *testing.T) {
	const above = "[t]\nx = 1\n\n"

	for _, header := range []string{"[a]", "[[a]]"} {
		was := above + header + " # why\nb = 1\n"
		owner := []model.Output{{
			Kind: model.Shared, Paths: []string{"a.toml"}, Part: model.TOMLKeys("a.b"),
		}}

		checkChanges(t, "a.toml", was, []change{
			{header + " writes its key", above + header + " # why\nb = 2\n", owner, nil, true},
			{header + " drops its key", above + header + " # why\n", owner, nil, true},
			{header + " drops the comment", above + header + "\nb = 1\n", owner, nil, false},
			{header + " changes the comment", above + header + " # how\nb = 1\n", owner, nil, false},
			{header + " drops the table", above, owner, nil, false},
			{header + " moves the table", header + " # why\nb = 1\n" + above, owner, nil, false},
		})

		checkChanges(t, "a.toml", above+header+"\nb = 1\n", []change{
			{header + " adds a comment", was, owner, nil, false},
			{header + " drops a table with none", above, owner, nil, true},
		})
	}
}

// A cleanup may remove a file whatever else claims it, and a seed may create
// one, and neither may do anything else to it; neither owns anything a
// formatter must leave alone.
func TestCleanup(t *testing.T) {
	cleanup := []model.Output{{
		Kind: model.Shared, Paths: []string{everyFile}, Part: model.Cleanup(),
	}}

	seed := []model.Output{
		{Kind: model.Shared, Paths: []string{everyFile}, Part: model.Seed()},
	}
	for _, c := range []struct {
		name    string
		outputs []model.Output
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

	err := checkChange("format", "a.yaml", format, map[string][]model.Output{byConfig: cleanup},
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
