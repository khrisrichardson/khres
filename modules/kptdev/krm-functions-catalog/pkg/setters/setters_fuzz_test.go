// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package setters_test

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// FuzzValues checks that a value read against a template renders back to
// itself: Render undoes Values wherever Values reads one.
func FuzzValues(f *testing.F) {
	for _, seed := range [][2]string{
		{"${https://github.com/kubernetes/kubernetes.git}", "v1.37.4"},
		{
			"actions/checkout@${https://github.com/actions/checkout.git?ref/hash/string}",
			"actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1",
		},
		{
			"ghcr.io/siderolabs/installer:${https://github.com/siderolabs/talos.git}",
			"ghcr.io/siderolabs/installer:v1.0.0",
		},
		{"${a}-${b}-${a}", "x-y-x"},
	} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(t *testing.T, template, value string) {
		values, ok := setters.Values(template, value)
		if !ok {
			return
		}

		if got, ok := setters.Render(template, values); !ok || got != value {
			t.Errorf("Render(%q, Values(...)) = %q, %v; want %q", template, got, ok, value)
		}
	})
}

// talos is the setter FuzzWrite writes.
const talos = "https://github.com/siderolabs/talos.git"

// FuzzWrite checks that a setter's value written into YAML in place reads back
// as that value at every scalar whose template names it, that no line Write
// does not report changes, and that writing again changes nothing.
func FuzzWrite(f *testing.F) {
	for _, seed := range []string{
		"value: 1.0.0 # kpt-set: ${" + talos + "}\n",
		"image: ghcr.io/siderolabs/installer:v1.0.0 # kpt-set: " +
			"ghcr.io/siderolabs/installer:${" + talos + "}\n",
		"a:\n  - b: 'v1' # kpt-set: ${" + talos + "}\n  - c: d\n",
		"a: # kpt-set: ${" + talos + "}\n",
		"a: v1 # pin: pkg:github/siderolabs/talos # kpt-set: ${" + talos + "}\n",
		"version: v1.37.4 # kpt-set: ${https://github.com/kubernetes/kubernetes.git}\n" +
			"---\nx: 1 # kpt-set: ${" + talos + "}\n",
	} {
		f.Add(seed, "v1.12.0")
	}

	f.Fuzz(func(t *testing.T, contents, value string) {
		values := map[string]string{talos: value}

		out, lines, err := setters.Default.Write(contents, values)
		if err != nil {
			return
		}

		before, after := strings.SplitAfter(contents, "\n"), strings.SplitAfter(out, "\n")
		if len(before) != len(after) {
			t.Fatalf("Write(%q) = %q: %d lines, want %d", contents, out, len(after), len(before))
		}

		for i := range before {
			if before[i] != after[i] && !slices.Contains(lines, i+1) {
				t.Errorf("Write(%q) changed line %d, which it did not report in %v", contents, i+1, lines)
			}
		}

		if again, _, err := setters.Default.Write(out, values); err != nil || again != out {
			t.Errorf("Write(Write(%q)) = %q, %v; want %q", contents, again, err, out)
		}

		holds(t, out, value)
	})
}

// holds fails t unless every scalar of out whose template names talos
// holds value for it.
func holds(t *testing.T, out, value string) {
	t.Helper()

	dec := yaml.NewDecoder(bytes.NewBufferString(out))

	for {
		var doc yaml.Node

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return
		}

		if err != nil {
			t.Fatalf("read %q back: %v", out, err)
		}

		setters.Walk(&doc, func(node *yaml.Node) {
			template, ok := setters.Default.Template(node.LineComment)
			if node.Kind != yaml.ScalarNode || !ok || !slices.Contains(setters.Names(template), talos) {
				return
			}

			if got, ok := setters.Values(template, node.Value); !ok || got[talos] != value {
				t.Errorf("%q reads back %q as %v, %v; want %s", out, node.Value, got, ok, value)
			}
		})
	}
}

// FuzzTemplate checks that Default reads a comment as kpt's own pattern for a
// setter comment does, once each comment of the line is taken on its own, so a
// key read without a pattern reads the same comments.
func FuzzTemplate(f *testing.F) {
	next := regexp.MustCompile(`\s#`)
	marks := regexp.MustCompile(`^#\s*kpt-set:`)
	kpt := regexp.MustCompile(`^#\s*kpt-set:\s*(\S+)\s*$`)

	for _, seed := range []string{
		"# kpt-set: ${a}", " #\tkpt-set:${a}\f", "# kpt-set: a b", "#kpt-set:", "# kpt-set: \u00a0x",
		"# pin: pkg:npm/x # kpt-set: ${a}", "# kpt-set: ${a}#b # why", "# kpt-set: ${a} # kpt-set: ${b}",
		"# kpt-set: #a",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, comment string) {
		var marked []string

		line := strings.TrimSpace(comment)
		if rest, ok := strings.CutPrefix(line, "#"); ok {
			for _, part := range next.Split(rest, -1) {
				if marks.MatchString("#" + part) {
					marked = append(marked, "#"+part)
				}
			}
		}

		var want string

		if len(marked) == 1 {
			if m := kpt.FindStringSubmatch(marked[0]); m != nil {
				want = m[1]
			}
		}

		got, ok := setters.Default.Template(comment)
		if ok != (want != "") || got != want {
			t.Errorf("Template(%q) = %q, %v; the pattern reads %q", comment, got, ok, want)
		}
	})
}
