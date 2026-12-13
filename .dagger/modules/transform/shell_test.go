// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// spliceBlocks replaces each shell block's body, by its index, and leaves the
// other blocks; a block whose body fails is an error naming its line.
func TestSpliceBlocks(t *testing.T) {
	in := "# T\n\n```bash\na  # one\n```\n\n```yaml\nk: v\n```\n\n```sh\nb\n```\n"

	got, err := spliceBlocks(in, shellBlock, func(i int, _ string) (string, error) {
		return "s" + strconv.Itoa(i) + "\n", nil
	})
	if err != nil {
		t.Fatal(err)
	}

	want := "# T\n\n```bash\ns0\n```\n\n```yaml\nk: v\n```\n\n```sh\ns1\n```\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	_, err = spliceBlocks(in, shellBlock, func(int, string) (string, error) {
		return "", errors.New("does not parse")
	})
	if err == nil || !strings.Contains(err.Error(), "line 3:") ||
		!strings.Contains(err.Error(), "line 11:") {
		t.Errorf("blocks that do not format = %v, want both by line", err)
	}
}

func TestBlockScript(t *testing.T) {
	if got, want := blockScript("a/README.md", 2), ".shell-blocks/a/README.md/2.sh"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
