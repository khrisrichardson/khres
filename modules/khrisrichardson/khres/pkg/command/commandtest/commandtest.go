// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package commandtest holds every implementation of command.Runner to the same
// results: Cases are runs of a POSIX shell, which each implementation's test
// makes and judges, with the variable Caller set in its own environment.
//
// Outliving and Leaving are runs with a child whose end no result shows, so each
// implementation's test looks for itself that the child is gone.
//
// It rests on command, cli and the engine's tree.
package commandtest

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Caller is the variable a test sets in its own environment, and that no tool
// may see.
const Caller = "COMMANDTEST_CALLER"

// shell is the tool the cases run.
const shell = "sh"

// Paths of the tree the shell runs over.
const (
	plain  = "plain.txt"
	script = "dir/script.sh"
	link   = "link"
)

// Contents of its files, and what the shell writes in their place.
const (
	was = "was\n"
	is  = "is\n"
)

// out is what the shell prints when it says "out".
const out = "out\n"

// Statuses the shell exits with: the one its record lists, and one it doesn't.
const (
	finding = 3
	unknown = 4
)

// Limits on how long the shell may run: more than any case needs, and less
// than one that never ends.
const (
	ample = time.Minute
	short = time.Second
)

// Case is a rule of command.Runner, as a run of the shell.
type Case struct {
	// Name says the rule.
	Name string
	// Places are the variables by which the runner says where it keeps things.
	Places map[string]string
	// Request is what is run.
	Request *command.Request
	// Want is what it results in, but for NetworkOpen, or nil when it fails.
	Want *command.Result
}

// Shell returns the request to run text, a shell script, with the record of a tool that
// exits with one status when it finds something.
func Shell(text string, args ...string) *command.Request {
	return &command.Request{
		Tool: command.Tool{Module: shell, Record: &cli.Record{
			CLI: cli.CLI{Name: shell},
			Framework: cli.Framework{Flag: &cli.FlagCLI{
				ExitCodes: cli.ExitCodes{Findings: []int{finding}},
			}},
		}},
		Args: append([]string{"-c", text, shell}, args...),
		Tree: fstest.MapFS{
			plain:  {Data: []byte(was), Mode: 0o644},
			script: {Data: []byte(was), Mode: 0o755},
			link:   {Data: []byte(plain), Mode: fs.ModeSymlink | 0o777},
		},
		Dir:     ".",
		Limit:   ample,
		Network: true,
	}
}

// Pause is how often the child of Outliving and of Leaving adds to its file.
const Pause = 20 * time.Millisecond

// child adds to the file its first argument names, a path outside the tree,
// until it is killed. It ends by itself after ten seconds, so that one that is
// not killed is seen, and does not stay.
const child = `i=0; while [ $i -lt 500 ]; do i=$((i+1)); echo x >>"$1"; sleep 0.02; done & `

// Outliving returns a run that passes its time limit, with a child that adds
// to file.
func Outliving(file string) *command.Request {
	return with(tools(child+`wait`, file), func(r *command.Request) { r.Limit = short })
}

// Leaving returns a run that ends once its child, which it leaves running, has
// added to file.
func Leaving(file string) *command.Request {
	return tools(child+`while ! [ -s "$1" ]; do sleep 0.01; done`, file)
}

// path is where a POSIX system keeps the few tools a case runs.
const path = "/usr/bin:/bin"

// with returns request as change makes it.
func with(request *command.Request, change func(*command.Request)) *command.Request {
	change(request)

	return request
}

// Cases are the rules every implementation of command.Runner holds to.
func Cases() []Case {
	return slices.Concat(ended(), placed(), stopped(), changed(), refused())
}

