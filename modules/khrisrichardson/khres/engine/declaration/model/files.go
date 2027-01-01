// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package model declares, with no Dagger in it, what a check or generator of
// this workspace's Dagger modules reads and writes: its Files, the outputs it
// writes whole or shares, and the parts of a shared file it owns. It holds the
// registry of those kinds of part, in which the package that owns a format
// registers its own, with RegisterPart.
//
// It imports no Dagger SDK and no other package of this workspace, so what
// reads a declaration, such as the model of ownership and the planner, runs
// and is tested without Dagger.
package model

import (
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
	"github.com/pelletier/go-toml/v2/unstable"
	"go.yaml.in/yaml/v3"
)

// Files is what a generator reads and what it writes, declared as a COSI
// controller declares its inputs and outputs: what it reads decides which
// changes affect it, and what it writes is checked against every change it makes,
// so every file, and every part of a file generators share, has one owner, and
// the workspace a run of generators ends at does not depend on the order they
// ran in. Paths are Dagger's include patterns, which the engine matches, so a
// pattern means here what it means to the filter a generator reads through.
type Files struct {
	// Inputs are the patterns of the files it reads, besides those it writes, in order:
	// one with a leading ! leaves out what it matches of what those before it take in.
	// It leaves out no file that a Discovery with Holds finds, whose part is still read.
	Inputs []string
	// Outputs are what it writes, which it reads too: a diff is the
	// change to the files it writes, and a part is written within its
	// file.
	Outputs []Output
	// Network is true for a generator whose output follows the network, such as
	// one that resolves the newest version of something: no change affects it, so
	// it runs only when asked to.
	Network bool
	// OnChange is true for a Network generator whose output follows its
	// inputs too, such as one that checks what the workspace pins against the
	// network: a change to what it reads affects it as it affects any other. A
	// reconcile runs a Network generator at most once, so one that a change
	// affects, and the generators its own change affects, form no cycle.
	OnChange bool
	// DaggerModules is true for one that reads the workspace's Dagger modules,
	// their checks and generators: it reads what DaggerModules lists.
	DaggerModules bool
	// History is true for one that reads the Git history: every change
	// affects it, since a change is a commit.
	History bool
	// Collection names the collection of a check that runs once for each of
	// its items, such as the Go modules of the workspace, by the stand-in of
	// the Discovery that finds them, which the package owning the collection
	// registers: an item reads what that Discovery finds it reads, besides
	// Inputs.
	Collection string
}

// AllFiles is every file of the workspace.
var AllFiles = []string{"**"}

const (
	// Config is the workspace's Dagger configuration.
	Config = "dagger.toml"
	// DataFile is the name of a file that states what functions read and write as data, for a
	// module in any language: those of the module it is beside, or, beside Config, those of
	// any module Config records, one from elsewhere among them.
	DataFile = "declarations.yaml"
	// DeclarationSources are the files the declarations of the workspace's
	// modules are read from: the source each module declares its Files in,
	// which the engine parses without building it.
	DeclarationSources = "**/*.go"
)

// ModuleConfig is the modules' configuration: the workspace's and each
// module's own, and what either states that functions read and write.
var ModuleConfig = []string{Config, "**/dagger-module.toml", "**/" + DataFile}

// Manifests are the files either of which makes a directory a Dagger module's.
var Manifests = []string{"dagger-module.toml", "dagger.json"}

// ModuleFiles are what reading the workspace's modules reads: their
// configuration and the source of their declarations.
var ModuleFiles = slices.Concat(ModuleConfig, []string{DeclarationSources})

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

// Braced returns the patterns f reads, as Read lists them, that hold a brace,
// in order. Dagger's include patterns do not expand braces, so such a pattern
// matches no file, and what reads it is given none.
func (f Files) Braced() []string {
	return slices.DeleteFunc(f.Read(), func(p string) bool { return !strings.ContainsAny(p, "{}") })
}

