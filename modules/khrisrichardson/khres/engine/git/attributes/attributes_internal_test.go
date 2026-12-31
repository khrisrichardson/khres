// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package attributes

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	// nested is the .gitattributes of a directory of the fixtures.
	nested = "a/" + model.Attributes
	// below is a file in a directory.
	below = "x/a"
	// gen is a file most fixtures mark generated, and hand one they don't.
	gen  = "gen.go"
	hand = "hand.go"
)

// cases are trees of .gitattributes files, with the files they mark generated
// and those they don't.
var cases = map[string]struct {
	rules     tree.Files
	generated []string
	authored  []string
}{
	"set or true marks a file, false does not": {
		tree.Files{model.Attributes: "# f linguist-generated\na linguist-generated\n" +
			"b linguist-generated=true\nc linguist-generated=false\nd linguist-generated=1\n" +
			"e linguist-vendored\nf text eol=lf\n"},
		[]string{"a", below, "b"},
		[]string{"c", "d", "e", "f", "a/z"},
	},
	"a value that is neither true nor false leaves the other attribute to decide": {
		tree.Files{model.Attributes: "a linguist-generated=1 gitlab-generated\n"},
		[]string{"a"},
		nil,
	},
	"a line may be a byte short of the longest": {
		tree.Files{model.Attributes: "a linguist-generated" + strings.Repeat(" ", longest-21) +
			"\nb linguist-generated" + strings.Repeat(" ", longest-20) + "\n"},
		[]string{"a"},
		[]string{"b"},
	},
	"an empty pattern matches nothing": {
		tree.Files{model.Attributes: "\"\" linguist-generated\na linguist-generated\n"},
		[]string{"a"},
		[]string{`""`, "b"},
	},
	"either forge's attribute marks a file": {
		tree.Files{model.Attributes: "a gitlab-generated\nb gitlab-generated=true\n" +
			"*.go linguist-generated gitlab-generated\nhand.go -gitlab-generated\n" +
			"own.go -linguist-generated\nfree.go !gitlab-generated\n"},
		[]string{"a", "b", gen, "free.go"},
		[]string{hand, "own.go"},
	},
	"the last entry that matches decides": {
		tree.Files{model.Attributes: "*.go linguist-generated\nhand.go -linguist-generated\n" +
			"free.go !linguist-generated\nno.go linguist-generated=false\n" +
			"no.go text\ngen.go text\n"},
		[]string{gen, "x/gen.go"},
		[]string{hand, "x/hand.go", "free.go", "no.go"},
	},
	"a deeper entry decides, whatever else it gives": {
		tree.Files{
			model.Attributes: "a/** linguist-generated\n",
			nested:           "hand.go text -linguist-generated\ngen.go -text\n",
		},
		[]string{"a/gen.go", "a/b/gen.go"},
		[]string{"a/hand.go", "a/b/hand.go", hand},
	},
	"a nested file marks what is below it": {
		tree.Files{nested: "/main.go linguist-generated\nb/c.go linguist-generated\n" +
			"*.md gitlab-generated\n"},
		[]string{"a/main.go", "a/b/c.go", "a/b/x.md"},
		[]string{"main.go", "a/b/main.go", "b/c.go", "x.md", "ab/x.md"},
	},
	"a macro gives what it defines": {
		tree.Files{model.Attributes: "[attr]made linguist-generated text\n[attr]all made\n" +
			"*.go made\n*.md all\nhand.go -made\nmine.go linguist-generated=false made\n" +
			"ours.go made linguist-generated=false\n"},
		[]string{gen, "x.md", "mine.go"},
		[]string{hand, "ours.go"},
	},
	"only the root file defines a macro": {
		tree.Files{nested: "[attr]made linguist-generated\n*.go made\n"},
		nil,
		[]string{"a/gen.go"},
	},
	"an entry Git does not read gives nothing": {
		tree.Files{model.Attributes: "!a linguist-generated\nb linguist-generated bad,name\n" +
			"c/ linguist-generated\n[d linguist-generated\ne builtin_x linguist-generated\n" +
			"f linguist-generated " + strings.Repeat("x", longest) + "\n[attr]-x linguist-generated\n"},
		nil,
		[]string{"a", "!a", "b", "c", "c/d", "[d", "d", "e", "f"},
	},
	"stars match any elements, and a bracket no slash": {
		tree.Files{model.Attributes: "a/**\\/b linguist-generated\nc[!-0]d linguist-generated\n" +
			"c[^x]e/f linguist-generated\n"},
		[]string{"a/b/b", "a/x/y/b", "c.d", "c.e/f"},
		[]string{"a/x", "c/d", "c/e/f"},
	},
	"a byte order mark is no part of a pattern": {
		tree.Files{model.Attributes: "\ufeffa linguist-generated\n"}, []string{"a"}, []string{"b"},
	},
	"a quoted pattern is read as Git reads it": {
		tree.Files{model.Attributes: "\"a b\" linguist-generated\n" +
			`"\303\251\t" linguist-generated` + "\n" + `"c\x64" linguist-generated` + "\r\n"},
		[]string{"a b", "é\t"},
		[]string{"a", "b", "cd"},
	},
	"a directory's pattern does not reach below it": {
		tree.Files{model.Attributes: "a linguist-generated\n/b linguist-generated\n" +
			"c/** linguist-generated\n"},
		[]string{"c/x", "c/x/y", below},
		[]string{"a/x", "b/x", "c"},
	},
}