// ended are runs that end by themselves, and what the tool was given.
func ended() []Case {
	return []Case{
		{Name: "what it prints", Request: Shell(`echo out; echo err >&2`), Want: &command.Result{
			Stdout: out, Stderr: "err\n",
		}},
		{Name: "a status its record lists", Request: Shell(`echo out; exit 3`), Want: &command.Result{
			Status: finding, Found: true, Stdout: out,
		}},
		{Name: "a status its record does not list", Request: Shell(`exit 4`)},
		{Name: "a status, from a record that lists none", Request: with(Shell(`exit 3`),
			func(r *command.Request) { r.Tool.Record = &cli.Record{CLI: r.Tool.Record.CLI} })},
		{Name: "a tool silent when clean that prints", Request: silent(`echo out`), Want: &command.Result{
			Found: true, Stdout: out,
		}},
		{
			Name: "a tool silent when clean that prints nothing", Request: silent(``),
			Want: &command.Result{},
		},
		{
			Name:    "a tool silent when clean that prints a harmless line",
			Request: silent(`echo 'note: err' >&2`), Want: &command.Result{Stderr: "note: err\n"},
		},
		{
			Name:    "a tool silent when clean that prints an error",
			Request: silent(`echo err >&2`),
		},
		{
			Name:    "a tool silent when clean that prints an error beside a finding",
			Request: silent(`echo out; echo err >&2`),
			Want:    &command.Result{Found: true, Stdout: out, Stderr: "err\n"},
		},
		{
			Name: "its arguments", Request: Shell(`printf '<%s>' "$@"`, "a b", "", "$HOME"),
			Want: &command.Result{Stdout: "<a b><><$HOME>"},
		},
		{Name: "its input", Request: with(Shell(`read -r line; echo "$line"`),
			func(r *command.Request) { r.Stdin = is }), Want: &command.Result{Stdout: is}},
		{Name: "no input", Request: Shell(`read -r line || echo none`), Want: &command.Result{
			Stdout: "none\n",
		}},
		{Name: "its environment, and none of the caller's", Request: with(
			Shell(`echo "${GIVEN-unset} ${`+Caller+`-unset}"`),
			func(r *command.Request) { r.Env = map[string]string{"GIVEN": "a=b"} },
		), Want: &command.Result{Stdout: "a=b unset\n"}},
		{Name: "no environment", Request: Shell(`echo "${` + Caller + `-unset}"`), Want: &command.Result{
			Stdout: "unset\n",
		}},
		{Name: "its directory", Request: with(Shell(`read -r line <script.sh; echo "$line"`),
			func(r *command.Request) { r.Dir = "dir" }), Want: &command.Result{Stdout: was}},
	}
}

// placed are runs by a runner that says where it keeps something.
func placed() []Case {
	const kept = "KEPT"

	places := map[string]string{kept: "/kept"}

	return []Case{
		{
			Name: "where its runner keeps something", Places: places,
			Request: with(Shell(`echo "$KEPT $GIVEN"`), func(r *command.Request) {
				r.Env = map[string]string{"GIVEN": "given"}
			}), Want: &command.Result{Stdout: "/kept given\n"},
		},
		{
			Name: "a variable its runner says where it keeps something by", Places: places,
			Request: with(Shell(`:`), func(r *command.Request) {
				r.Env = map[string]string{kept: "/kept"}
			}),
		},
	}
}

// silent returns the run of text by a tool that says it found something only by
// printing, and whose line on standard error that starts with "note: " is harmless.
func silent(text string) *command.Request {
	return with(Shell(text), func(r *command.Request) {
		r.Tool.Record = &cli.Record{CLI: r.Tool.Record.CLI, Framework: cli.Framework{
			Flag: &cli.FlagCLI{SilentWhenClean: true, Harmless: []cli.HarmlessLine{
				{Prefix: "note: ", Reason: "a note"},
			}},
		}}
	})
}

// stopped are runs that do not end by themselves, or leave something running.
func stopped() []Case {
	limited := func(r *command.Request) { r.Limit = short }

	return []Case{
		{Name: "killed halfway", Request: Shell(`echo out; kill -KILL $$`)},
		{Name: "past its time limit", Request: with(tools(`exec sleep 30`), limited)},
		{Name: "past its time limit, waiting for a child", Request: with(
			tools(`sleep 30 & wait`), limited)},
		{
			Name: "a child it leaves running", Request: tools(`sleep 30 & echo out`),
			Want: &command.Result{Stdout: out},
		},
	}
}

