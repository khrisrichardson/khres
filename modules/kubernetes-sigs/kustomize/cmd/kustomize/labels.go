// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/doc"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
)

// The pre-defined OCI annotation keys a function's image is labeled with.
const (
	labelSource        = "org.opencontainers.image.source"
	labelURL           = "org.opencontainers.image.url"
	labelDocumentation = "org.opencontainers.image.documentation"
	labelLicenses      = "org.opencontainers.image.licenses"
	labelTitle         = "org.opencontainers.image.title"
	labelDescription   = "org.opencontainers.image.description"
)

// REUSE-IgnoreStart

// spdx matches the SPDX license identifier line of a Go file.
var spdx = regexp.MustCompile(`(?m)^// SPDX-License-Identifier: (\S+)$`)

// REUSE-IgnoreEnd

// A label is a key and value of an image's configuration.
type label struct{ key, value string }

// labels returns the labels of the function's image: the pre-defined OCI
// annotations that are the same for every build of its code, each read from
// what the repository holds. Its repository and directory come from its
// module's path, which is the repository's path joined to the module's
// directory; its license from the SPDX line of its main package; its
// description from that package's doc. Labels that change with every commit,
// such as the revision, are left out, so an image's digest changes only with
// what it is built from.
func (f *KrmFunction) labels(ctx context.Context) ([]label, error) {
	modFile := path.Join(f.Root, "go.mod")

	mod, err := f.Repo.File(modFile).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", modFile, err)
	}

	mainFile := path.Join(f.Main, "main.go")

	main, err := f.Repo.File(mainFile).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", mainFile, err)
	}

	return labelsOf(f.Root, f.Name, mod, mainFile, main)
}

// labelsOf returns the labels of the image title of the function whose
// module, at root, has the go.mod contents mod, and whose main package's
// file, named file, holds main.
func labelsOf(root, title, mod, file, main string) ([]label, error) {
	module := modfile.ModulePath([]byte(mod))

	repo, ok := strings.CutSuffix(module, "/"+root)
	if !ok || !strings.HasPrefix(repo, "github.com/") {
		return nil, fmt.Errorf("module %s, at %s, is not a GitHub repository's path joined to it",
			module, root)
	}

	license := spdx.FindStringSubmatch(main)
	if license == nil {
		return nil, fmt.Errorf("%s has no SPDX-License-Identifier line", file)
	}

	parsed, err := parser.ParseFile(token.NewFileSet(), file, main,
		parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	if parsed.Doc == nil {
		return nil, fmt.Errorf("%s has no package doc", file)
	}

	source := "https://" + repo
	dir := source + "/tree/HEAD/" + root

	return []label{
		{labelDescription, new(doc.Package).Synopsis(parsed.Doc.Text())},
		{labelDocumentation, dir},
		{labelLicenses, license[1]},
		{labelSource, source},
		{labelTitle, title},
		{labelURL, dir},
	}, nil
}
