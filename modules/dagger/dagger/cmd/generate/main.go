// Package main is a Dagger module that writes Dagger modules. Tool turns a
// Go CLI into a tool module of this repository, installed the best way it
// can find: from a Wolfi package, from a signed GitHub release, or built from a
// pinned tag of its own repository, with a generator for its subcommand bindings.
// It also turns a CLI published as an npm package into one, installed by npm.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	record "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/cli"
	daggername "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
	"go.yaml.in/yaml/v3"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"dagger.io/dagger/core"

	"dagger/dagger-generate/internal/dagger"
	gotool "dagger/dagger-generate/internal/dagger/clients/golang"
)

// Command-line frameworks Tool writes modules for: two whose subcommands it
// walks, and plain flag-based CLIs, which have none.
const (
	frameworkCobra   = record.Cobra
	frameworkKingpin = record.Kingpin
	frameworkFlag    = record.Flag
)

//go:embed templates
var templates embed.FS

// goMod is this module's own go.mod. A generated module gets the same go
// directive and dagger.io/dagger version, so it matches the SDK that generated it.
//
//go:embed go.mod
var goMod []byte

// sdkModule is the module path of the Dagger Go SDK.
const sdkModule = "dagger.io/dagger"

// goModFile is the name of a Go module's manifest.
const goModFile = "go.mod"

// workspaceModule is the module of the engine, whose packages a written module
// declares its files and runs its CLI with.
const workspaceModule = "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg"

// wolfiModule is the module of the library a module reads its Wolfi package
// pins with.
const wolfiModule = "github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg"

// tmpl holds every file template, by name, such as "main.go.tmpl".
var tmpl = template.Must(template.New("").Funcs(template.FuncMap{
	// toJSON renders a value as JSON, the form of a list's +default.
	"toJSON": func(v any) (string, error) {
		b, err := json.Marshal(v)

		return string(b), err
	},
	"base": path.Base,
	// comment writes text as a Go comment, wrapped at commentWidth.
	"comment": comment,
	// The setters a module's env.yaml pins its CLI by, and the key of each.
	"wolfiSetter":     wolfios.Setter,
	"assetSetter":     assetSetter,
	"sourceSetter":    sourceSetter,
	"npmSetter":       record.NpmSetter,
	"key":             khrespins.Key,
	"workspaceModule": func() string { return workspaceModule },
	"wolfiModule":     func() string { return wolfiModule },
}).ParseFS(templates, "templates/*.tmpl"))

// DaggerGenerate writes Dagger modules for this repository.
type DaggerGenerate struct {
	// +private
	GitHubToken *dagger.Secret
}

// New takes the token the release lookups send to GitHub.
func New(
	// GitHub token for GitHub's API, which limits unauthenticated reads to 60 an
	// hour; Tool and Installs need it when they look up a release.
	// +optional
	githubToken *dagger.Secret,
) *DaggerGenerate {
	return &DaggerGenerate{GitHubToken: githubToken}
}

