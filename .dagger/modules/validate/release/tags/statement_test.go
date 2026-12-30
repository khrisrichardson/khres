// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"dagger/validate/release/tags"
)

// bundle returns a Sigstore bundle of statement.
func bundle(statement string) string {
	payload := base64.StdEncoding.EncodeToString([]byte(statement))

	return `{"dsseEnvelope":{"payload":"` + payload + `"}}`
}

// read returns the statement of a bundle of it.
func read(t *testing.T, statement string) *tags.Statement {
	t.Helper()

	s, err := tags.ReadStatement(bundle(statement))
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestReadStatement(t *testing.T) {
	for name, c := range map[string]struct{ bundle, says string }{
		"not JSON":               {bundle: "<html>", says: "read a Sigstore bundle"},
		"no envelope":            {bundle: "{}", says: "it holds no statement"},
		"an envelope of nothing": {bundle: bundle(""), says: "it holds no statement"},
		"no statement in it":     {bundle: bundle("text"), says: "read a statement"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := tags.ReadStatement(c.bundle); err == nil ||
				!strings.Contains(err.Error(), c.says) {
				t.Errorf("ReadStatement = %v, want it to say %q", err, c.says)
			}
		})
	}
}

func TestStatementOf(t *testing.T) {
	const name, hex = "tool-v0.2.0.tar.gz", "abc"

	one := `{"name":"` + name + `","digest":{"sha256":"` + hex + `"}}`
	s := read(t, `{"subject":[`+one+`]}`)

	if !s.Of(name, "sha256:"+hex) {
		t.Error("a statement of the file is not of it")
	}

	if s.Of("tool-v0.10.0.tar.gz", "sha256:"+hex) {
		t.Error("a statement is of another version's file")
	}

	if s.Of(name, "sha256:abd") {
		t.Error("a statement is of another file by the same name")
	}

	if read(t, `{"subject":[`+one+`,`+one+`]}`).Of(name, "sha256:"+hex) {
		t.Error("a statement of two files is of the one")
	}

	if read(t, `{}`).Of(name, "sha256:"+hex) {
		t.Error("a statement of nothing is of the file")
	}

	if got, want := s.Subjects(), name+" map[sha256:"+hex+"]"; got != want {
		t.Errorf("Subjects = %q, want %q", got, want)
	}
}

func TestStatementCommit(t *testing.T) {
	from := func(source string) string {
		return `{"predicate":{"buildDefinition":{"resolvedDependencies":[{"uri":"git+` + source +
			`@refs/heads/main","digest":{"gitCommit":"` + commitA + `"}}]}}}`
	}

	if got, err := read(t, from(repository)).Commit(repository); err != nil || got != commitA {
		t.Errorf("Commit = %q, %v, want %s", got, err, commitA)
	}

	if got, err := read(t, from(repository+"-fork")).Commit(repository); err == nil {
		t.Errorf("Commit = %q for another repository, want an error", got)
	}
}

func TestStatementReleases(t *testing.T) {
	const kind = "https://in-toto.io/attestation/release/v0.2"

	of := func(kind, uri, commit string) *tags.Statement {
		return read(t, `{"predicateType":"`+kind+`","subject":[{"name":"tool.tar.gz"},`+
			`{"uri":"`+uri+`","digest":{"sha1":"`+commit+`"}}]}`)
	}

	const ours = "pkg:github/example/tool@" + first

	for name, c := range map[string]struct {
		statement *tags.Statement
		want      bool
	}{
		"the release":        {of(kind, ours, commitA), true},
		"another commit":     {of(kind, ours, commitB), false},
		"another version":    {of(kind, "pkg:github/example/tool@"+next, commitA), false},
		"another repository": {of(kind, "pkg:github/example/other@"+first, commitA), false},
		"another statement":  {of("https://slsa.dev/provenance/v1", ours, commitA), false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := c.statement.Releases("example/tool", first, commitA); got != c.want {
				t.Errorf("Releases = %t, want %t", got, c.want)
			}
		})
	}
}
