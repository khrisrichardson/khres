// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"testing"
)

// A value is read once, but a failed read is tried again.
func TestOnce(t *testing.T) {
	var o once[int]

	reads := 0

	fail := errors.New("fail")
	if _, err := o.get(func() (int, error) {
		reads++

		return 0, fail
	}); !errors.Is(err, fail) {
		t.Fatalf("get = %v, want fail", err)
	}

	for range 2 {
		if v, err := o.get(func() (int, error) {
			reads++

			return 7, nil
		}); v != 7 || err != nil {
			t.Fatalf("get = %d, %v; want 7", v, err)
		}
	}

	if reads != 2 {
		t.Errorf("read %d times, want 2: the failure and the first success", reads)
	}

	var by onceBy[string, int]

	reads = 0

	for _, k := range []string{"a", "b", "a"} {
		if _, err := by.get(k, func() (int, error) {
			reads++

			return len(k), nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	if reads != 2 {
		t.Errorf("read %d times, want 2: once per key", reads)
	}
}
