// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package advisories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// fakeName is the source this test registers, which no ecosystem's package
// knows of, and fakeFile the file it pins in.
const (
	fakeName = "fake"
	fakeFile = "fake.txt"
	// alpha is what a file that pins one word holds.
	alpha = "alpha\n"
	// gamma is the word that fixing one brings in.
	gamma = "gamma"
	// beta is another word that a file may pin.
	beta = "beta"
)

// fakeFiles are the files fake pins in.
var fakeFiles = []string{"**/" + fakeFile}

// fake is a source registered here rather than in any consumer: it pins the
// words of fake.txt and fixes each by appending "+fixed".
var fake = Source{
	Name:    fakeName,
	Files:   fakeFiles,
	Outputs: []declaration.Output{{Kind: declaration.Exclusive, Paths: fakeFiles}},
	Pinned: func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
		contents, err := source.Contents(ctx, fakeFile)

		pinned := map[string][]string{}
		for word := range strings.FieldsSeq(contents) {
			pinned[word] = nil
		}

		return pinned, err
	},
	Fetch: func(
		_ context.Context, _ *http.Client, pinned map[string][]string,
	) (json.RawMessage, error) {
		words := slices.Sorted(maps.Keys(pinned))

		return json.Marshal(map[string]any{"modified": "today", "pinned": words})
	},
	Brings: func(section json.RawMessage) ([]string, error) {
		if strings.Contains(string(section), strings.TrimSpace(alpha)) {
			return []string{gamma}, nil
		}

		return nil, nil
	},
	Unread: func(section json.RawMessage) ([]string, error) {
		if !json.Valid(section) || string(section) == "0" {
			return nil, errors.New("no section")
		}

		return []string{beta}, nil
	},
	Raise: func(section json.RawMessage, _, contents string) (string, error) {
		var s struct {
			Pinned []string `json:"pinned"`
		}
		if err := json.Unmarshal(section, &s); err != nil {
			return "", fmt.Errorf("read the section: %w", err)
		}

		for _, p := range s.Pinned {
			contents = strings.ReplaceAll(contents, p, p+"+fixed")
		}

		return contents, nil
	},
}

//nolint:gochecknoinits // the test registers its source as a package that knows an ecosystem does
func init() {
	Register(&fake)
}

// A source registered outside any consumer shows up in the file Write writes,
// under its name, and Raise applies its section to its files only.
func TestRegisteredSource(t *testing.T) {
	source := tree.Files{fakeFile: "alpha beta\n"}

	file, err := Write(context.Background(), nil, source)
	if err != nil {
		t.Fatal(err)
	}

	var sections map[string]json.RawMessage
	if err = json.Unmarshal(file, &sections); err != nil {
		t.Fatal(err)
	}

	if _, ok := sections[fakeName]; !ok {
		t.Fatalf("Write wrote no %s section:\n%s", fakeName, file)
	}

	got, err := Raise(file, "a/"+fakeFile, "alpha beta\n")
	if err != nil || got != "alpha+fixed beta+fixed\n" {
		t.Errorf("Raise of %s = %q, %v, want each word fixed", fakeFile, got, err)
	}

	if got, err := Raise(file, "a/other.txt", alpha); err != nil || got != alpha {
		t.Errorf("Raise of a file no source pins in = %q, %v, want it unchanged", got, err)
	}

	// At the root of the workspace too, and not a file whose name only ends the same.
	if got, err := Raise(file, fakeFile, alpha); err != nil || got != "alpha+fixed\n" {
		t.Errorf("Raise of %s at the root = %q, %v, want its word fixed", fakeFile, got, err)
	}

	if got, err := Raise(file, "a/not"+fakeFile, alpha); err != nil || got != alpha {
		t.Errorf("Raise of not%s = %q, %v, want it unchanged", fakeFile, got, err)
	}

	if files := Files(); len(files) != 1 || files[0] != "**/"+fakeFile {
		t.Errorf("Files = %v, want the fake source's", files)
	}
}

// Without a Find, a source's files are those its Files match.
func TestPinning(t *testing.T) {
	files, err := Pinning(t.Context(), tree.Files{"a/" + fakeFile: "", "b.txt": "", fakeFile: ""})
	if want := []string{"a/" + fakeFile, fakeFile}; err != nil || !slices.Equal(files, want) {
		t.Errorf("Pinning = %q, %v; want %q", files, err, want)
	}
}

