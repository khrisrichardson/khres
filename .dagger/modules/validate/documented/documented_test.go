// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package documented_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/validate/documented"
)

// An install needs a full commit or a variable for one, however it is written.
func TestJudge(t *testing.T) {
	const (
		module = "github.com/khrisrichardson/khres/modules/a/b"
		commit = "0123456789abcdef0123456789abcdef01234567"
	)

	for name, tc := range map[string]struct {
		shown string
		// line is that of the module found with no commit, and zero for none.
		line     int
		examined bool
	}{
		"a source":               {"```toml\nsource = \"" + module + "\"\n```\n", 2, true},
		"a source at a commit":   {"source = \"" + module + "@" + commit + "\" # a\n", 0, true},
		"a source at a branch":   {"source = '" + module + "@main'\n", 1, true},
		"a shortened commit":     {"source = \"" + module + "@0123456\"\n", 1, true},
		"another project's":      {"source = \"github.com/a/b\"\n", 0, false},
		"a local source":         {"source = \"modules/a/b\"\n", 0, false},
		"an install":             {"a\ndagger install " + module + "\n", 2, true},
		"an install at a commit": {"dagger install " + module + "@" + commit + "\n", 0, true},
		"a variable":             {"dagger install \"$at/a@$COMMIT\" && ls a/b\n", 0, true},
		"a variable in braces":   {"dagger install \"$at/a@${COMMIT}\"\n", 0, true},
		"no variable of a commit": {
			"dagger install \"$at/a\"\n", 1, true,
		},
		"flags":            {"dagger install --name=a/b -m ./c ./d\n", 0, false},
		"the next line":    {"\ndagger install --name=a \\\n  " + module + "\n", 2, true},
		"inline code":      {"Run `dagger install " + module + "`, and/or wait.\n", 1, true},
		"the command only": {"`dagger install` keeps the comment and/or the line.\n", 0, false},
		"a directory":      {"dagger install modules/a/b /c/d\n", 0, false},
		"a directory with a dot later on": {
			"dagger install modules/a.b/c\n", 0, false,
		},
		"by ssh":            {"dagger install git@github.com:a/b\n", 1, true},
		"by a scheme":       {"dagger install ssh://github.com/a/b\n", 1, true},
		"a host and a port": {"dagger install git:8080/a/b\n", 1, true},
		"a commit that ends a sentence": {
			"Run dagger install " + module + "@" + commit + ". Then (dagger install " + module +
				"@" + commit + ").\n", 0, true,
		},
		"none that ends a sentence": {"Run dagger install " + module + ".\n", 1, true},
		"a flag of dagger's":        {"dagger --silent install " + module + "\n", 1, true},
		"flags with values": {
			"dagger -q --progress plain --workdir=a  install " + module + "\n", 1, true,
		},
		"a flag in the line before": {
			"dagger \\\n  --silent \\\n  install " + module + "\n", 1, true,
		},
		"another command":    {"dagger call install github.com/a/b\n", 0, false},
		"another program":    {"dagger --silent version; brew install github.com/a/b\n", 0, false},
		"a word like it":     {"dagger installs github.com/a/b\n", 0, false},
		"a backslash at end": {"dagger install " + module + " \\", 1, true},
	} {
		got, err := documented.Judge(t.Context(), tree.Files{"a.md": tc.shown, "b.txt": tc.shown})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if examined := len(got.Examined) == 1 && got.Examined[0] == "a.md"; examined != tc.examined {
			t.Errorf("%s: it examined %v", name, got.Examined)
		}

		switch {
		case tc.line == 0 && len(got.Found) != 0, tc.line != 0 && len(got.Found) != 1:
			t.Errorf("%s: it found %+v", name, got.Found)
		case tc.line != 0 && !strings.HasPrefix(got.Found[0].Message, fmt.Sprintf("line %d ", tc.line)):
			t.Errorf("%s: it found %q, want line %d", name, got.Found[0].Message, tc.line)
		}
	}
}
