// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// Files is what a generator reads and what it writes, declared as a COSI
// controller declares its inputs and outputs: what it reads decides which
// changes wake it, and what it writes is checked against every change it makes,
// so every file, and every part of a file generators share, has one owner, and
// the workspace a run of generators ends at does not depend on the order they
// ran in. Paths are Dagger's include patterns, which the engine matches, so a
// pattern means here what it means to the filter a generator reads through.
type Files struct {
	// Inputs are the patterns of the files it reads, besides those it writes.
	Inputs []string
	// Outputs are what it writes, which it reads too: a diff is the
	// change to the files it writes, and a part is written within its
	// file.
	Outputs []Output
	// Network is true for a generator whose output follows the network, such as
	// one that resolves the newest version of something: no change wakes it, so
	// it runs only when asked to.
	Network bool
	// ChangeWakes is true for a Network generator whose output follows its
	// inputs too, such as one that checks what the workspace pins against the
	// network: a change to what it reads wakes it as it wakes any other. A
	// reconcile runs a Network generator at most once, so one that a change
	// wakes, and the generators its own change wakes, form no cycle.
	ChangeWakes bool
	// DaggerModules is true for one that reads the workspace's Dagger modules,
	// through Artifacts: it reads what DaggerModules lists.
	DaggerModules bool
	// History is true for one that reads the Git history, through Git: every
	// change reaches it, since a change is a commit.
	History bool
	// Covered is true for a check whose analysis another workflow runs in CI
	// already, such as one that uploads its results to code scanning, which the
	// declaration names: reconcile plan leaves the check out of CI's jobs, and
	// a local dagger check still runs it, to fail before a push.
	Covered bool
	// Collection names the collection of a check that runs once for each of
	// its items, such as the Go modules of the workspace, by the stand-in of
	// the Discovery that finds them, which the package owning the collection
	// registers: an item reads what that Discovery finds it reads, besides
	// Inputs.
	Collection string
}

// AllFiles is every file of the workspace.
var AllFiles = []string{"**"}

// GoPackages are what loading the workspace's Go packages reads: their Go
// files and modules, and the files they embed.
var GoPackages = []string{GoSources, GoMods, GoSums, GoEmbeds}

// A GoLayout is where a workspace's Go code lies: the directories of its Go
// modules, of those that are Dagger modules, and of its Go packages, each
// sorted.
type GoLayout struct {
	Modules       []string
	DaggerModules []string
	Packages      []string
}

// GoLayoutOf returns where the Go code of source lies, from its go.mod files
// outside a vendor directory, its dagger.toml and its Go files.
func GoLayoutOf(ctx context.Context, source tree.Tree) (GoLayout, error) {
	var l GoLayout
	for _, d := range []struct {
		pattern string
		dirs    *[]string
	}{
		{GoMods, &l.Modules}, {GoSources, &l.Packages},
	} {
		files, err := source.Glob(ctx, d.pattern)
		if err != nil {
			return GoLayout{}, err
		}

		for _, f := range files {
			if d.pattern == GoMods && vendored(f) {
				continue
			}

			*d.dirs = append(*d.dirs, path.Dir(f))
		}

		slices.Sort(*d.dirs)
		*d.dirs = slices.Compact(*d.dirs)
	}

	var err error
	if l.DaggerModules, err = daggerModuleDirsIn(ctx, source); err != nil {
		return GoLayout{}, err
	}

	return l, nil
}

