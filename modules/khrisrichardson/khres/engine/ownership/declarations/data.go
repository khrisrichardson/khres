// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// dataFile is a model.DataFile: what functions read and write, stated as data, for a module
// in any language. Its fields are those of model.Files.
type dataFile struct {
	Functions map[string]dataFiles `yaml:"functions"`
}

// dataFiles is a model.Files as a dataFile states it.
type dataFiles struct {
	// Inputs is nil when the file states none, which is not the same as stating that there are none.
	Inputs        *[]string    `yaml:"inputs"`
	Outputs       []dataOutput `yaml:"outputs"`
	Network       bool         `yaml:"network"`
	OnChange      bool         `yaml:"onChange"`
	DaggerModules bool         `yaml:"daggerModules"`
	History       bool         `yaml:"history"`
	Collection    string       `yaml:"collection"`
}

// dataOutput is a model.Output as a dataFile states it: one with a Part is Shared, and one
// without is Exclusive.
type dataOutput struct {
	Paths    []string  `yaml:"paths"`
	InModule bool      `yaml:"inModule"`
	Beside   string    `yaml:"beside"`
	Part     *dataPart `yaml:"part"`
	Floor    bool      `yaml:"floor"`
}

// dataPart is a model.Part as a dataFile states it: the constructor of its kind, and what
// that is called with. The constructor is named as Go names it, its package's import path,
// a dot and its name, or by its name alone when it is the engine's.
type dataPart struct {
	Kind      string   `yaml:"kind"`
	Arguments []string `yaml:"arguments"`
}

// stated is what a dataFile declares for a function: in which file, and on which line.
type stated struct {
	files model.Files
	file  string
	line  int
}

// at returns where s is, as file:line.
func (s *stated) at() string { return fmt.Sprintf("%s:%d", s.file, s.line) }

// data returns what the DataFile at file in source states, by the name it states it for, and
// nothing when there is no such file.
func data(ctx context.Context, source tree.Tree, file string) (map[string]stated, error) {
	there, err := source.Exists(ctx, file)
	if err != nil || !there {
		return nil, err
	}

	contents, err := source.Contents(ctx, file)
	if err != nil {
		return nil, err
	}

	// The workspace's own file is beside a module too, when one is at its root.
	atRoot := false
	if file == model.DataFile {
		if atRoot, err = source.Exists(ctx, manifest); err != nil {
			return nil, err
		}
	}

	return parseData(file, contents, atRoot)
}

// parseData returns what contents, those of the DataFile at file, state. It fails on a field
// the form does not have, a second document, a stand-in or a kind of part that nothing
// registers, a function with no inputs stated, and a pattern that can match no file. atRoot is
// whether a module is in the directory of the workspace's own.
func parseData(file, contents string, atRoot bool) (map[string]stated, error) {
	var doc dataFile

	decoder := yaml.NewDecoder(strings.NewReader(contents))
	decoder.KnownFields(true)

	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	if err := decoder.Decode(&dataFile{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read %s: it holds more than one document", file)
	}

	if len(doc.Functions) == 0 {
		return nil, fmt.Errorf("read %s: it declares no functions", file)
	}

	lines, err := functionLines(contents)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	out := make(map[string]stated, len(doc.Functions))

	for _, name := range slices.Sorted(maps.Keys(doc.Functions)) {
		of := doc.Functions[name]
		function := stated{file: file, line: lines[name]}

		if err := nameIn(file, name, atRoot); err != nil {
			return nil, fmt.Errorf("%s: %w", function.at(), err)
		}

		files, err := of.files()
		if err == nil {
			err = discovery.Unregistered(append(slices.Clone(files.Inputs), collectionOf(files)...))
		}

		if err == nil {
			err = matchable(files)
		}

		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", function.at(), name, err)
		}

		function.files = files
		out[name] = function
	}

	return out, nil
}

// nameIn returns an error unless name is the form in which the DataFile at file names a
// function: <module>/<function> in the workspace's own, and <function> beside a module, which
// the workspace's own is when atRoot says that one is there.
func nameIn(file, name string, atRoot bool) error {
	module, fn, ok := strings.Cut(name, "/")
	if atRoot && !ok {
		return nil
	}

	switch {
	case file != model.DataFile && ok:
		return fmt.Errorf("%q is not the name of a function alone, as a file beside its module "+
			"has it", name)
	case file == model.DataFile && (!ok || module == "" || fn == "" || strings.Contains(fn, "/")):
		return fmt.Errorf("%q is not <module>/<function>, as the workspace's file has it", name)
	default:
		return nil
	}
}

// collectionOf returns the stand-in of the collection of files, when it has one.
func collectionOf(files model.Files) []string {
	if files.Collection == "" {
		return nil
	}

	return []string{files.Collection}
}

// functionLines returns the line of each function that contents, a dataFile's, names.
func functionLines(contents string) (map[string]int, error) {
	var doc struct {
		Functions yaml.Node `yaml:"functions"`
	}

	if err := yaml.NewDecoder(bytes.NewBufferString(contents)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("find its functions: %w", err)
	}

	out := map[string]int{}

	// A mapping's nodes are each key, then its value.
	for pair := range slices.Chunk(doc.Functions.Content, 2) {
		out[pair[0].Value] = pair[0].Line
	}

	return out, nil
}

// errNoInputs is why a function that states no inputs is refused: no change but one to its own
// code would run it, where a function that the file doesn't name runs for every change.
var errNoInputs = errors.New("it states no inputs: list what it reads, or state inputs: [] when " +
	"it reads no file of the workspace")

