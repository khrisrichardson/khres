// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

// global are the flags every command of the CLI prints.
const global = "\n\nFlags:\n  -h, --help                Show help.\n" +
	"  -l, --log-level=\"info\"    Log level.\n"

// widget returns the help of a CLI whose own help is root, and which prints that
// for words that name no command, as one with a default command does.
func widget(root string) asking {
	helps := map[string]string{
		build: buildHelp,
		"config show": "Usage: widget-cli config show [<key>] [flags]\n\nPrint the configuration." +
			global + "\n      --raw                 As written.\n",
		"config path": "Usage: widget-cli config path [flags]\n\nPrint where the configuration is." +
			global,
		config: "Usage: widget-cli config <command> [flags]" + global +
			"\nCommands:\n  config show    Print the configuration.\n" +
			"  config path    Print where the configuration is.\n",
	}

	return func(_ context.Context, path []string) (string, error) {
		if help, ok := helps[strings.Join(path, " ")]; ok {
			return help, nil
		}

		return root, nil
	}
}

func TestWalk(t *testing.T) {
	// Every list kong prints gives the same commands: this one names config alone.
	const unexpanded = "Usage: widget-cli <command> [flags]" + global +
		"\nCommands:\n  build     Build a widget.\n  config    Read the configuration.\n" +
		"\nAgain:\n  build     Build a widget.\n"

	for name, root := range map[string]string{
		"compact": compactRoot, "usual": usualRoot, "unexpanded": unexpanded,
	} {
		commands, flags, err := walk(t.Context(), "widget", widget(root))
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		if want := []string{
			"build\tBuild a widget.",
			"config show\tPrint the configuration.",
			"config path\tPrint where the configuration is.",
		}; !slices.Equal(commands, want) {
			t.Errorf("%s: commands = %q, want %q", name, commands, want)
		}

		if !slices.Contains(flags, "config show\t--raw   As written.") ||
			!slices.Contains(flags, "build\t--jobs int   Jobs to run.") {
			t.Errorf("%s: flags = %q lack a command's own", name, flags)
		}

		if slices.ContainsFunc(flags, func(f string) bool {
			return strings.Contains(f, "--help") || strings.Contains(f, "--log-level")
		}) {
			t.Errorf("%s: flags = %q have one of the CLI's", name, flags)
		}
	}
}

// A flag every command has is the CLI's only when its own help prints it, and one
// that help prints is a command's when another command lacks it.
func TestEntriesFlags(t *testing.T) {
	a, b, c := flag{Name: "a"}, flag{Name: "b"}, flag{Name: "c"}

	_, got := entries([]command{
		{Path: []string{"one"}, Flags: []flag{{Name: helpFlag}, a, b, c}},
		{Path: []string{"two"}, Flags: []flag{a, b}},
	}, []flag{a, c})

	if want := []string{"one\t--b", "one\t--c", "two\t--b"}; !slices.Equal(got, want) {
		t.Errorf("flags = %q, want %q", got, want)
	}
}

func TestWalkRefuses(t *testing.T) {
	broken := errors.New("broken")

	for name, tt := range map[string]struct {
		help asking
		want string
	}{
		"no commands": {widget("Usage: widget-cli [flags]" + global), "no commands found"},
		"a command whose help is another's": {
			widget("Usage: widget-cli <command>\n\nCommands:\n  gone    Not there.\n"), "not its own",
		},
		"a group that lists nothing": {
			func(_ context.Context, path []string) (string, error) {
				if len(path) > 0 {
					return "Usage: widget-cli config <command>\n", nil
				}

				return "Usage: widget-cli <command>\n\nCommands:\n  config    Read it.\n", nil
			}, "config --help lists no command it holds",
		},
		"a CLI that does not run": {
			func(context.Context, []string) (string, error) { return "", broken }, "broken",
		},
		"a command that does not run": {
			func(_ context.Context, path []string) (string, error) {
				if len(path) > 0 {
					return "", broken
				}

				return compactRoot, nil
			}, "broken",
		},
	} {
		commands, _, err := walk(t.Context(), "widget", tt.help)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: walk = %q, %v; want an error saying %q", name, commands, err, tt.want)
		}
	}
}
