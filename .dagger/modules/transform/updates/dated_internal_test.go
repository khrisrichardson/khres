// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// passes is when the day of the dated rule here comes.
var passes = time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)

// What looks for a newer version, or moves a pin to one, follows a dated rule until its day
// and the rules before it from then on. A fix is kept by it all along.
func TestDated(t *testing.T) {
	const (
		file  = "dated.yaml"
		major = "2.0.0"
		every = "  matchDepNames: ['pkg:*/**']\n"
	)

	source := tree.Files{
		file: "A: 1.0.0 # pin: pkg:npm/dated\n",
		File: "packageRules:\n- description: any\n" + every + "  allowedVersions: '*'\n" +
			"- description: held\n" + every + "  matchJsonata: [\"$now() < '2027-06-01'\"]\n" +
			"  allowedVersions: < 1.5.0\n  minimumReleaseAge: 7 days\n" +
			"  dependencyDashboardApproval: true\n",
	}
	pin := marker.Pin{File: file, Line: 1, Purl: "pkg:npm/dated", Version: "1.0.0"}

	// Each reports whether the dated rule holds at now.
	holds := map[string]func(now time.Time) (bool, error){
		"Read": func(now time.Time) (bool, error) {
			rules, err := Read(t.Context(), source, now, func(int) (string, error) { return "", nil })

			return !strings.Contains(rules, `"allowedVersions":"*"`), err
		},
		"Cutoffs": func(now time.Time) (bool, error) {
			of, err := Cutoffs(t.Context(), source, now, 3,
				func(days int) (time.Time, error) { return time.Unix(int64(days), 0), nil })

			return err == nil && of(&pin).Unix() == 7, err
		},
		"Approval": func(now time.Time) (bool, error) {
			of, err := Approval(t.Context(), source, now)

			return err == nil && of([]marker.Pin{pin}) != "", err
		},
		"Outside": func(now time.Time) (bool, error) {
			of, err := Outside(t.Context(), source, now)

			return err == nil && of([]marker.Pin{pin})(major) != "", err
		},
		"OutsideRequired": func(now time.Time) (bool, error) {
			of, err := OutsideRequired(t.Context(), source, now)

			return err == nil && of([]marker.Pin{pin})(major) != "", err
		},
	}

	for name, at := range holds {
		if before, err := at(passes.Add(-time.Nanosecond)); err != nil || !before {
			t.Errorf("%s, the day before: the rule holds: %v, %v; want it to", name, before, err)
		}

		if after, err := at(passes); err != nil || after {
			t.Errorf("%s, that day: the rule holds: %v, %v; want it not to", name, after, err)
		}
	}

	kept, err := Kept(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if kept(&pin, major) == "" {
		t.Error("the rule keeps no fix; want it to, whatever the day")
	}
}
