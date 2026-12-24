// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// Each option Prettier ignored is one error, however many files it formatted,
// and no other warning is.
func TestIgnored(t *testing.T) {
	const log = `[warn] Ignored unknown option { proseWrapp: "always" }. Did you mean proseWrap?
[warn] Ignored unknown option { proseWrapp: "always" }. Did you mean proseWrap?
[warn] Ignored unknown option { tabs: 2 }.
[warn] another warning
`

	want := `the configuration of Prettier: Ignored unknown option { proseWrapp: "always" }. ` +
		"Did you mean proseWrap?\n" +
		"the configuration of Prettier: Ignored unknown option { tabs: 2 }."

	if err := ignored(log); err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}

	if err := ignored("[warn] another warning\n"); err != nil {
		t.Errorf("got %v from a log that names no option", err)
	}
}
