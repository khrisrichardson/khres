// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/suppression"
)

// source is a Go file of the module the tests judge.
const source = "a/a.go"

// A module's files are those of its own packages: not those of a module nested
// in it or beside it, nor those Go ignores.
func TestFilesOf(t *testing.T) {
	files := []string{
		source, "a/b/b.go", "a/b/nested/n.go", "a/testdata/t.go", "a/_x/x.go", "beside/c.go",
	}
	mods := []string{"a/go.mod", "a/b/nested/go.mod", "beside/go.mod"}

	want := []string{source, "a/b/b.go"}
	if got := filesOf("a", files, mods); !slices.Equal(got, want) {
		t.Errorf("filesOf = %q, want %q", got, want)
	}
}

// The comments that silence a linter are those golangci-lint reads as such, each
// at its own line whatever a //line directive says.
func TestSilenced(t *testing.T) {
	const contents = `package p

//line other.go:90
//nolint:errcheck // a reason
func a() {} //nolint
// nolint: errcheck pending: #1
func b() {} //nolintlint is a linter
/* nolint:errcheck */
var c = "//nolint:errcheck // quoted" ///nolint gosec
`

	want := []silence{{4, "errcheck // a reason"}, {5, ""}, {6, " errcheck pending: #1"}, {9, "gosec"}}

	got, err := silenced("p.go", contents)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("silenced = %+v, %v; want %+v", got, err, want)
	}

	if _, err = silenced("p.go", "package p\n\nfunc { //nolint\n"); err == nil {
		t.Error("a file that does not parse gave no error")
	}
}

// A temporary comment fails after its date, or for what it does not say, at its
// line, and any other stands.
func TestOverdue(t *testing.T) {
	today := time.Date(2027, time.March, 1, 12, 0, 0, 0, time.UTC)

	results := overdue(source, []silence{
		{3, "errcheck // the file is read only"},
		{4, "errcheck // pending: #1 owner:name exp:2027-03-01"},
		{5, "errcheck // pending: #1 owner:name exp:2027-02-28"},
		{6, "errcheck // exp:2027-03-01"},
	}, today)

	want := []struct {
		rule string
		line int
	}{{suppression.Expired, 5}, {suppression.PendingUnstated, 6}}

	if len(results) != len(want) {
		t.Fatalf("overdue found %d faults, want %d", len(results), len(want))
	}

	for i, w := range want {
		at := results[i].Locations[0].PhysicalLocation

		if *results[i].RuleID != w.rule || *at.Region.StartLine != w.line ||
			*at.ArtifactLocation.URI != source {
			t.Errorf("fault %d is %s at line %d of %s, want %s at line %d", i,
				*results[i].RuleID, *at.Region.StartLine, *at.ArtifactLocation.URI, w.rule, w.line)
		}
	}
}
