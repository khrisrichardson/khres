// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The functions of a Python module in pyDir, and the file beside it that states what they read
// and write.
const (
	pyDir   = "ci/[py]"
	pyLint  = "py/lint"
	pyDocs  = "py/docs-page"
	pyTest  = "py/test"
	pyFile  = pyDir + "/" + model.DataFile
	pyFiles = `functions:
  lint:
    inputs: ["**/*.py", pyproject.toml]
  docs-page:
    inputs: ["src/**/*.py"]
    network: true
    onChange: true
    outputs:
    - paths: [docs/api.md]
    - paths: [client.py]
      inModule: true
    - paths: [README.md]
      part:
        kind: Regions
        arguments: [api, usage]
    - paths: [env.yaml]
      part:
        kind: ` + modelPath + `.Field
        arguments: [image]
`
	// modelPath is the import path that the engine's kinds of part are named by.
	modelPath = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/" +
		"declaration/model"
)

// python returns a workspace with a module in Python, and contents as the file beside it.
func python(contents string) tree.Files {
	files := tree.Files{
		model.Config:                  "[modules.py]\nsource = \"" + pyDir + "\"\n",
		pyDir + "/main.py":            "import dagger\n",
		pyDir + "/uv.lock":            "",
		"src/a.py":                    "a = 1\n",
		pyDir + "/dagger-module.toml": "name = \"py\"\n\n[runtime]\nsource = \"python\"\n",
	}
	if contents != "" {
		files[pyFile] = contents
	}

	return files
}

