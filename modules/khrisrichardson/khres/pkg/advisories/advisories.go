// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package advisories registers the sources of a workspace's known
// vulnerabilities, one for each ecosystem whose packages the workspace pins,
// and writes and applies the file that records them.
//
// A source names the packages the workspace pins in its ecosystem, from that
// ecosystem's own files, reads their advisories from its database, and raises
// each pin below a fix to the fix. The package that knows an ecosystem
// registers its source in init, as a part's owner registers the part, so a
// consumer that writes or applies the file names no ecosystem: it reads one
// section of the file for each registered source, keyed by the source's name.
//
// The file also records which packages each source was asked about, so that one with
// no known vulnerability differs from one that nobody looked up. Unasked names those.
// The file covers what a lock locks beside the pins, where a source can read that, so
// that a check of it can judge by the file, as Recorded reads it, or by what Ask asks now
// where there is no file. AskedOn returns the day the file was written, since
// the revision a source records of its database is no older for a file that was written long
// ago. Differences finds what a file says otherwise than the sources do, as one that was
// edited does.
package advisories

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A Source is the advisories of one ecosystem's packages.
type Source struct {
	// Name keys the source's section of the file, such as "go".
	Name string
	// Files are the patterns of the files that pin the source's packages,
	// which Pinned reads and Raise raises. A source with Find may have a stand-in
	// among them, for files that a pattern cannot name.
	Files []string
	// Find returns the files of source that pin the source's packages and that it raises,
	// for a source whose Files have a stand-in. Without it, they are those that Files match.
	Find func(ctx context.Context, source tree.Tree) ([]string, error)
	// Outputs are what Raise writes of those files: the part of each it
	// raises as a floor, and any part it may also change, such as what a
	// normalizer derives. Each names its files by patterns among Files, or, for a
	// source with Find, by patterns of the files it finds, which are all it raises. A
	// consumer declares the generator that applies the file with every
	// source's Outputs, so a source states once what it raises.
	Outputs []declaration.Output
	// Marks reports whether Pinned names the package of purl where a marker of one of
	// Files pins it. A source that reads no marked pin, but a form of its ecosystem's own
	// such as go.mod, has none.
	Marks func(purl string) bool
	// Pinned returns the packages source pins in the source's ecosystem, by
	// name, each with the versions it pins.
	Pinned func(ctx context.Context, source tree.Tree) (map[string][]string, error)
	// Locks are the patterns of the files that lock packages of the source beside the pinned
	// ones, and Locked returns those that source's lock, as Pinned returns the pinned ones.
	// The advisories cover them too, but Raise raises none of these files and Unasked names
	// none of these packages. A source has both or neither.
	Locks  []string
	Locked func(ctx context.Context, source tree.Tree) (map[string][]string, error)
	// Fetch returns the source's section: the advisories of pinned, read
	// from its database through client, with the revision of the database
	// it read and whatever Raise needs to apply them offline to the
	// versions pinned holds. What Locked returns is among pinned.
	Fetch func(
		ctx context.Context, client *http.Client, pinned map[string][]string,
	) (json.RawMessage, error)
	// Brings returns the packages that section covers beside those Fetch was given, since a
	// fix would bring them in or a pinned version locks them, by name. A source with none of
	// either has none.
	Brings func(section json.RawMessage) ([]string, error)
	// Unread says which versions that section names nothing could read, so that each was only
	// looked for among the pinned ones by its text, as a release older than the way its
	// ecosystem writes versions, and which packages it names no version of, so that no pin was
	// judged by it. A source that reads every version has none.
	Unread func(section json.RawMessage) ([]string, error)
	// Differs returns what the section of a file says otherwise than the source does now, for
	// Differences. Without it, nothing can tell a file that was edited by hand.
	Differs func(ctx context.Context, client *http.Client, c *Comparison) ([]Difference, error)
	// Raise returns contents, the file name, with each pin below a fix that
	// section records raised to the fix, and never lowered. It reads no
	// network, so a reconcile may apply the file in every run.
	Raise func(section json.RawMessage, name, contents string) (string, error)
	// RaiseWithin does what Raise does, but for a fix that would move any
	// pin where keeps says it may not go: it leaves that one out and returns
	// it. A pin that may go part of the way to its fix still does. With no
	// keeps, every pin may go anywhere. A source has this or Raise, and one
	// that only has Raise raises nothing within the rules of a workspace.
	RaiseWithin func(
		ctx context.Context, section json.RawMessage, file *File, keeps Keeps,
	) (contents string, held []Held, err error)
}

