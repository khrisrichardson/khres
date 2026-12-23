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
// form is not, and a record that does not parse is an error, never skipped.
func TestFromSource(t *testing.T) {
	const head = "cli:\n  repo: example.com/widget\n  pkg: .\n" +
		"framework:\n  cobra:\n    depth: 1\ninstall:\n"

	files := tree.Files{
		"a/built/tool.yaml":    head + "  source:\n    module: .\n    main: .\n",
		"a/built/env.yaml":     "A: v1\n",
		"b/named/tool.yaml":    head + "  source:\n    module: .\n    main: .\n  named: true\n",
		"b/named/env.yaml":     "B: v1\n",
		"c/packaged/tool.yaml": head + "  wolfi:\n    apk: widget\n    binPath: /usr/bin/widget\n",
		"c/packaged/env.yaml":  "C: v1\n",
	}

	got, err := fromSource(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		"a/built": {"a/built/tool.yaml", "a/built/env.yaml"},
		"b/named": {"b/named/tool.yaml", "b/named/env.yaml"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("fromSource = %q, want %q", got, want)
	}

	files["d/broken/tool.yaml"] = "install: [\n"
	if _, err := fromSource(t.Context(), files); err == nil {
		t.Error("fromSource with a record that does not parse gave no error")
	}
}
