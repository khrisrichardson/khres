// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"errors"
	"fmt"
	"strings"

	"dagger.io/dagger/core"
)

// nonceVariable is the environment variable that holds the nonce in the step that
// judges.
const nonceVariable = "RECEIPT_NONCE"

// WithNonce returns ctr given nonce, a value a check's caller made for one run,
// or ctr itself when the caller made none. Dagger runs what follows in it again
// for a new one, where it would answer from its cache, so a check gives it to the
// step that judges and to none before, which then stay cached.
func WithNonce(ctr *core.Container, nonce string) *core.Container {
	if nonce == "" {
		return ctr
	}

	return ctr.WithEnvVariable(nonceVariable, nonce)
}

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