// GoPackagesBelow returns the patterns of what loading the Go packages of the
// module at each of dirs reads, as layout lays them out: GoPackages, rooted at
// each, with the patterns of embedded that lie below one. A Dagger module
// below a module is a Go module of its own, which nothing built from the
// module above reads, so a module that holds one reads none of its files: it
// reads the go.mod and go.sum of each other module from it down, its own
// among them, and the Go files of each other package, by directory.
func GoPackagesBelow(dirs, embedded []string, layout GoLayout) []string {
	var out []string

	for _, dir := range dirs {
		nested := slices.DeleteFunc(slices.Clone(layout.DaggerModules), func(m string) bool {
			return m == dir || !under(m, dir)
		})

		inside := func(p string) bool {
			below := func(n string) bool { return under(p, n) }

			return under(p, dir) && !slices.ContainsFunc(nested, below)
		}
		if len(nested) == 0 {
			for _, p := range []string{GoSources, GoMods, GoSums} {
				out = append(out, Below(dir, p))
			}
		} else {
			for _, mod := range layout.Modules {
				if inside(mod) {
					out = append(out, Below(mod, "go.mod"), Below(mod, "go.sum"))
				}
			}

			for _, pkg := range layout.Packages {
				if inside(pkg) {
					out = append(out, Below(pkg, "*.go"))
				}
			}
		}

		for _, e := range embedded {
			if inside(e) {
				out = append(out, e)
			}
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// under reports whether p, a path or pattern from the workspace's root, lies
// below dir, or is dir.
func under(p, dir string) bool {
	return dir == "." || p == dir || strings.HasPrefix(p, dir+"/")
}

// Below returns pattern, a pattern from the workspace's root, rooted at dir.
func Below(dir, pattern string) string {
	if dir == "." {
		return pattern
	}

	return path.Join(dir, pattern)
}

const (
	// GoSources are the workspace's Go files.
	GoSources = "**/*.go"
	// GoMods are the workspace's go.mod files.
	GoMods = "**/go.mod"
	// GoSums are the workspace's go.sum files.
	GoSums = "**/go.sum"
	// Config is the workspace's Dagger configuration.
	Config = "dagger.toml"
)

// ShellBlockLanguages are the languages a fenced block of Markdown names when
// it holds a shell script.
var ShellBlockLanguages = []string{"bash", "sh", "shell"}

// GoModFiles are each Go module's go.mod and go.sum.
var GoModFiles = []string{GoMods, GoSums}

// ModuleConfig is the modules' configuration: the workspace's and each
// module's own.
var ModuleConfig = []string{Config, "**/dagger-module.toml"}

// ModuleFiles are what reading the workspace's modules reads: their
// configuration and their code.
var ModuleFiles = slices.Concat(ModuleConfig, []string{GoSources})

// Source returns the files of ws that f reads or writes, but .git and what
// .gitignore ignores: all a check or generator that declares f may read.
func (f Files) Source(ws *core.Workspace) *core.Directory {
	return ws.Directory("/", core.WorkspaceDirectoryOpts{
		Include:   f.Read(),
		Exclude:   []string{".git"},
		Gitignore: true,
	})
}

// Read returns the patterns of the files f reads: its Inputs, and the paths of
// its Outputs.
func (f Files) Read() []string {
	read := slices.Clone(f.Inputs)
	for _, o := range f.Outputs {
		if o.Beside == "" && !o.InModule {
			read = append(read, o.Paths...)

			continue
		}
		// Every file by each name, a superset of those beside a marker or in
		// the module, since a pattern cannot name only those.
		if o.Beside != "" {
			read = append(read, o.Beside)
		}

		for _, p := range o.Paths {
			for strings.HasPrefix(p, "../") {
				p = strings.TrimPrefix(p, "../")
			}

			read = append(read, "**/"+p)
		}
	}

	return read
}

// InDir returns f with the paths of its outputs in its module joined to dir,
// the directory of the module that declares f.
func (f Files) InDir(dir string) Files {
	f.Outputs = slices.Clone(f.Outputs)
	for i, o := range f.Outputs {
		if !o.InModule {
			continue
		}

		paths := make([]string, 0, len(o.Paths))
		for _, p := range o.Paths {
			paths = append(paths, path.Join(dir, p))
		}

		f.Outputs[i].Paths, f.Outputs[i].InModule = paths, false
	}

	return f
}

// writesInModule reports whether f declares an output in its module that
// names file, a path in the module's directory.
func (f Files) writesInModule(file string) bool {
	return slices.ContainsFunc(f.Outputs, func(o Output) bool {
		return o.InModule && slices.ContainsFunc(o.Paths, func(p string) bool {
			ok, err := path.Match(p, file)

			return err == nil && ok
		})
	})
}

// Artifacts returns the workspace's modules' artifacts, such as their checks and
// generators, for one that declares DaggerModules.
func (Files) Artifacts(ws *core.Workspace) *core.Artifacts {
	return ws.Artifacts()
}

// Git returns the workspace's Git repository, for one that declares History.
func (Files) Git(ws *core.Workspace) *core.WorkspaceGit {
	return ws.Git()
}

// Workspace returns ws, for one that writes what it declares, such as
// dagger.toml, through Dagger's Workspace API.
func (Files) Workspace(ws *core.Workspace) *core.Workspace {
	return ws
}

// WithUpdatedLock returns ws with its lock file brought up to date, for one
// that declares DaggerModules and writes the lock file.
func (Files) WithUpdatedLock(
	ws *core.Workspace, opts ...core.WorkspaceWithUpdatedLockOpts,
) *core.Workspace {
	return ws.WithUpdatedLock(opts...)
}

// OutputKind is how an Output owns the files it names, as COSI's output kinds
// own resources.
type OutputKind int

const (
	// Exclusive owns each file it names whole: no other output names it.
	Exclusive OutputKind = iota
	// Shared owns one part of each file it names, which other outputs may name
	// for parts of their own.
	Shared
)

// Output is files a generator writes: whole, or a part of each.
type Output struct {
	Kind OutputKind
	// Paths are the patterns of the files, or with Beside, of the files in each
	// directory Beside finds, or with InModule, of the files in the directory
	// of the module that declares the output.
	Paths []string
	// InModule is true for files of the declaring module's own directory, such
	// as the bindings it generates for its tool, which InDir places.
	InModule bool
	// Beside, when set, is the pattern of the files that mark the directories
	// Paths are in, such as **/toolchain.yaml for the files Toolchains writes
	// beside each record: a directory a glob alone cannot tell from others.
	Beside string
	// Part is the part of each file a Shared output owns.
	Part Part
}

// Part is a part of a file that a Shared output owns: a part of a kind, with
// the arguments the kind reads, such as the names of the regions Regions owns.
type Part struct {
	kind *PartKind
	args []string
}

// PartKind is what a kind of part means: the name a declaration calls it by,
// what of a file a part of it owns, and how its claim meets the claims of
// others. Every part of a kind holds the same PartKind, by its address.
type PartKind struct {
	// Name is what a declaration calls the kind by, such as Regions.
	Name string
	// Mask returns contents with what a part of the kind, with args, owns
	// replaced by owned, and what it owns. It is nil for a kind that owns no
	// value of a file, whose part leaves the contents as they are.
	Mask func(contents string, args []string) (Masked, error)
	// Owns names what a part of the kind owns of a file, for a conflict. It is
	// empty for a kind that owns no value of a file, whose part a conflict
	// names as it is declared.
	Owns string
	// Normalizes is true for a normalizer's claim: all of a file that no other
	// output owns, which yields to every other claim, and which several
	// generators may hold, since what a normalizer writes follows from what the
	// owners of the rest chose.
	Normalizes bool
	// ChoosesValues is true for a kind whose holder decides which values a
	// file holds, though not the value of one it keeps.
	ChoosesValues bool
	// Keeps, when set, reports whether a normalizer's change, from was to is,
	// the values of a part of the kind in a file, leaves them to their owner,
	// for a kind whose values a normalizer may add or drop. When it is nil,
	// only a change that leaves every value as it was does.
	Keeps func(was, is []Value, choosesValues bool) bool
	// Allows, when set, makes the kind a claim on only a file's coming or
	// going, not what it holds: it reports whether a change to a file that was
	// there before, was, and is after, is, is the one change the kind allows.
	Allows func(was, is bool) bool
	// Allowed names the one change the kind allows, with Allows: to create a
	// file, or to remove it.
	Allowed string
}

// Part returns a part of kind k with args.
func (k *PartKind) Part(args ...string) Part {
	return Part{kind: k, args: args}
}

// noKind is the kind of the zero Part, which an Exclusive output holds: one
// that owns nothing and allows nothing.
var noKind PartKind

// partKind returns the kind of p, or noKind for the zero Part.
func (p Part) partKind() *PartKind {
	if p.kind == nil {
		return &noKind
	}

	return p.kind
}

// Normalizes reports whether p is a normalizer's claim, Layout, Tidy or
// PinLines: all of a file that no other output owns, which yields to every
// other claim, and which several generators may hold, since what a normalizer
// writes follows from what the owners of the rest chose.
func (p Part) Normalizes() bool {
	return p.partKind().Normalizes
}

// ChoosesPins reports whether p is PinLines, whose holder decides which pins a
// file holds, though not the value of one it keeps.
func (p Part) ChoosesPins() bool {
	return p.partKind().ChoosesValues
}

// keepsEachValue reports whether every value in both was and is has the same
// content in each, though is may have gained a value or lost one.
func keepsEachValue(was, is []Value) bool {
	for _, w := range was {
		for _, v := range is {
			if v.Name == w.Name && v.Content != w.Content {
				return false
			}
		}
	}

	return true
}

// The kinds of part the engine knows, one for each constructor below.
var (
	sourceSetters = &PartKind{
		Name: "SourceSetters",
		Mask: func(contents string, _ []string) (Masked, error) {
			return maskSetters(contents, NamesSource)
		},
		Owns: "setter",
		Keeps: func(was, is []Value, choosesValues bool) bool {
			if !choosesValues {
				return slices.Equal(was, is)
			}

			return keepsEachValue(was, is)
		},
	}
	fileSetters = &PartKind{
		Name: "FileSetters",
		Mask: func(contents string, args []string) (Masked, error) {
			return maskSetters(contents, func(s string) bool {
				file, ok := SetterFile(s)

				return ok && file == args[0]
			})
		},
		Owns: "setter",
	}
	regions    = &PartKind{Name: "Regions", Mask: maskRegions, Owns: "region"}
	field      = &PartKind{Name: "Field", Mask: maskField, Owns: "field"}
	layout     = &PartKind{Name: "Layout", Normalizes: true}
	goRequires = &PartKind{
		Name: "GoRequires",
		Mask: func(contents string, _ []string) (Masked, error) {
			return maskGoLines(contents, "require", directRequire)
		},
		Owns: "requirement",
		Keeps: func(was, is []Value, _ bool) bool {
			return keepsEachValue(was, is)
		},
	}
	goReplaces = &PartKind{
		Name: "GoReplaces",
		Mask: func(contents string, _ []string) (Masked, error) {
			return maskGoLines(contents, "replace", heldReplace)
		},
		Owns: "replace",
	}
	tidy     = &PartKind{Name: "Tidy", Normalizes: true}
	tomlKeys = &PartKind{Name: "TOMLKeys", Mask: maskTOMLKeys, Owns: "TOML key"}
	cleanup  = &PartKind{
		Name:    "Cleanup",
		Allows:  func(_, is bool) bool { return !is },
		Allowed: "remove",
	}
	workspaceReplaces = &PartKind{
		Name: "Replaces",
		Mask: func(contents string, _ []string) (Masked, error) {
			return maskWorkspaceReplaces(contents)
		},
		Owns: "workspace replace",
	}
	seed = &PartKind{
		Name:    "Seed",
		Allows:  func(was, _ bool) bool { return !was },
		Allowed: "create",
	}
	pinLines = &PartKind{Name: "PinLines", Normalizes: true, ChoosesValues: true}
)

// SourceSetters is the values of the setters that name a source, such as
// ${https://github.com/siderolabs/talos.git}, which the pin transformers
// resolve: in a value whose template has several setters, only the part each
// writes.
func SourceSetters() Part {
	return sourceSetters.Part()
}

// FileSetters is the values of the setters that name file, such as
// ${dagger.toml} and ${dagger.toml@digest}, which the generator that derives
// them from the file writes.
func FileSetters(file string) Part {
	return fileSetters.Part(file)
}

// Regions is the text of each region named names, or of every region without
// names: what lies between the HTML comments that mark its BEGIN and END, the
// markers included.
func Regions(names ...string) Part {
	return regions.Part(names...)
}

// Field is the value of the field at keys in each YAML document, which may be
// a block of several lines.
func Field(keys ...string) Part {
	return field.Part(keys...)
}

// Layout is everything of a file that no other output owns: what a formatter
// writes, and the weakest claim, which yields to every other.
func Layout() Part {
	return layout.Part()
}

// GoRequires is the versions of a go.mod's direct requirements: those not
// marked // indirect. Which requirements a module has follows from what its
// packages import, which Tidy derives, so tidying may add one or drop one, but
// not move the version of one it keeps.
func GoRequires() Part {
	return goRequires.Part()
}

// GoReplaces is a go.mod's held versions: each replace of a module by itself at
// a version, which holds it there.
func GoReplaces() Part {
	return goReplaces.Part()
}

// PinLines is which pins a file holds: the lines that name a source's setter,
// with the comments above them, as Tidy is which requirements a go.mod holds.
// It is a normalizer's claim, and its holder may add a pin or drop one, as
// the form a toolchain module installs its CLI in calls for, but not change
// the value of one it keeps, which SourceSetters owns.
func PinLines() Part {
	return pinLines.Part()
}

// Tidy is all of a go.mod and go.sum that go mod tidy derives from the rest:
// indirect requirements and checksums. It is a normalizer's claim, as Layout
// is, so every generator that tidies a module may hold it.
func Tidy() Part {
	return tidy.Part()
}

// TOMLKeys is the values of the TOML keys at paths, each a dotted key in which
// an asterisk stands for any one element, such as `modules.*.source`. A
// table's header holds no value, so the owner of a table's keys may add,
// remove and order the table, but every other line of the file stays in its
// table, in its order.
func TOMLKeys(paths ...string) Part {
	return tomlKeys.Part(paths...)
}

// Cleanup is the removal of a file that no owner writes any longer, such as a
// client directory dagger.toml no longer records: as COSI tears down what its
// owner no longer wants, a generator removes what is no longer called for by
// what it owns. It owns nothing, so it yields to every claim, and the one change it
// allows is to remove the file. Should an owner write the file again, the two
// would never settle.
func Cleanup() Part {
	return cleanup.Part()
}

// Seed is the creation of a file that is not there, such as a new module's
// go.mod, which its owners keep from then on. It owns nothing, so it yields to
// every claim, and the one change it allows is to write the file where there
// was none.
func Seed() Part {
	return seed.Part()
}

// Lifecycle reports whether p claims only a file's coming or going, Seed or
// Cleanup, not what it holds.
func (p Part) Lifecycle() bool {
	return p.partKind().Allows != nil
}

// String returns the part as it is declared.
func (p Part) String() string {
	return p.partKind().Name + "(" + strings.Join(p.args, ", ") + ")"
}

// Masked is a file's text with what a part owns replaced by owned, and what it
// owns.
type Masked struct {
	Text   string
	Values []Value
}

// Value is one thing a part owns of a file, such as a setter or a region, by
// its name, with its content.
type Value struct {
	Name, Content string
}

// owned is the text that stands for a part's content once masked.
const owned = "\x00owned"

// Mask returns contents with what p owns replaced by owned, and what it owns,
// each by its name, with its content as YAML or TOML reads it, so a change of
// layout alone, such as a value quoted differently, leaves it the same.
func (p Part) Mask(contents string) (Masked, error) {
	if mask := p.partKind().Mask; mask != nil {
		return mask(contents, p.args)
	}

	return Masked{Text: contents}, nil
}

// maskTOMLKeys masks the values of the keys at paths: the lines that set them
// are left out, as are table headers and blank lines, and every other line is
// kept with the table it is in. A comment right above a header is the header's
// table's. The values are read as TOML reads them, so a value laid out again
// is the same value.
func maskTOMLKeys(contents string, paths []string) (Masked, error) {
	var table map[string]any
	if err := toml.Unmarshal([]byte(contents), &table); err != nil {
		return Masked{}, fmt.Errorf("read TOML: %w", err)
	}

	owns := tomlOwns(paths)

	var found []Value
	if err := ownedValues(table, nil, owns, &found); err != nil {
		return Masked{}, err
	}

	slices.SortFunc(found, func(a, b Value) int { return strings.Compare(a.Name, b.Name) })

	return Masked{tomlRemainder(contents, owns), found}, nil
}

// tomlOwns returns whether a key is at one of paths, each a dotted key whose *
// stands for any one element.
func tomlOwns(paths []string) func(key []string) bool {
	patterns := make([][]string, 0, len(paths))
	for _, p := range paths {
		patterns = append(patterns, tomlKey(p))
	}

	return func(key []string) bool {
		return slices.ContainsFunc(patterns, func(p []string) bool {
			if len(p) != len(key) {
				return false
			}

			for i, e := range p {
				if e != "*" && e != key[i] {
					return false
				}
			}

			return true
		})
	}
}

// tomlRemainder returns each line of contents that sets no key owns reports
// true for, but table headers and blank lines, after the table it is in: a
// comment right above a header is the header's table's.
func tomlRemainder(contents string, owns func(key []string) bool) string {
	var (
		b        strings.Builder
		comments []string
	)

	table, open, mine := []string(nil), 0, false
	keep := func(lines ...string) {
		for _, line := range lines {
			b.WriteString(strings.Join(table, ".") + "\t" + line + "\n")
		}
	}

	for line := range strings.Lines(contents) {
		t := strings.TrimSpace(line)
		switch {
		case open > 0:
			open += tomlBrackets(t)
			if !mine {
				keep(t)
			}
		case strings.HasPrefix(t, "#"):
			comments = append(comments, t)

			continue
		case strings.HasPrefix(t, "["):
			table = tomlKey(strings.Trim(t, "[]"))
		case t != "":
			key, value, _ := strings.Cut(t, "=")
			mine = owns(slices.Concat(table, tomlKey(strings.TrimSpace(key))))
			open = tomlBrackets(value)

			keep(comments...)
			comments = nil

			if !mine {
				keep(t)
			}

			continue
		}

		keep(comments...)
		comments = nil
	}

	keep(comments...)

	return b.String()
}

// ownedValues appends to found each value of table, at key, whose key owns
// reports true for, as its dotted key, =, and its value as JSON.
func ownedValues(
	table map[string]any, key []string, owns func([]string) bool, found *[]Value,
) error {
	for k, v := range table {
		at := append(slices.Clone(key), k)
		if owns(at) {
			b, err := json.Marshal(v)
			if err != nil {
				return err
			}

			*found = append(*found, Value{strings.Join(at, "."), string(b)})

			continue
		}

		if sub, ok := v.(map[string]any); ok {
			if err := ownedValues(sub, at, owns, found); err != nil {
				return err
			}
		}
	}

	return nil
}

// tomlKey returns the elements of a dotted TOML key, each unquoted.
func tomlKey(key string) []string {
	var (
		elems []string
		cur   strings.Builder
	)

	quoted := false

	for _, r := range key {
		switch {
		case r == '"':
			quoted = !quoted

			cur.WriteRune(r)
		case r == '.' && !quoted:
			elems = append(elems, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}

	elems = append(elems, cur.String())
	for i, e := range elems {
		e = strings.TrimSpace(e)
		if u, err := strconv.Unquote(e); err == nil {
			e = u
		}

		elems[i] = e
	}

	return elems
}

// tomlBrackets returns how many more arrays text opens than it closes, outside
// its strings and comments.
func tomlBrackets(text string) int {
	n, quoted := 0, false

	for _, r := range text {
		switch {
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '#':
			return n
		case r == '[':
			n++
		case r == ']':
			n--
		}
	}

	return n
}

// maskSetters masks the values of the setters mine reports true for.
func maskSetters(contents string, mine func(setter string) bool) (Masked, error) {
	var (
		b     strings.Builder
		names []Value
	)

	for line := range strings.Lines(contents) {
		pins, ok := ParsePins(line)
		if !ok {
			b.WriteString(line)

			continue
		}

		p := pins[0]
		values, _ := setters.Values(p.Template, p.Value)
		hit := false

		for _, pin := range pins {
			if mine(pin.Setter) {
				names = append(names, Value{pin.Setter, values[pin.Setter]})
				values[pin.Setter] = owned
				hit = true
			}
		}

		if !hit {
			b.WriteString(line)

			continue
		}

		value, ok := setters.Render(p.Template, values)
		if !ok {
			return Masked{}, fmt.Errorf("render the masked pin of %s", strings.TrimSpace(line))
		}

		prefix, _, _ := strings.Cut(line, p.Key+":")
		fmt.Fprintf(&b, "%s%s: %s %s\n", prefix, p.Key, value, setters.Default.Comment(p.Template))
	}

	return Masked{b.String(), names}, nil
}

// marker matches a region's markers.
var marker = regexp.MustCompile(`^<!-- (BEGIN|END) (\S+) -->$`)

// maskRegions masks each region of names, or every region without names.
func maskRegions(contents string, names []string) (Masked, error) {
	var (
		b, inner strings.Builder
		found    []Value
	)

	open := ""

	for line := range strings.Lines(contents) {
		m := marker.FindStringSubmatch(strings.TrimRight(line, "\n"))
		switch {
		case len(m) == 3 && m[1] == "BEGIN" && open == "" &&
			(len(names) == 0 || slices.Contains(names, m[2])):
			open = m[2]

			inner.Reset()
			b.WriteString(owned + " " + open + "\n")
		case len(m) == 3 && m[1] == "END" && m[2] == open:
			found = append(found, Value{open, inner.String()})
			open = ""
		case open == "":
			b.WriteString(line)
		default:
			inner.WriteString(line)
		}
	}

	if open != "" {
		return Masked{}, fmt.Errorf("region %s has no END marker", open)
	}

	return Masked{b.String(), found}, nil
}

// maskField masks the value of the field at keys in each YAML document: its
// line after the key, and every line after it indented deeper than the key.
func maskField(contents string, keys []string) (Masked, error) {
	lines := strings.SplitAfter(contents, "\n")
	dec := yaml.NewDecoder(strings.NewReader(contents))

	var found []Value

	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			return Masked{}, fmt.Errorf("read YAML: %w", err)
		}

		key, node := lookup(&doc, keys)
		if key == nil {
			continue
		}

		b, err := yaml.Marshal(node)
		if err != nil {
			return Masked{}, err
		}

		found = append(found, Value{strings.Join(keys, "."), string(b)})
		first := key.Line - 1

		lines[first] = lines[first][:key.Column-1] + key.Value + ": " + owned + "\n"
		for i := first + 1; i < len(lines); i++ {
			text := strings.TrimRight(lines[i], "\n")
			if strings.TrimSpace(text) != "" && !continues(text, key.Column, node) {
				break
			}

			lines[i] = ""
		}
	}

	return Masked{strings.Join(lines, ""), found}, nil
}

// directRequire matches a requirement not marked // indirect: its path and its
// version.
var directRequire = regexp.MustCompile(`^(\S+) (v\S+)$`)

// heldReplace matches a replace of a module by itself at a version: its path
// and the version.
var heldReplace = regexp.MustCompile(`^(\S+) => (\S+) (v\S+)$`)

// maskGoLines masks the entries of a go.mod's directive, require or replace,
// that entry matches, whether in a block or on the directive's line, each as
// its path and its version.
func maskGoLines(contents, directive string, entry *regexp.Regexp) (Masked, error) {
	var (
		b     strings.Builder
		found []Value
	)

	inBlock := false

	for line := range strings.Lines(contents) {
		text := strings.TrimSpace(line)
		switch {
		case text == directive+" (":
			inBlock = true
		case inBlock && text == ")":
			inBlock = false
		case inBlock || strings.HasPrefix(text, directive+" "):
			text = strings.TrimSpace(strings.TrimPrefix(text, directive+" "))

			m := entry.FindStringSubmatch(text)
			if len(m) < 2 || (len(m) == 4 && m[1] != m[2]) {
				break
			}

			found = append(found, Value{m[1], m[len(m)-1]})
			line = owned + " " + m[1] + "\n"
		}

		b.WriteString(line)
	}

	return Masked{b.String(), found}, nil
}

// lookup returns the key and value nodes of the field at keys in doc, or nils.
func lookup(doc *yaml.Node, keys []string) (key, value *yaml.Node) {
	n := doc
	if n.Kind == yaml.DocumentNode && len(n.Content) == 1 {
		n = n.Content[0]
	}

	for _, k := range keys {
		if n.Kind != yaml.MappingNode {
			return nil, nil
		}

		i := -1

		for j := 0; j+1 < len(n.Content); j += 2 {
			if n.Content[j].Value == k {
				i = j

				break
			}
		}

		if i < 0 {
			return nil, nil
		}

		key, n = n.Content[i], n.Content[i+1]
	}

	return key, n
}

// indent returns the column, from 1, of line's first non-space character.
func indent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " ")) + 1
}

