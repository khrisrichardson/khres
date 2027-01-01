// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discoverytest

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The patterns the discoveries below read: each list names files, one a line, beside it.
const (
	lists  = "**/list"
	texts  = "**/*.txt"
	listed = "test:listed"
	bList  = "b/list"
)

// planted exercises every rule: a list of a directory whose name is a pattern, one of
// another, a file no list names, and one of neither pattern.
func planted() tree.Files {
	return tree.Files{
		"[slug]/list":  "a.txt\n",
		"[slug]/a.txt": "a\n",
		bList:          "b.txt\nc.txt\n",
		"b/b.txt":      "b\n",
		"b/c.txt":      "c\n",
		"b/loose.txt":  "loose\n",
		"other.md":     "",
	}
}

// itemsOf returns the files each list of source names, by the list's directory.
func itemsOf(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := source.Matching(ctx, []string{lists})
	if err != nil {
		return nil, err
	}

	out := map[string][]string{}

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		dir := path.Dir(file)
		for name := range strings.FieldsSeq(contents) {
			out[dir] = append(out[dir], tree.Exactly(path.Join(dir, name)))
		}
	}

	return out, nil
}

// find returns the files the lists of source name.
func find(ctx context.Context, source tree.Tree) ([]string, error) {
	found, err := itemsOf(ctx, source)

	return slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Values(found))...))), err
}

// finder finds the items of a collection.
type finder func(ctx context.Context, source tree.Tree) (map[string][]string, error)

// collection returns a collection that holds to every rule, but for what items does.
func collection(items finder) *discovery.Discovery {
	return &discovery.Discovery{
		StandsIn: listed, From: []string{lists}, Within: []string{texts},
		Items: items,
	}
}

// listing returns a Discovery that finds the texts and reads none; whether it fails when
// it can't list them is fails.
func listing(fails bool) *discovery.Discovery {
	return &discovery.Discovery{
		StandsIn: listed, From: []string{texts},
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			files, err := source.Matching(ctx, []string{texts})
			if !fails {
				err = nil
			}

			return tree.EachExactly(files), err
		},
	}
}

// varying returns a finder that finds one file less every other time.
func varying() finder {
	times := 0

	return func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
		found, err := itemsOf(ctx, source)

		times++
		if times%2 == 0 {
			delete(found, "b")
		}

		return found, err
	}
}

// changed returns a finder that changes what itemsOf finds.
func changed(
	change func(ctx context.Context, source tree.Tree, found map[string][]string) error,
) finder {
	return func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
		found, err := itemsOf(ctx, source)
		if err != nil {
			return nil, err
		}

		return found, change(ctx, source, found)
	}
}

// asking returns a finder that finds less when a file is at name.
func asking(name string) finder {
	return changed(func(ctx context.Context, source tree.Tree, found map[string][]string) error {
		ok, err := source.Exists(ctx, name)
		if ok {
			delete(found, "b")
		}

		return err
	})
}

// glancing returns a finder that reads the file at name and makes nothing of it.
func glancing(name string) finder {
	return changed(func(ctx context.Context, source tree.Tree, _ map[string][]string) error {
		_, _ = source.Contents(ctx, name)

		return nil
	})
}

// heedless returns a finder that takes the file at name to be gone when it can't tell.
func heedless(name string) finder {
	return changed(func(ctx context.Context, source tree.Tree, found map[string][]string) error {
		if ok, _ := source.Exists(ctx, name); !ok {
			delete(found, "b")
		}

		return nil
	})
}

