// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package discover finds what each of workspace's stand-ins stands for: the
// files Go packages embed, the files kustomizations reference, the files of the
// Go modules, the cluster templates, the Talos fleets, the pinned YAML files
// and the shell scripts. Resolved reads the workspace through a Files with what
// it finds in place of each stand-in the Files reads.
//
// It rests on workspace and on the packages that parse each kind: Talos's
// fleets, Omni's cluster templates, kustomize's kustomizations and pin
// transformers, and krmignore. The declarations in workspace need none of them.
package discover

import (
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg/cluster/template"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
)

// A Discovery stands, among the patterns a Files reads, for files no pattern
// can name ahead of time, since other files name them: it finds them by
// reading those.
type Discovery struct {
	// StandsIn is the pattern of a Files' Inputs the files found replace.
	StandsIn string
	// From are the patterns of the files Find reads.
	From []string
	// Within are the patterns of more files Find may read, which a Files
	// that reads StandsIn does not read for them: a change to one changes
	// what Find finds only where the file lies among what it finds, which
	// such a Files reads already. They keep a Files from waking for a change
	// that cannot reach it.
	Within []string
	// Find returns the patterns of the files found in dir, which holds at
	// least the files From and Within name.
	Find func(ctx context.Context, dir *core.Directory) ([]string, error)
	// Holds, when it is set, returns what a reader holds of each file found,
	// by its path, given files, the paths Find returned, and dir, as Find had
	// it: a part of the file that is all a reader reads of it. A change to a
	// file found then reaches a reader only when it changes that part, and
	// Resolved hands a reader that part alone. When it is nil, a reader holds
	// each file found whole.
	Holds func(ctx context.Context, dir *core.Directory, files []string) (map[string]string, error)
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
	{
		StandsIn: workspace.ClusterTemplates,
		From:     slices.Concat(workspace.YAMLFiles, []string{workspace.Attributes}),
		Find:     clusterTemplateFiles,
	},
	{
		StandsIn: workspace.TalosFleets,
		From:     []string{"**/" + fleet.Nodes + "/*/*/kustomization.yaml"},
		Find:     talosFleetFiles,
	},
	{StandsIn: workspace.PinnedFiles, From: workspace.PinFiles, Find: pinnedFiles, Holds: pinLines},
	{StandsIn: workspace.ShellScripts, From: workspace.AllFiles, Find: shellScripts},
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

// registry holds each registered Discovery by its stand-in.
var registry = func() map[string]Discovery {
	r := map[string]Discovery{}
	for _, d := range engine {
		register(r, d)
	}

	return r
}()

// Register makes d a Discovery a Files may read through its stand-in. The
// package that owns a concept registers its Discovery from its init, as a
// database/sql driver registers itself, so a process whose Files names the
// stand-in, by its owner's constant, imports the owner and so has it. It
// panics on a stand-in that is not of the form scheme:name, on one already
// registered, and on a Discovery that reads nothing or finds nothing.
func Register(d Discovery) {
	register(registry, d)
}

// register adds d to r, or panics as Register does.
func register(r map[string]Discovery, d Discovery) {
	if !standInPattern.MatchString(d.StandsIn) {
		panic(fmt.Sprintf("discover: stand-in %q is not of the form scheme:name", d.StandsIn))
	}

	if _, ok := r[d.StandsIn]; ok {
		panic(fmt.Sprintf("discover: %s is registered twice", d.StandsIn))
	}

	if d.Find == nil || len(d.From) == 0 {
		panic(fmt.Sprintf("discover: %s reads nothing or finds nothing", d.StandsIn))
	}

	r[d.StandsIn] = d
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
// through it until the package that owns it is imported.
func Unregistered(reads []string) error {
	var missing []string

	for _, r := range reads {
		if _, ok := registry[r]; !ok && standInPattern.MatchString(r) {
			missing = append(missing, r)
		}
	}

	if len(missing) == 0 {
		return nil
	}

	slices.Sort(missing)

	return fmt.Errorf("%s: registered by no package this module imports; "+
		"import the package that owns each",
		strings.Join(slices.Compact(missing), ", "))
}

// pinTransformerFiles returns the patterns of what the pin transformers of dir
// are built from: the Go packages of each toolchain with a Transformer API and
// a KRM function, and of each directory its go.mod replaces, with what they
// embed. Go reads only the replaces of the module it builds, so those of the
// directories it replaces add nothing.
func pinTransformerFiles(ctx context.Context, dir *core.Directory) ([]string, error) {
	apis, err := dir.Glob(ctx, workspace.ProjectDir("*/*/"+krmfunction.API+"/"))
	if err != nil {
		return nil, fmt.Errorf("find Transformer APIs: %w", err)
	}

	var built []string

	for _, api := range apis {
		root := strings.TrimSuffix(path.Clean(api), "/"+krmfunction.API)

		dirs, builtErr := builtWith(ctx, dir, root)
		if builtErr != nil {
			return nil, builtErr
		}

		built = append(built, dirs...)
	}

	embedded, err := Embedded(ctx, dir)
	if err != nil {
		return nil, err
	}

	layout, err := workspace.GoLayoutOf(ctx, dir)
	if err != nil {
		return nil, err
	}

	slices.Sort(built)

	return workspace.GoPackagesBelow(slices.Compact(built), embedded, layout), nil
}

// builtWith returns root and the directories its go.mod replaces, when the
// toolchain at root has a KRM function and so is a pin transformer, and
// nothing when it has none.
func builtWith(ctx context.Context, dir *core.Directory, root string) ([]string, error) {
	ok, err := dir.Exists(ctx, path.Join(root, krmfunction.Function, "main.go"))
	if err != nil || !ok {
		return nil, err
	}

	file := path.Join(root, "go.mod")

	contents, err := dir.File(file).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	replaced, err := workspace.LocalReplaces(file, contents)
	if err != nil {
		return nil, err
	}

	return append([]string{root}, replaced...), nil
}

// shellScripts returns the patterns of the shell scripts of dir: each shell
// extension, and every file with a line shfmt would read as a shell's shebang.
// It takes the shebang on any line, not only the first, so it finds what shfmt
// finds and a little more, never less.
func shellScripts(ctx context.Context, dir *core.Directory) ([]string, error) {
	matches, err := workspace.Search(ctx, dir, shellShebang, workspace.AllFiles...)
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

// pinnedFiles returns the .krmignore and every YAML file of dir that it does
// not ignore with a line that names a setter, the files Pins reads its pins
// from, or fails on.
func pinnedFiles(ctx context.Context, dir *core.Directory) ([]string, error) {
	ignore, err := workspace.KRMIgnore(ctx, dir)
	if err != nil {
		return nil, err
	}

	matches, err := workspace.Search(ctx, dir, setters.Default.Search(), workspace.YAMLFiles...)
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

// clusterTemplateFiles returns the patterns of the Omni cluster templates of
// dir that no generator writes, and of the patch files each names.
func clusterTemplateFiles(ctx context.Context, dir *core.Directory) ([]string, error) {
	paths, err := workspace.AuthoredYAML(ctx, dir)
	if err != nil {
		return nil, err
	}

	templates, err := template.Find(ctx, dir, paths)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, f := range templates {
		t, err := template.Parse(f.Contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}

		out = append(out, f.Path)
		out = append(out, t.PatchFiles(f.Path)...)
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// talosFleetFiles returns the patterns of every file of the Talos fleets of
// dir: everything below each fleet's root.
func talosFleetFiles(ctx context.Context, dir *core.Directory) ([]string, error) {
	fleets, err := fleet.Find(ctx, dir)
	if err != nil {
		return nil, err
	}

	out := make([]string, 0, len(fleets))
	for _, f := range fleets {
		out = append(out, path.Join(f.Root, "**"))
	}

	slices.Sort(out)

	return out, nil
}

// goModuleFiles returns the patterns of every file of the Go modules of dir:
// everything below each directory with a go.mod.
func goModuleFiles(ctx context.Context, dir *core.Directory) ([]string, error) {
	mods, err := workspace.Matching(ctx, dir, []string{workspace.GoMods})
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

// kustomizedFiles returns the patterns of what the kustomizations of dir build
// from: each one's directory, and each file or directory it names, as itself
// and as everything below it.
func kustomizedFiles(ctx context.Context, dir *core.Directory) ([]string, error) {
	files, err := workspace.Matching(ctx, dir, kustomizations())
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
			contents, err := dir.File(file).Contents(ctx)
			if err != nil {
				errs[i] = fmt.Errorf("read %s: %w", file, err)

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
// Discoveries among reads find in dir, which holds the workspace's files.
func Discover(
	ctx context.Context, dir *core.Directory, reads []string,
) (map[string][]string, error) {
	if err := Unregistered(reads); err != nil {
		return nil, err
	}

	found := map[string][]string{}

	for _, d := range Registered() {
		if !slices.Contains(reads, d.StandsIn) {
			continue
		}

		patterns, err := d.Find(ctx, dir)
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

// Resolved returns the files of ws that f reads or writes, as Source does,
// with what each Discovery it reads finds in place of its stand-in. Of each
// file a Discovery with Holds finds, it holds only that part, unless f reads
// the file whole through another pattern.
func Resolved(ctx context.Context, ws *core.Workspace, f workspace.Files) (*core.Directory, error) {
	if err := Unregistered(f.Inputs); err != nil {
		return nil, err
	}

	found := map[string][]string{}
	held := map[string]string{}

	for _, d := range Registered() {
		if !slices.Contains(f.Inputs, d.StandsIn) {
			continue
		}

		dir := workspace.Files{Inputs: slices.Concat(d.From, d.Within)}.Source(ws)

		patterns, err := d.Find(ctx, dir)
		if err != nil {
			return nil, err
		}

		if d.Holds == nil {
			found[d.StandsIn] = patterns

			continue
		}

		parts, err := d.Holds(ctx, dir, patterns)
		if err != nil {
			return nil, err
		}

		maps.Copy(held, parts)
	}

	whole := f

	whole.Inputs = slices.DeleteFunc(slices.Clone(f.Inputs), holding)
	if len(held) == 0 {
		return WithDiscovered(whole, found).Source(ws), nil
	}

	files := slices.Sorted(maps.Keys(held))

	src := workspace.Files{Inputs: files}.Source(ws)
	for _, file := range files {
		src = src.WithNewFile(file, held[file])
	}

	if len(whole.Read()) == 0 && len(found) == 0 {
		return src, nil
	}

	return src.WithDirectory(".", WithDiscovered(whole, found).Source(ws)), nil
}