// Misplaced returns the patterns f reads, as Read lists them, that lie outside the workspace or
// name its root, in order: one with a leading slash, one that leaves the workspace by a .., as a
// path written from a module's directory may, and a dot alone. No file matches such a pattern.
func (f Files) Misplaced() []string {
	return slices.DeleteFunc(f.Read(), func(p string) bool {
		p = path.Clean(strings.TrimPrefix(p, "!"))

		return !path.IsAbs(p) && p != "." && p != ".." && !strings.HasPrefix(p, "../")
	})
}

// OnlyLeavesOut reports whether each of f's Inputs leaves files out, and nothing before it takes
// any in, so they name no file.
func (f Files) OnlyLeavesOut() bool {
	return f.Collection == "" && len(f.Inputs) > 0 &&
		!slices.ContainsFunc(f.Inputs, func(p string) bool { return !strings.HasPrefix(p, "!") })
}

// InDir returns f with the paths of its outputs in its module joined to dir,
// the pattern of the directory of the module that declares f, as tree.Exactly
// returns it.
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

// OutOfModule returns f without its outputs in its module: what it writes in a workspace
// that doesn't hold the module.
func (f Files) OutOfModule() Files {
	f.Outputs = slices.DeleteFunc(slices.Clone(f.Outputs), func(o Output) bool { return o.InModule })

	return f
}

// WritesInModule reports whether f declares an output in its module that
// names file, a path in the module's directory.
func (f Files) WritesInModule(file string) bool {
	return slices.ContainsFunc(f.Outputs, func(o Output) bool {
		return o.InModule && slices.ContainsFunc(o.Paths, func(p string) bool {
			ok, err := path.Match(p, file)

			return err == nil && ok
		})
	})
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
	// Paths are in, such as **/tool.yaml for the files Tools writes
	// beside each record: a directory a glob alone cannot tell from others.
	Beside string
	// Part is the part of each file a Shared output owns.
	Part Part
	// Floor is true for a Shared output that owns none of its Part, but may
	// raise a value of it that another output owns, in the order of the Part's
	// kind, and never lower it or choose it otherwise: a lower bound, such as
	// the version that fixes a vulnerability, on a value its owner chooses.
	// Only a Part whose kind has an Order may be floored.
	Floor bool
}

// Validate fails unless o is an output a declaration may hold: a floor is a
// Shared output of a Part whose kind orders its values.
func (o *Output) Validate() error {
	if !o.Floor {
		return nil
	}

	if o.Kind != Shared || o.Part.Normalizes() || o.Part.Lifecycle() {
		return fmt.Errorf("a floor of %v is a Shared output of a Part that owns values", o.Paths)
	}

	if o.Part.partKind().Order == nil {
		return fmt.Errorf("a floor of %v floors %s, whose kind has no Order", o.Paths, o.Part)
	}

	return nil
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
	// replaced by Owned, and what it owns. It is nil for a kind that owns no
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
	// Order, when set, orders two contents of the value name of a part of the
	// kind, as cmp.Compare orders a and b, so a floor may raise the value. It
	// fails for a value it cannot order. A kind with none cannot be floored.
	Order func(name, a, b string) (int, error)
}

// Part returns a part of kind k with args.
func (k *PartKind) Part(args ...string) Part {
	return Part{kind: k, args: args}
}

// noKind is the kind of the zero Part, which an Exclusive output holds: one
// that owns nothing and allows nothing.
var noKind PartKind

// Normalizes reports whether p is a normalizer's claim, such as Layout:
// all of a file that no other output owns, which yields to every
// other claim, and which several generators may hold, since what a normalizer
// writes follows from what the owners of the rest chose.
func (p Part) Normalizes() bool {
	return p.partKind().Normalizes
}

// ChoosesValues reports whether p's kind has its holder decide which values a
// file holds, though not the value of one it keeps.
func (p Part) ChoosesValues() bool {
	return p.partKind().ChoosesValues
}

