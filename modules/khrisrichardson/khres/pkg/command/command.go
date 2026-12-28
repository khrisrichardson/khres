// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package command defines how a tool is run, as plain data: what runs it
// writes a Request and reads a Result, and an adapter, a Runner, does the
// running, so a check's or a generator's body names no place it runs in.
//
// A Result is a tool that ran and ended with a status its record gives a
// meaning. A tool that never ran, was killed, passed its time limit or ended
// with any other status is an error, so no caller takes it for a clean one.
//
// commandtest holds every adapter to the same results.
//
// It rests on cli and the engine's tree.
package command

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// Tool is a tool the workspace has a module for.
type Tool struct {
	// Module is the slash-separated directory of its module in the workspace,
	// which holds its record, its pins and their locks.
	Module string
	// Record is its record.
	Record *cli.Record
}

// Name returns the name of the tool's command.
func (t *Tool) Name() string {
	return cmp.Or(t.Record.CLI.Name, path.Base(t.Record.CLI.Pkg))
}

// Request is one run of a tool.
type Request struct {
	// Tool is the tool that runs.
	Tool Tool
	// Args are its arguments, without the tool's own name.
	Args []string
	// Tree is the files it runs over. What it does to them is in the Result,
	// and the tree stays as it was.
	Tree fs.FS
	// Dir is the slash-separated directory of Tree it runs in, "." for its
	// root.
	Dir string
	// Stdin is its standard input.
	Stdin string
	// Env is its environment, and everything in it that can change what the
	// tool finds or does. It sees no other variable, whatever the caller's own
	// environment holds, but those its Runner says where it keeps things by.
	Env map[string]string
	// Limit is how long it may run.
	Limit time.Duration
	// Network is whether it may use the network.
	Network bool
}

// Result is what a tool did that ran and ended with a status its record gives
// a meaning.
type Result struct {
	// Status is the status it exited with.
	Status int
	// Found is whether it says it found something, as its record tells.
	Found bool
	// Stdout and Stderr are what it printed.
	Stdout, Stderr string
	// Edits are what it did to the files of the tree.
	Edits tree.Edits
	// NetworkOpen is whether it could reach the network though the request
	// says it may not, since the adapter has no means to stop it.
	NetworkOpen bool
}

// Runner runs a tool. An adapter to each place a tool can run implements it.
//
// A place a tool runs in may keep things for it, such as a cache, where no
// request can know. Whoever sets a Runner up names each variable that says where,
// such as GOMODCACHE, and the Runner adds those to a request's Env and nothing
// else: none that can change a result, and none its caller or its image happens to
// have. Environment joins the two.
type Runner interface {
	// Run runs what request asks for. It fails unless the tool ran and ended
	// with a status its record gives a meaning.
	Run(ctx context.Context, request *Request) (*Result, error)
}

// Valid fails unless r says all an adapter needs to run it.
func (r *Request) Valid() error {
	var errs []error

	if r.Tool.Record == nil {
		errs = append(errs, errors.New("it names no tool"))
	}

	if r.Tree == nil {
		errs = append(errs, errors.New("it has no tree"))
	}

	if !fs.ValidPath(r.Dir) {
		errs = append(errs, fmt.Errorf("%q is not the path of a directory in the tree", r.Dir))
	}

	if r.Limit <= 0 {
		errs = append(errs, errors.New("it has no time limit"))
	}

	errs = append(errs, variables(r.Env))

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("the request can't be run: %w", err)
	}

	return nil
}

// variables returns an error for each name of env that is none a variable has.
func variables(env map[string]string) error {
	var errs []error

	for _, name := range slices.Sorted(maps.Keys(env)) {
		if name == "" || strings.ContainsAny(name, "=\x00") {
			errs = append(errs, fmt.Errorf("%q is not the name of a variable", name))
		}
	}

	return errors.Join(errs...)
}

// Environment returns every variable r's tool sees: those of its Env, and places,
// those its Runner says where it keeps things by. It fails when both set one, and
// names it, so that neither is taken for the other.
func (r *Request) Environment(places map[string]string) (map[string]string, error) {
	errs := []error{variables(places)}
	env := maps.Clone(places)

	for _, name := range slices.Sorted(maps.Keys(r.Env)) {
		if _, ok := places[name]; ok {
			errs = append(errs, fmt.Errorf(
				"the request sets %s, by which its runner says where it keeps something", name))
		}
	}

	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("the tool's environment can't be made: %w", err)
	}

	if env == nil {
		env = map[string]string{}
	}

	maps.Copy(env, r.Env)

	return env, nil
}

// Ended returns the result of a run of r's tool that exited with status and
// printed stdout and stderr. It fails when the tool's record gives status no
// meaning: 0 has one, and any other only when the record lists it. It also fails
// when a tool that is silent when clean exits 0 with nothing found, yet prints on
// standard error a line its record does not list as harmless.
func (r *Request) Ended(status int, stdout, stderr string) (*Result, error) {
	result := &Result{Status: status, Stdout: stdout, Stderr: stderr}

	var flag cli.FlagCLI
	if r.Tool.Record.Framework.Flag != nil {
		flag = *r.Tool.Record.Framework.Flag
	}

	switch {
	case status == 0 && flag.SilentWhenClean:
		result.Found = strings.TrimSpace(stdout) != ""
		unlisted := cli.Unlisted(flag.Harmless, r.Args, stderr)

		if !result.Found && unlisted != "" {
			return nil, Failed(errors.New(
				"it found nothing, but printed what its record does not list as harmless"), unlisted)
		}
	case status == 0:
	case slices.Contains(flag.ExitCodes.Findings, status):
		result.Found = true
	default:
		return nil, Failed(fmt.Errorf("it exited with status %d, which its record gives no meaning",
			status), stderr)
	}

	return result, nil
}

// printed is how much of the end of what a tool printed an error quotes.
const printed = 2048

// Failed returns the error of a tool that could not run for the reason err
// gives, with the end of what it printed to standard error.
func Failed(err error, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	if len(stderr) > printed {
		stderr = "..." + strings.ToValidUTF8(stderr[len(stderr)-printed:], "")
	}

	if stderr == "" {
		return fmt.Errorf("the tool could not run: %w", err)
	}

	return fmt.Errorf("the tool could not run: %w:\n%s", err, stderr)
}
