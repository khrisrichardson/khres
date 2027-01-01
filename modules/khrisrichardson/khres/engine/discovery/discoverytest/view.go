// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discoverytest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// errUnreadable is why a view can't read a file, or list its files.
var errUnreadable = errors.New("made unreadable to see that it is reported")

// remembered is a tree that reads each thing of another once: a Discovery is run many
// times over nearly the same files.
type remembered struct {
	tree.Tree

	mu       sync.Mutex
	contents map[string]string
	lists    map[string][]string
	matches  map[string][]tree.Match
}

// remember returns source, remembering what is read of it.
func remember(source tree.Tree) *remembered {
	return &remembered{
		Tree: source, contents: map[string]string{},
		lists: map[string][]string{}, matches: map[string][]tree.Match{},
	}
}

// Contents returns the file at name.
func (r *remembered) Contents(ctx context.Context, name string) (string, error) {
	return once(&r.mu, r.contents, name, func() (string, error) {
		return r.Tree.Contents(ctx, name)
	})
}

// Glob returns the files and directories that match pattern.
func (r *remembered) Glob(ctx context.Context, pattern string) ([]string, error) {
	return r.list("glob\x00"+pattern, func() ([]string, error) {
		return r.Tree.Glob(ctx, pattern)
	})
}

// Matching returns the files that patterns match.
func (r *remembered) Matching(ctx context.Context, patterns []string) ([]string, error) {
	return r.list(strings.Join(patterns, "\x00"), func() ([]string, error) {
		return r.Tree.Matching(ctx, patterns)
	})
}

// Search returns each line pattern matches of the files globs match.
func (r *remembered) Search(
	ctx context.Context, pattern string, globs []string,
) ([]tree.Match, error) {
	key := strings.Join(append([]string{pattern}, globs...), "\x00")

	found, err := once(&r.mu, r.matches, key, func() ([]tree.Match, error) {
		return r.Tree.Search(ctx, pattern, globs)
	})

	return slices.Clone(found), err
}

// list returns a copy of the paths remembered for key, which its caller may change, from
// read the first time.
func (r *remembered) list(key string, read func() ([]string, error)) ([]string, error) {
	paths, err := once(&r.mu, r.lists, key, read)

	return slices.Clone(paths), err
}

// once returns what of holds for key, from read the first time. An error isn't
// remembered.
func once[T any](
	mu *sync.Mutex, of map[string]T, key string, read func() (T, error),
) (T, error) {
	mu.Lock()
	defer mu.Unlock()

	if v, ok := of[key]; ok {
		return v, nil
	}

	v, err := read()
	if err == nil {
		of[key] = v
	}

	return v, err
}

// view is a tree as it would be with some of its files gone, one of them empty, or one
// unreadable. It records what is read of it.
type view struct {
	*remembered

	// hidden are the files that are gone, and the directories that held only those.
	hidden map[string]bool
	// emptied is the file with nothing in it, and unreadable the one that can't be read,
	// nor be asked for.
	emptied, unreadable string
	// unlisted is whether its files can't be listed.
	unlisted bool

	// read are the files read, asked are the paths read or asked for by name, whether or
	// not a file is there, and listed is whether any files were listed.
	reading     sync.Mutex
	read, asked map[string]bool
	listed      bool
}

// hiding returns a view of r without those of files, all of r's, that hide names.
func hiding(r *remembered, files []string, hide func(file string) bool) *view {
	hidden, kept := map[string]bool{}, map[string]bool{}

	for _, file := range files {
		gone := hide(file)
		if gone {
			hidden[file] = true
		}

		for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
			kept[dir] = kept[dir] || !gone
		}
	}

	for dir, holds := range kept {
		if !holds {
			hidden[dir] = true
		}
	}

	return &view{remembered: r, hidden: hidden}
}

// at returns name as the paths of files are written.
func at(name string) string { return strings.TrimPrefix(path.Clean("/"+name), "/") }

// Exists reports whether a file or directory is at name.
func (v *view) Exists(ctx context.Context, name string) (bool, error) {
	file := at(name)
	v.asks(file)

	switch {
	case v.hidden[file]:
		return false, nil
	case v.unreadable != "" && v.unreadable == file:
		return false, fmt.Errorf("look for %s: %w", name, errUnreadable)
	}

	return v.Tree.Exists(ctx, name)
}

// Contents returns the file at name.
func (v *view) Contents(ctx context.Context, name string) (string, error) {
	file := at(name)
	v.reads(file)
	v.asks(file)

	switch {
	case v.hidden[file]:
		return "", fmt.Errorf("read %s: %w", name, fs.ErrNotExist)
	case v.unreadable == file:
		return "", fmt.Errorf("read %s: %w", name, errUnreadable)
	case v.emptied == file:
		return "", nil
	}

	return v.remembered.Contents(ctx, name)
}

// Glob returns the files and directories that match pattern.
func (v *view) Glob(ctx context.Context, pattern string) ([]string, error) {
	return v.left(func() ([]string, error) { return v.remembered.Glob(ctx, pattern) })
}

// Matching returns the files that patterns match.
func (v *view) Matching(ctx context.Context, patterns []string) ([]string, error) {
	return v.left(func() ([]string, error) { return v.remembered.Matching(ctx, patterns) })
}

// Search returns each line pattern matches of the files globs match.
func (v *view) Search(
	ctx context.Context, pattern string, globs []string,
) ([]tree.Match, error) {
	if len(globs) == 0 {
		globs = []string{every}
	}

	files, err := v.Matching(ctx, globs)
	if err != nil {
		return nil, err
	}

	v.reads(files...)

	if slices.Contains(files, v.unreadable) {
		return nil, fmt.Errorf("read %s: %w", v.unreadable, errUnreadable)
	}

	found, err := v.remembered.Search(ctx, pattern, globs)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(found, func(m tree.Match) bool {
		return v.hidden[m.File] || m.File == v.emptied
	}), nil
}

// left returns those of the paths all returns that aren't gone.
func (v *view) left(all func() ([]string, error)) ([]string, error) {
	v.reading.Lock()
	v.listed = true
	v.reading.Unlock()

	if v.unlisted {
		return nil, fmt.Errorf("list the files: %w", errUnreadable)
	}

	found, err := all()
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(found, func(name string) bool {
		return v.hidden[at(name)]
	}), nil
}

// reads records that files are read.
func (v *view) reads(files ...string) {
	v.reading.Lock()
	defer v.reading.Unlock()

	if v.read == nil {
		v.read = map[string]bool{}
	}

	for _, file := range files {
		v.read[file] = true
	}
}

// asks records that the file at name is read, or asked for, by its name.
func (v *view) asks(name string) {
	v.reading.Lock()
	defer v.reading.Unlock()

	if v.asked == nil {
		v.asked = map[string]bool{}
	}

	v.asked[name] = true
}
