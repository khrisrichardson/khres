// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fenced

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// Splice replaces each shell block's body, by its index, and leaves the
// other blocks; a block whose body fails is an error naming its line.
func TestSplice(t *testing.T) {
	block := Block("bash", "sh")
	in := "# T\n\n```bash\na  # one\n```\n\n```yaml\nk: v\n```\n\n```sh\nb\n```\n"

	got, err := Splice(in, block, func(i int, _ string) (string, error) {
		return "s" + strconv.Itoa(i) + "\n", nil
	})
	if err != nil {
		t.Fatal(err)
	}

	want := "# T\n\n```bash\ns0\n```\n\n```yaml\nk: v\n```\n\n```sh\ns1\n```\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	_, err = Splice(in, block, func(int, string) (string, error) {
		return "", errors.New("does not parse")
	})
	if err == nil || !strings.Contains(err.Error(), "line 3:") ||
		!strings.Contains(err.Error(), "line 11:") {
		t.Errorf("blocks that do not format = %v, want both by line", err)
	}
}
