// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	// The install forms' tests import it. Dagger's SDK tidies this module with the
	// tests of what it imports, over the packages it imports itself alone.
	_ "github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked/lockedtest"
)

// TestSameBinaries checks that two binaries are the same when their contents are,
// and that the finding of two that differ names both.
func TestSameBinaries(t *testing.T) {
	t.Parallel()

	const file = "modules/example/widget/cmd/widget/tool.yaml"

	digests := map[string]string{}

	for name, contents := range map[string]string{"host": "one", "module": "one", "other": "two"} {
		at := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(at, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}

		digest, err := digestOf(at)
		if err != nil {
			t.Fatal(err)
		}

		digests[name] = digest
	}

	if got := sameBinaries(file, digests["host"], digests["module"]); len(got) != 0 {
		t.Errorf("the same binary twice gave %v", got)
	}

	got := sameBinaries(file, digests["host"], digests["other"])
	if len(got) != 1 || got[0].URI != file ||
		!strings.Contains(got[0].Message, digests["host"]) ||
		!strings.Contains(got[0].Message, digests["other"]) {
		t.Errorf("two binaries gave %v, want one finding that names both digests", got)
	}
}
