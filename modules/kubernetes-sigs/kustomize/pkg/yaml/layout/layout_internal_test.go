// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"
)

// Format writes two spaces deep, with sequences at their parent key's
// indentation, and keeps comments, key order and literal blocks.
func TestFormat(t *testing.T) {
	in := "---\n# Head.\nz:\n    items:\n        - a # kpt-set: ${a}\n        - b\n" +
		"a: |\n    one\n    two\n"
	want := "# Head.\nz:\n  items:\n  - a # kpt-set: ${a}\n  - b\na: |\n  one\n  two\n"

	got, err := Format(in)
	if err != nil || got != want {
		t.Errorf("Format = %q, %v; want %q", got, err, want)
	}
}

// What kyaml would change of a stream of resources stays, and so does YAML
// already laid out.
func TestFormatKeeps(t *testing.T) {
	for name, in := range map[string]string{
		"a List":               "apiVersion: v1\nkind: List\nitems:\n- kind: A\n- kind: B\n",
		"a ResourceList":       "kind: ResourceList\nitems: []\nfunctionConfig: {a: 1}\n",
		"a bare sequence":      "- a\n- b: 1\n",
		"an index annotation":  "metadata:\n  annotations:\n    config.kubernetes.io/index: '3'\n",
		"scalars as written":   "a: 012\nb: on\nc: \"on\"\nd: 1.0\ne: .nan\nf: ~\ng:\n",
		"an anchor and alias":  "a: &x {b: 1}\nc:\n  <<: *x\n",
		"a file with nothing":  "",
		"a file with comments": "# Only a comment.\n",
		"several documents":    "a: 1\n---\nb: 2\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := Format(in); err != nil || got != in {
				t.Errorf("Format = %q, %v; want %q", got, err, in)
			}
		})
	}
}

// YAML that does not parse, or that kyaml writes without one of its documents,
// is an error.
func TestFormatRefuses(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"no YAML", "k: [\n", "yaml:"},
		{"an empty document", "a: 1\n---\n---\nb: 2\n", "it holds 3 documents, and would hold 2"},
		// kyaml adds an empty line before the comment each time.
		{"YAML never laid out", "a: >\n\n b\n#c\n", "would change it again"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Format(c.in)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Format = %q, %v; want an error that holds %q", got, err, c.want)
			}
		})
	}
}

// atItem is where TestFormatGuard's YAML has the first item of its sequence.
const atItem = "line 3"

// A rewrite that changes anything but the layout is refused, whatever writes
// it, and one that changes the layout alone is not.
func TestFormatGuard(t *testing.T) {
	const in = "a: &x s # Why.\nb:\n- *x\n- \"2\"\n"

	for _, c := range []struct{ name, out, want string }{
		{"the layout alone", "a: &x s # Why.\nb: [*x, '2']\n", ""},
		{"a value", "a: &x s # Why.\nb:\n- *x\n- \"3\"\n", "line 4"},
		{"a value's type", "a: &x s # Why.\nb:\n- *x\n- 2\n", "line 4"},
		{"a key's order", "b:\n- &x s\n- \"2\"\na: *x # Why.\n", "line 1"},
		{"an item gone", "a: &x s # Why.\nb:\n- *x\n", atItem},
		{"an alias", "a: &x s # Why.\nb:\n- x\n- \"2\"\n", atItem},
		{"an anchor", "a: &y s # Why.\nb:\n- *y\n- \"2\"\n", "line 1"},
		{"a kind", "a: &x s # Why.\nb: {c: *x, d: \"2\"}\n", atItem},
		{"a comment", "a: &x s\nb:\n- *x\n- \"2\"\n", `comment "# Why."`},
		{"a document", in + "---\nc: 3\n", "it holds 1 documents, and would hold 2"},
		{"no YAML", "a: [\n", "does not parse"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := onlyLayout(in, func(string) (string, error) { return c.out, nil })

			switch {
			case c.want == "" && (err != nil || got != c.out):
				t.Errorf("onlyLayout = %q, %v; want %q", got, err, c.out)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Errorf("onlyLayout = %q, %v; want an error that holds %q", got, err, c.want)
			}
		})
	}
}

// FuzzFormat checks that what Format writes is laid out already: formatting it
// again changes nothing.
func FuzzFormat(f *testing.F) {
	for _, seed := range []string{
		"a: 1\n", "a:\n    - b # c\n", "a: |\n    b\n", "a: >\n  b\n  c\n", "- a\n", "# a\n",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, in string) {
		once, err := Format(in)
		if err != nil {
			t.Skip()
		}

		if twice, err := Format(once); err != nil || twice != once {
			t.Errorf("Format(%q) = %q, then %q, %v", in, once, twice, err)
		}
	})
}
