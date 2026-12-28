// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package argument_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/argument"
)

// list is a flag the tests pass before a value.
const list = "-l"

func TestPath(t *testing.T) {
	for _, tc := range []struct {
		root, name string
		args       []string
		want       string
	}{
		{argument.Root, "message.txt", nil, "/arguments/0/message.txt"},
		{argument.Root, "", []string{"enforce", "--commit-msg-file", "/x"}, "/arguments/3"},
		{argument.SecretRoot, "", []string{"-v"}, "/run/secrets/1"},
		{"", "spec.yaml", []string{list}, "1/spec.yaml"},
	} {
		if got := argument.Path(tc.root, tc.args, tc.name); got != tc.want {
			t.Errorf("Path(%q, %q, %q) = %q; want %q", tc.root, tc.args, tc.name, got, tc.want)
		}
	}
}

// A flag passed twice gets a path for each value.
func TestPathRepeated(t *testing.T) {
	args := argument.Appended(nil, "-f", argument.Path(argument.Root, nil, "a.sql"))
	if second := argument.Path(argument.Root, args, "a.sql"); second == args[1] {
		t.Errorf("a second -f is mounted at the first's path, %q", second)
	}
}

func TestAppended(t *testing.T) {
	args := []string{list}

	for _, tc := range []struct {
		flag string
		want []string
	}{
		{"--file", []string{list, "--file", "/arguments/1/a"}},
		{"", []string{list, "/arguments/1/a"}},
	} {
		if got := argument.Appended(args, tc.flag, "/arguments/1/a"); !slices.Equal(got, tc.want) {
			t.Errorf("Appended(%q, %q) = %q; want %q", args, tc.flag, got, tc.want)
		}
	}

	if !slices.Equal(args, []string{list}) {
		t.Errorf("Appended changed the arguments it was given to %q", args)
	}
}
