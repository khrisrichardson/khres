// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"

	"dagger/kustomize/internal/dagger"

	"go.yaml.in/yaml/v3"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// The kustomize verb and subcommand for running KRM functions ("kustomize fn run"),
// the verb that builds a kustomization, and the flag that lets either run a
// function as an executable.
const (
	verbFn         = "fn"
	subFnRun       = "run"
	verbBuild      = "build"
	flagEnableExec = "--enable-exec"
)

// KustomizeCommand is a kustomize verb with its arguments, run lazily in a Kustomize container.
type KustomizeCommand struct {
	// Kust is the Kustomize the command runs in.
	M *Kustomize
	// Verb is the kustomize subcommand, such as fn.
	Verb string
	// Args are the arguments after the verb.
	Args []string
}

// NewKustomizeCommand returns a command for the given kustomize verb, without running it.
func NewKustomizeCommand(k *Kustomize, verb string) *KustomizeCommand {
	return &KustomizeCommand{M: k, Verb: verb}
}

// FnPaths holds the Go build paths of a transformer KRM function.
type FnPaths struct {
	// ExecPath is the path of the built function binary.
	ExecPath string
	// BuildContext is the cmd directory to build from.
	BuildContext string
	// SourceRoot is the Go source root of the function's module.
	SourceRoot string
}

// transformerPaths returns the paths of the transformer KRM function of the
// module whose path is module, such as example.com/tools/git, with its main
// package in the module's directory main, such as cmd/transform, or "." for
// the module's root. Its source lies at /go/src/<module>, by GOPATH's
// convention, and its binary is named for its main package's directory.
func transformerPaths(module, main string) FnPaths {
	root := "/go/src/" + module

	return FnPaths{
		ExecPath:     pathpkg.Join(root, main, pathpkg.Base(pathpkg.Join(module, main))),
		BuildContext: main,
		SourceRoot:   root,
	}
}

// WithExec returns the command with args appended.
func (m *KustomizeCommand) WithExec(args []string) *KustomizeCommand {
	return &KustomizeCommand{
		M:    m.M,
		Verb: m.Verb,
		Args: append(slices.Clone(m.Args), args...),
	}
}

// Container returns the container with the command executed. No privileged nesting is needed
// for "fn" and "edit" because every exec can reach Dagger by default.
func (m *KustomizeCommand) Container() *dagger.Container {
	opts := dagger.ContainerWithExecOpts{
		UseEntrypoint: true,
	}

	return m.M.Ctr.WithExec(append([]string{m.Verb}, m.Args...), opts)
}

// Stdout runs the command and returns its standard output.
func (m *KustomizeCommand) Stdout(ctx context.Context) (string, error) {
	return m.Container().Stdout(ctx)
}

// Sync runs the command and returns the resulting container.
func (m *KustomizeCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return m.Container().Sync(ctx)
}

// Directory runs the command and returns the directory at path in the resulting container.
func (m *KustomizeCommand) Directory(path string) *dagger.Directory {
	return m.Container().Directory(path)
}

// Results reads the KRM results YAML at path from the command's container and summarizes it.
// A missing results file yields an empty summary.
func (m *KustomizeCommand) Results(ctx context.Context, path string) (*ResultSummary, error) {
	return readResults(ctx, m.Container(), path)
}

// readResults reads the KRM results file at path in ctr. A missing file means
// the function reported nothing.
func readResults(ctx context.Context, ctr *dagger.Container, path string) (*ResultSummary, error) {
	dir := filepath.Dir(path)
	base := filepath.Base(path)

	entries, err := ctr.Directory(dir).Entries(ctx)
	if err != nil {
		//nolint:nilerr // a missing results directory means no results, not a failure
		return &ResultSummary{}, nil
	}

	if !slices.Contains(entries, base) {
		return &ResultSummary{}, nil
	}

	content, err := ctr.File(path).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read results file: %w", err)
	}

	var raw framework.Results
	if err := yaml.Unmarshal([]byte(content), &raw); err != nil {
		return nil, fmt.Errorf("parse results YAML: %w", err)
	}

	summary := &ResultSummary{}

	for _, r := range raw {
		if r == nil {
			continue
		}

		res := resultOf(r)

		summary.Results = append(summary.Results, res)
		if res.Severity == "error" {
			summary.Errors++
		} else {
			summary.Updated++
		}
	}

	return summary, nil
}

// resultOf returns the Result that r reports, with its message tidied.
func resultOf(r *framework.Result) Result {
	res := Result{
		Message: r.Message, Severity: string(r.Severity),
		Reason: r.Tags[transform.ReasonTag], Detail: r.Tags[transform.DetailTag],
		Source: r.Tags[transform.SourceTag], Version: r.Tags[transform.VersionTag],
	}
	if r.File != nil {
		res.File = r.File.Path
	}

	if r.ResourceRef != nil {
		res.URL = r.ResourceRef.Name
	}

	// Strip a "[repo] " message prefix, keeping it as the URL when none is set.
	if strings.HasPrefix(res.Message, "[") && strings.Contains(res.Message, "] ") {
		parts := strings.SplitN(res.Message, "] ", 2)

		if res.URL == "" {
			res.URL = strings.TrimPrefix(parts[0], "[")
		}

		res.Message = parts[1]
	}

	// Keep only the last ": "-separated part, dropping wrapped connection error prefixes.
	if strings.Contains(res.Message, ": ") {
		parts := strings.Split(res.Message, ": ")

		last := strings.TrimSpace(parts[len(parts)-1])
		if last != "" {
			res.Message = last
		}
	}

	if res.Message != "" {
		res.Message = strings.ToUpper(res.Message[:1]) + res.Message[1:]
	}

	return res
}

// Terminal opens an interactive shell where the command would run.
func (m *KustomizeCommand) Terminal() *dagger.Container {
	return m.Container().WithShell([]string{"/bin/sh"})
}
