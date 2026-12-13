// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/providertest"
)

// fakeApk serves a signed repository whose index lists apkRelease of git and
// curl, for the rest of t, and returns it, to read what was listed.
func fakeApk(t *testing.T) *providertest.Repository {
	t.Helper()

	return providertest.Serve(t, providertest.Index(apkRelease, pkgGit, "curl"))
}

const pathURL = "https://dl-cdn.alpinelinux.org/alpine/v3.23/main/git"

func transformerYAML(url, name string) string {
	return `apiVersion: ` + v1alpha1.Group + `/` + v1alpha1.Version + `
kind: ` + v1alpha1.KindTransformer + `
metadata:
  name: ` + name + `
spec:
  apkRepository:
    url: ` + url + `
    branch: v3.23
    repo: main
    name: ` + name + `
`
}

// configMap is pins.yaml: a ConfigMap whose data.version carries the setter comment.
func configMap(comment string) string {
	return `apiVersion: v1
kind: ConfigMap
metadata:
  name: pins
  annotations:
    config.kubernetes.io/path: pins.yaml
data:
  version: ` + oldPin + ` # kpt-set: ${` + comment + `}
`
}

// processErr runs the transformer over docs and returns the resource list and its error.
func processErr(t *testing.T, l provider.Lister, docs ...string) (*framework.ResourceList, error) {
	t.Helper()

	rl := &framework.ResourceList{}
	for _, d := range docs {
		rl.Items = append(rl.Items, parse(t, d))
	}

	return rl, NewKind(WithLister(l)).Process(context.Background(), rl)
}

func process(t *testing.T, l provider.Lister, docs ...string) *framework.ResourceList {
	t.Helper()

	rl, err := processErr(t, l, docs...)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}

	return rl
}

func pinned(t *testing.T, rl *framework.ResourceList) string {
	t.Helper()

	for _, item := range rl.Items {
		if item.GetKind() == "ConfigMap" {
			return field(t, item, "data", "version")
		}
	}

	t.Fatal("no ConfigMap in the resource list")

	return ""
}

