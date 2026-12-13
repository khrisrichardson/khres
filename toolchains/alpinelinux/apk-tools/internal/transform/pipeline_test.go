// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/providertest"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

// writePackage writes files into a new package directory and returns it.
func writePackage(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// runPipeline runs the transformer over the package at dir as the KRM entrypoint does.
func runPipeline(t *testing.T, l provider.Lister, dir, resultsDir string) {
	t.Helper()

	cfg := krm.StandardRunnerConfig{PackagePath: dir, ResultsDir: resultsDir}

	kind := NewKind(WithLister(l))
	if err := krm.ExecuteStandardPipeline(context.Background(), cfg, kind); err != nil {
		t.Fatalf("ExecuteStandardPipeline: %v", err)
	}
}

func readString(t *testing.T, path string) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func TestPipelineUpdatesPackageFilesAndWritesResults(t *testing.T) {
	r := fakeApk(t)
	dir := writePackage(t, map[string]string{
		"transformer.yaml": transformerYAML(pathURL, pkgGit),
		// As a file on disk holds it, without the annotation a reader adds.
		"pins.yaml": strings.Replace(configMap(pkgGit),
			"  annotations:\n    config.kubernetes.io/path: pins.yaml\n", "", 1),
	})
	results := filepath.Join(t.TempDir(), "results")

	runPipeline(t, r, dir, results)

	pins := readString(t, filepath.Join(dir, "pins.yaml"))
	if !strings.Contains(pins, "version: 2.47.2-r0 # kpt-set: ${"+pkgGit+"}") {
		t.Errorf("pins.yaml was not updated with its setter kept:\n%s", pins)
	}

	if strings.Contains(pins, "config.kubernetes.io/path") {
		t.Errorf("pins.yaml kept the internal path annotation:\n%s", pins)
	}

	if got := readString(t, filepath.Join(results, "results.yaml")); !strings.Contains(
		got, "updated to 2.47.2-r0") || !strings.Contains(got, "pins.yaml") {
		t.Errorf("results.yaml does not report the update:\n%s", got)
	}
}

func TestPipelineLeavesPackageWithoutPinsAlone(t *testing.T) {
	r := fakeApk(t)
	plain := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: plain\ndata:\n  a: b\n"
	dir := writePackage(t, map[string]string{"plain.yaml": plain})
	results := filepath.Join(t.TempDir(), "results")

	runPipeline(t, r, dir, results)

	if got := readString(t, filepath.Join(dir, "plain.yaml")); got != plain {
		t.Errorf("plain.yaml changed:\n%s", got)
	}

	if _, err := os.Stat(filepath.Join(results, "results.yaml")); !os.IsNotExist(err) {
		t.Errorf("results.yaml written with nothing to report (stat err %v)", err)
	}
}

// TestPipelineFailsWhenIndexIsUntrusted checks that an index no trusted key
// signed fails the run instead of leaving the pin as it is, looking current.
func TestPipelineFailsWhenIndexIsUntrusted(t *testing.T) {
	r := providertest.ServeUntrusted(t, providertest.Index(apkRelease, pkgGit))

	const setter = "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git"

	pkg := writePackage(t, map[string]string{"pins.yaml": configMap(setter)})
	cfg := krm.StandardRunnerConfig{PackagePath: pkg}

	err := krm.ExecuteStandardPipeline(context.Background(), cfg, NewKind(WithLister(r)))
	if err == nil || !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("ExecuteStandardPipeline error = %v, "+
			"want one saying the index signature did not verify", err)
	}

	pin := "version: " + oldPin + " # kpt-set: ${" + setter + "}"
	if got := readString(t, filepath.Join(pkg, "pins.yaml")); !strings.Contains(got, pin) {
		t.Errorf("pins.yaml lost its pin %q:\n%s", pin, got)
	}
}
