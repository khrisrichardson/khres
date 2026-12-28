// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// The verb, flags and variable the tests type.
const (
	verbSign  = "sign"
	flagKey   = "key"
	flagToken = "token"
	envToken  = "GITHUB_TOKEN" //nolint:gosec // G101: an environment variable name, not a credential
	source    = "https://example.com/widget/docs/environment"
	notURL    = "http(s) URL"
)

// token returns a token flag set in envToken, as src documents.
func token(src string) cli.FlagType {
	return cli.FlagType{Name: flagToken, Type: cli.TypeSecret, Env: envToken, Source: src}
}

// A flag is bound as its command's verbs, then --name=Type, and :Env for a
// Secret set in a variable.
func TestFlagTypeBinding(t *testing.T) {
	for _, c := range []struct {
		flag cli.FlagType
		want string
	}{
		{cli.FlagType{Command: verbSign, Name: flagKey, Type: cli.TypeSecret}, "sign --key=Secret"},
		{
			cli.FlagType{Command: "image cache-serve", Name: "tls-key-file", Type: cli.TypeSecret},
			"image cache-serve --tls-key-file=Secret",
		},
		{cli.FlagType{
			Name: flagToken, Type: cli.TypeSecret, Env: envToken,
		}, "--token=Secret:GITHUB_TOKEN"},
		{cli.FlagType{Name: "node", Type: cli.TypeString}, "--node=String"},
		{cli.FlagType{Command: "curl", Name: "user", Type: cli.TypeNone}, "curl --user=None"},
	} {
		if got := c.flag.Binding(); got != c.want {
			t.Errorf("Binding(%+v) = %q, want %q", c.flag, got, c.want)
		}
	}
}

// A flag is valid when it names a flag without dashes, in a command of single
// spaced verbs, by one of the Dagger types, with a variable only for a Secret.
func TestFlagTypeValid(t *testing.T) {
	for _, c := range []struct {
		flag cli.FlagType
		want string // a part of the error, or "" for none
	}{
		{cli.FlagType{Command: verbSign, Name: flagKey, Type: cli.TypeSecret}, ""},
		{token(source), ""},
		{cli.FlagType{Name: flagKey, Type: cli.TypeSecret, Source: source}, ""},
		{token(""), "want the source"},
		{token("ftp://example.com/env"), notURL},
		{token("example.com/env"), notURL},
		{token("https:///env"), notURL},
		{cli.FlagType{Name: "dir", Type: cli.TypeDirectory}, ""},
		{cli.FlagType{Name: "--key", Type: cli.TypeSecret}, "without dashes"},
		{cli.FlagType{
			Command: "image  cache-serve", Name: flagKey, Type: cli.TypeSecret,
		}, "single spaces"},
		{cli.FlagType{Command: " sign", Name: flagKey, Type: cli.TypeSecret}, "single spaces"},
		{cli.FlagType{Name: flagKey, Type: "secret"}, "want one of"},
		{cli.FlagType{Name: flagKey, Type: cli.TypeFile, Env: "KEY"}, "only a Secret"},
		{cli.FlagType{Name: flagKey, Type: cli.TypeNone}, ""},
		{cli.FlagType{Name: flagKey, Type: cli.TypeNone, Env: "KEY"}, "only a Secret"},
		{cli.FlagType{
			Name: flagKey, Type: cli.TypeSecret, Env: "KEY=1", Source: source,
		}, "variable's name"},
	} {
		err := c.flag.Valid()
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("Valid(%+v) = %v, want %q", c.flag, err, c.want)
		}
	}
}

// Flags are valid when each is, and no two set one flag of one command; the
// same flag of different commands, or of every command and one, is fine.
func TestValidFlagTypes(t *testing.T) {
	ok := []cli.FlagType{
		{Command: verbSign, Name: flagKey, Type: cli.TypeSecret},
		{Command: "verify", Name: flagKey, Type: cli.TypeFile},
		{Name: flagKey, Type: cli.TypeString},
	}
	if err := cli.ValidFlagTypes(ok); err != nil {
		t.Errorf("ValidFlagTypes(%+v) = %v", ok, err)
	}

	twice := append(
		slices.Clone(ok), cli.FlagType{Command: verbSign, Name: flagKey, Type: cli.TypeFile},
	)
	if err := cli.ValidFlagTypes(twice); err == nil || !strings.Contains(err.Error(), "set twice") {
		t.Errorf("ValidFlagTypes with sign --key twice = %v, want set twice", err)
	}

	bad := []cli.FlagType{{Name: flagKey, Type: "secret"}, {Name: "", Type: cli.TypeFile}}
	if err := cli.ValidFlagTypes(bad); err == nil || strings.Count(err.Error(), "\n") != 1 {
		t.Errorf("ValidFlagTypes(%+v) = %v, want both errors", bad, err)
	}
}

// A binding parses back to the flag type it was written from, and one that is
// not a binding, or binds an invalid type, fails.
func TestParseFlagTypes(t *testing.T) {
	want := []cli.FlagType{
		{Command: "image cache-serve", Name: "tls-key-file", Type: cli.TypeSecret},
		{Name: flagToken, Type: cli.TypeSecret, Env: envToken, Source: source},
		{Command: "configure machine", Name: "reset-node-unique-token", Type: cli.TypeString},
	}

	bindings := make([]string, 0, len(want))
	for _, f := range want {
		b := f.Binding()
		if f.Source != "" {
			b += " " + f.Source
		}

		bindings = append(bindings, b)
	}

	got, err := cli.ParseFlagTypes(bindings)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ParseFlagTypes(%q) = %+v, %v, want %+v", bindings, got, err, want)
	}

	for _, bad := range []string{
		"sign key=Secret", "--key=secret", "--key=File:KEY " + source, "--key",
		"--token=Secret:" + envToken, "--token=Secret:" + envToken + " ftp://example.com",
	} {
		if _, err := cli.ParseFlagTypes([]string{bad}); err == nil {
			t.Errorf("ParseFlagTypes(%q) gave no error", bad)
		}
	}
}