// tool is what the templates are rendered with.
type tool struct {
	Name   string            // module name, and the binary's unless npm names it, e.g. "widget"
	Type   string            // Go type of the module, e.g. "Widget"
	Bin    string            // the CLI binary, e.g. "widget"
	About  string            // what the CLI is, after its name, e.g. "the widget CLI"
	Env    map[string]string // environment the CLI runs with
	Repo   string            // git URL, e.g. "https://github.com/example/widget"
	Ref    string            // the pinned ref: a tag, e.g. "v1.11.5", or Branch
	Branch string            // the pinned branch, e.g. "main", when the ref is one
	Commit string            // the commit Ref names, which a source build checks out
	Module string            // directory of the go.mod the CLI belongs to, e.g. "."
	Pkg    string            // main package relative to Module, e.g. "./cmd/widget"
	Floors map[string]string // a source build's least version of each Go module
	Files  map[string]string // the files a source build writes first, by path
	Dir    string            // where the module goes in this repository
	// Project is the directory of the CLI's project in this repository,
	// which holds its README and Transformers, and the module at cmd/<name>.
	Project string
	Title   string // the README's title: the repository's path, e.g. "example/widget"
	Writer  string // the link from the project's README to this module's directory
	Go      string // go directive, e.g. "1.27.4"
	SDK     string // dagger.io/dagger version, e.g. "v1.0.0-beta.31"

	Framework string // "cobra", "kingpin" or "flag"
	Generator string // module that walks the CLI's subcommands; "" for "flag"
	Depth     int    // how many verbs deep Generator walks

	SilentWhenClean bool // a "flag" CLI prints nothing when it has no findings
	// FindingsExitCodes are the statuses a "flag" CLI exits with when it found
	// something, such as [1]; any other but 0 means it could not run.
	FindingsExitCodes []int
	// FindingsExitCodesDocumentation is the URL of the CLI's documentation of
	// FindingsExitCodes.
	FindingsExitCodesDocumentation string

	Install string // "wolfi", "release", "source" or "npm"

	Apk        string // the Wolfi package, e.g. "widget-3"
	ApkVersion string // its pinned version, e.g. "3.1.6-r0"
	BinPath    string // where it installs the CLI, e.g. "/usr/bin/widget"

	Release string  // the GitHub repository of the release, e.g. "example/widget"
	Assets  []asset // the pinned assets, for linux/amd64 and arm64

	Args      []string // a flag CLI's default arguments, such as ["./..."]
	GoRuntime bool     // a flag CLI that reads Go code runs in the Go toolchain

	Npm        string // the npm package, e.g. "prettier"
	NpmVersion string // its pinned version, e.g. "3.10.2"

	// The packages the CLI runs with besides itself: Wolfi packages, or npm
	// packages for an npm CLI.
	Runtime []pin
}

// pin is a package and the version env.yaml pins it at.
type pin struct {
	Name    string // the package, e.g. "git"
	Version string // its version, e.g. "2.52.0-r0"
}

// Tool starts a tool module for a CLI: it writes the module's
// tool.yaml, what it was asked for and what it found, and its env.yaml,
// the versions it resolved. The rest follows from those two:
// dagger-generate/tools writes the module from its record,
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
//	dagger call dagger-generate tool \
//	  --repo=github.com/example/widget --pkg=cmd/widget -y
//
//	dagger call dagger-generate tool --repo=github.com/example/widget \
//	  --pkg=. --install=npm --npm-package=widget -y
func (m *DaggerGenerate) Tool(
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
		name = npmBin(npmPackage)
	}

	t, err := describe(repo, pkg, name, project)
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

	err = flag.Valid()
	if err != nil {
		return nil, err
	}

	err = withRuntime(t, goRuntime, packages, environment)
	if err != nil {
		return nil, err
	}

	if t.Go, t.SDK, err = sdk(); err != nil {
		return nil, err
	}

	base := workspace.Sources(ws)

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

	out, err := withRecord(base, t, recordOf(t, pkg, name, install != installAuto))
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
	ctx context.Context, t *tool, tag, branch, pkg, framework, install string,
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
// framework names one, and the generator that writes its bindings.
func withFramework(ctx context.Context, t *tool, framework string) error {
	var err error
	if framework == "" {
		if framework, err = discoverFramework(ctx, t); err != nil {
			return err
		}
	}

	if t.Generator, err = frameworkGenerator(framework, t.Depth, t.SilentWhenClean); err != nil {
		return err
	}

	t.Framework = framework

	return nil
}

