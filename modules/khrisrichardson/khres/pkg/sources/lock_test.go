// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package sources

import (
	"strings"
	"testing"
)

// The digests the tests lock: a sha256 and a SHA-1 commit.
const (
	sha256Value = "11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e"
	commitValue = "e3d06c54ff647f9d532478881b710e6d02f25853"
)

// lockHeader heads the locks the tests write.
const lockHeader = "# A lock.\n"

// lock is a lock of each form an entry takes: a package's version alone, a
// build from source by its commit, an image by its digest, and a release's
// assets.
func lock() *Lock {
	return &Lock{Sources: []Locked{
		{Purl: gitPurl, Version: "2.56.1-r4"},
		{
			Purl: "pkg:github/koalaman/shellcheck", Version: "v0.12.0",
			Assets: []Asset{{
				Name: "shellcheck-v0.12.0.linux.x86_64.tar.gz", Pattern: "shellcheck-*.linux.x86_64.tar.gz",
				Digest: map[string]string{SHA256: sha256Value},
			}},
		},
		{Purl: talosPurl, Version: "v1.14.8", Digest: map[string]string{GitCommit: commitValue}},
		{
			Purl: Image("ghcr.io/siderolabs/talos"), Version: "v1.14.8",
			Digest: map[string]string{SHA256: sha256Value},
		},
	}}
}

// commitDigest is a digest of a commit alone.
func commitDigest() map[string]string {
	return map[string]string{GitCommit: commitValue}
}

func TestLockRoundTrip(t *testing.T) {
	written, err := MarshalLock(lockHeader, lock())
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(written, lockHeader) ||
		!strings.Contains(written, "gitCommit: "+commitValue) ||
		!strings.Contains(written, "\n- purl: "+gitPurl+"\n") {
		t.Errorf("MarshalLock() =\n%s", written)
	}

	read, err := ParseLock(written)
	if err != nil {
		t.Fatal(err)
	}

	again, err := MarshalLock(lockHeader, read)
	if err != nil || again != written {
		t.Errorf("a second round trip gave\n%s, %v", again, err)
	}

	if purls := read.Purls(); len(purls) != 4 || purls[0] != gitPurl {
		t.Errorf("Purls() = %v", purls)
	}
}

func TestLockRefuses(t *testing.T) {
	for name, change := range map[string]func(*Lock){
		"out of order":    func(l *Lock) { l.Sources[0], l.Sources[1] = l.Sources[1], l.Sources[0] },
		"twice":           func(l *Lock) { l.Sources[1] = l.Sources[0] },
		"versioned purl":  func(l *Lock) { l.Sources[0].Purl = gitPurl + "@2.56.1-r4" },
		"no version":      func(l *Lock) { l.Sources[0].Version = "" },
		"unknown digest":  func(l *Lock) { l.Sources[3].Digest = map[string]string{"md5": sha256Value} },
		"short sha256":    func(l *Lock) { l.Sources[3].Digest[SHA256] = sha256Value[:40] },
		"upper-case hex":  func(l *Lock) { l.Sources[3].Digest[SHA256] = strings.ToUpper(sha256Value) },
		"commit of image": func(l *Lock) { l.Sources[3].Digest = commitDigest() },
		"commit of apk":   func(l *Lock) { l.Sources[0].Digest = commitDigest() },
		"assets of apk":   func(l *Lock) { l.Sources[0].Assets = l.Sources[1].Assets },
		"assets and commit": func(l *Lock) {
			l.Sources[1].Digest = map[string]string{GitCommit: commitValue}
		},
		"asset unnamed":    func(l *Lock) { l.Sources[1].Assets[0].Name = "" },
		"asset no pattern": func(l *Lock) { l.Sources[1].Assets[0].Pattern = "" },
		"asset commit": func(l *Lock) {
			l.Sources[1].Assets[0].Digest = map[string]string{GitCommit: commitValue}
		},
		"asset twice": func(l *Lock) {
			l.Sources[1].Assets = append(l.Sources[1].Assets, l.Sources[1].Assets[0])
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := lock()
			change(l)

			if _, err := MarshalLock(lockHeader, l); err == nil {
				t.Error("MarshalLock() did not refuse it")
			}
		})
	}
}

func TestParseLockRefusesUnknownFields(t *testing.T) {
	contents := "sources:\n- purl: " + gitPurl + "\n  version: 1\n  commit: x\n"
	if _, err := ParseLock(contents); err == nil {
		t.Error("ParseLock() read a field a lock does not have")
	}
}
