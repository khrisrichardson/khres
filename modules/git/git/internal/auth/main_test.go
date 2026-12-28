// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package auth_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain points go-gh at an empty configuration and a gh CLI that does not
// exist, so GitHub's token comes only from the variables a test sets, never from
// the login of whoever runs the tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gh-config")
	if err != nil {
		panic(err)
	}

	_ = os.Setenv("GH_CONFIG_DIR", dir)
	_ = os.Setenv("GH_PATH", filepath.Join(dir, "no-gh"))
	code := m.Run()
	_ = os.RemoveAll(dir)

	os.Exit(code)
}