func TestGenerated(t *testing.T) {
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rules, err := Read(t.Context(), c.rules)
			if err != nil {
				t.Fatal(err)
			}

			for _, file := range c.generated {
				if !rules.Generated(file) {
					t.Errorf("%q is not generated", file)
				}
			}

			for _, file := range c.authored {
				if rules.Generated(file) {
					t.Errorf("%q is generated", file)
				}
			}
		})
	}
}

// A mark is the entry Git goes by, with the comment right above it or above its neighbors.
func TestMarker(t *testing.T) {
	rules, err := Read(t.Context(), tree.Files{
		".gitattributes": "# all\n\n# one\n#two\na linguist-generated\nb linguist-generated\n" +
			"# three\nc linguist-generated\n\n# parted\n\nd linguist-generated\ne linguist-generated\n",
		"x/.gitattributes": "# deeper\na gitlab-generated\nb -linguist-generated\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"a": "one\ntwo", "b": "one\ntwo", "c": "three", "d": "", below: "deeper", "x/c": "three",
	} {
		if got := rules.Marker(name); got == nil || got.Comment != want {
			t.Errorf("Marker(%q) = %+v, want the comment %q", name, got, want)
		}
	}

	for _, name := range []string{"x/b", "z"} {
		if got := rules.Marker(name); got != nil {
			t.Errorf("Marker(%q) = %+v, want none", name, got)
		}
	}
}

// unreadable is a tree whose files can be found but not read.
type unreadable struct{ tree.Files }

func (unreadable) Contents(context.Context, string) (string, error) {
	return "", os.ErrPermission
}

// A .gitattributes that can't be read is an error, not a file that marks
// nothing.
func TestReadFails(t *testing.T) {
	_, err := Read(t.Context(), unreadable{tree.Files{nested: ""}})
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("Read = %v, want %v", err, os.ErrPermission)
	}
}

// The cases are what Git says of them too.
func TestCasesAreGits(t *testing.T) {
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			files := slices.Concat(c.generated, c.authored)
			git := checkAttr(t, c.rules, files)

			for i, file := range files {
				if want := i < len(c.generated); git[file] != want {
					t.Errorf("Git says %q is generated: %v, want %v", file, git[file], want)
				}
			}
		})
	}
}

