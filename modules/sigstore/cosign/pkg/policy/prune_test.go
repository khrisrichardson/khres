// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

const pruneInput = `# The file's own comment.
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
# The first rule's comment.
- image: ghcr.io/siderolabs/*
  keyless:
    issuer: https://token.actions.githubusercontent.com
# The second rule's comment,
# on two lines.
- image: github.com/siderolabs/talos
  skip: true
# The third rule's comment.
- image: ghcr.io/*
  skip: true
`

// TestGoverning checks that a rule governs only the refs it is first to match.
func TestGoverning(t *testing.T) {
	rules, err := policy.Parse(pruneInput)
	if err != nil {
		t.Fatal(err)
	}

	got := policy.Governing(rules, []string{
		"ghcr.io/siderolabs/kubelet@sha256:01", "ghcr.io/siderolabs/installer@sha256:02",
		"docker.io/library/alpine@sha256:03",
	})
	if len(got) != 1 || got[0].Image != "ghcr.io/siderolabs/*" {
		t.Errorf("Governing = %+v, want only ghcr.io/siderolabs/*", got)
	}
}

// A rule is told from another by its file and its line, and what governs is in the order of
// the lines, whatever the order of the refs.
func TestGoverningTwoFiles(t *testing.T) {
	const hub = "docker.io/*"

	rules := []policy.Rule{
		{File: "a.yaml", Line: 3, Image: hub},
		{File: "a.yaml", Line: 5, Image: "ghcr.io/*"},
		{File: "nodes.yaml", Line: 5, Image: "*"},
	}

	got := policy.Governing(rules, []string{"ghcr.io/o/r", "docker.io/library/alpine"})
	if len(got) != len(rules) || got[0].Image != hub {
		t.Errorf("Governing = %+v, want the three rules, that of line 3 first", got)
	}
}

// A file with no document of the kind, or with one that has no list of rules, is refused, and
// the error says which it lacks.
func TestPruneRefuses(t *testing.T) {
	const (
		config  = "kind: ImageVerificationConfig\n"
		noKind  = "no ImageVerificationConfig document"
		noRules = "no rules sequence"
	)

	for contents, want := range map[string]string{
		"":                         noKind,
		"# a comment\n":            noKind,
		"- kind\n":                 noKind,
		"kind\n":                   noKind,
		"kind: x\nrules: []\n":     noKind,
		config:                     noRules,
		config + "rules: {a: b}\n": noRules,
		config + "rules: [a]\n":    "line 2",
		config + "---\n{\n":        "read the policy",
	} {
		_, _, err := policy.Prune(contents, func(policy.Rule) bool { return false })
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Prune(%q) = %v; want an error that says %q", contents, err, want)
		}
	}
}

// Every document of a file is kept, wherever that of the rules is, and a rule is taken from
// the document it is in, at the line Parse gives it.
func TestPruneDocuments(t *testing.T) {
	notB := func(r policy.Rule) bool { return r.Image != "b" }

	const (
		next  = "---\n"
		other = "# Another kind, with rules of its own.\nkind: Other\nrules:\n- image: b\n"
		one   = "kind: ImageVerificationConfig\nrules:\n- image: a\n"
		both  = one + "- image: b\n"
	)

	for name, c := range map[string]struct {
		contents, want string
		line           int
	}{
		"the rules first":     {both + next + other, one + next + other, 4},
		"the rules second":    {other + next + both, other + next + one, 9},
		"rules in both":       {one + next + both, one + next + one, 8},
		"between two of them": {other + next + both + next + other, other + next + one + next + other, 9},
	} {
		got, dropped, err := policy.Prune(c.contents, notB)
		if err != nil || got != c.want {
			t.Errorf("%s: Prune = %v,\n%s\nwant\n%s", name, err, got, c.want)
		}

		rules, err := policy.Parse(c.contents)
		if err != nil {
			t.Fatal(err)
		}

		if len(dropped) != 1 || dropped[0].Line != c.line || !slices.Contains(rules, dropped[0]) {
			t.Errorf("%s: dropped = %+v, want the rule at line %d, as Parse reads it",
				name, dropped, c.line)
		}
	}

	_, dropped, err := policy.Prune(both+next+both, notB)
	if err != nil || len(dropped) != 2 || dropped[0].Line != 4 || dropped[1].Line != 9 {
		t.Errorf("one rule of each document: dropped = %+v, %v; want lines 4 and 9", dropped, err)
	}
}

