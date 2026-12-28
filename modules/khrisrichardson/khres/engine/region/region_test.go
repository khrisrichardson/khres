// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package region_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/region"
)

const readme = "# T\n\n<!-- BEGIN a -->\nold\n<!-- END a -->\n\nProse.\n\n" +
	"<!-- BEGIN b -->\nkept\n<!-- END b -->\n"

// fill writes new in the region a, and leaves every other.
func fill(name string) (body string, ok bool, err error) { return "new\n", name == "a", nil }

func TestNames(t *testing.T) {
	got := region.Names(readme + "<!-- BEGIN c --> starts a line,\nand ends one: <!-- BEGIN d -->\n")
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Names() = %q, want a and b", got)
	}
}

// TestSplice checks that a region is filled between empty lines, the same way
// twice, and that another's region and the text around both stay.
func TestSplice(t *testing.T) {
	want := strings.Replace(readme, "\nold\n", "\n\nnew\n\n", 1)

	for _, in := range []string{
		readme, want, strings.Replace(readme, "old\n", "", 1),
	} {
		if got, err := region.Splice(in, fill); err != nil || got != want {
			t.Errorf("Splice(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	if got, err := region.Splice("# T\n", fill); err != nil || got != "# T\n" {
		t.Errorf("Splice() of no region = %q, %v; want it as written", got, err)
	}
}

func TestSpliceRefuses(t *testing.T) {
	_, err := region.Splice("<!-- BEGIN a -->\n", fill)
	if err == nil || !strings.Contains(err.Error(), "region a has no <!-- END a -->") {
		t.Errorf("Splice() with no end = %v", err)
	}

	if _, err = region.Splice("<!-- BEGIN other -->\n", fill); err != nil {
		t.Errorf("Splice() with another's region without an end = %v, want none", err)
	}

	failing := func(string) (body string, ok bool, err error) {
		return "", false, errors.New("broken")
	}

	_, err = region.Splice(readme, failing)
	if err == nil || !strings.Contains(err.Error(), "region a: broken") ||
		!strings.Contains(err.Error(), "region b: broken") {
		t.Errorf("Splice() = %v, want both regions named", err)
	}
}
