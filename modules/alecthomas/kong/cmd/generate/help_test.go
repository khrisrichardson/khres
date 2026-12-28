// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The names the tests give a command and a group of them.
const (
	build  = "build"
	config = "config"
	show   = "show"
)

// compactRoot is the help of a CLI that lists its commands in two columns, as
// kong prints it with Compact set, wide enough to wrap nothing.
const compactRoot = `Usage: widget-cli <command> [flags]

Widget looks after widgets.

Flags:
  -h, --help                Show context-sensitive help.
  -l, --log-level="info"    Log level.

Commands:
  build (b,make)    Build a widget.
  config show       Print the configuration.
  config path       Print where the configuration is.

Run "widget-cli <command> --help" for more information on a command.
`

// usualRoot is the same CLI's help as kong prints it by default, but for a group
// of commands with a title and a description.
const usualRoot = `Usage: widget-cli <command> [flags]

Flags:
  -h, --help                Show context-sensitive help.
  -l, --log-level="info"    Log level.

Commands:
  build (b,make) --from=PATH <name> [flags]
    Build a widget.

Reading:
  Commands that change nothing

  config show [<key>] [flags]
    Print the configuration.

  config path [flags]
    Print where the configuration is.

Run "widget-cli <command> --help" for more information on a command.
`

// buildHelp is the help of build, with a flag of every form.
const buildHelp = `Usage: widget-cli build (b,make) --from=PATH <name> [flags]

Build a
widget.

It takes a while:

    widget-cli build --from=parts \
      --jobs=3

Arguments:
  <name>    The widget's name.

Flags:
  -h, --help                      Show context-sensitive help.
  -l, --log-level="info"          Log level.

      --from=PATH                 Where the parts are.
  -j, --jobs=INT                  Jobs to run.
      --retries=3                 Times to retry.
      --timeout=10s               How long to wait.
      --ratio=0.5                 How much to build.
      --limit=INF                 The most to build.
      --title="a  \"b\""          What to call it.
      --tag=TAG,...               Tags to add ($WIDGET_TAGS).
      --[no-]cache                Whether to cache.
      --color/plain               Whether to color.

Signing Options:
  --token=STRING    The registry's token.
  --a-flag-with-a-very-long-name=STRING
                    A usage on the next line
                    --and another.
`

func TestRows(t *testing.T) {
	for name, tt := range map[string]struct {
		help string
		want []row
	}{
		"compact": {compactRoot, []row{
			{[]string{build}, true},
			{[]string{config, show}, true},
			{[]string{config, "path"}, true},
		}},
		"usual": {usualRoot, []row{
			{[]string{build}, true},
			{[]string{"Commands", "that", "change", "nothing"}, false},
			{[]string{config, show}, true},
			{[]string{config, "path"}, true},
		}},
		"aliases": {"  config (c) show (s,cat)    Print it.\n", []row{
			{[]string{config, show}, true},
		}},
		"none":        {"Usage: widget\n\nFlags:\n  -h, --help    Show help.\n", nil},
		"positionals": {"Usage: widget <a>\n\nArguments:\n  a    An argument.\n", nil},
	} {
		if got := rows(tt.help); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: rows = %+v, want %+v", name, got, tt.want)
		}
	}
}

func TestParseFlags(t *testing.T) {
	read := parseFlags(buildHelp)

	got := make([]string, 0, len(read))
	for i := range read {
		got = append(got, read[i].pflag())
	}

	want := []string{
		`--help   Show context-sensitive help.`,
		`--log-level string   Log level. (default "info")`,
		`--from string   Where the parts are.`,
		`--jobs int   Jobs to run.`,
		`--retries int   Times to retry. (default 3)`,
		`--timeout string   How long to wait. (default 10s)`,
		`--ratio string   How much to build. (default 0.5)`,
		`--limit string   The most to build.`,
		`--title string   What to call it. (default "a  \"b\"")`,
		`--tag strings   Tags to add ($WIDGET_TAGS).`,
		`--no-cache   Negates --cache.`,
		`--cache   Whether to cache.`,
		`--plain   Negates --color.`,
		`--color   Whether to color.`,
		`--token string   The registry's token.`,
		`--a-flag-with-a-very-long-name string   A usage on the next line --and another.`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("parseFlags =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A usage goes on after a blank line, and ends where another line does not
// belong to it.
func TestParseFlagsUsage(t *testing.T) {
	got := parseFlags("Flags:\n  --a    One.\n\n         Two.\n  --b\n\nCommands:\n         none\n")

	want := []flag{{Name: "a", Usage: "One. Two."}, {Name: "b"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseFlags = %+v, want %+v", got, want)
	}

	// A name that is a pattern stands for flags kong does not print.
	got = parseFlags("Flags:\n  --last-***    The last week,\n                month.\n" +
		"  --this-***    This week.\n  --tag=TAG     A tag.\n")

	want = []flag{{Name: "tag", Type: typeString, Usage: "A tag."}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseFlags = %+v, want %+v", got, want)
	}
}

func TestPflag(t *testing.T) {
	for want, f := range map[string]flag{
		"--a": {Name: "a"},
		"--a strings   A tag (repeatable).": {
			Name: "a", Type: typeString, Usage: "A tag (repeatable).",
		},
		"--a   More (repeatable).": {Name: "a", Usage: "More (repeatable)."},
		"--a int   (default 3)":    {Name: "a", Type: typeInt, Default: "3"},
		"--a int   Up to (default 3)": {
			Name: "a", Type: typeInt, Default: "3", Usage: "Up to (default 3)",
		},
	} {
		if got := f.pflag(); got != want {
			t.Errorf("pflag = %q, want %q", got, want)
		}
	}
}

func TestParseCommand(t *testing.T) {
	built := row{Path: []string{build}}

	got, ok := parseCommand(built, buildHelp)
	if !ok || got.Description != "Build a widget." || got.Group || len(got.Rows) > 0 {
		t.Errorf("parseCommand(build) = %+v, %t", got, ok)
	}

	group := row{Path: []string{config}}

	got, ok = parseCommand(group,
		"Usage: widget-cli config <command> [flags]\n\nCommands:\n  config show    Print it.\n")
	if !ok || !got.Group || got.Description != "" || len(got.Rows) != 1 {
		t.Errorf("parseCommand(config) = %+v, %t; want a group with one row and no description", got, ok)
	}

	for name, help := range map[string]string{
		"another command": "Usage: widget-cli config show [flags]\n",
		"the CLI":         "Usage: widget-cli <command> [flags]\n",
		"an error":        "widget-cli: error: unexpected argument build\n",
		"nothing":         "",
	} {
		if got, ok := parseCommand(built, help); ok {
			t.Errorf("parseCommand(build) of the help of %s = %+v", name, got)
		}
	}
}