// A source that finds its files raises those its outputs name, whatever stand-in its Files
// have, and Pinning returns what it finds.
func TestSourceFinds(t *testing.T) {
	const found = "found.txt"

	finds := fake
	finds.Name, finds.Files = "finds", []string{"a:stand-in"}
	finds.Outputs = []declaration.Output{{Kind: declaration.Exclusive, Paths: []string{"**/*.txt"}}}
	finds.Find = func(context.Context, tree.Tree) ([]string, error) { return []string{found}, nil }

	of := map[string]Source{}
	if err := add(of, &finds); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]bool{found: true, "a/b.txt": true, "a.yaml": false} {
		if got, err := finds.reads(name); err != nil || got != want {
			t.Errorf("reads(%s) = %v, %v; want %v", name, got, err, want)
		}
	}

	sources[finds.Name] = finds

	t.Cleanup(func() { delete(sources, finds.Name) })

	files, err := Pinning(t.Context(), tree.Files{found: "", fakeFile: ""})
	if want := []string{fakeFile, found}; err != nil || !slices.Equal(files, want) {
		t.Errorf("Pinning = %q, %v; want %q", files, err, want)
	}

	finds.Find = nil
	if err := add(map[string]Source{}, &finds); err == nil {
		t.Error("a source with no Find may raise files that it does not name")
	}
}

// A source that raises within rules is given the file, its tree and the rules, and what it
// holds is returned. One that cannot fails when it would raise a pin, and only then.
func TestRaiseWithin(t *testing.T) {
	const why = "a rule"

	within := fake
	within.Raise, within.RaiseWithin = nil, func(
		ctx context.Context, _ json.RawMessage, file *File, keeps Keeps,
	) (string, []Held, error) {
		pin := Pin{File: file.Name, Name: strings.TrimSpace(file.Contents)}

		other, err := file.Tree.Contents(ctx, "other")
		if err != nil {
			return "", nil, err
		}

		return other, []Held{{Pin: pin, Why: keeps(&pin, "2")}}, nil
	}

	within.Name = "within"
	sources[within.Name] = within

	t.Cleanup(func() { delete(sources, within.Name) })

	section := json.RawMessage(`{"pinned": ["alpha"]}`)
	keeps := func(pin *Pin, version string) string { return why + " of " + pin.Name + " " + version }

	got, held, err := RaiseWithin(t.Context(), []byte(`{"within": {}}`), &File{
		Name: fakeFile, Contents: alpha, Tree: tree.Files{"other": "raised\n"},
	}, keeps)
	if err != nil || got != "raised\n" || len(held) != 1 || held[0].Why != why+" of alpha 2" {
		t.Errorf("raise = %q, %v, %v; want what the source returns", got, held, err)
	}

	for contents, fails := range map[string]bool{alpha: true, "beta\n": false} {
		file := &File{Name: fakeFile, Contents: contents}

		got, _, err := fake.raise(t.Context(), section, file, keeps)
		if (err != nil) != fails || !fails && got != contents {
			t.Errorf("raise of %q by a source that asks no rule = %q, %v", contents, got, err)
		}

		if _, _, err := fake.raise(t.Context(), section, file, nil); err != nil {
			t.Errorf("raise of %q with no rules: %v", contents, err)
		}
	}
}

// withOutputs returns fake, named name, with outputs in place of its own.
func withOutputs(name string, outputs ...declaration.Output) Source {
	s := fake
	s.Name, s.Outputs = name, outputs

	return s
}

// lacking returns fake, under another name, without what take takes out.
func lacking(take func(*Source)) Source {
	s := fake
	s.Name = "lacking"
	take(&s)

	return s
}

