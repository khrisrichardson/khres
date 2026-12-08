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

	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/setters"
)

// Files is what a generator reads and what it writes, declared as a COSI
// controller declares its inputs and outputs: what it reads decides which
// changes wake it, and what it writes is checked against every change it makes,
// so every file, and every part of a file generators share, has one owner, and
// the workspace a run of generators ends at does not depend on the order they
// ran in. Paths are Dagger's include patterns, which the engine matches, so a
// pattern means here what it means to the filter a generator reads through.
type Files struct {
	// Reads are the patterns of the files it reads, besides those it writes.
	Reads []string
	// Writes are what it writes, which it reads too: a changeset is the
	// difference from the files it writes, and a part is written within its
	// file.
	Writes []Output
	// Network is true for a generator whose output follows the network, such as
	// one that resolves the newest version of something: no change wakes it, so
	// it runs only when asked to.
	Network bool
	// Modules is true for one that reads the workspace's modules, through
	// Artifacts: it reads what Modules lists.
	Modules bool
	// History is true for one that reads the Git history, through Git: every
	// change reaches it, since a change is a commit.
	History bool
	// Members names the MemberDiscovery of a check that is a member of a
	// collection, one check for each member, such as GoModulePackages: a member
	// reads what the discovery finds it reads, besides Reads.
	Members string
}

// AllFiles is every file of the workspace.
var AllFiles = []string{"**"}

// GoPackages are what loading the workspace's Go packages reads: their Go
// files and modules, and the files they embed.
var GoPackages = []string{GoSources, GoMods, GoSums, GoEmbeds}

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

