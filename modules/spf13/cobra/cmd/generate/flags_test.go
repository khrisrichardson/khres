// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// wordJSON is a value the flag tests offer.
const wordJSON = "json"

// help is --help as pflag prints it: shorthands, type words, a backquoted
// name, defaults, a value taken when given none, a continued usage, a boolean's
// values, which a later pflag prints, and the global flags, which are left out.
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
      --wait[=true|false]    wait until it is done (default true)
      --quiet[=true|false]   say less

Global Flags:
      --context string       the context to use
`

// flagOutput is a flag Dagger's CLI has too.
const flagOutput = "output"

func TestParseHelp(t *testing.T) {
	got := parseHelp(help)

	want := []flag{
		{Name: kindFile, Usage: "path to the cluster template file.", Kind: kindString},
		{Name: "labels", Usage: "labels to match", Kind: kindStrings, Many: true},
		{Name: flagOutput, Usage: "output format", Kind: kindString, Default: `"yaml"`},
		{Name: "parallel", Usage: "how many at once", Kind: kindInt, Default: "4"},
		{Name: "strict", Usage: "fail on warnings", Kind: kindBool, Default: printedTrue},
		{Name: "timeout", Usage: "how long to wait", Kind: kindString, Default: `"30s"`},
		{Name: "verbose", Usage: "say more", Kind: kindBool},
		{Name: "color", Usage: "when to color", Kind: kindString},
		{Name: "type", Usage: "the kind, continued", Kind: kindString},
		{Name: "wait", Usage: "wait until it is done", Kind: kindBool, Default: printedTrue},
		{Name: "quiet", Usage: "say less", Kind: kindBool},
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
		{Name: "dry-run"},
		{Name: "type"},
		{Name: "ctx"},
		{Name: "kube.config"},
		{Name: packageJSON},
		{Name: flagOutput},
		{Name: "no-exit"},
		{Name: "output-file"},
	}
	if err := params(flags); err != nil {
		t.Fatal(err)
	}

	got := make([]string, 0, len(flags))
	for _, f := range flags {
		got = append(got, f.Param)
	}

	want := []string{
		"dryRun", "typeFlag", "ctxFlag", "kubeConfig", "jsonFlag",
		"outputFlag", "noExitFlag", "outputFile",
	}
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
		{Name: flagOutput, Kind: kindString, Default: `"yaml"`, Values: []string{wordJSON, "yaml"}},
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
		"\t// One of: json, yaml.\n\t// +optional\n\t// +default=\"yaml\"\n\toutputFlag string,",
		"\t// +default=4\n\tparallel int,",
		"\t// +default=true\n\tstrict bool,",
		`cmd, err = cmd.WithFile(ctx, "--file", file)`,
		`cmd = cmd.WithDirectory("--dir", dir)`,
		`if outputFlag != "yaml" {`,
		`cmd = cmd.WithExec([]string{"--parallel=" + strconv.Itoa(parallel)})`,
		`cmd = cmd.WithExec([]string{"--strict=false"})`,
		`if verboseFlag {`,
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

// Cosign's usages of its key flags.
const (
	usagePrivateKey = "path to the private key file, KMS URI or Kubernetes Secret"
	usagePublicKey  = "path to the public key file, KMS URI or Kubernetes Secret"
	usageClientKey  = "path to the X.509 private key file in PEM format to be used, " +
		"together with the 'registry-client-cert' value, for the connection to the registry"
)

func TestNamesSecret(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{usagePrivateKey, true},
		{usageClientKey, true},
		// "Kubernetes Secret" comes after "public key", which decides.
		{usagePublicKey, false},
		{"path to the cluster template file.", false},
		{"registry basic auth password", true},
		{"the key's PASSPHRASE", true},
		{"registry bearer auth token", true},
		{"read credentials from here", true},
		// Whole words only.
		{"path to the tokenizer config", false},
		{"a secretive flag", false},
		{"registry token", true},
	} {
		if got := namesSecret(tc.text); got != tc.want {
			t.Errorf("namesSecret(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

// helpSign is --help as cosign's sign prints it: a private key, a public key
// and a plain file, which Cobra marks as files, and a password taken as text.
const helpSign = "Usage:\ncosign sign [flags]\n\nFlags:\n" +
	"    --key='':\n\t" + usagePrivateKey + "\n\n" +
	"    --certificate-key='':\n\t" + usagePublicKey + "\n\n" +
	"    --output-file='':\n\twrite the signature to FILE\n\n" +
	"    --registry-password='':\n\tregistry basic auth password\n\n"

// A file flag whose usage names a private key is a secret; one naming a public
// key, or nothing secret, stays a file, and a text flag stays text.
func TestApplyCompletionSecret(t *testing.T) {
	flags := parseHelp(helpSign)

	const file = ":8\n"

	stdouts := []string{file, "pub\n" + file, file, ":4\n"}
	want := []string{kindSecret, kindFile, kindFile, kindString}

	if len(flags) != len(want) {
		t.Fatalf("parseHelp = %+v, want %d flags", flags, len(want))
	}

	for i := range flags {
		applyCompletion(&flags[i], stdouts[i])

		if flags[i].Kind != want[i] || flags[i].Default != "" {
			t.Errorf("flag %d = %+v, want kind %s and no default", i, flags[i], want[i])
		}
	}
}

// A secret file is mounted with WithSecretFile, never passed as text; a text
// flag named like a secret is left out, and the documentation says so, while a
// boolean, or a flag whose usage alone names a secret, stays.
func TestRenderSourceSecrets(t *testing.T) {
	flags := []flag{
		{Name: "key", Usage: usagePrivateKey, Kind: kindSecret},
		{Name: "keys", Kind: kindSecret, Many: true},
		{Name: "registry-password", Usage: "registry basic auth password", Kind: kindString},
		{Name: flagToken, Kind: kindString},
		{Name: "password-stdin", Usage: "read the password from stdin", Kind: kindBool},
		{Name: "namespace", Usage: "namespace of the secret", Kind: kindString},
	}
	if err := params(flags); err != nil {
		t.Fatal(err)
	}

	for i := range flags {
		typeSecret(&flags[i])
	}

	cmds := []command{{Path: []string{"sign"}, Flags: flags}}

	if _, err := renderSource("tool", "Tool", "", cobraGenerator, cmds); err == nil {
		t.Error("a secret flag with no module name gave no error")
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
		// Mounting a secret cannot fail, so it needs no context and no error.
		"func (m *Tool) Sign(\n\t// Mounted as a file, whose path it takes.\n" +
			"\t// --key: " + usagePrivateKey + "\n",
		"\t// +optional\n\tkey *dagger.Secret,",
		"\tkeys []*dagger.Secret,",
		") *ToolCommand {",
		mountsKey,
		"for _, v := range keys {\n\t\tif v != nil {\n\t\t\tcmd = cmd.WithSecretFile(\"--keys\", v)",
		"// It has no argument for --registry-password or --token, which tool takes only on\n" +
			"// the command line, where a secret would be recorded.\nfunc (m *Tool) Sign(",
		"\tpasswordStdin bool,",
		"\tnamespace string,",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q:\n%s", want, src)
		}
	}

	for _, unwanted := range []string{
		"--key=", "registryPassword", "token string", `"--token`,
	} {
		if strings.Contains(src, unwanted) {
			t.Errorf("generated code has %q:\n%s", unwanted, src)
		}
	}
}