func TestProcessWithoutTransformersOrSettersDoesNothing(t *testing.T) {
	log := fakeApk(t)

	rl := process(t, log,
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: plain\ndata:\n  a: b\n")
	if len(rl.Results) != 0 || len(log.Listed()) != 0 {
		t.Errorf("results %v, listed %v; want neither", rl.Results, log.Listed())
	}
}

// An explicit Transformer drives a setter that setter discovery does not read: one
// naming the Transformer resource, whose repository is given by its fields.
func TestProcessAppliesExplicitTransformer(t *testing.T) {
	log := fakeApk(t)
	rl := process(t, log, transformerYAML(pathURL, pkgGit), configMap(pkgGit))

	if got := pinned(t, rl); got != apkRelease {
		t.Errorf("pinned version = %q, want 2.47.2-r0", got)
	}

	if calls := log.Listed(); !slices.Equal(calls, []string{pkgGit}) {
		t.Errorf("listed %q, want git once", calls)
	}

	if len(rl.Results) != 1 || !strings.Contains(rl.Results[0].Message, "updated to 2.47.2-r0") {
		t.Errorf("results = %v, want one update", rl.Results)
	}
	// The Transformer resource itself carries no setter and is left as it was.
	if got := field(t, rl.Items[0], "spec", "apkRepository", "url"); got != pathURL {
		t.Errorf("transformer url = %q, want it unchanged", got)
	}
}

// An invalid Transformer gets an error result and is skipped; the batch carries on.
func TestProcessSkipsMalformedTransformer(t *testing.T) {
	log := fakeApk(t)
	bad := "apiVersion: " + v1alpha1.Group + "/" + v1alpha1.Version +
		"\nkind: Transformer\nmetadata:\n  name: bad\nspec: [not, a, spec]\n"

	rl := process(t, log, bad)
	if len(rl.Results) != 1 || rl.Results[0].Severity != framework.Error {
		t.Errorf("results = %v, want one error for the invalid Transformer", rl.Results)
	}

	if calls := log.Listed(); len(calls) != 0 {
		t.Errorf("listed %q, want none", calls)
	}
}

func TestProcessIgnoresSettersOnUnsupportedHosts(t *testing.T) {
	log := fakeApk(t)

	rl := process(t, log,
		configMap("https://mirror.example.com/alpine/v3.23/main/git"))
	if got := pinned(t, rl); got != oldPin {
		t.Errorf("pinned version = %q, want it unchanged", got)
	}

	if calls := log.Listed(); len(calls) != 0 {
		t.Errorf("listed %q, want none", calls)
	}
}

// A setter naming an apk host in a form the transformer does not read, such as a
// repository path, fails the run instead of leaving a stale pin looking current.
func TestProcessFailsOnSetterInUnreadForm(t *testing.T) {
	log := fakeApk(t)

	rl, err := processErr(t, log, configMap(pathURL))
	if err == nil || !strings.Contains(err.Error(), "${"+pathURL+"}") ||
		!strings.Contains(err.Error(), "name=<name>") {
		t.Errorf("Process error = %v, want one naming the setter and the form to write", err)
	}

	if got := pinned(t, rl); got != oldPin {
		t.Errorf("pinned version = %q, want it unchanged", got)
	}

	if calls := log.Listed(); len(calls) != 0 {
		t.Errorf("listed %q, want none", calls)
	}
}

// The host setter matches every setter naming an apk host, so only the forms the
// signature reads pass the check.
func TestHostSetter(t *testing.T) {
	k := NewKind()
	for setter, ok := range map[string]bool{
		"${" + gitURL + "}":                         true,
		"${" + gitURL + "?branch}":                  true,
		"${" + wolfiGitURL + "}":                    true,
		"${" + wolfiGitURL + "?version}":            true,
		"${" + pkgsGitURL + "}":                     true,
		"${" + pkgsGitURL + "?branch}":              true,
		"${" + pathURL + "}":                        false,
		"${https://packages.wolfi.dev/os/git}":      false,
		"${dl-cdn.alpinelinux.org/alpine?name=git}": false,
		"${pkgs.alpinelinux.org}":                   false,
	} {
		if !k.Setter.MatchString(setter) {
			t.Errorf("host setter does not match %q", setter)
		}

		if got := k.Signature.FindString(setter) == setter; got != ok {
			t.Errorf("signature reads %q = %v, want %v", setter, got, ok)
		}
	}

	for _, other := range []string{
		"${https://mirror.example.com/alpine?name=git}",
		"${git}",
		"${docker.io/alpine}",
	} {
		if k.Setter.MatchString(other) {
			t.Errorf("host setter matches %q, which names no apk host", other)
		}
	}
}

// The documented setter form names the package in the URL query.
func TestProcessDiscoversQuerySetter(t *testing.T) {
	log := fakeApk(t)

	rl := process(t, log, configMap(gitURL))
	if got := pinned(t, rl); got != apkRelease {
		t.Errorf("pinned version = %q, want 2.47.2-r0", got)
	}
}

func TestProcessAppliesExplicitQueryTransformer(t *testing.T) {
	log := fakeApk(t)

	rl := process(t, log,
		transformerYAML(gitURL, pkgGit), configMap(gitURL))
	if got := pinned(t, rl); got != apkRelease {
		t.Errorf("pinned version = %q, want 2.47.2-r0", got)
	}
}

func TestProcessKeepsTransformersForDifferentPackagesApart(t *testing.T) {
	log := fakeApk(t)
	curlURL := "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=curl"
	process(t, log,
		transformerYAML(gitURL, pkgGit), transformerYAML(curlURL, "curl"))

	if calls := log.Listed(); len(calls) != 2 {
		t.Errorf("listed %q, want one per package", calls)
	}
}

// A setter that names an explicit Transformer is written by it, with the package
// listed once; one that names the Transformer's package instead is a setter for
// that package under its defaults, with an engine, and a listing, of its own.
func TestProcessBindsSettersByName(t *testing.T) {
	log := fakeApk(t)
	explicit := `apiVersion: ` + v1alpha1.Group + `/` + v1alpha1.Version + `
kind: ` + v1alpha1.KindTransformer + `
metadata:
  name: git
spec:
  apkRepository:
    url: ` + gitURL + `
`

	rl := process(t, log, explicit, configMap("git"))
	if got := pinned(t, rl); got != apkRelease {
		t.Errorf("pinned version = %q, want 2.47.2-r0", got)
	}

	if calls := log.Listed(); len(calls) != 1 {
		t.Errorf("listed %q, want one", calls)
	}

	log = fakeApk(t)

	rl = process(t, log, explicit, configMap(gitURL))
	if got := pinned(t, rl); got != apkRelease {
		t.Errorf("pinned version = %q, want 2.47.2-r0", got)
	}

	if calls := log.Listed(); len(calls) != 2 {
		t.Errorf("listed %q, want one for the Transformer and one for the setter", calls)
	}
}

// A query-form setter without a package name fails the run, listing nothing: skipped,
// its pin would go stale.
func TestProcessFailsOnSetterWithoutPackageName(t *testing.T) {
	log := fakeApk(t)

	_, err := processErr(t, log,
		configMap("https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main"))
	if err == nil || !strings.Contains(err.Error(), "spec.apkRepository.name: must be set") {
		t.Errorf("Process error = %v, want one saying the setter names no package", err)
	}

	if calls := log.Listed(); len(calls) != 0 {
		t.Errorf("listed %q, want none", calls)
	}
}

// A setter is held to the rules an explicit Transformer is: an Alpine package
// with a branch but no repo fails the run with Validate's error, listing nothing.
func TestProcessFailsOnSetterWithoutRepo(t *testing.T) {
	log := fakeApk(t)

	_, err := processErr(t, log,
		configMap("https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&name=git"))
	if err == nil || !strings.Contains(err.Error(), "an Alpine package needs a branch and a repo") {
		t.Errorf("Process error = %v, want Validate's error about the branch and repo", err)
	}

	if calls := log.Listed(); len(calls) != 0 {
		t.Errorf("listed %q, want none", calls)
	}
}

// The setter signature captures the URL with its query, without a metadata suffix, and
// ignores the path form, which names no query.
func TestApkSignature(t *testing.T) {
	for comment, want := range map[string]string{
		"${" + gitURL + "}":                         gitURL,
		"${" + gitURL + "?arch}":                    gitURL,
		"${" + gitURL + "?version}":                 gitURL,
		"${" + pathURL + "}":                        "",
		"${dl-cdn.alpinelinux.org/alpine?name=git}": "",
	} {
		got := ""
		if m := NewKind().Signature.FindStringSubmatch(comment); m != nil {
			got = m[1]
		}

		if got != want {
			t.Errorf("signature(%q) = %q, want %q", comment, got, want)
		}
	}
}

// Only Transformer resources of this API group and version are registered; the others
// are left alone.
func TestProcessRegistersOnlyApkTransformers(t *testing.T) {
	if got, want := NewKind().APIVersion, v1alpha1.Group+"/"+v1alpha1.Version; got != want {
		t.Errorf("APIVersion = %q, want %q", got, want)
	}

	log := fakeApk(t)

	rl := process(t, log,
		"apiVersion: "+v1alpha1.Group+"/v2\nkind: Transformer\nmetadata:\n  name: x\n",
		"apiVersion: git.git.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n  name: x\n",
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: x\n")
	if len(rl.Results) != 0 || len(log.Listed()) != 0 {
		t.Errorf("results %v, listed %v; want neither", rl.Results, log.Listed())
	}
}
