// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// passes is when the day of the dated rule here comes.
var passes = time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)

// The transformers follow a dated rule until its day and the rules before it from then on,
// and are told nothing of a pin that waits for approval.
func TestReadDated(t *testing.T) {
	const every = "  matchDepNames: ['pkg:*/**']\n"

	source := tree.Files{
		"dated.yaml": pin("A", "pkg:npm/other", other),
		File: "packageRules:\n- description: any\n" + every + "  allowedVersions: '*'\n" +
			"- description: held\n" + every + "  matchJsonata: [\"$now() < '2027-06-01'\"]\n" +
			"  allowedVersions: < 1.5.0\n  dependencyDashboardApproval: true\n",
	}

	for now, want := range map[time.Time]string{
		passes.Add(-time.Nanosecond): `{"allowedVersions":"\u003c 1.5.0"}`,
		passes:                       `{"allowedVersions":"*"}`,
	} {
		got, err := Read(t.Context(), source, now, func(int) (string, error) { return "", nil })
		if err != nil || !strings.HasSuffix(got, ":"+want+"}") {
			t.Errorf("Read at %s = %s, %v; want %s", now, got, err, want)
		}
	}
}