// Read returns the patterns of the files f reads: its Reads, and the paths of
// its Writes.
func (f Files) Read() []string {
	read := slices.Clone(f.Reads)
	for _, o := range f.Writes {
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
	f.Writes = slices.Clone(f.Writes)
	for i, o := range f.Writes {
		if !o.InModule {
			continue
		}
		paths := make([]string, 0, len(o.Paths))
		for _, p := range o.Paths {
			paths = append(paths, path.Join(dir, p))
		}
		f.Writes[i].Paths, f.Writes[i].InModule = paths, false
	}
	return f
}

// writesInModule reports whether f declares an output in its module that
// names file, a path in the module's directory.
func (f Files) writesInModule(file string) bool {
	return slices.ContainsFunc(f.Writes, func(o Output) bool {
		return o.InModule && slices.ContainsFunc(o.Paths, func(p string) bool {
			ok, err := path.Match(p, file)
			return err == nil && ok
		})
	})
}

// Artifacts returns the workspace's modules' artifacts, such as their checks and
// generators, for one that declares Modules.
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
// that declares Modules and writes the lock file.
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

// Part is a part of a file that a Shared output owns.
type Part struct {
	kind partKind
	args []string
}

type partKind int

const (
	sourceSetters partKind = iota + 1
	fileSetters
	regions
	field
	layout
	goRequires
	goReplaces
	tidy
	tomlKeys
	cleanup
	workspaceReplaces
	seed
)

// normalizes reports whether p is a normalizer's claim, Layout or Tidy: all of
// a file that no other output owns, which yields to every other claim, and
// which several generators may hold, since what a normalizer writes follows
// from what the owners of the rest chose.
func (p Part) normalizes() bool {
	return p.kind == layout || p.kind == tidy
}

// SourceSetters is the values of the setters that name a source, such as
// ${https://github.com/siderolabs/talos.git}, which the pin transformers
// resolve: in a value whose template has several setters, only the part each
// writes.
func SourceSetters() Part {
	return Part{kind: sourceSetters}
}

// FileSetters is the values of the setters that name file, such as
// ${dagger.toml} and ${dagger.toml@digest}, which the generator that derives
// them from the file writes.
func FileSetters(file string) Part {
	return Part{kind: fileSetters, args: []string{file}}
}

// Regions is the text of each region named names, or of every region without
// names: what lies between the HTML comments that mark its BEGIN and END, the
// markers included.
func Regions(names ...string) Part {
	return Part{kind: regions, args: names}
}

// Field is the value of the field at keys in each YAML document, which may be
// a block of several lines.
func Field(keys ...string) Part {
	return Part{kind: field, args: keys}
}

// Layout is everything of a file that no other output owns: what a formatter
// writes, and the weakest claim, which yields to every other.
func Layout() Part {
	return Part{kind: layout}
}

// GoRequires is the versions of a go.mod's direct requirements: those not
// marked // indirect. Which requirements a module has follows from what its
// packages import, which Tidy derives, so tidying may add one or drop one, but
// not move the version of one it keeps.
func GoRequires() Part {
	return Part{kind: goRequires}
}

// GoReplaces is a go.mod's held versions: each replace of a module by itself at
// a version, which holds it there.
func GoReplaces() Part {
	return Part{kind: goReplaces}
}

// Tidy is all of a go.mod and go.sum that go mod tidy derives from the rest:
// indirect requirements and checksums. It is a normalizer's claim, as Layout
// is, so every generator that tidies a module may hold it.
func Tidy() Part {
	return Part{kind: tidy}
}

// TOMLKeys is the values of the TOML keys at paths, each a dotted key in which
// an asterisk stands for any one element, such as `modules.*.source`. A
// table's header holds no value, so the owner of a table's keys may add,
// remove and order the table, but every other line of the file stays in its
// table, in its order.
func TOMLKeys(paths ...string) Part {
	return Part{kind: tomlKeys, args: paths}
}

// Cleanup is the removal of a file that no owner writes any longer, such as a
// client directory dagger.toml no longer records: as COSI tears down what its
// owner no longer wants, a generator removes what what it owns no longer calls
// for. It owns nothing, so it yields to every claim, and the one change it
// allows is to remove the file. Should an owner write the file again, the two
// would never settle.
func Cleanup() Part {
	return Part{kind: cleanup}
}

// Seed is the creation of a file that is not there, such as a new module's
// go.mod, which its owners keep from then on. It owns nothing, so it yields to
// every claim, and the one change it allows is to write the file where there
// was none.
func Seed() Part {
	return Part{kind: seed}
}

// lifecycle reports whether p claims only a file's coming or going, Seed or
// Cleanup, not what it holds.
func (p Part) lifecycle() bool {
	return p.kind == seed || p.kind == cleanup
}

// String returns the part as it is declared.
func (p Part) String() string {
	name := map[partKind]string{
		sourceSetters: "SourceSetters", fileSetters: "FileSetters", regions: "Regions",
		field: "Field", layout: "Layout", goRequires: "GoRequires", goReplaces: "GoReplaces",
		tidy: "Tidy", tomlKeys: "TOMLKeys", cleanup: "Cleanup",
		workspaceReplaces: "Replaces", seed: "Seed",
	}[p.kind]
	return name + "(" + strings.Join(p.args, ", ") + ")"
}

// masked is a file's text with what a part owns replaced by owned, and what it
// owns.
type masked struct {
	text   string
	values []value
}

// value is one thing a part owns of a file, such as a setter or a region, by
// its name, with its content.
type value struct {
	name, content string
}

// owned is the text that stands for a part's content once masked.
const owned = "\x00owned"

// mask returns contents with what p owns replaced by owned, and what it owns,
// each by its name, with its content as YAML or TOML reads it, so a change of
// layout alone, such as a value quoted differently, leaves it the same.
func (p Part) mask(contents string) (masked, error) {
	switch p.kind {
	case sourceSetters:
		return maskSetters(contents, NamesSource)
	case fileSetters:
		return maskSetters(contents, func(s string) bool {
			file, ok := SetterFile(s)
			return ok && file == p.args[0]
		})
	case regions:
		return maskRegions(contents, p.args)
	case field:
		return maskField(contents, p.args)
	case goRequires:
		return maskGoLines(contents, "require", directRequire)
	case goReplaces:
		return maskGoLines(contents, "replace", heldReplace)
	case tomlKeys:
		return maskTOMLKeys(contents, p.args)
	case workspaceReplaces:
		return maskWorkspaceReplaces(contents)
	case layout, tidy, cleanup, seed:
	}
	return masked{text: contents}, nil
}

// maskTOMLKeys masks the values of the keys at paths: the lines that set them
// are left out, as are table headers and blank lines, and every other line is
// kept with the table it is in. A comment right above a header is the header's
// table's. The values are read as TOML reads them, so a value laid out again
// is the same value.
func maskTOMLKeys(contents string, paths []string) (masked, error) {
	var tree map[string]any
	if err := toml.Unmarshal([]byte(contents), &tree); err != nil {
		return masked{}, fmt.Errorf("read TOML: %w", err)
	}
	owns := tomlOwns(paths)
	var found []value
	if err := ownedValues(tree, nil, owns, &found); err != nil {
		return masked{}, err
	}
	slices.SortFunc(found, func(a, b value) int { return strings.Compare(a.name, b.name) })
	return masked{tomlRemainder(contents, owns), found}, nil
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
	var b strings.Builder
	var comments []string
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

// ownedValues appends to found each value of tree, at key, whose key owns
// reports true for, as its dotted key, =, and its value as JSON.
func ownedValues(
	tree map[string]any, key []string, owns func([]string) bool, found *[]value,
) error {
	for k, v := range tree {
		at := append(slices.Clone(key), k)
		if owns(at) {
			b, err := json.Marshal(v)
			if err != nil {
				return err
			}
			*found = append(*found, value{strings.Join(at, "."), string(b)})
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
	var elems []string
	var cur strings.Builder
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
func maskSetters(contents string, mine func(setter string) bool) (masked, error) {
	var b strings.Builder
	var names []value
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
				names = append(names, value{pin.Setter, values[pin.Setter]})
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
			return masked{}, fmt.Errorf("render the masked pin of %s", strings.TrimSpace(line))
		}
		prefix, _, _ := strings.Cut(line, p.Key+":")
		fmt.Fprintf(&b, "%s%s: %s # kpt-set: %s\n", prefix, p.Key, value, p.Template)
	}
	return masked{b.String(), names}, nil
}

// marker matches a region's markers.
var marker = regexp.MustCompile(`^<!-- (BEGIN|END) (\S+) -->$`)

// maskRegions masks each region of names, or every region without names.
func maskRegions(contents string, names []string) (masked, error) {
	var b, inner strings.Builder
	var found []value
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
			found = append(found, value{open, inner.String()})
			open = ""
		case open == "":
			b.WriteString(line)
		default:
			inner.WriteString(line)
		}
	}
	if open != "" {
		return masked{}, fmt.Errorf("region %s has no END marker", open)
	}
	return masked{b.String(), found}, nil
}

// maskField masks the value of the field at keys in each YAML document: its
// line after the key, and every line after it indented deeper than the key.
func maskField(contents string, keys []string) (masked, error) {
	lines := strings.SplitAfter(contents, "\n")
	dec := yaml.NewDecoder(strings.NewReader(contents))
	var found []value
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return masked{}, fmt.Errorf("read YAML: %w", err)
		}
		key, node := lookup(&doc, keys)
		if key == nil {
			continue
		}
		b, err := yaml.Marshal(node)
		if err != nil {
			return masked{}, err
		}
		found = append(found, value{strings.Join(keys, "."), string(b)})
		first := key.Line - 1
		lines[first] = lines[first][:key.Column-1] + key.Value + ": " + owned + "\n"
		for i := first + 1; i < len(lines); i++ {
			text := strings.TrimRight(lines[i], "\n")
			if strings.TrimSpace(text) != "" && indent(text) <= key.Column {
				break
			}
			lines[i] = ""
		}
	}
	return masked{strings.Join(lines, ""), found}, nil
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
func maskGoLines(contents, directive string, entry *regexp.Regexp) (masked, error) {
	var b strings.Builder
	var found []value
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
			found = append(found, value{m[1], m[len(m)-1]})
			line = owned + " " + m[1] + "\n"
		}
		b.WriteString(line)
	}
	return masked{b.String(), found}, nil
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

