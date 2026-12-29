// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	daggername "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// Tool is what the templates are rendered with.
type Tool struct {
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
	// Requires and Floors are a source build's least version of each Go module:
	// those it does not build without, and those that fix a vulnerability.
	Requires, Floors map[string]string
	Files            map[string]string // the files a source build writes first, by path
	Dir              string            // where the module goes in this repository
	// Project is the directory of the CLI's project in this repository,
	// which holds its README and Transformers, and the module at cmd/<name>.
	Project string
	Title   string // the README's title: the repository's path, e.g. "example/widget"
	Writer  string // the link from the project's README to this module's directory
	Go      string // go directive, e.g. "1.27.4"
	SDK     string // dagger.io/dagger version, e.g. "v1.0.0-beta.31"

	Framework string // "cobra", "kingpin", "kong" or "flag"
	Generator string // module that walks the CLI's subcommands; "" for "flag"
	Depth     int    // how many verbs deep Generator walks

	// FlagTypes set the Dagger type of each flag whose type the CLI does not
	// declare, or declares wrong, for its bindings.
	FlagTypes []record.FlagType

	// DockerConfig is whether the CLI logs in to registries with a Docker
	// configuration, so that the module takes one.
	DockerConfig bool

	SilentWhenClean bool // a "flag" CLI prints nothing when it has no findings
	// Harmless are the lines a CLI silent when clean prints on standard error
	// though it left nothing out.
	Harmless []record.HarmlessLine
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
	// Elsewhere is the build from source for a host Wolfi has no package for, or
	// nil when the module has none.
	Elsewhere *record.ElsewhereInstall

	// Platform is what a source build is for, e.g. "darwin/arm64", or the engine's
	// own when it is empty.
	Platform string
	// Variables are the string variables a source build sets, by import path and
	// name.
	Variables map[string]string

	Release string  // the GitHub repository of the release, e.g. "example/widget"
	Assets  []Asset // the pinned assets, linux/amd64 first

	Args      []string // a flag CLI's default arguments, such as ["./..."]
	GoRuntime bool     // a flag CLI that reads Go code runs in the Go toolchain

	Npm        string // the npm package, e.g. "prettier"
	NpmVersion string // its pinned version, e.g. "3.10.2"

	// The packages the CLI runs with besides itself: Wolfi packages, or npm
	// packages for an npm CLI.
	Runtime []Pin
}

// Pin is a package and the version pinned.go pins it at.
type Pin struct {
	Name    string // the package, e.g. "git"
	Version string // its version, e.g. "2.52.0-r0"
}

// The platforms a module pins a release's asset for, as an asset's name ends.
var (
	// ContainerPlatforms are those the engine runs a container of, so a release must
	// have an asset for each.
	ContainerPlatforms = []string{"linux-amd64", "linux-arm64"}
	// HostPlatforms are those only a host runs, each pinned when a release has an asset
	// for it.
	HostPlatforms = []string{"darwin-amd64", "darwin-arm64"}
)

// Asset is a release asset a module pins: tag@digest, and its file name.
type Asset struct {
	Value, Name string
}

// Describe derives the names of a tool module from its repository and package,
// and where it goes from its project's directory.
func Describe(repo, pkg, name, project string) (*Tool, error) {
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

	return &Tool{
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

// FrameworkGenerator returns the module that writes the bindings of a framework's
// CLIs, named for the framework, none for a flag CLI, and checks the options
// that depend on it.
func FrameworkGenerator(framework string, depth int, silentWhenClean bool) (string, error) {
	switch framework {
	case record.Flag:
		return "", nil
	case record.Cobra, record.Kingpin, record.Kong:
	default:
		return "", fmt.Errorf("framework %q: want %q, %q, %q or %q",
			framework, record.Cobra, record.Kingpin, record.Kong, record.Flag)
	}

	if silentWhenClean {
		return "", fmt.Errorf("silent-when-clean applies to %q CLIs only", record.Flag)
	}

	if depth < 1 {
		return "", fmt.Errorf("depth %d: want at least 1", depth)
	}

	return framework + "-generate", nil
}

// Raised returns the version t's build raises each Go module to: the later of
// what it requires and its floor.
func (t *Tool) Raised() map[string]string {
	source := record.SourceInstall{Requires: t.Requires, Floors: t.Floors}

	return source.Raised()
}

// elsewherePlatform is the platform a build for a host Wolfi has no package for is
// scanned on: one of the two that run macOS, for which Go builds the same packages.
const elsewherePlatform = "darwin/arm64"

// Builds reports whether t's module builds its CLI from source, on the engine's
// platform or on one Wolfi has no package for.
func (t *Tool) Builds() bool {
	return t.Install == record.InstallSource || t.Elsewhere != nil && t.Elsewhere.Commit != ""
}

// Built returns t as it is built from source: t itself, or, for a CLI from a Wolfi
// package, its build for a host Wolfi has no package for.
func (t *Tool) Built() *Tool {
	if t.Install != record.InstallWolfi || t.Elsewhere == nil {
		return t
	}

	built, e := *t, t.Elsewhere
	built.Install, built.Platform, built.Elsewhere = record.InstallSource, elsewherePlatform, nil
	built.Ref, built.Commit, built.Module, built.Pkg = e.Ref, e.Commit, e.Module, e.Main
	built.Variables, built.Requires, built.Floors = e.Variables, nil, e.Floors

	return &built
}

// Tag returns the tag of the release t's build from source records, or "" for one that
// records none: a build of the release a Wolfi package ships has the tag, as Wolfi's has.
func (t *Tool) Tag() string {
	if t.Platform == "" {
		return ""
	}

	return t.Ref
}

// ReleaseOf returns the GitHub repository of t's releases, owner/name.
func ReleaseOf(t *Tool) string {
	return strings.TrimPrefix(t.Repo, "https://github.com/")
}

// NpmBin returns the executable an npm CLI is: the name of its package less
// any @scope/.
func NpmBin(npmPackage string) string {
	return path.Base(npmPackage)
}
