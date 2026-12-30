// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"

	"golang.org/x/mod/modfile"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/build"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/installs"
	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
	vulnvalidate "dagger/generate/internal/dagger/clients/vuln-validate"
	"dagger/generate/tools"
)

// wolfiLockFile is the lock of the Wolfi packages a tool module pins, beside
// its pins.
const wolfiLockFile = "apk.lock.json"

// installsFiles is what Installs reads and writes, beside each record: the
// install form the record holds, and which pins pinned.go holds for it, not the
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
			Paths: []string{khrespins.GoFile}, Part: khrespins.PinLines(),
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
// a known vulnerability. So Installs chooses again, at the release pinned.go
// pins, for each module whose form was chosen rather than asked for by name,
// and adds a test: a Wolfi package or release asset whose binary reaches a
// vulnerability that a tagged release fixes does not qualify, as
// vuln-validate's fixes finds them. The module then builds from source, and
// pinned.go says why above its pin. A form is judged at the pinned release, not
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
// Wolfi has packages for Linux alone. A module that installs one, and whose record
// asks for elsewhere, also builds the release that package ships from source, for a
// host that runs macOS. Installs writes how: the commit the package's SBOM says
// Wolfi built it from, which the release's tag must name too, the variables
// that build set to the release, the commit or a date, and floors of its own. A package
// whose binary records no variable that holds the release is an error, since its CLI
// would print another version when built here. When the package's pin moves, so does all of
// that. A tag that names another commit than the record of the same release is an
// error that names both, and changes nothing.
//
// It writes the record's install form, which Tools writes the module from, and
// the CLI's pins in pinned.go, which the pin transformers keep current from then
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

	target, err := sdk()
	if err != nil {
		return nil, err
	}

	edits, err := installs.Edits(ctx, treedirectory.Tree{Directory: src}, target,
		func(was *tools.Tool) *installs.Forms { return pinnedForms(was, m.GitHubToken) }, os.Stderr)
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, src, edits)
}

// pinnedTool returns the tool r, the record at file in src, describes, at the
// release the pinned.go beside it pins.
func pinnedTool(
	ctx context.Context, src *dagger.Directory, r *record.Record, file string,
) (*tools.Tool, error) {
	target, err := sdk()
	if err != nil {
		return nil, err
	}

	t, _, err := installs.Pinned(ctx, treedirectory.Tree{Directory: src}, target, r, file)

	return t, err
}

// PinnedRelease returns the tag of the release that the tool module at module in source
// installs, as its pinned.go pins it: that of a Wolfi package is the one it ships.
func (*Generate) PinnedRelease(
	ctx context.Context,
	// The workspace's files, of which it reads the module's tool.yaml and
	// pinned.go.
	source *dagger.Directory,
	// The tool module's directory in source.
	module string,
) (string, error) {
	file := path.Join(module, record.File)

	r, err := tools.ReadRecord(ctx, treedirectory.Tree{Directory: source}, file)
	if err != nil {
		return "", err
	}

	t, err := pinnedTool(ctx, source, r, file)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}

	return t.Ref, nil
}