// Register refuses a source without its steps, without what it raises or
// raising outside its files, and a second source of a name, and Write and
// Raise then fail, naming it.
func TestRegisterRefuses(t *testing.T) {
	for name, s := range map[string]Source{
		"no steps":     {Name: "empty", Files: []string{"**/x"}},
		"no name":      lacking(func(s *Source) { s.Name = "" }),
		"no file":      lacking(func(s *Source) { s.Files = nil }),
		"no Pinned":    lacking(func(s *Source) { s.Pinned = nil }),
		"no Fetch":     lacking(func(s *Source) { s.Fetch = nil }),
		"no raise":     lacking(func(s *Source) { s.Raise = nil }),
		"a name twice": fake,
		"two that raise": func() Source {
			s := fake
			s.Name, s.RaiseWithin = "twice", func(
				context.Context, json.RawMessage, *File, Keeps,
			) (string, []Held, error) {
				return "", nil, nil
			}

			return s
		}(),
		"the name of what was asked": withOutputs(
			askedKey, declaration.Output{Kind: declaration.Exclusive, Paths: fakeFiles}),
		"no outputs": withOutputs("unraised"),
		"lock files that it does not read": func() Source {
			s := fake
			s.Name, s.Locks = "unread", fakeFiles

			return s
		}(),
		"an output outside its files": withOutputs(
			"outside", declaration.Output{Kind: declaration.Exclusive, Paths: []string{"**/other.txt"}}),
	} {
		if err := add(map[string]Source{fakeName: fake}, &s); err == nil {
			t.Errorf("%s: add refused nothing", name)
		}
	}

	whole := lacking(func(*Source) {})
	if err := add(map[string]Source{fakeName: fake}, &whole); err != nil {
		t.Errorf("a source that lacks nothing: %v", err)
	}

	Register(&fake)

	t.Cleanup(func() { refused = nil })

	if _, err := Write(context.Background(), nil, tree.Files{}); err == nil ||
		!strings.Contains(err.Error(), "registered twice") {
		t.Errorf("Write after a refused registration = %v, want it named", err)
	}

	if _, err := Raise([]byte("{}"), fakeFile, ""); err == nil {
		t.Error("Raise after a refused registration succeeded")
	}
}

// Unasked names what the workspace pins now and the file was not asked about, and every
// pin when the file does not say what it was asked about.
func TestUnasked(t *testing.T) {
	file, err := Write(t.Context(), nil, tree.Files{fakeFile: alpha})
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		file, pins string
		want       []string
	}{
		"the same pins":            {string(file), alpha, nil},
		"one fewer":                {string(file), "", nil},
		"one more":                 {string(file), alpha + "beta\n", []string{"fake beta"}},
		"one that a fix brings in": {string(file), alpha + gamma + "\n", nil},
		"nothing stated":           {`{"fake": {}}`, alpha, []string{"fake alpha"}},
	} {
		got, err := Unasked(t.Context(), []byte(c.file), tree.Files{fakeFile: c.pins})
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v, want %q", name, got, err, c.want)
		}
	}

	if _, err := Unasked(t.Context(), []byte("{"), tree.Files{fakeFile: alpha}); err == nil {
		t.Error("a file that cannot be read has nothing unasked")
	}
}

// What a source can't read in its section is said after the source's name.
func TestUnread(t *testing.T) {
	if said, err := Unread([]byte(`{"fake": {}}`)); err != nil ||
		!slices.Equal(said, []string{fakeName + " " + beta}) {
		t.Errorf("Unread = %q, %v; want the %s of %s", said, err, beta, fakeName)
	}

	if said, err := Unread([]byte(`{"other": {}}`)); err != nil || len(said) != 0 {
		t.Errorf("Unread of no section of its = %q, %v; want none", said, err)
	}

	for _, file := range []string{`{"fake": 0}`, "["} {
		if said, err := Unread([]byte(file)); err == nil {
			t.Errorf("Unread of %s = %q; want an error", file, said)
		}
	}
}

// The file states the day it was written in UTC, which AskedOn returns.
func TestAskedOn(t *testing.T) {
	was := now

	t.Cleanup(func() { now = was })

	now = func() time.Time {
		return time.Date(2026, 12, 31, 20, 0, 0, 0, time.FixedZone("west", -8*60*60))
	}

	file, err := Write(t.Context(), nil, tree.Files{fakeFile: alpha})
	if err != nil {
		t.Fatal(err)
	}

	if got, err := AskedOn(file); err != nil || got != "2027-01-01" {
		t.Errorf("AskedOn = %q, %v; want 2027-01-01", got, err)
	}
}