// TestPrune checks that Prune drops a rule with its comment, keeps the rest
// as written, and leaves a file it drops nothing from untouched.
func TestPrune(t *testing.T) {
	const talos = "github.com/siderolabs/talos"

	got, dropped, err := policy.Prune(pruneInput, func(r policy.Rule) bool { return r.Image != talos })
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Replace(pruneInput, `# The second rule's comment,
# on two lines.
- image: github.com/siderolabs/talos
  skip: true
`, "", 1)
	if got != want {
		t.Errorf("Prune =\n%s\nwant\n%s", got, want)
	}

	if len(dropped) != 1 || dropped[0].Image != talos || dropped[0].Line != 11 {
		t.Errorf("dropped = %+v, want the rule for %s at line 11", dropped, talos)
	}

	// Written again, the file would lose its blank line.
	const spaced = "\n" + pruneInput

	same, dropped, err := policy.Prune(spaced, func(policy.Rule) bool { return true })
	if err != nil || same != spaced || dropped != nil {
		t.Errorf("Prune keeping all = %q, %v, %v", same, dropped, err)
	}
}

<<<<<<< 5f13890c206fb7f1c069b097bf6446dca144f3ab
// A policy whose every rule was dropped is read again, as one that holds none, and a second
// prune leaves it as it is. One with no list of rules is refused, since it may be misspelled.
func TestPruneToNone(t *testing.T) {
	const file = "policy.yaml"

	none := func(policy.Rule) bool { return false }

	left, dropped, err := policy.Prune(pruneInput, none)
	if err != nil || len(dropped) == 0 {
		t.Fatalf("Prune = %v, %v; want rules dropped", dropped, err)
	}

	rules, err := policy.Read([]string{file}, func(string) (string, error) { return left, nil })
	if err != nil || len(rules) != 0 {
		t.Errorf("Read = %v, %v; want no rule of\n%s", rules, err, left)
	}

	if again, _, err := policy.Prune(left, none); err != nil || again != left {
		t.Errorf("Prune again = %v,\n%s\nwant\n%s", err, again, left)
	}

	for _, contents := range []string{
		"kind: " + policy.Kind + "\n", "kind: " + policy.Kind + "\nrules:\n", "kind: Other\nrules: []\n",
	} {
		_, err := policy.Read([]string{file}, func(string) (string, error) { return contents, nil })
		if err == nil || !strings.Contains(err.Error(), file+" has no") {
			t.Errorf("Read = %v, want %q refused", err, contents)
=======
// TestPrune_Every checks that Read takes a policy that Prune dropped every rule of, which the
// generator reads the next time it runs, and still refuses one that has no list of rules.
func TestPrune_Every(t *testing.T) {
	pruned, dropped, err := policy.Prune(pruneInput, func(policy.Rule) bool { return false })
	if err != nil || len(dropped) != 3 {
		t.Fatalf("Prune dropped %d rules, %v; want all 3", len(dropped), err)
	}

	head, _, _ := strings.Cut(pruneInput, "rules:")

	for contents, refused := range map[string]bool{
		pruned: false, head + "rules: []\n": false, head: true, head + "rules:\n": true,
		"kind: Other\nrules: []\n": true, "": true,
	} {
		rules, err := policy.Read([]string{"verification.yaml"}, func(string) (string, error) {
			return contents, nil
		})
		if (err != nil) != refused || len(rules) != 0 {
			t.Errorf("Read of %q = %v, %v; want it refused: %t", contents, rules, err, refused)
>>>>>>> b1eaed41bde4539fd215143e84d7575b34914061
		}
	}
}
