// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dagger/validate/requests"
)

// An engine named by a tag alone is refused before anything runs.
func TestPrivateModuleRequests_Engine(t *testing.T) {
	digest := "@sha256:" + strings.Repeat("a", 64)

	for image, want := range map[string]bool{
		"registry.dagger.io/engine:v1.0.0" + digest: true,
		"registry.dagger.io/engine" + digest:        true,
		"registry.dagger.io/engine:v1.0.0":          false,
		"":                                          false,
		digest:                                      false,
		"registry.dagger.io/engine:v1.0.0" + digest + "a": false,
		"registry.dagger.io/engine:v1.0.0" + digest[:20]:  false,
	} {
		if got := namedEngine.MatchString(image); got != want {
			t.Errorf("%q is named by its digest: %t; want %t", image, got, want)
		}
	}
}

// The script gets the arguments of each case in the order they run, and what it leaves of
// one is read as how that case ended.
func TestReadEnded(t *testing.T) {
	dir, cases := t.TempDir(), requests.Cases()

	if err := writeCases(dir, cases); err != nil {
		t.Fatal(err)
	}

	for i := range cases {
		args, err := fs.ReadFile(os.DirFS(dir), "cases/"+caseFile(i))
		if err != nil || string(args) != strings.Join(cases[i].Args, "\n")+"\n" {
			t.Errorf("case %d is %q, %v; want %q", i, args, err, cases[i].Args)
		}
	}

	left := func(name, contents string) {
		if err := os.MkdirAll(filepath.Join(dir, "01"), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, "01", name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	left("began", "1767225600500\n")
	left("output", "said\n")

	if _, err := readEnded(os.DirFS(dir), cases); err == nil {
		t.Error("readEnded took a case with no exit status")
	}

	left("status", "3\n")

	ended, err := readEnded(os.DirFS(dir), cases)
	if err != nil {
		t.Fatal(err)
	}

	want := requests.Ended{Began: time.UnixMilli(1767225600500), Status: 3, Output: "said"}
	if len(ended) != 1 || ended[cases[1].Name] != want {
		t.Errorf("readEnded = %+v; want %+v of %s alone", ended, want, cases[1].Name)
	}
}
