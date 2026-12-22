// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"go/parser"
	"go/token"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// sdkVersion is a Dagger SDK release the tests write into a tool module.
const sdkVersion = "v1.0.0"

// The templates the tests render by name.
const (
	envTmpl     = "env.yaml.tmpl"
	mainTmpl    = "main.go.tmpl"
	goModTmpl   = "go.mod.tmpl"
	readmeTmpl  = "README.md.tmpl"
	flagTmpl    = "flag.go.tmpl"
	commandTmpl = "command.go.tmpl"
)

// Fixture values the tests share: example CLIs, not real ones.
const (
	widgetRepo = "github.com/example/widget"
	widgetPkg  = "cmd/widget"
	widget     = "widget"
	rooted     = "rooted"
	multiWord  = "multi-word"
	// mainBranch is the branch a branch module follows, which its pin names
	// as a tag module's names its tag.
	mainBranch = "main"
)

func TestDescribe(t *testing.T) {
	tests := []struct {
		repo, pkg, name, project string
		want                     tool
	}{
		{
			repo: widgetRepo, pkg: widgetPkg, project: "modules/example/widget",
			want: tool{
				Name: widget, Type: "Widget", Bin: widget,
				Repo: "https://github.com/example/widget",
				Dir:  "modules/example/widget/cmd/widget",

				Project: "modules/example/widget",
				Title:   "example/widget",
			},
		},
		{
			repo: "https://github.com/example/rooted.git", pkg: ".", name: rooted,
			project: "modules/example/rooted",
			want: tool{
				Name: rooted, Type: "Rooted", Bin: rooted,
				Repo: "https://github.com/example/rooted",
				Dir:  "modules/example/rooted/cmd/rooted",

				Project: "modules/example/rooted",
				Title:   "example/rooted",
			},
		},
		{
			repo: "github.com/example/multi-word", pkg: "./cmd/multi-word",
			project: "modules/example/multi-word",
			want: tool{
				Name: multiWord, Type: "MultiWord", Bin: multiWord,
				Repo: "https://github.com/example/multi-word",
				Dir:  "modules/example/multi-word/cmd/multi-word",

				Project: "modules/example/multi-word",
				Title:   "example/multi-word",
			},
		},
	}
	for _, tt := range tests {
		got, err := describe(tt.repo, tt.pkg, tt.name, tt.project)
		if err != nil {
			t.Errorf("describe(%q, %q): %v", tt.repo, tt.pkg, err)

			continue
		}

		if !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("describe(%q, %q) = %+v, want %+v", tt.repo, tt.pkg, *got, tt.want)
		}
	}
}

func TestDescribeRejects(t *testing.T) {
	const project = "modules/example/widget"
	for _, tt := range []struct{ repo, pkg, name, project, why string }{
		{"github.com/widget", widgetPkg, "", project, "repo without owner"},
		{widgetRepo, "../cmd", "", project, "pkg outside the repository"},
		{widgetRepo, "/cmd", "", project, "absolute pkg"},
		{widgetRepo, ".", "", project, "root pkg without a name"},
		{widgetRepo, "cmd/Wid_GET", "", project, "name that is not a module name"},
		{widgetRepo, widgetPkg, "", ".", "project at the repository root"},
		{widgetRepo, widgetPkg, "", "../widget", "project outside the repository"},
		{widgetRepo, widgetPkg, "", "/widget", "absolute project"},
	} {
		if _, err := describe(tt.repo, tt.pkg, tt.name, tt.project); err == nil {
			t.Errorf("describe accepted %s: %q %q", tt.why, tt.repo, tt.pkg)
		}
	}
}

