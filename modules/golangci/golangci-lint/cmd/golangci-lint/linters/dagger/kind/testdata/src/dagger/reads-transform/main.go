// A transform module whose generators read the workspace each way.
package main

import (
	"context"
	"dagger/reads-transform/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
)

type ReadsTransform struct{}

var (
	goodFiles     = declaration.Files{Inputs: []string{"**/*.go"}}
	otherFiles    = declaration.Files{}
	directFiles   = declaration.Files{}
	foreignFiles  = declaration.Files{}
	helpedFiles   = declaration.Files{}
	libraryFiles  = declaration.Files{}
	unheldFiles   = declaration.Files{}
	misheldFiles  = declaration.Files{}
	sbomScanFiles = declaration.Files{}
	listSBOMFiles = declaration.Files{}
)

// Good reads through its own Files, and writes its module's own directory.
// +generate
func (*ReadsTransform) Good(ctx context.Context, ws *dagger.Workspace) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, goodFiles, &cs, &err)

	_ = goodFiles.Source(ws)
	return goodFiles.WithDaggerModuleFile(ctx, ws, "f", nil)
}

// Undeclared has no Files.
// +generate
func (*ReadsTransform) Undeclared(ws *dagger.Workspace) *dagger.Changeset { return nil } // want `Undeclared declares no declaration.Files: a check or generator declares what it reads and writes in a package-level undeclaredFiles`

// SBOMScan and ListSBOM read through their own Files, by the name Go gives each.
// +generate
func (*ReadsTransform) SBOMScan(ctx context.Context, ws *dagger.Workspace) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, sbomScanFiles, &cs, &err)

	_ = sbomScanFiles.Source(ws)
	return nil, nil
}

// ListSBOM does too.
// +generate
func (*ReadsTransform) ListSBOM(ctx context.Context, ws *dagger.Workspace) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, listSBOMFiles, &cs, &err)

	_ = listSBOMFiles.Source(ws)
	return nil, nil
}

// HTTPServer has no Files.
// +generate
func (*ReadsTransform) HTTPServer(ws *dagger.Workspace) *dagger.Changeset { return nil } // want `package-level httpServerFiles`

// OCI has no Files.
// +generate
func (*ReadsTransform) OCI(ws *dagger.Workspace) *dagger.Changeset { return nil } // want `package-level ociFiles`

// Unread takes no workspace, so it declares nothing.
// +generate
func (*ReadsTransform) Unread() *dagger.Changeset { return nil }

// Direct reads the workspace itself.
// +generate
func (*ReadsTransform) Direct(ws *dagger.Workspace) *dagger.Changeset {
	_ = ws.Directory("/") // want `Direct reads the workspace directly`
	return nil
}

// Foreign reads through another generator's Files.
// +generate
func (*ReadsTransform) Foreign(ws *dagger.Workspace) *dagger.Changeset {
	_ = otherFiles.Source(ws) // want `Foreign reads through a declaration.Files that is not its own`
	return nil
}

// Helped passes its Files and the workspace to a helper of the package.
// +generate
func (*ReadsTransform) Helped(ws *dagger.Workspace) *dagger.Changeset {
	_ = helper(helpedFiles, ws)
	_ = sneaky(helpedFiles, ws)
	_ = helper(otherFiles, ws) // want `Helped passes a declaration.Files that is not its own`
	return nil
}

// helper reads through the Files it is given.
func helper(files declaration.Files, ws *dagger.Workspace) *dagger.Directory {
	return files.Source(ws)
}

// sneaky reads through a package variable rather than the Files it is given.
func sneaky(files declaration.Files, ws *dagger.Workspace) *dagger.Directory {
	return goodFiles.Source(ws) // want `sneaky reads through a declaration.Files that is not its own`
}

// Library passes the workspace to a library function that reads it through
// the Files it is also given.
// +generate
func (*ReadsTransform) Library(ctx context.Context, ws *dagger.Workspace) *dagger.Changeset {
	_, _ = directory.Resolved(ctx, ws, libraryFiles)
	_, _ = directory.Resolved(ctx, ws, otherFiles) // want `Library passes a declaration.Files that is not its own` `Library passes the workspace to`
	return nil
}

// Elsewhere passes the workspace out of the package.
// +generate
func (*ReadsTransform) Elsewhere(ws *dagger.Workspace) *dagger.Changeset {
	_ = take(ws)
	return nil
}

// Entry is no check or generator, so it reads the workspace as it likes.
func (*ReadsTransform) Entry(ws *dagger.Workspace) *dagger.Directory {
	return ws.Directory("/")
}

// unreached takes the workspace, but no check or generator passes it one.
func unreached(ws *dagger.Workspace) *dagger.Directory {
	return ws.Directory("/")
}

// Unheld declares its Files but does not hold itself to them.
// +generate
func (*ReadsTransform) Unheld(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) { // want `Unheld is a generator: its first statement defers hold.Changes with unheldFiles`
	return unheldFiles.WithDaggerModuleFile(ctx, ws, "f", nil)
}

// Misheld holds itself to another generator's Files.
// +generate
func (*ReadsTransform) Misheld(ctx context.Context, ws *dagger.Workspace) (cs *dagger.Changeset, err error) { // want `Misheld is a generator: its first statement defers hold.Changes with misheldFiles`
	defer hold.Changes(ctx, goodFiles, &cs, &err) // want `Misheld passes a declaration.Files that is not its own`

	return misheldFiles.WithDaggerModuleFile(ctx, ws, "f", nil)
}
