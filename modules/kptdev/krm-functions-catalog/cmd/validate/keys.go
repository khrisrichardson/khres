// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"

	"dagger/krm-functions-catalog-validate/internal/dagger"
)

// keysFiles is what Keys reads: the YAML and Markdown a setter may be in, and
// .gitattributes, which says which are generated.
var keysFiles = declaration.Files{
	Inputs: slices.Concat(declaration.YAMLFiles, []string{"**/*.md", declaration.AttributesFiles}),
}

// Keys fails when a pinned value's key does not mirror its kpt-set setter.
//
// A key whose value a setter alone writes is named after the setter, as
// khrespins.Key names it, so the key says where its value comes from:
// PACKAGES_WOLFI_DEV_OS_NAME_GIT for ${https://packages.wolfi.dev/os?name=git}.
// It reads every hand-written YAML file, and the YAML in every Markdown file, so
// an example in a README is held to the rule the files it shows are. A key in
// lower case, such as a schema's version field, and one whose template holds
// more than the setter, such as an engine image's, are names someone else chose.
// Its receipt examines each file holding a setter, and finds each key that
// does not mirror its setter.
// +check
func (*KrmFunctionsCatalogValidate) Keys(ctx context.Context, ws *dagger.Workspace) error {
	files := keysFiles.Source(ws)

	return keep(ctx, "krm-functions-catalog-validate keys", func(run *sarif.Run) error {
		src, err := attributesdirectory.WithoutGenerated(ctx, files)
		if err != nil {
			return err
		}

		matches, err := treedirectory.Tree{Directory: src}.Search(ctx, setters.Default.Search(),
			[]string{"**/*.yaml", "**/*.yml", "**/*.md"})
		if err != nil {
			return err
		}

		examined := make([]string, 0, len(matches))

		var wrong []finding

		for _, m := range matches {
			examined = append(examined, m.File)
			wrong = append(wrong, misnamed(m.File, m.Lines)...)
		}

		outcome.Reported(run, outcome.KindFile, examined...)
		judge(run, "key-mirrors-no-setter", wrong)

		return nil
	})
}

// misnamed returns each pin among lines of file whose key does not mirror its
// setter, with the key it should have.
func misnamed(file, lines string) []finding {
	var wrong []finding

	for line := range strings.Lines(lines) {
		pins, ok := khrespins.Parse(line)
		if !ok {
			// Prose that mentions kpt-set, or a pin another check reads.
			continue
		}

		if p := &pins[0]; khrespins.MisnamedKey(p) {
			wrong = append(wrong, finding{
				file:    file,
				message: fmt.Sprintf("%s should be %s", p.Key, khrespins.Key(p.Setter)),
			})
		}
	}

	return wrong
}
