// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package checkout_test

import (
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/treetest"
)

// Names the fixtures use more than once.
const (
	head      = "HEAD"
	ignoring  = ".gitignore"
	committed = "commit"
	file      = "a/b.txt"
	script    = "run.sh"
	pointer   = "link"
	added     = "new"
	inner     = "dir/x"
	first     = "one\n"
)

// commits counts the commits the tests make.
var commits atomic.Int64

// repository is a Git repository on the host, which git itself writes.
type repository struct {
	*testing.T

	dir string
}

// newRepository returns an empty repository in a new directory.
func newRepository(t *testing.T) repository {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found")
	}

	r := repository{T: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")

	return r
}

// git runs git in r, away from the machine's own configuration, and returns
// what it prints.
func (r repository) git(args ...string) string {
	r.Helper()

	//nolint:gosec // runs git on a temporary repository
	cmd := exec.CommandContext(r.Context(), "git", append([]string{"-C", r.dir}, args...)...)
	cmd.Env = append(os.Environ(), "HOME="+r.dir, "XDG_CONFIG_HOME="+r.dir,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")

	out, err := cmd.Output()
	if err != nil {
		r.Fatalf("git %v: %v", args, err)
	}

	return string(out)
}

// list returns the paths git prints, given args and -z, sorted.
func (r repository) list(args ...string) []string {
	r.Helper()

	out := strings.Split(r.git(append(args, "-z")...), "\x00")
	slices.Sort(out)

	return slices.Compact(out)[1:]
}

// write writes files, each with its contents, and mode.
func (r repository) write(mode fs.FileMode, files map[string]string) {
	r.Helper()

	for name, contents := range files {
		at := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o750); err != nil {
			r.Fatal(err)
		}

		if err := os.WriteFile(at, []byte(contents), mode); err != nil {
			r.Fatal(err)
		}
	}
}

// link writes a symbolic link at name that points to target.
func (r repository) link(target, name string) {
	r.Helper()

	if err := os.Symlink(target, filepath.Join(r.dir, name)); err != nil {
		r.Fatal(err)
	}
}

// remove removes name, and what is below it.
func (r repository) remove(name string) {
	r.Helper()

	if err := os.RemoveAll(filepath.Join(r.dir, name)); err != nil {
		r.Fatal(err)
	}
}

// commit commits every file of r and returns the commit's hash.
func (r repository) commit() string {
	r.Helper()
	r.git("add", "-A")
	// Two with one tree, one parent and one second would be one commit.
	r.git(committed, "-q", "--allow-empty", "-m", strconv.FormatInt(commits.Add(1), 10))

	return r.hash(head)
}

func (r repository) hash(revision string) string {
	r.Helper()

	return strings.TrimSpace(r.git("rev-parse", revision))
}

func (r repository) open() *checkout.Checkout {
	r.Helper()

	c, err := checkout.Open(r.dir)
	if err != nil {
		r.Fatal(err)
	}

	return c
}

// files returns the paths of the files of t, sorted.
func files(t *testing.T, source fs.FS) []string {
	t.Helper()

	found, err := tree.FS{FS: source}.Matching(t.Context(), []string{"**"})
	if err != nil {
		t.Fatal(err)
	}

	return found
}

// A commit and the working tree after it meet the contract of the trees.
func TestContract(t *testing.T) {
	treetest.Run(t, func(t *testing.T, from, to map[string]string) tree.Changes {
		t.Helper()

		r := newRepository(t)
		r.write(0o600, from)
		r.commit()

		for name := range from {
			r.remove(name)
		}

		r.write(0o600, to)

		changes, err := r.open().Since(head)
		if err != nil {
			t.Fatal(err)
		}

		return changes
	})
}

// A commit's tree holds what git show prints of each path, and its mode,
// whatever the working tree holds since.
func TestCommitIsGits(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{
		file: first, "empty": "", "a b/é\t*": "odd\n", "nul": "\x00\xff", "crlf": "a\r\n",
	})
	r.write(0o700, map[string]string{script: "#!/bin/sh\n"})
	r.link(file, pointer)
	r.link("nowhere", "dangling")
	base := r.commit()

	r.write(0o600, map[string]string{file: "two\n", added: ""})
	r.remove(script)
	r.commit()

	source, err := r.open().Commit(base)
	if err != nil {
		t.Fatal(err)
	}

	want := r.list("ls-tree", "-r", "--name-only", base)
	if got := files(t, source); !slices.Equal(got, want) {
		t.Fatalf("Commit holds %q, want %q", got, want)
	}

	for _, name := range want {
		info, err := fs.Lstat(source, name)
		if err != nil {
			t.Fatal(err)
		}

		var contents string

		mode := "100644"

		switch {
		case info.Mode().Type() == fs.ModeSymlink:
			mode = "120000"
			contents, err = fs.ReadLink(source, name)
		default:
			if info.Mode()&0o111 != 0 {
				mode = "100755"
			}

			var b []byte

			b, err = fs.ReadFile(source, name)
			contents = string(b)
		}

		if err != nil {
			t.Fatal(err)
		}

		if git := r.git("show", base+":"+name); contents != git {
			t.Errorf("%s holds %q, want %q", name, contents, git)
		}

		// A pathspec, where a star would match more than the file.
		git, _, _ := strings.Cut(r.git("ls-tree", base, "--", ":(literal)"+name), " ")
		if mode != git {
			t.Errorf("%s has mode %s, want %s", name, mode, git)
		}
	}
}

