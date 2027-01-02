// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package cli reads and writes the record a tool module is written from, its
// tool.yaml, and says which command-line framework a CLI reads its commands
// with. The tool generators write a module from its record, which keeps what
// they resolved, so that whether it still holds at the version pinned.go pins
// can be checked again.
package cli

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/semver"
)

// File is the name of the record in a tool module's directory.
const File = "tool.yaml"

// Header heads a record.
const Header = headerStart + "\n" +
	"# to write it again whenever its templates change.\n"

// headerStart is the line of Header that says what wrote a record.
const headerStart = "# How generate tool wrote this module, for generate/tools"

// Ways a tool module installs its CLI.
const (
	InstallWolfi   = "wolfi"
	InstallRelease = "release"
	InstallSource  = "source"
	InstallNpm     = "npm"
)

// Record is how a tool module was written: generate tool's
// arguments, and what it resolved from them that only the network can say
// again. It nests as the domain does: the CLI, the framework it reads its
// commands with, and how the module installs it, each of the last two one form
// of several, with the fields only that form has.
type Record struct {
	// CLI is the command the module wraps.
	CLI CLI `yaml:"cli"`
	// Framework is how the CLI reads its commands.
	Framework Framework `yaml:"framework"`
	// Install is how the module gets the CLI.
	Install Install `yaml:"install"`
}

// CLI is the command a module wraps: its repository, the package of its main,
// the module's name where it is not the package's, what the CLI is, the
// environment it runs with, the files a build of it from source writes, the
// types of the flags whose types it does not declare, and whether it reads
// Docker's configuration.
type CLI struct {
	Repo  string            `yaml:"repo"`
	Pkg   string            `yaml:"pkg"`
	Name  string            `yaml:"name,omitempty"`
	About string            `yaml:"about,omitempty"`
	Env   map[string]string `yaml:"env,omitempty"`
	// Files writes each file, by its path from the repository's root, before
	// a build from source: what the project's own build writes for its code
	// to embed, such as its version. Their contents are expanded by
	// SourceFile. They belong to the CLI, not to a form, so they stay while
	// it installs from a release, for when it is built from source again.
	Files map[string]string `yaml:"files,omitempty"`
	// Flags set the Dagger type of each flag whose type what the CLI declares
	// does not say, or says wrong, for its bindings.
	Flags []FlagType `yaml:"flags,omitempty"`
	// DockerConfig is whether it logs in to registries as Docker does, with the
	// config.json in the directory DOCKER_CONFIG names, so that its module takes
	// one as a secret.
	DockerConfig bool `yaml:"dockerConfig,omitempty"`
}

// Framework is the framework a CLI reads its commands with: exactly one of its
// fields is set.
type Framework struct {
	Cobra   *Subcommands `yaml:"cobra,omitempty"`
	Kingpin *Subcommands `yaml:"kingpin,omitempty"`
	Kong    *Subcommands `yaml:"kong,omitempty"`
	Flag    *FlagCLI     `yaml:"flag,omitempty"`
}

// Subcommands is a CLI with a tree of commands, which the module binds to the
// depth it reads.
type Subcommands struct {
	Depth int `yaml:"depth"`
}

// FlagCLI is a CLI with flags and no subcommands.
type FlagCLI struct {
	// Args are the arguments it runs with when given none.
	Args []string `yaml:"args,omitempty"`
	// GoRuntime is whether it reads Go code, so runs in the Go toolchain.
	GoRuntime bool `yaml:"goRuntime,omitempty"`
	// SilentWhenClean is whether it prints nothing when it has no findings.
	SilentWhenClean bool `yaml:"silentWhenClean,omitempty"`
	// Harmless are the lines a CLI silent when clean prints on standard error
	// though it left nothing out. With any other line there, and no findings, it
	// could not run.
	Harmless []HarmlessLine `yaml:"harmless,omitempty"`
	// ExitCodes are the statuses it exits with, by outcome, as its own
	// documentation gives them.
	ExitCodes ExitCodes `yaml:"exitCodes,omitempty"`
}