// A module in any language declares what its functions read and write in a file of data beside
// it, and then is planned by it, as a Go module is by its source: a check that the file does not
// name still reads everything, and without the file every one does.
func TestData(t *testing.T) {
	withBuiltins(t, registered)

	source := python(pyFiles)

	got, err := Generators(t.Context(), source, nil, []string{pyDocs})
	if err != nil {
		t.Fatal(err)
	}

	want := ownership.Declarations{pyDocs: {
		Inputs: []string{"src/**/*.py"}, Network: true, OnChange: true,
		Outputs: []model.Output{
			{Paths: []string{"docs/api.md"}},
			{Paths: []string{tree.Exactly(pyDir) + "/client.py"}},
			{Kind: model.Shared, Paths: []string{"README.md"}, Part: model.Regions("api", "usage")},
			{Kind: model.Shared, Paths: []string{"env.yaml"}, Part: model.Field("image")},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Generators = %+v\nwant %+v", got, want)
	}

	all := model.Files{Inputs: model.AllFiles, History: true}
	lint := model.Files{Inputs: []string{"**/*.py", "pyproject.toml"}}

	for name, tc := range map[string]struct {
		source tree.Files
		want   ownership.Declarations
	}{
		"with the file":    {source, ownership.Declarations{pyLint: lint, pyTest: all}},
		"without the file": {python(""), ownership.Declarations{pyLint: all, pyTest: all}},
	} {
		got, err := Checks(t.Context(), tc.source, nil, []string{pyLint, pyTest}, nil)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: Checks = %+v, %v\nwant %+v", name, got, err, tc.want)
		}
	}
}

// The workspace's own file states what functions of a module read and write that it can't edit:
// one from elsewhere, or its own. What a generator from elsewhere writes in its module is left
// out, as when it declares it itself.
func TestDataOfTheWorkspace(t *testing.T) {
	withBuiltins(t, registered)

	source := python("")
	source[model.Config] += "\n[modules.remote]\nsource = \"" + remoteRef + "\"\n"
	source[model.DataFile] = "functions:\n  py/lint:\n    inputs: [a]\n" +
		"  remote/unnamed:\n    collection: " + embeds + "\n" +
		"  remote/bind:\n    inputs: []\n    outputs:\n" +
		"    - paths: [b]\n    - paths: [c]\n      inModule: true\n"

	var fetches []string

	checks, err := Checks(t.Context(), source, fetchRemote(t, &fetches),
		[]string{pyLint, remoteUnnamed, remoteUnnamed + "/check"}, nil)
	items := model.Files{Collection: embeds}

	want := ownership.Declarations{
		pyLint: {Inputs: []string{"a"}}, remoteUnnamed: items, remoteUnnamed + "/check": items,
	}
	if err != nil || !reflect.DeepEqual(checks, want) {
		t.Errorf("Checks = %+v, %v\nwant %+v", checks, err, want)
	}

	generators, err := Generators(t.Context(), source, fetchRemote(t, &fetches),
		[]string{remoteBind})
	want = ownership.Declarations{remoteBind: {Outputs: []model.Output{{Paths: []string{"b"}}}}}

	if err != nil || !reflect.DeepEqual(generators, want) {
		t.Errorf("Generators = %+v, %v\nwant %+v", generators, err, want)
	}
}

// A function is built from the file that states what it reads and writes, so a change to the
// file affects it. A module in a language that no registered SDK writes is built from every file
// of its directory, so a change to its code does too.
func TestDataIsCode(t *testing.T) {
	withBuiltins(t, map[string]SDK{goName: {Generator: goSDK, Code: []string{ownGo}}})

	source := python(pyFiles)
	source[model.Config] += "\n[modules.remote]\nsource = \"" + remoteRef + "\"\n"
	source[model.DataFile] = "functions:\n  remote/a:\n    inputs: [a]\n  py/test:\n    inputs: [a]\n"

	got, err := CheckCode(t.Context(), source, []string{pyLint, pyTest, "remote/a", "remote/b"})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{pyLint, pyTest} {
		if matched, err := source.Matching(t.Context(), got[name]); err != nil ||
			!slices.Contains(matched, pyDir+"/main.py") {
			t.Errorf("%s is built from %q, %v, want main.py among them", name, matched, err)
		}
	}

	for name, want := range map[string][]string{
		pyLint: {pyFile}, pyTest: {model.DataFile}, "remote/a": {model.DataFile}, "remote/b": nil,
	} {
		for _, file := range []string{pyFile, model.DataFile} {
			if slices.Contains(got[name], tree.Exactly(file)) != slices.Contains(want, file) {
				t.Errorf("%s is built from %v, want %v of the files of data", name, got[name], want)
			}
		}
	}
}

// What a file of data can't mean is refused, by its name and line.
func TestDataRefuses(t *testing.T) {
	const at = pyFile + ":2: lint: "

	lint := func(contents string) string { return "functions:\n  lint:\n" + contents }

	for name, tc := range map[string]struct{ contents, says string }{
		"an unknown field":   {lint("    input: [a]\n"), "line 3: field input not found"},
		"a second name":      {lint("    inputs: [a]\n  lint:\n    inputs: [b]\n"), "line 4: "},
		"two spellings":      {lint("    inputs: [a]\n  Lint:\n    inputs: [b]\n"), pyFile + ":4"},
		"no functions":       {"functions: {}\n", "it declares no functions"},
		"a second document":  {pyFiles + "---\nfunctions: {}\n", "more than one document"},
		"a module's name":    {"functions:\n  py/lint:\n    inputs: [a]\n", pyFile + ":2: \"py/lint\""},
		"a brace":            {lint("    inputs: [\"{a,b}\"]\n"), at + "reads {a,b}"},
		"nothing":            {"functions:\n  lint:\n", at + "it states no inputs"},
		"no field":           {"functions:\n  lint: {}\n", at + "it states no inputs"},
		"blank inputs":       {lint("    inputs:\n    network: true\n"), at + "it states no inputs"},
		"outputs alone":      {lint("    outputs:\n    - paths: [a]\n"), at + "it states no inputs"},
		"a leading slash":    {lint("    inputs: [b, /src/a.py]\n"), at + "names /src/a.py, which"},
		"a path from there":  {lint("    inputs: [../../src/a.py]\n"), at + "names ../../src/a.py"},
		"the root":           {lint("    inputs: [.]\n"), at + "names ., which"},
		"only what it lacks": {lint("    inputs: [\"!a\", \"!b\"]\n"), at + "reads !a, !b alone"},
		"a stand-in":         {lint("    inputs: [\"none:such\"]\n"), at + "none:such: registered by"},
		"a collection":       {lint("    collection: none:such\n"), at + "none:such: registered by"},
		"no paths": {
			lint("    inputs: []\n    outputs:\n    - beside: a\n"), at + "output 1 has no paths",
		},
		"an unknown kind":     {kindOf("Rows"), at + "output 1: \"Rows\" is no kind of part"},
		"another's kind":      {kindOf("example.com/x.Rows"), at + "output 1: \"example.com/x.Rows\""},
		"too many arguments":  {kindOf("Cleanup\n        arguments: [a]"), at + "output 1: Cleanup: "},
		"a floor of no order": {kindOf("Field\n      floor: true"), at + "output 1: a floor of"},
		"a floor of no part": {
			lint("    inputs: []\n    outputs:\n    - paths: [a]\n      floor: true\n"),
			at + "output 1: a floor of",
		},
	} {
		_, err := Checks(t.Context(), python(tc.contents), nil, []string{pyLint}, nil)
		if err == nil || !strings.Contains(err.Error(), tc.says) ||
			!strings.Contains(err.Error(), pyFile) {
			t.Errorf("%s: Checks = %v\nwant an error of %s saying %s", name, err, pyFile, tc.says)
		}
	}
}

// A function that reads no file of the workspace says so, and one that reads others than some says
// first which those are of.
func TestDataInputs(t *testing.T) {
	for stated, want := range map[string]model.Files{
		"inputs: []":               {},
		"inputs: [\"**\", \"!a\"]": {Inputs: []string{"**", "!a"}},
		"inputs: [./a, b/../c]":    {Inputs: []string{"./a", "b/../c"}},
		"collection: " + embeds:    {Collection: embeds},
	} {
		source := python("functions:\n  lint:\n    " + stated + "\n")

		got, err := Checks(t.Context(), source, nil, []string{pyLint}, nil)
		if err != nil || !reflect.DeepEqual(got, ownership.Declarations{pyLint: want}) {
			t.Errorf("%s: Checks = %+v, %v\nwant %+v", stated, got, err, want)
		}
	}
}

// A module at the root of its repository has its file there, which is the workspace's own too. Its
// functions have their names alone in it, which hold where the module is pinned, and where it is
// local as well.
func TestDataAtTheRoot(t *testing.T) {
	const (
		stated = "functions:\n  one:\n    inputs: [a]\n    outputs:\n    - paths: [b]\n"
		one    = "render/one"
	)

	module := tree.Files{
		manifest: "name = \"render\"\n\n[runtime]\nsource = \"python\"\n", "main.py": "",
		model.DataFile: stated,
	}
	fetch := func(context.Context, string) (tree.Tree, string, error) { return module, ".", nil }

	local := maps.Clone(module)
	local[model.Config] = "[modules.render]\nsource = \".\"\n"

	pinned := tree.Files{model.Config: "[modules.render]\nsource = \"" + remoteRef + "\"\n"}
	want := ownership.Declarations{one: {
		Inputs: []string{"a"}, Outputs: []model.Output{{Paths: []string{"b"}}},
	}}

	for name, source := range map[string]tree.Files{"pinned": pinned, "local": local} {
		got, err := Generators(t.Context(), source, fetch, []string{one})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: Generators = %+v, %v\nwant %+v", name, got, err, want)
		}
	}

	_, misnamed, err := DataFiles(t.Context(), local, []string{one})
	if err != nil || misnamed != nil {
		t.Errorf("DataFiles = %+v, %v, want no name that is no function's", misnamed, err)
	}

	local[model.DataFile] += "  gone:\n    inputs: [a]\n  render/gone:\n    inputs: [a]\n"

	_, misnamed, err = DataFiles(t.Context(), local, []string{one})
	if err != nil || len(misnamed) != 2 {
		t.Errorf("DataFiles = %+v, %v, want the two names that are no function's", misnamed, err)
	}

	local[model.DataFile] = stated + "  render/one:\n    inputs: [a]\n"
	if _, err := Generators(t.Context(), local, fetch, []string{one}); err == nil ||
		!strings.Contains(err.Error(), "is declared twice") {
		t.Errorf("of two names for one function: %v", err)
	}
}

