// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"errors"
	"fmt"
	"strings"

	"dagger.io/dagger/core"
)

// Explain returns err with the output of the command that failed, when it is a
// failed exec: a tool's own message says what is wrong, where the exec error alone
// says only that it exited non-zero. Any other error is returned as it is.
func Explain(err error) error {
	if exec, ok := errors.AsType[*core.ExecError](err); ok {
		output := strings.TrimSpace(exec.Stdout + "\n" + exec.Stderr)

		return fmt.Errorf("exit code %d:\n%s", exec.ExitCode, output)
	}

	return err
}
