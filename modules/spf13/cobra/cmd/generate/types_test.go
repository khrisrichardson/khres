// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// The verb and flag the tests type.
const (
	verbSign      = "sign"
	verbVerify    = "verify"
	flagKey       = "key"
	flagKeys      = "keys"
	flagClientKey = "registry-client-key"
	flagToken     = "token"
	flagIDToken   = "identity-token"
)

// mountsKey is the statement that passes a --key mounted as a secret file.
const mountsKey = `cmd = cmd.WithSecretFile("--key", key)`

// A record's bindings parse to the types they set, and one that is not a
// binding, or sets a variable for a type other than a Secret, fails.
func TestParseTypes(t *testing.T) {
	got, err := parseTypes([]string{
		"image cache-serve --tls-key-file=Secret", "--token=Secret:GITHUB_TOKEN", "--out=Directory",
		"curl --user=None",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []typeSet{
		{Command: "image cache-serve", Name: "tls-key-file", Type: typeSecretSet},
		{Name: flagToken, Type: typeSecretSet, Env: "GITHUB_TOKEN"},
		{Name: "out", Type: typeDirectory},
		{Command: "curl", Name: "user", Type: typeNone},
	}
	if len(got) != len(want) {
		t.Fatalf("parseTypes = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("parseTypes[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	for _, bad := range []string{
		"sign key=Secret", "--key=secret", "--key=File:KEY", "--key", "--key=None:KEY",
	} {
		if _, err := parseTypes([]string{bad}); err == nil {
			t.Errorf("parseTypes(%q) gave no error", bad)
		}
	}
}

// signing returns commands like cosign's, where sign takes a private key and
// verify a public one, both as a file, and both take a registry's client key.
func signing() []command {
	key := flag{Name: flagKey, Kind: kindFile, Param: flagKey}
	client := flag{Name: flagClientKey, Kind: kindFile, Param: "registryClientKey"}
	keys := flag{Name: flagKeys, Kind: kindStrings, Many: true, Param: flagKeys}

	return []command{
		{Path: []string{verbSign}, Flags: []flag{key, client, keys}},
		{Path: []string{verbVerify}, Flags: []flag{key, client}},
	}
}

// A type scoped to a command sets that command's flag alone, one with no
// command sets the flag wherever it is, and a flag no command has, or a
// Secret for a list, fails.
func TestApplyTypes(t *testing.T) {
	cmds := signing()

	err := applyTypes("cosign", cmds, []typeSet{
		{Command: verbSign, Name: flagKey, Type: typeSecretSet},
		{Name: flagClientKey, Type: typeSecretSet},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		cmd, name, kind string
	}{
		{verbSign, flagKey, kindSecret},
		{verbVerify, flagKey, kindFile},
		{verbSign, flagClientKey, kindSecret},
		{verbVerify, flagClientKey, kindSecret},
	} {
		for _, cmd := range cmds {
			for _, f := range cmd.Flags {
				if cmd.Path[0] == c.cmd && f.Name == c.name && f.Kind != c.kind {
					t.Errorf("%s --%s is %s, want %s", c.cmd, c.name, f.Kind, c.kind)
				}
			}
		}
	}

	for _, bad := range []typeSet{
		{Command: verbSign, Name: "no-such", Type: typeSecretSet},
		{Command: "no-such", Name: flagKey, Type: typeSecretSet},
		{Command: verbSign, Name: flagKeys, Type: typeSecretSet},
	} {
		if err := applyTypes("cosign", signing(), []typeSet{bad}); err == nil {
			t.Errorf("applyTypes(%+v) gave no error", bad)
		}
	}
}

// A Secret set in no variable is mounted as a file whose path the flag takes,
// so its content never reaches the command line.
func TestRenderSourceMountedSecret(t *testing.T) {
	cmds := signing()

	sets := []typeSet{{Command: verbSign, Name: flagKey, Type: typeSecretSet}}

	err := applyTypes("cosign", cmds, sets)
	if err != nil {
		t.Fatal(err)
	}

	src, err := renderSource("cosign", "Cosign", "cosign", cobraGenerator, cmds)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), "commands.gen.go", src, 0); err != nil {
		t.Fatalf("generated code does not parse: %v\n%s", err, src)
	}

	for _, want := range []string{
		"key *dagger.Secret,",
		mountsKey,
		"// Mounted as a file, whose path it takes.",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q:\n%s", want, src)
		}
	}

	if strings.Contains(src, `"--key="`) {
		t.Errorf("generated code passes --key on the command line:\n%s", src)
	}
}

// A Secret the record sets in a variable is set there alone: the flag is left
// off the command entirely, not passed empty, since a tool such as cosign reads
// the variable only when the flag is unset.
func TestRenderSourceVariableSecret(t *testing.T) {
	cmds := []command{{Path: []string{verbSign}, Flags: []flag{
		{Name: flagIDToken, Kind: kindString, Param: "identityToken"},
	}}}

	sets := []typeSet{{Name: flagIDToken, Type: typeSecretSet, Env: "SIGSTORE_ID_TOKEN"}}
	if err := applyTypes("cosign", cmds, sets); err != nil {
		t.Fatal(err)
	}

	src, err := renderSource("cosign", "Cosign", "cosign", cobraGenerator, cmds)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"identityToken *dagger.Secret,",
		`cmd = cmd.WithSecretVariable("SIGSTORE_ID_TOKEN", identityToken)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q:\n%s", want, src)
		}
	}

	if strings.Contains(src, `"--identity-token`) {
		t.Errorf("generated code passes --identity-token:\n%s", src)
	}
}

// None leaves a flag out of the command it is set for alone, and String keeps
// one that its name would leave out. The root command says what it lacks too.
func TestLeaveOut(t *testing.T) {
	cmds := []command{
		{Path: []string{verbSign}, Flags: []flag{
			{Name: flagKey, Kind: kindString, Param: flagKey},
			{Name: flagToken, Kind: kindString, Param: flagToken, LeftOut: true},
		}},
		{Path: []string{verbVerify}, Flags: []flag{{Name: flagKey, Kind: kindString, Param: flagKey}}},
	}

	err := applyTypes("tool", cmds, []typeSet{
		{Command: verbSign, Name: flagKey, Type: typeNone},
		{Command: verbSign, Name: flagToken, Type: typeString},
	})
	if err != nil {
		t.Fatal(err)
	}

	src, err := renderSource("tool", "Tool", "tool", cobraGenerator, cmds)
	if err != nil {
		t.Fatal(err)
	}

	sign, verify, _ := strings.Cut(src, "// Verify prepares")
	if strings.Contains(sign, "key string") || !strings.Contains(sign, "token string,") ||
		!strings.Contains(sign, "// It has no argument for --key, which tool takes only on") {
		t.Errorf("sign should lack --key alone, and say so:\n%s", sign)
	}

	if !strings.Contains(verify, "key string,") || strings.Contains(verify, "It has no argument") {
		t.Errorf("verify should keep --key:\n%s", verify)
	}

	root := []command{{Flags: []flag{{Name: flagKey, Kind: kindString, LeftOut: true}}}}

	src, err = renderSource("tool", "Tool", "tool", cobraGenerator, root)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(src, "// It has no argument for --key,") || strings.Contains(src, `"--key`) {
		t.Errorf("the root command should lack --key, and say so:\n%s", src)
	}
}
