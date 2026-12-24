// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package treetest

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Paths of the tree edits are made to: a file, one that may be run, one alone
// in its directory, and links to a file, to a directory and to nothing.
const (
	plain    = "plain.txt"
	script   = "script.sh"
	only     = "sole/deep/only.txt"
	toFile   = "to-file"
	toDir    = "to-dir"
	dangling = "dangling"
)

// Contents of those files, and what an edit writes in their place.
const (
	was = "was\n"
	is  = "is\n"
)

// EditsFrom is the tree the edits of each of EditCases are made to: files,
// one of which may be run, and symbolic links.
func EditsFrom() fstest.MapFS {
	link := func(target string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(target), Mode: fs.ModeSymlink | 0o777}
	}

	return fstest.MapFS{
		plain:    {Data: []byte(was), Mode: 0o644},
		script:   {Data: []byte(was), Mode: 0o755},
		only:     {Data: []byte(was), Mode: 0o644},
		toFile:   link(plain),
		toDir:    link("sole/deep"),
		dangling: link("nowhere"),
	}
}

// Edited is what an implementation makes of edits.
type Edited struct {
	// Changes is the change they make.
	Changes tree.Changes
	// Runs reports whether the file at name may be run after it.
	Runs func(ctx context.Context, name string) (bool, error)
}

// EditCase is a rule of tree.Edits, as edits made to EditsFrom.
type EditCase struct {
	// Name says the rule.
	Name string
	// Edits are the edits made.
	Edits tree.Edits
	// Refused is whether they are refused.
	Refused bool
	// Changed is what the change lists, when they are not.
	Changed []string
	// Runs are files that may be run after the change, or may not.
	Runs map[string]bool
	// Kept are directories that are there after the change.
	Kept []string
}

// EditCases are the rules every implementation of tree.Edits holds to.
func EditCases() []EditCase {
	return []EditCase{
		{Name: "no edit"},
		{Name: "write what is there", Edits: tree.Edits{
			tree.Write(plain, was), tree.Write(script, was),
		}, Runs: map[string]bool{plain: false, script: true}},
		{Name: "write other contents", Edits: tree.Edits{
			tree.Write(plain, is), tree.Write(script, is),
		}, Changed: []string{plain, script}, Runs: map[string]bool{plain: false, script: true}},
		{Name: "write a new file", Edits: tree.Edits{
			tree.Write("fresh/dir/file.txt", is),
		}, Changed: []string{
			"fresh/", "fresh/dir/", "fresh/dir/file.txt",
		}, Runs: map[string]bool{"fresh/dir/file.txt": false}},
		{Name: "write an empty file", Edits: tree.Edits{
			tree.Write("empty.txt", ""),
		}, Changed: []string{"empty.txt"}},

		{Name: "write through a link", Edits: tree.Edits{tree.Write(toFile, is)}, Refused: true},
		{Name: "write what a link's file holds", Edits: tree.Edits{tree.Write(toFile, was)}},
		{
			Name: "write through a dangling link", Refused: true,
			Edits: tree.Edits{tree.Write(dangling, is)},
		},
		{
			Name: "write under a linked directory", Refused: true,
			Edits: tree.Edits{tree.Write(toDir+"/only.txt", is)},
		},
		{
			Name: "write a new file under a linked directory", Refused: true,
			Edits: tree.Edits{tree.Write(toDir+"/fresh.txt", is)},
		},
		{Name: "write over a directory", Edits: tree.Edits{tree.Write("sole", is)}, Refused: true},
		{Name: "write under a file", Edits: tree.Edits{tree.Write(plain+"/x", is)}, Refused: true},

		{
			Name: "remove the last file of a directory", Edits: tree.Edits{tree.Remove(only)},
			Changed: []string{only}, Kept: []string{"sole", "sole/deep"},
		},
		{Name: "remove what is not there", Edits: tree.Edits{
			tree.Remove("no.txt"), tree.Remove("no/such.txt"), tree.Remove(toDir + "/no.txt"),
		}},
		{
			Name: "remove a link", Edits: tree.Edits{tree.Remove(toFile), tree.Remove(dangling)},
			Changed: []string{dangling, toFile},
		},
		{
			Name: "remove under a linked directory", Refused: true,
			Edits: tree.Edits{tree.Remove(toDir + "/only.txt")},
		},
		{Name: "remove a directory", Edits: tree.Edits{tree.Remove("sole/deep")}, Refused: true},
		{Name: "remove under a file", Edits: tree.Edits{tree.Remove(plain + "/x")}, Refused: true},

		{Name: "write under a file removed", Refused: true, Edits: tree.Edits{
			tree.Write(plain+"/x", is), tree.Remove(plain),
		}},
		{Name: "write under a file written", Refused: true, Edits: tree.Edits{
			tree.Write("new", is), tree.Write("new/x/y", is),
		}},
		{Name: "write a file twice", Refused: true, Edits: tree.Edits{
			tree.Write(plain, is), tree.Write(plain, is),
		}},
		{Name: "write a file and remove it", Refused: true, Edits: tree.Edits{
			tree.Write(plain, is), tree.Remove(plain),
		}},
		{Name: "a path outside", Edits: tree.Edits{tree.Write("../x", is)}, Refused: true},
		{Name: "a rooted path", Edits: tree.Edits{tree.Write("/x", is)}, Refused: true},
		{Name: "a path not clean", Edits: tree.Edits{tree.Write("a/../x", is)}, Refused: true},
		{Name: "the tree itself", Edits: tree.Edits{tree.Remove(".")}, Refused: true},
	}
}

// Judge returns what is wrong with got and err, what an implementation makes
// of c's edits to EditsFrom, or nothing.
func (c *EditCase) Judge(ctx context.Context, got Edited, err error) []string {
	if c.Refused {
		if err == nil {
			return []string{"it is not refused"}
		}

		return nil
	}

	if err != nil {
		return []string{fmt.Sprintf("it is refused: %v", err)}
	}

	wrong := c.contents(ctx, got.Changes.After())

	changed, err := got.Changes.Changed(ctx, nil, nil)
	if err != nil || !slices.Equal(changed, c.Changed) {
		wrong = append(wrong, fmt.Sprintf("it changes %q, %v; want %q", changed, err, c.Changed))
	}

	for name, want := range c.Runs {
		runs, err := got.Runs(ctx, name)
		if err != nil || runs != want {
			wrong = append(wrong, fmt.Sprintf("%s may be run: %v, %v; want %v", name, runs, err, want))
		}
	}

	slices.Sort(wrong)

	return wrong
}

// contents returns what is wrong with what after, the tree c's edits lead to,
// holds: each file they write, and the directories they keep.
func (c *EditCase) contents(ctx context.Context, after tree.Tree) []string {
	var wrong []string

	for i := range c.Edits {
		edit := &c.Edits[i]
		if edit.Removed {
			continue
		}

		held, err := after.Contents(ctx, edit.Path)
		if err != nil || held != edit.Contents {
			wrong = append(wrong,
				fmt.Sprintf("%s holds %q, %v; want %q", edit.Path, held, err, edit.Contents))
		}
	}

	for _, dir := range c.Kept {
		if kept, err := after.Exists(ctx, dir); err != nil || !kept {
			wrong = append(wrong,
				fmt.Sprintf("the directory %s is there: %v, %v; want true", dir, kept, err))
		}
	}

	return wrong
}
