// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"go/parser"
	"go/token"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"text/template"

	"dagger/generate/generated/generatedtest"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// sdkVersion is a Dagger SDK release the tests write into a tool module.
const sdkVersion = "v1.0.0"

// goVersion is the go directive the tests write into one.
const goVersion = "1.27.4"

// The templates the tests render by name.
const (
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

// Every template renders, for every framework, and the Go ones parse as Go. The cases
// render each outcome of each branch, so that no module is the first to.
func TestRender(t *testing.T) {
	counted, unrendered, err := generatedtest.Counted(tmpl)
	if err != nil {
		t.Fatal(err)
	}

	check := func(label string, tc *Tool) {
		for _, name := range templateNames(tc.Framework) {
			checkRendered(t, counted, label+" "+tc.Install+"/"+tc.Framework+"/"+name, name, tc)
		}
	}

	for _, install := range installs {
		for _, framework := range []string{record.Cobra, record.Kingpin, record.Kong, record.Flag} {
			if install == record.InstallNpm && framework != record.Flag {
				continue
			}

			check("plain", renderable(t, framework, false, install))
		}

		check("silent", renderable(t, record.Flag, true, install))
	}

	for _, framework := range []string{record.Cobra, record.Flag} {
		check("elsewhere", elsewhere(t, framework))

		alone := elsewhere(t, framework)
		alone.Files, alone.Elsewhere.Variables, alone.Elsewhere.Floors = nil, nil, nil
		check("elsewhere alone", alone)
	}

	for _, framework := range []string{record.Cobra, record.Kong, record.Flag} {
		check("full", full(t, framework, record.InstallSource))
	}

	check("full", full(t, record.Flag, record.InstallNpm))

	for _, outcome := range unrendered() {
		t.Errorf("no case renders %s", outcome)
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
	for _, framework := range []string{record.Cobra, record.Kingpin, record.Kong} {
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
// every field resolved, and, for the module's main file, its environment set, if any.
func checkRendered(t *testing.T, of *template.Template, label, name string, tc *Tool) {
	t.Helper()

	src, err := executed(of, name, tc)
	if err != nil {
		t.Errorf("%s: %v", label, err)

		return
	}

	if strings.Contains(src, "<no value>") {
		t.Errorf("%s: unresolved template field:\n%s", label, src)
	}

	if (name == mainTmpl || name == flagTmpl) && tc.Env != nil &&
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
		"branch pinned in pinned.go", "return commit\n",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}

	if strings.Contains(main, "tag pinned in pinned.go") {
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

	if silent {
		tc.Harmless = []record.HarmlessLine{
			{Prefix: "note: ", Argument: "-m", Reason: "a note"},
			{Prefix: "hint: ", Reason: "a hint"},
		}
	}

	tc.Apk, tc.ApkVersion, tc.BinPath = widget, "1.14.7-r0", "/usr/bin/widget"
	tc.Release = ReleaseOf(tc)
	tc.Assets = []Asset{{"v1.14.7@sha256:" + strings.Repeat("a", 64), "widget-linux-amd64"}}
	tc.Npm, tc.NpmVersion = "@example/widget", "1.14.7"
	tc.Env = map[string]string{widgetEnv: "false"}

	if install == record.InstallSource {
		tc.Requires = map[string]string{builtModule: "v0.5.0", "example.com/both": "v0.2.0"}
		tc.Floors = map[string]string{builtModule: "v0.4.0", "example.com/both": "v0.3.0"}
	}

	return tc
}

// builtModule is a Go module the test CLI is built with.
const builtModule = "example.com/built"

// elsewhere returns renderable's module of a Wolfi package, which it also builds from
// source for a host Wolfi has no package for.
func elsewhere(t *testing.T, framework string) *Tool {
	t.Helper()

	tc := renderable(t, framework, false, record.InstallWolfi)
	tc.Files = map[string]string{"data/tag": "{tag}"}
	tc.Elsewhere = &record.ElsewhereInstall{
		Ref: tc.Ref, Commit: testCommit, Module: "cli", Main: "./cmd/widget",
		Variables: map[string]string{"example.com/widget.version": "1.14.7"},
		Floors:    map[string]string{builtModule: "v0.4.0"},
	}

	return tc
}

// A build of the release a Wolfi package ships records that release's tag, and one from
// a source pin of its own records none.
func TestTag(t *testing.T) {
	packaged := elsewhere(t, record.Flag)
	if got := packaged.Built().Tag(); got == "" || got != packaged.Ref {
		t.Errorf("the tag of a Wolfi package's source is %q, want %q", got, packaged.Ref)
	}

	if got := renderable(t, record.Flag, false, record.InstallSource).Tag(); got != "" {
		t.Errorf("the tag of a source pin is %q, want none", got)
	}
}

// A module of a Wolfi package builds the release the package ships from source, at the
// commit and as its record says, for a platform that is not Linux alone, and one whose
// record does not say how yet installs the package alone.
func TestRenderElsewhere(t *testing.T) {
	texts := []string{
		`Repo: "https://github.com/example/widget"`,
		`const tag, commit = "v1.14.7", "` + testCommit + `"`,
		`Tag: tag`, `Module: "cli"`, `Package: "./cmd/widget"`, `"example.com/widget.version": "1.14.7"`,
		`"example.com/built": "v0.4.0"`, `"data/tag": cli.SourceFile("{tag}", tag, commit)`,
		`strings.HasPrefix(string(platform), "linux/")`, `clients/golang"`,
	}

	for framework, name := range map[string]string{record.Cobra: mainTmpl, record.Flag: flagTmpl} {
		for _, filled := range []bool{true, false} {
			tc := elsewhere(t, framework)
			if !filled {
				tc.Elsewhere = &record.ElsewhereInstall{}
			}

			src, err := Render(name, tc)
			if err != nil {
				t.Fatal(err)
			}

			src = strings.Join(strings.Fields(src), " ")
			if !strings.Contains(src, "ctr := wolfi.New().Container(") ||
				strings.Contains(src, "WithFile(bin") {
				t.Errorf("%s, filled %t: its container does not run the Wolfi package", name, filled)
			}

			for _, text := range texts {
				if strings.Contains(src, text) != filled {
					t.Errorf("%s, filled %t: contains %q = %t", name, filled, text, !filled)
				}
			}
		}
	}
}

// full returns renderable's module with what that leaves out: all that a record may say of
// a CLI besides, a branch to build it from, and what it runs with. It has none of what a
// module may lack, an environment and floors.
func full(t *testing.T, framework, install string) *Tool {
	t.Helper()

	tc := renderable(t, framework, false, install)
	tc.About, tc.Files = "the widget CLI", map[string]string{"data/tag": "{tag}"}
	tc.FlagTypes, tc.DockerConfig = signingKeys, true
	tc.Args, tc.GoRuntime, tc.FindingsExitCodes = []string{"./..."}, true, []int{1, 2}
	tc.FindingsExitCodesDocumentation = "https://example.com/widget/exit"
	tc.Runtime = []Pin{{Name: "other", Version: "1.0.0"}}
	tc.Env, tc.Requires, tc.Floors = nil, nil, nil

	if install == record.InstallSource {
		tc.Ref, tc.Branch = mainBranch, mainBranch
	}

	return tc
}

// widgetEnv is a variable the test CLI runs with.
const widgetEnv = "WIDGET_CHECK_FOR_APP_UPDATE"

// testCommit stands in for the commit a tag names.
const testCommit = "0123456789abcdef0123456789abcdef01234567"

// The pins of each install form are constants, each on a line of its own in one group,
// marked with its package.
func TestPins(t *testing.T) {
	const head = "// Copyright 2026 Khris Richardson\n// SPDX-License-Identifier: Apache-2.0\n\n" +
		"package main\n\nconst (\n\t"

	want := map[string]string{
		record.InstallWolfi: `widgetPin = "1.14.7-r0" // pin: pkg:apk/wolfi/widget`,
		record.InstallRelease: `widgetLinuxAmd64Pin = "v1.14.7@sha256:` + strings.Repeat("a", 64) +
			`" // pin: pkg:github/example/widget?file_name=widget-linux-amd64`,
		record.InstallSource: `widgetPin = "v1.14.7@sha1:` + testCommit +
			`" // pin: pkg:github/example/widget`,
		record.InstallNpm: `widgetPin = "1.14.7" // pin: pkg:npm/@example/widget`,
	}
	for install, w := range want {
		tc := renderable(t, record.Flag, false, install)

		got, err := Pins(tc)
		if err != nil || got != head+w+"\n)\n" {
			t.Errorf("%s pinned.go = %q, %v; want %q", install, got, err, head+w+"\n)\n")
		}

		tc.Runtime = []Pin{{Name: "other", Version: "1.0.0"}}

		lines, err := PinLines(tc)
		if err != nil || !slices.Equal(lines, []string{w}) {
			t.Errorf("%s: PinLines = %q, %v; want %q alone", install, lines, err, w)
		}
	}
}

// A pin's constant is its package's name in camel case, without what no Go name has.
func TestPinName(t *testing.T) {
	for name, want := range map[string]string{
		"git": "gitPin", "go-licenses": "goLicensesPin", "@dprint/toml": "dprintTomlPin",
		"talosctl-linux-amd64": "talosctlLinuxAmd64Pin", "markdownlint-cli2": "markdownlintCli2Pin",
	} {
		if got := pinName(name); got != want {
			t.Errorf("pinName(%q) = %q, want %q", name, got, want)
		}
	}
}

// templateNames lists the templates a module of framework is written from.
func templateNames(framework string) []string {
	names := []string{
		"dagger-module.toml.tmpl", "gitignore.tmpl", goModTmpl, "pinned.tmpl", readmeTmpl,
	}
	if framework == record.Flag {
		return append(names, flagTmpl)
	}

	return append(names, mainTmpl, commandTmpl, "bindings.go.tmpl")
}

func TestComment(t *testing.T) {
	got := Comment(strings.Repeat("word ", 30))
	for line := range strings.Lines(got) {
		line = strings.TrimSuffix(line, "\n")
		if !strings.HasPrefix(line, "// ") || len(line) > commentWidth {
			t.Errorf("Comment wrote %q, want a // line of at most %d columns", line, commentWidth)
		}
	}

	if want := "// one two"; Comment("one   two") != want {
		t.Errorf("Comment(%q) = %q, want %q", "one   two", Comment("one   two"), want)
	}
}

// A runtime package's pin follows the CLI's in pinned.go, whatever installs the
// CLI, and is one wolfios reads as an apk add argument, as the module installs it.
func TestPinsRuntime(t *testing.T) {
	for _, install := range []string{
		record.InstallWolfi, record.InstallRelease, record.InstallSource,
	} {
		tc := renderable(t, record.Cobra, false, install)
		tc.Runtime = []Pin{{Name: "git", Version: "2.52.0-r0"}}

		got, err := Pins(tc)
		if err != nil {
			t.Fatal(err)
		}

		pins, err := marker.Read(khrespins.GoFile, got)
		if err != nil || len(pins) != 2 || pins[1].Symbol != "gitPin" {
			t.Errorf("%s pinned.go = %q, %v; want the CLI's pin, then git's", install, got, err)
		}

		packages, err := wolfios.PackagesOf(pins)
		if err != nil {
			t.Fatalf("%s: %v", install, err)
		}

		if !slices.Contains(packages, "git=2.52.0-r0") {
			t.Errorf("%s: wolfios reads %q; want git=2.52.0-r0 among them", install, packages)
		}
	}
}

// TestRenderBinary checks that the binary of a CLI is offered for another platform,
// however it is installed.
func TestRenderBinary(t *testing.T) {
	for _, framework := range []string{record.Cobra, record.Flag} {
		name := mainTmpl
		if framework == record.Flag {
			name = flagTmpl
		}

		for _, install := range []string{
			record.InstallSource, record.InstallWolfi, record.InstallRelease,
		} {
			got, err := Render(name, renderable(t, framework, false, install))
			if err != nil {
				t.Fatal(err)
			}

			if !strings.Contains(got, ") Binary(") || !strings.Contains(got, "platform dagger.Platform") {
				t.Errorf("%s, installed from %s: Binary takes no platform", framework, install)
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

	for _, name := range []string{flagTmpl, goModTmpl, readmeTmpl} {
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
				"return widgetPin\n",
				"ran := m.container().WithExec(m.Args,",
				"func (m *Widget) Ctr() *dagger.Container {",
				"func (m *Widget) Version(", "m.probe(ctx, run, version)",
				// Version installs from what Lock writes, so it runs after Lock.
				`Inputs: []string{"**/package.json", "**/package-lock.json"},`,
			},
			lacks: []string{"wolfios", "clients/wolfi", ") Binary(", "WithCtr", "m.Ctr", `"slices"`},
		},
		goModTmpl: {lacks: []string{wolfiModule}},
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

// Each Go file a template writes names that template, for a reader who wants to change
// what it says.
func TestHeaderNamesTemplate(t *testing.T) {
	names, err := fs.Glob(files, "*.go.tmpl")
	if err != nil || len(names) == 0 {
		t.Fatalf("templates %q, %v", names, err)
	}

	for _, name := range names {
		contents, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		if header := " from " + name + ". DO NOT EDIT.\n"; !strings.Contains(string(contents), header) {
			t.Errorf("%s has no header that ends %q", name, header)
		}
	}
}
