// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// consumer is a workspace that pins remote, config's module from elsewhere,
// and holds none of its source.
var consumer = tree.Files{
	model.Config:                   config,
	".github/workflows/ci.yaml":    "on: push\n",
	"unrelated/notes/README.md":    "# Notes\n",
	".github/actions/a/action.yml": "runs: {}\n",
}

// remoteDir is remote's directory in its own repository, and remoteWorkflows
// the check of remote that reads the consumer's workflows.
const (
	remoteDir       = "cmd/r"
	remoteWrite     = "remote/write"
	remoteWorkflows = "remote/workflows"
	remotePlanted   = "remote/planted"
	remoteUnnamed   = "remote/unnamed"
	remoteBind      = "remote/bind"
)

// remoteFiles is the source of remote's repository at remoteRef: a check that
// reads the consumer's workflows, a generator that reads them, and one that
// writes, each declared as a local module declares it; and a check that takes no
// workspace, and one that takes it and declares nothing.
var remoteFiles = map[string]string{
	"cmd/r/go.mod": "module example.com/r\n",
	"cmd/r/main.go": `package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/r/internal/dagger"
)

var workflowsFiles = declaration.Files{
	Inputs: []string{".github/actions/**", ".github/workflows/*.yaml"},
}

var genFiles = declaration.Files{Inputs: []string{".github/workflows/*.yaml"}}

var writeFiles = declaration.Files{
	Outputs: []declaration.Output{
		{Kind: declaration.Exclusive, Paths: []string{"**/out.txt"}},
		{Kind: declaration.Exclusive, Paths: []string{"own.gen.go"}, InModule: true},
	},
}

type Remote struct{}

func (*Remote) Planted(ctx context.Context) error { return nil }

func (*Remote) Unnamed(ctx context.Context, ws *dagger.Workspace) error { return nil }
`,
}

