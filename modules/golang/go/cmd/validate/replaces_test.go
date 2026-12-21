// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// goMod is the go.mod the replace tests read.
const goMod = "go.mod"

func TestUnexplainedReplaces(t *testing.T) {
	const data = `module example.com/m

go 1.27

// The workspace's own module.
replace example.com/a => ../a

replace example.com/b => ../b // pinned for a fix not yet released

replace example.com/c => ../c

// Held at the versions a dependency builds with.
replace (
	example.com/d => example.com/d v1.0.0
	example.com/e => example.com/e v1.0.0
)

replace (
	example.com/f => example.com/f v1.0.0 // above what g requires: CVE-0
	example.com/g => example.com/g v1.0.0
)
`

	got, err := unexplainedReplaces(goMod, []byte(data))
	if err != nil {
		t.Fatal(err)
	}

	const reason = " has no comment giving its reason"

	want := []finding{
		{file: goMod, line: 10, message: "replace example.com/c" + reason},
		{file: goMod, line: 20, message: "replace example.com/g" + reason},
	}
	if len(got) != len(want) {
		t.Fatalf("unexplained = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("unexplained[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
