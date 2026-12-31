// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"slices"
	"testing"
)

// A marker inside a string is found by its line, and one that is read, or that a comment shows
// as an example, is not.
func TestInText(t *testing.T) {
	const (
		mark    = " # pin: " + npm + "\n"
		slashes = " // pin: " + npm + "\n"
	)

	for name, tt := range map[string]struct {
		file, contents string
		want           []int
	}{
		"a script":         {shellFile, "cat <<EOF\nB=v0" + mark + "EOF\nA=v1" + mark, []int{2}},
		"above, in one":    {shellFile, "cat <<EOF\n#" + mark[2:] + "ARG B=v0\nEOF\n", []int{2}},
		"other comments":   {shellFile, "cat <<EOF\nb = 'v0';" + slashes + "EOF\n", []int{2}},
		"quoted":           {shellFile, "echo 'B=v0" + mark + "'\n", []int{1}},
		"an example":       {shellFile, "# as in A=v1" + mark + "A=v1" + mark, nil},
		"no marker":        {shellFile, "cat <<EOF\nB=v0 # spin: " + npm + "\nEOF\n", nil},
		"HCL":              {hclFile, "a = <<E\nv0" + mark + "E\nb = \"v1\"" + slashes, []int{2}},
		"an example, HCL":  {hclFile, "// as in b = \"v1\"" + slashes, nil},
		"YAML":             {"a.yaml", "run: |\n  A=v0" + mark + "a: v1" + mark, []int{2}},
		"TOML":             {"a.toml", "a = '''\nA=v0" + mark + "'''\nb = 'v1'" + mark, []int{2}},
		"Go":               {"a.go", "package a\n\nconst a = `\nA=v0" + mark + "`\n", nil},
		"a Dockerfile":     {"Dockerfile", "#" + mark[2:] + "ARG A=v1\n", nil},
		"a unit":           {"a.container", "[Container]\n#" + mark[2:] + "Image=v1\n", nil},
		"of no kind it is": {"a.txt", "A=v0" + mark, nil},
	} {
		got, err := InText(tt.file, tt.contents)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s: InText(%q) = %v, %v; want %v", name, tt.contents, got, err, tt.want)
		}
	}

	if got, err := InText(shellFile, "true"+mark); err == nil {
		t.Errorf("InText of what Read refuses = %v; want an error", got)
	}
}
