// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package setters_test

import (
	"maps"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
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

	got, lines, err := setters.Default.Write(in, map[string]string{
		"count": "e3", "tagged": "12",
		"dagger.toml": next, "dagger.toml@digest": "sha256:ff", "schematic.yaml": "def",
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
		"a key with no value":                 "a: # kpt-set: ${dagger.toml}\n",
		"a key of a list":                     "a: # kpt-set: ${dagger.toml}\n- v1\n",
		"a key of a mapping":                  "- a: # kpt-set: ${dagger.toml}\n    b: v1\n",
	} {
		if _, _, err := setters.Default.Write(bad, map[string]string{"dagger.toml": next}); err == nil {
			t.Errorf("Write accepted %s", name)
		}
	}
}

// version is a value the tests write.
const version = "v1"

// single is a template of one setter.
const single = "${a}"

// next is the value a test writes in place of the one it reads.
const next = "v2"

func TestRender(t *testing.T) {
	const template = "f.dev/installer/${schematic.yaml}:${t.git}"

	values, ok := setters.Values(template, "f.dev/installer/abc:v1.14.7")
	if !ok {
		t.Fatal("Values did not read the value")
	}

	values["schematic.yaml"] = "def"
	if got, ok := setters.Render(template, values); !ok || got != "f.dev/installer/def:v1.14.7" {
		t.Errorf("Render = %q, %v; want f.dev/installer/def:v1.14.7", got, ok)
	}

	if _, ok := setters.Render(template, map[string]string{"t.git": version}); ok {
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
		got, ok := setters.Values(tt.template, tt.value)
		if ok != (tt.want != nil) || !maps.Equal(got, tt.want) {
			t.Errorf("Values(%q, %q) = %v, %v; want %v", tt.template, tt.value, got, ok, tt.want)
		}
	}
}

// A template's setters are named once each, in the order it first names them.
func TestNames(t *testing.T) {
	got := setters.Names("${b}/${a}@${b}")
	if want := []string{"b", "a"}; !slices.Equal(got, want) {
		t.Errorf("Names = %v, want %v", got, want)
	}
}

// Only a setter comment holds a template.
func TestTemplate(t *testing.T) {
	if got, ok := setters.Default.Template(" #  kpt-set: ${a}  "); !ok || got != single {
		t.Errorf("Template = %q, %v; want ${a}", got, ok)
	}

	if _, ok := setters.Default.Template("# a comment"); ok {
		t.Error("Template read a template from a plain comment")
	}
}

// A line may hold other comments beside the setter's, on either side.
func TestTemplateBesideOtherComments(t *testing.T) {
	for comment, want := range map[string]string{
		"# pin: pkg:npm/x # kpt-set: ${a}":            single,
		"# kpt-set: ${a} # pin: pkg:npm/x":            single,
		"# why # kpt-set: ${a} # pin: pkg:npm/x":      single,
		"# kpt-set: ${a}#b":                           "${a}#b",
		"# kpt-set: ${https://example.com/a#b} # why": "${https://example.com/a#b}",
		"# pin: pkg:npm/x#sub/path # kpt-set: ${a}":   single,
		"# pin: pkg:npm/x\t#kpt-set:\t${a}":           single,
		"# kpt-set: ${a} #":                           single,
		"# kpt-set: ${a} why":                         "",
		"# kpt-set: ${a} # kpt-set: ${b}":             "",
		"# see kpt-set: ${a}":                         "",
		"xkpt-set: ${a}":                              "",
		"# why# kpt-set: ${a}":                        "",
		"# pin: pkg:npm/x # my-kpt-set: ${a}":         "",
	} {
		if got, ok := setters.Default.Template(comment); got != want || ok != (want != "") {
			t.Errorf("Template(%q) = %q, %v; want %q", comment, got, ok, want)
		}
	}
}

// Write moves a value whose line holds other comments, and keeps each as it is.
func TestWriteKeepsOtherComments(t *testing.T) {
	values := map[string]string{"x": next}

	for in, want := range map[string]string{
		"a: v1 # pin: pkg:npm/x # kpt-set: ${x}\n":     "a: v2 # pin: pkg:npm/x # kpt-set: ${x}\n",
		"a: v1   #pin: x\t #  kpt-set:  ${x} \n":       "a: v2   #pin: x\t #  kpt-set:  ${x} \n",
		"a: v1 # kpt-set: ${x} # pin: pkg:npm/x\n":     "a: v2 # kpt-set: ${x} # pin: pkg:npm/x\n",
		"a: 'b #c v1' # pin: x # kpt-set: b #c ${x}\n": "a: 'b #c v1' # pin: x # kpt-set: b #c ${x}\n",
		"a: 'b#c v1' # kpt-set: b#c ${x}\n":            "",
		"a: 'b#c:v1' # why # kpt-set: b#c:${x}\n":      "a: 'b#c:v2' # why # kpt-set: b#c:${x}\n",
		"a: '# kpt-set: ${x}' # pin: pkg:npm/x\n":      "a: '# kpt-set: ${x}' # pin: pkg:npm/x\n",
		"a: v1 # kpt-set: ${x} and why\n":              "",
		"a: v1 # kpt-set: ${x} # kpt-set: ${y}\n":      "",
		"a: v1 # kpt-set: ${y} and why\n":              "a: v1 # kpt-set: ${y} and why\n",
		"a: v1 # kpt-set: see the README\n":            "a: v1 # kpt-set: see the README\n",
	} {
		got, _, err := setters.Default.Write(in, values)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("Write(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// A Marker reads only its own key's comments, and writes comments it reads.
func TestMarker(t *testing.T) {
	own := setters.Marker("example.com/set")

	if got, ok := own.Template(own.Comment("v${a}")); !ok || got != "v${a}" {
		t.Errorf("Template(Comment(v${a})) = %q, %v", got, ok)
	}

	for _, comment := range []string{
		setters.Default.Comment("${a}"),
		"# example.com/set:",
		"# example.com/set: ${a} ${b}",
		"# example.com/set ${a}",
		"example.com/set: ${a}",
	} {
		if got, ok := own.Template(comment); ok {
			t.Errorf("Template(%q) = %q, want no template", comment, got)
		}
	}

	in := "a: v1 # example.com/set: ${x}\nb: v1 # kpt-set: ${x}\n"

	got, lines, err := own.Write(in, map[string]string{"x": next})
	if err != nil || got != "a: v2 # example.com/set: ${x}\nb: v1 # kpt-set: ${x}\n" ||
		len(lines) != 1 {
		t.Errorf("Write = %q, %v, %v; want only its own key's line written", got, lines, err)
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

	setters.Walk(&doc, func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			scalars = append(scalars, n.Value)
		}
	})

	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(scalars, want) {
		t.Errorf("Walk visited %v, want %v", scalars, want)
	}
}

// A setter is bound to the name it is, or that it selects part of, and to the longest
// when several fit.
func TestBoundTo(t *testing.T) {
	const repo, next = "https://example.com/repo.git", "https://example.com/repo.git?next"

	names := []string{repo, next}
	for setter, want := range map[string]string{
		repo: repo, repo + "?semver/minor": repo, repo + "@digest": repo, repo + ":v1": repo,
		next: next, next + "?ref/hash/string": next,
		repo + "x": "", "https://example.com": "",
	} {
		for range 2 {
			if got, ok := setters.BoundTo(setter, slices.Values(names)); got != want || ok != (want != "") {
				t.Errorf("BoundTo(%q, %q) = %q, %v; want %q", setter, names, got, ok, want)
			}

			slices.Reverse(names)
		}
	}
}