// Generators are the generators of a workspace, each by its name,
// <module>/<function>, with what it declares.
type Generators map[string]Files

// Check fails unless every change of cs is one generator may make: to a file an
// output of its own names, and, for a file it shares, to what it owns of it.
func (g Generators) Check(ctx context.Context, generator string, cs *core.Changeset) error {
	f, ok := g[generator]
	if !ok {
		return fmt.Errorf("%s declares no Files", generator)
	}
	writes, err := resolve(ctx, f.Writes, cs.Before(), cs.After())
	if err != nil {
		return err
	}
	var all []string
	for _, o := range writes {
		all = append(all, o.Paths...)
	}
	undeclared, err := changed(ctx, cs.Filter(core.ChangesetFilterOpts{Exclude: all}))
	if err != nil {
		return err
	}
	if len(undeclared) > 0 {
		var every []string
		if every, err = changed(ctx, cs); err != nil {
			return err
		}
		undeclared = beyondDeclared(undeclared, every)
	}
	if len(undeclared) > 0 {
		return fmt.Errorf("%s changes what it does not declare: %s",
			generator, strings.Join(undeclared, ", "))
	}
	byFile, err := covered(ctx, cs, writes)
	if err != nil {
		return err
	}
	for _, file := range sortedKeys(byFile) {
		if err := g.checkFile(ctx, generator, cs, file, byFile[file]); err != nil {
			return err
		}
	}
	return nil
}

