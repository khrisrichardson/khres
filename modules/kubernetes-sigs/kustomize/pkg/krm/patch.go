// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/kio/kioutil"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// edit is one scalar a function changed, at the line and column the file holds it.
type edit struct {
	line, column int
	// before and after are the scalar as read and as the function left it.
	before, after *yaml.Node
}

// writeChanged writes back what a function changed in the package at root, and
// nothing else. A file whose resources it left as they were is not written. A file
// where it changed only scalar values has those values replaced in its own text,
// so its layout, folded scalars and all, stays as written: re-serializing it would
// re-wrap every file a function reads, which a pin update has no reason to do. Any
// other change to a file, a field added or a resource removed, is written by
// re-serializing that file.
//
// read holds the resources as read, and before a copy of each taken before the
// function ran.
func writeChanged(
	root string, read []*yaml.RNode, before map[*yaml.RNode]*yaml.RNode, after []*yaml.RNode,
) error {
	byFile := map[string][]*yaml.RNode{}

	var order []string

	for _, item := range after {
		path, _, err := kioutil.GetFileAnnotations(item)
		if err != nil {
			return fmt.Errorf("find a resource's file: %w", err)
		}

		if _, seen := byFile[path]; !seen {
			order = append(order, path)
		}

		byFile[path] = append(byFile[path], item)
	}
	// A file whose resources the function removed is re-serialized too.
	for _, item := range read {
		path, _, err := kioutil.GetFileAnnotations(item)
		if err != nil {
			return fmt.Errorf("find a resource's file: %w", err)
		}

		if _, seen := byFile[path]; !seen {
			byFile[path] = nil
			order = append(order, path)
		}
	}

	var rewrite []*yaml.RNode

	for _, path := range order {
		items := byFile[path]
		file := filepath.Join(root, path)

		patched, ok, err := patch(file, fileEdits(read, before, path, items))
		if err != nil {
			return err
		}

		if ok {
			if patched != nil {
				if err := patched(); err != nil {
					return err
				}
			}

			continue
		}

		if items == nil {
			return fmt.Errorf("%s: the function removed every resource in it", path)
		}

		rewrite = append(rewrite, items...)
	}

	if len(rewrite) == 0 {
		return nil
	}
	// Through a pipeline, which drops the reader's annotations before writing.
	err := kio.Pipeline{
		Inputs:  []kio.Reader{&kio.PackageBuffer{Nodes: rewrite}},
		Outputs: []kio.Writer{kio.LocalPackageWriter{PackagePath: root}},
	}.Execute()
	if err != nil {
		return fmt.Errorf("write the package %s: %w", root, err)
	}

	return nil
}

// fileEdits returns the scalar edits the function made to the resources of the
// file at path, keyed by each resource's index among the file's documents, or nil
// when it changed them in any other way.
func fileEdits(
	read []*yaml.RNode, before map[*yaml.RNode]*yaml.RNode, path string, items []*yaml.RNode,
) map[int][]edit {
	count := 0

	for _, item := range read {
		if p, _, _ := kioutil.GetFileAnnotations(item); p == path {
			count++
		}
	}

	if count != len(items) {
		return nil
	}

	edits := map[int][]edit{}

	for _, item := range items {
		was, known := before[item]
		if !known {
			return nil
		}

		_, index, err := kioutil.GetFileAnnotations(was)
		if err != nil {
			return nil
		}

		i, err := strconv.Atoi(index)
		if err != nil {
			return nil
		}

		e, ok := scalarEdits(was.YNode(), item.YNode())
		if !ok {
			return nil
		}

		edits[i] = append(edits[i], e...)
	}

	return edits
}

// scalarEdits walks before, a node as read, and after, the same node as the
// function left it, and returns the scalars whose values changed; ok is false
// when anything else about them changed.
func scalarEdits(before, after *yaml.Node) (edits []edit, ok bool) {
	// A tag is compared as it resolves: a setter that writes a plain scalar's value
	// back can drop an explicit !!str the reader recorded, which changes nothing.
	// A value that changes may change its type, which rendering it checks.
	changed := before.Kind == yaml.ScalarNode && before.Value != after.Value
	if !sameShape(before, after, changed) {
		return nil, false
	}

	if changed {
		if before.Line == 0 {
			return nil, false
		}

		edits = append(edits, edit{
			line: before.Line, column: before.Column, before: before, after: after,
		})
	}

	for i := range before.Content {
		e, ok := scalarEdits(before.Content[i], after.Content[i])
		if !ok {
			return nil, false
		}

		edits = append(edits, e...)
	}

	return edits, true
}

