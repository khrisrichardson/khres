// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"strings"
	"testing"
)

// TestCommands checks that a command with no floors is only built, that one with
// floors has them all raised first, in one go get, in a stable order, and that
// the binary keeps its symbols only when asked to.
func TestCommands(t *testing.T) {
	floors := map[string]string{"example.com/b": "v2.0.0", "example.com/a": "v1.2.0"}

	for want, c := range map[string]Command{
		"go build -o /out/binary -ldflags=-s ./cmd/widget": {Package: "./cmd/widget"},
		"go build -o /out/binary .":                        {Package: ".", Symbols: true},
		"go get example.com/a@v1.2.0 example.com/b@v2.0.0\n" +
			"go build -o /out/binary -ldflags=-s .": {Package: ".", Floors: floors},
	} {
		commands := c.commands()

		lines := make([]string, len(commands))
		for i, command := range commands {
			lines[i] = strings.Join(command, " ")
		}

		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("commands = %q, want %q", got, want)
		}
	}
}
