// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package settings_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"
)

// A registry gets the token of the longest path that it is under, and never that of another
// host, port or path.
func TestTokens_Of(t *testing.T) {
	const host, team, local = "host", "team", "local"

	tokens, err := settings.Parse(`
registry=https://npm.example.com/
always-auth=true
//npm.example.com/:_authToken=host
//npm.example.com/team/:_authToken="team"
//npm.example.com/bare:_authToken=bare
//npm.example.com:8443/:_authToken=port
//empty.example.com/:_authToken=
//localhost:4873/:_authToken=local
//127.0.0.1:4873/:_authToken=local
//[::1]:4873/:_authToken=local
_authToken=any
`)
	if err != nil {
		t.Fatal(err)
	}

	for address, want := range map[string]string{
		"https://npm.example.com":              host,
		"https://NPM.example.com:443/":         host,
		"http://localhost:4873/":               local,
		"http://127.0.0.1:4873/":               local,
		"http://[::1]:4873/a":                  local,
		"http://localhost.example.com:4873/":   "",
		"https://npm.example.com/a..b/.c":      host,
		"https://npm.example.com/other":        host,
		"https://npm.example.com/teams":        host,
		"https://npm.example.com/team":         team,
		"https://npm.example.com/team/a/":      team,
		"https://npm.example.com/bare/":        "bare",
		"https://npm.example.com:8443/team":    "port",
		"https://npm.example.com:9443/":        "",
		"http://npm.example.com:443/":          "",
		"https://a.npm.example.com/":           "",
		"https://example.com/":                 "",
		"https://npm.example.com.example.org/": "",
		"https://empty.example.com/":           "",
		"https://registry.npmjs.org":           "",
	} {
		got, ok, err := tokens.Of(address)
		if err != nil || got != want || ok != (want != "") {
			t.Errorf("Of(%s) = %q, %t, %v; want %q", address, got, ok, err, want)
		}
	}
}

// A login that is no token, or that only a variable holds, says so, and says nothing of what
// it is. One of another registry is no matter.
func TestTokens_Of_Unread(t *testing.T) {
	tokens, err := settings.Parse(`
//a.example.com/:_auth=c2VjcmV0
//b.example.com/:username=reader
//b.example.com/:_password=c2VjcmV0
//c.example.com/:_authToken=${SECRET}
//c.example.com/open/:_authToken=open
`)
	if err != nil {
		t.Fatal(err)
	}

	for address, want := range map[string]string{
		"https://a.example.com/":  "logs in to //a.example.com/ by _auth, and only _authToken",
		"https://b.example.com/x": "logs in to //b.example.com/ by _password, and only _authToken",
		"https://c.example.com/":  "token of //c.example.com/ names a variable",
		"https://a.example.com:x": "read the registry's address",
	} {
		_, ok, err := tokens.Of(address)
		if ok || err == nil || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "c2VjcmV0") || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("Of(%s) = %t, %v; want %q and nothing of the login", address, ok, err, want)
		}
	}

	if got, _, err := tokens.Of("https://c.example.com/open"); err != nil || got != "open" {
		t.Errorf("Of a registry below = %q, %v; want its own token", got, err)
	}
}

// What a file holds that whoever gave it may have meant to count is named once, by its
// setting alone, and nothing else is.
func TestTokens_Ignored(t *testing.T) {
	const read = "//npm.example.com/:_authToken=a\n"

	for contents, want := range map[string][]string{
		read + "always-auth=true\n//npm.example.com/:email=a@example.com\n": nil,
		read + "registry=https://hidden.example/\n@hidden:registry=https://hidden.example/\n": {
			"registry and @scope:registry are not read",
		},
		read + "_authToken=hidden\n": {"_authToken is not read with no registry before it"},
		read + "//hidden.example/:username=hidden\n//hidden.example/:_password=hidden\n": {
			"username is not supported", "_password is not supported",
		},
		read + "//hidden.example/:_auth=hidden\n_auth=hidden\n": {"_auth is not supported"},
		read + "_auth=\n": nil,
	} {
		tokens, err := settings.Parse(contents)
		if err != nil {
			t.Fatal(err)
		}

		got := tokens.Ignored()
		if !slices.EqualFunc(got, want, strings.HasPrefix) ||
			strings.Contains(strings.Join(got, "\n"), "hidden") {
			t.Errorf("Ignored of %q = %q, want %q", contents, got, want)
		}
	}

	var none *settings.Tokens
	if got := none.Ignored(); got != nil {
		t.Errorf("Ignored of no file = %q", got)
	}
}

// A file that logs in nowhere is refused, and no file has no token.
func TestParse(t *testing.T) {
	for _, contents := range []string{
		"", "registry=https://npm.example.com/", "_authToken=any", "npm.example.com/:_authToken=a",
		"[a]\n//npm.example.com/:_authToken=a", "//npm.example.com/:_authToken=",
	} {
		if got, err := settings.Parse(contents); err == nil {
			t.Errorf("Parse(%q) = %v; want an error", contents, got)
		}
	}

	var none *settings.Tokens
	if _, ok, err := none.Of("https://npm.example.com/"); ok || err != nil {
		t.Errorf("no tokens have one: %t, %v", ok, err)
	}
}

// What With gives a context, From returns, and nothing without it.
func TestWith(t *testing.T) {
	tokens, err := settings.Parse("//npm.example.com/:_authToken=a")
	if err != nil {
		t.Fatal(err)
	}

	if got := settings.From(settings.With(t.Context(), tokens)); got != tokens {
		t.Errorf("From = %v, want the tokens given", got)
	}

	if got := settings.From(t.Context()); got != nil {
		t.Errorf("From = %v, want none", got)
	}
}

// A token is not sent in the clear, nor to an address that may be read as another. Without a
// token for it, a registry may be asked in the clear.
func TestTokens_Of_Refused(t *testing.T) {
	const inClear, unclear = "unencrypted: write it with https://", "has a . or .. in its path"

	tokens, err := settings.Parse(`
//npm.example.com/:_authToken=secret
//npm.example.com/team/:_authToken=secret
`)
	if err != nil {
		t.Fatal(err)
	}

	for address, want := range map[string]string{
		"http://npm.example.com/":                     inClear,
		"http://npm.example.com:80/team":              inClear,
		"HTTP://npm.example.com/":                     inClear,
		"//npm.example.com/":                          inClear,
		"https://npm.example.com/team/../other":       unclear,
		"https://npm.example.com/team/%2e%2E/other":   unclear,
		"https://npm.example.com/team%2F..%2Fother":   unclear,
		"https://npm.example.com/team/%5C..%5C/other": unclear,
		"https://npm.example.com/./team":              unclear,
	} {
		got, ok, err := tokens.Of(address)
		if got != "" || ok || err == nil || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "secret") {
			t.Errorf("Of(%s) = %q, %t, %v; want %q", address, got, ok, err, want)
		}
	}

	if _, ok, err := tokens.Of("http://other.example.com/"); ok || err != nil {
		t.Errorf("Of a registry without a token = %t, %v; want none", ok, err)
	}
}
