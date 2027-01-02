// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package steps_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dagger/validate/steps"
)

const (
	document = "docs/first.md"
	pins     = "pins.yaml"
	old      = "a: 1 # pin: pkg:npm/a\n"
	moved    = "a: 2 # pin: pkg:npm/a\n"
	aged     = "14 days"
)

// noCommand is what Of says of a document with no command to run.
const noCommand = "no command"

func TestOf(t *testing.T) {
	for _, tt := range []struct {
		name, document string
		want           []steps.Step
		err            string
	}{
		{
			"a command and two files, each named before it",
			"Edit `a.toml`, not `b.yaml`:\n\n```toml\nx = 1\n```\n\nIn `c.yaml`:\n\n```yaml\n" +
				"y: 2\n```\n\n```bash\nrun it\n```\n",
			[]steps.Step{
				{Line: 4, File: "a.toml", Text: "x = 1\n"},
				{Line: 10, File: "c.yaml", Text: "y: 2\n"},
				{Line: 14, Text: "run it\n"},
			},
			"",
		},
		{
			"a file that is named only after it",
			"```yaml\ny: 2\n```\n\nThat is `c.yaml`.\n\n```bash\nrun\n```\n", nil,
			"line 2: no text before it",
		},
		{noCommand, "In `c.yaml`:\n\n```yaml\ny: 2\n```\n", nil, noCommand},
		{"an example in another language", "```go\nx\n```\n", nil, noCommand},
		{"an example in a list", "- As in:\n\n  ```bash\n  x\n  ```\n", nil, noCommand},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := steps.Of(tt.document)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("Of = %v, want an error that says %q", err, tt.err)
				}

				return
			}

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Of = %+v, %v, want %+v", got, err, tt.want)
			}
		})
	}
}

func TestFollowed_Judge(t *testing.T) {
	guarded := steps.Ended{Status: 1, Output: "written more than 14 days ago"}

	for _, tt := range []struct {
		name       string
		ended      []steps.Ended
		after      string
		guard      steps.Ended
		rule, says string
	}{
		{"all as it must be", []steps.Ended{{}, {}}, moved, guarded, "", ""},
		{
			"a step that fails, and nothing after it",
			[]steps.Ended{{Status: 3, Output: "no\nsuch"}},
			old,
			steps.Ended{},
			steps.RuleFails, "line 7 ended with status 3: no such",
		},
		{"a pin that stays", []steps.Ended{{}, {}}, old, guarded, steps.RuleIdle, pins},
		{
			"a guard that passes",
			[]steps.Ended{{}, {}},
			moved,
			steps.Ended{Output: aged},
			steps.RuleUnguarded, "status 0",
		},
		{
			"a guard that fails for another reason",
			[]steps.Ended{{}, {}},
			moved,
			steps.Ended{Status: 1, Output: "no such check"},
			steps.RuleUnguarded, "no such check",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			followed := steps.Followed{
				Document: document, Steps: []steps.Step{{Line: 7}, {Line: 9}}, Ended: tt.ended,
				Before: map[string]string{pins: old}, After: map[string]string{pins: tt.after},
				Guards: []steps.Guard{{Name: "aged", Says: aged, Ended: tt.guard}},
			}

			found := followed.Judge()
			if tt.rule == "" {
				if len(found) != 0 {
					t.Fatalf("it found %v", found)
				}

				return
			}

			if len(found) != 1 || found[0].Rule != tt.rule || found[0].URI != document ||
				!strings.Contains(found[0].Message, tt.says) {
				t.Errorf("it found %v, want one of %s that says %q", found, tt.rule, tt.says)
			}
		})
	}
}

// Every file has a name inside the repository, and each kind of pin that the document shows
// is among those with one.
func TestRepository(t *testing.T) {
	files := steps.Repository()

	for _, f := range files {
		if !filepath.IsLocal(f.Name) || len(f.Data) == 0 {
			t.Errorf("%q has %d bytes", f.Name, len(f.Data))
		}
	}

	pinned := steps.Pinned(files)
	if len(pinned) != len(files)-4 || pinned["go.mod"] == "" || pinned["words/go.mod"] == "" ||
		pinned["main.go"] != "" {
		t.Errorf("%d of %d files have a pin: %v", len(pinned), len(files), pinned)
	}
}
