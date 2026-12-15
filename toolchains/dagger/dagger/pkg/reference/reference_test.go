// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reference

import (
	"strings"
	"testing"
	"time"
)

// The parts the tests repeat. Each reference a test parses is spelled out
// whole, so it reads as written, except where a checksum would run it past a
// line.
const (
	repository = "github.com/owner/name"
	revision   = "48f7875b0c1d"
	checksum   = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

func TestParseWrites(t *testing.T) {
	when, err := time.Parse(timeLayout, "20261214093000")
	if err != nil {
		t.Fatal(err)
	}

	for text, want := range map[string]Reference{
		"code:github.com/owner/name//pkg/tree#Files.Glob": {
			Kind: Code, Repository: repository, Path: "pkg/tree", Anchor: "Files.Glob",
		},
		"decision:github.com/owner/name//releases-are-cut-weekly": {
			Kind: Decision, Repository: repository,
			Path: "releases-are-cut-weekly",
		},
		"rule:github.com/owner/name//.golangci.yml#lll@sha256:" + checksum: {
			Kind: Rule, Repository: repository, Path: ".golangci.yml", Anchor: "lll",
			Stamp: Stamp{Digest: checksum},
		},
		"code:gitlab.com/group/sub/project//cmd/x.go#main@20261214093000-48f7875b0c1d": {
			Kind: Code, Repository: "gitlab.com/group/sub/project", Path: "cmd/x.go",
			Anchor: "main", Stamp: Stamp{Time: when, Commit: revision},
		},
		"code:git.example.com:8443/team/name//x": {
			Kind: Code, Repository: "git.example.com:8443/team/name", Path: "x",
		},
		"decision://releases-are-cut-weekly#decision": {
			Kind: Decision, Path: "releases-are-cut-weekly", Anchor: "decision",
		},
		"issue:#2026-12-14-cache-split": {Kind: Issue, Anchor: "2026-12-14-cache-split"},
		"issue:github.com/owner/name#v1.2_beta": {
			Kind: Issue, Repository: repository, Anchor: "v1.2_beta",
		},
		"issue:github.com/owner/name#250": {
			Kind: Issue, Repository: repository, Anchor: "250",
		},
		"upstream:github.com/dagger/dagger#11072@20261214093000-48f7875b0c1d": {
			Kind: Upstream, Repository: "github.com/dagger/dagger", Anchor: "11072",
			Stamp: Stamp{Time: when, Commit: revision},
		},
	} {
		got, err := Parse(text)
		if err != nil {
			t.Fatal(err)
		}

		if got != want {
			t.Errorf("Parse(%q) = %+v, want %+v", text, got, want)
		}

		if s := got.String(); s != text {
			t.Errorf("Parse(%q).String() = %q", text, s)
		}
	}
}

func TestLiveAndEvidence(t *testing.T) {
	live := Reference{Stamp: Stamp{Digest: checksum}}
	evidence := Reference{Stamp: Stamp{Commit: revision}}
	neither := Reference{}

	if !live.Live() || live.Evidence() {
		t.Errorf("digest stamp: Live %v, Evidence %v", live.Live(), live.Evidence())
	}

	if evidence.Live() || !evidence.Evidence() {
		t.Errorf("commit stamp: Live %v, Evidence %v", evidence.Live(), evidence.Evidence())
	}

	if neither.Live() || neither.Evidence() {
		t.Error("no stamp: want neither live nor evidence")
	}
}

func TestIn(t *testing.T) {
	relative, err := Parse("rule://.golangci.yml#lll")
	if err != nil {
		t.Fatal(err)
	}

	named := relative.In("github.com/dagger/dagger")
	if got := named.String(); got != "rule:github.com/dagger/dagger//.golangci.yml#lll" {
		t.Errorf("In = %q", got)
	}

	if again := named.In(repository); again != named {
		t.Errorf("In on a named repository = %+v, want it unchanged", again)
	}

	if relative.Repository != "" {
		t.Errorf("In changed its receiver to %+v", relative)
	}
}

func TestParseRefuses(t *testing.T) {
	for _, text := range []string{
		"",
		"code",
		"commit:github.com/owner/name//x",
		"code:",
		"code:github.com",
		"code:github/owner//x",
		"code:GitHub.com/owner//x",
		"code:github.com//owner",
		"code:github.com/owner/name",
		"code:github.com/owner/name//",
		"code:github.com/owner/name//a//b",
		"code:github.com/owner/name//a/../b",
		"code:github.com/owner/name//a/./b",
		"code:github.com/owner/name//a b",
		"code:github.com/owner/name//x#",
		"code:github.com/owner/name//x#L12",
		"code:github.com/owner/name//x#L12-L20",
		"code:github.com/owner/name//x#3.2",
		"code:github.com/owner/name//x#a#b",
		"code:github.com/owner/name//x@",
		"code:github.com/owner/name//x@sha256:" + checksum[1:],
		"code:github.com/owner/name//x@sha256:" + strings.ToUpper(checksum),
		"code:github.com/owner/name//x@sha512:" + checksum,
		"code:github.com/owner/name//x@48f7875b0c1d",
		"code:github.com/owner/name//x@2026121409300-48f7875b0c1d",
		"code:github.com/owner/name//x@20261314093000-48f7875b0c1d",
		"code:github.com/owner/name//x@20261214093000-8f7875b0c1d",
		"code:github.com/owner/name//x@20261214093000-" + checksum + "0",
		"code:github.com/owner/name//x@a@b",
		"issue:github.com/owner/name",
		"issue:github.com/owner/name#",
		"issue:github.com/owner/name#0250",
		"issue:#2026-12-14-cache-sp…",
		"issue:#2026-12-14-cache-sp...",
		"issue:#-cache-split",
		"upstream:#11072",
		"code:#Files",
		"code:///x",
		"rule:",
		"decision://docs/decisions/0014-releases.md",
		"decision://0014-releases-are-cut-weekly",
		"decision://Releases",
		"issue:github.com/owner/name//x#250",
		"issue:github.com/owner/name//#250",
		"issue:github.com/owner/name#250@sha256:" + checksum,
	} {
		if r, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) = %+v, want an error", text, r)
		}
	}
}