// A collection that holds to every rule passes, and so does a Discovery with parts of
// files; one that breaks a rule fails by that rule, and by no other.
func TestRules(t *testing.T) {
	const (
		loose = "b/loose.txt"
		other = "other.md"
	)

	narrow := collection(itemsOf)
	narrow.Within = []string{"b/*.txt"}

	parts := collection(itemsOf)
	parts.Items, parts.Find = nil, find
	parts.Holds = func(
		ctx context.Context, source tree.Tree, files []string,
	) (map[string]string, error) {
		out := map[string]string{}

		for _, file := range files {
			contents, err := source.Contents(ctx, file)
			if err != nil {
				return nil, err
			}

			out[file] = contents[:min(1, len(contents))]
		}

		return out, nil
	}

	for name, c := range map[string]struct {
		d      *discovery.Discovery
		breaks []Rule
	}{
		"holds to all":   {collection(itemsOf), nil},
		"parts of files": {parts, nil},
		"varies":         {collection(varying()), []Rule{Repeats}},
		"reads a file it doesn't name": {collection(changed(
			func(ctx context.Context, source tree.Tree, found map[string][]string) error {
				ok, err := source.Exists(ctx, other)
				if ok {
					found["b"] = found["b"][:1]
				}

				return err
			})), []Rule{NamesReads}},
		"asks for a file it doesn't name, and none is there": {
			collection(asking("b/skip")), []Rule{NamesReads},
		},
		"reads a file it doesn't name, to no effect": {
			collection(glancing(other)), []Rule{ReportsUnreadable, NamesReads},
		},
		"passes over a file it can't look for": {
			collection(heedless("b/b.txt")), []Rule{ReportsUnreadable},
		},
		"passes over what it can't read": {collection(
			func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
				found, err := itemsOf(ctx, source)
				if err != nil {
					return map[string][]string{}, nil //nolint:nilerr // the breach
				}

				return found, nil
			}), []Rule{ReportsUnreadable}},
		"passes over a list it can't have": {listing(false), []Rule{ReportsUnreadable}},
		"reads no file it lists":           {listing(true), nil},
		"finds by a file only Within names": {collection(changed(
			func(ctx context.Context, source tree.Tree, found map[string][]string) error {
				ok, err := source.Exists(ctx, loose)
				if ok {
					found["b"] = found["b"][:1]
				}

				return err
			})), []Rule{SelectsWithin}},
		"gives a path for a pattern": {collection(changed(
			func(_ context.Context, _ tree.Tree, found map[string][]string) error {
				for dir, patterns := range found {
					found[dir] = tree.EachPlain(patterns)
				}

				return nil
			})), []Rule{MatchesExactly}},
		"gives a pattern for a key": {collection(changed(
			func(_ context.Context, _ tree.Tree, found map[string][]string) error {
				for _, dir := range slices.Sorted(maps.Keys(found)) {
					patterns := found[dir]
					delete(found, dir)
					found[tree.Exactly(dir)] = patterns
				}

				return nil
			})), []Rule{MatchesExactly}},
		"reads beyond its Within": {narrow, []Rule{HoldsItems}},
	} {
		t.Run(name, func(t *testing.T) {
			v, err := Judge(t.Context(), c.d, planted())
			if err != nil {
				t.Fatal(err)
			}

			if got := slices.Sorted(maps.Keys(v.Broken)); !slices.Equal(got, c.breaks) {
				t.Errorf("breaks %q, want %q: %q", got, c.breaks, v.Broken)
			}

			if len(v.Unexercised) > 0 {
				t.Errorf("unexercised %q, want none", v.Unexercised)
			}

			err = onAll(t.Context(), c.d, []tree.Tree{planted()})
			if (err != nil) != (len(c.breaks) > 0) {
				t.Errorf("test = %v, want an error %t", err, len(c.breaks) > 0)
			}
		})
	}
}

// A rule no source exercises fails, naming what to plant; one that another source
// exercises doesn't, nor one that says nothing of the Discovery.
func TestUnexercised(t *testing.T) {
	bare := tree.Files{bList: "b.txt\n", "b/b.txt": "b\n"}

	err := onAll(t.Context(), collection(itemsOf), []tree.Tree{bare})
	if err == nil {
		t.Fatal("test passed on files that exercise neither NamesReads nor MatchesExactly")
	}

	for rule, want := range map[Rule]bool{
		NamesReads: true, MatchesExactly: true, SelectsWithin: false, HoldsItems: false,
	} {
		if strings.Contains(err.Error(), string(rule)) != want {
			t.Errorf("test = %v, want it to name that it %s %t", err, rule, want)
		}
	}

	err = onAll(t.Context(), collection(itemsOf), []tree.Tree{bare, planted()})
	if err != nil {
		t.Errorf("test of two sources that exercise every rule = %v", err)
	}

	d := collection(itemsOf)
	d.Items, d.Find, d.Within = nil, find, nil

	v, err := Judge(t.Context(), d, tree.Files{})
	if err != nil {
		t.Fatal(err)
	}

	want := []Rule{ReportsUnreadable, NamesReads, MatchesExactly, Repeats}
	slices.Sort(want)

	if !slices.Equal(v.Unexercised, want) {
		t.Errorf("of no files, unexercised = %q, want %q", v.Unexercised, want)
	}
}

// Test refuses a stand-in no package registers, and to judge on no files.
func TestJudgesNothing(t *testing.T) {
	if err := Test(t.Context(), listed, planted()); err == nil {
		t.Error("Test passed of a stand-in no package registers")
	}

	if err := onAll(t.Context(), collection(itemsOf), nil); err == nil {
		t.Error("test passed on no files")
	}
}

// A Discovery that names every file leaves none unnamed, so it is asked for no such file.
func TestNamesEvery(t *testing.T) {
	d := collection(itemsOf)
	d.Within = []string{every}

	if err := onAll(t.Context(), d, []tree.Tree{planted()}); err != nil {
		t.Errorf("test = %v", err)
	}
}

// What a caller does to a list it was given changes nothing remembered.
func TestRemembered(t *testing.T) {
	r := remember(planted())

	for range 2 {
		got, err := r.Matching(t.Context(), []string{lists})
		if err != nil {
			t.Fatal(err)
		}

		if want := []string{"[slug]/list", bList}; !slices.Equal(got, want) {
			t.Fatalf("Matching = %q, want %q", got, want)
		}

		clear(got)
	}
}

// A Discovery that gives the same pattern whatever there is finds no file where none
// matches it, so nothing shows that it holds to a rule.
func TestFindsNoFile(t *testing.T) {
	fixed := &discovery.Discovery{
		StandsIn: listed, From: []string{texts},
		Find: func(context.Context, tree.Tree) ([]string, error) { return []string{texts}, nil },
	}

	for name, c := range map[string]struct {
		source tree.Files
		shown  bool
	}{"no file": {tree.Files{bList: ""}, false}, "a file": {planted(), true}} {
		v, err := Judge(t.Context(), fixed, c.source)
		if err != nil {
			t.Fatal(err)
		}

		if slices.Contains(v.Unexercised, Repeats) == c.shown {
			t.Errorf("%s: unexercised %q, want %q among them %t", name, v.Unexercised, Repeats, !c.shown)
		}
	}
}
