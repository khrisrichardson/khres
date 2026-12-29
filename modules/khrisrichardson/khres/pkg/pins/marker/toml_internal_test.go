// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"slices"
	"strings"
	"testing"
)

const (
	tomlFile = "a/dagger.toml"
	// repository is the purl of a repository that holds modules.
	repository = "pkg:github/o/r"
	// module is the source of a module of repository, at a commit.
	module = "github.com/o/r/" + moduleDir + "@" + sha1Hex
	// moduleDir is where in repository module is.
	moduleDir = "a/b"
)

// The source of a module in dagger.toml is read with its commit and its path in the
// repository.
func TestReadTOML(t *testing.T) {
	got, err := Read(tomlFile, "# why\n[modules.lint]\nsource = \""+module+"\" # pin: "+repository+
		"\n\n[modules.lint.settings]\nfix = true\n")

	want := []Pin{{
		File: tomlFile, Line: 3, Symbol: "modules.lint.source", Written: repository, Purl: repository,
		Version: sha1Hex, Algorithm: sha1, Digest: sha1Hex, Path: moduleDir,
	}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Read = %+v, %v; want %+v", got, err, want)
	}
}

// Path is where in its repository what a commit alone pins is.
func TestReadPath(t *testing.T) {
	const refused = "refused"

	for value, want := range map[string]string{
		module:                                    moduleDir,
		"github.com/o/r@" + sha1Hex:               "",
		"GitHub.com/O/R/a@" + sha1Hex:             refused,
		"github.com/O/R/a@" + sha1Hex:             "a",
		"o/r/.github/workflows/a.yaml@" + sha1Hex: ".github/workflows/a.yaml",
		"a/b@sha1:" + sha1Hex:                     "",
		"github.com/o/other/a@" + sha1Hex:         refused,
		"github.com/o/r/a@v1.0.0":                 refused,
		"github.com/o/r/a@" + sha1Hex[:12]:        refused,
		"github.com/o/r/a":                        refused,
		"https://github.com/o/r/a@" + sha1Hex:     refused,
	} {
		got, err := Read(tomlFile, "a = \""+value+"\" # pin: "+repository+"\n")

		switch {
		case want == refused:
			if err == nil || !strings.HasPrefix(err.Error(), tomlFile+": line 1: ") {
				t.Errorf("Read of %s = %+v, %v; want it refused by its line", value, got, err)
			}
		case err != nil || len(got) != 1 || got[0].Path != want:
			t.Errorf("Read of %s = %+v, %v; want the path %q", value, got, err, want)
		}
	}
}

// A marker beside a commit alone may name the branch it is of, and no release or commit.
func TestReadBranch(t *testing.T) {
	const named = " # pin: " + repository + "@"

	for branch, want := range map[string]string{
		"main": "main", "tool-v1.2.0": "tool-v1.2.0", moduleDir: moduleDir, "a%2Fb": moduleDir, "v1": v1,
		"v1.2.0": "", "1.2.0-rc.1": "", sha1Hex: "",
	} {
		contents := "a = \"" + module + "\"" + named + branch + "\n"

		got, err := Read(tomlFile, contents)
		if want == "" {
			if err == nil || !strings.HasPrefix(err.Error(), tomlFile+": line 1: ") {
				t.Errorf("Read of branch %s = %+v, %v; want it refused by its line", branch, got, err)
			}

			continue
		}

		pin := Pin{
			File: tomlFile, Line: 1, Symbol: "a", Written: repository + "@" + branch, Purl: repository,
			Version: want, Algorithm: sha1, Digest: sha1Hex, Path: moduleDir, Branch: true,
		}
		if err != nil || !slices.Equal(got, []Pin{pin}) {
			t.Errorf("Read of branch %s = %+v, %v; want %+v", branch, got, err, pin)

			continue
		}

		if commit, ok := got[0].TagCommit(); !ok || commit != sha1Hex {
			t.Errorf("TagCommit of branch %s = %s, %t; want its commit", branch, commit, ok)
		}

		moved := got[0]
		moved.Digest = newSha1

		if out, err := Write(tomlFile, contents, []Pin{moved}); err != nil ||
			out != strings.Replace(contents, "@"+sha1Hex+"\"", "@"+newSha1+"\"", 1) {
			t.Errorf("Write of branch %s = %q, %v; want its commit alone moved", branch, out, err)
		}

		moved.Version = "other"

		if out, err := Write(tomlFile, contents, []Pin{moved}); err == nil {
			t.Errorf("Write of another branch than %s = %q; want an error", branch, out)
		}
	}

	if got, err := Read(tomlFile, "a = \"v1@sha1:"+sha1Hex+"\""+named+"main\n"); err == nil {
		t.Errorf("Read of a branch beside a version = %+v; want an error", got)
	}
}

