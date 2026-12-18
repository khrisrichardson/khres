// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"errors"
	"testing"

	"dagger.io/dagger/core"
)

func TestExplain(t *testing.T) {
	exec := &core.ExecError{ExitCode: 1, Stdout: "out", Stderr: "bad patch\n"}
	if got := Explain(exec).Error(); got != "exit code 1:\nout\nbad patch" {
		t.Errorf("Explain = %q", got)
	}

	other := errors.New("other")
	if got := Explain(other); !errors.Is(got, other) || got.Error() != "other" {
		t.Errorf("Explain(other) = %v, want it unchanged", got)
	}
}
