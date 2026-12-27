// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"fmt"
	"path"

	"golang.org/x/mod/modfile"

	"dagger/kustomize/internal/dagger"
	golicenses "dagger/kustomize/internal/dagger/clients/go-licenses"
)

const (
	// noticesDir is where a function's image holds the notices of what its binary is
	// built from.
	noticesDir = "/licenses"
	// goNotice is the file of noticesDir that holds Go's own license.
	goNotice = "go/LICENSE"
	// licensesBin is where go-licenses is put in the container of a function's build.
	licensesBin = "/usr/local/bin/go-licenses"
)

// goLicense is the license of Go, whose standard library and runtime every binary
// holds: https://github.com/golang/go/blob/go1.27.5/LICENSE. go-licenses leaves the
// standard library out, and Wolfi's package of Go has no copy.
//
//go:embed go-license.txt
var goLicense string

// saveNotices runs go-licenses with its arguments. go-licenses takes a package below its
// Go root for one of the standard library, and its own build records no root.
const saveNotices = `GOROOT=$(go env GOROOT) exec ` + licensesBin + ` save . "$@"`

// Notices returns what the licenses of the libraries in the function's binary ask to be
// passed on with it, a directory for each library, named by its import path: its license
// and its NOTICE file, and its source where its license asks for that. It fails when
// go-licenses can't name a library's license. The image holds them in /licenses.
func (f *KrmFunction) Notices(ctx context.Context) (*dagger.Directory, error) {
	args := []string{"sh", "-c", saveNotices, "sh", "--save_path=" + noticesDir}

	for _, dir := range f.Modules {
		file := path.Join(dir, "go.mod")

		mod, err := f.Repo.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		// The function's own modules are under the license its image is labeled with.
		args = append(args, "--ignore="+modfile.ModulePath([]byte(mod)))
	}

	ctr, err := f.builder()
	if err != nil {
		return nil, err
	}

	saved, err := ctr.
		WithFile(licensesBin, golicenses.New().Binary()).
		WithWorkdir(path.Join(f.Paths.SourceRoot, f.Paths.BuildContext)).
		WithExec(args).
		Directory(noticesDir).
		Sync(ctx)
	if err != nil {
		return nil, fmt.Errorf("collect the notices of %s: %w", f.Name, err)
	}

	return saved.WithNewFile(goNotice, goLicense), nil
}
