// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fenced

import (
	"strings"
	"testing"
)

// FuzzSplice checks that Splice leaves any file as it is when no body changes, and that
// when one does, the file it returns holds the new bodies and the lines it held.
func FuzzSplice(f *testing.F) {
	for _, seed := range []string{
		"# T\n\n```sh\na\n```\n", "- ```sh\n\ta\n  ```\n", "> 1. ~~~sh\n>    a\n", "```sh",
	} {
		f.Add(seed, "x\n\n\ty\n")
	}

	f.Fuzz(func(t *testing.T, in, body string) {
		same, err := Splice(in, shells, func(_ int, was string) (string, error) { return was, nil })
		if err != nil || same != in {
			t.Fatalf("Splice(%q) with no change = %q, %v", in, same, err)
		}

		out, err := Splice(in, shells, func(int, string) (string, error) { return body, nil })
		if err != nil {
			return
		}

		was, is := Blocks(in, shells...), Blocks(out, shells...)
		if len(is) < len(was) {
			t.Fatalf("Splice(%q) = %q, which holds %d blocks, not %d", in, out, len(is), len(was))
		}

		for i := range was {
			if is[i].Body != body {
				t.Fatalf("Splice(%q) = %q, whose block %d holds %q, not %q", in, out, i, is[i].Body, body)
			}

			if len(was) == 1 && (!strings.HasPrefix(out, in[:was[i].start]) ||
				!strings.HasSuffix(out, in[was[i].end:])) {
				t.Fatalf("Splice(%q) = %q, which changes more than the block", in, out)
			}
		}
	})
}
