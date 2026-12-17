// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package discovery finds what each stand-in a Files reads stands for. A
// stand-in is registered by the package that owns its concept, as Talos's
// fleets and Omni's cluster templates are, and the engine registers those it
// still holds: the files Go packages embed, the files kustomizations
// reference, the files of the Go modules, the pinned YAML files and the shell
// scripts. Resolve finds what a Files reads in place of each stand-in it reads.
// A collection, whose items are each a check of their own, is a Discovery too,
// registered the same way by the package that owns it, and Collection returns
// it by its name.
//
// It is the engine's model of discovery, with no Dagger in it: each Discovery
// reads a tree.Tree, and discovery/directory adapts it to Dagger's Workspace.
//
// It rests on tree, workspace and the packages that parse each kind it still
// holds: kustomize's kustomizations and pin transformers, and krmignore. The
// declarations in workspace need none of them.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
)

// A Discovery stands, among the patterns a Files reads, for files no pattern
// can name ahead of time, since other files name them: it finds them by
// reading those.
//
// A collection is a Discovery with Items: what it finds falls into items, each
// a check of its own, such as a lint for each Go module, so a change reaches
// the items it reaches, not the whole collection. A Files names one by its
// stand-in as its Collection. A collection sets Items, not Find: Register
// derives its Find from Items, the patterns of the files every item reads,
// so a Files that reads its stand-in among its Inputs reads every item's
// files.
type Discovery struct {
	// StandsIn is the pattern of a Files' Inputs the files found replace,
	// and, for a collection, the name a Files' Collection gives it.
	StandsIn string
	// From are the patterns of the files Find, or Items, reads.
	From []string
	// Within are the patterns of more files Find may read, which a Files
	// that reads StandsIn does not read for them: a change to one changes
	// what Find finds only where the file lies among what it finds, which
	// such a Files reads already. They keep a Files from waking for a change
	// that cannot reach it.
	Within []string
	// Find returns the patterns of the files found in source, which holds at
	// least the files From and Within name.
	Find func(ctx context.Context, source tree.Tree) ([]string, error)
	// Holds, when it is set, returns what a reader holds of each file found,
	// by its path, given files, the paths Find returned, and source, as Find
	// had it: a part of the file that is all a reader reads of it. A change to
	// a file found then reaches a reader only when it changes that part, and
	// Resolve hands a reader that part alone. When it is nil, a reader holds
	// each file found whole.
	Holds func(ctx context.Context, source tree.Tree, files []string) (map[string]string, error)
	// Items, when it is set, makes the Discovery a collection: it returns
	// each item of source, by its key, with the patterns of the files it
	// reads; source holds at least the files From and Within name. Within
	// then names every file an item may read: what each item reads lies
	// within it.
	Items func(ctx context.Context, source tree.Tree) (map[string][]string, error)
}

// shellExtensions are the patterns of the files shfmt -f takes for shell
// scripts by their names, as its fileutil package reads them.
var shellExtensions = []string{"**/*.sh", "**/*.bash", "**/*.mksh", "**/*.bats", "**/*.zsh"}

// shellShebang matches the shebang of a shell script, as shfmt's fileutil
// package reads it.
const shellShebang = `^#![ \t]*/(usr/)?bin/(env[ \t]+)?(sh|dash|bash|mksh|bats|zsh)([ \t]|$)`

// PinTransformers are the patterns of the files finding and building the
// workspace's pin transformers reads.
var PinTransformers = []string{workspace.PinTransformers}

// engine are the Discoveries the engine registers itself: those of the
// concepts it still holds. Each other goes to the package that owns its
// concept, which registers it.
var engine = []Discovery{
	{StandsIn: workspace.GoEmbeds, From: []string{workspace.GoSources}, Find: Embedded},
	{StandsIn: workspace.KustomizeReferences, From: kustomizations(), Find: kustomizedFiles},
	{StandsIn: workspace.GoModuleFiles, From: []string{workspace.GoMods}, Find: goModuleFiles},
	{StandsIn: workspace.PinnedFiles, From: workspace.PinFiles, Find: pinnedFiles, Holds: pinLines},
	{StandsIn: workspace.ShellScripts, From: workspace.AllFiles, Find: ShellScripts},
	{
		StandsIn: workspace.PinTransformers,
		From:     slices.Concat(krmfunction.Inputs, []string{workspace.Config}),
		Within: []string{
			workspace.ProjectDir(workspace.GoSources),
			workspace.ProjectDir(workspace.GoMods),
		},
		Find: pinTransformerFiles,
	},
}