// KeepsEachValue reports whether every value in both was and is has the same
// content in each, though is may have gained a value or lost one: the Keeps of
// a kind whose values a normalizer may add or drop, but whose owner holds the
// value of each it keeps.
func KeepsEachValue(was, is []Value) bool {
	for _, w := range was {
		for _, v := range is {
			if v.Name == w.Name && v.Content != w.Content {
				return false
			}
		}
	}

	return true
}

// The kinds of part the engine knows, one for each constructor below: those
// of the formats it reads. A package that owns another format holds its kinds,
// and registers their constructors with RegisterPart.
var (
	regions            = &PartKind{Name: "Regions", Mask: maskRegions, Owns: "region"}
	lineCommentRegions = &PartKind{
		Name: "LineCommentRegions", Mask: maskLineCommentRegions, Owns: "region",
	}
	field        = &PartKind{Name: "Field", Mask: maskField, Owns: "field"}
	integerField = FieldKind("IntegerField", orderIntegers)
	layout       = &PartKind{Name: "Layout", Normalizes: true}
	tomlKeys     = &PartKind{Name: "TOMLKeys", Mask: maskTOMLKeys, Owns: "TOML key"}
	cleanup      = &PartKind{
		Name:    "Cleanup",
		Allows:  func(_, is bool) bool { return !is },
		Allowed: "remove",
	}
	seed = &PartKind{
		Name:    "Seed",
		Allows:  func(was, _ bool) bool { return !was },
		Allowed: "create",
	}
)

// Regions is the text of each region named names, or of every region without
// names: what lies between the HTML comments that mark its BEGIN and END, the
// markers included.
func Regions(names ...string) Part {
	return regions.Part(names...)
}