// continues reports whether line, not blank, is part of the value of the key
// at column: indented past the key, or, for a sequence, an item at the key's
// own indent, as YAML allows and yaml.v3 writes it.
func continues(line string, column int, value *yaml.Node) bool {
	at := indent(line)
	if at > column {
		return true
	}

	item := strings.TrimLeft(line, " ")

	return at == column && value.Kind == yaml.SequenceNode &&
		(item == "-" || strings.HasPrefix(item, "- "))
}

// Keeps reports whether a normalizer's change, from was to is, the values of p
// in a file, leaves them to their owner: every one as it was, but for a
// requirement a go.mod gains or loses as its imports do, which tidying
// derives, and, when the normalizer chooses pins, as PinLines does, a source
// setter a file gains or loses. Of one in both, the value is its owner's.
func (p Part) Keeps(was, is []Value, choosesPins bool) bool {
	if keeps := p.partKind().Keeps; keeps != nil {
		return keeps(was, is, choosesPins)
	}

	return slices.Equal(was, is)
}

// Allows reports whether p, a Seed or a Cleanup, allows a change to a file
// that was there before, was, and is after, is: a Seed writing it where there
// was none, or a Cleanup removing it.
func (p Part) Allows(was, is bool) bool {
	allows := p.partKind().Allows

	return allows != nil && allows(was, is)
}

// Allowed names what p, a Seed or a Cleanup, allows of a file: to create it,
// or to remove it.
func (p Part) Allowed() string {
	return p.partKind().Allowed
}

// Owns names what a part owns of a file, for a conflict: setters of either
// kind, which may name the same setter, are one.
func (p Part) Owns() string {
	if owns := p.partKind().Owns; owns != "" {
		return owns
	}

	return p.String()
}