// standInPattern is the form of a stand-in, scheme:name, which no pattern of
// a file takes, so one no Discovery is registered for is never read as a
// pattern of files.
var standInPattern = regexp.MustCompile(`^[a-z]+:[a-z-]+$`)

// registry holds each registered Discovery by its stand-in, and invalid the
// error of each registration it refused.
var registry, invalid = func() (map[string]Discovery, []error) {
	r := map[string]Discovery{}

	var errs []error

	for i := range engine {
		if err := add(r, &engine[i]); err != nil {
			errs = append(errs, err)
		}
	}

	return r, errs
}()

// Register makes d a Discovery a Files may read through its stand-in. The
// package that owns a concept registers its Discovery from its init, as a
// database/sql driver registers itself, so a process whose Files names the
// stand-in, by its owner's constant, imports the owner and so has it. It
// refuses a stand-in that is not of the form scheme:name, one already
// registered, a Discovery that reads nothing or finds nothing, and a
// collection that sets Find, which Register derives from its Items; an init
// returns no error, so Unregistered reports each it refused.
func Register(d *Discovery) {
	if err := add(registry, d); err != nil {
		invalid = append(invalid, err)
	}
}

// add adds d to r, or returns why Register refuses it.
func add(r map[string]Discovery, d *Discovery) error {
	if !standInPattern.MatchString(d.StandsIn) {
		return fmt.Errorf("discovery: stand-in %q is not of the form scheme:name", d.StandsIn)
	}

	if _, ok := r[d.StandsIn]; ok {
		return fmt.Errorf("discovery: %s is registered twice", d.StandsIn)
	}

	if d.Items != nil && d.Find != nil {
		return fmt.Errorf("discovery: collection %s sets Find, which its Items make", d.StandsIn)
	}

	if (d.Find == nil && d.Items == nil) || len(d.From) == 0 {
		return fmt.Errorf("discovery: %s reads nothing or finds nothing", d.StandsIn)
	}

	added := *d
	if added.Items != nil {
		added.Find = every(added.Items)
	}

	r[d.StandsIn] = added

	return nil
}

// every returns the Find of the collection whose item finder is items: the
// patterns of the files every item reads, sorted.
func every(
	items func(ctx context.Context, source tree.Tree) (map[string][]string, error),
) func(ctx context.Context, source tree.Tree) ([]string, error) {
	return func(ctx context.Context, source tree.Tree) ([]string, error) {
		found, err := items(ctx, source)
		if err != nil {
			return nil, err
		}

		var out []string
		for _, patterns := range found {
			out = append(out, patterns...)
		}

		slices.Sort(out)

		return slices.Compact(out), nil
	}
}

// Collection returns the registered collection kind names, or an error when
// no package this process imports registers it.
func Collection(kind string) (Discovery, error) {
	if err := Unregistered([]string{kind}); err != nil {
		return Discovery{}, err
	}

	d, ok := registry[kind]
	if !ok || d.Items == nil {
		return Discovery{}, fmt.Errorf("discovery: no collection is named %q", kind)
	}

	return d, nil
}

// Registered returns every registered Discovery, by its stand-in, in order.
func Registered() []Discovery {
	out := make([]Discovery, 0, len(registry))
	for _, k := range slices.Sorted(maps.Keys(registry)) {
		out = append(out, registry[k])
	}

	return out
}

// Unregistered returns an error naming each of reads that has the form of a
// stand-in but no registered Discovery: a Files that names one reads nothing
// through it until the package that owns it is imported. It returns too each
// registration Register refused.
func Unregistered(reads []string) error {
	var missing []string

	for _, r := range reads {
		if _, ok := registry[r]; !ok && standInPattern.MatchString(r) {
			missing = append(missing, r)
		}
	}

	if len(missing) == 0 {
		return errors.Join(invalid...)
	}

	slices.Sort(missing)

	return errors.Join(append(slices.Clone(invalid), fmt.Errorf(
		"%s: registered by no package this module imports; import the package that owns each",
		strings.Join(slices.Compact(missing), ", ")))...)
}