// LineCommentRegions is the text of each region named names, or of every
// region without names, as Regions is, in a file whose comments are lines
// that start with prefix: its markers are the lines prefix BEGIN name and
// prefix END name, such as # BEGIN name. The declaring generator names the
// prefix, since a file's comment syntax is its format's.
func LineCommentRegions(prefix string, names ...string) Part {
	return lineCommentRegions.Part(append([]string{prefix}, names...)...)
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

// TOMLKeys is the values of the TOML keys at paths, each a dotted key in which
// an asterisk stands for any one element, such as `modules.*.source`. A
// table's header holds no value, so the owner of a table's keys may add,
// remove and order the table, but every other line of the file, and a comment
// after a header, stays in its table, in its order.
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

// Marked reports whether p is regions that markers of their own set apart, as Regions
// and LineCommentRegions are. Such a part is found line by line, whatever format the
// file is in, so what another marked part owns may be taken out of the file first.
func (p Part) Marked() bool {
	return p.kind == regions || p.kind == lineCommentRegions
}

// String returns the part as it is declared.
func (p Part) String() string {
	return p.partKind().Name + "(" + strings.Join(p.args, ", ") + ")"
}

// Masked is a file's text with what a part owns replaced by Owned, and what it
// owns.
type Masked struct {
	Text   string
	Values []Value
	// Ranges are where in the file's own contents, not in Text, each of Values
	// is: every byte of it its owner may change. Two generators may not own the same
	// bytes, whatever kinds of part they own them by. A value its owner may not change
	// where it is, such as a TOML table its owner names whole, has none. One with none
	// is held to one owner by its name alone, so a kind that leaves out the range of a
	// value its owner may change hides what else owns it by another name.
	Ranges []Range
}

// Range is where in a file's contents a value a part owns is, or a piece of it:
// from the byte From up to the byte To. One that holds nothing yet, such as an
// empty region, has From equal to To.
type Range struct {
	// Name is the Name of the Value, or what it would be for one that Values leaves
	// out, such as a key in an array of tables.
	Name     string
	From, To int
}

// Meets reports whether r and o share a byte, or a place where one of them holds
// nothing: one inside the other, or both at the same place. Two where one ends as the
// other begins do not meet.
func (r Range) Meets(o Range) bool {
	return r.From < o.To && o.From < r.To || r.From == o.From && r.To == o.To
}

// Value is one thing a part owns of a file, such as a setter or a region, by
// its name, with its content.
type Value struct {
	Name, Content string
}

// Owned is the text that stands for a part's content once masked, which a
// kind's Mask writes in its place.
const Owned = "\x00owned"

// Mask returns contents with what p owns replaced by Owned, and what it owns,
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
// kept with the table it is in. A comment right above a header, or after it on
// its line, is the header's table's. The values are read as TOML reads them, so
// a value laid out again is the same value.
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

	text, ranges, err := tomlRemainder(contents, owns)

	return Masked{Text: text, Values: found, Ranges: ranges}, err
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
// true for, but table headers and blank lines, after the table it is in: a comment
// right above a header, or after it on its line, is the header's table's. Which lines
// set a key is what the TOML parser says, whatever a value of several lines holds. It
// returns too where the value of each statement it leaves out is, with what follows it
// on its line, so what an owner may change and what is said to be its own are one
// decision. A key that an asterisk stands for is not in a range, though its owner may
// rename it.
func tomlRemainder(
	contents string, owns func(key []string) bool,
) (text string, ranges []Range, err error) {
	var (
		b               strings.Builder
		table, comments []string
	)

	keep := func(lines ...string) {
		for _, line := range lines {
			b.WriteString(strings.Join(table, ".") + "\t" + strings.TrimSpace(line) + "\n")
		}
	}

	p := unstable.Parser{KeepComments: true}
	p.Reset([]byte(contents))

	for p.NextExpression() {
		node := p.Expression()

		if node.Kind == unstable.Comment {
			comments = append(comments, string(node.Data))

			_, below, _ := strings.Cut(contents[node.Raw.Offset+node.Raw.Length:], "\n")
			if next, _, _ := strings.Cut(below, "\n"); strings.TrimSpace(next) != "" {
				continue
			}
		}

		if node.Kind == unstable.Table || node.Kind == unstable.ArrayTable {
			table = tomlNodeKey(node)

			if after := node.Next(); after != nil {
				comments = append(comments, string(after.Data))
			}
		}

		keep(comments...)
		comments = nil

		if node.Kind != unstable.KeyValue {
			continue
		}

		key, lines := slices.Concat(table, tomlNodeKey(node)), tomlLines(contents, node.Raw)
		if !owns(key) {
			keep(strings.Split(lines, "\n")...)

			continue
		}

		ranges = append(ranges, Range{
			Name: strings.Join(key, "."),
			From: tomlValueAt(contents, node), To: int(node.Raw.Offset) + len(lines),
		})
	}

	return b.String(), ranges, p.Error()
}

// tomlValueAt returns where in contents the value that node, a statement, sets
// begins: after its key and the = after it.
func tomlValueAt(contents string, node *unstable.Node) int {
	end := 0

	for it := node.Key(); it.Next(); {
		element := it.Node().Raw
		end = int(element.Offset + element.Length)
	}

	return end + strings.Index(contents[end:], "=") + 1
}

// tomlNodeKey returns the elements of the key of node, a table header or a
// statement that sets a key.
func tomlNodeKey(node *unstable.Node) []string {
	var key []string
	for it := node.Key(); it.Next(); {
		key = append(key, string(it.Node().Data))
	}

	return key
}

// tomlLines returns the text of contents from the start of r to the end of the
// line r ends in, so with the comment after it.
func tomlLines(contents string, r unstable.Range) string {
	end := r.Offset + r.Length
	rest, _, _ := strings.Cut(contents[end:], "\n")

	return contents[r.Offset:end] + rest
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
				return fmt.Errorf("encode %s: %w", strings.Join(at, "."), err)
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

// marker matches a region's markers, as HTML comments.
var marker = regexp.MustCompile(`^<!-- (BEGIN|END) (\S+) -->$`)

// maskRegions masks each region of names, or every region without names,
// marked by HTML comments.
func maskRegions(contents string, names []string) (Masked, error) {
	return maskMarked(contents, names, marker)
}

// maskLineCommentRegions masks each region of args[1:], or every region
// without them, marked by line comments that start with args[0].
func maskLineCommentRegions(contents string, args []string) (Masked, error) {
	if len(args) == 0 || args[0] == "" {
		return Masked{}, errors.New("LineCommentRegions names no comment prefix")
	}

	lineMarker := regexp.MustCompile(`^` + regexp.QuoteMeta(args[0]) + ` (BEGIN|END) (\S+)$`)

	return maskMarked(contents, args[1:], lineMarker)
}

// maskMarked masks each region of names, or every region without names, whose
// markers marks matches: BEGIN or END, and the region's name.
func maskMarked(contents string, names []string, marks *regexp.Regexp) (Masked, error) {
	var (
		b, inner strings.Builder
		m        Masked
	)

	open, at := "", 0

	for line := range strings.Lines(contents) {
		verb, name := "", ""
		if sub := marks.FindStringSubmatch(strings.TrimRight(line, "\n")); sub != nil {
			verb, name = sub[1], sub[2]
		}

		switch {
		case verb == "BEGIN" && open == "" && (len(names) == 0 || slices.Contains(names, name)):
			open = name

			inner.Reset()
			b.WriteString(Owned + " " + open + "\n")
		case verb == "END" && name == open:
			m.Values = append(m.Values, Value{open, inner.String()})
			m.Ranges = append(m.Ranges, Range{Name: open, From: at - inner.Len(), To: at})
			open = ""
		case open == "":
			b.WriteString(line)
		default:
			inner.WriteString(line)
		}

		at += len(line)
	}

	if open != "" {
		return Masked{}, fmt.Errorf("region %s has no END marker", open)
	}

	m.Text = b.String()

	return m, nil
}

// maskField masks the value of the field at keys in each YAML document: its
// line after the key, and every line after it that valueEnd says is the value's.
func maskField(contents string, keys []string) (Masked, error) {
	lines := strings.SplitAfter(contents, "\n")
	dec := yaml.NewDecoder(strings.NewReader(contents))

	// starts holds where each line begins.
	starts := make([]int, len(lines)+1)
	for i, line := range lines {
		starts[i+1] = starts[i] + len(line)
	}

	var m Masked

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
			return Masked{}, fmt.Errorf("encode %s: %w", strings.Join(keys, "."), err)
		}

		name := strings.Join(keys, ".")
		m.Values = append(m.Values, Value{name, string(b)})
		first := key.Line - 1
		at := fieldValueAt(lines[first], key)
		last := valueEnd(lines, first+1, key.Column, node)

		lines[first] = lines[first][:key.Column-1] + key.Value + ": " + Owned + "\n"
		clear(lines[first+1 : last])

		m.Ranges = append(m.Ranges, Range{Name: name, From: starts[first] + at, To: starts[last]})
	}

	m.Text = strings.Join(lines, "")

	return m, nil
}