// A File is a file whose pins a source raises.
type File struct {
	// Name is the file's path from the workspace's root.
	Name string
	// Contents is what it holds.
	Contents string
	// Tree is the workspace's files that the registered sources read, for a source
	// whose raise of one file moves a pin of another, or nil to read this file alone.
	Tree tree.Tree
}

// Pin is a version of a package that a file of the workspace pins.
type Pin struct {
	// File is the file, and Line the line in it, from 1.
	File string
	Line int
	// Name is the package as its ecosystem names it, and Purl its package URL,
	// without a version.
	Name, Purl string
	// Version is the version pinned.
	Version string
}

// Keeps returns why pin may not move to version, as a rule of the workspace says it, or
// "" when it may.
type Keeps func(pin *Pin, version string) (why string)

// Held is a pin that stays with known vulnerabilities: a workspace's rules keep it from
// their fix, or no version fixes them.
type Held struct {
	// Pin is the pin, and Fix the version that would fix it, or "" when none does.
	Pin Pin
	Fix string
	// Vulnerabilities are the IDs of those the fix would clear, once every pin
	// that may move has. With no fix, they are those that are left at Version, where the
	// pin ends, and Named are the ones that name Version itself and no range, so another
	// version is free of them.
	Vulnerabilities []string
	Named           []string
	// Trades are, with no fix, the versions that are free of some of Vulnerabilities and
	// have others.
	Trades []Trade
	// Kept is the pin a rule keeps from Version: Pin itself, or another that the
	// fix would move there, or a package that the fix would bring in, which nothing
	// pins yet and has no version. Why is what the rule says.
	Kept    Pin
	Version string
	Why     string
}

// Trade is a version that fixes some of a pin's vulnerabilities, Fixes, and has others
// itself, Has, each by its ID.
type Trade struct {
	Version    string
	Fixes, Has []string
}

// askedKey keys what each source was asked about, and askedOnKey the day it was asked,
// neither of which is a source's section.
const (
	askedKey   = "asked"
	askedOnKey = "askedOn"
)

// now returns the time Write writes the day of, which a test replaces.
var now = time.Now

var (
	// sources are the registered sources, by name.
	sources = map[string]Source{}
	// refused holds why Register refused each source it refused.
	refused []error
	// mu guards sources.
	mu sync.Mutex
)

// Register registers s, the source of an ecosystem's advisories. The package
// that knows the ecosystem registers it in init. It refuses a source that
// lacks a name, a step or a file pattern, one with both ways to raise, and a
// name registered already,
// since two sources would write one section; an init returns no error, so
// Write and Raise fail with each it refused.
func Register(s *Source) {
	mu.Lock()
	defer mu.Unlock()

	if err := add(sources, s); err != nil {
		refused = append(refused, err)
	}
}

// add adds s to r, or returns why Register refuses it.
func add(r map[string]Source, s *Source) error {
	if s.Name == "" || len(s.Files) == 0 || s.Pinned == nil || s.Fetch == nil ||
		(s.Raise == nil) == (s.RaiseWithin == nil) {
		return fmt.Errorf("advisories: source %q lacks a name, a file pattern or a step, "+
			"or has two that raise", s.Name)
	}

	if (len(s.Locks) == 0) != (s.Locked == nil) {
		return fmt.Errorf("advisories: source %q has files that lock packages or reads them, "+
			"and not both", s.Name)
	}

	if s.Name == askedKey || s.Name == askedOnKey {
		return fmt.Errorf("advisories: no source may be named %s", s.Name)
	}

	if len(s.Outputs) == 0 {
		return fmt.Errorf("advisories: source %q declares nothing it raises", s.Name)
	}

	for _, o := range s.Outputs {
		for _, p := range o.Paths {
			if s.Find == nil && !slices.Contains(s.Files, p) {
				return fmt.Errorf("advisories: source %q raises %s, which is not among its files", s.Name, p)
			}
		}
	}

	if _, ok := r[s.Name]; ok {
		return fmt.Errorf("advisories: source %q is registered twice", s.Name)
	}

	r[s.Name] = *s

	return nil
}

// Refused returns an error naming each source Register refused, or nil.
func Refused() error {
	mu.Lock()
	defer mu.Unlock()

	return errors.Join(refused...)
}

// Sources returns the registered sources, sorted by name.
func Sources() []Source {
	registered := registered()

	out := make([]Source, len(registered))
	for i, s := range registered {
		out[i] = *s
	}

	return out
}

