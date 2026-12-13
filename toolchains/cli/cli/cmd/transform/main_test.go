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

	"github.com/khrisrichardson/khres/toolchains/cli/cli/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/cli/cli/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

const (
	fileMode = 0o600
	digest   = "sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	tool     = "https://github.com/example/tool/releases/latest/download/tool-linux-amd64"
	setter   = "${" + tool + "}"
)

// releases is what GitHub's API answers for example/tool: a newer
// pre-release, the stable release, and an older one.
var releases = "[" + strings.Join([]string{
	`{"tag_name":"v1.15.0-beta.1","prerelease":true,"assets":[` +
		`{"name":"tool-linux-amd64","digest":"` + digest + `"}]}`,
	`{"tag_name":"v1.14.7","assets":[` +
		`{"name":"tool-linux-amd64","digest":"` + digest + `"}]}`,
	`{"tag_name":"v1.14.6","assets":[` +
		`{"name":"tool-linux-amd64","digest":"` + digest + `"}]}`,
}, ",") + "]"

// github answers every request with releases.
type github struct{}

func (github) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(releases)), Request: req,
	}, nil
}

const manifest = "TOOLCTL: v1.14.6@sha256:old # kpt-set: " + setter + "\n" +
	"TOOLCTL_TAG: v1.14.6 # kpt-set: ${" + tool + ":tag}\n"

// krm.Main, as main runs it, reads the package directory, updates the setters from
// GitHub's releases and writes the file and the audit results back.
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
		&provider.GitHub{Client: &http.Client{Transport: github{}}}))
	if err := krm.Main(kind); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path) //nolint:gosec // G304: path is under t.TempDir
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	for _, want := range []string{
		"TOOLCTL: v1.14.7@" + digest + " # kpt-set:", "TOOLCTL_TAG: v1.14.7 #",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("env.yaml:\n%s\nwant %q: the newest stable release", got, want)
		}
	}
}
