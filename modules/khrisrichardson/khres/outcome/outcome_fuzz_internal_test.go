// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// FuzzOf checks that no receipt, however malformed, is clean unless one invocation of a
// named tool executed, examined something and found nothing, that only a clean one gives
// no error, and that each of a receipt's forms says how it ended without a panic.
func FuzzOf(f *testing.F) {
	const invocation = `, "invocations": [{"executionSuccessful": true}]`

	for _, properties := range []string{
		"",
		invocation + `, "artifacts": [{"location": {"uri": "a.go"}}], "results": []`,
		invocation + `, "artifacts": [{"location": {"uri": "a.go"}}]`,
		invocation + `, "results": []`,
		invocation + `, "artifacts": [null], "results": [null]`,
		`, "invocations": [null], "results": [{"locations": [null]}]`,
		`, "invocations": [{"exitCode": 1, "toolExecutionNotifications": [null, {}]}]`,
	} {
		f.Add(logOf(properties))
		f.Add(`{"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "t", "version": "1"}}` +
			properties + `}]}`)
	}

	f.Fuzz(func(t *testing.T, log string) {
		report, err := sarif.FromString(log)
		if err != nil {
			return
		}

		for _, run := range report.Runs {
			clean := Of(run) == Clean

			if err := Err(run); (err == nil) != clean {
				t.Errorf("a run that is clean, %t, gives the error %v", clean, err)
			}

			if got := Small(run); got.Outcome != Of(run).String() {
				t.Errorf("the small form of a run that is %s says %s", Of(run), got.Outcome)
			}

			_, _ = Log(run)

			if !clean {
				continue
			}

			if len(run.Artifacts) == 0 || run.Results == nil || len(run.Results) > 0 ||
				len(run.Invocations) != 1 || !*run.Invocations[0].ExecutionSuccessful ||
				toolName(run) == "" || toolVersion(run) == "" {
				t.Errorf("clean: %s", log)
			}
		}
	})
}
