// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package advisories

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// What a source answers now and what a file that was written of the same packages has are one
// answer, but for the day.
func TestAnswer(t *testing.T) {
	packages, err := fake.Pinned(t.Context(), tree.Files{fakeFile: beta + "\n"})
	if err != nil {
		t.Fatal(err)
	}

	asked, err := Ask(t.Context(), nil, fakeName, packages)
	if err != nil {
		t.Fatal(err)
	}

	file, err := Write(t.Context(), nil, tree.Files{fakeFile: beta + "\n"})
	if err != nil {
		t.Fatal(err)
	}

	recorded, err := Recorded(file, fakeName)
	if err != nil {
		t.Fatal(err)
	}

	compact := strings.NewReplacer(" ", "", "\n", "")
	if compact.Replace(string(asked.Section)) != compact.Replace(string(recorded.Section)) ||
		!slices.Equal(asked.Asked, recorded.Asked) || !slices.Contains(asked.Asked, beta) {
		t.Errorf("Ask = %s of %q, Recorded = %s of %q; want the same of %s",
			asked.Section, asked.Asked, recorded.Section, recorded.Asked, beta)
	}

	if on, err := AskedOn(file); err != nil || asked.On != "" || recorded.On != on || on == "" {
		t.Errorf("Ask was on %q and Recorded on %q, %v; want only the file's day, %q",
			asked.On, recorded.On, err, on)
	}
}

// delta is a package that no answer was asked about.
const delta = "delta"

// Unasked names what the source was not asked about, in order, and all of it where the file
// lacks the source's section, whatever it says it asked.
func TestAnswerUnasked(t *testing.T) {
	for file, want := range map[string][]string{
		`{"fake": {}, "asked": {"fake": ["gamma", "beta"]}}`: {delta},
		`{"fake": {}, "asked": {"other": ["beta"]}}`:         {beta, delta, gamma},
		`{"fake": {}}`:                  {beta, delta, gamma},
		`{"asked": {"fake": ["beta"]}}`: {beta, delta, gamma},
		"{}":                            {beta, delta, gamma},
	} {
		answer, err := Recorded([]byte(file), fakeName)
		if err != nil {
			t.Fatal(err)
		}

		if got := answer.Unasked(map[string][]string{
			gamma: nil, delta: nil, beta: nil,
		}); !slices.Equal(got, want) {
			t.Errorf("Unasked of %s = %q, want %q", file, got, want)
		}
	}
}

// A file that does not read, and a source that nobody registered, are errors rather than an
// answer with nothing in it.
func TestAnswerFails(t *testing.T) {
	for _, file := range []string{
		"<", `{"asked": []}`, `{"askedOn": "yesterday"}`,
	} {
		if got, err := Recorded([]byte(file), fakeName); err == nil {
			t.Errorf("Recorded of %s = %+v, want an error", file, got)
		}
	}

	if got, err := Recorded([]byte("{}"), "none"); err == nil {
		t.Errorf("Recorded of no registered source = %+v, want an error", got)
	}

	if got, err := Ask(t.Context(), nil, "none", nil); err == nil {
		t.Errorf("Ask of no registered source = %+v, want an error", got)
	}
}
