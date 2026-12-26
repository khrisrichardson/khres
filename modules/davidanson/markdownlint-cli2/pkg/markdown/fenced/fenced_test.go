// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fenced

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

const (
	bash = "bash"
	sh   = "sh"
	// empty is a block with no body.
	empty = "```sh\n```\n"
	// one is the body of most blocks the tests read, and other what they write there.
	one   = "a\n"
	other = "x\n"
	// tabbed is a body with a tab, as shfmt indents by default.
	tabbed = "if a\n\tb\n"
)

// shells are the languages the tests ask for.
var shells = []string{bash, sh}

// A block is what CommonMark says one is, with the code as it reads it and the line
// that code starts on, and its language is its info string's first word.
func TestBlocks(t *testing.T) {
	type want struct {
		language, body string
		line           int
	}

	for name, c := range map[string]struct {
		in   string
		want []want
	}{
		"two, and one of another language": {
			"# T\n\n```bash\na\n```\n\n```yaml\nk: v\n```\n\n```sh\nb\n```\n",
			[]want{{bash, one, 4}, {sh, "b\n", 12}},
		},
		"in a list": {
			"- item\n\n  ```sh\n  a\n\n    b\n  ```\n", []want{{sh, "a\n\n  b\n", 4}},
		},
		"on a list's marker": {"1. ```sh\n   a\n   ```\n", []want{{sh, one, 2}}},
		"in a quote":         {"> ```sh\n> a\n>\n> b\n> ```\n", []want{{sh, "a\n\nb\n", 2}}},
		"indented":           {"  ```sh\n  a\n b\n    c\n  ```\n", []want{{sh, "a\nb\n  c\n", 2}}},
		"tildes":             {"~~~sh\na\n```\n~~~\n", []want{{sh, "a\n```\n", 2}}},
		"four backticks":     {"````sh\n```\na\n````\n", []want{{sh, "```\na\n", 2}}},
		"a body line that starts with a backtick": {
			"```sh\n`a`\nb\n```\n", []want{{sh, "`a`\nb\n", 2}},
		},
		"a closing fence with spaces after it": {"```sh\na\n```  \nb\n", []want{{sh, one, 2}}},
		"words after the language":             {"```sh title=\"x\"\na\n```\n", []want{{sh, one, 2}}},
		"a space before the language, in capitals": {
			"``` Bash\na\n```\n", []want{{bash, one, 2}},
		},
		"an open fence at the end":            {"```sh\na", []want{{sh, one, 2}}},
		"an open fence with nothing below it": {"```sh", []want{{sh, "", 2}}},
		"an empty block":                      {empty, []want{{sh, "", 2}}},
		"a language that starts with one":     {"```shell-session\na\n```\n\n```shx\na\n```\n", nil},
		"no language":                         {"```\nsh\n```\n", nil},
		"a block in a block":                  {"````text\n```sh\na\n```\n````\n", nil},
		"a comment":                           {"<!--\n```sh\na\n```\n-->\n", nil},
		"indented code":                       {"    ```sh\n    a\n    ```\n", nil},
	} {
		got := Blocks(c.in, shells...)
		if len(got) != len(c.want) {
			t.Errorf("%s: %d blocks, want %d: %+v", name, len(got), len(c.want), got)

			continue
		}

		for i, w := range c.want {
			if g := got[i]; g.Language != w.language || g.Body != w.body || g.Line != w.line {
				t.Errorf("%s: block %d = %+v, want %+v", name, i, g, w)
			}
		}
	}
}

// Splice replaces each block's body, by its index, puts back what indents or quotes it,
// and leaves everything else as it was.
func TestSplice(t *testing.T) {
	for name, c := range map[string]struct{ in, body, want string }{
		"two blocks": {
			"```bash\na  # one\n```\n\n```yaml\nk: v\n```\n\n```sh\nb\n```\nend",
			"s#\n",
			"```bash\ns0\n```\n\n```yaml\nk: v\n```\n\n```sh\ns1\n```\nend",
		},
		"in a list, with more lines": {
			"- item\n\n  ```sh\n  a\n  ```\n\n  text\n", "x\n\n  y\n",
			"- item\n\n  ```sh\n  x\n\n    y\n  ```\n\n  text\n",
		},
		"in a nested quote": {
			"> 1. ```sh\n>    a\n>    ```\n", "x\n\ny\n", "> 1. ```sh\n>    x\n>\n>    y\n>    ```\n",
		},
		"lines out of a fence's indent": {
			"  ```sh\n a\n  b\nc\n  ```\n", other, "  ```sh\n  x\n  ```\n",
		},
		"after a tab": {"-\t```sh\n\ta\n\t```\n", "x\ny\n", "-\t```sh\n\tx\n\ty\n\t```\n"},
		"a tab that is part of the code": {
			"- ```sh\n\ta\n  ```\n", other, "- ```sh\n  x\n  ```\n",
		},
		"a body that starts with a tab": {
			"- ```sh\n  a\n  ```\n", tabbed, "- ```sh\n  if a\n  \tb\n  ```\n",
		},
		"a body with a tab, in a quote": {
			"> ```sh\n> a\n> ```\n", tabbed, "> ```sh\n> if a\n> \tb\n> ```\n",
		},
		"a body with a tab, in a numbered list": {
			"10. ```sh\n    a\n    ```\n", tabbed, "10. ```sh\n    if a\n    \tb\n    ```\n",
		},
		"tabs that are part of the code, in a list in a quote": {
			"> 1. ```sh\n> \t\ta\n>    ```\n", other, "> 1. ```sh\n>    x\n>    ```\n",
		},
		"to nothing":               {"```sh\na\n```\n", "", empty},
		"from nothing":             {empty, one, "```sh\na\n```\n"},
		"an open fence at the end": {"```sh\na", "b\n", "```sh\nb\n"},
		"no block":                 {"text\n", other, "text\n"},
	} {
		got, err := Splice(c.in, shells, func(i int, _ string) (string, error) {
			return strings.ReplaceAll(c.body, "#", strconv.Itoa(i)), nil
		})
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, c.want)
		}
	}
}

// A block whose body stays the same is left as it is, however it is laid out.
func TestSpliceUnchanged(t *testing.T) {
	in := "- item\n\n  ```sh\n  a\n  \n   b\n  ```\n\n" +
		"  ```sh\n c\nd\n```\n\n>```bash\n> e\n>```\n~~~sh\nf"

	got, err := Splice(in, shells, func(_ int, body string) (string, error) { return body, nil })
	if err != nil || got != in {
		t.Errorf("got %q, %v, want %q", got, err, in)
	}
}

// Each block whose body fails is an error naming the line of its fence, as is one whose
// new body its fence can't hold.
func TestSpliceFails(t *testing.T) {
	in := "# T\n\n```bash\na\n```\n\n- ```sh\n  b\n  ```\n"

	_, err := Splice(in, shells, func(int, string) (string, error) {
		return "", errors.New("does not parse")
	})
	if err == nil || err.Error() != "line 3: does not parse\nline 7: does not parse" {
		t.Errorf("blocks that do not format = %v, want both by line", err)
	}

	for _, body := range []string{"x\n```\ny\n", "```\n", "no newline"} {
		got, err := Splice(in, shells, func(i int, was string) (string, error) {
			if i == 0 {
				return was, nil
			}

			return body, nil
		})
		if err == nil || !strings.Contains(err.Error(), "line 7: its fence can't hold") {
			t.Errorf("Splice of %q = %q, %v, want an error at line 7", body, got, err)
		}
	}
}
