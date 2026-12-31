// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package credentials_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/git/git/pkg/credentials"
)

// A login is that of one scheme, host and port, percent-decoded, and of no other.
func TestLogins_Of(t *testing.T) {
	const decoded, other, unsafe = "a/b@c+d", "port", "clear"

	logins, err := credentials.Parse("# mine\n\nhttps://reader:a%2Fb%40c+d@git.invalid\n" +
		"https://o%40example:port@Git.invalid:8443/\r\nhttp://reader:clear@git.invalid\n" +
		"https://reader:a%2Fb%40c+d@git.invalid:443\n")
	if err != nil {
		t.Fatal(err)
	}

	for address, want := range map[string]credentials.Login{
		"https://git.invalid/o/r.git":         {Username: reader, Password: decoded},
		"https://GIT.invalid:443/o/r":         {Username: reader, Password: decoded},
		"https://git.invalid:8443/o/r":        {Username: "o@example", Password: other},
		"http://git.invalid:80/o/r":           {Username: reader, Password: unsafe},
		"https://git.invalid:9443/o/r":        {},
		"https://a.git.invalid/o/r":           {},
		"https://git.invalid.example.org/o/r": {},
		"ssh://git@git.invalid/o/r":           {},
		"https://git.invalid:x/o/r":           {},
	} {
		if got, ok := logins.Of(address); got != want || ok != (want != credentials.Login{}) {
			t.Errorf("Of(%s) = %+v, %t; want %+v", address, got, ok, want)
		}
	}

	var none *credentials.Logins
	if got, ok := none.Of("https://git.invalid/o/r"); ok {
		t.Errorf("no logins have %+v", got)
	}
}

// A store that can't be read whole is refused, by the number of the line and nothing it holds.
func TestParse(t *testing.T) {
	const (
		read       = "https://reader:planted@"
		page       = read + "git.invalid\n"
		none, path = "is no login", "has a path"
		nameless   = "has no user name"
	)

	for contents, want := range map[string]string{
		"":                                                 "hold no login",
		"# https://reader:planted@git.invalid":             "hold no login",
		page + "git.invalid planted":                       "line 2 of the Git credentials " + none,
		page + "ssh://reader:planted@a.invalid":            "line 2 of the Git credentials " + none,
		page + read + "a.invalid:x":                        "line 2 of the Git credentials " + none,
		page + "https://reader:planted%zz@a.invalid":       "line 2 of the Git credentials " + none,
		page + "\nhttps://planted@a.invalid":               "line 3 of the Git credentials " + nameless,
		page + "https://:planted@a.invalid":                "line 2 of the Git credentials " + nameless,
		page + read + "a.invalid/planted":                  "line 2 of the Git credentials " + path,
		page + read + "a.invalid?planted":                  "line 2 of the Git credentials " + path,
		page + "https://reader:planted2@GIT.invalid:443/":  "line 2 of the Git credentials is a second",
		page + "https://planted:planted@git.invalid/#none": "line 2 of the Git credentials " + path,
	} {
		_, err := credentials.Parse(contents)
		if err == nil || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "planted") {
			t.Errorf("Parse(%q) = %v; want %q, and nothing of the login", contents, err, want)
		}
	}
}
