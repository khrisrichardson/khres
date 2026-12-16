// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fileMode = 0o600

// document is the registry's abbreviated metadata for markdownlint-cli2: latest
// names 0.24.2, a pre-release is newer, and the newest stable is deprecated.
const document = `{
	"dist-tags": {"latest": "0.24.2", "next": "0.25.0-beta.1"},
	"versions": {
		"0.23.0": {},
		"0.24.2": {},
		"0.25.0-beta.1": {},
		"0.24.3": {"deprecated": "published by mistake"}
	}}`

const manifest = "MARKDOWNLINT_CLI2: 0.23.0 # kpt-set: " +
	"${https://www.npmjs.com/package/markdownlint-cli2}\n"

// main reads the package directory, updates the setter from the registry npm's
// own setting names, and writes the file and the audit results back.
func TestMainUpdatesPackage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/markdownlint-cli2" {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(document))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("npm_config_registry", srv.URL)
	t.Setenv("NPM_TOKEN", "")

	pkg := t.TempDir()

	path := filepath.Join(pkg, "env.yaml")
	if err := os.WriteFile(path, []byte(manifest), fileMode); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	results := filepath.Join(t.TempDir(), "results")

	oldArgs := os.Args

	t.Cleanup(func() { os.Args = oldArgs })

	os.Args = []string{"transform", "--results-dir", results, pkg}

	main()

	got, err := os.ReadFile(path) //nolint:gosec // G304: path is under t.TempDir
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	if want := "MARKDOWNLINT_CLI2: 0.24.2 # kpt-set:"; !strings.Contains(string(got), want) {
		t.Errorf("env.yaml:\n%s\nwant %q: the latest dist-tag", got, want)
	}

	audit, err := os.ReadFile(filepath.Join(results, "results.yaml")) //nolint:gosec // G304
	if err != nil {
		t.Fatalf("read results: %v", err)
	}

	if !strings.Contains(string(audit), "updated to 0.24.2") {
		t.Errorf("results.yaml:\n%s\nwant the update recorded", audit)
	}
}
