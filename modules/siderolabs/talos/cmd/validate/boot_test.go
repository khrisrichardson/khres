// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"testing"

	"dagger.io/dagger/core"
)

// suiteCmd is how the suite is run, as boot runs it.
var suiteCmd = []string{"go", "test", "-count=1", "-v", "./..."}

// A failing suite's run is a finding naming the tests that failed, or its exit
// code when it names none; any other error, a node that cannot start or
// another exec, is not one.
func TestSuiteFailed(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		said string
		ok   bool
	}{
		{
			"tests fail",
			&core.ExecError{Cmd: suiteCmd, ExitCode: 1, Stdout: "=== RUN   TestHealth\n" +
				"--- FAIL: TestHealth (60.00s)\n    --- FAIL: TestHealth/etcd (1.00s)\nFAIL\n"},
			"the integration suite fails: TestHealth (60.00s); TestHealth/etcd (1.00s)",
			true,
		},
		{
			"no test named",
			fmt.Errorf("wrapped: %w", &core.ExecError{Cmd: suiteCmd, ExitCode: 2}),
			"the integration suite fails, exiting 2",
			true,
		},
		{"another exec", &core.ExecError{Cmd: []string{"talosctl", "gen", configSubcommand}}, "", false},
		{"not an exec", errors.New("service did not start"), "", false},
		{"nil", nil, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			said, ok := suiteFailed(c.err)
			if said != c.said || ok != c.ok {
				t.Errorf("suiteFailed = %q, %v, want %q, %v", said, ok, c.said, c.ok)
			}
		})
	}
}