func TestFind(t *testing.T) {
	text := "Implements code:github.com/owner/name//pkg/tree#Files.\n" +
		"See (issue:github.com/owner/name#250) and `upstream:github.com/dagger/dagger#11072`.\n" +
		"Typo: decision:github.com/owner/name/docs/0014.md, in https://example.com/code:x."

	found, errs := Find(text)

	want := []string{
		"code:github.com/owner/name//pkg/tree#Files",
		"issue:github.com/owner/name#250",
		"upstream:github.com/dagger/dagger#11072",
	}
	if len(found) != len(want) {
		t.Fatalf("found %v, want %v", found, want)
	}

	for i := range found {
		got := found[i].String()
		if got != want[i] {
			t.Errorf("found[%d] = %q, want %q", i, got, want[i])
		}

		if !strings.HasPrefix(text[found[i].Offset:], want[i]) {
			t.Errorf("found[%d] at offset %d, which starts %q", i, found[i].Offset,
				text[found[i].Offset:])
		}
	}

	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "decision:") {
		t.Errorf("errors %v, want one, for the decision typo", errs)
	}
}

// FuzzParse checks that every text Parse accepts writes back unchanged, so a
// reference has one spelling.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"code:github.com/owner/name//pkg/tree#Files.Glob",
		"rule:github.com/owner/name//.golangci.yml#lll@sha256:" + checksum,
		"decision:github.com/owner/name//d@20261214093000-48f7875b0c1d",
		"issue:#2026-12-14-cache-split",
		"code:github.com/owner/name//x#L12",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		r, err := Parse(text)
		if err != nil {
			return
		}

		written := r.String()
		if written != text {
			t.Errorf("Parse(%q).String() = %q", text, written)
		}

		again, err := Parse(written)
		if err != nil || again != r {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", written, again, err, r)
		}
	})
}