// sameShape reports whether before and after differ at most in a scalar's value,
// and in its tag when changed says that value changed: everything else about the
// node itself, its kind, style, anchor, comments, alias and number of children,
// must be as read for the change to be made in place.
func sameShape(before, after *yaml.Node, changed bool) bool {
	return before.Kind == after.Kind && before.Style == after.Style &&
		(changed || before.ShortTag() == after.ShortTag()) &&
		before.Anchor == after.Anchor && before.HeadComment == after.HeadComment &&
		before.LineComment == after.LineComment && before.FootComment == after.FootComment &&
		len(before.Content) == len(after.Content) && (before.Alias == nil) == (after.Alias == nil)
}

// patch returns a write of the file at path with each edit's old value replaced by
// its new one, in the scalar's own style, edits keyed by the index of the resource
// they are in. It returns a nil write when there is nothing to change, and ok
// false when an edit cannot be made in place: edits is nil, the file does not hold
// the old value where the parser saw it, or either value does not render on one
// line in that style.
func patch(path string, edits map[int][]edit) (write func() error, ok bool, err error) {
	if edits == nil {
		return nil, false, nil
	}

	if !anyEdit(edits) {
		return nil, true, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, false, err
	}

	data, err := os.ReadFile(path) //nolint:gosec // G304: a file of the package being updated.
	if err != nil {
		return nil, false, err
	}

	starts, err := documentLines(string(data))
	if err != nil {
		return nil, false, err
	}

	all, ok := replacements(edits, starts)
	if !ok {
		return nil, false, nil
	}

	text, ok := inplace.Replace(string(data), all)
	if !ok {
		return nil, false, nil
	}
	// path is root joined to a path annotation LocalPackageReader set on a file it
	// read under root, which holds no symlink. A function that moves a resource
	// changes that annotation, a scalar the reader wrote with no line of its own, so
	// scalarEdits refuses the edit and the file is re-serialized instead, by a
	// writer that refuses a path outside the package.
	out := []byte(text)

	return func() error {
		return os.WriteFile(path, out, info.Mode().Perm()) //nolint:gosec // G703: a package file.
	}, true, nil
}

// anyEdit reports whether edits holds at least one edit, in any resource.
func anyEdit(edits map[int][]edit) bool {
	for _, es := range edits {
		if len(es) > 0 {
			return true
		}
	}

	return false
}

// replacements returns every edit as a replacement of its rendered old value by its
// new one, with its line counted from the start of the file, not of its document,
// given each document's first line in starts. ok is false when an edit is in no
// document or a value does not render on one line in its style.
func replacements(edits map[int][]edit, starts []int) ([]inplace.Replacement, bool) {
	var all []inplace.Replacement

	for index, es := range edits {
		if index >= len(starts) {
			return nil, false
		}

		for _, e := range es {
			old, okOld := inplace.Scalar(e.before)

			repl, okNew := inplace.Scalar(e.after)
			if !okOld || !okNew {
				return nil, false
			}

			all = append(all, inplace.Replacement{
				Line: e.line + starts[index], Column: e.column, Old: old, New: repl,
			})
		}
	}

	return all, true
}

// separator is the document separator as kio.ByteReader splits a file on it.
var separator = regexp.MustCompile(`\n---.*\n`)

// documentLines returns, by each resource's index annotation, how many lines of
// text come before the document it is in: kio.ByteReader parses each document on
// its own, so a node's line is counted from its document's start. It splits text
// as kio.ByteReader does, and reads each part with one, so a document it skips as
// empty takes no index here either.
func documentLines(text string) ([]int, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")

	type part struct {
		body string
		line int
	}

	locs := separator.FindAllStringIndex(text, -1)
	parts := make([]part, 0, len(locs)+1)

	prev := 0
	for _, loc := range locs {
		parts = append(parts, part{text[prev:loc[0]] + "\n", strings.Count(text[:prev], "\n")})
		prev = loc[1]
	}

	parts = append(parts, part{text[prev:], strings.Count(text[:prev], "\n")})

	var starts []int

	for _, p := range parts {
		nodes, err := (&kio.ByteReader{
			Reader:                strings.NewReader(p.body),
			OmitReaderAnnotations: true,
			DisableUnwrapping:     len(parts) > 1,
		}).Read()
		if err != nil {
			return nil, fmt.Errorf("read a document: %w", err)
		}

		for range nodes {
			starts = append(starts, p.line)
		}
	}

	return starts, nil
}