// pinTransformerFiles returns the patterns of what the pin transformers of source
// are built from: the Go packages of each toolchain with a Transformer API and
// a KRM function, and of each directory its go.mod replaces, with what they
// embed. Go reads only the replaces of the module it builds, so those of the
// directories it replaces add nothing.
func pinTransformerFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	apis, err := source.Glob(ctx, workspace.ProjectDir("*/*/"+krmfunction.API+"/"))
	if err != nil {
		return nil, fmt.Errorf("find Transformer APIs: %w", err)
	}

	var built []string

	for _, api := range apis {
		root := strings.TrimSuffix(path.Clean(api), "/"+krmfunction.API)

		dirs, builtErr := builtWith(ctx, source, root)
		if builtErr != nil {
			return nil, builtErr
		}

		built = append(built, dirs...)
	}

	embedded, err := Embedded(ctx, source)
	if err != nil {
		return nil, err
	}

	layout, err := workspace.GoLayoutOf(ctx, source)
	if err != nil {
		return nil, err
	}

	slices.Sort(built)

	return workspace.GoPackagesBelow(slices.Compact(built), embedded, layout), nil
}

// builtWith returns root and the directories its go.mod replaces, when the
// toolchain at root has a KRM function and so is a pin transformer, and
// nothing when it has none.
func builtWith(ctx context.Context, source tree.Tree, root string) ([]string, error) {
	ok, err := source.Exists(ctx, path.Join(root, krmfunction.Function, "main.go"))
	if err != nil || !ok {
		return nil, err
	}

	file := path.Join(root, "go.mod")

	contents, err := source.Contents(ctx, file)
	if err != nil {
		return nil, err
	}

	replaced, err := workspace.LocalReplaces(file, contents)
	if err != nil {
		return nil, err
	}

	return append([]string{root}, replaced...), nil
}

