// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"dagger.io/dagger/core"

	clirelease "github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/build"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
	vulnvalidate "dagger/generate/internal/dagger/clients/vuln-validate"
	"dagger/generate/tools"
)

// envFile is a tool module's pins, beside its record.
const envFile = "env.yaml"

// wolfiLockFile is the lock of the Wolfi packages a tool module pins, beside
// its pins.
const wolfiLockFile = "apk.lock.json"

// builtFromSource heads the comment above a source pin that says why the CLI
// is built from source, which docs/gaps.md is generated from.
const builtFromSource = "# Built from source: "

// stdlib is the module govulncheck names Go's standard library by.
const stdlib = "stdlib"

// installsFiles is what Installs reads and writes, beside each record: the
// install form the record holds, and which pins env.yaml holds for it, not the
// value of a pin it keeps. It reads the network: Wolfi, GitHub's releases and
// the vulnerability database.
var installsFiles = declaration.Files{
	Outputs: []declaration.Output{
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{record.File}, Part: declaration.Field("install"),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{envFile}, Part: khrespins.PinLines(),
		},
	},
	Network: true,
}

// Installs chooses again how each tool module installs its CLI.
//
// Tool chooses a module's form once, when it writes it: the first that
// qualifies of a Wolfi package of the pinned release, a signed GitHub release
// asset, and a build from source. What qualifies changes: Wolfi packages a
// release, a project starts signing, or a prebuilt binary turns out to reach
// a known vulnerability. So Installs chooses again, at the release env.yaml
// pins, for each module whose form was chosen rather than asked for by name,
// and adds a test: a Wolfi package or release asset whose binary reaches a
// vulnerability that a tagged release fixes does not qualify, as
// vuln-validate's fixes finds them. The module then builds from source, and
// env.yaml says why above its pin. A form is judged at the pinned release, not
// at a later one: a pin waits for the release-age floor, and until it moves, a
// later release changes nothing about the one the module installs. Once the
// prebuilt form qualifies again it comes first, so the module goes back to it,
// and the floors and the reason go with the source pin.
//
// A build from source is held to the same test, and passes it by its floors:
// Installs scans the binary, and raises each module its findings name to the
// version that fixes it, as the record's floors. It scans every build from
// source, so a CLI with no prebuilt binary gets floors too, and one whose build
// was asked for by name or follows a branch, which keeps its form. A module the
// record says the build requires stays raised to that version until the pinned
// source requires it itself; Installs then drops it, and says so.
//
// It writes the record's install form, which Tools writes the module from, and
// the CLI's pins in env.yaml, which the pin transformers keep current from then
// on.
// +generate
func (m *Generate) Installs(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, installsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, installsFiles)
	if err != nil {
		return nil, err
	}

	files, err := src.Glob(ctx, "**/"+record.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", record.File, err)
	}

	slices.Sort(files)

	out := src
	for _, file := range files {
		if out, err = reinstall(ctx, out, file, m.GitHubToken); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	return out.Changes(src), nil
}

// pinnedTool returns the tool r, the record at file in src, describes, at the
// release the env.yaml beside it pins, and that file's contents.
func pinnedTool(
	ctx context.Context, src *dagger.Directory, r *record.Record, file string,
) (*tools.Tool, string, error) {
	target, err := sdk()
	if err != nil {
		return nil, "", err
	}

	t, err := tools.FromRecord(r, tools.RecordProject(file), target)
	if err != nil {
		return nil, "", err
	}

	envPath := path.Join(path.Dir(file), envFile)

	env, err := src.File(envPath).Contents(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", envPath, err)
	}

	return t, env, readPin(t, env)
}

