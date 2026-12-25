// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/commandtest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/container"

	"dagger/validate/all"
	"dagger/validate/internal/dagger/clients/shfmt"
)

const (
	// commandsPackage runs a tool in its Dagger module's container.
	commandsPackage = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/" +
		"pkg/command/container"
	// ruleCommandsDiffer is the rule of each of Commands' findings.
	ruleCommandsDiffer = "commands-differ"
)

// Commands fails when a tool run by Dagger differs from the port's contract.
//
// A check's or a generator's body runs a tool through a port that a container
// and a process on the host both implement. Go tests hold the host's to
// commandtest's cases, which need no engine. This check holds the container's
// to the same ones, with the shell of shfmt's container: what a tool is given,
// what its status means, what it changes, and that nothing it started outlives
// it.
//
// Its receipt examines the package that runs a tool in a container, and finds
// each case where it differs.
//
// +check
func (*Validate) Commands(ctx context.Context) error {
	return keep(ctx, all.Commands.Name, func(run *sarif.Run) error {
		wrong, err := wrongCommands(ctx, shfmt.New().Ctr().
			WithEntrypoint([]string{"sh"}).
			WithEnvVariable(commandtest.Caller, "seen"))
		if err != nil {
			return err
		}

		found := make([]checks.Finding, 0, len(wrong))
		for _, message := range wrong {
			found = append(found, checks.Finding{
				URI: commandsPackage, Rule: ruleCommandsDiffer, Message: message,
			})
		}

		outcome.Reported(run, outcome.KindGoPackage, commandsPackage)
		judge(run, found)

		return nil
	})
}

// wrongCommands returns how what the container's runner makes of each case, run
// in shell, a container whose entrypoint is one, differs from the contract.
func wrongCommands(ctx context.Context, shell *core.Container) ([]string, error) {
	cases := commandtest.Cases()
	shells := slices.Repeat([]*core.Container{shell}, len(cases))

	// Root may enter a directory no one else can.
	cases, shells = append(cases, unprivileged()), append(shells, shell.WithUser("65532"))
	cases, shells = append(cases, held(ctx)), append(shells, shell)

	children := []child{
		{"a child past the time limit", commandtest.Outliving, true},
		{"a child the tool leaves", commandtest.Leaving, false},
	}
	wrong := make([][]string, len(cases)+len(children)+1)

	g, ctx := errgroup.WithContext(ctx)

	for i := range cases {
		g.Go(func() error {
			runner := in(shells[i])
			runner.Places = cases[i].Places

			got, err := runner.Run(ctx, cases[i].Request)
			for _, w := range cases[i].Judge(got, err) {
				wrong[i] = append(wrong[i], cases[i].Name+": "+w)
			}

			return nil
		})
	}

	for i := range children {
		g.Go(func() error {
			var err error

			wrong[len(cases)+i], err = children[i].judge(ctx, shell)

			return err
		})
	}

	g.Go(func() error {
		wrong[len(wrong)-1] = wrongLimit(ctx, shell)

		return nil
	})

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return slices.Concat(wrong...), nil
}

// wrongLimit returns what is wrong with a run in shell that needs longer than its
// time limit, once Dagger has kept what the same run did in a longer one.
func wrongLimit(ctx context.Context, shell *core.Container) []string {
	const name = "a time limit shorter than an earlier run's"

	request := commandtest.Shell(`exec sleep 3`)
	request.Env = map[string]string{"PATH": "/usr/bin:/bin"}

	if _, err := in(shell).Run(ctx, request); err != nil {
		return []string{fmt.Sprintf("%s: the earlier run fails: %v", name, err)}
	}

	request.Limit = time.Second

	if _, err := in(shell).Run(ctx, request); !errors.Is(err, context.DeadlineExceeded) {
		return []string{fmt.Sprintf("%s: it ends with %v", name, err)}
	}

	return nil
}

// unprivileged is the case of a tool that does not run as root, for a container
// whose user is not.
func unprivileged() commandtest.Case {
	request := commandtest.Shell(`read -r line <script.sh; echo "$line"`)
	request.Dir = "dir"

	return commandtest.Case{
		Name: "a tool that is not root", Request: request, Want: &command.Result{Stdout: "was\n"},
	}
}

// held is the case of a tree that is a Dagger directory, whose files reach the tool
// as they are, whether they are text or not.
func held(ctx context.Context) commandtest.Case {
	const binary, result = "binary", "result"

	request := commandtest.Shell(`cmp "$1" /usr/bin/shfmt && echo same >"$2"`, binary, result)
	request.Env = map[string]string{"PATH": "/usr/bin:/bin"}
	// Nothing reads its files, so nothing is exported to close.
	request.Tree = directory.NewFiles(ctx,
		core.NewDirectory().WithFile(binary, shfmt.New().Binary()))

	return commandtest.Case{Name: "a Dagger directory", Request: request, Want: &command.Result{
		Edits: tree.Edits{tree.Write(result, "same\n")},
	}}
}

// in returns a runner whose every tool is ctr's entrypoint.
func in(ctr *core.Container) container.Runner {
	return container.Runner{
		Container: func(context.Context, *command.Tool) (*core.Container, error) { return ctr, nil },
	}
}

// A child is a run whose tool starts a child, which adds to a file until it is
// killed.
type child struct {
	name    string
	request func(file string) *command.Request
	// late is whether the tool passes its time limit.
	late bool
}

const (
	// shared is where a child's file is, on a volume that outlives its container.
	shared = "/shared"
	// childLimit is the time limit of a tool that passes it: enough for it to
	// start its child on a busy engine, and less than the child runs by itself.
	childLimit = 5 * time.Second
)

// judge returns what is wrong with c's run in shell: how it ended, and whether
// its child still runs. It fails when the child never ran.
func (c *child) judge(ctx context.Context, shell *core.Container) ([]string, error) {
	// A volume of its own, so that no other run adds to the file.
	shell = shell.WithMountedCache(shared, core.NewCacheVolume(
		"validate-commands-"+time.Now().UTC().Format("20060102T150405.000000000")))

	const file = shared + "/file"

	request := c.request(file)
	if c.late {
		request.Limit = childLimit
	}

	var wrong []string

	_, err := in(shell).Run(ctx, request)
	if late := errors.Is(err, context.DeadlineExceeded); late != c.late || !late && err != nil {
		wrong = append(wrong, fmt.Sprintf("%s: it ends with %v", c.name, err))
	}

	// The file's size, and again after more than ten times the child would add.
	const sizes = `[ -s "$0" ] && wc -c <"$0" && sleep 0.5 && wc -c <"$0"`

	printed, err := shell.WithExec([]string{"-c", sizes, file}, core.ContainerWithExecOpts{
		UseEntrypoint: true,
	}).Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: read what it wrote: %w", c.name, err)
	}

	if size := strings.Fields(printed); len(size) != 2 || size[0] != size[1] {
		wrong = append(wrong, fmt.Sprintf("%s: it still runs: its file's sizes are %q", c.name, size))
	}

	return wrong, nil
}