// ShellScripts returns the patterns of the shell scripts of source: each shell
// extension, and every file with a line shfmt would read as a shell's shebang.
// It takes the shebang on any line, not only the first, so it finds what shfmt
// finds and a little more, never less.
func ShellScripts(ctx context.Context, source tree.Tree) ([]string, error) {
	matches, err := source.Search(ctx, shellShebang, workspace.AllFiles)
	if err != nil {
		return nil, err
	}

	out := slices.Clone(shellExtensions)
	for _, m := range matches {
		out = append(out, m.File)
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// pinnedFiles returns the .krmignore and every YAML file of source that it does
// not ignore with a line that names a setter, the files Pins reads its pins
// from, or fails on.
func pinnedFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	ignore, err := workspace.KRMIgnore(ctx, source)
	if err != nil {
		return nil, err
	}

	matches, err := source.Search(ctx, setters.Default.Search(), workspace.YAMLFiles)
	if err != nil {
		return nil, err
	}

	out := []string{krmignore.File}
	for _, m := range matches {
		if !ignore.Ignored(m.File) {
			out = append(out, m.File)
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// goModuleFiles returns the patterns of every file of the Go modules of source:
// everything below each directory with a go.mod.
func goModuleFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	mods, err := source.Matching(ctx, []string{workspace.GoMods})
	if err != nil {
		return nil, err
	}

	out := make([]string, 0, len(mods))
	for _, m := range mods {
		out = append(out, path.Join(path.Dir(m), "**"))
	}

	slices.Sort(out)

	return out, nil
}

// kustomizations returns the patterns of every kustomization of the workspace.
func kustomizations() []string {
	out := make([]string, 0, len(kustomization.Files))
	for _, name := range kustomization.Files {
		out = append(out, "**/"+name)
	}

	return out
}

// kustomizedFiles returns the patterns of what the kustomizations of source build
// from: each one's directory, and each file or directory it names, as itself
// and as everything below it.
func kustomizedFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	files, err := source.Matching(ctx, kustomizations())
	if err != nil {
		return nil, err
	}

	var (
		mu   sync.Mutex
		out  []string
		errs = make([]error, len(files))
		wg   sync.WaitGroup
	)
	for i, file := range files {
		wg.Go(func() {
			contents, err := source.Contents(ctx, file)
			if err != nil {
				errs[i] = err

				return
			}

			k, err := kustomization.Parse(contents)
			if err != nil {
				errs[i] = fmt.Errorf("%s: %w", file, err)

				return
			}

			own := path.Dir(file)

			patterns := []string{own + "/**"}
			for _, p := range k.Named(own) {
				patterns = append(patterns, p, p+"/**")
			}

			mu.Lock()
			defer mu.Unlock()

			out = append(out, patterns...)
		})
	}

	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// Discover returns, by the pattern each stands in for, the files that the
// Discoveries among reads find in source, which holds the workspace's files.
func Discover(
	ctx context.Context, source tree.Tree, reads []string,
) (map[string][]string, error) {
	if err := Unregistered(reads); err != nil {
		return nil, err
	}

	found := map[string][]string{}

	for _, d := range Registered() {
		if !slices.Contains(reads, d.StandsIn) {
			continue
		}

		patterns, err := d.Find(ctx, source)
		if err != nil {
			return nil, err
		}

		found[d.StandsIn] = patterns
	}

	return found, nil
}

// WithDiscovered returns f with each pattern it reads that found holds
// replaced by what found holds for it, as Discover returns it, and by the
// patterns of the files its Discovery reads to find them: a change to those,
// such as a kustomization removed, changes what is found.
func WithDiscovered(f workspace.Files, found map[string][]string) workspace.Files {
	reads := make([]string, 0, len(f.Inputs))
	for _, r := range f.Inputs {
		patterns, ok := found[r]
		if !ok {
			reads = append(reads, r)

			continue
		}

		reads = append(reads, patterns...)

		if d, ok := registry[r]; ok {
			reads = append(reads, d.From...)
		}
	}

	slices.Sort(reads)
	f.Inputs = slices.Compact(reads)

	return f
}

// WithFound returns f with each pattern it reads that a Discovery stands in
// for replaced by what any of found holds for it, each as Discover returns it
// for one tree: the files f reads in any of those trees. Unlike WithDiscovered,
// it adds nothing of what the Discovery reads to find them; Refound says
// whether that changed what it finds.
func WithFound(f workspace.Files, found ...map[string][]string) workspace.Files {
	reads := make([]string, 0, len(f.Inputs))
	for _, r := range f.Inputs {
		if holding(r) {
			continue
		}

		if _, ok := registry[r]; !ok {
			reads = append(reads, r)

			continue
		}

		for _, m := range found {
			reads = append(reads, m[r]...)
		}
	}

	slices.Sort(reads)
	f.Inputs = slices.Compact(reads)

	return f
}

// Refound reports whether a Discovery that f reads finds something different
// in before than in after, each as Discover returns it for one tree: a file
// that became, or stopped being, one f reads.
func Refound(f workspace.Files, before, after map[string][]string) bool {
	for _, r := range f.Inputs {
		if !slices.Equal(before[r], after[r]) {
			return true
		}
	}

	return false
}

// Resolve returns what f reads once each Discovery it reads has found its
// files, each in the tree source returns for what the Discovery reads: whole,
// f with what each Discovery without Holds finds in place of its stand-in, as
// WithDiscovered puts it, and with no stand-in of one with Holds; and held,
// what a reader holds of each file a Discovery with Holds finds, by its path.
func Resolve(
	ctx context.Context, f workspace.Files, source func(workspace.Files) tree.Tree,
) (whole workspace.Files, held map[string]string, err error) {
	if err := Unregistered(f.Inputs); err != nil {
		return workspace.Files{}, nil, err
	}

	found := map[string][]string{}
	held = map[string]string{}

	for _, d := range Registered() {
		if !slices.Contains(f.Inputs, d.StandsIn) {
			continue
		}

		files := source(workspace.Files{Inputs: slices.Concat(d.From, d.Within)})

		patterns, err := d.Find(ctx, files)
		if err != nil {
			return workspace.Files{}, nil, err
		}

		if d.Holds == nil {
			found[d.StandsIn] = patterns

			continue
		}

		parts, err := d.Holds(ctx, files, patterns)
		if err != nil {
			return workspace.Files{}, nil, err
		}

		maps.Copy(held, parts)
	}

	whole = f
	whole.Inputs = slices.DeleteFunc(slices.Clone(f.Inputs), holding)

	return WithDiscovered(whole, found), held, nil
}
