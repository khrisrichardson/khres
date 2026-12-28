// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// FuzzParse checks that a record Parse reads, written by Marshal, reads back as
// the same record, so a record generate writes again says what the one
// it read said.
func FuzzParse(f *testing.F) {
	// testdata/fuzz keeps an empty list, which reads back as none.
	const tool = "cli:\n  repo: github.com/example/widget\n  pkg: cmd/widget\n"

	for _, contents := range []string{
		tool + "framework:\n  cobra: {depth: 3}\ninstall:\n  release: {}\n",
		tool + "framework:\n  flag:\n    args:\n    - -test\n    - ./...\ninstall:\n  release: {}\n",
		tool + "  env:\n    CGO_ENABLED: \"0\"\n  files:\n    version.txt: ${tag}\n" +
			"framework:\n  kingpin: {depth: 2}\n" +
			"install:\n  source:\n    module: .\n    main: ./cmd/widget\n    branch: main\n" +
			"    floors:\n      golang.org/x/net: v0.38.0\n  named: true\n",
		tool + "framework:\n  flag: {}\ninstall:\n  wolfi: {apk: widget, binPath: /usr/bin/widget}\n",
		tool + "framework:\n  flag: {}\ninstall:\n  npm: {package: '@scope/widget'}\n",
		tool + "  flags:\n  - {command: sign, name: key, type: Secret}\n" +
			"  - {name: token, type: Secret, env: WIDGET_TOKEN, source: https://example.com/widget/env}\n" +
			"framework:\n  cobra: {depth: 2}\ninstall:\n  release: {}\n",
		tool + "framework:\n  kong: {depth: 3}\ninstall:\n  release: {}\n",
		"repo: github.com/example/widget\nframework: cobra\n",
		cli.Header + tool,
	} {
		f.Add(contents)
	}

	f.Fuzz(func(t *testing.T, contents string) {
		r, err := cli.Parse(contents)
		if err != nil {
			if r != nil {
				t.Errorf("Parse(%q) = %+v with %v", contents, r, err)
			}

			return
		}

		written, err := cli.Marshal(r)
		if err != nil {
			t.Fatalf("Marshal(Parse(%q)) = %v", contents, err)
		}

		// A field left out reads as nil, and one written empty as empty: the
		// same to every reader, so the records are compared as written.
		again, err := cli.Parse(written)
		if err != nil {
			t.Fatalf("Parse(%q) = %+v, written as %q, reads %v", contents, r, written, err)
		}

		if rewritten, err := cli.Marshal(again); err != nil || rewritten != written {
			t.Errorf("Parse(%q) = %+v, written as %q, reads %+v, written as %q, %v",
				contents, r, written, again, rewritten, err)
		}
	})
}