func TestFrameworkGenerator(t *testing.T) {
	for framework, want := range map[string]string{
		frameworkCobra:   "cobra-generate",
		frameworkKingpin: "kingpin-generate",
	} {
		if g, err := frameworkGenerator(framework, 3, false); err != nil || g != want {
			t.Errorf("%s = %+v, %v; want %s", framework, g, err, want)
		}
	}

	if g, err := frameworkGenerator(frameworkFlag, 0, true); err != nil || g != "" {
		t.Errorf("flag = %+v, %v", g, err)
	}

	for _, bad := range []struct {
		framework string
		depth     int
		silent    bool
	}{
		{"urfave", 3, false},
		{frameworkCobra, 0, false},
		{frameworkCobra, 3, true},
	} {
		if _, err := frameworkGenerator(bad.framework, bad.depth, bad.silent); err == nil {
			t.Errorf("frameworkGenerator accepted %+v", bad)
		}
	}
}

func TestNewestRelease(t *testing.T) {
	got, err := newestRelease([]string{
		"refs/tags/v1.9.0", "v1.10.0", "v1.11.0-rc.1", "v1.10.1+build", "v2", "latest",
	})
	if err != nil || got != "v1.10.0" {
		t.Errorf("newestRelease = %q, %v; want v1.10.0", got, err)
	}

	if _, err := newestRelease([]string{"v0.1.0-alpha.33"}); err == nil {
		t.Error("newestRelease picked a prerelease when no release exists")
	}
}

func TestSDKMatchesThisModule(t *testing.T) {
	goVersion, sdkVersion, err := sdk()
	if err != nil {
		t.Fatal(err)
	}

	if goVersion == "" || !strings.HasPrefix(sdkVersion, "v") {
		t.Errorf("sdk() = %q, %q", goVersion, sdkVersion)
	}
}

// Every template renders, for every framework, and the Go ones parse as Go.
func TestRender(t *testing.T) {
	for _, install := range []string{installWolfi, installRelease, installSource, installNpm} {
		for _, framework := range []string{frameworkCobra, frameworkKingpin, frameworkFlag} {
			for _, silent := range []bool{false, true} {
				if silent && framework != frameworkFlag ||
					install == installNpm && framework != frameworkFlag {
					continue
				}

				tc := renderable(t, framework, silent, install)
				for _, name := range templateNames(framework) {
					checkRendered(t, install+"/"+framework+"/"+name, name, tc)
				}
			}
		}
	}
}

// A CLI built from source raises each Go module to the later of what its record
// says it requires and its floor.
func TestRenderRaised(t *testing.T) {
	for framework, name := range map[string]string{
		frameworkCobra: mainTmpl, frameworkFlag: flagTmpl,
	} {
		src, err := render(name, renderable(t, framework, false, installSource))
		if err != nil {
			t.Fatal(err)
		}

		want := "Floors: map[string]string{\n" +
			"\t\t\t\"example.com/both\":  \"v0.3.0\",\n" +
			"\t\t\t\"example.com/built\": \"v0.5.0\",\n\t\t},"
		if !strings.Contains(src, want) {
			t.Errorf("%s: %s lacks %q", framework, name, want)
		}
	}
}

// A command of a CLI with subcommands takes the exit statuses its exec accepts,
// so a check that judges the exit status itself runs the command as generated,
// and every other way to run it keeps the default, status 0.
func TestRenderCommandExpect(t *testing.T) {
	for _, framework := range []string{frameworkCobra, frameworkKingpin} {
		src, err := render(commandTmpl, renderable(t, framework, false, installWolfi))
		if err != nil {
			t.Fatalf("%s: %v", framework, err)
		}

		for _, text := range []string{
			"expect dagger.ReturnType,",
			"dagger.ContainerWithExecOpts{UseEntrypoint: true, Expect: expect}",
		} {
			if !strings.Contains(src, text) {
				t.Errorf("%s: want %q", framework, text)
			}
		}

		if strings.Contains(src, "c.Container()") {
			t.Errorf("%s: a method runs the command with no expectation", framework)
		}
	}
}