// registered returns what Sources does, each a copy of its own.
func registered() []*Source {
	mu.Lock()
	defer mu.Unlock()

	out := make([]*Source, 0, len(sources))
	for name := range sources {
		s := sources[name]
		out = append(out, &s)
	}

	slices.SortFunc(out, func(a, b *Source) int { return cmp.Compare(a.Name, b.Name) })

	return out
}

// Files returns the patterns and stand-ins of the files some registered source raises, each
// once. Pinning finds the files themselves.
func Files() []string {
	var out []string

	for _, s := range registered() {
		for _, f := range s.Files {
			if !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}

	return out
}

// Pinning returns the files of source that pin the packages of a registered source,
// sorted, each once.
func Pinning(ctx context.Context, source tree.Tree) ([]string, error) {
	var out []string

	for _, s := range registered() {
		var (
			files []string
			err   error
		)

		if s.Find != nil {
			files, err = s.Find(ctx, source)
		} else {
			files, err = source.Matching(ctx, s.Files)
		}

		if err != nil {
			return nil, fmt.Errorf("%s: the files that pin its packages: %w", s.Name, err)
		}

		out = append(out, files...)
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// reads reports whether s raises the file name when it pins a package of s.
func (s *Source) reads(name string) (bool, error) {
	patterns := s.Files

	if s.Find != nil {
		patterns = nil
		for i := range s.Outputs {
			patterns = append(patterns, s.Outputs[i].Paths...)
		}
	}

	return tree.AtOrUnder(name, patterns)
}

// Write returns the file of source's advisories: for each registered source,
// by its name, its section, read through client, and the packages it was asked about, with
// the day in UTC. Those are the pinned ones, the locked ones and what its section brings in.
func Write(ctx context.Context, client *http.Client, source tree.Tree) ([]byte, error) {
	if err := Refused(); err != nil {
		return nil, err
	}

	out, asked := map[string]any{}, map[string][]string{}

	for _, s := range registered() {
		section, names, err := s.ask(ctx, client, source)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Name, err)
		}

		out[s.Name], asked[s.Name] = section, names
	}

	out[askedKey], out[askedOnKey] = asked, now().UTC().Format(time.DateOnly)

	contents, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the advisories: %w", err)
	}

	return append(contents, '\n'), nil
}

// ask returns s's section of source's advisories, read through client, and the packages it
// covers, sorted.
func (s *Source) ask(
	ctx context.Context, client *http.Client, source tree.Tree,
) (section json.RawMessage, names []string, err error) {
	packages, err := s.packages(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	return s.askAbout(ctx, client, packages)
}

// packages returns the packages of s that source pins and locks, by name, each with its
// versions.
func (s *Source) packages(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	covered, err := s.Pinned(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("the pinned packages: %w", err)
	}

	var locked map[string][]string

	if s.Locked != nil {
		if locked, err = s.Locked(ctx, source); err != nil {
			return nil, fmt.Errorf("the locked packages: %w", err)
		}
	}

	return Join(covered, locked), nil
}

// askAbout returns s's section of the advisories of packages, read through client, and the
// packages it covers, sorted: those, and what the section brings in.
func (s *Source) askAbout(
	ctx context.Context, client *http.Client, packages map[string][]string,
) (section json.RawMessage, names []string, err error) {
	if section, err = s.Fetch(ctx, client, packages); err != nil {
		return nil, nil, fmt.Errorf("the advisories: %w", err)
	}

	names = slices.AppendSeq(make([]string, 0, len(packages)), maps.Keys(packages))

	if s.Brings != nil {
		brought, err := s.Brings(section)
		if err != nil {
			return nil, nil, fmt.Errorf("what the section brings in: %w", err)
		}

		names = append(names, brought...)
	}

	slices.Sort(names)

	return section, slices.Compact(names), nil
}

// Join returns the packages of each of all, by name, each with every version they have of it,
// sorted, once. It changes none of them.
func Join(all ...map[string][]string) map[string][]string {
	out := map[string][]string{}

	for _, packages := range all {
		for name, versions := range packages {
			joined := slices.Concat(out[name], versions)
			slices.Sort(joined)
			out[name] = slices.Compact(joined)
		}
	}

	return out
}

// AskedOn returns the day, in UTC, that file, the advisories Write wrote, was written, as
// 2026-12-29, or "" when file does not say.
func AskedOn(file []byte) (string, error) {
	var read struct {
		AskedOn string `json:"askedOn"`
	}
	if err := json.Unmarshal(file, &read); err != nil {
		return "", fmt.Errorf("parse the advisories: %w", err)
	}

	if read.AskedOn == "" {
		return "", nil
	}

	if _, err := time.Parse(time.DateOnly, read.AskedOn); err != nil {
		return "", fmt.Errorf("the day of the advisories: %w", err)
	}

	return read.AskedOn, nil
}

// Unasked returns the packages source pins that file, the advisories Write wrote, was not
// asked about, each after its source's name, in order. Nothing in file says whether one of
// them has a known vulnerability.
func Unasked(ctx context.Context, file []byte, source tree.Tree) ([]string, error) {
	if err := Refused(); err != nil {
		return nil, err
	}

	var read struct {
		Asked map[string][]string `json:"asked"`
	}
	if err := json.Unmarshal(file, &read); err != nil {
		return nil, fmt.Errorf("parse the advisories: %w", err)
	}

	var unasked []string

	for _, s := range registered() {
		pinned, err := s.Pinned(ctx, source)
		if err != nil {
			return nil, fmt.Errorf("%s: the pinned packages: %w", s.Name, err)
		}

		for _, name := range slices.Sorted(maps.Keys(pinned)) {
			if !slices.Contains(read.Asked[s.Name], name) {
				unasked = append(unasked, s.Name+" "+name)
			}
		}
	}

	return unasked, nil
}

// Unread returns what each registered source says of the versions in its section of file, the
// advisories Write wrote, that it could not read, each after the source's name, in order.
func Unread(file []byte) ([]string, error) {
	if err := Refused(); err != nil {
		return nil, err
	}

	var sections map[string]json.RawMessage
	if err := json.Unmarshal(file, &sections); err != nil {
		return nil, fmt.Errorf("parse the advisories: %w", err)
	}

	var unread []string

	for _, s := range registered() {
		section, ok := sections[s.Name]
		if !ok || s.Unread == nil {
			continue
		}

		said, err := s.Unread(section)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Name, err)
		}

		for _, one := range said {
			unread = append(unread, s.Name+" "+one)
		}
	}

	return unread, nil
}

