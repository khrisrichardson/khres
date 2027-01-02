// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// TestSourceCommit checks that the commit a package was built from is read from its
// SBOM, among what the build used, and that an SBOM that names none, several or
// a tag in its place is an error.
func TestSourceCommit(t *testing.T) {
	const (
		repo = "example/widget"
		// recipe and library are what an SBOM names besides the source.
		recipe  = `{"name": "widget.yaml", "downloadLocation": "NOASSERTION"}`
		library = `{"name": "example.com/b"}`
	)

	first, second := strings.Repeat("a1", 20), strings.Repeat("b2", 20)

	source := func(repo, commit string) string {
		return `{"downloadLocation": "https://github.com/` + repo + `/archive/` + commit + `.tar.gz"}`
	}
	sbom := func(packages ...string) []byte {
		return []byte(`{"packages": [` + strings.Join(packages, ",") + `]}`)
	}

	built := source(repo, first)

	commit, err := wolfios.SourceCommit(
		sbom(recipe, built, built, source("example/other", second), library), repo)
	if commit != first || err != nil {
		t.Errorf("SourceCommit = %q, %v; want %q", commit, err, first)
	}

	for name, contents := range map[string][]byte{
		"no source":           sbom(recipe, library),
		"another's":           sbom(source("example/widgets", first)),
		"two commits":         sbom(built, source(repo, second)),
		"a tag, not a commit": sbom(source(repo, "refs/tags/v1.2.3")),
		"a short commit":      sbom(source(repo, first[:12])),
		"a tag as long":       sbom(source(repo, strings.Repeat("v1", 20))),
	} {
		_, err := wolfios.SourceCommit(contents, repo)
		if !errors.Is(err, wolfios.ErrNoSource) {
			t.Errorf("%s: SourceCommit fails with %v, want %v", name, err, wolfios.ErrNoSource)
		}
	}

	if _, err := wolfios.SourceCommit([]byte("{"), repo); err == nil {
		t.Error("SourceCommit of a file that is no SBOM gave no error")
	}
}

// TestSBOM checks where a package's SBOM is.
func TestSBOM(t *testing.T) {
	const want = "/var/lib/db/sbom/widget-3-1.2.3-r4.spdx.json"
	if got := wolfios.SBOM("widget-3", "1.2.3-r4"); got != want {
		t.Errorf("SBOM = %q, want %q", got, want)
	}
}
