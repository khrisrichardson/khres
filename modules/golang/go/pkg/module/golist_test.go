// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// goMod is a Go module's go.mod.
const goMod = "go.mod"

// embedTree is a Go module whose packages embed files each way a //go:embed
// names them: a file, a glob, a directory, a quoted name and, with all:, a
// directory with files Go would otherwise leave out.
var embedTree = map[string]string{
	goMod: "module example.com/embedding\n\ngo 1.21\n",
	"embedding.go": "package embedding\n\nimport \"embed\"\n\n" +
		"//go:embed data.txt templates/*.tmpl\nvar files embed.FS\n\n" +
		"//go:embed \"spaced name.txt\" all:static\nvar more embed.FS\n",
	"data.txt":             "data\n",
	"templates/a.tmpl":     "a\n",
	"templates/b.txt":      "not embedded\n",
	"spaced name.txt":      "spaced\n",
	"static/index.html":    "<p>index</p>\n",
	"static/_hidden.css":   "p {}\n",
	"static/nested/app.js": "app\n",
	"cmd/tool/main.go": "package main\n\nimport _ \"embed\"\n\n" +
		"//go:embed version\nvar version string\n\nfunc main() {}\n",
	"cmd/tool/version":    "v1\n",
	"cmd/tool/unembedded": "not embedded\n",
}

// listedEmbeds returns the files go list reports the packages of dir embed,
// each from dir.
func listedEmbeds(t *testing.T, dir string) []string {
	t.Helper()

	command := exec.CommandContext(t.Context(), "go", "list", "-e", "-json=Dir,EmbedFiles", "./...")
	command.Dir = dir

	command.Env = append(os.Environ(),
		"GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off")

	out, err := command.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}

	var files []string

	decoder := json.NewDecoder(strings.NewReader(string(out)))

	for {
		var pkg struct {
			Dir        string   `json:"Dir"`
			EmbedFiles []string `json:"EmbedFiles"`
		}

		if err := decoder.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}

		rel, err := filepath.Rel(dir, pkg.Dir)
		if err != nil {
			t.Fatal(err)
		}

		for _, f := range pkg.EmbedFiles {
			files = append(files, path.Join(filepath.ToSlash(rel), f))
		}
	}

	return files
}

// Embedded finds every file go list reports a package embeds, so a change to
// one wakes what reads it: go list is the oracle. Embedded may find more, such
// as a file a glob names that go build leaves out, and reading more is safe.
func TestEmbeddedAsGoFindsThem(t *testing.T) {
	dir := t.TempDir()
	for name, contents := range embedTree {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(file, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	source := tree.FS{FS: os.DirFS(dir)}

	patterns, err := Embedded(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	found, err := source.Matching(t.Context(), patterns)
	if err != nil {
		t.Fatal(err)
	}

	listed := listedEmbeds(t, dir)
	if len(listed) == 0 {
		t.Fatal("go list found no embedded file; the tree no longer tells")
	}

	for _, f := range listed {
		if !slices.Contains(found, f) {
			t.Errorf("go list embeds %s, Embedded does not: %q", f, found)
		}
	}

	// The control: a file no directive names is left out.
	if slices.Contains(found, "cmd/tool/unembedded") {
		t.Errorf("Embedded finds cmd/tool/unembedded, which nothing embeds: %q", found)
	}
}
