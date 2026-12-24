// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The module is built from no CustomResourceDefinition of this repository. A
// generator writes each from Go types, and this module writes every go.mod the
// generator is built from, so embedding one would make a loop, which reconcile
// refuses.
func TestBuiltFromNoCRD(t *testing.T) {
	t.Parallel()

	const own = "github.com/khrisrichardson/khres/"

	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps",
		"-json=ImportPath,Dir,EmbedFiles", ".").Output()
	if err != nil {
		t.Fatal(err)
	}

	types := 0

	for dec := json.NewDecoder(strings.NewReader(string(out))); ; {
		var pkg struct {
			ImportPath string   `json:"ImportPath"`
			Dir        string   `json:"Dir"`
			EmbedFiles []string `json:"EmbedFiles"`
		}

		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}

		if !strings.HasPrefix(pkg.ImportPath, own) {
			continue
		}

		if strings.HasSuffix(pkg.ImportPath, "/api/v1alpha1") {
			types++
		}

		for _, file := range pkg.EmbedFiles {
			contents, err := fs.ReadFile(os.DirFS(pkg.Dir), file)
			if err != nil {
				t.Fatal(err)
			}

			if strings.Contains(string(contents), "\nkind: CustomResourceDefinition\n") {
				t.Errorf("%s embeds the CustomResourceDefinition %s", pkg.ImportPath, file)
			}
		}
	}

	if types == 0 {
		t.Error("go list named no package of Transformer types")
	}
}
