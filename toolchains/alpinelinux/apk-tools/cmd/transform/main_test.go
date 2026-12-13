// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/providertest"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

// pinURL is a setter in the documented form, a repository URL whose query names the package.
const pinURL = "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git"

const transformer = `apiVersion: apk-tools.alpinelinux.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: git
spec:
  apkRepository:
    url: ` + pinURL + `
    branch: v3.23
    repo: main
    name: git
`

const pins = `apiVersion: v1
kind: ConfigMap
metadata:
  name: pins
data:
  git: 2.40.0-r0 # kpt-set: ${` + pinURL + `}
`

// krm.Main, as main runs it, reads the package directory, updates the setter from a
// signed repository providertest serves in place of Alpine's, and writes the file
// and the audit results back.
func TestMainUpdatesPackage(t *testing.T) {
	r := providertest.Serve(t, providertest.Index("2.47.2-r0", "git"))

	pkg := t.TempDir()
	for name, content := range map[string]string{"transformer.yaml": transformer, "pins.yaml": pins} {
		if err := os.WriteFile(filepath.Join(pkg, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	results := filepath.Join(t.TempDir(), "results")

	args := os.Args

	t.Cleanup(func() { os.Args = args })

	os.Args = []string{"transform", "--results-dir", results, pkg}

	if err := krm.Main(transform.NewKind(transform.WithLister(r))); err != nil {
		t.Fatal(err)
	}

	got, err := fs.ReadFile(os.DirFS(pkg), "pins.yaml")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), "git: 2.47.2-r0 # kpt-set: ${"+pinURL+"}") {
		t.Errorf("pins.yaml was not updated:\n%s", got)
	}

	res, err := fs.ReadFile(os.DirFS(results), "results.yaml")
	if err != nil {
		t.Fatalf("results.yaml: %v", err)
	}

	if !strings.Contains(string(res), "updated to 2.47.2-r0") {
		t.Errorf("results.yaml does not report the update:\n%s", res)
	}
}