// A value is named by its keys, wherever TOML lets it stand.
func TestReadTOMLSymbols(t *testing.T) {
	const mark = " # pin: " + npm + "\n"

	for contents, want := range map[string]string{
		"a = 'v1'" + mark:                                            "a",
		"a = \"v1\"" + strings.TrimSpace(mark):                       "a",
		"a = \"v1\" # why" + mark:                                    "a",
		"a = \"v1\" # pin: " + npm + "\r\nb = 1\r\n":                 "a",
		"a.b = \"v1\"" + mark:                                        "a.b",
		"[x.\"y.z\"]\na = \"v1\"" + mark:                             "x.y.z.a",
		"[[x]]\na = 1\n[[x]]\n[x.y]\na = \"v1\"" + mark:              "x[1].y.a",
		"[[x]]\n[[x.y]]\n[[x.y]]\na = \"v1\"" + mark:                 "x[0].y[1].a",
		"a = [\n  \"v0\", # why\n  # more\n  \"v1\"," + mark + "]\n": "a[1]",
		"a = { b = { c = \"v1\" } }" + mark:                          "a.b.c",
		"a = \"v1\"" + mark + "b = \"x # pin: " + npm + "\"\n":       "a",
		"a = \"v1\"" + mark + "b = '''\nx # pin: " + npm + "\n'''\n": "a",
		"# as in a = \"v1\"" + mark + "a = \"v1\"" + mark:            "a",
	} {
		got, err := Read(tomlFile, contents)
		if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Version != v1 {
			t.Errorf("Read(%q) = %+v, %v; want %s", contents, got, err, want)
		}
	}
}

// A marker that stands beside no string of its own is refused by its line, never skipped.
func TestReadTOMLRefuses(t *testing.T) {
	const mark = "# pin: " + npm + "\n"

	for contents, line := range map[string]string{
		mark + "a = \"v1\"\n":                             "1",
		"a = \"v1\"\n" + mark:                             "2",
		"[a] " + mark + "b = \"v1\"\n":                    "1",
		"[a] # why " + mark:                               "1",
		"a = 1 " + mark:                                   "1",
		"a = [\"v1\", \"v1\"] " + mark:                    "1",
		"a = [\"v1\", 1] " + mark:                         "1",
		"a = [ " + mark + "  \"v1\"]\n":                   "1",
		"a = [\n\"v1\"\n# why\n" + mark + "]\n":           "4",
		"a = [\n\"v1\"\n" + mark + "# why\n]\n":           "3",
		"a = \"\"\"v1\"\"\" " + mark:                      "1",
		"a = '''v1''' " + mark:                            "1",
		"a = [\"\"\"\nv0\"\"\", \"v1\"] " + mark:          "2",
		"a = \"\"\"\nv1\"\"\" " + mark:                    "2",
		"a = \"v1\" # pin: x\n":                           "1",
		"a = \"v1\" # pin: " + npm + " # kpt-set: ${y}\n": "1",
	} {
		got, err := Read(tomlFile, contents)
		if err == nil || !strings.HasPrefix(err.Error(), tomlFile+": line "+line+": ") {
			t.Errorf("Read(%q) = %+v, %v; want it refused by line %s", contents, got, err, line)
		}
	}

	if got, err := Read(tomlFile, "a = \n"+mark); err == nil {
		t.Errorf("Read of what is not TOML = %+v; want an error", got)
	}
}

// A module's commit moves where it stands, and every other byte of the file stays.
func TestWriteTOML(t *testing.T) {
	const contents = "# é " + module + "\n[modules]\nb.source = \"" + module + "\"\n" +
		"é = { source   =  %q } # why # pin: " + repository + "\t\r\n" +
		"[[x]]\nsource = \"" + module + "\"#pin: " + repository

	for _, quote := range []string{`"`, "'"} {
		was := strings.Replace(contents, "%q", quote+module+quote, 1)
		was = strings.Replace(was, "é = {", "\"é\" = {", 1)
		moved := move(t, tomlFile, was, 4, newSha1, newSha1)
		before, after, _ := strings.Cut(was, quote+module+quote+" }")
		want := before + quote + "github.com/o/r/a/b@" + newSha1 + quote + " }" + after

		if got, err := Write(tomlFile, was, []Pin{moved}); err != nil || got != want {
			t.Errorf("Write = %q, %v; want %q", got, err, want)
		}
	}
}

// A string that needs an escape is not written, since TOML's are not Go's.
func TestWriteTOMLRefuses(t *testing.T) {
	for _, contents := range []string{
		"a = \"v1\" # pin: " + npm + "\n", "a = 'v1' # pin: " + npm + "\n",
	} {
		quote := contents[4:5]
		moved := move(t, tomlFile, contents, 1, "v2"+quote, "")

		if got, err := Write(tomlFile, contents, []Pin{moved}); err == nil {
			t.Errorf("Write of a version with %s = %q; want an error", quote, got)
		}
	}
}
