// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"strings"
	"testing"
)

// FuzzRead checks that every pin Read returns stands on a line that holds its
// marker as written, or in a Dockerfile or a unit below one, and that reading the same
// text again returns as many.
func FuzzRead(f *testing.F) {
	for _, seed := range []string{
		"a: v1 # pin: pkg:npm/x\n",
		"a:\n- b: 'v1' # pin: pkg:oci/x?repository_url=ghcr.io/o/x # kpt-set: ${y}\n",
		"- uses: a/b/c@39d5bdcf34db54e944facac5cf6e8b03db5e2b99 # pin: pkg:github/a/b\n",
		"image: g.io/o/x:1 # pin: pkg:oci/x?repository_url=g.io/o/x\n",
		"a: [ # pin: pkg:npm/x\n  v1]\n--- # pin: pkg:npm/x\n",
		"package a\nconst a = \"v1\" // pin: pkg:golang/go\n",
		"package a\nvar a = map[string]string{\n\t\"x\": `v1`, // pin: pkg:npm/x\n}\n",
		"[[a]]\nb = { c = ['v1'] } # pin: pkg:npm/x\n",
		"a = [ # pin: pkg:npm/x\n\"v1\", # why\n# pin: pkg:npm/x\n]\n",
		"# pin: pkg:npm/x\nARG a=v1\nENV b=1 \\\n  # pin: pkg:npm/x\n  c='v1'\n",
		"FROM x AS y\nRUN <<E\n# pin: pkg:npm/x\nE\n",
		"a \"b\" {\n  c = [{ d = \"v1\" }] // pin: pkg:npm/x\n}\ne = <<E\nx\nE\n",
		"[A]\n; pin: pkg:npm/x\nEnvironment=\"B=v1\"\n" +
			"# pin: pkg:npm/x\nTag = v1\nC=a \\\nb\n",
		"f() {\n  local a=${b:-\"v1\"} # pin: pkg:npm/x\n}\nc=(\nv1 # pin: pkg:npm/x\n)\n",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, contents string) {
		for _, file := range []string{
			yamlFile, goFile, tomlFile, shellFile, dockerfile, hclFile, unitFile,
		} {
			pins, err := Read(file, contents)
			if err != nil {
				continue
			}

			lines := strings.Split(contents, "\n")

			for i := range pins {
				p, line := &pins[i], pins[i].Line
				if file == dockerfile || file == unitFile {
					line--
				}

				if line < 1 || line > len(lines) || !strings.Contains(lines[line-1], p.Written) {
					t.Errorf("Read(%s, %q) = %+v, whose marker is not there", file, contents, *p)
				}
			}

			if again, err := Read(file, contents); err != nil || len(again) != len(pins) {
				t.Errorf("Read(%s, %q) again = %+v, %v; want %+v", file, contents, again, err, pins)
			}
		}
	})
}
