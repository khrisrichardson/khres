// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// FuzzParseOverrides checks that each override read names a package, the version of it
// that is replaced and the one that replaces it, so none replaces every version.
func FuzzParseOverrides(f *testing.F) {
	for _, contents := range []string{
		`{"katex@0.16.47": "0.18.2", "@scope/c@2.0.0": "2.0.1"}`,
		`{"katex": "0.18.2"}`,
		`{"@scope/c": "2.0.1"}`,
		`{"katex@0.16.47": ""}`,
		`{"@0.16.47": "0.18.2"}`,
		`{}`,
		`null`,
	} {
		f.Add([]byte(contents))
	}

	f.Fuzz(func(t *testing.T, contents []byte) {
		overrides, err := parseOverrides(contents)
		if err != nil {
			return
		}

		for key, version := range overrides {
			at := strings.LastIndex(key, "@")
			if at < 1 || strings.TrimSpace(key[at+1:]) == "" || strings.TrimSpace(version) == "" {
				t.Errorf("parseOverrides(%q) takes %q to %q", contents, key, version)
			}
		}
	})
}