// kindOf returns a file of data that states one part of kind.
func kindOf(kind string) string {
	return "functions:\n  lint:\n    inputs: []\n    outputs:\n" +
		"    - paths: [a]\n      part:\n        kind: " + kind + "\n"
}

// A function that is declared in two places is refused, and told which one to delete: what the
// workspace states, once the module states it itself.
func TestDataTwice(t *testing.T) {
	withBuiltins(t, registered)

	twice := python(pyFiles)
	twice[model.DataFile] = "functions:\n  py/lint:\n    inputs: [a]\n"

	remote := maps.Clone(consumer)
	remote[model.DataFile] = "functions:\n  " + remoteWorkflows + ":\n    inputs: [a]\n"

	short := python("")
	short[model.DataFile] = "functions:\n  lint:\n    inputs: [a]\n"

	var fetches []string

	for name, tc := range map[string]struct {
		source      tree.Files
		check, says string
	}{
		"beside the module too": {
			twice, pyLint, "py/lint is declared twice, by its module at " + pyFile + ":2 and at " +
				model.DataFile + ":2: delete the second",
		},
		"in Go too": {
			remote, remoteWorkflows, "remote/workflows is declared twice, in its module's Go " +
				"source and at " + model.DataFile + ":2: delete the second",
		},
		"with no module": {short, pyLint, model.DataFile + ":2: \"lint\" is not <module>/<function>"},
	} {
		_, err := Checks(t.Context(), tc.source, fetchRemote(t, &fetches), []string{tc.check}, nil)
		if err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: Checks = %v\nwant %s", name, err, tc.says)
		}
	}
}

