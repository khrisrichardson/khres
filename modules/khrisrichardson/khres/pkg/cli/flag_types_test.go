// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"slices"
	"strings"
	"testing"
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
func token(src string) FlagType {
	return FlagType{Name: flagToken, Type: TypeSecret, Env: envToken, Source: src}
}

// A flag is bound as its command's verbs, then --name=Type, and :Env for a
// Secret set in a variable.
func TestFlagTypeBinding(t *testing.T) {
	for _, c := range []struct {
		flag FlagType
		want string
	}{
		{FlagType{Command: verbSign, Name: flagKey, Type: TypeSecret}, "sign --key=Secret"},
		{
			FlagType{Command: "image cache-serve", Name: "tls-key-file", Type: TypeSecret},
			"image cache-serve --tls-key-file=Secret",
		},
		{FlagType{Name: flagToken, Type: TypeSecret, Env: envToken}, "--token=Secret:GITHUB_TOKEN"},
		{FlagType{Name: "node", Type: TypeString}, "--node=String"},
		{FlagType{Command: "curl", Name: "user", Type: TypeNone}, "curl --user=None"},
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
		flag FlagType
		want string // a part of the error, or "" for none
	}{
		{FlagType{Command: verbSign, Name: flagKey, Type: TypeSecret}, ""},
		{token(source), ""},
		{FlagType{Name: flagKey, Type: TypeSecret, Source: source}, ""},
		{token(""), "want the source"},
		{token("ftp://example.com/env"), notURL},
		{token("example.com/env"), notURL},
		{token("https:///env"), notURL},
		{FlagType{Name: "dir", Type: TypeDirectory}, ""},
		{FlagType{Name: "--key", Type: TypeSecret}, "without dashes"},
		{FlagType{Command: "image  cache-serve", Name: flagKey, Type: TypeSecret}, "single spaces"},
		{FlagType{Command: " sign", Name: flagKey, Type: TypeSecret}, "single spaces"},
		{FlagType{Name: flagKey, Type: "secret"}, "want one of"},
		{FlagType{Name: flagKey, Type: TypeFile, Env: "KEY"}, "only a Secret"},
		{FlagType{Name: flagKey, Type: TypeNone}, ""},
		{FlagType{Name: flagKey, Type: TypeNone, Env: "KEY"}, "only a Secret"},
		{FlagType{Name: flagKey, Type: TypeSecret, Env: "KEY=1", Source: source}, "variable's name"},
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
	ok := []FlagType{
		{Command: verbSign, Name: flagKey, Type: TypeSecret},
		{Command: "verify", Name: flagKey, Type: TypeFile},
		{Name: flagKey, Type: TypeString},
	}
	if err := ValidFlagTypes(ok); err != nil {
		t.Errorf("ValidFlagTypes(%+v) = %v", ok, err)
	}

	twice := append(slices.Clone(ok), FlagType{Command: verbSign, Name: flagKey, Type: TypeFile})
	if err := ValidFlagTypes(twice); err == nil || !strings.Contains(err.Error(), "set twice") {
		t.Errorf("ValidFlagTypes with sign --key twice = %v, want set twice", err)
	}

	bad := []FlagType{{Name: flagKey, Type: "secret"}, {Name: "", Type: TypeFile}}
	if err := ValidFlagTypes(bad); err == nil || strings.Count(err.Error(), "\n") != 1 {
		t.Errorf("ValidFlagTypes(%+v) = %v, want both errors", bad, err)
	}
}

// A binding parses back to the flag type it was written from, and one that is
// not a binding, or binds an invalid type, fails.
func TestParseFlagTypes(t *testing.T) {
	want := []FlagType{
		{Command: "image cache-serve", Name: "tls-key-file", Type: TypeSecret},
		{Name: flagToken, Type: TypeSecret, Env: envToken, Source: source},
		{Command: "configure machine", Name: "reset-node-unique-token", Type: TypeString},
	}

	bindings := make([]string, 0, len(want))
	for _, f := range want {
		b := f.Binding()
		if f.Source != "" {
			b += " " + f.Source
		}

		bindings = append(bindings, b)
	}

	got, err := ParseFlagTypes(bindings)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ParseFlagTypes(%q) = %+v, %v, want %+v", bindings, got, err, want)
	}

	for _, bad := range []string{
		"sign key=Secret", "--key=secret", "--key=File:KEY " + source, "--key",
		"--token=Secret:" + envToken, "--token=Secret:" + envToken + " ftp://example.com",
	} {
		if _, err := ParseFlagTypes([]string{bad}); err == nil {
			t.Errorf("ParseFlagTypes(%q) gave no error", bad)
		}
	}
}