// checkFile checks the change cs makes to file, which outputs of generator name.
func (g Generators) checkFile(
	ctx context.Context, generator string, cs *core.Changeset, file string, outputs []Output,
) error {
	if slices.ContainsFunc(outputs, func(o Output) bool { return o.Kind == Exclusive }) {
		return nil
	}
	if !slices.ContainsFunc(outputs, func(o Output) bool { return !o.Part.lifecycle() }) {
		was, err := cs.Before().Exists(ctx, file)
		if err != nil {
			return fmt.Errorf("read %s before: %w", file, err)
		}
		is, err := cs.After().Exists(ctx, file)
		if err != nil {
			return fmt.Errorf("read %s after: %w", file, err)
		}
		return comesOrGoes(generator, file, outputs, was, is)
	}
	before, after, err := contents(ctx, cs, file)
	if err != nil {
		return err
	}
	others := map[string][]Output{}
	if slices.ContainsFunc(outputs, func(o Output) bool { return o.Part.normalizes() }) {
		for _, name := range sortedKeys(g) {
			if name == generator {
				continue
			}
			writes, err := resolve(ctx, g[name].Writes, cs.Before(), cs.After())
			if err != nil {
				return err
			}
			byFile, err := covered(ctx, cs, writes)
			if err != nil {
				return err
			}
			if len(byFile[file]) > 0 {
				others[name] = byFile[file]
			}
		}
	}
	return checkChange(generator, file, outputs, others, before, after)
}

