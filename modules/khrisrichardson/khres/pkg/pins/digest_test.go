// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

func TestSplitDigest(t *testing.T) {
	const tag = "v1.2.3"

	var (
		sha1   = strings.Repeat("a", 40)
		sha256 = strings.Repeat("b", 64)
	)
	for value, want := range map[string][2]string{
		tag + "@sha1:" + sha1:     {tag, "sha1:" + sha1},
		tag + "@sha256:" + sha256: {tag, "sha256:" + sha256},
	} {
		gotTag, digest, err := pins.SplitDigest(value)
		if err != nil || gotTag != want[0] || digest != want[1] {
			t.Errorf("SplitDigest(%q) = %q, %q, %v; want %q, %q",
				value, gotTag, digest, err, want[0], want[1])
		}
	}

	for _, value := range []string{
		tag,
		"@sha1:" + sha1,
		tag + "@" + sha1,
		tag + "@md5:" + sha1,
		tag + "@sha1:" + sha256,
		tag + "@sha256:" + sha1,
		tag + "@sha1:" + strings.ToUpper(sha1),
		tag + "@sha1:" + strings.Repeat("g", 40),
	} {
		if gotTag, digest, err := pins.SplitDigest(value); err == nil {
			t.Errorf("SplitDigest(%q) = %q, %q; want an error", value, gotTag, digest)
		}
	}
}

func TestPinnedCommit(t *testing.T) {
	const (
		setter = "https://github.com/siderolabs/importvet.git"
		commit = "0123456789abcdef0123456789abcdef01234567"
		pin    = "GITHUB_COM_SIDEROLABS_IMPORTVET_GIT: v0.2.0@sha1:" + commit +
			" # kpt-set: ${" + setter + "}@sha1:${" + setter + "?ref/hash/string}\n"
	)

	tag, got, err := pins.PinnedCommit([]byte(pin), setter)
	if err != nil || tag != "v0.2.0" || got != commit {
		t.Errorf("PinnedCommit() = %q, %q, %v; want v0.2.0, %s", tag, got, err, commit)
	}

	for why, env := range map[string]string{
		"a bare tag": "GITHUB_COM_SIDEROLABS_IMPORTVET_GIT: v0.2.0 # kpt-set: ${" + setter + "}\n",
		"twice":      pin + pin,
		"another setter": strings.ReplaceAll(pin, setter,
			"https://github.com/siderolabs/conform.git"),
		"a short commit": strings.Replace(pin, commit, commit[:7], 1),
	} {
		if tag, got, err := pins.PinnedCommit([]byte(env), setter); err == nil {
			t.Errorf("PinnedCommit read %s as %q, %q", why, tag, got)
		}
	}
}

func TestPinnedDigest(t *testing.T) {
	const (
		setter = "https://github.com/org/repo/releases/latest/download/tool-linux-amd64"
		digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	)

	env := []byte("GITHUB_COM_ORG_REPO: v1.0.0@" + digest + " # kpt-set: ${" + setter + "}\n")

	tag, got, err := pins.PinnedDigest(env, setter)
	if err != nil || tag != "v1.0.0" || got != digest {
		t.Errorf("PinnedDigest() = %q, %q, %v; want v1.0.0, %s", tag, got, err, digest)
	}

	short := []byte("GITHUB_COM_ORG_REPO: v1.0.0@sha256:aa # kpt-set: ${" + setter + "}\n")
	if tag, got, err := pins.PinnedDigest(short, setter); err == nil {
		t.Errorf("PinnedDigest read a short digest as %q, %q", tag, got)
	}
}
