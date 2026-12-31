// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// Each login is for the address of its registry, after those before it, and a value that
// names no registry, no user or no password is refused.
func TestWithRule(t *testing.T) {
	const (
		user  = "reader"
		first = `[{"matchHost":"https://registry.example:5000/","hostType":"docker",` +
			`"username":"reader","password":"a\"b"}`
		hub = `{"matchHost":"https://index.docker.io/","hostType":"docker",` +
			`"username":"reader","password":"c"}`
		one  = first + "]"
		both = first + "," + hub + "]"
	)

	login := func(registry, username, password string) *hostRule {
		rule, err := loginRule("docker", registry, username, password)
		if err != nil {
			t.Fatal(err)
		}

		return rule
	}

	got, err := withRule("", login("registry.example:5000", user, `a"b`))
	if err != nil || got != one {
		t.Fatalf("withRule = %s, %v; want %s", got, err, one)
	}

	if got, err = withRule(got, login("docker.io", user, "c")); err != nil || got != both {
		t.Errorf("withRule after another = %s, %v; want %s", got, err, both)
	}

	if got, err = withRule(got, login("registry-1.docker.io", "writer", "d")); err == nil {
		t.Errorf("a second login to one registry = %s; want an error", got)
	}

	const permitted = first + `,{"matchHost":"https://registry.example:5000/"}]`
	if got, err = withRule(one, &hostRule{
		MatchHost: address("registry.example:5000"),
	}); err != nil || got != permitted {
		t.Errorf("withRule of a host with a login = %s, %v; want %s", got, err, permitted)
	}

	for _, c := range [][3]string{
		{"", user, "c"},
		{"https://registry.example", user, "c"},
		{"registry.example/team", user, "c"},
		{"reader@registry.example", user, "c"},
		{"registry.example", "", "c"},
		{"registry.example", user, ""},
	} {
		if got, err := loginRule("docker", c[0], c[1], c[2]); err == nil {
			t.Errorf("loginRule of %q = %+v; want an error", c, got)
		}
	}
}

// Each token is for the address of its registry alone, beside a login of images there, and a
// second one, or a value that is no address, is refused without a word of the token.
func TestTokenRule(t *testing.T) {
	const team, value = "https://npm.example/team", "planted"

	rule, err := tokenRule(team, value)
	if err != nil {
		t.Fatal(err)
	}

	const one = `{"matchHost":"https://npm.example/team/","hostType":"npm","token":"planted"}`

	got, err := withRule("", rule)
	if err != nil || got != "["+one+"]" {
		t.Fatalf("withRule = %s, %v; want %s", got, err, one)
	}

	if again, err := withRule(got, rule); err == nil {
		t.Errorf("a second token of one registry = %s; want an error", again)
	}

	image := &hostRule{MatchHost: rule.MatchHost, HostType: "docker", Username: "a", Password: "b"}
	if _, err := withRule(got, image); err != nil {
		t.Errorf("a login of images beside it: %v", err)
	}

	if _, err := withRule(got, &hostRule{MatchHost: rule.MatchHost}); err != nil {
		t.Errorf("a host with a token, permitted: %v", err)
	}

	for _, registry := range []string{
		"", "npm.example", "//npm.example/", "ftp://npm.example", "https://", "https://a:b@npm.example",
		"https://npm.example/?a=b", "https://npm.example/#a",
	} {
		if got, err := tokenRule(registry, value); err == nil || strings.Contains(err.Error(), value) {
			t.Errorf("tokenRule of %q = %+v, %v; want an error", registry, got, err)
		}
	}

	if got, err := tokenRule(team, ""); err == nil {
		t.Errorf("tokenRule of no token = %+v; want an error", got)
	}
}

// A login to a Git server is for what reads its tags and its branches, and for nothing else at
// that host.
func TestGitDatasources(t *testing.T) {
	got := ""

	for _, datasource := range gitDatasources {
		rule, err := loginRule(datasource, "git.example:8443", "reader", "a/b")
		if err != nil {
			t.Fatal(err)
		}

		if got, err = withRule(got, rule); err != nil {
			t.Fatal(err)
		}
	}

	const rest = `","username":"reader","password":"a/b"}`
	if want := `[{"matchHost":"https://git.example:8443/","hostType":"git-tags` + rest +
		`,{"matchHost":"https://git.example:8443/","hostType":"git-refs` + rest + "]"; got != want {
		t.Errorf("rules = %s, want %s", got, want)
	}
}