// Every template that runs a CLI takes a file, a directory and a secret as
// Dagger's own types, and passes them mounted: a command of a CLI with
// subcommands, and a flag CLI; one installed from npm, which builds its
// container only when it runs, takes no secret.
func TestRenderArguments(t *testing.T) {
	for _, tc := range []struct {
		install, framework, name string
		secrets                  bool
	}{
		{installWolfi, frameworkCobra, commandTmpl, true},
		{installSource, frameworkKingpin, commandTmpl, true},
		{installWolfi, frameworkFlag, flagTmpl, true},
		{installRelease, frameworkFlag, flagTmpl, true},
		{installNpm, frameworkFlag, flagTmpl, false},
	} {
		src, err := render(tc.name, renderable(t, tc.framework, false, tc.install))
		if err != nil {
			t.Fatalf("%s/%s: %v", tc.install, tc.framework, err)
		}

		want := map[string]bool{
			"file *dagger.File,": true, "dir *dagger.Directory,": true,
			"argument.Root": true, "argument.Appended(": true,
			"secret *dagger.Secret,": tc.secrets, "argument.SecretRoot": tc.secrets,
			".WithSecretVariable(name, secret)": tc.secrets,
		}
		for text, ok := range want {
			if strings.Contains(src, text) != ok {
				t.Errorf("%s/%s/%s: contains %q = %t; want %t",
					tc.install, tc.framework, tc.name, text, !ok, ok)
			}
		}
	}
}

// checkRendered fails t unless template name renders tc as Go that parses, with
// every field resolved, and, for the module's main file, its environment set.
func checkRendered(t *testing.T, label, name string, tc *tool) {
	t.Helper()

	src, err := render(name, tc)
	if err != nil {
		t.Errorf("%s: %v", label, err)

		return
	}

	if strings.Contains(src, "<no value>") {
		t.Errorf("%s: unresolved template field:\n%s", label, src)
	}

	if (name == mainTmpl || name == flagTmpl) &&
		!strings.Contains(src, `ctr.WithEnvVariable("`+widgetEnv+`", "false")`) {
		t.Errorf("%s sets no %s", label, widgetEnv)
	}

	if strings.HasSuffix(name, ".go.tmpl") {
		if _, err := parser.ParseFile(token.NewFileSet(), name, src, 0); err != nil {
			t.Errorf("%s does not parse: %v", label, err)
		}
	}
}

