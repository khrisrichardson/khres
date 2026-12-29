// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Every version the report holds back is named with each pin that waits for it, once,
// whether the pin moves to an older one or stays, and with the report's reason when it
// gives one. None is a fault.
func TestRunNamesHeld(t *testing.T) {
	const (
		a, b = "a/env.yaml", "b/env.yaml"
		line = "OMNI: " + was + "@sha1:" + omniOld + " # pin: " + omni + "\n"
		why  = "v2.0.0, the newest, is outside its update policy, < 2.0.0"
	)

	entry := dep(t, omni, was, omniOld, offer{now, omniNew})

	for name, tt := range map[string]struct {
		entry string
		moves bool
		want  []string
	}{
		"none": {entry, true, nil},
		"the offered one": {
			held(t, entry), false, []string{now + " waits: " + tooRecent},
		},
		"for a reason": {
			edited(t, held(t, entry), `"pendingChecks"`, `"prBodyNotes":["`+why+`"],"pendingChecks"`),
			false,
			[]string{now + " waits: " + why},
		},
		"newer ones than it moves to": {
			edited(t, entry, `"newDigest"`,
				`"pendingVersions":["`+doubted+`","`+unsignedTag+`"],"newDigest"`), true,
			[]string{doubted + " waits: " + tooRecent, unsignedTag + " waits: " + tooRecent},
		},
		"one said twice": {
			edited(t, held(t, entry), `"newDigest"`, `"pendingVersions":["`+now+`"],"newDigest"`), false,
			[]string{now + " waits: " + tooRecent},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Run(t.Context(), tree.Files{a: line, b: line}, reportOf(tt.entry), lookups(""))
			if err != nil {
				t.Fatal(err)
			}

			var want []Refusal
			for _, says := range tt.want {
				want = append(want, refusals([]marker.Pin{
					{File: a, Line: 1, Symbol: "OMNI"}, {File: b, Line: 1, Symbol: "OMNI"},
				}, RuleReport, says)...)
			}

			if !slices.Equal(got.Held, want) || len(got.Refused) > 0 || got.Err() != nil {
				t.Errorf("Run = %+v; want it to hold %+v", got, want)
			}

			if moved := len(got.Written) == 2; moved != tt.moves {
				t.Errorf("Written = %v; want the pins moved: %v", got.Written, tt.moves)
			}
		})
	}
}

// A result's JSON holds what did not move and why, by the names a caller reads them by, and
// not the text of the files that did.
func TestResultJSON(t *testing.T) {
	text, err := json.Marshal(&Result{
		Examined: []string{"a"}, Written: map[string]string{"a": "moved"},
		Held: []Refusal{{File: "a", Rule: RuleTooNew, Message: "waits", Line: 2}},
	})

	want := `{"examined":["a"],"refused":null,"held":[{"file":"a","rule":"` + RuleTooNew +
		`","message":"waits","line":2}],"unjudged":null}`
	if err != nil || string(text) != want {
		t.Errorf("Marshal = %s, %v; want %s", text, err, want)
	}
}
