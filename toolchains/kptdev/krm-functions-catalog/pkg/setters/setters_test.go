// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package setters

import (
	"maps"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// A value whose setter is given is written in its own style, a template's other
// setters keep what the value holds, and the rest of the file stays as written.
func TestWrite(t *testing.T) {
	const in = `# A comment.
plain: v1 # kpt-set: ${dagger.toml}
quoted: "img:v1@sha256:00" # kpt-set: img:${dagger.toml}@${dagger.toml@digest}
other: "x:2" # kpt-set: x:${https://example.com/x.git}
mixed: f/abc:v9 # kpt-set: f/${schematic.yaml}:${talos}
number: 11 # kpt-set: ${count}
tagged: !!str 11 # kpt-set: ${tagged}
---
untouched: v1
`

	got, lines, err := Write(in, map[string]string{
		"count": "e3", "tagged": "12",
		"dagger.toml": "v2", "dagger.toml@digest": "sha256:ff", "schematic.yaml": "def",
	})
	if err != nil {
		t.Fatal(err)
	}

	const want = `# A comment.
plain: v2 # kpt-set: ${dagger.toml}
quoted: "img:v2@sha256:ff" # kpt-set: img:${dagger.toml}@${dagger.toml@digest}
other: "x:2" # kpt-set: x:${https://example.com/x.git}
mixed: f/def:v9 # kpt-set: f/${schematic.yaml}:${talos}
number: e3 # kpt-set: ${count}
tagged: !!str 12 # kpt-set: ${tagged}
---
untouched: v1
`
	if got != want {
		t.Errorf("Write =\n%s\nwant\n%s", got, want)
	}

	if want := []int{2, 3, 5, 6, 7}; !slices.Equal(lines, want) {
		t.Errorf("Write wrote lines %v, want %v", lines, want)
	}

	for name, bad := range map[string]string{
		"a value its template does not match": "a: other # kpt-set: img:${dagger.toml}\n",
		"a block scalar":                      "a: | # kpt-set: ${dagger.toml}\n  v1\n",
	} {
		if _, _, err := Write(bad, map[string]string{"dagger.toml": "v2"}); err == nil {
			t.Errorf("Write accepted %s", name)
		}
	}
}

// version is a value the tests write.
const version = "v1"

func TestRender(t *testing.T) {
	const template = "f.dev/installer/${schematic.yaml}:${t.git}"

	values, ok := Values(template, "f.dev/installer/abc:v1.14.7")
	if !ok {
		t.Fatal("Values did not read the value")
	}

	values["schematic.yaml"] = "def"
	if got, ok := Render(template, values); !ok || got != "f.dev/installer/def:v1.14.7" {
		t.Errorf("Render = %q, %v; want f.dev/installer/def:v1.14.7", got, ok)
	}

	if _, ok := Render(template, map[string]string{"t.git": version}); ok {
		t.Error("Render wrote a template with a setter it has no value for")
	}
}

// A value matches its template only whole, with every setter writing something,
// and a setter named twice writing the same thing twice.
func TestValues(t *testing.T) {
	for _, tt := range []struct {
		template, value string
		want            map[string]string
	}{
		{"${a}", version, map[string]string{"a": version}},
		{
			"img:${a}@${a@digest}", "img:v1@sha256:00",
			map[string]string{"a": version, "a@digest": "sha256:00"},
		},
		{"${a}-${a}", "v1-v1", map[string]string{"a": version}},
		{"${a}-${a}", "v1-v2", nil},
		{"img:${a}", "img:", nil},
		{"img:${a}", "other:v1", nil},
		{"no setter", "no setter", nil},
	} {
		got, ok := Values(tt.template, tt.value)
		if ok != (tt.want != nil) || !maps.Equal(got, tt.want) {
			t.Errorf("Values(%q, %q) = %v, %v; want %v", tt.template, tt.value, got, ok, tt.want)
		}
	}
}

// A template's setters are named once each, in the order it first names them.
func TestNames(t *testing.T) {
	got := Names("${b}/${a}@${b}")
	if want := []string{"b", "a"}; !slices.Equal(got, want) {
		t.Errorf("Names = %v, want %v", got, want)
	}
}

// Only a setter comment holds a template.
func TestTemplate(t *testing.T) {
	if got, ok := Template(" #  kpt-set: ${a}  "); !ok || got != "${a}" {
		t.Errorf("Template = %q, %v; want ${a}", got, ok)
	}

	if _, ok := Template("# a comment"); ok {
		t.Error("Template read a template from a plain comment")
	}
}

// Walk visits a node before the nodes under it, in the order the document holds
// them.
func TestWalk(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("a: [b, c]\nd: e\n"), &doc); err != nil {
		t.Fatal(err)
	}

	var scalars []string

	Walk(&doc, func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			scalars = append(scalars, n.Value)
		}
	})

	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(scalars, want) {
		t.Errorf("Walk visited %v, want %v", scalars, want)
	}
}