// remoteTree is remoteFiles with the declaration package's source, which its
// declarations import, at the declaration package's place in the repository.
func remoteTree(t *testing.T) tree.Files {
	t.Helper()

	files := tree.Files{}
	maps.Copy(files, remoteFiles)

	root := os.DirFS(pkgDir)

	files[path.Join(path.Dir(libraryDir), "go.mod")] = readFile(t, root, "go.mod")

	err := fs.WalkDir(root, "declaration", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".go") ||
			strings.HasSuffix(name, "_test.go") {
			return err
		}

		files[path.Join(path.Dir(libraryDir), name)] = readFile(t, root, name)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// readFile returns name of root.
func readFile(t *testing.T, root fs.FS, name string) string {
	t.Helper()

	b, err := fs.ReadFile(root, name)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// fetchRemote returns a Fetch that returns remoteTree for remoteRef, counting
// each fetch in fetches, and fails for any other ref.
func fetchRemote(t *testing.T, fetches *[]string) Fetch {
	t.Helper()

	source := remoteTree(t)

	return func(_ context.Context, ref string) (tree.Tree, string, error) {
		*fetches = append(*fetches, ref)
		if ref != remoteRef {
			return nil, "", fs.ErrNotExist
		}

		return source, remoteDir, nil
	}
}

// A check of a module from elsewhere declares what it reads in the module's
// own source, as fetched: its patterns name the consumer's files, as a local
// module's do, and the module is fetched once.
func TestChecksPinned(t *testing.T) {
	var fetches []string

	got, err := Checks(t.Context(), consumer, fetchRemote(t, &fetches),
		[]string{remoteWorkflows, remotePlanted, remoteUnnamed}, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := ownership.Declarations{
		remoteWorkflows: {Inputs: []string{".github/actions/**", ".github/workflows/*.yaml"}},
		remotePlanted:   {},
		remoteUnnamed:   {Inputs: model.AllFiles, History: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Checks = %v, want %v", got, want)
	}

	if !slices.Equal(fetches, []string{remoteRef}) {
		t.Errorf("fetched %v, want %s once", fetches, remoteRef)
	}

	matched, err := consumer.Matching(t.Context(), got[remoteWorkflows].Inputs)
	if err != nil {
		t.Fatal(err)
	}

	reads := []string{".github/actions/a/action.yml", ".github/workflows/ci.yaml"}
	if !slices.Equal(matched, reads) {
		t.Errorf("remote/workflows reads %v of the consumer, want %v", matched, reads)
	}
}

// A check that declares no Files reads nothing only when its module shows that it takes
// nothing of the workspace. Any other reads all of it.
func TestChecksUndeclared(t *testing.T) {
	const (
		imports = "\nimport (\n\t\"context\"\n\n\t\"dagger/m/internal/dagger\"\n)\n"

		check  = "\nfunc (*M) Check(ctx context.Context) error { return nil }\n"
		itself = "\nfunc (*M) Items() *Items { return nil }\n"
		taking = "\nfunc (*M) Items(ws *dagger.Workspace) *Items { return nil }\n"
		reads  = "\nfunc (*M) Check(ws *dagger.Workspace) error { return nil }\n"
		value  = "\nfunc (*M) Check(ws Workspace) error { return nil }\n"
		opened = "\nfunc New(ws *dagger.Workspace) *M { return nil }\n"
		strict = "\nfunc New(strict bool) *M { return nil }\n"
		rooted = "(\n\t// The source.\n\t// +defaultPath=\"/\"\n\tsource *dagger.Directory,\n) *M {}\n"
		build  = "\nfunc (*M) Build" + rooted
		given  = "\nfunc New(\n\t// +optional\n\tsource *dagger.Directory,\n) *M { return nil }\n"
		listed = "\nfunc New(logins []*dagger.Secret, names ...string) *M { return nil }\n"
		asked  = "\nfunc open() *dagger.File { return dag.CurrentWorkspace().File(\"a\") }\n"
		level  = "\ntype Level string\n\nfunc New(level Level) *M { return nil }\n"
		space  = "\ntype space = dagger.Workspace\n\ntype place space\n"
		placed = "\nfunc (*M) Check(ws *place) error { return nil }\n"
		others = "\nfunc New(thing *other.Thing) *M { return nil }\n"
		itsOwn = "\ntype loop *loop\n\nfunc New(l loop) *M { return nil }\n"
		helper = "\nfunc check(run *sarif.Run) error { return nil }\n"
		inline = "\nfunc New(f interface{ Name() string }) *M { return nil }\n"
		named  = "check"
		item   = "items/check"
	)

	for name, tc := range map[string]struct {
		source, check string
		want          bool
	}{
		"takes none":              {check, named, false},
		"another takes it":        {check + taking, named, false},
		"an initialism":           {strings.ReplaceAll(check, "Check", "CheckSBOM"), "check-sbom", false},
		"takes a workspace":       {reads, named, true},
		"takes it by value":       {value, named, true},
		"another type's takes it": {reads + strings.ReplaceAll(check, "*M", "*N"), named, true},
		"New takes one":           {check + opened, named, true},
		"New takes a setting":     {check + strict, named, false},
		"a default path":          {check + "\nfunc New" + rooted, named, true},
		"a later default path":    {check + build, named, false},
		"an earlier default path": {build + check, named, false},
		"a setting's directory":   {check + given, named, false},
		"lists":                   {check + listed, named, false},
		"asks for the workspace":  {check + asked, named, true},
		"a type of its own":       {check + level, named, false},
		"a helper of its name":    {check + helper, named, false},
		"only such a helper":      {helper, named, true},
		"another name for one":    {placed + space, named, true},
		"another package's type":  {check + others, named, true},
		"a type that is itself":   {check + itsOwn, named, true},
		"a type with no name":     {check + inline, named, true},
		"an item":                 {check + itself, item, false},
		"an item of a workspace":  {check + taking, item, true},
		"an item of a field":      {check, item, true},
		"none of the name":        {itself, named, true},
		"a file the build omits":  {"", "left", true},
		"another language's file": {"", named, true},
	} {
		source := tree.Files{
			model.Config:                      "[modules.m]\nsource = \"m\"\n",
			"m/main.go":                       mainGo + imports + tc.source,
			"m/other_windows.go":              "package main\n\nfunc (*M) Left() error { return nil }\n",
			"m/main.dang":                     "type M {}\n",
			"m/main_test.go":                  "package main\n\nvar _ = dag.CurrentWorkspace\n",
			"mm/main.go":                      "package main\n\nvar _ = dag.CurrentWorkspace\n",
			"m/internal/dagger/dagger.gen.go": "package dagger\n\nfunc CurrentWorkspace() {}\n",
		}

		got, err := Checks(t.Context(), source, nil, []string{"m/" + tc.check}, nil)

		want := ownership.Declarations{"m/" + tc.check: {}}
		if tc.want {
			want["m/"+tc.check] = model.Files{Inputs: []string{"**"}, History: true}
		}

		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: Checks = %+v, %v, want %+v", name, got, err, want)
		}
	}
}

// A check of a module dagger.toml does not record declares nothing, so Checks
// refuses it, as a failed fetch of a pinned module's source fails it.
func TestChecksPinnedRefuses(t *testing.T) {
	var fetches []string

	_, err := Checks(t.Context(), consumer, fetchRemote(t, &fetches), []string{"unknown/c"}, nil)
	if err == nil || !strings.Contains(err.Error(), "unknown/c") {
		t.Errorf("Checks = %v, want unknown/c refused", err)
	}

	failing := func(context.Context, string) (tree.Tree, string, error) {
		return nil, "", fs.ErrNotExist
	}

	_, err = Checks(t.Context(), consumer, failing, []string{remoteWorkflows}, nil)
	if err == nil || !strings.Contains(err.Error(), remoteRef) {
		t.Errorf("Checks = %v, want the fetch of %s failed", err, remoteRef)
	}
}

// A generator of a module from elsewhere declares what it reads and writes in the module's
// own source. What it writes in the module itself is placed only in a workspace that holds one
// there.
func TestGeneratorsPinned(t *testing.T) {
	withBuiltins(t, registered)

	var fetches []string

	got, err := Generators(t.Context(), consumer, fetchRemote(t, &fetches), []string{"remote/gen"})
	if err != nil {
		t.Fatal(err)
	}

	want := ownership.Declarations{"remote/gen": {Inputs: []string{".github/workflows/*.yaml"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Generators = %v, want %v", got, want)
	}

	fork := maps.Clone(consumer)
	fork[remoteDir+"/dagger-module.toml"] = "name = \"r\"\n"

	for _, tt := range []struct {
		workspace tree.Files
		want      []string
	}{
		{consumer, []string{"**/out.txt"}},
		{fork, []string{"**/out.txt", remoteDir + "/own.gen.go"}},
	} {
		got, err := Generators(
			t.Context(), tt.workspace, fetchRemote(t, &fetches), []string{remoteWrite})
		if err != nil {
			t.Fatal(err)
		}

		var paths []string
		for _, o := range got[remoteWrite].Outputs {
			paths = append(paths, o.Paths...)

			if o.InModule {
				t.Errorf("%v is not placed", o.Paths)
			}
		}

		if !slices.Equal(paths, tt.want) {
			t.Errorf("remote/write writes %v, want %v", paths, tt.want)
		}
	}
}

// What a generator of the workspace's own module writes in that module is in the module's
// directory.
func TestGeneratorsPlaced(t *testing.T) {
	withBuiltins(t, registered)

	source := remoteTree(t)
	source[model.Config] = "[modules.remote]\nsource = \"" + remoteDir + "\"\n"

	got, err := Generators(t.Context(), source, nil, []string{remoteWrite})
	if err != nil {
		t.Fatal(err)
	}

	outputs := got[remoteWrite].Outputs
	if len(outputs) != 2 || !slices.Equal(outputs[1].Paths, []string{remoteDir + "/own.gen.go"}) {
		t.Errorf("remote/write writes %v, want its own file in %s", outputs, remoteDir)
	}
}

// A function of a module from elsewhere is built from what its pin in
// dagger.toml names, so it is built from dagger.toml.
func TestCodePinned(t *testing.T) {
	withBuiltins(t, registered)

	got, err := Code(t.Context(), consumer, []string{remoteWorkflows})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{model.Config}; !slices.Equal(got[remoteWorkflows], want) {
		t.Errorf("Code = %v, want %v", got, want)
	}
}

// A package below a module's own may ask for the workspace too, so a check of that module
// that declares nothing reads everything. One in a module whose name only starts alike does
// not count.
func TestChecksAskBelow(t *testing.T) {
	source := tree.Files{
		model.Config:              "[modules.m]\nsource = \"m\"\n\n[modules.n]\nsource = \"n\"\n",
		"m/main.go":               "package main\n\nfunc (*M) Check() error { return nil }\n",
		"n/main.go":               "package main\n\nfunc (*N) Check() error { return nil }\n",
		"n/internal/open/open.go": "package open\n\nfunc Open() { dag.CurrentWorkspace() }\n",
	}

	got, err := Checks(t.Context(), source, nil, []string{"m/check", "n/check"}, nil)
	want := ownership.Declarations{
		"m/check": {}, "n/check": {Inputs: model.AllFiles, History: true},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Checks = %+v, %v, want %+v", got, err, want)
	}
}

// A module at the workspace's root holds every file.
func TestHoldsAny(t *testing.T) {
	for dir, want := range map[string]bool{
		".": true, "a": true, "a/b": true, "a/bc": false, "b": false,
	} {
		if got := holdsAny(dir, []string{"a/b/c.go"}); got != want {
			t.Errorf("holdsAny(%q) = %v, want %v", dir, got, want)
		}
	}
}
