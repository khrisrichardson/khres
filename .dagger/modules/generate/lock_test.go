// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	modulesources "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/sources"
)

// The pins the Lock tests read, beside installs_test.go's and
// sources_test.go's: an image, a release's assets by pattern and by name, and
// a file no package ecosystem names.
const (
	lockDigest = "11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e"
	imagePin   = "GHCR_IO_SIDEROLABS_TALOS: v1.14.8@sha256:" + lockDigest +
		" # kpt-set: ${ghcr.io/siderolabs/talos}"
	shellcheckSetter = "https://github.com/koalaman/shellcheck/releases/latest/download/" +
		"shellcheck-*.linux.x86_64.tar.gz"
	shellcheckPins = "SHELLCHECK: v0.12.0@sha256:" + lockDigest + " # kpt-set: ${" +
		shellcheckSetter + "}\n" +
		"SHELLCHECK_ASSET: shellcheck-v0.12.0.linux.x86_64.tar.gz # kpt-set: ${" +
		shellcheckSetter + "?asset}"
	codeqlPin = "CODEQL: codeql-bundle-v2.27.6@sha256:" + lockDigest + " # kpt-set: " +
		"${https://github.com/github/codeql-action/releases/latest/download/" +
		"codeql-bundle-go-linux64.tar.zst}"
	downloadPurl = "pkg:generic/tool-linux-x64.zip?download_url=" +
		"https:%2F%2Fcli.example.dev%2Freleases%2Flatest%2Ftool-linux-x64.zip"
	downloadPin = "TOOL: 0.9.9@sha256:" + lockDigest +
		" # kpt-set: ${https://cli.example.dev/releases/latest/tool-linux-x64.zip}"
)

// Each form of value env.yaml pins today locks as its source's entry.
func TestLockOf(t *testing.T) {
	l, err := lockOf(lines(gitPin, sourcePin, imagePin, shellcheckPins, codeqlPin, downloadPin))
	if err != nil {
		t.Fatal(err)
	}

	got, err := modulesources.MarshalLock("", l)
	if err != nil {
		t.Fatal(err)
	}

	want := `sources:
- purl: pkg:apk/wolfi/git
  version: 2.52.0-r0
- purl: ` + downloadPurl + `
  version: 0.9.9
  digest:
    sha256: ` + lockDigest + `
- purl: pkg:github/github/codeql-action
  version: codeql-bundle-v2.27.6
  assets:
  - name: codeql-bundle-go-linux64.tar.zst
    pattern: codeql-bundle-go-linux64.tar.zst
    digest:
      sha256: ` + lockDigest + `
- purl: pkg:github/koalaman/shellcheck
  version: v0.12.0
  assets:
  - name: shellcheck-v0.12.0.linux.x86_64.tar.gz
    pattern: shellcheck-*.linux.x86_64.tar.gz
    digest:
      sha256: ` + lockDigest + `
- purl: pkg:github/siderolabs/talos
  version: ` + talosRef + `
  digest:
    gitCommit: ` + talosCommit + `
- purl: pkg:oci/talos?repository_url=ghcr.io%2Fsiderolabs%2Ftalos
  version: v1.14.8
  digest:
    sha256: ` + lockDigest + `
`
	if got != want {
		t.Errorf("lockOf() =\n%s\nwant\n%s", got, want)
	}
}

// What a lock cannot say faithfully fails rather than being dropped.
func TestLockOfRefuses(t *testing.T) {
	for _, c := range []struct{ name, env string }{
		{name: "two versions", env: lines(gitPin,
			"GIT_TOO: 2.53.0-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}")},
		{name: "two digests", env: lines(imagePin, strings.Replace(imagePin, lockDigest,
			strings.Repeat("0", 64), 1))},
		{name: "names no source", env: lines("ROOT: x # kpt-set: ${go.mod}")},
	} {
		if _, err := lockOf(c.env); err == nil {
			t.Errorf("%s: lockOf() did not refuse it", c.name)
		}
	}
}
