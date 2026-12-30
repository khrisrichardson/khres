// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package builds

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Each module that builds its CLI from source is an item, keyed by its
// directory, that reads its own record and pins; one that installs another
// form is not, and a record that does not parse is an error, never skipped. What
// shows how a host installs is found from the same records.
func TestItems(t *testing.T) {
	const (
		built  = "a/built/tool.yaml"
		pinned = "a/built/pinned.go"
		both   = "d/both/tool.yaml"
		beside = "d/both/pinned.go"
	)

	const head = "cli:\n  repo: example.com/widget\n  pkg: .\n" +
		"framework:\n  cobra:\n    depth: 1\ninstall:\n"

	files := tree.Files{
		built:                  head + "  source:\n    module: .\n    main: .\n",
		pinned:                 "A: v1\n",
		"b/named/tool.yaml":    head + "  source:\n    module: .\n    main: .\n  named: true\n",
		"b/named/pinned.go":    "B: v1\n",
		"c/packaged/tool.yaml": head + "  wolfi:\n    apk: widget\n    binPath: /usr/bin/widget\n",
		"c/packaged/pinned.go": "C: v1\n",
		both: head + "  wolfi:\n    apk: widget\n    binPath: /usr/bin/widget\n" +
			"    elsewhere:\n      ref: v1.0.0\n",
		beside: "D: v1\n",
	}

	got, err := fromSource(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		"a/built": {built, pinned},
		"b/named": {"b/named/tool.yaml", "b/named/pinned.go"},
		"d/both":  {both, beside},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("fromSource = %q, want %q", got, want)
	}

	got, err = onHost(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	// Every one from a Wolfi package, and the first built from source alone.
	want = map[string][]string{
		"a/built":    {built, pinned, "a/built/*.lock.json"},
		"c/packaged": {"c/packaged/tool.yaml", "c/packaged/pinned.go", "c/packaged/*.lock.json"},
		"d/both":     {both, beside, "d/both/*.lock.json"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("onHost = %q, want %q", got, want)
	}

	files["e/broken/tool.yaml"] = "install: [\n"
	if _, err := fromSource(t.Context(), files); err == nil {
		t.Error("fromSource with a record that does not parse gave no error")
	}

	if _, err := onHost(t.Context(), files); err == nil {
		t.Error("onHost with a record that does not parse gave no error")
	}
}