// A source that reads no marked pin judges none, and its file holds pins of another form.
// A file that no source reads has neither. One that reads marked pins judges those it knows,
// each once.
func TestJudged(t *testing.T) {
	for name, want := range map[string]bool{"a/" + fakeFile: true, "a/other.txt": false} {
		judged, otherwise, err := Judged(name, []string{"pkg:npm/alpha"})
		if err != nil || len(judged) != 0 || otherwise != want {
			t.Errorf("Judged(%s) = %q, %v, %v; want none, %v", name, judged, otherwise, err, want)
		}
	}

	const read, unread = "pkg:npm/alpha", "pkg:npm/beta"

	marks := fake
	marks.Marks = func(purl string) bool { return purl == read }
	sources[fakeName] = marks

	t.Cleanup(func() { sources[fakeName] = fake })

	judged, otherwise, err := Judged(fakeFile, []string{unread, read, read})
	if err != nil || otherwise || !slices.Equal(judged, []string{read}) {
		t.Errorf("Judged by marks = %q, %v, %v; want %s once", judged, otherwise, err, read)
	}
}

// A source that pins nothing was asked about nothing, which the file says with an empty
// list.
func TestAskedNothing(t *testing.T) {
	file, err := Write(t.Context(), nil, tree.Files{fakeFile: ""})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(file), `"`+fakeName+`": []`) {
		t.Errorf("Write = %s, want an empty list of what %s was asked about", file, fakeName)
	}
}

// A source's advisories cover what its lock files lock beside the pins, and the file says so,
// though Unasked asks only for the pins. A pin that is locked at another version has both.
func TestLocked(t *testing.T) {
	var fetched map[string][]string

	locks := fake
	locks.Name, locks.Locks, locks.Brings = "locks", []string{"**/fake.lock"}, nil
	locks.Pinned = func(context.Context, tree.Tree) (map[string][]string, error) {
		return map[string][]string{beta: {"2"}}, nil
	}
	locks.Locked = func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
		contents, err := source.Contents(ctx, "fake.lock")

		return map[string][]string{beta: {"2", "1"}, strings.TrimSpace(contents): {"3"}}, err
	}
	locks.Fetch = func(
		_ context.Context, _ *http.Client, pinned map[string][]string,
	) (json.RawMessage, error) {
		fetched = pinned

		return json.RawMessage("{}"), nil
	}

	if err := add(map[string]Source{}, &locks); err != nil {
		t.Fatal(err)
	}

	sources[locks.Name] = locks

	t.Cleanup(func() { delete(sources, locks.Name) })

	file, err := Write(t.Context(), nil, tree.Files{fakeFile: "", "fake.lock": gamma + "\n"})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{beta: {"1", "2"}, gamma: {"3"}}
	if !maps.EqualFunc(fetched, want, slices.Equal) {
		t.Errorf("Fetch was given %v, want %v", fetched, want)
	}

	var read struct {
		Asked map[string][]string `json:"asked"`
	}
	if err = json.Unmarshal(file, &read); err != nil {
		t.Fatal(err)
	}

	if got := read.Asked[locks.Name]; !slices.Equal(got, []string{beta, gamma}) {
		t.Errorf("asked = %q, want the pinned package and the locked one", got)
	}

	unasked, err := Unasked(t.Context(), []byte(`{"asked": {"locks": ["beta"]}}`),
		tree.Files{fakeFile: "", "fake.lock": gamma})
	if err != nil || len(unasked) != 0 {
		t.Errorf("Unasked = %q, %v; want nothing of what is only locked", unasked, err)
	}

	if _, err := Write(t.Context(), nil, tree.Files{fakeFile: ""}); err == nil ||
		!strings.Contains(err.Error(), "locks: the locked packages") {
		t.Errorf("Write with a lock that cannot be read = %v, want an error naming it", err)
	}
}

// Join joins the versions of a package, sorted, and leaves what it is given as it was.
func TestJoin(t *testing.T) {
	a := map[string][]string{gamma: {"2", "1"}}

	got := Join(a, map[string][]string{gamma: {"3", "1"}, beta: nil})
	if want := map[string][]string{gamma: {"1", "2", "3"}, beta: nil}; !maps.EqualFunc(
		got, want, slices.Equal) || !slices.Equal(a[gamma], []string{"2", "1"}) {
		t.Errorf("Join = %v, want %v, and its argument unchanged: %v", got, want, a)
	}
}
