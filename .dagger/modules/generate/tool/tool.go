// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package tool starts a tool module for a CLI, for the module's Tool generator,
// from any tree: its record and its pins. What it asks of the world, such as which
// commit a tag names and whether a prebuilt form qualifies, is its caller's to
// answer, as Answers.
package tool

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/tools"
)

const (
	// lockFile is the lock of the Wolfi packages a module installs, in apko's format,
	// which the module's own WolfiLock generator writes.
	lockFile = "apk.lock.json"
	// noLock is a lock that holds nothing. A module's own generators run in the module,
	// which reads its lock to install its packages, so it can't write its first one
	// without one. The wolfi module takes this for a lock of other pins, and installs
	// the packages unlocked.
	noLock = "{}\n"
)

// Request is what a module is asked for. The Tool function's arguments say what each
// field is.
type Request struct {
	Repo, Package, Tag, Branch, Project, Name, About, Framework string

	Depth int

	SilentWhenClean                bool
	FindingsExitCodes              []int
	FindingsExitCodesDocumentation string

	Args        []string
	GoRuntime   bool
	Packages    []string
	Install     string
	NpmPackage  string
	Environment []string

	TransformerFile string
	FlagTypes       []string
	DockerConfig    bool
}

// Answers is what Edits asks of a CLI's repository and of what publishes it.
type Answers struct {
	// Source pins a tool to branch when it is set, else to tag, else to the newest
	// release, and to the commit that names, and finds the module and the main
	// package of pkg there.
	Source func(ctx context.Context, t *tools.Tool, tag, branch, pkg string) error
	// Framework finds the framework a tool's CLI reads its commands with.
	Framework func(ctx context.Context, t *tools.Tool) (string, error)
	// Qualify fills in a tool from each prebuilt form, or says why the form does
	// not qualify, by form, as an installs.ErrUnqualified.
	Qualify map[string]func(ctx context.Context, t *tools.Tool) error
	// WolfiLatest finds the latest version of a Wolfi package.
	WolfiLatest func(ctx context.Context, name string) (string, error)
	// NpmLatest finds the latest version of an npm package, which must provide the
	// executable bin unless bin is "".
	NpmLatest func(ctx context.Context, name, bin string) (string, error)
}

// Edits returns the edits that start in base, the workspace, the module r asks for,
// written for sdk: its tool.yaml, its pinned.go, for Wolfi packages an empty lock, and
// for a branch the Transformer that moves its pin.
func Edits(
	ctx context.Context, base tree.Tree, sdk tools.SDK, r *Request, a *Answers,
) (tree.Edits, error) {
	install, err := refInstall(r.Tag, r.Branch, r.Install)
	if err != nil {
		return nil, err
	}

	t, name, err := described(r, install)
	if err != nil {
		return nil, err
	}

	t.Go, t.SDK = sdk.Go, sdk.Version

	err = unclaimed(ctx, base, t)
	if err != nil {
		return nil, err
	}

	if install == record.InstallNpm {
		err = withNpm(ctx, t, r, a)
	} else {
		err = withGo(ctx, t, r, install, a)
	}

	if err != nil {
		return nil, err
	}

	edits, err := recorded(t, tools.RecordOf(t, r.Package, name, install != InstallAuto))
	if err != nil {
		return nil, err
	}

	transformer, err := branched(ctx, base, t, r.TransformerFile)
	if err != nil {
		return nil, err
	}

	return append(edits, transformer...), nil
}

// described returns the tool r asks for, installed by install, and the name its
// record gives it, from r alone.
func described(r *Request, install string) (*tools.Tool, string, error) {
	if err := npmInstall(r.Tag, install, r.NpmPackage); err != nil {
		return nil, "", err
	}

	name := r.Name
	if install == record.InstallNpm && name == "" {
		name = tools.NpmBin(r.NpmPackage)
	}

	t, err := tools.Describe(r.Repo, r.Package, name, r.Project)
	if err != nil {
		return nil, "", err
	}

	t.About, t.Branch = r.About, r.Branch
	t.DockerConfig = r.DockerConfig
	t.Depth, t.SilentWhenClean, t.Args = r.Depth, r.SilentWhenClean, r.Args
	t.FindingsExitCodes = r.FindingsExitCodes
	t.FindingsExitCodesDocumentation = r.FindingsExitCodesDocumentation

	flag := record.FlagCLI{
		SilentWhenClean: r.SilentWhenClean,
		ExitCodes: record.ExitCodes{
			Findings: r.FindingsExitCodes, Documentation: r.FindingsExitCodesDocumentation,
		},
	}

	var typesErr error

	t.FlagTypes, typesErr = record.ParseFlagTypes(r.FlagTypes)

	err = errors.Join(flag.Valid(), typesErr)
	if err != nil {
		return nil, "", err
	}

	return t, name, withRuntime(t, r.GoRuntime, r.Packages, r.Environment)
}

// unclaimed fails when t's directory or module name is already taken.
func unclaimed(ctx context.Context, base tree.Tree, t *tools.Tool) error {
	exists, err := base.Exists(ctx, t.Dir)
	if err != nil {
		return fmt.Errorf("check %s: %w", t.Dir, err)
	}

	if exists {
		return fmt.Errorf("%s already exists", t.Dir)
	}
	// Only the names: a module may already import the new one's client, which
	// discover would reject until the module exists.
	names, err := manifest.Names(ctx, base)
	if err != nil {
		return err
	}

	for dir, name := range names {
		if name == t.Name {
			return fmt.Errorf("%s is already named %s", dir, t.Name)
		}
	}

	return nil
}

// recorded returns the edits that write t's record r and its pinned.go, the pins of
// what it installs, in its module's directory: what this generator alone can write,
// since only it resolves them. Tools writes the rest of the module from the record.
// When it installs Wolfi packages, the module also starts with a lock that holds none.
func recorded(t *tools.Tool, r *record.Record) (tree.Edits, error) {
	rec, err := record.Marshal(r)
	if err != nil {
		return nil, err
	}

	pinned, err := tools.Pins(t)
	if err != nil {
		return nil, err
	}

	edits := tree.Edits{
		tree.Write(path.Join(t.Dir, record.File), record.Header+rec),
		tree.Write(path.Join(t.Dir, khrespins.GoFile), pinned),
	}

	// The packages an npm CLI runs with are npm's.
	if t.Install == record.InstallWolfi ||
		t.Install != record.InstallNpm && len(t.Runtime) > 0 {
		edits = append(edits, tree.Write(path.Join(t.Dir, lockFile), noLock))
	}

	return edits, nil
}

// withRuntime sets what t runs in: the Go toolchain when goRuntime is set,
// which takes no packages, and the environment env, a list of KEY=VALUE.
func withRuntime(t *tools.Tool, goRuntime bool, packages, env []string) error {
	if goRuntime && len(packages) > 0 {
		return errors.New("packages: a go-runtime CLI runs in the Go toolchain, " +
			"not the Wolfi container they are installed in")
	}

	vars, err := parseEnv(env)
	if err != nil {
		return err
	}

	t.GoRuntime, t.Env = goRuntime, vars

	return nil
}

// parseEnv returns env, a list of KEY=VALUE, as a map.
func parseEnv(env []string) (map[string]string, error) {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("env %q: want KEY=VALUE", kv)
		}

		if _, dup := m[k]; dup {
			return nil, fmt.Errorf("env: %s is set twice", k)
		}

		m[k] = v
	}

	return m, nil
}