// files returns d as the model has it.
func (d *dataFiles) files() (model.Files, error) {
	if d.Inputs == nil && d.Collection == "" {
		return model.Files{}, errNoInputs
	}

	var inputs []string
	if d.Inputs != nil && len(*d.Inputs) > 0 {
		inputs = *d.Inputs
	}

	out := model.Files{
		Inputs: inputs, Network: d.Network, OnChange: d.OnChange, DaggerModules: d.DaggerModules,
		History: d.History, Collection: d.Collection,
	}

	for i := range d.Outputs {
		o := &d.Outputs[i]
		if len(o.Paths) == 0 {
			return model.Files{}, fmt.Errorf("output %d has no paths", i+1)
		}

		output := model.Output{Paths: o.Paths, InModule: o.InModule, Beside: o.Beside, Floor: o.Floor}

		if o.Part != nil {
			part, err := o.Part.part()
			if err != nil {
				return model.Files{}, fmt.Errorf("output %d: %w", i+1, err)
			}

			output.Kind, output.Part = model.Shared, part
		}

		if err := output.Validate(); err != nil {
			return model.Files{}, fmt.Errorf("output %d: %w", i+1, err)
		}

		out.Outputs = append(out.Outputs, output)
	}

	return out, nil
}

// part returns the Part that p's constructor makes of its arguments.
func (p *dataPart) part() (model.Part, error) {
	key := model.PartKey{ImportPath: reflect.TypeFor[model.Part]().PkgPath(), Name: p.Kind}

	// The name follows the last dot, and an import path with no slash after it has one too.
	if dot := strings.LastIndex(p.Kind, "."); dot >= 0 {
		key = model.PartKey{ImportPath: p.Kind[:dot], Name: p.Kind[dot+1:]}
	}

	constructor, ok := model.RegisteredPart(key)
	if !ok {
		return model.Part{}, fmt.Errorf("%q is no kind of part that a package this process "+
			"imports registers", p.Kind)
	}

	args := make([]reflect.Value, 0, len(p.Arguments))
	for _, a := range p.Arguments {
		args = append(args, reflect.ValueOf(a))
	}

	made, err := construct(constructor, args, false)
	if err != nil {
		return model.Part{}, fmt.Errorf("%s: %w", p.Kind, err)
	}

	part, _ := reflect.TypeAssert[model.Part](made)

	return part, nil
}

// dataOf returns what the DataFiles state of each of functions, which hold the directory of
// each one's module in source, by its name. given is
// what the DataFile of the workspace that installs them states, by <module>/<function>. One that
// both state is an error. The file beside a module at the root of source is source's own, where
// the module's functions have their names alone.
func dataOf(
	ctx context.Context, source tree.Tree, functions map[string]string, given map[string]stated,
) (map[string]stated, error) {
	out := map[string]stated{}
	beside := map[string]map[string]stated{}

	for _, name := range slices.Sorted(maps.Keys(functions)) {
		dir := functions[name]

		if _, ok := beside[dir]; !ok {
			found, err := data(ctx, source, path.Join(dir, model.DataFile))
			if err != nil {
				return nil, err
			}

			beside[dir] = found
		}

		module, fn, _ := strings.Cut(name, "/")

		own, err := statedFor(beside[dir], "", fn)
		if err != nil {
			return nil, err
		}

		root, err := statedFor(given, module+"/", fn)
		if err != nil {
			return nil, err
		}

		switch {
		case own != nil && root != nil:
			return nil, fmt.Errorf("%s is declared twice, by its module at %s and at %s: "+
				"delete the second", name, own.at(), root.at())
		case own != nil:
			out[name] = *own
		case root != nil:
			out[name] = *root
		}
	}

	return out, nil
}

// statedFor returns what all states for the function Dagger names fn, whose names there start
// with prefix, or nil. As with a Go declaration, what a collection declares holds for the check
// of its items: modules for modules/lint. Two names for one function are an error.
func statedFor(all map[string]stated, prefix, fn string) (*stated, error) {
	var found *stated

	for _, name := range slices.Sorted(maps.Keys(all)) {
		own, ok := strings.CutPrefix(name, prefix)
		if !ok || !states(own, fn) {
			continue
		}

		of := all[name]
		if found != nil {
			return nil, fmt.Errorf("%s%s is declared twice: %s and %s",
				prefix, fn, found.at(), of.at())
		}

		found = &of
	}

	return found, nil
}

// states reports whether name, as a dataFile has it, is that of the function Dagger names fn, or
// of the collection whose items fn checks.
func states(name, fn string) bool {
	collection, _, _ := strings.Cut(fn, "/")

	return named(strings.ReplaceAll(name, "-", ""), collection)
}

// withData adds to out, what Go source declares for functions, what the DataFiles state for
// them, as dataOf returns it. One that both declare is an error.
func withData(
	ctx context.Context, source tree.Tree, functions map[string]string, given map[string]stated,
	out ownership.Declarations,
) error {
	found, err := dataOf(ctx, source, functions, given)
	if err != nil {
		return err
	}

	for _, name := range slices.Sorted(maps.Keys(found)) {
		of := found[name]

		if _, ok := out[name]; ok {
			return fmt.Errorf("%s is declared twice, in its module's Go source and at %s: "+
				"delete the second", name, of.at())
		}

		out[name] = of.files
	}

	return nil
}
