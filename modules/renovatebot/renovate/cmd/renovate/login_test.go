// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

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
		rule, err := loginRule(registry, username, password)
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
		if got, err := loginRule(c[0], c[1], c[2]); err == nil {
			t.Errorf("loginRule of %q = %+v; want an error", c, got)
		}
	}
}