// fieldValueAt returns where in line what follows key, a key on it, begins: after the
// colon that ends it, past any colon a quoted key holds.
func fieldValueAt(line string, key *yaml.Node) int {
	at := key.Column - 1
	if key.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) == 0 {
		at += len(key.Value)
	} else {
		at += 1 + strings.IndexByte(line[at+1:], line[at]) + 1
	}

	return at + strings.Index(line[at:], ":") + 1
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

// valueEnd returns the index of the line after the last of value, that of the key at
// column, whose lines after the key's begin at next: each line that continues it, and the
// blank ones after those. A comment may be anywhere on its line, so one left of the
// value's lines is in the value only when a line that continues it follows.
func valueEnd(lines []string, next, column int, value *yaml.Node) int {
	end := next

	for i := next; i < len(lines); i++ {
		text := strings.TrimSpace(lines[i])

		switch {
		case text == "":
			if end == i {
				end++
			}
		case continues(strings.TrimRight(lines[i], "\n"), column, value):
			end = i + 1
		case !strings.HasPrefix(text, "#"):
			return end
		}
	}

	return end
}

// continues reports whether line, not blank, is part of the value of the key at column: indented
// past the key, or at the key's own indent, as YAML allows, an item of a sequence, which
// yaml.v3 writes there, or the end of a value in braces or brackets, alone on its line.
func continues(line string, column int, value *yaml.Node) bool {
	item := strings.TrimLeft(line, " ")
	if at := indent(line); at != column {
		return at > column
	}

	if value.Style&yaml.FlowStyle != 0 {
		end := "}"
		if value.Kind == yaml.SequenceNode {
			end = "]"
		}

		after, closes := strings.CutPrefix(item, end)
		after = strings.TrimSpace(after)

		return closes && (after == "" || strings.HasPrefix(after, "#"))
	}

	return value.Kind == yaml.SequenceNode && (item == "-" || strings.HasPrefix(item, "- "))
}