// beyondDeclared returns the paths of undeclared, the changes no output names,
// that are not a directory holding a change an output names: the engine lists
// a directory added or removed with its files, and such a directory is the
// declared file's, as a path. every is all the changes, directories with a
// trailing slash.
func beyondDeclared(undeclared, every []string) []string {
	out := []string{}
	for _, p := range undeclared {
		dir, isDir := strings.CutSuffix(p, "/")
		if isDir && slices.ContainsFunc(every, func(q string) bool {
			return strings.HasPrefix(q, dir+"/") && !strings.HasSuffix(q, "/") &&
				!slices.Contains(undeclared, q)
		}) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// keeps reports whether a normalizer's change, from was to is, the values of p
// in a file, leaves them to their owner: every one as it was, but for a
// requirement a go.mod gains or loses as its imports do, which tidying
// derives. Of one in both, the version is its owner's.
func (p Part) keeps(was, is []value) bool {
	if p.kind != goRequires {
		return slices.Equal(was, is)
	}
	for _, w := range was {
		for _, v := range is {
			if v.name == w.name && v.content != w.content {
				return false
			}
		}
	}
	return true
}

// comesOrGoes fails unless generator, whose only claims on file, its outputs,
// are Seed or Cleanup, made a change one of them allows: a Seed writing the
// file where there was none, or a Cleanup removing it. was and is are whether
// the file is there before and after.
func comesOrGoes(generator, file string, outputs []Output, was, is bool) error {
	for _, o := range outputs {
		if o.Part.kind == seed && !was || o.Part.kind == cleanup && !is {
			return nil
		}
	}
	var may []string
	for _, o := range outputs {
		may = append(may, map[partKind]string{seed: "create", cleanup: "remove"}[o.Part.kind])
	}
	slices.Sort(may)
	return fmt.Errorf("%s writes %s, which it may only %s", generator, file,
		strings.Join(slices.Compact(may), " or "))
}

// checkChange fails unless generator, whose outputs name file and none owns it
// whole, may change it from before to after. A generator that holds a
// normalizer's claim on the file may change anything of it but what others,
// the outputs of other generators that name it, own; any other may change only
// what its outputs own.
func checkChange(
	generator, file string, outputs []Output, others map[string][]Output, before, after string,
) error {
	if slices.ContainsFunc(outputs, func(o Output) bool { return o.Part.normalizes() }) {
		for _, name := range sortedKeys(others) {
			for _, o := range others[name] {
				if o.Kind == Exclusive {
					return fmt.Errorf("%s changes %s, which %s writes whole", generator, file, name)
				}
				was, err := o.Part.mask(before)
				if err != nil {
					return fmt.Errorf("%s before %s: %w", file, generator, err)
				}
				is, err := o.Part.mask(after)
				if err != nil {
					return fmt.Errorf("%s after %s: %w", file, generator, err)
				}
				if !o.Part.keeps(was.values, is.values) {
					return fmt.Errorf("%s changes %s of %s, which %s owns",
						generator, o.Part, file, name)
				}
			}
		}
		return nil
	}
	for _, o := range outputs {
		was, err := o.Part.mask(before)
		if err != nil {
			return fmt.Errorf("%s before %s: %w", file, generator, err)
		}
		is, err := o.Part.mask(after)
		if err != nil {
			return fmt.Errorf("%s after %s: %w", file, generator, err)
		}
		before, after = was.text, is.text
	}
	if before != after {
		parts := make([]string, 0, len(outputs))
		for _, o := range outputs {
			parts = append(parts, o.Part.String())
		}
		return fmt.Errorf("%s changes %s outside what it owns of it, %s",
			generator, file, strings.Join(parts, ", "))
	}
	return nil
}

// resolve returns outputs with the Paths of each that has Beside joined to
// each directory a marker it finds is in, in any of dirs.
func resolve(ctx context.Context, outputs []Output, dirs ...*core.Directory) ([]Output, error) {
	resolved := slices.Clone(outputs)
	for i, o := range resolved {
		if o.InModule {
			return nil, fmt.Errorf("%v: InDir gave no directory to its module", o.Paths)
		}
		if o.Beside == "" {
			continue
		}
		var found []string
		for _, dir := range dirs {
			markers, err := dir.Glob(ctx, o.Beside)
			if err != nil {
				return nil, err
			}
			for _, m := range markers {
				if d := path.Dir(m); !slices.Contains(found, d) {
					found = append(found, d)
				}
			}
		}
		slices.Sort(found)
		var paths []string
		for _, d := range found {
			for _, p := range o.Paths {
				paths = append(paths, path.Join(d, p))
			}
		}
		resolved[i].Paths, resolved[i].Beside = paths, ""
	}
	return resolved, nil
}

// covered returns the files cs changes that outputs name, each with the outputs
// that name it.
func covered(
	ctx context.Context, cs *core.Changeset, outputs []Output,
) (map[string][]Output, error) {
	byFile := map[string][]Output{}
	for _, o := range outputs {
		// An empty Include would keep every file.
		if len(o.Paths) == 0 {
			continue
		}
		files, err := changed(ctx, cs.Filter(core.ChangesetFilterOpts{Include: o.Paths}))
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			byFile[file] = append(byFile[file], o)
		}
	}
	return byFile, nil
}

// changed returns the paths cs adds, modifies or removes, sorted.
func changed(ctx context.Context, cs *core.Changeset) ([]string, error) {
	var all []string
	for _, list := range []func(context.Context) ([]string, error){
		cs.AddedPaths, cs.ModifiedPaths, cs.RemovedPaths,
	} {
		paths, err := list(ctx)
		if err != nil {
			return nil, fmt.Errorf("list changes: %w", err)
		}
		all = append(all, paths...)
	}
	slices.Sort(all)
	return slices.Compact(all), nil
}

// contents returns file before and after cs, empty where it does not exist.
func contents(
	ctx context.Context, cs *core.Changeset, file string,
) (before, after string, err error) {
	read := func(dir *core.Directory) (string, error) {
		exists, existsErr := dir.Exists(ctx, file)
		if existsErr != nil || !exists {
			return "", existsErr
		}
		return dir.File(file).Contents(ctx)
	}
	if before, err = read(cs.Before()); err != nil {
		return "", "", fmt.Errorf("read %s before: %w", file, err)
	}
	if after, err = read(cs.After()); err != nil {
		return "", "", fmt.Errorf("read %s after: %w", file, err)
	}
	return before, after, nil
}

// sortedKeys returns m's keys, sorted.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