// A module built from a branch says so wherever a tag module names its tag,
// and its project's Transformer moves the pin along the branch.
func TestRenderBranch(t *testing.T) {
	tc := renderable(t, frameworkCobra, false, installSource)
	tc.Ref, tc.Branch = mainBranch, mainBranch

	names := append(templateNames(frameworkCobra), readmeTmpl, "branch-transformer.yaml.tmpl")
	rendered := map[string]string{}

	for _, name := range names {
		src, err := render(name, tc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if strings.Contains(src, "<no value>") {
			t.Errorf("%s: unresolved template field:\n%s", name, src)
		}

		if strings.HasSuffix(name, ".go.tmpl") {
			if _, err := parser.ParseFile(token.NewFileSet(), name, src, 0); err != nil {
				t.Errorf("%s does not parse: %v", name, err)
			}
		}

		rendered[name] = src
	}

	main := rendered[mainTmpl]
	for _, want := range []string{
		"branch pinned in env.yaml", "branch@sha1:<hex>", "return commit, nil",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}

	if strings.Contains(main, "tag pinned in env.yaml") {
		t.Errorf("main.go names a tag:\n%s", main)
	}

	for _, want := range []string{
		"name: https://github.com/example/widget.git\n", "type: branch\n", "name: main\n",
	} {
		if !strings.Contains(rendered["branch-transformer.yaml.tmpl"], want) {
			t.Errorf("transformer lacks %q:\n%s", want, rendered["branch-transformer.yaml.tmpl"])
		}
	}
}

// renderable returns widget's tool module, filled in for install as choose, or
// for npm withNpm, would.
func renderable(t *testing.T, framework string, silent bool, install string) *tool {
	t.Helper()

	tc, err := describe(widgetRepo, widgetPkg, "", "modules/example/widget")
	if err != nil {
		t.Fatal(err)
	}

	if tc.Generator, err = frameworkGenerator(framework, 3, silent); err != nil {
		t.Fatal(err)
	}

	tc.Framework, tc.Depth, tc.SilentWhenClean, tc.Install = framework, 3, silent, install
	tc.Ref, tc.Module, tc.Pkg, tc.Go, tc.SDK = "v1.14.7", ".", "./cmd/widget", "1.27.4", sdkVersion
	tc.Commit = testCommit
	tc.Apk, tc.ApkVersion, tc.BinPath = widget, "1.14.7-r0", "/usr/bin/widget"
	tc.Release = releaseOf(tc)
	tc.Assets = []asset{{"v1.14.7@sha256:aa", "widget-linux-amd64"}}
	tc.Npm, tc.NpmVersion = "@example/widget", "1.14.7"
	tc.Env = map[string]string{widgetEnv: "false"}

	if install == installSource {
		tc.Requires = map[string]string{"example.com/built": "v0.5.0", "example.com/both": "v0.2.0"}
		tc.Floors = map[string]string{"example.com/built": "v0.4.0", "example.com/both": "v0.3.0"}
	}

	return tc
}

// widgetEnv is a variable the test CLI runs with.
const widgetEnv = "WIDGET_CHECK_FOR_APP_UPDATE"

// testCommit stands in for the commit a tag names.
const testCommit = "0123456789abcdef0123456789abcdef01234567"

func TestEnvYAML(t *testing.T) {
	want := map[string]string{
		installWolfi: "PACKAGES_WOLFI_DEV_OS_NAME_WIDGET: 1.14.7-r0 " +
			"# pin: pkg:apk/wolfi/widget # kpt-set: " +
			"${https://packages.wolfi.dev/os?name=widget}\n",
		installRelease: "GITHUB_COM_EXAMPLE_WIDGET_RELEASES_LATEST_DOWNLOAD_WIDGET_LINUX_AMD64: " +
			"v1.14.7@sha256:aa # pin: pkg:github/example/widget?file_name=widget-linux-amd64" +
			" # kpt-set: " +
			"${https://github.com/example/widget/releases/latest/download/widget-linux-amd64}\n",
		installSource: "GITHUB_COM_EXAMPLE_WIDGET_GIT: v1.14.7@sha1:" + testCommit +
			" # pin: pkg:github/example/widget # kpt-set: " +
			"${https://github.com/example/widget.git}@sha1:" +
			"${https://github.com/example/widget.git?ref/hash/string}\n",
		installNpm: "WWW_NPMJS_COM_PACKAGE_EXAMPLE_WIDGET: 1.14.7 " +
			"# pin: pkg:npm/@example/widget # kpt-set: " +
			"${https://www.npmjs.com/package/@example/widget}\n",
	}
	for install, w := range want {
		got, err := render(envTmpl, renderable(t, frameworkFlag, false, install))
		if err != nil || got != w {
			t.Errorf("%s env.yaml = %q, %v; want %q", install, got, err, w)
		}
	}
}

// templateNames lists the templates files() renders for framework.
func templateNames(framework string) []string {
	names := []string{
		"dagger-module.toml.tmpl", envTmpl, "gitignore.tmpl", goModTmpl, readmeTmpl,
	}
	if framework == frameworkFlag {
		return append(names, flagTmpl)
	}

	return append(names, mainTmpl, commandTmpl, "bindings.go.tmpl")
}

// Every key env.yaml.tmpl writes mirrors its setter, as krm-functions-catalog-validate/keys
// requires, however the tool module installs.
func TestEnvKeysMirrorSetters(t *testing.T) {
	for _, install := range []string{installWolfi, installRelease, installSource, installNpm} {
		tc := renderable(t, frameworkFlag, false, install)
		tc.Runtime = []pin{{Name: "other", Version: "1.0.0"}}

		got, err := render(envTmpl, tc)
		if err != nil {
			t.Fatal(err)
		}

		for line := range strings.Lines(got) {
			pins, ok := khrespins.Parse(line)
			if !ok || khrespins.MisnamedKey(&pins[0]) {
				t.Errorf("%s env.yaml writes %q, whose key does not mirror its setter", install, line)
			}
		}
	}
}

func TestComment(t *testing.T) {
	got := comment(strings.Repeat("word ", 30))
	for line := range strings.Lines(got) {
		line = strings.TrimSuffix(line, "\n")
		if !strings.HasPrefix(line, "// ") || len(line) > commentWidth {
			t.Errorf("comment wrote %q, want a // line of at most %d columns", line, commentWidth)
		}
	}

	if want := "// one two"; comment("one   two") != want {
		t.Errorf("comment(%q) = %q, want %q", "one   two", comment("one   two"), want)
	}
}

// A runtime package's pin follows the CLI's in env.yaml, whatever installs the
// CLI, and is one wolfios reads as an apk add argument, as the module installs it.
func TestEnvYAMLRuntime(t *testing.T) {
	const git = "PACKAGES_WOLFI_DEV_OS_NAME_GIT: 2.52.0-r0 # pin: pkg:apk/wolfi/git # kpt-set: " +
		"${https://packages.wolfi.dev/os?name=git}\n"

	for _, install := range []string{installWolfi, installRelease, installSource} {
		tc := renderable(t, frameworkCobra, false, install)
		tc.Runtime = []pin{{Name: "git", Version: "2.52.0-r0"}}

		got, err := render(envTmpl, tc)
		if err != nil {
			t.Fatal(err)
		}

		if !strings.HasSuffix(got, git) || strings.Count(got, "\n") != 2 {
			t.Errorf("%s env.yaml = %q; want the CLI's pin, then %q", install, got, git)
		}

		packages, err := wolfios.Packages([]byte(got))
		if err != nil {
			t.Fatalf("%s: %v", install, err)
		}

		if !slices.Contains(packages, "git=2.52.0-r0") {
			t.Errorf("%s: wolfios reads %q; want git=2.52.0-r0 among them", install, packages)
		}
	}
}

// A branch is built from source, so it excludes a tag and an install that
// takes a release; without a branch, the install is as given.
func TestRefInstall(t *testing.T) {
	for _, tc := range []struct {
		tag, branch, install, want string
		fails                      bool
	}{
		{tag: sdkVersion, install: installAuto, want: installAuto},
		{branch: mainBranch, install: installAuto, want: installSource},
		{branch: mainBranch, install: installSource, want: installSource},
		{tag: sdkVersion, branch: mainBranch, install: installAuto, fails: true},
		{branch: mainBranch, install: installRelease, fails: true},
	} {
		got, err := refInstall(tc.tag, tc.branch, tc.install)
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("refInstall(%q, %q, %q) = %q, %v; want %q, failing %v",
				tc.tag, tc.branch, tc.install, got, err, tc.want, tc.fails)
		}
	}
}