// withReadme returns src with a README in t's project directory, when it has
// none: what the tool is, where it comes from, and how the module installs it,
// with the markers of its generated sections. A project that already has a
// README keeps it.
func withReadme(
	ctx context.Context, src *dagger.Directory, t *tool,
) (*dagger.Directory, error) {
	readme := path.Join(t.Project, "README.md")

	exists, err := src.Exists(ctx, readme)
	if err != nil || exists {
		return src, err
	}

	own, err := declaration.DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	if t.Writer, err = filepath.Rel(t.Project, own); err != nil {
		return nil, err
	}

	contents, err := render("README.md.tmpl", t)
	if err != nil {
		return nil, err
	}

	return src.WithNewFile(readme, contents), nil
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
func unclaimed(ctx context.Context, base *dagger.Directory, t *tool) error {
	exists, err := base.Exists(ctx, t.Dir)
	if err != nil {
		return fmt.Errorf("check %s: %w", t.Dir, err)
	}

	if exists {
		return fmt.Errorf("%s already exists", t.Dir)
	}
	// Only the names: a module may already import the new one's client, which
	// discover would reject until the module exists.
	names := map[string]string{}
	if _, err := moduleNames(ctx, base, names); err != nil {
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
func withRecord(base *dagger.Directory, t *tool, r *record.Record) (*dagger.Directory, error) {
	rec, err := record.Marshal(r)
	if err != nil {
		return nil, err
	}

	env, err := render("env.yaml.tmpl", t)
	if err != nil {
		return nil, err
	}

	return base.
		WithNewFile(path.Join(t.Dir, record.File), record.Header+rec).
		WithNewFile(path.Join(t.Dir, "env.yaml"), env), nil
}

// frameworkGenerator returns the module that writes the bindings of a framework's
// CLIs, named for the framework, none for a flag CLI, and checks the options
// that depend on it.
func frameworkGenerator(framework string, depth int, silentWhenClean bool) (string, error) {
	switch framework {
	case frameworkFlag:
		return "", nil
	case frameworkCobra, frameworkKingpin:
	default:
		return "", fmt.Errorf("framework %q: want %q, %q or %q",
			framework, frameworkCobra, frameworkKingpin, frameworkFlag)
	}

	if silentWhenClean {
		return "", fmt.Errorf("silent-when-clean applies to %q CLIs only", frameworkFlag)
	}

	if depth < 1 {
		return "", fmt.Errorf("depth %d: want at least 1", depth)
	}

	return framework + "-generate", nil
}

// describe derives the names of a tool module from its repository and package,
// and where it goes from its project's directory.
func describe(repo, pkg, name, project string) (*tool, error) {
	raw := repo
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("repo %q: %w", repo, err)
	}

	repoPath := strings.Trim(strings.TrimSuffix(u.Path, ".git"), "/")
	if u.Host == "" || strings.Count(repoPath, "/") < 1 {
		return nil, fmt.Errorf("repo %q: want host/owner/name", repo)
	}

	pkg = path.Clean(pkg)
	if path.IsAbs(pkg) || pkg == ".." || strings.HasPrefix(pkg, "../") {
		return nil, fmt.Errorf("pkg %q: want a path inside the repository, e.g. cmd/tool", pkg)
	}

	if name == "" {
		if pkg == "." {
			return nil, errors.New("pkg is the repository root: set name")
		}

		name = path.Base(pkg)
	}

	if !validName.MatchString(name) {
		return nil, fmt.Errorf("name %q: want lower-case letters, digits and dashes", name)
	}

	project = path.Clean(project)
	if project == "." || path.IsAbs(project) || project == ".." || strings.HasPrefix(project, "../") {
		return nil, fmt.Errorf(
			"project %q: want a directory inside the repository, e.g. modules/example/widget", project)
	}

	return &tool{
		Name: name,
		Type: daggername.MainObject(name),
		Bin:  name,
		Repo: "https://" + u.Host + "/" + repoPath,
		Dir:  path.Join(project, "cmd", name),

		Project: project,
		Title:   repoPath,
	}, nil
}

// validName matches a module name that is also a usable binary name.
var validName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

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

// module returns the directory of the nearest go.mod at or above pkg in tree.
func module(ctx context.Context, tree *dagger.Directory, pkg string) (string, error) {
	for dir := path.Clean(pkg); ; dir = path.Dir(dir) {
		found, err := tree.Exists(ctx, path.Join(dir, goModFile))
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
func sdk() (goVersion, sdkVersion string, err error) {
	f, err := modfile.ParseLax(goModFile, goMod, nil)
	if err != nil {
		return "", "", fmt.Errorf("parse go.mod: %w", err)
	}

	if f.Go == nil {
		return "", "", errors.New("go.mod has no go directive")
	}

	for _, req := range f.Require {
		if req.Mod.Path == sdkModule {
			return f.Go.Version, req.Mod.Version, nil
		}
	}

	return "", "", errors.New("go.mod does not require " + sdkModule)
}

// withModule adds go.mod and go.sum to dir, the files of t's module, from the
// go.mod its template renders, as withGoMod writes them.
func withModule(
	ctx context.Context, base, dir *dagger.Directory, t *tool,
) (*dagger.Directory, error) {
	mod, err := render("go.mod.tmpl", t)
	if err != nil {
		return nil, err
	}

	return withGoMod(ctx, base, dir, t.Dir, mod)
}

// withGoMod adds go.mod and go.sum to dir, the files of the module at directory at in
// base, starting from mod. go mod tidy -e records the dependencies of the
// hand-written files and tolerates the SDK packages that `dagger generate
// --generator=go-sdk/generate` adds later. It runs in the module's place in the
// workspace base, outside any go.work, as Dagger builds it, so the workspace
// modules its go.mod replaces with a directory are there. withReplaces writes
// its replaces, from what it requires before tidying and again after.
func withGoMod(
	ctx context.Context, base, dir *dagger.Directory, at, mod string,
) (*dagger.Directory, error) {
	mods, err := gomodule.GoModContents(ctx, base)
	if err != nil {
		return nil, err
	}

	if mod, err = withReplaces(mods, at, mod); err != nil {
		return nil, err
	}

	source := base.WithDirectory(at, dir.WithNewFile(goModFile, mod))

	tidied := source.WithChanges(gotool.New(gotool.GolangOpts{Source: source}).
		WithWorkDir(at).
		WithEnv("GOWORK", "off").
		Mod().
		Tidy().
		WithExec([]string{"-e"}).
		Changes()).
		Directory(at)
	if mod, err = tidied.File(goModFile).Contents(ctx); err != nil {
		return nil, fmt.Errorf("tidy %s: %w", at, err)
	}

	if mod, err = withReplaces(mods, at, mod); err != nil {
		return nil, err
	}

	return dir.
		WithNewFile(goModFile, mod).
		WithFile("go.sum", tidied.File("go.sum")), nil
}

// withReplaces returns mod, the go.mod of the module in dir, with the
// workspace replaces of what it requires among mods, the workspace's other
// go.mod files by their directories.
func withReplaces(mods map[string]string, dir, mod string) (string, error) {
	mods[dir] = mod

	replaces, err := gomodule.ReplacesFor(dir, mods)
	if err != nil {
		return "", err
	}

	return gomodule.WithReplaces(mod, replaces), nil
}

// render executes the named template with data, formatting Go source with
// gofmt.
func render(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}

	if !strings.HasSuffix(name, ".go.tmpl") {
		return buf.String(), nil
	}

	src, err := format.Source(buf.Bytes())
	if err != nil {
		return "", fmt.Errorf("gofmt %s: %w", name, err)
	}

	if err := generated(name, src); err != nil {
		return "", err
	}

	return string(src), nil
}

// commentWidth is where comment wraps a line, as the workspace's hand-written
// comments wrap.
const commentWidth = 80

// comment returns text as // lines no wider than commentWidth, but for a word
// longer than the line.
func comment(text string) string {
	var b, line strings.Builder
	for word := range strings.FieldsSeq(text) {
		if line.Len() > 0 && len("// ")+line.Len()+1+len(word) > commentWidth {
			b.WriteString("// " + line.String() + "\n")
			line.Reset()
		}

		if line.Len() > 0 {
			line.WriteByte(' ')
		}

		line.WriteString(word)
	}

	b.WriteString("// " + line.String())

	return b.String()
}

// withRuntime sets what t runs in: the Go toolchain when goRuntime is set,
// which takes no packages, and the environment env, a list of KEY=VALUE.
func withRuntime(t *tool, goRuntime bool, packages, env []string) error {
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
