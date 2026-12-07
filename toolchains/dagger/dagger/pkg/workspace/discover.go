// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"path"
	"slices"
	"sync"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/krmignore"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/pintransformers"
	"github.com/khrisrichardson/khres/toolchains/siderolabs/omni/pkg/clustertemplate"
	"github.com/khrisrichardson/khres/toolchains/siderolabs/talos/pkg/fleet"
)

// A Discovery stands, among the patterns a Files reads, for files no pattern
// can name ahead of time, since other files name them: it finds them by
// reading those.
type Discovery struct {
	// StandsIn is the pattern of a Files' Reads the files found replace.
	StandsIn string
	// From are the patterns of the files Find reads.
	From []string
	// Find returns the patterns of the files found in dir, which holds at
	// least the files From names.
	Find func(ctx context.Context, dir *core.Directory) ([]string, error)
}

// KustomizeReferences stands, among the patterns a Files reads, for what the
// workspace's kustomizations build from, which kustomize reads and
// kustomizedFiles finds: each kustomization's directory, and the files and
// directories it names.
const KustomizeReferences = "kustomize:references"

// GoModuleFiles stands, among the patterns a Files reads, for every file of
// the workspace's Go modules, which a test may open as it runs, and which
// goModuleFiles finds: everything below each directory with a go.mod.
const GoModuleFiles = "go:modules"

// ClusterTemplates stands, among the patterns a Files reads, for the
// workspace's Omni cluster templates and the patch files they name, which
// clusterTemplateFiles finds among the YAML no generator writes.
const ClusterTemplates = "omni:templates"

// TalosFleets stands, among the patterns a Files reads, for every file of the
// workspace's Talos fleets, which talosFleetFiles finds: everything below
// each fleet's root.
const TalosFleets = "talos:fleets"

// PinnedFiles stands, among the patterns a Files reads, for what Pins reads
// that bears on its pins, which pinnedFiles finds: the .krmignore, and each
// YAML file it does not ignore with a line that names a setter.
const PinnedFiles = "kpt:pins"

// ShellScripts stands, among the patterns a Files reads, for the workspace's
// shell scripts, which shellScripts finds as shfmt -f does: by a shell's
// extension, or by a shebang that names one.
const ShellScripts = "shell:scripts"

// shellExtensions are the patterns of the files shfmt -f takes for shell
// scripts by their names, as its fileutil package reads them.
var shellExtensions = []string{"**/*.sh", "**/*.bash", "**/*.mksh", "**/*.bats", "**/*.zsh"}

// shellShebang matches the shebang of a shell script, as shfmt's fileutil
// package reads it.
const shellShebang = `^#![ \t]*/(usr/)?bin/(env[ \t]+)?(sh|dash|bash|mksh|bats|zsh)([ \t]|$)`

// PinTransformers are the patterns of the files finding and building the
// workspace's pin transformers reads: pintransformers.Reads, and what their
// Go packages embed.
var PinTransformers = slices.Concat(pintransformers.Reads, []string{GoEmbeds})

// Discoveries are the files a Files may read that are found, not named.
var Discoveries = []Discovery{
	{StandsIn: GoEmbeds, From: []string{GoSources}, Find: Embedded},
	{StandsIn: KustomizeReferences, From: kustomizations(), Find: kustomizedFiles},
	{StandsIn: GoModuleFiles, From: []string{GoMods}, Find: goModuleFiles},
	{
		StandsIn: ClusterTemplates,
		From:     slices.Concat(YAMLFiles, []string{Attributes}),
		Find:     clusterTemplateFiles,
	},
	{
		StandsIn: TalosFleets,
		From:     []string{"**/" + fleet.Nodes + "/*/*/kustomization.yaml"},
		Find:     talosFleetFiles,
	},
	{StandsIn: PinnedFiles, From: PinFiles, Find: pinnedFiles},
	{StandsIn: ShellScripts, From: AllFiles, Find: shellScripts},
}

// shellScripts returns the patterns of the shell scripts of dir: each shell
// extension, and every file with a line shfmt would read as a shell's shebang.
// It takes the shebang on any line, not only the first, so it finds what shfmt
// finds and a little more, never less.
func shellScripts(ctx context.Context, dir *core.Directory) ([]string, error) {
	matches, err := Search(ctx, dir, shellShebang, AllFiles...)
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
	ignore, err := krmIgnore(ctx, dir)
	if err != nil {
		return nil, err
	}
	matches, err := Search(ctx, dir, `kpt-set:`, YAMLFiles...)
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
	paths, err := AuthoredYAML(ctx, dir)
	if err != nil {
		return nil, err
	}
	templates, err := clustertemplate.Find(ctx, dir, paths)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range templates {
		t, err := clustertemplate.Parse(f.Contents)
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
	mods, err := Matching(ctx, dir, []string{GoMods})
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
	files, err := Matching(ctx, dir, kustomizations())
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
	found := map[string][]string{}
	for _, d := range Discoveries {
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
func (f Files) WithDiscovered(found map[string][]string) Files {
	reads := make([]string, 0, len(f.Reads))
	for _, r := range f.Reads {
		patterns, ok := found[r]
		if !ok {
			reads = append(reads, r)
			continue
		}
		reads = append(reads, patterns...)
		for _, d := range Discoveries {
			if d.StandsIn == r {
				reads = append(reads, d.From...)
			}
		}
	}
	slices.Sort(reads)
	f.Reads = slices.Compact(reads)
	return f
}

// WithFound returns f with each pattern it reads that a Discovery stands in
// for replaced by what any of found holds for it, each as Discover returns it
// for one tree: the files f reads in any of those trees. Unlike WithDiscovered,
// it adds nothing of what the Discovery reads to find them; Refound says
// whether that changed what it finds.
func (f Files) WithFound(found ...map[string][]string) Files {
	reads := make([]string, 0, len(f.Reads))
	for _, r := range f.Reads {
		if !slices.ContainsFunc(Discoveries, func(d Discovery) bool { return d.StandsIn == r }) {
			reads = append(reads, r)
			continue
		}
		for _, m := range found {
			reads = append(reads, m[r]...)
		}
	}
	slices.Sort(reads)
	f.Reads = slices.Compact(reads)
	return f
}

// Refound reports whether a Discovery that f reads finds something different
// in before than in after, each as Discover returns it for one tree: a file
// that became, or stopped being, one f reads.
func (f Files) Refound(before, after map[string][]string) bool {
	for _, r := range f.Reads {
		if !slices.Equal(before[r], after[r]) {
			return true
		}
	}
	return false
}

// Resolved returns the files of ws that f reads or writes, as Source does,
// with what each Discovery it reads finds in place of its stand-in.
func (f Files) Resolved(ctx context.Context, ws *core.Workspace) (*core.Directory, error) {
	found := map[string][]string{}
	for _, d := range Discoveries {
		if !slices.Contains(f.Reads, d.StandsIn) {
			continue
		}
		patterns, err := d.Find(ctx, Files{Reads: d.From}.Source(ws))
		if err != nil {
			return nil, err
		}
		found[d.StandsIn] = patterns
	}
	if len(found) == 0 {
		return f.Source(ws), nil
	}
	return f.WithDiscovered(found).Source(ws), nil
}