// A branch Transformer joins a project's Git Transformers as a document of its
// own, unless one of the same name is already declared.
func TestWithDocument(t *testing.T) {
	const existing = "kind: Transformer\nmetadata:\n  name: a\n"

	got, err := withDocument(existing, "b", "kind: Transformer\nmetadata:\n  name: b\n")
	if want := existing + "---\nkind: Transformer\nmetadata:\n  name: b\n"; err != nil || got != want {
		t.Errorf("withDocument = %q, %v, want %q", got, err, want)
	}

	if _, err := withDocument(existing, "a", "kind: Transformer\n"); err == nil {
		t.Error("withDocument added a second Transformer of a")
	}
}

func TestParseEnv(t *testing.T) {
	got, err := parseEnv([]string{"A=1", "B=x=y", "C="})
	if want := map[string]string{"A": "1", "B": "x=y", "C": ""}; err != nil || !maps.Equal(got, want) {
		t.Errorf("parseEnv = %v, %v; want %v", got, err, want)
	}

	if got, err := parseEnv(nil); len(got) != 0 || err != nil {
		t.Errorf("parseEnv(nil) = %v, %v; want none", got, err)
	}

	for _, bad := range [][]string{{"A"}, {"=1"}, {"A=1", "A=2"}} {
		if _, err := parseEnv(bad); err == nil {
			t.Errorf("parseEnv(%q) gave no error", bad)
		}
	}
}