// A submodule, whose files are another repository's, is left out of both trees.
func TestSubmodule(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{file: ""})
	hash := r.commit()
	r.git("update-index", "--add", "--cacheinfo", "160000,"+hash+",submodule")
	r.git(committed, "-q", "-m", "test")
	r.write(0o600, map[string]string{"submodule/x": ""})
	r.git("-C", "submodule", "init", "-q")

	source, err := r.open().Commit(head)
	if err != nil {
		t.Fatal(err)
	}

	if got := files(t, source); !slices.Equal(got, []string{file}) {
		t.Errorf("Commit holds %q, want %s", got, file)
	}

	source, err = r.open().WorkingTree()
	if err != nil {
		t.Fatal(err)
	}

	if got := files(t, source); !slices.Equal(got, []string{file}) {
		t.Errorf("WorkingTree holds %q, want %s", got, file)
	}
}

// The merge base is git merge-base's, from a linked worktree too, and none
// or several are an error.
func TestMergeBase(t *testing.T) {
	r := newRepository(t)
	r.commit()
	r.git("branch", "topic")

	want := r.commit()
	r.git("branch", "-f", "topic")
	r.commit()

	linked := repository{T: t, dir: filepath.Join(t.TempDir(), "linked")}
	r.git("worktree", "add", "-q", linked.dir, "topic")
	linked.commit()

	got, err := linked.open().MergeBase("main")
	if err != nil || got != want || got != strings.TrimSpace(r.git("merge-base", "main", "topic")) {
		t.Errorf("MergeBase = %s, %v; want %s", got, err, want)
	}

	r.git("checkout", "-q", "--orphan", "apart")
	r.commit()

	if got, err := r.open().MergeBase("main"); err == nil {
		t.Errorf("MergeBase of unrelated histories = %s", got)
	}

	// Each side merges the other as it was.
	ours, theirs := r.hash("main"), r.hash("topic")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "-m", "test", theirs)
	r.git("branch", "crossed", theirs)
	r.git("checkout", "-q", "crossed")
	r.git("merge", "-q", "--no-ff", "-m", "test", ours)

	if got, err := r.open().MergeBase("main"); err == nil {
		t.Errorf("MergeBase of a crossed merge = %s", got)
	}

	if _, err := r.open().MergeBase("missing"); err == nil {
		t.Error("MergeBase of a missing revision = nil error, want one")
	}
}

// The change since a branch leaves out what the branch gained since.
func TestSince(t *testing.T) {
	r := newRepository(t)
	r.commit()
	r.git("branch", "topic")
	r.write(0o600, map[string]string{"theirs": ""})
	r.commit()
	r.git("checkout", "-q", "topic")
	r.write(0o600, map[string]string{file: ""})
	r.commit()
	r.write(0o600, map[string]string{added: ""})

	changes, err := r.open().Since("main")
	if err != nil {
		t.Fatal(err)
	}

	got, err := changes.Changed(t.Context(), nil, nil)
	if want := []string{"a/", file, added}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Changed = %q, %v; want %q", got, err, want)
	}
}

// A history cut short is an error that says so.
func TestShallow(t *testing.T) {
	r := newRepository(t)
	r.commit()
	r.commit()
	r.git("branch", "topic")
	r.commit()

	shallow := repository{T: t, dir: filepath.Join(t.TempDir(), "shallow")}
	r.git("clone", "-q", "--depth=1", "--no-single-branch", "file://"+r.dir, shallow.dir)

	_, err := shallow.open().MergeBase("origin/topic")
	if err == nil || !strings.Contains(err.Error(), "shallow") {
		t.Errorf("MergeBase = %v, want an error naming the shallow clone", err)
	}
}