// ExitCodes are a flag CLI's exit statuses, by the outcome each means. A
// status no outcome lists, other than 0, means it could not run: exit
// semantics cannot be discovered, so a status is never guessed to be a
// finding.
type ExitCodes struct {
	// Findings are the statuses it exits with when it ran and found
	// something, such as 1.
	Findings []int `yaml:"findings,omitempty"`
	// Documentation is the URL of the CLI's own documentation of its
	// statuses, so a reader can verify each one.
	Documentation string `yaml:"documentation,omitempty"`
}

// Valid fails unless f's statuses can be told apart and checked: each
// findings status is a status a process can exit with other than 0, which
// means clean, listed once, and only for a CLI that does not exit 0 whatever
// it finds; statuses cite the CLI's documentation of them by an https URL, and
// only statuses do; and only a CLI silent when clean lists harmless lines, each
// with its reason.
func (f *FlagCLI) Valid() error {
	if f.SilentWhenClean && len(f.ExitCodes.Findings) > 0 {
		return errors.New("a CLI silent when clean exits 0 with findings, so it lists no findings status")
	}

	if err := f.harmless(); err != nil {
		return err
	}

	if err := f.ExitCodes.cited(); err != nil {
		return err
	}

	seen := map[int]bool{}
	for _, code := range f.ExitCodes.Findings {
		if code < 1 || code > maxExitCode || seen[code] {
			return fmt.Errorf("findings status %d: want each once, from 1 to %d", code, maxExitCode)
		}

		seen[code] = true
	}

	return nil
}

// harmless fails unless f's harmless lines are valid, and it is silent when clean
// if it lists any: any other CLI says by its exit status whether it could run.
func (f *FlagCLI) harmless() error {
	if len(f.Harmless) > 0 && !f.SilentWhenClean {
		return errors.New("only a CLI silent when clean lists harmless lines")
	}

	for i := range f.Harmless {
		if err := f.Harmless[i].valid(); err != nil {
			return err
		}
	}

	return nil
}

// cited fails unless e cites an https URL exactly when it lists statuses.
func (e *ExitCodes) cited() error {
	switch {
	case len(e.Findings) == 0 && e.Documentation != "":
		return errors.New("exit codes cite documentation but list no status")
	case len(e.Findings) == 0:
		return nil
	case e.Documentation == "":
		return errors.New("exit codes list statuses but cite no documentation of them")
	}

	u, err := url.Parse(e.Documentation)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("exit codes cite %q: want an https URL", e.Documentation)
	}

	return nil
}

// maxExitCode is the greatest status a process can exit with on POSIX.
const maxExitCode = 255

// Install is how the module gets the CLI: exactly one of its forms is set,
// and Named says whether it was asked for by name.
type Install struct {
	Wolfi   *WolfiInstall  `yaml:"wolfi,omitempty"`
	Release *struct{}      `yaml:"release,omitempty"`
	Source  *SourceInstall `yaml:"source,omitempty"`
	Npm     *NpmInstall    `yaml:"npm,omitempty"`
	// Named is whether generate tool was asked for the form by
	// name, rather than choosing the first that qualifies, so that the form
	// is never chosen again.
	Named bool `yaml:"named,omitempty"`
}

// WolfiInstall is a CLI from a Wolfi package: the package, and where it puts
// the CLI.
type WolfiInstall struct {
	Apk     string `yaml:"apk"`
	BinPath string `yaml:"binPath"`
	// Elsewhere is the build from source for a host Wolfi has no package for,
	// such as one that runs macOS, which generate/installs writes.
	Elsewhere *ElsewhereInstall `yaml:"elsewhere,omitempty"`
}

// ElsewhereInstall is the build from source of the release a Wolfi package
// ships. The package's pin is the one that moves, so Ref and Commit are no pin of
// their own: generate/installs writes both for the package pinned.go pins.
type ElsewhereInstall struct {
	// Ref is the tag of the release the package ships.
	Ref string `yaml:"ref"`
	// Commit is the commit Wolfi built the package from, which Ref names.
	Commit string `yaml:"commit"`
	// Module is the directory of the go.mod the CLI is built in, and Main its
	// main package relative to that.
	Module string `yaml:"module"`
	Main   string `yaml:"main"`
	// Variables are the string variables Wolfi's build of the package sets to the
	// release, its commit or a date, each by its import path and name: what a CLI
	// that does not print the version Go recorded prints.
	Variables map[string]string `yaml:"variables,omitempty"`
	// Floors are as SourceInstall's.
	Floors map[string]string `yaml:"floors,omitempty"`
}

