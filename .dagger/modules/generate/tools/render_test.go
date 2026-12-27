// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// sdkVersion is a Dagger SDK release the tests write into a tool module.
const sdkVersion = "v1.0.0"

// goVersion is the go directive the tests write into one.
const goVersion = "1.27.4"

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

// installs are the ways a tool module installs its CLI.
var installs = []string{
	record.InstallWolfi, record.InstallRelease, record.InstallSource, record.InstallNpm,
}

// Every template renders, for every framework, and the Go ones parse as Go.
func TestRender(t *testing.T) {
	for _, install := range installs {
		for _, framework := range []string{record.Cobra, record.Kingpin, record.Flag} {
			for _, silent := range []bool{false, true} {
				if silent && framework != record.Flag ||
					install == record.InstallNpm && framework != record.Flag {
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
		record.Cobra: mainTmpl, record.Flag: flagTmpl,
	} {
		src, err := Render(name, renderable(t, framework, false, record.InstallSource))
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
	for _, framework := range []string{record.Cobra, record.Kingpin} {
		src, err := Render(commandTmpl, renderable(t, framework, false, record.InstallWolfi))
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
		{record.InstallWolfi, record.Cobra, commandTmpl, true},
		{record.InstallSource, record.Kingpin, commandTmpl, true},
		{record.InstallWolfi, record.Flag, flagTmpl, true},
		{record.InstallRelease, record.Flag, flagTmpl, true},
		{record.InstallNpm, record.Flag, flagTmpl, false},
	} {
		src, err := Render(tc.name, renderable(t, tc.framework, false, tc.install))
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
func checkRendered(t *testing.T, label, name string, tc *Tool) {
	t.Helper()

	src, err := Render(name, tc)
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
	tc := renderable(t, record.Cobra, false, record.InstallSource)
	tc.Ref, tc.Branch = mainBranch, mainBranch

	names := append(templateNames(record.Cobra), readmeTmpl, "branch-transformer.yaml.tmpl")
	rendered := map[string]string{}

	for _, name := range names {
		src, err := Render(name, tc)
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
func renderable(t *testing.T, framework string, silent bool, install string) *Tool {
	t.Helper()

	tc, err := Describe(widgetRepo, widgetPkg, "", "modules/example/widget")
	if err != nil {
		t.Fatal(err)
	}

	if tc.Generator, err = FrameworkGenerator(framework, 3, silent); err != nil {
		t.Fatal(err)
	}

	tc.Framework, tc.Depth, tc.SilentWhenClean, tc.Install = framework, 3, silent, install
	tc.Ref, tc.Module, tc.Pkg, tc.Go, tc.SDK = "v1.14.7", ".", "./cmd/widget", goVersion, sdkVersion
	tc.Commit = testCommit
	tc.Apk, tc.ApkVersion, tc.BinPath = widget, "1.14.7-r0", "/usr/bin/widget"
	tc.Release = ReleaseOf(tc)
	tc.Assets = []Asset{{"v1.14.7@sha256:aa", "widget-linux-amd64"}}
	tc.Npm, tc.NpmVersion = "@example/widget", "1.14.7"
	tc.Env = map[string]string{widgetEnv: "false"}

	if install == record.InstallSource {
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
		record.InstallWolfi: "PACKAGES_WOLFI_DEV_OS_NAME_WIDGET: 1.14.7-r0 " +
			"# pin: pkg:apk/wolfi/widget # kpt-set: " +
			"${https://packages.wolfi.dev/os?name=widget}\n",
		record.InstallRelease: "GITHUB_COM_EXAMPLE_WIDGET_RELEASES_LATEST_DOWNLOAD_WIDGET_LINUX_AMD64: " +
			"v1.14.7@sha256:aa # pin: pkg:github/example/widget?file_name=widget-linux-amd64" +
			" # kpt-set: " +
			"${https://github.com/example/widget/releases/latest/download/widget-linux-amd64}\n",
		record.InstallSource: "GITHUB_COM_EXAMPLE_WIDGET_GIT: v1.14.7@sha1:" + testCommit +
			" # pin: pkg:github/example/widget # kpt-set: " +
			"${https://github.com/example/widget.git}@sha1:" +
			"${https://github.com/example/widget.git?ref/hash/string}\n",
		record.InstallNpm: "WWW_NPMJS_COM_PACKAGE_EXAMPLE_WIDGET: 1.14.7 " +
			"# pin: pkg:npm/@example/widget # kpt-set: " +
			"${https://www.npmjs.com/package/@example/widget}\n",
	}
	for install, w := range want {
		got, err := Render(envTmpl, renderable(t, record.Flag, false, install))
		if err != nil || got != w {
			t.Errorf("%s env.yaml = %q, %v; want %q", install, got, err, w)
		}
	}
}

// templateNames lists the templates a module of framework is written from.
func templateNames(framework string) []string {
	names := []string{
		"dagger-module.toml.tmpl", envTmpl, "gitignore.tmpl", goModTmpl, readmeTmpl,
	}
	if framework == record.Flag {
		return append(names, flagTmpl)
	}

	return append(names, mainTmpl, commandTmpl, "bindings.go.tmpl")
}

// Every key env.yaml.tmpl writes mirrors its setter, as krm-functions-catalog-validate/keys
// requires, however the tool module installs.
func TestEnvKeysMirrorSetters(t *testing.T) {
	for _, install := range installs {
		tc := renderable(t, record.Flag, false, install)
		tc.Runtime = []Pin{{Name: "other", Version: "1.0.0"}}

		got, err := Render(envTmpl, tc)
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

	for _, install := range []string{
		record.InstallWolfi, record.InstallRelease, record.InstallSource,
	} {
		tc := renderable(t, record.Cobra, false, install)
		tc.Runtime = []Pin{{Name: "git", Version: "2.52.0-r0"}}

		got, err := Render(envTmpl, tc)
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

// TestRenderBinary checks that the binary of a CLI built from source, or installed
// from a Wolfi package, is offered for another platform, and that of one installed from
// a release is the container's alone.
func TestRenderBinary(t *testing.T) {
	const ofPlatform = "platform dagger.Platform"

	for _, framework := range []string{record.Cobra, record.Flag} {
		name := mainTmpl
		if framework == record.Flag {
			name = flagTmpl
		}

		for install, want := range map[string]bool{
			record.InstallSource: true, record.InstallWolfi: true, record.InstallRelease: false,
		} {
			got, err := Render(name, renderable(t, framework, false, install))
			if err != nil {
				t.Fatal(err)
			}

			if !strings.Contains(got, ") Binary(") || strings.Contains(got, ofPlatform) != want {
				t.Errorf("%s, installed from %s: Binary takes a platform = %t, want %t", framework,
					install, !want, want)
			}
		}
	}
}

// An npm CLI's module installs it through the npm module, lazily, with the
// generator that writes its lockfile, and nothing of the Wolfi or Go installs.
func TestRenderNpm(t *testing.T) {
	tc := renderable(t, record.Flag, false, record.InstallNpm)
	tc.Runtime = []Pin{{Name: "widget-rules", Version: "5.1.4"}}
	rendered := map[string]string{}

	for _, name := range []string{flagTmpl, goModTmpl, envTmpl, readmeTmpl} {
		src, err := Render(name, tc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		rendered[name] = src
	}

	checks := map[string]struct{ has, lacks []string }{
		flagTmpl: {
			has: []string{
				`"dagger/widget/internal/dagger/clients/npm"`,
				`npm.New().Install(core.NewCurrentModule().Source(), bin)`,
				"func (*Widget) Lock(ctx context.Context, ws *dagger.Workspace)",
				"+generate", ") *Widget {", "return m.container().",
				`setter = "https://www.npmjs.com/package/@example/widget"`,
				"ran := m.container().WithExec(m.Args,",
				"func (m *Widget) Ctr() *dagger.Container {",
				"func (m *Widget) Version(", "m.probe(ctx, run, version)",
				// Version installs from what Lock writes, so it runs after Lock.
				`Inputs: []string{"**/package.json", "**/package-lock.json"},`,
			},
			lacks: []string{"wolfios", "clients/wolfi", ") Binary(", "WithCtr", "m.Ctr", `"slices"`},
		},
		goModTmpl: {lacks: []string{wolfiModule}},
		envTmpl: {has: []string{
			"WWW_NPMJS_COM_PACKAGE_EXAMPLE_WIDGET: 1.14.7 # pin: pkg:npm/@example/widget # kpt-set: " +
				"${https://www.npmjs.com/package/@example/widget}\n" +
				"WWW_NPMJS_COM_PACKAGE_WIDGET_RULES: 5.1.4 # pin: pkg:npm/widget-rules # kpt-set: " +
				"${https://www.npmjs.com/package/widget-rules}",
		}},
		readmeTmpl: {has: []string{
			"[`@example/widget`](https://www.npmjs.com/package/@example/widget)", "`widget/lock`",
		}},
	}
	for name, c := range checks {
		for _, want := range c.has {
			if !strings.Contains(rendered[name], want) {
				t.Errorf("%s lacks %q:\n%s", name, want, rendered[name])
			}
		}

		for _, unwanted := range c.lacks {
			if strings.Contains(rendered[name], unwanted) {
				t.Errorf("%s has %q:\n%s", name, unwanted, rendered[name])
			}
		}
	}
}
