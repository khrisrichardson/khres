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

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/rust-lang/cargo/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/rust-lang/cargo/internal/transform"
)

const fileMode = 0o600

// indexFile is the sparse index file of taplo-cli: a yanked version is the newest.
const indexFile = `{"name":"taplo-cli","vers":"0.9.3","yanked":false}
{"name":"taplo-cli","vers":"0.10.0","yanked":false}
{"name":"taplo-cli","vers":"0.10.1","yanked":true}
`

const manifest = "TAPLO_CLI: 0.9.3 # kpt-set: ${https://crates.io/crates/taplo-cli}\n"

// krm.Main, as main runs it, reads the package directory, updates the setter from the
// index and writes the file and the audit results back.
func TestMainUpdatesPackage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ta/pl/taplo-cli" {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(indexFile))
	}))
	t.Cleanup(srv.Close)

	pkg := t.TempDir()

	path := filepath.Join(pkg, "env.yaml")
	if err := os.WriteFile(path, []byte(manifest), fileMode); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	results := filepath.Join(t.TempDir(), "results")

	oldArgs := os.Args

	t.Cleanup(func() { os.Args = oldArgs })

	os.Args = []string{"transform", "--results-dir", results, pkg}

	kind := transform.NewKind(transform.WithLister(&provider.Index{URL: srv.URL}))
	if err := krm.Main(kind); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path) //nolint:gosec // G304: path is under t.TempDir
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	if want := "TAPLO_CLI: 0.10.0 # kpt-set:"; !strings.Contains(string(got), want) {
		t.Errorf("env.yaml:\n%s\nwant %q: the newest version not yanked", got, want)
	}

	audit, err := os.ReadFile(filepath.Join(results, "results.yaml")) //nolint:gosec // G304
	if err != nil {
		t.Fatalf("read results: %v", err)
	}

	if !strings.Contains(string(audit), "updated to 0.10.0") {
		t.Errorf("results.yaml:\n%s\nwant the update recorded", audit)
	}
}