// SourceInstall is a CLI built from source: the directory of the go.mod it is
// built in, its main package relative to that, and the branch it is built
// from, when it is built from a branch's head rather than a tag.
type SourceInstall struct {
	Module string `yaml:"module"`
	Main   string `yaml:"main"`
	Branch string `yaml:"branch,omitempty"`
	// Requires raises Go modules as Floors does, and is a field of its own
	// because the two are written and dropped for different reasons. A person
	// writes an entry here because the source does not build with the version
	// its go.mod requires, which no scan can tell; generate/installs writes
	// Floors, all of them again each time, because a vulnerability needs one.
	// It drops an entry here only once the pinned source requires that
	// version or a later one itself.
	Requires map[string]string `yaml:"requires,omitempty"`
	// Floors raises each Go module the build requires, by its path, to at
	// least the version given, as go get does: the release that fixes each
	// known vulnerability the release binary reaches, as generate/installs
	// writes them when it chooses a build from source for that reason.
	Floors map[string]string `yaml:"floors,omitempty"`
}

// Raised returns the version the build raises each Go module to: the later of
// what s requires and its floor.
func (s *SourceInstall) Raised() map[string]string {
	raised := map[string]string{}
	maps.Copy(raised, s.Requires)

	for module, version := range s.Floors {
		if semver.Compare(version, raised[module]) > 0 {
			raised[module] = version
		}
	}

	return raised
}

// NpmInstall is a CLI published as an npm package: the package, whose
// executable of the same name, less any @scope/, is the CLI. The other npm
// packages the CLI runs with, such as a rule its configuration loads, are not
// recorded: pinned.go pins them beside it, and the module installs every npm
// package pinned.go pins, so one added there later is installed too.
type NpmInstall struct {
	Package string `yaml:"package"`
}

// Name returns the framework f sets, and fails unless it sets exactly one.
func (f *Framework) Name() (string, error) {
	var set []string
	if f.Cobra != nil {
		set = append(set, Cobra)
	}

	if f.Kingpin != nil {
		set = append(set, Kingpin)
	}

	if f.Kong != nil {
		set = append(set, Kong)
	}

	if f.Flag != nil {
		set = append(set, Flag)
	}

	if len(set) != 1 {
		return "", fmt.Errorf("framework sets %v: want one of %q, %q, %q or %q",
			set, Cobra, Kingpin, Kong, Flag)
	}

	return set[0], nil
}

// Name returns the install form i sets, and fails unless it sets exactly one.
func (i *Install) Name() (string, error) {
	var set []string
	if i.Wolfi != nil {
		set = append(set, InstallWolfi)
	}

	if i.Release != nil {
		set = append(set, InstallRelease)
	}

	if i.Source != nil {
		set = append(set, InstallSource)
	}

	if i.Npm != nil {
		set = append(set, InstallNpm)
	}

	if len(set) != 1 {
		return "", fmt.Errorf("install sets %v: want one of %q, %q, %q or %q",
			set, InstallWolfi, InstallRelease, InstallSource, InstallNpm)
	}

	return set[0], nil
}

// Chosen reports whether i's form was chosen among the forms that qualify,
// so that it may be chosen again when they change: every install of a Go CLI
// whose form was not asked for by name, but a build from a branch, which no
// release replaces. An npm CLI's form is only ever asked for by name.
func (i *Install) Chosen() bool {
	return !i.Named && i.Npm == nil && (i.Source == nil || i.Source.Branch == "")
}

// Parse parses a record. A field it does not know is an error, so a record in
// another shape fails rather than reading as empty.
func Parse(contents string) (*Record, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))
	dec.KnownFields(true)

	var r Record
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("read the record: %w", err)
	}

	return &r, nil
}

// Marshal returns r as YAML in the workspace's style: two spaces deep, with a
// sequence at its parent key's indentation.
func Marshal(r *Record) (string, error) {
	var b strings.Builder

	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	enc.CompactSeqIndent()

	if err := enc.Encode(r); err != nil {
		return "", fmt.Errorf("write the record: %w", err)
	}

	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("write the record: %w", err)
	}

	return b.String(), nil
}
