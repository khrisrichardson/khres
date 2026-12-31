// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
)

// The checks the cases below plan: one that reads every file, and one that
// reads the Go files.
const (
	secretsCheck = "betterleaks-validate/secrets"
	goCheck      = "go-validate/test"
	goSource     = "main.go"
	unreadFile   = "README.md"
)

// TestUnguarded checks that a path that affects only a whole-tree check is
// reported, one that affects a narrower check is not, and a change touching both
// reports only the first.
func TestUnguarded(t *testing.T) {
	t.Parallel()

	checks := ownership.Declarations{
		secretsCheck: {Inputs: model.AllFiles},
		goCheck:      {Inputs: []string{"**/*.go"}},
	}

	for _, c := range []struct {
		name    string
		changed []string
		planned []Planned
		want    []string
	}{
		{
			name:    "only the whole tree reads it",
			changed: []string{unreadFile},
			planned: []Planned{{Name: secretsCheck, Reasons: []string{unreadFile}}},
			want:    []string{unreadFile},
		},
		{
			name:    "a narrower check reads it",
			changed: []string{goSource},
			planned: []Planned{
				{Name: secretsCheck, Reasons: []string{goSource}},
				{Name: goCheck, Reasons: []string{goSource}},
			},
		},
		{
			name:    "both",
			changed: []string{unreadFile, goSource},
			planned: []Planned{
				{Name: secretsCheck, Reasons: []string{goSource, unreadFile}},
				{Name: goCheck, Reasons: []string{goSource}},
			},
			want: []string{unreadFile},
		},
		{
			name:    "it affects no check",
			changed: []string{"LICENSE"},
			want:    []string{"LICENSE"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if got := unguardedPaths(c.changed, c.planned, checks); !slices.Equal(got, c.want) {
				t.Errorf("unguardedPaths = %q, want %q", got, c.want)
			}
		})
	}
}

// TestUnguardedReport checks the report's Markdown with paths and without.
func TestUnguardedReport(t *testing.T) {
	t.Parallel()

	lead := "**Paths no narrower check reads:** "

	if got, want := (UnguardedReport{Paths: []string{unreadFile}}).String(),
		lead+"1, read by no check but those of the whole tree.\n\n- `README.md`\n"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}

	if got, want := (UnguardedReport{Unread: "no TOML"}).String(), lead+"not known. The files "+
		"from before this change can't be read, so each check they would decide is planned:\n\n"+
		"```text\nno TOML\n```\n"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}

	if got, want := (UnguardedReport{}).String(), lead+"none; every path this change "+
		"touches is read by a check narrower than the whole tree.\n"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
}
