// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package advisories

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The packages compared are those that the workspace pins, whatever the file says it was
// asked about, and those that a fix brings in when the file was asked about them too.
func TestDifferences(t *testing.T) {
	const (
		day  = "2026-03-02"
		both = "alpha gamma"
	)

	defer func(had func() time.Time) { now = had }(now)

	now = func() time.Time { return time.Date(2026, time.March, 2, 23, 0, 0, 0, time.UTC) }

	for file, want := range map[string]string{
		// The pin alone, and a note of what its fix brings in.
		`{"askedOn": "` + day + `", "fake": {}, "asked": {"fake": []}}`:        both,
		`{"askedOn": "` + day + `", "fake": {}, "asked": {"fake": ["gamma"]}}`: both,
		`{"askedOn": "` + day + `", "fake": {}, "asked": {"fake": ["delta"]}}`: both,
		`{"askedOn": "` + day + `"}`:                                           "every package",
	} {
		got, err := compareFake(t, file)
		if err != nil {
			t.Fatal(file, err)
		}

		names := make([]string, 0, len(got.Differences))

		for _, d := range got.Differences {
			names = append(names, d.ID)

			brought := d.ID == gamma && !strings.Contains(file, gamma)
			if d.Source != fakeName || (d.Since != "") != brought {
				t.Errorf("%s: %+v; want one of %s, that may be new %t", file, d, fakeName, brought)
			}

			if d.ID == strings.TrimSpace(alpha) && d.Says != "2026-03-01" {
				t.Errorf("%s: compared as of %s; want the day before the file's", file, d.Says)
			}
		}

		if strings.Join(names, " ") != want || !slices.Equal(got.Packages, []string{"fake alpha"}) {
			t.Errorf("%s: %q of %q; want %s", file, names, got.Packages, want)
		}
	}
}

// A file that doesn't say when it was written, or says a day still to come, is not compared.
func TestDifferences_Day(t *testing.T) {
	defer func(had func() time.Time) { now = had }(now)

	now = func() time.Time { return time.Date(2026, time.March, 2, 23, 0, 0, 0, time.UTC) }

	for file, says := range map[string]string{
		"{}":                        "do not say when",
		`{"askedOn": "2026-03-03"}`: "a day still to come",
		`{"askedOn": "soon"}`:       "the day of the advisories",
		"<":                         "parse the advisories",
	} {
		if got, err := compareFake(t, file); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %+v, %v; want an error that says %q", file, got, err, says)
		}
	}
}

// A source that can't compare is an error, not a file with nothing wrong, and one that the
// workspace pins nothing of is not asked.
func TestDifferences_NoDiffers(t *testing.T) {
	const file = `{"askedOn": "2026-03-02", "fake": {}}`

	_, err := Differences(t.Context(), nil, []byte(file), tree.Files{fakeFile: alpha})
	if err == nil || !strings.Contains(err.Error(), "cannot compare") {
		t.Errorf("Differences of a source with no Differs = %v; want an error", err)
	}

	got, err := Differences(t.Context(), nil, []byte(file), tree.Files{fakeFile: ""})
	if err != nil || len(got.Packages)+len(got.Differences) != 0 {
		t.Errorf("Differences of no pin = %+v, %v; want nothing", got, err)
	}
}

// compareFake returns what Differences does of file, whose source says of each package that it is
// asked to compare the day that it compares it as of.
func compareFake(t *testing.T, file string) (*Compared, error) {
	t.Helper()

	s := fake
	s.Differs = func(_ context.Context, _ *http.Client, c *Comparison) ([]Difference, error) {
		var out []Difference

		for _, name := range []string{strings.TrimSpace(alpha), beta, gamma, delta} {
			if c.Covers(name) {
				out = append(out, Difference{ID: name, Says: c.Made.Format(time.DateOnly)})
			}
		}

		return out, nil
	}

	mu.Lock()
	sources[fakeName] = s
	mu.Unlock()

	defer func() {
		mu.Lock()
		sources[fakeName] = fake
		mu.Unlock()
	}()

	return Differences(t.Context(), nil, []byte(file), tree.Files{fakeFile: alpha})
}
