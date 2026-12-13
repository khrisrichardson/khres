// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	record "github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/toolchain"
)

func TestPinnedRef(t *testing.T) {
	const (
		commit = "0123456789abcdef0123456789abcdef01234567"
		digest = commit + "0123456789abcdef01234567"
		cli    = "cli:\n  repo: github.com/siderolabs/talos\n  pkg: cmd/talosctl\n" +
			"framework:\n  cobra:\n    depth: 3\n"
	)
	for name, tc := range map[string]struct {
		record, env, want string
		commit            bool
	}{
		"source": {
			cli + "install:\n  source:\n    module: .\n    main: ./cmd/talosctl\n",
			"K: v1.14.7@sha1:" + commit + " # kpt-set: ${https://github.com/siderolabs/talos.git}" +
				"@sha1:${https://github.com/siderolabs/talos.git?ref/hash/string}\n",
			commit, true,
		},
		"release": {
			cli + "install:\n  release: {}\n",
			"K: v1.14.7@sha256:" + digest + " # kpt-set: ${https://github.com/siderolabs/talos/releases/" +
				"latest/download/talosctl-linux-amd64}\n",
			"v1.14.7", false,
		},
		"wolfi": {
			cli + "install:\n  wolfi:\n    apk: talosctl\n    binPath: /usr/bin/talosctl\n",
			"K: 1.14.7-r2 # kpt-set: ${https://packages.wolfi.dev/os?name=talosctl}\n" +
				"G: 2.56.1-r4 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
			"v1.14.7", false,
		},
	} {
		r, err := record.Parse(tc.record)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		ref, commit, err := pinnedRef(r, []byte(tc.env))
		if err != nil || ref != tc.want || commit != tc.commit {
			t.Errorf("%s: pinnedRef = %q, %v, %v; want %q, %v", name, ref, commit, err, tc.want, tc.commit)
		}
	}
}