// The working tree is what stands there: a change of a file's contents, mode
// or target shows, one of what a link points to does not show in the link, and
// a tracked file stays whatever .gitignore says.
func TestWorkingTree(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{
		file: first, script: "", "kept.log": "", "gone": "", inner: "", "swapped/x": "",
		"hidden/x": "", "taken/x": "",
	})
	r.link("dir", pointer)
	r.link(file, "moved")
	r.commit()

	r.write(0o600, map[string]string{
		file: "two\n", ignoring: "*.log\nout/\nhidden\ntaken\n", "new.log": "", "out/x": "", added: "",
		"nested/x": "",
	})
	r.remove("gone")
	r.remove("moved")
	r.link(script, "moved")
	r.remove("swapped")
	r.link("dir", "swapped")
	r.remove("hidden")
	r.link("dir", "hidden")
	r.remove("taken")
	r.write(0o600, map[string]string{"taken": ""})

	if err := os.Chmod(filepath.Join(r.dir, script), 0o700); err != nil { //nolint:gosec // a script
		t.Fatal(err)
	}

	nested := repository{T: t, dir: filepath.Join(r.dir, "nested")}
	nested.git("init", "-q")

	socket, err := new(net.ListenConfig).Listen(t.Context(), "unix", filepath.Join(r.dir, "s"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = socket.Close() })

	changes, err := r.open().Since(head)
	if err != nil {
		t.Fatal(err)
	}

	got, err := changes.Changed(t.Context(), nil, nil)
	want := []string{
		ignoring, file, "gone", "hidden/", "hidden/x", "moved", added, script,
		"swapped", "swapped/", "swapped/x", "taken/", "taken/x",
	}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Changed = %q, %v; want %q", got, err, want)
	}

	if !slices.Contains(files(t, changes.To), "kept.log") {
		t.Error("the working tree lacks a tracked file .gitignore ignores")
	}
}

// Files that .gitignore files written at random leave, tracked or not, are
// those git ls-files lists.
func TestWorkingTreeIsGits(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same trees every run, not a secret
	elements := []string{
		"a", "b", "ab", "a.go", "*", "**", "*.go", "a*", "**a", "[ab]", "[!a]", "?", `\a`, "b ", "[a",
	}
	names := []string{"a", "b", "ab", "a.go", "b.go", "c"}

	join := func(from []string) string {
		parts := make([]string, 1+random.IntN(3))
		for i := range parts {
			parts[i] = from[random.IntN(len(from))]
		}

		return strings.Join(parts, "/")
	}

	for range 60 {
		r := newRepository(t)

		for range 25 {
			at := filepath.Join(r.dir, join(names))
			// A name may be a directory's already, or lie below a file's.
			if os.MkdirAll(filepath.Dir(at), 0o750) == nil {
				_ = os.WriteFile(at, nil, 0o600)
			}
		}

		for i, name := range r.list("ls-files", "--others") {
			if i%5 == 0 {
				r.git("add", name)
			}
		}

		rules := map[string]string{}

		for _, dir := range []string{"", "a", "b/a"} {
			if info, err := os.Stat(filepath.Join(r.dir, dir)); err != nil || !info.IsDir() {
				continue
			}

			var b strings.Builder

			for range 1 + random.IntN(4) {
				affix := []string{"", "", "/", "!"}
				fmt.Fprintf(&b, "%s%s%s\n", affix[random.IntN(4)], join(elements), affix[random.IntN(3)])
			}

			rules[filepath.Join(dir, ignoring)] = b.String()
		}

		r.write(0o600, rules)

		source, err := r.open().WorkingTree()
		if err != nil {
			t.Fatal(err)
		}

		want := r.list("ls-files", "--cached", "--others", "--exclude-standard")
		if got := files(t, source); !slices.Equal(got, want) {
			t.Fatalf("WorkingTree holds %q, want %q, by %q", got, want,
				slices.Collect(maps.Values(rules)))
		}
	}
}

// A .gitignore that is a symbolic link ignores nothing.
func TestLinkedIgnore(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{"rules": "*.log\n", "x.log": ""})
	r.link("rules", ignoring)

	source, err := r.open().WorkingTree()
	if err != nil {
		t.Fatal(err)
	}

	// Git warns that it does not read it.
	want := r.list("ls-files", "--others", "--exclude-standard")
	if got := files(t, source); !slices.Equal(got, want) || !slices.Contains(got, "x.log") {
		t.Errorf("WorkingTree holds %q, want %q", got, want)
	}
}

// A tracked file Git was told to skip is an error, not a file removed.
func TestSkippedFile(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{file: ""})
	r.commit()
	r.git("update-index", "--skip-worktree", file)
	r.remove(file)

	if _, err := r.open().WorkingTree(); err == nil || !strings.Contains(err.Error(), file) {
		t.Errorf("WorkingTree = %v, want an error naming %s", err, file)
	}
}

// A directory the repository lacks is an error, not a tree without its files.
func TestMissingTree(t *testing.T) {
	r := newRepository(t)
	r.write(0o600, map[string]string{file: "", "c": ""})
	r.commit()

	hash := r.hash(head + ":a")
	r.remove(filepath.Join(".git", "objects", hash[:2], hash[2:]))

	if _, err := r.open().Commit(head); err == nil {
		t.Error("Commit = nil error, want one")
	}
}

func TestOpenFails(t *testing.T) {
	if _, err := checkout.Open(t.TempDir()); err == nil {
		t.Error("Open of a directory that is no checkout = nil error, want one")
	}
}
