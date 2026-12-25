// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package host runs checks on a Git checkout on the host, with no Dagger: the fast
// way to hear what a check would say, before Dagger, whose verdict counts, says it.
//
// It rests on checks, and the engine's checkout and discovery.
package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync/atomic"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Advice is how a check ended on the host. It is no receipt, and holds none, since
// the host is not held to what a verdict rests on: nothing that records a verdict
// takes one.
type Advice struct {
	// Check is the check's name.
	Check string
	// Outcome is how it ended.
	Outcome outcome.Outcome
	// Reason is why it could not run, and "" when it ran.
	Reason string
	// Examined names what it judged.
	Examined []string
	// Found is each thing it found.
	Found []checks.Finding
	// NetworkOpen is whether a tool it ran could reach the network though the check
	// forbade it.
	NetworkOpen bool
}

// String returns a in lines: the check and how it ended, and each thing it found.
func (a *Advice) String() string {
	var b strings.Builder

	fmt.Fprintf(&b, "%s: %s", a.Check, a.Outcome)

	if a.Reason != "" {
		b.WriteString(": " + a.Reason)
	}

	if a.NetworkOpen {
		b.WriteString(" (a tool it ran could reach the network, which it forbade)")
	}

	for _, f := range a.Found {
		fmt.Fprintf(&b, "\n  %s: %s: %s", f.URI, f.Rule, f.Message)
	}

	return b.String()
}

// Run judges the working tree of the checkout whose root is dir by each of all, and
// returns how each ended, in order. A check sees only the files its Files name, as
// under Dagger. runner runs the tools they ask for; when it is nil, a check that
// asks for one could not run.
//
// A check that needs Dagger could not run, and says what it needs. So could, for
// now, one that reads the workspace's history or its Dagger modules, or judges the
// items of a collection.
//
// Its error is why it could not read the checkout.
func Run(
	ctx context.Context, dir string, runner command.Runner, all ...*checks.Check,
) ([]Advice, error) {
	from, err := checkout.Open(dir)
	if err != nil {
		return nil, err
	}

	files, err := from.WorkingTree()
	if err != nil {
		return nil, fmt.Errorf("read the checkout at %s: %w", dir, err)
	}

	advice := make([]Advice, 0, len(all))
	for _, c := range all {
		advice = append(advice, judge(ctx, files, runner, c))
	}

	return advice, nil
}

// judge returns how c ends on files.
func judge(
	ctx context.Context, files fs.FS, runner command.Runner, c *checks.Check,
) Advice {
	watched := &watch{runner: runner}

	judgment, err := judgmentOf(ctx, files, watched, c)

	// The rules of a receipt decide the outcome here too. It takes a version, which
	// the host has none of, so this receipt goes no further.
	run := outcome.NewRun(c.Name, "host")
	if err != nil {
		outcome.Failed(run, err)
	} else {
		judgment.Record(run)
	}

	advice := Advice{Check: c.Name, Outcome: outcome.Of(run), NetworkOpen: watched.open.Load()}

	switch {
	case err != nil:
		advice.Reason = err.Error()
	case advice.Outcome == outcome.CouldNotRun:
		advice.Reason = "it examined nothing"
	default:
		advice.Examined, advice.Found = judgment.Examined, judgment.Found
	}

	return advice
}

// judgmentOf returns c's judgment of files, or why it could not run.
func judgmentOf(
	ctx context.Context, files fs.FS, runner command.Runner, c *checks.Check,
) (*checks.Judgment, error) {
	if err := c.Valid(); err != nil {
		return nil, err
	}

	if needs := lacks(c); needs != "" {
		return nil, fmt.Errorf("it needs %s: run it with Dagger", needs)
	}

	declared, err := cut(ctx, files, c.Files)
	if err != nil {
		return nil, err
	}

	judgment, err := c.Judge(ctx, checks.Place{Tree: tree.FS{FS: declared}, Runner: runner})
	if err == nil && judgment == nil {
		err = errors.New("it returned no judgment")
	}

	return judgment, err
}

// lacks returns what c needs that Run does not give it, or "".
func lacks(c *checks.Check) string {
	switch {
	case c.Needs != "":
		return c.Needs
	case c.Files.DaggerModules:
		return "the workspace's Dagger modules"
	case c.Files.History:
		return "the Git history"
	case c.Files.Collection != "":
		return "each item of the collection " + c.Files.Collection
	default:
		return ""
	}
}

// cut returns the files of from that f reads, once each Discovery it reads has found
// its own, as the engine reads f: of a file a Discovery holds part of, only that
// part, unless f reads it whole through another pattern.
func cut(ctx context.Context, from fs.FS, f model.Files) (fs.FS, error) {
	whole, held, err := discovery.Resolve(ctx, f, func(model.Files) tree.Tree {
		return tree.FS{FS: from}
	})
	if err != nil {
		return nil, err
	}

	out := fstest.MapFS{}

	for name, contents := range held {
		out[name] = &fstest.MapFile{Data: []byte(contents), Mode: readable}
	}

	// No pattern at all would match every file.
	reads := whole.Read()
	if len(reads) == 0 {
		return out, nil
	}

	names, err := tree.FS{FS: from}.Matching(ctx, reads)
	if err != nil {
		return nil, fmt.Errorf("find the files it reads: %w", err)
	}

	for _, name := range names {
		file, err := fileOf(from, name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}

		out[name] = file
	}

	return out, nil
}

// readable is the mode of a file of which a check holds a part.
const readable fs.FileMode = 0o644

// fileOf returns the file at name in from, or the symbolic link itself.
func fileOf(from fs.FS, name string) (*fstest.MapFile, error) {
	info, err := fs.Lstat(from, name)
	if err != nil {
		return nil, err
	}

	file := &fstest.MapFile{Mode: info.Mode()}

	if info.Mode().Type() == fs.ModeSymlink {
		target, linkErr := fs.ReadLink(from, name)
		file.Data = []byte(target)

		return file, linkErr
	}

	file.Data, err = fs.ReadFile(from, name)

	return file, err
}

// watch runs what its runner does, and notes whether a tool had a network the check
// forbade it.
type watch struct {
	runner command.Runner
	open   atomic.Bool
}

// Run implements command.Runner. It fails when there is no runner.
func (w *watch) Run(ctx context.Context, request *command.Request) (*command.Result, error) {
	if w.runner == nil {
		return nil, command.Failed(errors.New("nothing here runs tools"), "")
	}

	result, err := w.runner.Run(ctx, request)
	if err == nil && result.NetworkOpen {
		w.open.Store(true)
	}

	return result, err
}
