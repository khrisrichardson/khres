// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package checkout reads a Git checkout on the host as trees, a commit's and
// the working tree's as it stands, and applies a change to the working tree. So
// what reads the engine's trees can run with no Dagger, on the change a branch
// makes, and its own change can be written back.
//
// Each is read whole, into memory, so it stays as it was while the files
// change. It holds what Git keeps of a file: its contents, whether it may be
// run, and, for a symbolic link, what it points to, which reading through the
// tree follows only inside it. The working tree's contents are the files' own,
// so where Git converts line endings or filters contents on checkout, every
// file it converts differs from its commit's.
//
// It reads Git's objects and index with go-git, and .gitignore files with
// git/ignore, since go-git's own reading ignores files Git does not.
//
// It rests on tree and git/ignore.
package checkout

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing/fstest"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/ignore"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The modes a file has in a tree, of the few Git tells apart.
const (
	regular    fs.FileMode = 0o644
	executable fs.FileMode = 0o755
	link                   = fs.ModeSymlink | 0o777
	// ownerRuns is the bit of a file's mode that makes it executable to Git.
	ownerRuns fs.FileMode = 0o100
)

// gitDir is where a checkout keeps Git's own files, or the file that names it.
const gitDir = ".git"

// Checkout is a Git checkout on the host.
type Checkout struct {
	root       string
	repository *git.Repository
}

// Open returns the checkout whose root is dir. It may be a worktree of another.
// It fails for one with a Git extension go-git does not read, such as
// worktreeConfig, which git sparse-checkout turns on.
func Open(dir string) (*Checkout, error) {
	repository, err := git.PlainOpenWithOptions(dir, &git.PlainOpenOptions{
		EnableDotGitCommonDir: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open the checkout at %s: %w", dir, err)
	}

	return &Checkout{root: dir, repository: repository}, nil
}

// Since returns the change the checkout makes since it left revision: from the
// tree of the merge base of revision and HEAD, to the working tree.
func (c *Checkout) Since(revision string) (tree.Diff, error) {
	base, err := c.MergeBase(revision)
	if err != nil {
		return tree.Diff{}, err
	}

	from, err := c.Commit(base)
	if err != nil {
		return tree.Diff{}, err
	}

	to, err := c.WorkingTree()
	if err != nil {
		return tree.Diff{}, err
	}

	return tree.Diff{From: from, To: to}, nil
}

// MergeBase returns the hash of the newest commit both revision and HEAD hold,
// as git merge-base does. It fails when they share none, and when several are
// the newest, as after merges both ways, since the change since each differs.
// In a shallow clone it may fail where git merge-base does not, as go-git reads
// on past where the history was cut.
func (c *Checkout) MergeBase(revision string) (string, error) {
	theirs, err := c.resolve(revision)
	if err != nil {
		return "", err
	}

	ours, err := c.resolve("HEAD")
	if err != nil {
		return "", err
	}

	bases, err := ours.MergeBase(theirs)
	if errors.Is(err, plumbing.ErrObjectNotFound) {
		return "", fmt.Errorf("find the merge base of %s and HEAD: the history is cut short, "+
			"as in a shallow clone: fetch the rest: %w", revision, err)
	}

	if err != nil {
		return "", fmt.Errorf("find the merge base of %s and HEAD: %w", revision, err)
	}

	if len(bases) != 1 {
		return "", fmt.Errorf("%s and HEAD have %d merge bases, want one", revision, len(bases))
	}

	return bases[0].Hash.String(), nil
}

// Commit returns the tree of the commit revision names. A submodule, whose
// files are another repository's, is left out.
func (c *Checkout) Commit(revision string) (fs.FS, error) {
	commit, err := c.resolve(revision)
	if err != nil {
		return nil, err
	}

	out := fstest.MapFS{}
	if err := c.committed(out, commit.TreeHash, ""); err != nil {
		return nil, fmt.Errorf("read the tree of %s: %w", revision, err)
	}

	return out, nil
}

// mode returns the mode in a tree of a file whose mode in Git is m.
func mode(m filemode.FileMode) fs.FileMode {
	if m == filemode.Symlink {
		return link
	}

	if m == filemode.Executable {
		return executable
	}

	return regular
}

// WorkingTree returns the files of the checkout as they stand: those Git
// tracks, and those it does not that no .gitignore ignores, as
// git ls-files --cached --others lists them. What only this clone ignores, by
// its info/exclude, or its machine, is there, as it is for Dagger. A repository
// within it, with a .git of its own, is left out.
//
// It fails for a tracked file that is not there because Git was told to skip it,
// as in a sparse checkout, since it would read as removed.
func (c *Checkout) WorkingTree() (fs.FS, error) {
	out := fstest.MapFS{}

	if err := c.untracked(out, &ignore.Rules{}, ""); err != nil {
		return nil, err
	}

	index, err := c.repository.Storer.Index()
	if err != nil {
		return nil, fmt.Errorf("read the index: %w", err)
	}

	for _, e := range index.Entries {
		if out[e.Name] != nil || !c.within(e.Name) {
			continue
		}

		err := add(out, c.files(), e.Name)
		if !errors.Is(err, fs.ErrNotExist) {
			if err != nil {
				return nil, err
			}

			continue
		}

		if e.SkipWorktree {
			return nil, fmt.Errorf("%s is tracked, but Git skips it here: check it out", e.Name)
		}
	}

	return out, nil
}

// committed adds to out the files of the tree with hash, in dir, which ends in
// a slash, but at the root, where it is empty. It reads each tree itself, as
// go-git's walk of them ends, with no error, at one the repository lacks, as a
// partial clone may.
func (c *Checkout) committed(out fstest.MapFS, hash plumbing.Hash, dir string) error {
	directory, err := c.repository.TreeObject(hash)
	if err != nil {
		return fmt.Errorf("read the directory %q: %w", dir, err)
	}

	for _, e := range directory.Entries {
		name := dir + e.Name

		if e.Mode == filemode.Submodule {
			continue
		}

		if e.Mode == filemode.Dir {
			if err := c.committed(out, e.Hash, name+"/"); err != nil {
				return err
			}

			continue
		}

		contents, err := c.blob(e.Hash)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}

		out[name] = &fstest.MapFile{Data: contents, Mode: mode(e.Mode)}
	}

	return nil
}