// SourceBinary returns the CLI of the tool module at module in source, which its
// record builds from source, with its symbol table: the binary Installs scans
// to choose the record's floors, for a check to scan again. The one the module
// installs is the same but for the symbols, without which govulncheck reports
// vulnerabilities a binary does not reach.
func (*Generate) SourceBinary(
	ctx context.Context,
	// The workspace's files, of which it reads the module's tool.yaml and
	// env.yaml.
	source *dagger.Directory,
	// The tool module's directory in source.
	module string,
) (*dagger.File, error) {
	file := path.Join(module, record.File)

	r, err := tools.ReadRecord(ctx, treedirectory.Tree{Directory: source}, file)
	if err != nil {
		return nil, err
	}

	if r.Install.Source == nil {
		return nil, fmt.Errorf("%s does not build its CLI from source", file)
	}

	t, _, err := pinnedTool(ctx, source, r, file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return sourceBinary(t, true), nil
}

// InstalledBinary returns the CLI of the tool module at module in source, as the
// module installs it from a Wolfi package or a build from source: the binary its
// container runs, for a check to compare with another way of installing it.
func (*Generate) InstalledBinary(
	ctx context.Context,
	// The workspace's files, of which it reads the module's tool.yaml, its
	// env.yaml and, for a Wolfi package, its apk.lock.json.
	source *dagger.Directory,
	// The tool module's directory in source.
	module string,
) (*dagger.File, error) {
	file := path.Join(module, record.File)

	r, err := tools.ReadRecord(ctx, treedirectory.Tree{Directory: source}, file)
	if err != nil {
		return nil, err
	}

	form, err := r.Install.Name()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if form != installWolfi && form != installSource {
		return nil, fmt.Errorf("%s installs its CLI from neither a Wolfi package nor source", file)
	}

	t, _, err := pinnedTool(ctx, source, r, file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if form == installSource {
		return sourceBinary(t, false), nil
	}

	return wolfiBinary(t, source.File(path.Join(module, wolfiLockFile))), nil
}

// reinstall returns src with the tool module recorded at file installing its CLI
// the way rechoose finds, when its form was chosen, and a build from source that
// was not chosen with the floors raiseSource finds. token authenticates the release
// lookup.
func reinstall(
	ctx context.Context, src *dagger.Directory, file string, token *dagger.Secret,
) (*dagger.Directory, error) {
	r, err := tools.ReadRecord(ctx, treedirectory.Tree{Directory: src}, file)
	if err != nil || (!r.Install.Chosen() && r.Install.Source == nil) {
		return src, err
	}

	was, env, err := pinnedTool(ctx, src, r, file)
	if err != nil {
		return nil, err
	}

	now, newEnv, err := installedNow(ctx, r, was, env, pinnedForms(was, token))
	if err != nil {
		return nil, err
	}

	if now.Install == installSource {
		_, _ = fmt.Fprint(os.Stderr, caughtUp(file, was, now))
	}

	installed := tools.RecordOf(now, r.CLI.Pkg, r.CLI.Name, r.Install.Named).Install

	if !sameInstall(&r.Install, &installed) {
		r.Install = installed

		rec, err := record.Marshal(r)
		if err != nil {
			return nil, err
		}

		src = src.WithNewFile(file, record.Header+rec)
	}

	if newEnv != env {
		src = src.WithNewFile(path.Join(path.Dir(file), envFile), newEnv)
	}

	return src, nil
}

// installedNow returns how was, the tool r records, installs its CLI now, and env,
// its env.yaml, with the pins that takes. A form that was not chosen stays, and
// so do its pins.
func installedNow(
	ctx context.Context, r *record.Record, was *tools.Tool, env string, f forms,
) (*tools.Tool, string, error) {
	if !r.Install.Chosen() {
		now := *was

		if _, err := raiseSource(ctx, &now, f); err != nil {
			return nil, "", err
		}

		return &now, env, nil
	}

	now, why, err := rechoose(ctx, was, r.CLI.Pkg, f)
	if err != nil {
		return nil, "", err
	}

	env, err = withPins(env, was, now, why)

	return now, env, err
}

// sameInstall reports whether a and b install the same way.
func sameInstall(a, b *record.Install) bool {
	x, errA := record.Marshal(&record.Record{Install: *a})
	y, errB := record.Marshal(&record.Record{Install: *b})

	return errA == nil && errB == nil && x == y
}

// reason is why a CLI is built from source: the vulnerabilities its prebuilt
// binaries reach, or, when they reach none, why no prebuilt form qualifies.
type reason struct {
	text       string
	vulnerable bool
}

// forms is what rechoose asks of the prebuilt forms and of the pinned source.
type forms struct {
	// qualify fills in a tool from each prebuilt form, or says why the form does
	// not qualify, by form.
	qualify map[string]func(context.Context, *tools.Tool) error
	// fixes finds what a tool's binary in a form reaches that a release fixes.
	fixes func(ctx context.Context, t *tools.Tool, form string) ([]fix, error)
	// required finds the version of each Go module a tool's pinned source
	// requires.
	required func(ctx context.Context, t *tools.Tool) (map[string]string, error)
}

// pinnedForms returns the forms of was, a module's tool as it stands, each
// judged at the release it pins, with the release lookup authenticated by token.
func pinnedForms(was *tools.Tool, token *dagger.Secret) forms {
	fromPackage := fromWolfi
	if was.Install == installWolfi {
		fromPackage = pinnedWolfi
	}

	return forms{
		qualify: map[string]func(context.Context, *tools.Tool) error{
			installWolfi: fromPackage,
			installRelease: func(ctx context.Context, t *tools.Tool) error {
				return fromRelease(ctx, t, token, pinnedRelease)
			},
		},
		fixes:    binaryFixes,
		required: sourceRequires,
	}
}

// rechoose returns how t, at its pinned release, installs its CLI now: the
// first of a Wolfi package and a release asset that qualifies and whose binary
// reaches no vulnerability a tagged release fixes, else a build from source,
// with the floors raiseSource finds, and why. pkg is the CLI's main package, as
// its record has it.
func rechoose(
	ctx context.Context, t *tools.Tool, pkg string, f forms,
) (*tools.Tool, reason, error) {
	var (
		reached       []reachedBy
		unqualifiedBy []string
	)

	for _, form := range []string{installWolfi, installRelease} {
		c := *t
		c.Floors, c.Commit = nil, ""

		err := f.qualify[form](ctx, &c)
		if errors.Is(err, errUnqualified) {
			msg := strings.TrimPrefix(err.Error(), errUnqualified.Error()+": ")
			unqualifiedBy = append(unqualifiedBy, form+": "+msg)

			continue
		}

		if err != nil {
			return nil, reason{}, fmt.Errorf("install %s: %w", form, err)
		}

		fixes, err := f.fixes(ctx, &c, form)
		if err != nil {
			return nil, reason{}, fmt.Errorf("install %s: %w", form, err)
		}

		if len(fixes) == 0 {
			c.Install = form

			return &c, reason{}, nil
		}

		reached = append(reached, reachedBy{&c, form, fixes})
	}

	c := *t
	c.Install = installSource

	if t.Install != installSource {
		var err error
		if c.Ref, c.Commit, c.Module, c.Pkg, err = resolve(ctx, t.Repo, t.Ref, "", pkg); err != nil {
			return nil, reason{}, err
		}
	}

	unraised, err := raiseSource(ctx, &c, f)
	if err != nil {
		return nil, reason{}, err
	}

	if len(reached) > 0 {
		texts := make([]string, len(reached))
		for i, r := range reached {
			texts[i] = reachedReason(r.tool, r.form, confirmed(r.fixes, unraised))
		}

		return &c, reason{text: strings.Join(texts, "; "), vulnerable: true}, nil
	}

	return &c, reason{text: "no prebuilt form qualifies: " + strings.Join(unqualifiedBy, "; ")}, nil
}

// reachedBy is what the binary of tool, installed in form, was found reaching.
type reachedBy struct {
	tool  *tools.Tool
	form  string
	fixes []fix
}

// confirmed returns those of found, what a prebuilt binary was found reaching,
// that unraised, what the build from source reaches with no floor, has too, or
// found when none is. A prebuilt binary often has no symbol table, and then a
// scan finds more than it reaches, so what the source confirms is what to say.
func confirmed(found, unraised []fix) []fix {
	var both []fix

	for _, f := range found {
		if slices.ContainsFunc(unraised, func(u fix) bool { return u.id == f.id }) {
			both = append(both, f)
		}
	}

	if len(both) == 0 {
		return found
	}

	return both
}

// sourceScans bounds how often raiseSource builds and scans a CLI. A floor
// brings in what its release requires, which may reach a vulnerability in turn,
// so a second scan is common, and a fifth means something else is wrong.
const sourceScans = 5

// raiseSource gives t, built from source, the floors that build needs, from
// none: it scans the binary and raises what its findings name, until a scan
// names no more. The build itself says what it needs. A prebuilt binary may be
// built with other dependencies, a CLI none of whose prebuilt forms qualifies
// has none, and a floor from an earlier release may be below what this one
// uses. What a scan still finds with every floor in place, such as a
// vulnerability in Go's standard library, no floor fixes, and is not
// raiseSource's to refuse. Each build has what t's record says it requires, but
// for what the pinned source has come to require itself. It returns what the
// first scan finds, of the build with no floor. A scan that fails gives t no
// floors to write, but an error.
func raiseSource(ctx context.Context, t *tools.Tool, f forms) (unraised []fix, err error) {
	if t.Requires, err = stillRequired(ctx, t, f); err != nil {
		return nil, err
	}

	floors := map[string]string{}

	for i := range sourceScans {
		t.Floors = nil
		if len(floors) > 0 {
			t.Floors = maps.Clone(floors)
		}

		fixes, err := f.fixes(ctx, t, installSource)
		if err != nil {
			return nil, fmt.Errorf("scan the build from source: %w", err)
		}

		if i == 0 {
			unraised = fixes
		}

		raise(floors, fixes)

		if maps.Equal(floors, t.Floors) {
			return unraised, nil
		}
	}

	return nil, fmt.Errorf("its build from source still needs higher floors after %d scans: %v",
		sourceScans, floors)
}

// stillRequired returns what t's record says its build requires, less each Go
// module its pinned source requires at that version or a later one: raising it
// would do nothing, or lower it.
func stillRequired(ctx context.Context, t *tools.Tool, f forms) (map[string]string, error) {
	if len(t.Requires) == 0 {
		return t.Requires, nil
	}

	required, err := f.required(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("read what the source requires: %w", err)
	}

	still := maps.Clone(t.Requires)
	maps.DeleteFunc(still, func(module, version string) bool {
		return semver.Compare(required[module], version) >= 0
	})

	return still, nil
}

// caughtUp says, one line for each, which Go modules the record at file no
// longer requires, given what its tool required and what it does now, both
// built from source.
func caughtUp(file string, was, now *tools.Tool) string {
	var b strings.Builder

	for _, module := range slices.Sorted(maps.Keys(was.Requires)) {
		if _, ok := now.Requires[module]; !ok {
			fmt.Fprintf(&b, "%s: dropped requires %s %s: the source pinned at %s requires that "+
				"or later itself\n", file, module, was.Requires[module], now.Ref)
		}
	}

	return b.String()
}

// sourceRequires returns the version of each Go module the go.mod t is built
// in requires, at the commit t pins.
func sourceRequires(ctx context.Context, t *tools.Tool) (map[string]string, error) {
	file := path.Join(t.Module, "go.mod")

	contents, err := core.Git(t.Repo).Commit(t.Commit).Tree().File(file).Contents(ctx)
	if err != nil {
		return nil, err
	}

	mod, err := modfile.ParseLax(file, []byte(contents), nil)
	if err != nil {
		return nil, err
	}

	required := make(map[string]string, len(mod.Require))
	for _, r := range mod.Require {
		required[r.Mod.Path] = r.Mod.Version
	}

	return required, nil
}

// fix is a vulnerability a binary reaches that a tagged release fixes, with
// the module and version that fix it, as vuln-validate's fixes finds it.
type fix struct {
	id, module, version string
}

// binaryFixes returns what vuln-validate finds the linux/amd64 binary of t,
// installed in form, reaching that a tagged release fixes.
func binaryFixes(ctx context.Context, t *tools.Tool, form string) ([]fix, error) {
	var bin *dagger.File

	switch form {
	case installWolfi:
		bin = wolfiBinary(t, nil)
	case installSource:
		bin = sourceBinary(t, true)
	default:
		a := t.Assets[0]
		tag, digest, _ := strings.Cut(a.Value, "@")
		owner, repo, _ := strings.Cut(t.Release, "/")
		u := clirelease.Asset{Owner: owner, Repo: repo, Name: a.Name, Tag: tag}
		bin = core.HTTP(u.URL(), dagger.HTTPOpts{Checksum: digest, Permissions: 0o755})
	}

	found, err := vulnvalidate.New().Fixes(ctx, bin)
	if err != nil {
		return nil, err
	}

	fixes := make([]fix, len(found))
	for i := range found {
		f := &fixes[i]
		if f.id, err = found[i].Vulnerability(ctx); err != nil {
			return nil, err
		}

		if f.module, err = found[i].Module(ctx); err != nil {
			return nil, err
		}

		if f.version, err = found[i].Version(ctx); err != nil {
			return nil, err
		}
	}

	return fixes, nil
}

// sourceBinary returns t's CLI built from source, with what it raises, as the
// module generate/tools writes for it builds it. With symbols, that is its one
// difference: govulncheck reads which functions a binary holds from its symbol
// table, and of the binary the module installs, which has none, it reports
// vulnerabilities that binary does not reach. The code of the two is the same.
func sourceBinary(t *tools.Tool, symbols bool) *dagger.File {
	files := make(map[string]string, len(t.Files))
	for name, contents := range t.Files {
		files[name] = record.SourceFile(contents, t.Ref, t.Commit)
	}

	command := build.Command{
		Repo: t.Repo, Commit: t.Commit, Module: t.Module, Package: t.Pkg,
		Files: files, Floors: t.Raised(), Symbols: symbols,
	}

	return command.Binary(func(tree *core.Directory) *core.Container {
		return gotool.New(gotool.GolangOpts{Source: tree}).Ctr()
	})
}

// raise raises floors, by module, to each fix's version: the least each module
// may be built at to reach none of them. Go's standard library is no module a
// build can raise; a build from source uses the workspace's Go.
func raise(floors map[string]string, fixes []fix) {
	for _, f := range fixes {
		if f.module == stdlib {
			continue
		}

		if v, ok := floors[f.module]; !ok || semver.Compare(f.version, v) > 0 {
			floors[f.module] = f.version
		}
	}
}

// reachedReason says which vulnerabilities t's binary, installed in form,
// reaches, and what fixes them, as in "its v1.14.8 release reaches
// GO-2026-7051 and GO-2026-7052, which golang.org/x/net v0.64.0 fixes".
func reachedReason(t *tools.Tool, form string, fixes []fix) string {
	what := "its " + t.Ref + " release"
	if form == installWolfi {
		what = "its Wolfi package " + t.Apk + " " + t.ApkVersion
	}

	var ids []string

	byModule := map[string]string{}

	for _, f := range fixes {
		if !slices.Contains(ids, f.id) {
			ids = append(ids, f.id)
		}

		if v, ok := byModule[f.module]; !ok || semver.Compare(f.version, v) > 0 {
			byModule[f.module] = f.version
		}
	}

	var by []string

	for _, m := range slices.Sorted(maps.Keys(byModule)) {
		if m == stdlib {
			by = append(by, "Go "+strings.TrimPrefix(byModule[m], "v"))

			continue
		}

		by = append(by, m+" "+byModule[m])
	}

	verb := "fixes"
	if len(by) > 1 {
		verb = "fix"
	}

	return what + " reaches " + series(ids) + ", which " + series(by) + " " + verb
}

// series joins items as prose: "a", "a and b", "a, b and c".
func series(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}

	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// cliSetters returns the setters env.yaml pins t's CLI by, in its form.
func cliSetters(t *tools.Tool) []string {
	switch t.Install {
	case installWolfi:
		return []string{wolfios.Setter(t.Apk)}
	case installRelease:
		return []string{
			assetSetter(t.Release, t.Bin+"-linux-amd64"), assetSetter(t.Release, t.Bin+"-linux-arm64"),
		}
	}

	return []string{sourceSetter(t.Repo)}
}

// readPin fills in the release env, a module's env.yaml, pins t's CLI at: the
// tag of its source or release asset pin, with the commit of a source pin, or
// its Wolfi package's version and the release that ships.
func readPin(t *tools.Tool, env string) error {
	setters := cliSetters(t)

	if t.Install == installSource {
		var err error

		t.Ref, t.Commit, err = khrespins.PinnedCommit([]byte(env), setters[0])

		return err
	}

	for line := range strings.SplitSeq(env, "\n") {
		pins, ok := khrespins.Parse(line)
		if !ok {
			continue
		}

		for i := range pins {
			if pins[i].Setter != setters[0] {
				continue
			}

			if t.Install != installWolfi {
				t.Ref = pins[i].Tag()

				return nil
			}

			t.ApkVersion = pins[i].Pinned()

			var err error

			t.Ref, err = wolfios.ReleaseTag(t.ApkVersion)

			return err
		}
	}

	return fmt.Errorf("%s pins no %s", envFile, setters[0])
}

// withPins returns env, a module's env.yaml, pinning now's CLI where it pinned
// was's: the lines of was's pins, and the comments right above them, give way
// to now's pins, under why for a build from source. A module that was and is
// built from source, reaching no vulnerability, keeps the comment someone
// wrote, unless it names vulnerabilities, which no longer hold. Every other
// line, such as a package the CLI runs with, stays as it was.
func withPins(env string, was, now *tools.Tool, why reason) (string, error) {
	lines := strings.Split(strings.TrimSuffix(env, "\n"), "\n")
	old := cliSetters(was)
	isPin := func(line string) bool {
		pins, ok := khrespins.Parse(line)

		return ok && slices.ContainsFunc(pins, func(p khrespins.Pin) bool {
			return slices.Contains(old, p.Setter)
		})
	}

	first := slices.IndexFunc(lines, isPin)
	if first < 0 {
		return "", fmt.Errorf("%s pins no %s", envFile, old[0])
	}

	start := first
	for start > 0 && strings.HasPrefix(lines[start-1], "#") {
		start--
	}

	comments := lines[start:first]

	end := first
	for end < len(lines) && isPin(lines[end]) {
		end++
	}

	written := len(comments) > 0 && !slices.ContainsFunc(comments, func(c string) bool {
		return strings.Contains(c, " reaches GO-")
	})

	var head []string

	switch {
	case now.Install != installSource:
	case was.Install == installSource && !why.vulnerable && written:
		head = comments
	default:
		head = []string{builtFromSource + why.text + "."}
	}

	pinned := lines[first:end]

	if was.Install != now.Install {
		r := *now
		r.Runtime = nil

		rendered, err := tools.Render("env.yaml.tmpl", &r)
		if err != nil {
			return "", err
		}

		pinned = strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	}

	out := slices.Concat(lines[:start], head, pinned, lines[end:])

	return strings.Join(out, "\n") + "\n", nil
}
