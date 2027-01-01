// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directory

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger"
	"dagger.io/dagger/core"
	"github.com/Khan/genqlient/graphql"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// givenQuery reads the default path of each argument of each of some artifacts in one request.
const givenQuery = `
query Given($id: ID!) {
  node(id: $id) {
    ... on Artifacts {
      items { path arguments { name defaultPath ignore } }
    }
  }
}`

// argument is an argument of a function in the query's result.
type argument struct {
	Name        string   `json:"name"`
	DefaultPath string   `json:"defaultPath"`
	Ignore      []string `json:"ignore"`
}

// GivenOf returns what Dagger gives each generator and check it finds in artifacts whose module is
// in source, in the order Dagger lists them: a module from elsewhere is given files of its own
// repository.
func GivenOf(
	ctx context.Context, source *core.Directory, artifacts *core.Artifacts,
) ([]declarations.Given, error) {
	config, err := source.File(model.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", model.Config, err)
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}

	id, err := artifacts.FilterDirectives([]string{"check", "generate"}).ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("find the generators and checks: %w", err)
	}

	var data struct {
		Node struct {
			Items []struct {
				Path      []string   `json:"path"`
				Arguments []argument `json:"arguments"`
			} `json:"items"`
		} `json:"node"`
	}

	resp := &graphql.Response{Data: &data}
	if err := dagger.DefaultGraphQLClient().MakeRequest(ctx, &graphql.Request{
		Query: givenQuery, OpName: "Given", Variables: map[string]any{"id": id},
	}, resp); err != nil {
		return nil, fmt.Errorf("read the arguments of the generators and checks: %w", err)
	}

	var out []declarations.Given

	for _, item := range data.Node.Items {
		dir, own := dirs[item.Path[0]]
		if !own {
			continue
		}

		function := strings.Join(item.Path, "/")

		for _, a := range item.Arguments {
			// Dagger lists each item of a collection with its one function's arguments.
			if a.DefaultPath == "" || slices.ContainsFunc(out, func(g declarations.Given) bool {
				return g.Function == function && g.Argument == a.Name
			}) {
				continue
			}

			files, err := givenFiles(ctx, source, dir, &a)
			if err != nil {
				return nil, fmt.Errorf("find what %s is given by %s: %w", function, a.Name, err)
			}

			out = append(out, declarations.Given{
				Function: function, Argument: a.Name, Files: files,
			})
		}
	}

	return out, nil
}

// givenFiles returns the files of source that a, an argument of a function of the module in dir,
// is by default: the file at its default path, or those of the directory there. A path that
// starts with a slash is from the root of source, and any other from the module's directory. It
// returns none for what is not in source, such as a Git repository.
func givenFiles(
	ctx context.Context, source *core.Directory, dir string, a *argument,
) ([]string, error) {
	at := path.Join(dir, a.DefaultPath)
	if path.IsAbs(a.DefaultPath) {
		at = path.Clean(strings.TrimLeft(a.DefaultPath, "/"))
	}

	// The root matches no pattern, and holds what Dagger gives.
	if at != "." {
		files, err := directory.Tree{Directory: source}.Matching(ctx, []string{tree.Exactly(at)})
		if err != nil || len(files) == 0 || slices.Equal(files, []string{at}) {
			return files, err
		}
	}

	// Dagger reads what an argument ignores as it does a filter's patterns, from the directory.
	files, err := directory.Tree{Directory: source.Directory(at).
		Filter(core.DirectoryFilterOpts{Exclude: a.Ignore})}.Matching(ctx, []string{"**"})
	if err != nil {
		return nil, err
	}

	for i := range files {
		files[i] = path.Join(at, files[i])
	}

	return files, nil
}