// resolve returns the commit revision names.
func (c *Checkout) resolve(revision string) (*object.Commit, error) {
	hash, err := c.repository.ResolveRevision(plumbing.Revision(revision))
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", revision, err)
	}

	commit, err := c.repository.CommitObject(*hash)
	if err != nil {
		return nil, fmt.Errorf("read the commit %s: %w", revision, err)
	}

	return commit, nil
}

// blob returns the contents of the blob with hash.
func (c *Checkout) blob(hash plumbing.Hash) (contents []byte, err error) {
	b, err := c.repository.BlobObject(hash)
	if err != nil {
		return nil, fmt.Errorf("find blob %s: %w", hash, err)
	}

	r, err := b.Reader()
	if err != nil {
		return nil, fmt.Errorf("open blob %s: %w", hash, err)
	}

	defer func() { err = errors.Join(err, r.Close()) }()

	contents, err = io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read blob %s: %w", hash, err)
	}

	return contents, nil
}

// untracked adds to out the files in dir, and below it, that rules, with those
// of the .gitignore files there, do not ignore. dir ends in a slash, but at the
// root, where it is empty.
func (c *Checkout) untracked(out fstest.MapFS, rules *ignore.Rules, dir string) error {
	entries, err := os.ReadDir(c.path(dir))
	if err != nil {
		return fmt.Errorf("list the checkout: %w", err)
	}

	for _, e := range entries {
		// Git reads no .gitignore through a symbolic link.
		if e.Name() == ignore.File && e.Type().IsRegular() {
			contents, readErr := os.ReadFile(c.path(dir + ignore.File))
			if readErr != nil {
				return fmt.Errorf("read the checkout: %w", readErr)
			}

			rules.Add(dir, string(contents))
		}
	}

	for _, e := range entries {
		name := dir + e.Name()
		if e.Name() == gitDir || rules.Ignores(name, e.IsDir()) {
			continue
		}

		if !e.IsDir() {
			err = add(out, c.files(), name)
		} else if _, nested := os.Lstat(c.path(path.Join(name, gitDir))); nested != nil {
			err = c.untracked(out, rules, name+"/")
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// add adds to out the file at name in from, or the symbolic link, and nothing
// for anything else, such as a directory or a socket, none of which Git keeps.
func add(out fstest.MapFS, from fs.FS, name string) error {
	info, err := fs.Lstat(from, name)
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}

	file := &fstest.MapFile{Mode: regular}

	switch {
	case info.Mode().Type() == fs.ModeSymlink:
		file.Mode = link

		var target string

		target, err = fs.ReadLink(from, name)
		file.Data = []byte(filepath.ToSlash(target))
	case info.Mode().IsRegular():
		if info.Mode()&ownerRuns != 0 {
			file.Mode = executable
		}

		file.Data, err = fs.ReadFile(from, name)
	default:
		return nil
	}

	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}

	out[name] = file

	return nil
}

// files returns the files of the checkout, whatever Git makes of them.
func (c *Checkout) files() fs.FS { return os.DirFS(c.root) }

// path returns where name, a slash-separated path of the checkout, is.
func (c *Checkout) path(name string) string {
	return filepath.Join(c.root, filepath.FromSlash(name))
}

// within reports whether name lies in directories of the checkout alone. A
// tracked file lies elsewhere when a file or a symbolic link, ignored or not,
// took the place of a directory, and Git counts it as removed.
func (c *Checkout) within(name string) bool {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		// A directory that is not there is found when the file is not.
		if info, err := os.Lstat(c.path(dir)); err == nil && !info.IsDir() {
			return false
		}
	}

	return true
}
