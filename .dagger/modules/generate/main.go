// Package main is a Dagger module that writes Dagger modules. Tool turns a
// Go CLI into a tool module of this repository, installed the best way it
// can find: from a Wolfi package, from a signed GitHub release, or built from a
// pinned tag of its own repository, with a generator for its subcommand bindings.
// It also turns a CLI published as an npm package into one, installed by npm.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"dagger.io/dagger/core"

	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
	"dagger/generate/tools"
)

// Command-line frameworks Tool writes modules for: two whose subcommands it
// walks, and plain flag-based CLIs, which have none.
const (
	frameworkCobra   = record.Cobra
	frameworkKingpin = record.Kingpin
	frameworkFlag    = record.Flag
)

// goMod is this module's own go.mod. A generated module gets the same go
// directive and dagger.io/dagger version, so it matches the SDK that generated it.
//
//go:embed go.mod
var goMod []byte

// sdkModule is the module path of the Dagger Go SDK.
const sdkModule = "dagger.io/dagger"

// goModFile is the name of a Go module's manifest.
const goModFile = "go.mod"

// goSumFile is the name of the file with the checksums of what a Go module
// requires.
const goSumFile = "go.sum"

// Generate writes Dagger modules for this repository.
type Generate struct {
	// +private
	GitHubToken *dagger.Secret
}

// New takes the token the release lookups send to GitHub.
func New(
	// GitHub token for GitHub's API, which limits unauthenticated reads to 60 an
	// hour; Tool and Installs need it when they look up a release.
	// +optional
	githubToken *dagger.Secret,
) *Generate {
	return &Generate{GitHubToken: githubToken}
}

