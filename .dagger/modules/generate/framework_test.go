// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/generate/tools"
)

// TestPinnedRepository checks what the pin of each install form names of the
// repository Framework reads: a build from source a commit, and a release asset
// and a Wolfi package only the release's tag, so pinnedTree checks that out.
func TestPinnedRepository(t *testing.T) {
	const cli = "cli:\n  repo: github.com/siderolabs/talos\n  pkg: cmd/talosctl\n" +
		"framework:\n  cobra:\n    depth: 3\n"

	for name, tc := range map[string]struct {
		record, env, commit string
	}{
		installSource: {
			cli + "install:\n  source:\n    module: .\n    main: ./cmd/talosctl\n",
			sourcePin + "\n" + gitPin + "\n", talosCommit,
		},
		installRelease: {cli + "install:\n  release: {}\n", releasePins + "\n", ""},
		installWolfi: {
			cli + "install:\n  wolfi:\n    apk: talosctl\n    binPath: /usr/bin/talosctl\n",
			gitPin + "\nT: 1.14.8-r2 # kpt-set: ${https://packages.wolfi.dev/os?name=talosctl}\n", "",
		},
	} {
		r, err := record.Parse(tc.record)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		pinned, err := tools.FromRecord(r, "modules/siderolabs/talos", tools.SDK{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		err = readPin(pinned, tc.env)
		if err != nil || pinned.Repo != talosRepo || pinned.Ref != talosRef ||
			pinned.Commit != tc.commit {
			t.Errorf("%s: pinned %s at %q, commit %q, %v; want %s, commit %q", name,
				pinned.Repo, pinned.Ref, pinned.Commit, err, talosRef, tc.commit)
		}
	}
}