// Keeps reports whether a normalizer's change, from was to is, the values of p
// in a file, leaves them to their owner: every one as it was, but as p's kind
// allows a normalizer to add or drop one, when the normalizer chooses which
// values a file holds, as ChoosesValues reports. Of one in both, the value is
// its owner's.
func (p Part) Keeps(was, is []Value, choosesPins bool) bool {
	if keeps := p.partKind().Keeps; keeps != nil {
		return keeps(was, is, choosesPins)
	}

	return slices.Equal(was, is)
}

// Order orders a and b, two contents of p's value name, as p's kind does.
func (p Part) Order(name, a, b string) (int, error) {
	order := p.partKind().Order
	if order == nil {
		return 0, fmt.Errorf("%s orders no value", p)
	}

	return order(name, a, b)
}

// Rises returns is, the values of p in a file after a floor's change, with
// each that rose from was, in p's order, set back to its content in was, and
// the names of those that rose. Of several values by one name, such as a field
// of each document of a file, the first of was is the first of is, and so on.
// It fails for a value that changed but did not rise. A floor's change raised
// values and did nothing else when what it returns equals was.
func (p Part) Rises(was, is []Value) ([]Value, []string, error) {
	before := map[string][]string{}
	for _, v := range was {
		before[v.Name] = append(before[v.Name], v.Content)
	}

	kept := slices.Clone(is)

	var rose []string

	for i, v := range kept {
		contents := before[v.Name]
		if len(contents) == 0 {
			continue
		}

		content := contents[0]
		before[v.Name] = contents[1:]

		if content == v.Content {
			continue
		}

		order, err := p.Order(v.Name, content, v.Content)
		if err != nil {
			return nil, nil, err
		}

		if order >= 0 {
			return nil, nil, fmt.Errorf("the %s %s moves from %s to %s, which is no rise",
				p.Owns(), v.Name, content, v.Content)
		}

		kept[i].Content = content

		rose = append(rose, v.Name)
	}

	return kept, rose, nil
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

// partKind returns the kind of p, or noKind for the zero Part.
func (p Part) partKind() *PartKind {
	if p.kind == nil {
		return &noKind
	}

	return p.kind
}

const (
	// Attributes is the name of the file that says which files are generated.
	Attributes = ".gitattributes"
	// AttributesFiles are the workspace's .gitattributes files: what reads
	// which files are generated reads each, since each marks files below it.
	AttributesFiles = "**/" + Attributes
)

// YAMLFiles are the patterns of the workspace's YAML files.
var YAMLFiles = []string{"**/*.yaml", "**/*.yml"}