// changed are runs that change the tree.
func changed() []Case {
	return []Case{
		{Name: "no change", Request: Shell(`echo was >plain.txt`), Want: &command.Result{}},
		{
			Name: "a file written", Request: Shell(`echo is >plain.txt; echo is >dir/script.sh`),
			Want: &command.Result{Edits: tree.Edits{tree.Write(script, is), tree.Write(plain, is)}},
		},
		{
			Name: "a file added", Request: tools(`mkdir -p new/dir; echo is >new/dir/file.txt`),
			Want: &command.Result{Edits: tree.Edits{tree.Write("new/dir/file.txt", is)}},
		},
		{
			Name: "a file removed", Request: tools(`rm link; rm -r dir`),
			Want: &command.Result{Edits: tree.Edits{tree.Remove(script), tree.Remove(link)}},
		},
		{
			Name: "a change beside a finding", Request: Shell(`echo is >plain.txt; exit 3`),
			Want: &command.Result{
				Status: finding, Found: true, Edits: tree.Edits{tree.Write(plain, is)},
			},
		},
		{Name: "a symbolic link added", Request: tools(`ln -s plain.txt new`)},
		{Name: "a file that may now be run", Request: tools(`chmod +x plain.txt`)},
		{Name: "a file in place of a directory", Request: tools(`rm -r dir; echo is >dir`)},
	}
}

// tools returns the run of text, which runs a system's own tools.
func tools(text string, args ...string) *command.Request {
	return with(Shell(text, args...), func(r *command.Request) {
		r.Env = map[string]string{"PATH": path}
	})
}

// refused are requests that say too little, or what no tool can be run by.
func refused() []Case {
	ask := func(change func(*command.Request)) *command.Request { return with(Shell(`:`), change) }

	return []Case{
		{Name: "no tool", Request: ask(func(r *command.Request) { r.Tool.Record = nil })},
		{Name: "no tree", Request: ask(func(r *command.Request) { r.Tree = nil })},
		{Name: "no time limit", Request: ask(func(r *command.Request) { r.Limit = 0 })},
		{Name: "a directory outside", Request: ask(func(r *command.Request) { r.Dir = "../dir" })},
		{Name: "a directory not there", Request: ask(func(r *command.Request) { r.Dir = "none" })},
		{Name: "no name of a variable", Request: ask(func(r *command.Request) {
			r.Env = map[string]string{"A=B": ""}
		})},
	}
}

// Judge returns what is wrong with got and err, what an implementation makes
// of c's request, or nothing.
func (c *Case) Judge(got *command.Result, err error) []string {
	if c.Want == nil {
		if err == nil {
			return []string{fmt.Sprintf("it does not fail: %+v", got)}
		}

		return nil
	}

	if err != nil {
		return []string{fmt.Sprintf("it fails: %v", err)}
	}

	var wrong []string

	if got.Status != c.Want.Status || got.Found != c.Want.Found {
		wrong = append(wrong, fmt.Sprintf("it exits with %d, found %v; want %d, %v",
			got.Status, got.Found, c.Want.Status, c.Want.Found))
	}

	if got.Stdout != c.Want.Stdout || got.Stderr != c.Want.Stderr {
		wrong = append(wrong, fmt.Sprintf("it prints %q and %q; want %q and %q",
			got.Stdout, got.Stderr, c.Want.Stdout, c.Want.Stderr))
	}

	// Edits are in any order.
	byPath := func(a, b tree.Edit) int { return strings.Compare(a.Path, b.Path) }
	if edits, want := slices.SortedFunc(slices.Values(got.Edits), byPath),
		slices.SortedFunc(slices.Values(c.Want.Edits), byPath); !slices.Equal(edits, want) {
		wrong = append(wrong, fmt.Sprintf("it edits %+v; want %+v", edits, want))
	}

	return wrong
}