// Tool starts a tool module for a CLI: it writes the module's
// tool.yaml, what it was asked for and what it found, and its env.yaml,
// the versions it resolved. The rest follows from those two:
// generate/tools writes the module from its record,
// dagger-generate/config records it in dagger.toml with the clients it
// imports, go-sdk/generate writes its SDK code, and its own generator its
// bindings, or for an npm CLI, its lockfile. The module installs a Go CLI the
// first way that qualifies: the Wolfi package of
// its latest release, built with a Go no older than this workspace's; its
// GitHub release asset, signed keyless by the project's CI at that tag; or a
// build from the pinned tag of its repository. A CLI that needs changes no
// release has yet is built from the head of a branch, whose project gets the
// Transformer that moves the pin along it, beside the project's other
// Transformers of its kind or, where it has none, in transformer-file. A CLI
// published as an npm package is installed by npm, from a lockfile the
// module's own Lock generator writes.
// Its pins are ones the pin transformers keep current. A CLI whose own
// packages import cobra or kingpin also gets a bindings generator that writes
// one method per subcommand; a flag CLI gets Run, Check and Changes instead.
// A project without a README gets one saying what the tool is and how the
// module installs it.
//
//	dagger call generate tool \
//	  --repo=github.com/example/widget --pkg=cmd/widget -y
//
//	dagger call generate tool --repo=github.com/example/widget \
//	  --pkg=. --install=npm --npm-package=widget -y
func (m *Generate) Tool(
	ctx context.Context,
	ws *dagger.Workspace,
	// Git repository of the CLI, e.g. "github.com/example/widget" or
	// "https://github.com/example/widget".
	repo string,
	// Main package of the CLI, relative to the repository root, e.g.
	// "cmd/widget", or "." with name set. The nearest go.mod at or above it is
	// the module it is built in, so replace directives are honored. An npm CLI
	// is built from no Go package: ".".
	pkg string,
	// Tag to pin; the newest release tag (SemVer, no prerelease) when unset.
	// +optional
	tag string,
	// Branch to pin in place of a tag, for a CLI that needs changes no release
	// has yet: the commit at its head, which the git pin transformer moves as
	// the branch moves. A branch is built from source, and excludes tag.
	// +optional
	branch string,
	// Directory of the CLI's project in this repository, e.g.
	// "modules/example/widget": its README and Transformers go there, and the
	// module in cmd/<name> below it.
	project string,
	// Binary and module name; the last element of pkg when unset, or for an
	// npm CLI, the name of its package less any @scope/. An npm CLI's binary is
	// named for its package whatever the module is named.
	// +optional
	name string,
	// What the CLI is, as a phrase after its name in the module's description,
	// e.g. "the widget CLI".
	// +optional
	about string,
	// Command-line framework the CLI uses: "cobra" or "kingpin", whose
	// subcommands become bindings, or "flag" for a CLI with none. When unset,
	// the one the CLI's own packages import, or "flag" when they import
	// neither. An npm CLI is a "flag" CLI.
	// +optional
	framework string,
	// How many verbs deep the bindings generator walks the CLI's subcommands.
	// +optional
	// +default=3
	depth int,
	// For a flag CLI that exits zero even when it has findings, such as a
	// formatter listing files: Check fails when the CLI prints anything.
	// +optional
	silentWhenClean bool,
	// The statuses a flag CLI exits with when it ran and found something, as
	// its own documentation gives them, such as [1]. Check takes any other
	// status but 0 to mean the CLI could not run.
	// +optional
	findingsExitCodes []int,
	// The https URL of the CLI's own documentation of findings-exit-codes,
	// required with them, so a reader can verify each.
	// +optional
	findingsExitCodesDocumentation string,
	// A flag CLI's default arguments, such as ["./..."], when it is called with
	// none.
	// +optional
	args []string,
	// For a flag CLI that reads Go code, such as a linter: it runs in the Go
	// toolchain, which it needs to load packages.
	// +optional
	goRuntime bool,
	// Packages the CLI runs with besides itself: Wolfi packages, such as git
	// for a CLI that reads a repository's history, or for an npm CLI, npm
	// packages, such as a rule its configuration loads. env.yaml pins each at
	// its latest version, beside the CLI, and the module installs every package
	// of its kind env.yaml pins, so one added there later is installed too.
	// +optional
	packages []string,
	// How the module installs the CLI: "auto", the first of "wolfi", "release"
	// and "source" that qualifies; one of those, which must qualify; or "npm",
	// from npm-package.
	// +optional
	// +default="auto"
	install string,
	// The npm package that publishes the CLI, for install "npm": an executable
	// of the same name, less any @scope/, is the CLI.
	// +optional
	npmPackage string,
	// Environment variables the CLI runs with, each KEY=VALUE, such as one that
	// turns off its check for a newer release.
	// +optional
	environment []string,
	// For a branch: the YAML file, relative to project, that the Transformer
	// moving the pin along the branch is written to when no hand-written YAML
	// file of the project holds a Transformer of its apiVersion and kind, such
	// as "transformers.yaml". Where one does, the Transformer is added to it.
	// +optional
	transformerFile string,
	// The Dagger types of flags whose type the CLI does not declare, or
	// declares wrong, each "[verbs ]--flag=Type[:ENV SOURCE]", Type one of
	// String, File, Directory or Secret, ENV the variable a Secret is set in,
	// and SOURCE the http(s) URL that documents it, such as "sign --key=Secret"
	// for a private key, which is mounted as a file. Read only for a Cobra CLI
	// so far.
	// +optional
	flagTypes []string,
) (*dagger.Changeset, error) {
	install, err := refInstall(tag, branch, install)
	if err != nil {
		return nil, err
	}

	err = npmInstall(tag, install, npmPackage)
	if err != nil {
		return nil, err
	}

	if install == installNpm && name == "" {
		name = tools.NpmBin(npmPackage)
	}

	t, err := tools.Describe(repo, pkg, name, project)
	if err != nil {
		return nil, err
	}

	t.About, t.Branch = about, branch
	t.Depth, t.SilentWhenClean, t.Args = depth, silentWhenClean, args
	t.FindingsExitCodes = findingsExitCodes
	t.FindingsExitCodesDocumentation = findingsExitCodesDocumentation

	flag := record.FlagCLI{
		SilentWhenClean: silentWhenClean,
		ExitCodes: record.ExitCodes{
			Findings: findingsExitCodes, Documentation: findingsExitCodesDocumentation,
		},
	}

	var typesErr error

	t.FlagTypes, typesErr = record.ParseFlagTypes(flagTypes)

	err = errors.Join(flag.Valid(), typesErr)
	if err != nil {
		return nil, err
	}

	err = withRuntime(t, goRuntime, packages, environment)
	if err != nil {
		return nil, err
	}

	target, err := sdk()
	if err != nil {
		return nil, err
	}

	t.Go, t.SDK = target.Go, target.Version

	base := declaration.Sources(ws)

	err = unclaimed(ctx, base, t)
	if err != nil {
		return nil, err
	}

	if install == installNpm {
		err = withNpm(ctx, t, framework, npmPackage, packages)
	} else {
		err = withGo(ctx, t, tag, branch, pkg, framework, install, packages, m.GitHubToken)
	}

	if err != nil {
		return nil, err
	}

	out, err := withRecord(base, t, tools.RecordOf(t, pkg, name, install != installAuto))
	if err != nil {
		return nil, err
	}

	if out, err = withBranchTransformer(ctx, out, t, transformerFile); err != nil {
		return nil, err
	}

	changes := out.Changes(base)
	if _, err = changes.Sync(ctx); err != nil {
		return nil, err
	}

	return changes, nil
}

