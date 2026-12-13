// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/toolchains/coderabbitai/coderabbit/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/coderabbitai/coderabbit/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

const (
	fileMode = 0o600
	sum      = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cli      = "https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip"
)

// files is what CodeRabbit's release host serves, by path: version 0.9.9 and
// its SHA256SUMS.
var files = map[string]string{
	"/releases/latest/VERSION":                 "0.9.9\n",
	"/releases/0.9.9/SHA256SUMS":               sum + "  ./coderabbit-linux-x64.zip\n",
	"/releases/0.9.9/coderabbit-linux-x64.zip": "",
}

// host answers each request from files, dated a year back, past the
// release-age floor.
type host struct{}

func (host) RoundTrip(req *http.Request) (*http.Response, error) {
	body, ok := files[req.URL.Path]

	status, code := "200 OK", http.StatusOK
	if !ok {
		status, code = "404 Not Found", http.StatusNotFound
	}

	h := http.Header{}
	h.Set("Last-Modified", time.Now().AddDate(-1, 0, 0).UTC().Format(http.TimeFormat))

	return &http.Response{
		StatusCode: code, Status: status, Header: h,
		Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}, nil
}

const manifest = "CODERABBIT: 0.9.8@sha256:old # kpt-set: ${" + cli + "}\n" +
	"CODERABBIT_TAG: 0.9.8 # kpt-set: ${" + cli + ":tag}\n"

// krm.Main, as main runs it, reads the package directory, updates the setters
// from CodeRabbit's release host and writes the file and the audit results back.
func TestMainUpdatesPackage(t *testing.T) {
	pkg := t.TempDir()

	path := filepath.Join(pkg, "env.yaml")
	if err := os.WriteFile(path, []byte(manifest), fileMode); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	results := filepath.Join(t.TempDir(), "results")

	oldArgs := os.Args

	t.Cleanup(func() { os.Args = oldArgs })

	os.Args = []string{"transform", "--results-dir", results, pkg}

	kind := transform.NewKind(transform.WithLister(
		&provider.HTTP{Client: &http.Client{Transport: host{}}}))
	if err := krm.Main(kind); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path) //nolint:gosec // G304: path is under t.TempDir
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	for _, want := range []string{
		"CODERABBIT: 0.9.9@sha256:" + sum + " # kpt-set:", "CODERABBIT_TAG: 0.9.9 #",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("env.yaml:\n%s\nwant %q: the newest release", got, want)
		}
	}
}
