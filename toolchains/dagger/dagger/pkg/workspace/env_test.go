// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"strings"
	"testing"
)

func TestEnvNameOf(t *testing.T) {
	for path, want := range map[string]string{
		"dagger/talemu": "talemu's env.yaml",
		"dagger/":       envFile,
		"github.com/x":  envFile,
		"":              envFile,
	} {
		if got := envNameOf(path); got != want {
			t.Errorf("envNameOf(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestInEnv(t *testing.T) {
	if InEnv(nil) != nil {
		t.Error("InEnv(nil) is not nil")
	}

	cause := errors.New("cause")

	err := InEnv(cause)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "env.yaml: cause") {
		t.Errorf("InEnv = %v, want it to wrap cause and name env.yaml", err)
	}
}

func TestPinnedNamesRemedy(t *testing.T) {
	_, err := Pinned([]byte("A: v1\n"), "https://example.com/a.git")
	if err == nil || !strings.Contains(err.Error(), "kpt-set") {
		t.Errorf("Pinned of a missing pin = %v, want the remedy", err)
	}
}
