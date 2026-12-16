// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import "testing"

// TestSigner checks that a keyless identity, given as a subject or as a regular
// expression, reads as its repository and workflow, and that a skipped image
// reads as unsigned.
func TestSigner(t *testing.T) {
	keyless := func(subject, regex string) Rule {
		r := Rule{}
		r.Keyless = &struct {
			Issuer       string `yaml:"issuer"`
			Subject      string `yaml:"subject"`
			SubjectRegex string `yaml:"subjectRegex"`
		}{Issuer: "https://accounts.google.com", Subject: subject, SubjectRegex: regex}

		return r
	}
	for _, c := range []struct {
		r    Rule
		want string
	}{
		{
			keyless("https://github.com/chainguard-images/images/.github/workflows/"+
				"release.yaml@refs/heads/main", ""),
			"keyless, by `chainguard-images/images`'s `release.yaml`",
		},
		{
			keyless("", `^https://github\.com/siderolabs/talos/\.github/workflows/`+
				`ci\.yaml@refs/tags/v[0-9]+$`),
			"keyless, by `siderolabs/talos`'s `ci.yaml`",
		},
		{Rule{Skip: true}, "unsigned: its digest alone"},
		{
			keyless("", `(@siderolabs\.com$|`+
				`^releasemgr-svc@talos-production\.iam\.gserviceaccount\.com$)`),
			"keyless, by an `accounts.google.com` identity",
		},
	} {
		if got := Signer(c.r); got != c.want {
			t.Errorf("Signer = %q, want %q", got, c.want)
		}
	}
}

// TestSource checks that an image setter, with or without a suffix, governs its
// image, a release asset setter its repository, a CodeRabbit archive setter,
// with or without a suffix, its release directory, and any other setter
// nothing.
func TestSource(t *testing.T) {
	for setter, want := range map[string]string{
		wolfiBase: wolfiBase,
		"ghcr.io/siderolabs/kubelet?name:tag@digest": "ghcr.io/siderolabs/kubelet",
		talosAsset: talosRepo,
		"https://github.com/siderolabs/talos.git": "",
		"https://packages.wolfi.dev/os?name=git":  "",
		crArchive:                                 crReleases,
		crArchive + ":tag":                        crReleases,
		crArchive + "@digest":                     crReleases,
		"https://cli.coderabbit.ai/releases/0.9.9/coderabbit-linux-x64.zip": "",
	} {
		got, ok := Source(setter)
		if got != want || ok != (want != "") {
			t.Errorf("Source(%q) = %q, %v; want %q", setter, got, ok, want)
		}
	}
}