// Flags walked elsewhere are typed as Commands types its own: by pflag's words and
// the names that may take a secret.
func TestWalkedFlags(t *testing.T) {
	run := []string{"run"}
	cmds := []command{{Path: run}, {Path: []string{"config", "show"}}}

	err := walkedFlags("widget", cmds, []string{
		"config show\t--range string   What to show. (default \"all\")",
		"run\t--jobs int   Jobs to run. (default 3)",
		"run\t--token string   The registry's token.",
		"run\t--force",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []command{
		{Path: run, Flags: []flag{
			{Name: "jobs", Usage: "Jobs to run.", Kind: kindInt, Default: "3", Param: "jobs"},
			{
				Name: "token", Usage: "The registry's token.", Kind: kindString,
				Param: "token", LeftOut: true,
			},
			{Name: "force", Kind: kindBool, Param: "force"},
		}},
		{Path: []string{"config", "show"}, Flags: []flag{{
			Name: "range", Usage: "What to show.", Kind: kindString, Default: `"all"`, Param: "rangeFlag",
		}}},
	}
	if !reflect.DeepEqual(cmds, want) {
		t.Errorf("walkedFlags = %+v, want %+v", cmds, want)
	}

	for name, flags := range map[string][]string{
		"no flag":              {"run\tforce"},
		"no command":           {"--force"},
		"a command it has not": {"stop\t--force"},
		"two of one parameter": {"run\t--dry-run", "run\t--dry.run"},
	} {
		if err := walkedFlags("widget", []command{{Path: run}}, flags); err == nil {
			t.Errorf("walkedFlags accepted %s: %q", name, flags)
		}
	}
}
