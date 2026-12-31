// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks/host"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	oldSHA = "0000000000000000000000000000000000000000000000000000000000000000"
	newSHA = "1111111111111111111111111111111111111111111111111111111111111111"

	// engineComments and cliComments are the comments of the engine and the CLI
	// in engineWorkflow.
	engineComments = " # pin: pkg:oci/engine?repository_url=registry.dagger.io/engine" +
		" # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}"
	cliMarker  = " # pin: pkg:github/dagger/dagger?file_name=dagger_v*_linux_amd64.tar.gz"
	cliComment = " # kpt-set: ${dagger.toml}@${dagger.toml@linux/amd64}"

	engineLine = "        engine: registry.dagger.io/engine:v0.1.0@sha256:" + oldSHA +
		engineComments + "\n"
	cliLine = "        cli: v0.1.0@sha256:" + oldSHA + cliMarker + cliComment + "\n"
)

const engineWorkflow = `name: check
jobs:
  check:
    steps:
    - uses: actions/checkout@abc # kpt-set: actions/checkout@${checkout}
      with:
        cli: keep-me
    - uses: ./.github/actions/dagger
      with:
        # The CLI matches the engine.
` + cliLine + engineLine + `    - run: dagger check
`

// The release and the files of the tests' workspaces.
const (
	newVersion = "v1.0.0-beta.30"
	// config is a dagger.toml that targets newVersion.
	config = "[sdks.go]\nmodule = \"go-sdk\"\n" +
		"[modules.go-sdk.settings]\ntargetVersion = \"" + newVersion + "\"\n"
	workflow = ".github/workflows/check.yaml"
)

// newRelease returns the values of a release's setters, as Release does.
func newRelease(_ context.Context, version string) (map[string]string, error) {
	return map[string]string{
		versionSetter: version, digestSetter: "sha256:" + newSHA,
		cliSetter + "linux/amd64": "sha256:" + newSHA, cliSetter + "linux/arm64": "sha256:" + newSHA,
	}, nil
}

// Edits writes each file whose setters name dagger.toml, wherever it is, and
// each workflow, whether it runs the Dagger action or not, and no other.
func TestEdits(t *testing.T) {
	const (
		env   = "a/env.yaml"
		other = "name: other\njobs: {}\n"
	)

	moved := strings.NewReplacer("v0.1.0@sha256:"+oldSHA, newVersion+"@sha256:"+newSHA)
	cli := strings.TrimSpace(cliLine) + "\n"

	edits, err := Edits(t.Context(), tree.Files{
		model.Config: config, workflow: engineWorkflow, env: cli,
		".github/workflows/other.yml": other,
		"b/env.yaml": "GIT: 2.52.0-r0 " +
			"# kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
	}, newRelease)
	if err != nil {
		t.Fatal(err)
	}

	want := tree.Edits{
		tree.Write(workflow, moved.Replace(engineWorkflow)),
		tree.Write(".github/workflows/other.yml", other),
		tree.Write(env, moved.Replace(cli)),
	}
	if !slices.Equal(edits, want) {
		t.Errorf("Edits = %v, want %v", edits, want)
	}
}

// Edits fails with no dagger.toml, on one that targets no release, on a release
// it cannot read, and on a workflow that runs the Dagger action without its
// pins, which it names.
func TestEditsFails(t *testing.T) {
	unread := errors.New("no such release")

	for name, c := range map[string]struct {
		files   tree.Files
		release error
		want    string
	}{
		"no dagger.toml": {tree.Files{workflow: engineWorkflow}, nil, "read dagger.toml"},
		"no target":      {tree.Files{model.Config: ""}, nil, "targetVersion"},
		"no release":     {tree.Files{model.Config: config}, unread, unread.Error()},
		"no engine": {
			tree.Files{
				model.Config: config, workflow: strings.Replace(engineWorkflow, engineLine, "", 1),
			},
			nil, workflow + ": line 8: ./.github/actions/dagger needs with.engine",
		},
	} {
		release := newRelease
		if c.release != nil {
			release = func(context.Context, string) (map[string]string, error) { return nil, c.release }
		}

		edits, err := Edits(t.Context(), c.files, release)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Edits = %v, %v, want an error that says %q", name, edits, err, c.want)
		}
	}
}