// Rules written at random give each path what git check-attr gives it.
func TestGeneratedMatchesGit(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same trees every run, not a secret
	elements := []string{
		"a", "b", "ab", "a.go", "*", "**", "***", "*.go", "?", "a*", "a**", "**a", "*b*", "a?b",
		"[ab]", "[!a]", "[^a]*", "[a-b].go", "[]]", "[]-a]", "[a-]", "[[:alpha:]]", "[[:nope:]]",
		"[[:a]", "[!-0]", "[+-0]", `[\]a]`, `[a-\b]`, "[a", "a]", "[", `\a`, `\*`, `\`, `a\`,
		"{a,b}", "é", "",
	}
	names := []string{
		"a", "b", "aab", "a.go", "b.go", "*", "]", "[a", "a]", "-", ":", "é", "{a,b}", "/a",
	}
	states := []string{
		"linguist-generated", "-linguist-generated", "!linguist-generated", "linguist-generated=true",
		"linguist-generated=false", "gitlab-generated", "-gitlab-generated", "text", "made", "-made",
		"other", "made=true", "bad,name", "-linguist-generated=true",
	}

	pick := func(from []string) string { return from[random.IntN(len(from))] }
	join := func(from []string) string {
		parts := make([]string, 1+random.IntN(4))
		for i := range parts {
			parts[i] = pick(from)
		}

		return strings.Join(parts, "/")
	}

	for range 40 {
		rules := tree.Files{}

		for _, dir := range []string{"", "a", "a/b", "b"} {
			var b strings.Builder

			for range 12 {
				if random.IntN(6) == 0 {
					fmt.Fprintf(&b, "[attr]%s %s\n", pick([]string{"made", "other"}), pick(states))
				}

				fmt.Fprintf(&b, "%s %s %s\n", join(elements), pick(states), pick(states))
			}

			rules[path.Join(dir, model.Attributes)] = b.String()
		}

		files := make([]string, 200)
		for i := range files {
			files[i] = path.Clean(strings.TrimLeft(join(names), "/"))
		}

		read, err := Read(t.Context(), rules)
		if err != nil {
			t.Fatal(err)
		}

		git := checkAttr(t, rules, files)
		for _, file := range files {
			if got := read.Generated(file); got != git[file] {
				t.Fatalf("Generated(%q) = %v, Git says %v:\n%v", file, got, git[file],
					map[string]string(rules))
			}
		}
	}
}

// checkAttr returns which of files Git gives the attributes of a generated file
// under rules.
func checkAttr(t *testing.T, rules tree.Files, files []string) map[string]bool {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found")
	}

	dir := t.TempDir()

	for name, contents := range rules {
		at := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(at, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	run := func(stdin string, args ...string) string {
		//nolint:gosec // runs git on a temporary repository
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "HOME="+dir, "XDG_CONFIG_HOME="+dir,
			"GIT_CONFIG_NOSYSTEM=1", "GIT_ATTR_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		cmd.Stdin = strings.NewReader(stdin)

		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}

		return string(out)
	}

	run("", "init", "-q")

	answers := strings.Split(run(strings.Join(files, "\x00")+"\x00",
		append([]string{"check-attr", "-z", "--stdin"}, generatedAttributes...)...), "\x00")
	marked := map[string]map[string]string{}

	for answer := range slices.Chunk(answers[:len(answers)-1], 3) {
		if marked[answer[0]] == nil {
			marked[answer[0]] = map[string]string{}
		}

		marked[answer[0]][answer[1]] = answer[2]
	}

	out := map[string]bool{}

	for file, values := range marked {
		yes, no := false, false

		for _, v := range values {
			yes = yes || v == "set" || v == "true"
			no = no || v == "unset" || v == "false"
		}

		out[file] = yes && !no
	}

	return out
}

// An entry of the root file that marks nothing is not one that marks.
func TestMarking(t *testing.T) {
	entries := Marking("[attr]made linguist-generated\n/a made\n\"b c\" gitlab-generated\n" +
		"d -linguist-generated\ne text\nf linguist-generated -gitlab-generated\n")

	patterns := make([]string, 0, len(entries))
	for i := range entries {
		patterns = append(patterns, entries[i].Pattern)
	}

	if want := []string{"/a", `"b c"`}; !slices.Equal(patterns, want) {
		t.Fatalf("Marking = %q, want %q", patterns, want)
	}

	if !entries[0].Matches("a") || entries[0].Matches("b/a") || !entries[1].Matches("x/b c") {
		t.Error("an entry does not match what its pattern does")
	}
}

// The pattern Pattern writes matches what include does.
func TestPattern(t *testing.T) {
	files := tree.Files{
		"dagger.lock": "", "x/dagger.lock": "", "go.sum": "", "x/go.sum": "", "a/b.json": "",
	}

	for _, include := range []string{"dagger.lock", "**/go.sum", "a/b.json"} {
		want, err := files.Matching(t.Context(), []string{include})
		if err != nil {
			t.Fatal(err)
		}

		files[model.Attributes] = Pattern(include) + " linguist-generated\n"

		rules, err := Read(t.Context(), files)
		if err != nil {
			t.Fatal(err)
		}

		delete(files, model.Attributes)

		for file := range files {
			if got := rules.Generated(file); got != slices.Contains(want, file) {
				t.Errorf("%s: %s is generated: %v", include, file, got)
			}
		}
	}
}

// The YAML files no generator writes are the .yaml files and then the .yml,
// but those a .gitattributes at any depth marks generated.
func TestAuthoredYAMLIn(t *testing.T) {
	authored := []string{"a.yaml", "c/e.yaml", "c/d.yml"}

	source := tree.Files{
		model.Attributes:       "gen.yaml linguist-generated\n",
		"out/.gitattributes":   "* linguist-generated=true\n",
		"gen.yaml":             "",
		"out/b.yaml":           "",
		"c/f.json":             "",
		"d/.gitattributes/x.y": "",
	}
	for _, file := range authored {
		source[file] = ""
	}

	got, err := AuthoredYAMLIn(t.Context(), source)
	if err != nil || !slices.Equal(got, authored) {
		t.Errorf("AuthoredYAMLIn = %q, %v; want %q", got, err, authored)
	}

	delete(source, model.Attributes)
	delete(source, "out/.gitattributes")

	want := []string{"a.yaml", "c/e.yaml", "gen.yaml", "out/b.yaml", "c/d.yml"}

	got, err = AuthoredYAMLIn(t.Context(), source)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("AuthoredYAMLIn = %q, %v; want %q", got, err, want)
	}
}