// The published schema has each field that a file of data has, and no other, and its form is
// what the reader takes.
func TestSchema(t *testing.T) {
	contents, err := os.ReadFile("declarations.schema.json")
	if err != nil {
		t.Fatal(err)
	}

	var schema schemaOf
	if err := json.Unmarshal(contents, &schema); err != nil {
		t.Fatal(err)
	}

	function := schema.Properties["functions"].Additional
	output := function.Properties["outputs"].Items
	part := output.Properties["part"]

	for _, tc := range []struct {
		of    reflect.Type
		names []string
	}{
		{reflect.TypeFor[dataFile](), slices.Sorted(maps.Keys(schema.Properties))},
		{reflect.TypeFor[dataFiles](), slices.Sorted(maps.Keys(function.Properties))},
		{reflect.TypeFor[dataOutput](), slices.Sorted(maps.Keys(output.Properties))},
		{reflect.TypeFor[dataPart](), slices.Sorted(maps.Keys(part.Properties))},
	} {
		var fields []string
		for field := range tc.of.Fields() {
			fields = append(fields, field.Tag.Get("yaml"))
		}

		slices.Sort(fields)

		if !slices.Equal(fields, tc.names) {
			t.Errorf("the schema has %v of %s, want %v", tc.names, tc.of, fields)
		}
	}
}

// schemaOf is what TestSchema reads of a JSON schema.
type schemaOf struct {
	Properties map[string]*schemaOf `json:"properties"`
	Items      *schemaOf            `json:"items"`
	Additional *additional          `json:"additionalProperties"`
}

// additional is a schema's additionalProperties: a schema, or false, which has no properties.
type additional struct{ schemaOf }

// UnmarshalJSON reads false as a schema of no properties.
func (a *additional) UnmarshalJSON(contents []byte) error {
	if string(contents) == "false" {
		return nil
	}

	if err := json.Unmarshal(contents, &a.schemaOf); err != nil {
		return fmt.Errorf("read a schema: %w", err)
	}

	return nil
}

// TestDataFloor checks that a file of data may floor a field of a kind that orders its values.
func TestDataFloor(t *testing.T) {
	contents := strings.NewReplacer(
		"lint:", pyLint+":", "      part:", "      floor: true\n      part:",
	).Replace(kindOf("IntegerField"))

	declared, err := parseData(model.DataFile, contents, false)
	if err != nil {
		t.Fatal(err)
	}

	if outputs := declared[pyLint].files.Outputs; len(outputs) != 1 || !outputs[0].Floor {
		t.Errorf("parseData = %+v, want one floor", outputs)
	}
}
