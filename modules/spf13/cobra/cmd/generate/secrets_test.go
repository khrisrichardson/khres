// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// betterleaksS3 is the "Flags:" section of betterleaks s3 --help, whose
// credentials the tool also reads from AWS's environment variables.
const betterleaksS3 = `Flags:
      --access-key string      AWS access key (overrides AWS_ACCESS_KEY_ID)
` + "      --anonymous              do not sign requests; ignore AWS_* env vars and " +
	"--access-key/--secret-key\n" + `  -h, --help                   help for s3
      --max-object-size int    objects larger than this many bytes are skipped (0 = 250 MiB default)
      --region string          AWS region (required for some non-AWS endpoints; auto-probed for AWS)
      --secret-key string      AWS secret key (overrides AWS_SECRET_ACCESS_KEY)
      --session-token string   AWS session token (overrides AWS_SESSION_TOKEN)
      --workers int            concurrent object fetches (0 = 16 default)
`

// betterleaksHuggingface is the token flag of betterleaks huggingface --help,
// which names two environment variables.
const betterleaksHuggingface = `Flags:
      --token string                 Hugging Face access token (or set HUGGINGFACE_TOKEN/HF_TOKEN)
`

// cosignLike are constructed flags in cosign's style: one whose usage offers
// both an environment variable and a file, which the record decides, one that
// takes a secret only on the command line, and one whose name only begins
// with a secret's word.
const cosignLike = `Flags:
` + "      --identity-token string      identity token to use for certificate from fulcio. " +
	"the token or a path to a file containing the token is accepted. " +
	"(or set SIGSTORE_ID_TOKEN)\n" + `      --registry-password string   registry basic auth password
      --token-name string          name of the token
`

// typed returns the flags of help, typed as Commands types them after their
// completions.
func typed(t *testing.T, help string) map[string]flag {
	t.Helper()

	flags := parseHelp(help)
	if err := params(flags); err != nil {
		t.Fatal(err)
	}

	out := map[string]flag{}

	for i := range flags {
		typeSecret(&flags[i])
		out[flags[i].Name] = flags[i]
	}

	return out
}

// A flag whose usage names the environment variable the tool also reads it
// from is a secret set there, the first variable when it names several; one
// that may be a file instead, or names none, is not, and a secret-named one
// that is not is unresolved.
func TestTypeSecret(t *testing.T) {
	got := typed(t, betterleaksS3+betterleaksHuggingface[len("Flags:\n"):]+
		cosignLike[len("Flags:\n"):])

	//nolint:gosec // G101: environment variable names, not credentials
	for name, env := range map[string]string{
		"access-key":    "AWS_ACCESS_KEY_ID",
		"secret-key":    "AWS_SECRET_ACCESS_KEY",
		"session-token": "AWS_SESSION_TOKEN",
		"token":         "HUGGINGFACE_TOKEN",
	} {
		if f := got[name]; f.Kind != kindSecret || f.Env != env || f.Unresolved {
			t.Errorf("--%s = %+v, want a secret set in %s", name, f, env)
		}
	}

	for _, name := range []string{"region", "anonymous", "workers", "token-name"} {
		if f := got[name]; f.Kind == kindSecret || f.Unresolved {
			t.Errorf("--%s = %+v, want no secret", name, f)
		}
	}

	for _, name := range []string{"identity-token", "registry-password"} {
		if f := got[name]; f.Kind != kindString || !f.Unresolved {
			t.Errorf("--%s = %+v, want unresolved text", name, f)
		}
	}
}

// A secret flag's value is set in its environment variable and never passed
// as an argument.
func TestRenderSourceSecretVariables(t *testing.T) {
	flags := typed(t, betterleaksS3)
	unresolved := typed(t, cosignLike)["registry-password"]

	cmd := command{Path: []string{"s3"}, Flags: []flag{
		flags["access-key"], flags["secret-key"], flags["session-token"], unresolved,
	}}

	if _, err := renderSource("betterleaks", "Betterleaks", "", cobraGenerator,
		[]command{cmd}); err == nil {
		t.Error("a secret flag with no module name gave no error")
	}

	src, err := renderSource("betterleaks", "Betterleaks", "betterleaks", cobraGenerator,
		[]command{cmd})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), "commands.gen.go", src, 0); err != nil {
		t.Fatalf("generated code does not parse: %v\n%s", err, src)
	}

	for _, want := range []string{
		"accessKey *dagger.Secret,",
		`cmd = cmd.WithSecretVariable("AWS_ACCESS_KEY_ID", accessKey)`,
		`cmd = cmd.WithSecretVariable("AWS_SECRET_ACCESS_KEY", secretKey)`,
		`cmd = cmd.WithSecretVariable("AWS_SESSION_TOKEN", sessionToken)`,
		"// Set in AWS_ACCESS_KEY_ID, never on the command line.",
		"\t// Unresolved: this flag may take a secret on the command line; see #439.\n" +
			"\t// --registry-password: registry basic auth password\n" +
			"\t// +optional\n\tregistryPassword string,",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q:\n%s", want, src)
		}
	}

	for _, secret := range []string{"--access-key", "--secret-key", "--session-token"} {
		if strings.Contains(src, `"`+secret) {
			t.Errorf("generated code passes %s on the command line:\n%s", secret, src)
		}
	}
}

// A tool with both kinds sets each its own way: the credential in its variable
// and the key file mounted, in one command that needs no context.
func TestRenderSourceBothSecrets(t *testing.T) {
	const help = "Flags:\n" +
		"      --key string     path to the private key file\n" +
		"      --token string   access token (or set TOOL_TOKEN)\n"

	flags := parseHelp(help)
	if err := params(flags); err != nil {
		t.Fatal(err)
	}

	// What __complete prints for a file flag, then for one that is not.
	for i, stdout := range []string{":8\n", ":0\n"} {
		applyCompletion(&flags[i], stdout)
		typeSecret(&flags[i])
	}

	src, err := renderSource("tool", "Tool", "tool", cobraGenerator,
		[]command{{Path: []string{"push"}, Flags: flags}})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), "commands.gen.go", src, 0); err != nil {
		t.Fatalf("generated code does not parse: %v\n%s", err, src)
	}

	for _, want := range []string{
		"\t// Mounted as a file, whose path it takes.\n\t// --key: path to the private key file\n" +
			"\t// +optional\n\tkey *dagger.Secret,",
		"\t// Set in TOOL_TOKEN, never on the command line.\n" +
			"\t// --token: access token (or set TOOL_TOKEN)\n\t// +optional\n\ttoken *dagger.Secret,",
		`cmd = cmd.WithSecretFile("--key", key)`,
		`cmd = cmd.WithSecretVariable("TOOL_TOKEN", token)`,
		") *ToolCommand {",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q:\n%s", want, src)
		}
	}

	for _, unwanted := range []string{`"context"`, `"--key="`, `"--token`, "Unresolved"} {
		if strings.Contains(src, unwanted) {
			t.Errorf("generated code has %q:\n%s", unwanted, src)
		}
	}
}