// withGo fills in t for a Go CLI built from tag or branch of its repository at
// pkg, with the framework it reads its commands with, how it is installed, and
// the Wolfi packages it runs with. token authenticates its release lookup.
func withGo(
	ctx context.Context, t *tools.Tool, tag, branch, pkg, framework, install string,
	packages []string, token *dagger.Secret,
) error {
	var err error
	if t.Ref, t.Commit, t.Module, t.Pkg, err = resolve(ctx, t.Repo, tag, branch, pkg); err != nil {
		return err
	}

	err = withFramework(ctx, t, framework)
	if err != nil {
		return err
	}

	err = choose(ctx, t, install, token)
	if err != nil {
		return err
	}

	t.Runtime, err = runtimePins(ctx, packages, t.Apk, wolfiLatest)

	return err
}

// refInstall returns how a module built from tag or branch installs its CLI,
// given install: a branch is built from source, so it excludes a tag and an
// install form that takes a release.
func refInstall(tag, branch, install string) (string, error) {
	if branch == "" {
		return install, nil
	}

	if tag != "" {
		return "", errors.New("tag and branch are exclusive: a module is built from one ref")
	}

	if install != installAuto && install != installSource {
		return "", fmt.Errorf("install %s: a branch is built from source, "+
			"and the other forms install releases", install)
	}

	return installSource, nil
}

// withFramework sets t's framework, the one its CLI's packages import unless
// framework names one, and the generator that writes its bindings, which must
// read t's flags' types.
func withFramework(ctx context.Context, t *tools.Tool, framework string) error {
	var err error
	if framework == "" {
		if framework, err = discoverFramework(ctx, t); err != nil {
			return err
		}
	}

	if t.Generator, err = tools.FrameworkGenerator(framework, t.Depth, t.SilentWhenClean); err != nil {
		return err
	}

	t.Framework = framework

	return tools.FlagTypesRead(framework, t.FlagTypes)
}

// withDocument returns existing, a YAML stream, with document, the resource
// named name, added as its last document. It fails when existing already
// holds a resource of that name.
func withDocument(existing, name, document string) (string, error) {
	// Lenient: each document is a whole resource, of which this reads only the name.
	dec := yaml.NewDecoder(strings.NewReader(existing))

	for {
		var doc struct {
			Metadata struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
		}

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", err
		}

		if doc.Metadata.Name == name {
			return "", fmt.Errorf("a Transformer of %s is already declared", name)
		}
	}

	return strings.TrimRight(existing, "\n") + "\n---\n" + document, nil
}

