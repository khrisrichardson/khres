// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// wordJSON is a value the flag tests offer.
const wordJSON = "json"

// help is --help as pflag prints it: shorthands, type words, a backquoted
// name, defaults, a value taken when given none, a continued usage, and the
// global flags, which are left out.
const help = `Validate a cluster template.

Usage:
  omnictl cluster template validate [flags]

Flags:
  -f, --file string          path to the cluster template file.
  -h, --help                 help for validate
      --labels strings       labels to match
      --output format        output format (default "yaml")
      --parallel int         how many at once (default 4)
      --strict               fail on warnings (default true)
      --timeout duration     how long to wait (default 30s)
      --verbose              say more
      --color string[="always"]   when to color
      --type string          the kind, continued
                             onto a second line

Global Flags:
      --context string       the context to use
`

func TestParseHelp(t *testing.T) {
	got := parseHelp(help)

	want := []flag{
		{Name: kindFile, Usage: "path to the cluster template file.", Kind: kindString},
		{Name: "labels", Usage: "labels to match", Kind: kindStrings, Many: true},
		{Name: "output", Usage: "output format", Kind: kindString, Default: `"yaml"`},
		{Name: "parallel", Usage: "how many at once", Kind: kindInt, Default: "4"},
		{Name: "strict", Usage: "fail on warnings", Kind: kindBool, Default: "true"},
		{Name: "timeout", Usage: "how long to wait", Kind: kindString, Default: `"30s"`},
		{Name: "verbose", Usage: "say more", Kind: kindBool},
		{Name: "color", Usage: "when to color", Kind: kindString},
		{Name: "type", Usage: "the kind, continued", Kind: kindString},
	}

	if len(got) != len(want) {
		t.Fatalf("parseHelp = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i].Name != want[i].Name || got[i].Usage != want[i].Usage ||
			got[i].Kind != want[i].Kind || got[i].Many != want[i].Many ||
			got[i].Default != want[i].Default {
			t.Errorf("flag %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestApplyCompletion(t *testing.T) {
	for _, tc := range []struct {
		stdout string
		kind   string
		values []string
	}{
		// MarkFlagFilename prints the extensions, then FilterFileExt.
		{"yaml\nyml\n:8\n", kindFile, nil},
		{":8\n", kindFile, nil},
		// MarkFlagDirname: FilterDirs.
		{":16\n", kindDirectory, nil},
		// A value set, with NoFileComp.
		{"json\tJSON\nyaml\tYAML\n:4\n", kindString, []string{wordJSON, "yaml"}},
		// The default directive says nothing: never a file.
		{":0\n", kindString, nil},
		// A CLI that printed nothing, such as one without __complete.
		{"", kindString, nil},
	} {
		f := flag{Name: kindFile, Kind: kindString, Default: `"x"`}
		applyCompletion(&f, tc.stdout)

		if f.Kind != tc.kind || !slices.Equal(f.Values, tc.values) {
			t.Errorf("applyCompletion(%q) = %s %v, want %s %v",
				tc.stdout, f.Kind, f.Values, tc.kind, tc.values)
		}

		if (f.Kind == kindFile || f.Kind == kindDirectory) && f.Default != "" {
			t.Errorf("applyCompletion(%q) kept the default %s on a %s", tc.stdout, f.Default, f.Kind)
		}
	}
}

func TestParams(t *testing.T) {
	flags := []flag{
		{Name: "dry-run"}, {Name: "type"}, {Name: "ctx"}, {Name: "kube.config"}, {Name: packageJSON},
	}
	if err := params(flags); err != nil {
		t.Fatal(err)
	}

	got := make([]string, 0, len(flags))
	for _, f := range flags {
		got = append(got, f.Param)
	}

	want := []string{"dryRun", "typeFlag", "ctxFlag", "kubeConfig", "jsonFlag"}
	if !slices.Equal(got, want) {
		t.Errorf("params = %v, want %v", got, want)
	}

	if err := params([]flag{{Name: "dry-run"}, {Name: "dry_run"}}); err == nil {
		t.Error("two flags sharing a parameter gave no error")
	}
}

// The bindings of every kind of flag compile, and pass each flag only when
// its argument differs from the tool's default.
func TestRenderSourceFlags(t *testing.T) {
	flags := []flag{
		{Name: kindFile, Kind: kindFile},
		{Name: "files", Kind: kindFile, Many: true},
		{Name: "dir", Kind: kindDirectory},
		{Name: "labels", Kind: kindStrings, Many: true},
		{Name: "output", Kind: kindString, Default: `"yaml"`, Values: []string{wordJSON, "yaml"}},
		{Name: "parallel", Kind: kindInt, Default: "4"},
		{Name: "strict", Kind: kindBool, Default: "true"},
		{Name: "verbose", Kind: kindBool},
	}
	if err := params(flags); err != nil {
		t.Fatal(err)
	}

	cmds := []command{
		{Path: []string{"cluster", verbValidate}, Flags: flags},
		{Path: []string{verbVersion}, Flags: []flag{{Name: "short", Kind: kindBool, Param: "short"}}},
	}

	if _, err := renderSource("tool", "Tool", "", cobraGenerator, cmds); err == nil {
		t.Error("a file flag with no module name gave no error")
	}

	src, err := renderSource("tool", "Tool", "tool", cobraGenerator, cmds)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), "commands.gen.go", src, 0); err != nil {
		t.Fatalf("generated code does not parse: %v\n%s", err, src)
	}

	for _, want := range []string{
		`"dagger/tool/internal/dagger"`,
		`"strconv"`,
		"func (n *Cluster) Validate(\n\tctx context.Context,",
		") (*ToolCommand, error) {",
		"\tfile *dagger.File,",
		"\tfiles []*dagger.File,",
		"\tdir *dagger.Directory,",
		"\tlabels []string,",
		"\t// One of: json, yaml.\n\t// +optional\n\t// +default=\"yaml\"\n\toutput string,",
		"\t// +default=4\n\tparallel int,",
		"\t// +default=true\n\tstrict bool,",
		`cmd, err = cmd.WithFile(ctx, "--file", file)`,
		`cmd = cmd.WithDirectory("--dir", dir)`,
		`if output != "yaml" {`,
		`cmd = cmd.WithExec([]string{"--parallel=" + strconv.Itoa(parallel)})`,
		`cmd = cmd.WithExec([]string{"--strict=false"})`,
		`if verbose {`,
		"return cmd, nil",
		// A command with no file flag needs no context and returns no error.
		"func (m *Tool) Version(\n\t// --short\n\t// +optional\n\tshort bool,\n) *ToolCommand {",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q:\n%s", want, src)
		}
	}
}

// A CLI with no subcommands binds its root's flags on Root.
func TestRenderSourceRootFlags(t *testing.T) {
	src, err := renderSource("talemu", "Talemu", "", cobraGenerator,
		[]command{{Flags: []flag{{Name: "debug", Kind: kindBool, Param: "debug"}}}})
	if err != nil {
		t.Fatal(err)
	}

	want := "func (m *Talemu) Root(\n\t// --debug\n\t// +optional\n\tdebug bool,\n) *TalemuCommand {"
	if !strings.Contains(src, want) {
		t.Errorf("no root flags:\n%s", src)
	}
}

// helpTemplate is --help as kubectl's help template prints it, as cosign does.
const helpTemplate = "Usage:\ncosign bundle create [flags]\n\nFlags:\n" +
	"    --artifact='':\n\tpath to artifact FILE\n\n" +
	"    -h, --help=false:\n\thelp for create\n\n" +
	"    --ignore-tlog=false:\n\tignore transparency log verification\n\n" +
	"    --rekor-url='https://rekor.sigstore.dev':\n\taddress of rekor STL server\n\n" +
	"    --annotations=[]:\n\textra key=value pairs\n\n" +
	"    --timeout=3m0s:\n\thow long to wait\n\n" +
	"    --retries=3:\n\thow many tries\n\n" +
	"Global Flags:\n    --verbose=false:\n\tlog more\n"

func TestParseHelpTemplate(t *testing.T) {
	got := parseHelp(helpTemplate)

	want := []flag{
		{Name: "artifact", Usage: "path to artifact FILE", Kind: kindString},
		{Name: "ignore-tlog", Usage: "ignore transparency log verification", Kind: kindBool},
		{
			Name: "rekor-url", Usage: "address of rekor STL server", Kind: kindString,
			Default: `"https://rekor.sigstore.dev"`,
		},
		{Name: "annotations", Usage: "extra key=value pairs", Kind: kindStrings, Many: true},
		{Name: "timeout", Usage: "how long to wait", Kind: kindString, Default: `"3m0s"`},
		{Name: "retries", Usage: "how many tries", Kind: kindInt, Default: "3"},
	}

	if len(got) != len(want) {
		t.Fatalf("parseHelp = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i].Name != want[i].Name || got[i].Usage != want[i].Usage ||
			got[i].Kind != want[i].Kind || got[i].Many != want[i].Many ||
			got[i].Default != want[i].Default {
			t.Errorf("flag %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
