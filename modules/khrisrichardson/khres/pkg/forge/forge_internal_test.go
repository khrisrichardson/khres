// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package forge

import (
	"errors"
	"slices"
	"testing"
)

// repo is the repository the tests' issues belong to.
const repo = "github.com/o/r"

// ref parses s, filling in repo, and fails t when s names no issue.
func ref(t *testing.T, s string) ID {
	t.Helper()

	id, err := ParseID(s, repo)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

// canonical returns each reference's canonical form.
func canonical(refs []ID) []string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		out = append(out, r.String())
	}

	return out
}

func TestBlockedBy(t *testing.T) {
	t.Parallel()

	body := "Some text.\n\n  blocked-by: #250, x/y#12," +
		"https://github.com/dagger/dagger/issues/11072, proj-3\n"

	got, err := BlockedBy(body, repo)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"github.com/o/r#250", "github.com/x/y#12", "github.com/dagger/dagger#11072",
		"github.com/o/r#PROJ-3",
	}
	if !slices.Equal(canonical(got), want) {
		t.Errorf("BlockedBy = %q, want %q", canonical(got), want)
	}
}

func TestBlockedByNone(t *testing.T) {
	t.Parallel()

	for _, body := range []string{"", "No line here.\n", "blocked-by:\n"} {
		got, err := BlockedBy(body, repo)
		if err != nil || len(got) != 0 {
			t.Errorf("BlockedBy(%q) = %v, %v; want none", body, got, err)
		}
	}
}

func TestBlockedByRefuses(t *testing.T) {
	t.Parallel()

	_, err := BlockedBy("blocked-by: #1\nblocked-by: #2\n", repo)
	if !errors.Is(err, ErrTwoLines) {
		t.Errorf("two lines: err = %v, want ErrTwoLines", err)
	}

	for _, body := range []string{
		"blocked-by: decision://the-build-is-dagger-modules\n",
		"blocked-by: 250\n",
		"blocked-by: #01\n",
	} {
		if _, err := BlockedBy(body, repo); err == nil {
			t.Errorf("BlockedBy(%q) = nil error, want one", body)
		}
	}
}

func TestOrder(t *testing.T) {
	t.Parallel()

	open := func(s string, blockers ...string) Issue {
		i := Issue{ID: ref(t, s), Open: true}
		for _, b := range blockers {
			i.Blockers = append(i.Blockers, ref(t, b))
		}

		return i
	}

	closed := open("#5")
	closed.Open = false

	report := Order([]Issue{
		open("#100"),
		open("#99", "#5"),
		closed,
		open("#7", "#100", "#5"),
		open("#8", "x/y#1"),
		open("#20", "#21"),
		open("#21", "#20"),
		open("#30", "#30"),
	})

	ready := []string{"github.com/o/r#99", "github.com/o/r#100"}
	if got := canonical(report.Ready); !slices.Equal(got, ready) {
		t.Errorf("Ready = %q, want %q", got, ready)
	}

	waits := map[string][]string{}
	for _, w := range report.Waiting {
		waits[w.ID.String()] = canonical(w.On)
	}

	const (
		i20 = "github.com/o/r#20"
		i21 = "github.com/o/r#21"
		i30 = "github.com/o/r#30"
	)

	for id, want := range map[string][]string{
		"github.com/o/r#7": {"github.com/o/r#100"},
		"github.com/o/r#8": {"github.com/x/y#1"},
		i20:                {i21},
		i30:                {i30},
	} {
		if !slices.Equal(waits[id], want) {
			t.Errorf("%s waits on %q, want %q", id, waits[id], want)
		}
	}

	unknown := []string{"github.com/x/y#1"}
	if got := canonical(report.Unknown); !slices.Equal(got, unknown) {
		t.Errorf("Unknown = %q, want %q", got, unknown)
	}

	cycles := make([][]string, 0, len(report.Cycles))
	for _, c := range report.Cycles {
		cycles = append(cycles, canonical(c))
	}

	want := [][]string{
		{i20, i21},
		{i30},
	}
	if !slices.EqualFunc(cycles, want, slices.Equal) {
		t.Errorf("Cycles = %q, want %q", cycles, want)
	}
}

// Closing the only open blocker makes its issue ready.
func TestOrderClosingABlocker(t *testing.T) {
	t.Parallel()

	blocker := Issue{ID: ref(t, "#1"), Open: true}
	blocked := Issue{
		ID: ref(t, "#2"), Open: true, Blockers: []ID{ref(t, "#1")},
	}

	if r := Order([]Issue{blocker, blocked}); len(r.Waiting) != 1 {
		t.Fatalf("with #1 open: Waiting = %v, want #2", r.Waiting)
	}

	blocker.Open = false

	r := Order([]Issue{blocker, blocked})

	want := []string{"github.com/o/r#2"}
	if got := canonical(r.Ready); !slices.Equal(got, want) || len(r.Waiting) != 0 {
		t.Errorf("with #1 closed: Ready = %q, Waiting = %v; want %q and none", got, r.Waiting, want)
	}
}
