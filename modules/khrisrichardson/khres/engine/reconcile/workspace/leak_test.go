// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace_test

import (
	"flag"
	"log"
	"testing"

	"go.uber.org/goleak"
)

// TestMain fails when a test leaves a goroutine running, and has the property tests try
// the same cases on every run, unless a flag says otherwise. A failure is repeated by
// running the test again, so they write no file for it into the source.
func TestMain(m *testing.M) {
	for name, value := range map[string]string{
		"rapid.checks": "5000", "rapid.seed": "1", "rapid.nofailfile": "true",
	} {
		if err := flag.Set(name, value); err != nil {
			log.Fatal(err)
		}
	}

	goleak.VerifyTestMain(m)
}
