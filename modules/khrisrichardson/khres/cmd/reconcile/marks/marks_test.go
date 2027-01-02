// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marks_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/reconcile/marks"
)

// A mark on a file that no generator writes whole is found, wherever the .gitattributes is and
// whichever forge reads it, and a mark on one that a generator writes is not.
func TestJudge(t *testing.T) {
	const (
		script = "deploy/run.sh"
		values = "values.yaml"
		root   = model.Attributes
		// marksOwn marks what the generator writes, and marksValues a file that it doesn't.
		marksOwn    = "*.gen.sh linguist-generated\n"
		marksValues = values + " linguist-generated\n"
	)

	generators := ownership.Declarations{
		"m/write": {Outputs: []model.Output{{Kind: model.Exclusive, Paths: []string{"**/*.gen.sh"}}}},
		"m/keys": {Outputs: []model.Output{{
			Kind: model.Shared, Paths: []string{values}, Part: model.Field("image"),
		}}},
		"m/format": {Outputs: []model.Output{{
			Kind: model.Shared, Paths: []string{"**/*.sh"}, Part: model.Layout(),
		}}},
	}

	for name, tt := range map[string]struct {
		attributes map[string]string
		generators ownership.Declarations
		undeclared []string
		skipped    []skip.Function
		want       []string
		// notes are what each note says, in order.
		notes []string
	}{
		"no mark": {generators: generators},
		"a script below": {
			attributes: map[string]string{"deploy/.gitattributes": "*.sh linguist-generated\n"},
			generators: generators, want: []string{script},
		},
		"as GitLab reads it": {
			attributes: map[string]string{root: "/deploy/*.sh gitlab-generated=true\n"},
			generators: generators, want: []string{script},
		},
		"a file of which a generator writes one value": {
			attributes: map[string]string{root: marksValues},
			generators: generators, want: []string{values},
		},
		"a generator's own file": {
			attributes: map[string]string{root: marksOwn},
			generators: generators,
		},
		"no generator": {
			attributes: map[string]string{root: marksOwn},
			want:       []string{"deploy/a.gen.sh"},
		},
		"a comment that says what writes it": {
			attributes: map[string]string{
				root: "# Stubs.\n# written by buf: the API's stubs\n" +
					marksValues + "*.sh linguist-generated\n",
			},
			generators: generators,
			notes:      []string{"1 of them: *.sh, written by buf: the", "values.yaml, written by buf"},
		},
		"a comment of another entry": {
			attributes: map[string]string{
				root: "# written by buf: stubs\n*.pb.go linguist-generated\n\n" +
					marksValues,
			},
			generators: generators, want: []string{values},
		},
		"comments in a directory's own file": {
			attributes: map[string]string{
				"deploy/.gitattributes": "# written by m/other: stubs\na.gen.sh linguist-generated\n" +
					"\n# written by m/other: stubs\n\nrun.sh linguist-generated\n",
			},
			undeclared: []string{"m/other"}, want: []string{script},
			notes: []string{"by none: m/other", "1 of them: a.gen.sh, written by m/other"},
		},
		"a comment with no reason": {
			attributes: map[string]string{
				root: "# written by buf\nvalues.yaml linguist-generated\n",
			},
			generators: generators, want: []string{values},
		},
		"a later mark with no comment": {
			attributes: map[string]string{
				root: "# written by buf: stubs\nvalues.yaml linguist-generated\n\n" +
					"*.yaml linguist-generated\n",
			},
			generators: generators, want: []string{values},
		},
		"a file of a generator that follows the network": {
			attributes: map[string]string{root: "pins.json linguist-generated\n"},
			generators: ownership.Declarations{"m/server-pins": {
				Network: true,
				Outputs: []model.Output{{Kind: model.Exclusive, Paths: []string{"pins.json"}}},
			}},
			notes: []string{"skipped: pins.json"},
		},
		"a file whose stale check is skipped": {
			attributes: map[string]string{root: marksOwn},
			generators: generators,
			skipped:    []skip.Function{{Module: "m", Name: "write/stale", Action: "check"}},
			notes:      []string{"skipped: deploy/a.gen.sh"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			source := tree.Files{
				script: "echo\n", "deploy/a.gen.sh": "echo\n", values: "image: a\nname: b\n",
				"pins.json": "{}\n",
			}
			maps.Copy(source, tt.attributes)

			judgment, notes, err := marks.Judge(
				t.Context(), source, tt.generators, tt.undeclared, tt.skipped)
			if err != nil {
				t.Fatal(err)
			}

			got := make([]string, 0, len(judgment.Found))
			for i := range judgment.Found {
				got = append(got, judgment.Found[i].URI)
			}

			if !slices.Equal(got, tt.want) || len(judgment.Examined) != len(source) {
				t.Errorf("found %v in %v, want %v", got, judgment.Examined, tt.want)
			}

			if len(notes) != len(tt.notes) {
				t.Fatalf("notes = %v, want %v", notes, tt.notes)
			}

			for i := range notes {
				if !strings.Contains(notes[i].Text, tt.notes[i]) {
					t.Errorf("note %q, want one that says %q", notes[i].Text, tt.notes[i])
				}
			}
		})
	}
}
