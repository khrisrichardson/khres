// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Each image a marker pins gets every distinct reference by digest it is pinned
// to, in YAML and in Go alike, and an image no digest fixes is still listed, so
// its check can fail on it; what is no image is not.
func TestImageRefs(t *testing.T) {
	const (
		alpine = "docker.io/alpine"
		pause  = "registry.k8s.io/pause"
		engine = "registry.dagger.io/engine"
	)

	oci := func(repository string) string {
		return "pkg:oci/" + path.Base(repository) + "?repository_url=" + repository
	}

	inYAML, inGo := marked(t,
		[2]string{"latest" + sum, oci(wolfiBase)},
		[2]string{"latest" + sum, oci(wolfiBase)},
		[2]string{alpine + ":3.23.8" + sum, oci(alpine)},
		[2]string{"3.23.9" + sum, oci(alpine)},
		[2]string{version, oci(pause)},
		[2]string{engine + ":v1" + sum, oci(engine)},
		[2]string{"v1.0.0", gitTag},
		[2]string{"v1.14.7" + sum, "pkg:github/siderolabs/talos?file_name=talosctl"},
	)

	want := map[string][]string{
		wolfiBase: {wolfiBase + ":latest" + sum},
		alpine:    {alpine + ":3.23.8" + sum, alpine + ":3.23.9" + sum},
		pause:     nil,
		engine:    {engine + ":v1" + sum},
	}

	for _, pins := range [][]marker.Pin{inYAML, inGo} {
		refs, err := ImageRefs(pins)
		if err != nil || !maps.EqualFunc(refs, want, slices.Equal) {
			t.Errorf("ImageRefs of %s = %q, %v, want %q", pins[0].File, refs, err, want)
		}
	}
}

// A pin whose image the distribution grammar does not admit is refused by its
// file and line, in YAML and in Go alike, with every other such pin.
func TestImageRefsRefusesAMalformedImage(t *testing.T) {
	for _, repository := range []string{"a/", "::", "./x", "ghcr.io//a", "ghcr.io/A"} {
		inYAML, inGo := marked(t,
			[2]string{"latest" + sum, "pkg:oci/wolfi-base?repository_url=" + wolfiBase},
			[2]string{"2.0" + sum, "pkg:oci/x?repository_url=" + repository},
			[2]string{"2.1", "pkg:oci/x?repository_url=" + repository},
		)
		for _, pins := range [][]marker.Pin{inYAML, inGo} {
			_, err := ImageRefs(pins)

			for _, p := range pins[1:] {
				if at := fmt.Sprintf("%s: line %d: ", p.File, p.Line); err == nil ||
					!strings.Contains(err.Error(), at) {
					t.Errorf("ImageRefs of %q = %v, want an error at %s", repository, err, at)
				}
			}
		}
	}
}

// Image reads the image a setter's pin names: one on a registry the image
// transformer reads, or one its template writes around its setters.
func TestImage(t *testing.T) {
	const d = "sha256:f451ed0bb366a673c00f8c785c525714aee443096c7e2376b7b98aa0b74c88d7"

	for _, c := range []struct{ value, template, image, ref string }{
		{"latest@" + d, "${" + wolfiBase + "}", wolfiBase, wolfiBase + ":latest@" + d},
		{d, "${docker.io/alpine@digest}", "docker.io/alpine", "docker.io/alpine@" + d},
		{version, "${registry.k8s.io/pause:tag}", "registry.k8s.io/pause", ""},
		{"v1@sha256:82", "${https://example.com/x}", "", ""},
		{
			"registry.k8s.io/kube-apiserver:v1.37.2",
			"registry.k8s.io/kube-apiserver:${https://github.com/kubernetes/kubernetes.git}",
			"registry.k8s.io/kube-apiserver", "",
		},
		{
			"image://registry.dagger.io/engine:v1@" + d,
			"image://registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}",
			"registry.dagger.io/engine", "registry.dagger.io/engine:v1@" + d,
		},
		{"https://example.com/x/v1", "https://example.com/x/${https://example.com/x}", "", ""},
		{"example.com/v1", "example.com/${https://example.com/x}", "", ""},
		{
			"actions/checkout@3d3c42e5",
			"actions/checkout@${https://github.com/actions/checkout.git?ref/hash/string}", "", "",
		},
	} {
		image, ref, ok := Image(&pin(t, cYAML, imageKey, c.value, c.template)[0])
		if image != c.image || ref != c.ref || ok != (c.image != "") {
			t.Errorf("Image of %s = %q, %q, %v; want %q, %q", c.template, image, ref, ok, c.image, c.ref)
		}
	}
}