// SourceBinary returns the CLI of the tool module at module in source, which its
// record builds from source, if only for a host Wolfi has no package for. It has
// its symbol table: the binary Installs scans
// to choose the record's floors, for a check to scan again. The one the module
// installs is the same but for the symbols, without which govulncheck reports
// vulnerabilities a binary does not reach.
func (*Generate) SourceBinary(
	ctx context.Context,
	// The workspace's files, of which it reads the module's tool.yaml and
	// pinned.go.
	source *dagger.Directory,
	// The tool module's directory in source.
	module string,
) (*dagger.File, error) {
	file := path.Join(module, record.File)

	r, err := tools.ReadRecord(ctx, treedirectory.Tree{Directory: source}, file)
	if err != nil {
		return nil, err
	}

	t, err := pinnedTool(ctx, source, r, file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if !t.Builds() {
		return nil, fmt.Errorf("%s does not build its CLI from source", file)
	}

	return sourceBinary(t.Built(), true)
}

// InstalledBinary returns the CLI of the tool module at module in source, as the
// module installs it from a Wolfi package or a build from source: the binary its
// container runs, for a check to compare with another way of installing it.
func (*Generate) InstalledBinary(
	ctx context.Context,
	// The workspace's files, of which it reads the module's tool.yaml, its
	// pinned.go and, for a Wolfi package, its apk.lock.json.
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

	t, err := pinnedTool(ctx, source, r, file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if form == installSource {
		return sourceBinary(t, false)
	}

	return wolfiBinary(t, source.File(path.Join(module, wolfiLockFile))), nil
}

// pinnedForms returns the forms of was, a module's tool as it stands, each
// judged at the release it pins, with the release lookup authenticated by token.
func pinnedForms(was *tools.Tool, token *dagger.Secret) *installs.Forms {
	fromPackage := fromWolfi
	if was.Install == installWolfi {
		fromPackage = pinnedWolfi
	}

	return &installs.Forms{
		Qualify: map[string]func(context.Context, *tools.Tool) error{
			installWolfi: fromPackage,
			installRelease: func(ctx context.Context, t *tools.Tool) error {
				return fromRelease(ctx, t, token, pinnedRelease)
			},
		},
		Fixes:    binaryFixes,
		Required: sourceRequires,
		Source: func(ctx context.Context, t *tools.Tool, pkg string) (err error) {
			t.Ref, t.Commit, t.Module, t.Pkg, err = resolve(ctx, t.Repo, t.Ref, "", pkg)

			return err
		},
		Built: wolfiSource,
	}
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
		return nil, fmt.Errorf("read the module file: %w", err)
	}

	required := make(map[string]string, len(mod.Require))
	for _, r := range mod.Require {
		required[r.Mod.Path] = r.Mod.Version
	}

	return required, nil
}

// binaryFixes returns what vuln-validate finds the binary of t, installed in form,
// reaching that a tagged release fixes: the one for linux/amd64, or for the
// platform a build from source is for.
func binaryFixes(
	ctx context.Context, t *tools.Tool, form string,
) (fixes []installs.Fix, err error) {
	var (
		bin      *dagger.File
		released asset.Asset
	)

	switch form {
	case installWolfi:
		bin = wolfiBinary(t, nil)
	case installSource:
		if bin, err = sourceBinary(t, true); err != nil {
			return nil, err
		}
	default:
		tag, digest, _ := strings.Cut(t.Assets[0].Value, "@")
		if released, err = asset.Of(t.Release, t.Assets[0].Name, tag, digest); err != nil {
			return nil, fmt.Errorf("name the released binary: %w", err)
		}

		bin = core.HTTP(released.URL(), dagger.HTTPOpts{Checksum: released.Digest, Permissions: 0o755})
	}

	found, err := vulnvalidate.New().Fixes(ctx, bin)
	if err != nil {
		return nil, err
	}

	fixes = make([]installs.Fix, len(found))
	for i := range found {
		f := &fixes[i]
		if f.ID, err = found[i].Vulnerability(ctx); err != nil {
			return nil, err
		}

		if f.Module, err = found[i].Module(ctx); err != nil {
			return nil, err
		}

		if f.Version, err = found[i].Version(ctx); err != nil {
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
func sourceBinary(t *tools.Tool, symbols bool) (*dagger.File, error) {
	files := make(map[string]string, len(t.Files))
	for name, contents := range t.Files {
		files[name] = record.SourceFile(contents, t.Ref, t.Commit)
	}

	command := &build.Command{
		Repo: t.Repo, Commit: t.Commit, Module: t.Module, Package: t.Pkg,
		Files: files, Variables: t.Variables, Floors: t.Raised(), Symbols: symbols,
	}

	if t.Platform != "" {
		var err error
		if command, err = command.For(core.Platform(t.Platform)); err != nil {
			return nil, err
		}
	}

	return command.Binary(func(tree *core.Directory) *core.Container {
		return gotool.New(gotool.GolangOpts{Source: tree}).Ctr()
	}), nil
}
