// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// Fixture values the config tests share.
const (
	clientB   = "modules/o/q/cmd/b"
	moduleA   = "m/a"
	moduleNew = "m/new"
)

func TestRecorded(t *testing.T) {
	c, err := recorded(`
[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[modules.a]
source = "modules/o/p/cmd/a"

[sdks.go.scopes."modules/o/p/cmd/a"]
is-module = true
name = "a"
clients = ["./modules/o/q/cmd/b"]
`)
	if err != nil {
		t.Fatal(err)
	}

	if len(c.names) != 1 || c.names["modules/o/p/cmd/a"] != "a" {
		t.Errorf("names = %v, want only the local module a", c.names)
	}

	if got := c.clients["modules/o/p/cmd/a"]; !slices.Equal(got, []string{clientB}) {
		t.Errorf("clients = %v", got)
	}
}

func TestPlan(t *testing.T) {
	have := config{
		names: map[string]string{moduleA: "a", "m/gone": "gone"},
		clients: map[string][]string{
			moduleA: {"m/b", "m/stale"},
		},
	}
	want := config{
		names:   map[string]string{moduleA: "a", moduleNew: "new"},
		clients: map[string][]string{moduleA: {"m/b", moduleNew}},
	}

	steps, removed, added := plan(have, want)
	if len(steps) != 3 {
		t.Errorf("plan has %d steps, want 3: add a client, remove one, remove gone", len(steps))
	}

	if !slices.Equal(added, []string{moduleNew}) {
		t.Errorf("added = %q, want the new module, which withRegistrations records", added)
	}

	if !slices.Equal(removed, []string{"m/a/internal/dagger/clients/stale"}) {
		t.Errorf("removed = %q, want the removed client's directory", removed)
	}

	steps, removed, added = plan(want, want)
	if len(steps) != 0 || len(removed) != 0 || len(added) != 0 {
		t.Errorf("a workspace that matches gets %d steps, want none", len(steps))
	}
}

// A module in another language keeps the clients its scope records, and one in Go loses
// those that its Go doesn't import.
func TestKeepClients(t *testing.T) {
	names := map[string]string{moduleA: "a", moduleNew: "new"}
	have := config{
		names: names, clients: map[string][]string{moduleA: {clientB}, moduleNew: {clientB}},
	}
	want := config{
		names: names, clients: map[string][]string{}, others: map[string]bool{moduleNew: true},
	}
	want.keepClients(have)

	steps, removed, _ := plan(have, want)
	if len(steps) != 1 || !slices.Equal(removed, []string{moduleA + "/internal/dagger/clients/b"}) {
		t.Errorf("plan removes %q in %d steps, want only the Go module's client", removed, len(steps))
	}
}

func TestRelative(t *testing.T) {
	for _, tt := range []struct{ dir, target, want string }{
		{"modules/o/p/cmd/a", clientB, "../../../../../modules/o/q/cmd/b"},
		{".dagger/modules/transform", clientB, "../../../modules/o/q/cmd/b"},
	} {
		if got := relative(tt.dir, tt.target); got != tt.want {
			t.Errorf("relative(%q, %q) = %q, want %q", tt.dir, tt.target, got, tt.want)
		}
	}
}

func TestOwner(t *testing.T) {
	modules := map[string]string{"t/a": "a", "t/a/cmd/b": "b"}
	if got := owner(modules, "t/a/cmd/b/main.go"); got != "t/a/cmd/b" {
		t.Errorf("owner = %q, want the deepest module", got)
	}

	if got := owner(modules, "t/ab/main.go"); got != "" {
		t.Errorf("owner = %q, want none for a sibling with a common prefix", got)
	}
}

func TestRegistration(t *testing.T) {
	const head = "[modules.x]\nsource = \"modules/o/x/cmd/x\"\n\n" +
		"[sdks.go.scopes.\"modules/o/x/cmd/x\"]\nis-module = true\nname = \"x\"\n"
	for _, tc := range []struct {
		clients []string
		other   bool
		want    string
	}{
		{nil, false, head},
		{nil, true, "[modules.x]\nsource = \"modules/o/x/cmd/x\"\n"},
		{[]string{"modules/w/os/cmd/wolfi"}, false, head + "clients = [\"./modules/w/os/cmd/wolfi\"]\n"},
		{
			[]string{"modules/wolfi-dev/os/cmd/wolfi", "modules/golang/go/cmd/golang"},
			false,
			head + "clients = [\"./modules/golang/go/cmd/golang\", " +
				"\"./modules/wolfi-dev/os/cmd/wolfi\"]\n",
		},
	} {
		const dir = "modules/o/x/cmd/x"

		c := config{
			names:   map[string]string{dir: "x"},
			clients: map[string][]string{dir: tc.clients},
			others:  map[string]bool{dir: tc.other},
		}
		if got := registration(c, dir); got != tc.want {
			t.Errorf("registration(%v) =\n%s\nwant\n%s", tc.clients, got, tc.want)
		}
	}
}