// unclaimed fails when t's directory or module name is already taken.
func unclaimed(ctx context.Context, base *dagger.Directory, t *tools.Tool) error {
	exists, err := base.Exists(ctx, t.Dir)
	if err != nil {
		return fmt.Errorf("check %s: %w", t.Dir, err)
	}

	if exists {
		return fmt.Errorf("%s already exists", t.Dir)
	}
	// Only the names: a module may already import the new one's client, which
	// discover would reject until the module exists.
	names, err := manifest.Names(ctx, treedirectory.Tree{Directory: base})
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

// resolve returns the ref to pin, branch when set, else tag, else the newest
// release, the commit it names, and the module directory and main package of
// pkg at that commit.
func resolve(
	ctx context.Context, repoURL, tag, branch, pkg string,
) (pinned, commit, mod, mainPkg string, err error) {
	repo := core.Git(repoURL)

	if branch != "" {
		pinned = branch
		if commit, err = repo.Branch(branch).CommitSHA(ctx); err != nil {
			return "", "", "", "", fmt.Errorf("%s: branch %s: %w", repoURL, branch, err)
		}
	} else {
		pinned = tag
		if pinned == "" {
			if pinned, err = latest(ctx, repo); err != nil {
				return "", "", "", "", err
			}
		}

		if commit, err = repo.Tag(pinned).CommitSHA(ctx); err != nil {
			return "", "", "", "", fmt.Errorf("%s: tag %s: %w", repoURL, pinned, err)
		}
	}

	if mod, err = module(ctx, repo.Commit(commit).Tree(), pkg); err != nil {
		return "", "", "", "", err
	}

	mainPkg = "./" + strings.TrimPrefix(strings.TrimPrefix(path.Clean(pkg), mod), "/")
	if mainPkg == "./" {
		mainPkg = "."
	}

	return pinned, commit, mod, mainPkg, nil
}

// withRecord returns base with t's record r and its env.yaml, the pins of
// what it installs, in its module's directory: what Tool alone can write,
// since only it resolves them. Tools writes the rest of the module from
// the record.
func withRecord(
	base *dagger.Directory, t *tools.Tool, r *record.Record,
) (*dagger.Directory, error) {
	rec, err := record.Marshal(r)
	if err != nil {
		return nil, err
	}

	env, err := tools.Render("env.yaml.tmpl", t)
	if err != nil {
		return nil, err
	}

	return base.
		WithNewFile(path.Join(t.Dir, record.File), record.Header+rec).
		WithNewFile(path.Join(t.Dir, "env.yaml"), env), nil
}

// latest returns the newest release tag of repo: the highest SemVer tag with no
// prerelease.
func latest(ctx context.Context, repo *dagger.GitRepository) (string, error) {
	tags, err := repo.Tags(ctx, dagger.GitRepositoryTagsOpts{Patterns: []string{"refs/tags/v*"}})
	if err != nil {
		return "", fmt.Errorf("list tags: %w", err)
	}

	return newestRelease(tags)
}

// newestRelease returns the highest of tags that is a full SemVer release, vX.Y.Z
// with no prerelease or build metadata, so a floating alias such as v2 is never
// pinned. Tags may carry a refs/tags/ prefix.
func newestRelease(tags []string) (string, error) {
	var releases []string

	for _, tag := range tags {
		tag = strings.TrimPrefix(tag, "refs/tags/")
		// Canonical expands v2 to v2.0.0 and drops build metadata, so only a full
		// vX.Y.Z equals its canonical form.
		if semver.Canonical(tag) == tag && semver.Prerelease(tag) == "" {
			releases = append(releases, tag)
		}
	}

	if len(releases) == 0 {
		return "", errors.New("no release tags; pass --tag")
	}

	return slices.MaxFunc(releases, semver.Compare), nil
}

// module returns the directory of the nearest go.mod at or above pkg in source.
func module(ctx context.Context, source *dagger.Directory, pkg string) (string, error) {
	for dir := path.Clean(pkg); ; dir = path.Dir(dir) {
		found, err := source.Exists(ctx, path.Join(dir, goModFile))
		if err != nil {
			return "", fmt.Errorf("look for go.mod in %s: %w", dir, err)
		}

		if found {
			return dir, nil
		}

		if dir == "." {
			return "", fmt.Errorf("no go.mod at or above %s", pkg)
		}
	}
}

// sdk returns the go directive and dagger.io/dagger version of this module.
func sdk() (tools.SDK, error) {
	f, err := modfile.ParseLax(goModFile, goMod, nil)
	if err != nil {
		return tools.SDK{}, fmt.Errorf("parse go.mod: %w", err)
	}

	if f.Go == nil {
		return tools.SDK{}, errors.New("go.mod has no go directive")
	}

	for _, req := range f.Require {
		if req.Mod.Path == sdkModule {
			return tools.SDK{Go: f.Go.Version, Version: req.Mod.Version}, nil
		}
	}

	return tools.SDK{}, errors.New("go.mod does not require " + sdkModule)
}

// tidyIn returns how go mod tidy leaves the go.mod and go.sum of a new module in
// src, the workspace, as gomodule.WithGoMod writes them.
func tidyIn(src *dagger.Directory) tools.Tidy {
	return func(ctx context.Context, edits tree.Edits, dir, mod string) (tree.Edits, error) {
		cs, err := treedirectory.Edit(ctx, src, edits)
		if err != nil {
			return nil, err
		}

		base := cs.After()

		module, err := gomodule.WithGoMod(ctx, base, base.Directory(dir), dir, mod,
			func(source *dagger.Directory) *dagger.Changeset {
				return gotool.New(gotool.GolangOpts{Source: source}).
					WithWorkDir(dir).
					WithEnv("GOWORK", "off").
					Mod().
					Tidy().
					WithExec([]string{"-e"}).
					Changes()
			})
		if err != nil {
			return nil, err
		}

		return startOf(ctx, treedirectory.Tree{Directory: module}, dir)
	}
}

// startOf returns the edits that write the go.mod of module, the files of the
// module at dir, and its go.sum, or that remove one it does not need.
func startOf(ctx context.Context, module tree.Tree, dir string) (tree.Edits, error) {
	mod, err := module.Contents(ctx, goModFile)
	if err != nil {
		return nil, fmt.Errorf("tidy %s: %w", dir, err)
	}

	edits := tree.Edits{tree.Write(path.Join(dir, goModFile), mod)}

	exists, err := module.Exists(ctx, goSumFile)
	if err != nil {
		return nil, fmt.Errorf("tidy %s: %w", dir, err)
	}

	if !exists {
		return append(edits, tree.Remove(path.Join(dir, goSumFile))), nil
	}

	sums, err := module.Contents(ctx, goSumFile)
	if err != nil {
		return nil, fmt.Errorf("tidy %s: %w", dir, err)
	}

	return append(edits, tree.Write(path.Join(dir, goSumFile), sums)), nil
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