// Judged returns those of purls, the packages that markers of the file name pin, that a
// registered source reads there, and whether a source reads name for pins of another form.
// Nothing says of the others whether one has a known vulnerability.
func Judged(name string, purls []string) (judged []string, otherwise bool, err error) {
	if err := Refused(); err != nil {
		return nil, false, err
	}

	for _, s := range registered() {
		reads, err := s.reads(name)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", s.Name, err)
		}

		if !reads {
			continue
		}

		if s.Marks == nil {
			otherwise = true

			continue
		}

		for _, purl := range purls {
			if s.Marks(purl) && !slices.Contains(judged, purl) {
				judged = append(judged, purl)
			}
		}
	}

	return judged, otherwise, nil
}

// Raise returns contents, the file name, with each pin below a fix that file,
// the advisories Write wrote, records raised to the fix, by every registered
// source whose files name matches. A source the file has no section of raises
// nothing.
func Raise(file []byte, name, contents string) (string, error) {
	raised, _, err := RaiseWithin(
		context.Background(), file, &File{Name: name, Contents: contents}, nil)

	return raised, err
}

// RaiseWithin returns what Raise does of pinned, but for each fix that would move a pin
// where keeps says it may not go, which it leaves out and returns, in the order of the
// sources and of what each names. It fails for a source that cannot leave one out.
func RaiseWithin(
	ctx context.Context, file []byte, pinned *File, keeps Keeps,
) (string, []Held, error) {
	if err := Refused(); err != nil {
		return "", nil, err
	}

	var sections map[string]json.RawMessage
	if err := json.Unmarshal(file, &sections); err != nil {
		return "", nil, fmt.Errorf("parse the advisories: %w", err)
	}

	var held []Held

	at := *pinned

	for _, s := range registered() {
		section, ok := sections[s.Name]
		if !ok {
			continue
		}

		pins, err := s.reads(at.Name)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", s.Name, err)
		}

		if !pins {
			continue
		}

		raised, kept, err := s.raise(ctx, section, &at, keeps)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %s: %w", s.Name, at.Name, err)
		}

		at.Contents, held = raised, append(held, kept...)
	}

	return at.Contents, held, nil
}

// raise raises file's pins as s does, within keeps.
func (s *Source) raise(
	ctx context.Context, section json.RawMessage, file *File, keeps Keeps,
) (string, []Held, error) {
	if s.RaiseWithin != nil {
		return s.RaiseWithin(ctx, section, file, keeps)
	}

	raised, err := s.Raise(section, file.Name, file.Contents)
	if err == nil && keeps != nil && raised != file.Contents {
		return "", nil, errors.New("it raises a pin without asking the workspace's rules, " +
			"which its RaiseWithin would")
	}

	return raised, nil, err
}