// A rule that denies or skips every image names none, and one that names an
// image or a signer does.
func TestNamesNone(t *testing.T) {
	signed := Rule{Image: "*"}
	signed.PublicKey = &struct {
		Certificate string `yaml:"certificate"`
	}{"a key"}

	for _, c := range []struct {
		r    Rule
		want bool
	}{
		{Rule{Image: "*", Deny: true}, true},
		{Rule{Image: "*", Skip: true}, true},
		{Rule{Image: "*/*", Skip: true}, true},
		{Rule{Image: "docker.io/*", Deny: true}, false},
		{Rule{Image: "docker.io/*", Skip: true}, false},
		{Rule{Skip: true}, false},
		{signed, false},
	} {
		if got := NamesNone(c.r); got != c.want {
			t.Errorf("NamesNone(%+v) = %v, want %v", c.r, got, c.want)
		}
	}
}

// A node's policy that skips every image, though it is read first, governs no
// pin of the workspace, so one no other rule names still has none.
func TestReadLeavesOutANodesDefault(t *testing.T) {
	const head = "apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules:\n"

	files := map[string]string{
		"clusters/node.yaml": head + "- image: \"*\"\n  skip: true\n",
		"policy.yaml":        head + "- image: ghcr.io/named/*\n  skip: true\n",
	}

	rules, err := Read(slices.Sorted(maps.Keys(files)), func(file string) (string, error) {
		return files[file], nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if r, ok := Match(rules, "ghcr.io/named/image:v1"); !ok || r.File != "policy.yaml" {
		t.Errorf("the rule for a named image = %+v, %v, want the workspace's own", r, ok)
	}

	if r, ok := Match(rules, "example.com/unnamed:v1"); ok {
		t.Errorf("the rule for an image none names = %+v, want none", r)
	}
}

// An image's pin that says no registry is refused by its line, in YAML and in Go
// alike, whether or not a digest fixes it, and never passed over.
func TestImageRefsRefusesAnImageOfNoRegistry(t *testing.T) {
	inYAML, inGo := marked(t,
		[2]string{"latest" + sum, "pkg:oci/wolfi-base?repository_url=" + wolfiBase},
		[2]string{"1.27" + sum, "pkg:docker/library/nginx"},
		[2]string{"1.28", "pkg:docker/library/nginx"},
		[2]string{"1.27" + sum, "pkg:oci/nginx"},
	)
	for _, pins := range [][]marker.Pin{inYAML, inGo} {
		_, err := ImageRefs(pins)
		wantLines(t, err, pins[1:], "write it pkg:oci/<name>?repository_url=")

		if _, err := ReleaseAssets(pins); err != nil {
			t.Errorf("ReleaseAssets = %v; want nothing said of an image", err)
		}
	}
}

// A file's pin that says nothing a rule can govern is refused by its line, and one
// that Archives names is not.
func TestReleaseAssetsRefusesAFileOfNoAddress(t *testing.T) {
	inYAML, inGo := marked(t,
		[2]string{version + sum, "pkg:generic/x?download_url=https://dl.example.com/x"},
		[2]string{version + sum, "pkg:generic/x"},
		[2]string{version + sum, "pkg:generic/x?file_name=x.zip"},
		[2]string{version + sum, "pkg:generic/x?download_url=http://dl.example.com/x"},
		[2]string{version + sum, "pkg:github/o/r?download_url=https://dl.example.com/x"},
		[2]string{version + sum, "pkg:github/o/r"},
		[2]string{version, "pkg:generic/x"},
	)
	for _, pins := range [][]marker.Pin{inYAML, inGo} {
		_, err := ReleaseAssets(pins)
		wantLines(t, err, pins[1:], "write it pkg:generic/<file>?download_url=")

		if at := fmt.Sprintf("%s: line %d: ", pins[0].File, pins[0].Line); err != nil &&
			strings.Contains(err.Error(), at) {
			t.Errorf("ReleaseAssets = %v; want nothing said of %s", err, pins[0].Written)
		}
	}
}

// A package that is neither an image nor a file is no matter of a signature rule,
// whether or not a digest fixes it, so nothing is said of it, and no rule is asked for.
func TestRefsLeavesOtherPackages(t *testing.T) {
	inYAML, inGo := marked(t,
		[2]string{version + sum, "pkg:pypi/ruff"},
		[2]string{version + sum, "pkg:npm/prettier"},
		[2]string{version + sum, "pkg:cargo/x"},
		[2]string{version + sum, "pkg:golang/example.com/x"},
		[2]string{version + sum, "pkg:huggingface/o/m"},
		[2]string{version, "pkg:pypi/ruff"},
		[2]string{version, gitTag},
		[2]string{version, "pkg:generic/r?vcs_url=git+https://git.example.com/o/r"},
		[2]string{version, "pkg:generic/r?vcs_url=git+ssh://git@git.example.com/o/r"},
	)
	for _, pins := range [][]marker.Pin{inYAML, inGo} {
		if refs, err := Refs(pins); err != nil || len(refs) != 0 {
			t.Errorf("Refs of %s = %q, %v; want none and no error", pins[0].File, refs, err)
		}
	}
}

// An image is matched by each of its references by digest, and by its name when it has none.
// A pin that no rule can be matched against is an error, and nothing is returned with it.
func TestRefs(t *testing.T) {
	const (
		pause = "registry.k8s.io/pause"
		asset = "pkg:github/o/r?file_name=r.zip"
	)

	inYAML, inGo := marked(t,
		[2]string{"latest" + sum, "pkg:oci/wolfi-base?repository_url=" + wolfiBase},
		[2]string{version, "pkg:oci/pause?repository_url=" + pause},
		[2]string{version + sum, asset},
		[2]string{version + sum, "pkg:generic/y?download_url=https://example.com/y"},
	)
	want := []string{wolfiBase + ":latest" + sum, pause, "github.com/o/r", "example.com/y"}

	for _, pins := range [][]marker.Pin{inYAML, inGo} {
		if refs, err := Refs(pins); err != nil || !slices.Equal(refs, want) {
			t.Errorf("Refs of %s = %q, %v; want %q", pins[0].File, refs, err, want)
		}
	}

	for _, refused := range [][2]string{
		{version + sum, "pkg:oci/x?repository_url=ghcr.io/A"},
		{version, asset},
	} {
		inYAML, inGo := marked(t, refused)
		for _, pins := range [][]marker.Pin{inYAML, inGo} {
			if refs, err := Refs(pins); err == nil || refs != nil {
				t.Errorf("Refs of %q = %q, %v; want an error alone", refused, refs, err)
			}
		}
	}
}

// wantLines fails unless err names the line of each of pins and says how to write it.
func wantLines(t *testing.T, err error, pins []marker.Pin, says string) {
	t.Helper()

	if err == nil {
		t.Fatalf("no error of %d pins no rule can govern", len(pins))
	}

	lines := strings.Split(err.Error(), "\n")
	if len(lines) != len(pins) {
		t.Fatalf("%d errors, want %d: %v", len(lines), len(pins), err)
	}

	for i := range pins {
		p := &pins[i]
		if !strings.HasPrefix(lines[i], fmt.Sprintf("%s: line %d: %s ", p.File, p.Line, p.Written)) ||
			!strings.Contains(lines[i], says) {
			t.Errorf("error %q; want one at line %d saying %q", lines[i], p.Line, says)
		}
	}
}

// CodeRabbit's release directory is listed once, however many of its archives are
// pinned, in YAML and in Go alike, and any other file by its address, once too.
func TestArchives(t *testing.T) {
	const arm64 = "https://cli.coderabbit.ai/releases/latest/coderabbit-linux-arm64.zip"

	inYAML, inGo := marked(t,
		[2]string{"0.9.9" + sum, "pkg:generic/x64.zip?download_url=" + crArchive},
		[2]string{"0.9.9" + sum, "pkg:generic/arm64.zip?download_url=" + arm64},
		[2]string{version + sum, "pkg:generic/x?download_url=https://example.com/x"},
		[2]string{"1.1" + sum, "pkg:generic/x?download_url=https://example.com/x"},
		[2]string{version, gitTag},
		[2]string{"latest" + sum, "pkg:oci/wolfi-base?repository_url=" + wolfiBase},
	)
	for _, pins := range [][]marker.Pin{inYAML, inGo} {
		if got, want := Archives(pins), []string{crReleases, "example.com/x"}; !slices.Equal(got, want) {
			t.Errorf("Archives of %s = %q; want %q", pins[0].File, got, want)
		}
	}

	rules, err := Parse("apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules:\n" +
		"- image: " + crReleases + "\n  skip: true\n")
	if err != nil {
		t.Fatal(err)
	}

	if r, ok := Match(rules, crReleases); !ok || !r.Skip {
		t.Errorf("Match(%q) = %+v, %v; want the rule that skips it", crReleases, r, ok)
	}
}

// A rule governs a file by its host and path, and an address that says neither, or
// that another host could hide behind, is none.
func TestArchiveSource(t *testing.T) {
	for address, want := range map[string]string{
		crArchive:                                          crReleases,
		"https://dl.example.com/latest/tool.zip":           "dl.example.com/latest/tool.zip",
		"https://dl.example.com:8443/tool.zip?arch=x64":    "dl.example.com:8443/tool.zip",
		"https://cli.coderabbit.ai/releases/0.9.9/x64.zip": "cli.coderabbit.ai/releases/0.9.9/x64.zip",
		"":                                      "",
		"https://":                              "",
		"https:///tool.zip":                     "",
		"https://dl.example.com/":               "",
		"http://dl.example.com/x":               "",
		"dl.example.com/x":                      "",
		"https://dl.example.com@evil.example/x": "",
		"https://dl.example.com/%zz":            "",
	} {
		if got, ok := ArchiveSource(address); got != want || ok != (want != "") {
			t.Errorf("ArchiveSource(%q) = %q, %v; want %q", address, got, ok, want)
		}
	}

	rules, err := Parse("apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules:\n" +
		"- image: dl.example.com/*\n  skip: true\n")
	if err != nil {
		t.Fatal(err)
	}

	for source, want := range map[string]bool{
		"dl.example.com/Latest/tool.zip": true, "dl.example.org/latest/tool.zip": false,
	} {
		if _, ok := Match(rules, source); ok != want {
			t.Errorf("Match(%q) = %v, want %v", source, ok, want)
		}
	}
}