func TestPinEngine(t *testing.T) {
	const file = workflow

	values, err := newRelease(t.Context(), newVersion)
	if err != nil {
		t.Fatal(err)
	}

	got, err := pinEngine(file, engineWorkflow, values)
	if err != nil {
		t.Fatal(err)
	}

	want := strings.ReplaceAll(engineWorkflow, "v0.1.0@sha256:"+oldSHA,
		newVersion+"@sha256:"+newSHA)
	if got != want {
		t.Errorf("pinEngine =\n%s\nwant\n%s", got, want)
	}

	for name, bad := range map[string]struct{ old, now, want string }{
		"no engine":                {engineLine, "", "needs with.engine"},
		"no CLI":                   {cliLine, "", "needs with.cli"},
		"an engine with no setter": {engineComments, "", "with.engine has the setter"},
		"a CLI with no setter":     {cliMarker + cliComment, "", "with.cli has the setter"},
		"a value its setter does not match": {
			"engine: registry.dagger.io", "engine: elsewhere.example", "its purl names",
		},
		"no engine marker": {
			" # pin: pkg:oci/engine?repository_url=registry.dagger.io/engine", "",
			"want # pin: pkg:oci/engine?repository_url=registry.dagger.io/engine",
		},
		"no marker":                        {cliMarker, "", `names "": want # pin: pkg:github/dagger`},
		"another platform's marker":        {"linux_amd64", "linux_arm64", "linux_amd64.tar.gz"},
		"another platform's setter":        {"linux/amd64", "linux/arm64", "linux_arm64.tar.gz"},
		"a release with no digest":         {"@${dagger.toml@linux/amd64}", "", "is written as"},
		"a platform with no pinned digest": {"linux/amd64", "plan9/amd64", "is written as"},
	} {
		contents := strings.Replace(engineWorkflow, bad.old, bad.now, 1)

		if _, err := pinEngine(file, contents, values); err == nil ||
			!strings.Contains(err.Error(), bad.want) {
			t.Errorf("%s: pinEngine = %v, want an error that says %q", name, err, bad.want)
		}
	}

	// Both name one package, but not the runners'.
	arms := strings.NewReplacer("linux_amd64", "linux_arm64", "linux/amd64", "linux/arm64")
	if _, err := pinEngine(file, arms.Replace(engineWorkflow), values); err == nil {
		t.Error("a step that installs another platform's CLI was accepted")
	}

	// Elsewhere, such as in the dev container, any platform's will do.
	line := arms.Replace(strings.TrimSpace(cliLine)) + "\n"
	if _, err := pinEngine("install.yaml", line, values); err != nil {
		t.Errorf("another platform's CLI outside a workflow: %v", err)
	}

	const other = "name: other\njobs: {}\n"
	if got, err := pinEngine(file, other, values); err != nil || got != other {
		t.Errorf("a workflow without the action changed: %q, %v", got, err)
	}
}

// A release's checksums list each platform's CLI archive; only a SHA-256 of
// the archive for the version and platform asked for will do.
func TestCLIChecksum(t *testing.T) {
	amd := strings.Repeat("a", 64)

	checksums := strings.Repeat("c", 64) + "  dagger_v1.0.0_darwin_amd64.tar.gz\n" +
		amd + "  dagger_v1.0.0_linux_amd64.tar.gz\n" +
		"abc  dagger_v1.0.0_linux_arm64.tar.gz\n"
	if got, err := cliChecksum(checksums, "v1.0.0", "linux/amd64"); err != nil || got != amd {
		t.Errorf("cliChecksum(linux/amd64) = %q, %v, want %q", got, err, amd)
	}

	if _, err := cliChecksum(checksums, "v1.0.0", "linux/arm64"); err == nil {
		t.Error("cliChecksum accepted a checksum that is no SHA-256")
	}

	if _, err := cliChecksum(checksums, "v2.0.0", "linux/amd64"); err == nil {
		t.Error("cliChecksum found an archive of another version")
	}
}

// The generator holds to the rules a reconcile rests on, with a release planted for the
// one it fetches.
func TestGenerator(t *testing.T) {
	g := *Generator
	g.Edits = func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		return Edits(ctx, place.Tree, newRelease)
	}

	err := host.TestGenerator(t.Context(), tree.Files{
		model.Config: config, workflow: engineWorkflow,
	}, nil, &g)
	if err != nil {
		t.Error(err)
	}
}
