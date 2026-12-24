// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
	gitapi "github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinmarker "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/document"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"dagger/transform/internal/dagger/clients/kustomize"
)

// component is one line of the versions list: what the workspace builds on,
// and the package whose marked pin the version is read from.
type component struct {
	label string
	// purl matches the canonical purl of the package.
	purl *regexp.Regexp
}

// components are what the workspace is built on, as Talos's release notes list
// the Linux, etcd and Go they are built with. Each version is read from the
// pin itself, so the list cannot drift from it.
var components = []component{
	{"Dagger", regexp.MustCompile(`^pkg:oci/engine\?repository_url=registry\.dagger\.io%2Fengine$`)},
	{"Go", regexp.MustCompile(`^pkg:apk/wolfi/go-[0-9.]+$`)},
	{"Talos", regexp.MustCompile(`^pkg:oci/talos\?repository_url=ghcr\.io%2Fsiderolabs%2Ftalos$`)},
}

// wolfiRelease is the release suffix of a Wolfi package version, such as -r0.
var wolfiRelease = regexp.MustCompile(`-r\d+$`)

// workspacePins returns every pin of the workspace, read once.
func (t *tables) workspacePins(ctx context.Context) ([]khrespins.Pin, error) {
	return t.pins.get(func() ([]khrespins.Pin, error) {
		return khrespins.Read(ctx, directory.Tree{Directory: t.source})
	})
}

// markedPin is a marked pin with what its file says around it.
type markedPin struct {
	pinmarker.Pin

	// set are the setters of its line, which say what moves it, or none.
	set []khrespins.Pin
	// comment is the comment on the lines right above it.
	comment []string
}

// markedPins returns every marked pin of the workspace, read once.
func (t *tables) markedPins(ctx context.Context) ([]markedPin, error) {
	return t.marked.get(func() ([]markedPin, error) {
		return readMarkedPins(ctx, directory.Tree{Directory: t.source})
	})
}

// readMarkedPins reads what markedPins returns of source.
func readMarkedPins(ctx context.Context, source tree.Tree) ([]markedPin, error) {
	pins, err := khrespins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	out := make([]markedPin, len(pins))
	file, lines := "", []string(nil)

	for i := range pins {
		if pins[i].File != file {
			file = pins[i].File

			contents, err := source.Contents(ctx, file)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}

			lines = strings.Split(contents, "\n")
		}

		at := pins[i].Line - 1
		set, _ := khrespins.Parse(lines[at])
		out[i] = markedPin{Pin: pins[i], set: set, comment: commentAbove(lines, at)}
	}

	return out, nil
}

// commentAbove returns the YAML comment on the lines right above the one at.
func commentAbove(lines []string, at int) []string {
	first := at
	for first > 0 && strings.HasPrefix(lines[first-1], "#") {
		first--
	}

	return lines[first:at]
}

// branchPins returns the setters whose pin follows a branch rather than the
// newest tag: those of each git Transformer whose ref is a branch. Read once.
func (t *tables) branchPins(ctx context.Context) (map[string]bool, error) {
	return t.branches.get(func() (map[string]bool, error) {
		return readBranchPins(ctx, directory.Tree{Directory: t.source})
	})
}

// readBranchPins reads what branchPins returns of source: each git Transformer
// is found by its apiVersion and kind, in any YAML file the pin transformers
// read.
func readBranchPins(ctx context.Context, source tree.Tree) (map[string]bool, error) {
	found, err := document.Resources(ctx, source, gitapi.Group+"/"+gitapi.Version,
		gitapi.KindTransformer)
	if err != nil {
		return nil, fmt.Errorf("find the git Transformers: %w", err)
	}

	branches := map[string]bool{}

	for _, r := range found {
		ref, err := r.Node.Pipe(yaml.Lookup("spec", "gitRepository", "ref", "type"))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.File, err)
		}

		if ref != nil && yaml.GetValue(ref) == "branch" {
			branches[r.Node.GetName()] = true
		}
	}

	return branches, nil
}

// versionsList returns a Markdown list of the components the workspace builds
// on, each with the version its pin holds: the tag of an image pinned by tag
// and digest, and a Wolfi package's version without its release.
func (t *tables) versionsList(ctx context.Context) (string, error) {
	pins, err := t.markedPins(ctx)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	for _, c := range components {
		i := slices.IndexFunc(pins, func(p markedPin) bool { return c.purl.MatchString(p.Purl) })
		if i < 0 {
			return "", fmt.Errorf("no pin's purl matches %s, which components "+
				"expects of %s: if %s moved to another package, change its pattern there",
				c.purl, c.label, c.label)
		}

		fmt.Fprintf(&b, "- %s: %s\n", c.label, version(pins[i].Version))
	}

	return b.String(), nil
}

// version returns a pin's tag as a reader names the version: 1.27.4 for the
// Wolfi package version 1.27.4-r0, and any other tag as it is.
func version(tag string) string {
	return wolfiRelease.ReplaceAllString(tag, "")
}

// pinSources is what a pins table needs to say what pins each setter.
type pinSources struct {
	// owners are the pin transformers that pin each setter, by setter.
	owners map[string]string
	// branches are the setters whose pin follows a branch.
	branches map[string]bool
	// verifies says what verifies each pin a pin transformer writes, by its
	// name.
	verifies map[string]string
	// rules are cosign's policy: who may sign each image and release asset.
	rules []policy.Rule
}

// pinSources returns what pins each setter of the workspace.
func (t *tables) pinSources(ctx context.Context) (pinSources, error) {
	owners, err := t.pinOwners(ctx)
	if err != nil {
		return pinSources{}, err
	}

	branches, err := t.branchPins(ctx)
	if err != nil {
		return pinSources{}, err
	}

	transformers, err := t.pinTransformers(ctx)
	if err != nil {
		return pinSources{}, err
	}

	verifies := make(map[string]string, len(transformers))
	for i := range transformers {
		verifies[transformers[i].name] = transformers[i].verifies
	}

	files, err := policy.Files(ctx, t.source)
	if err != nil {
		return pinSources{}, err
	}

	rules, err := policy.Read(files, func(file string) (string, error) {
		return t.source.File(file).Contents(ctx)
	})
	if err != nil {
		return pinSources{}, err
	}

	return pinSources{owners: owners, branches: branches, verifies: verifies, rules: rules}, nil
}

// verified says what verifies the values setter writes, as a cell of a pins
// table in a README in dir. For an image or a release asset, it is the signer
// the rule that governs it names, linked to that rule, which cosign-validate
// verifies each pin against; for a value derived from a file of the workspace,
// that file; for any other, what its pin transformer says verifies it; and for
// a pin with no setter, nothing. It reads the setter alone, so every pin of one
// setter gives one answer.
func (s pinSources) verified(dir, setter string) (string, error) {
	if repo, ok := policy.Source(setter); ok {
		r, ok := policy.Match(s.rules, repo)
		if !ok {
			return "", fmt.Errorf("no %s rule governs %s, which cosign-validate/signatures "+
				"also fails on", policy.Kind, repo)
		}

		return mdtable.Link(dir, mdtable.Cell(policy.Signer(r)), r.File, r.Line)
	}

	if file, ok := khrespins.SetterFile(setter); ok {
		return "its source, `" + file + "`", nil
	}

	return mdtable.Cell(s.verifies[s.owners[setter]]), nil
}

// pinOwners returns the pin transformer that pins each setter of the
// workspace's pins, by setter, as each transformer says. Read once.
func (t *tables) pinOwners(ctx context.Context) (map[string]string, error) {
	return t.owners.get(func() (map[string]string, error) { return t.readPinOwners(ctx) })
}

// readPinOwners reads what pinOwners returns. A setter derived from a file of
// the workspace has none; any other has exactly one.
func (t *tables) readPinOwners(ctx context.Context) (map[string]string, error) {
	pins, err := t.workspacePins(ctx)
	if err != nil {
		return nil, err
	}

	transformers, err := t.pinTransformers(ctx)
	if err != nil {
		return nil, err
	}

	claims := make([][]string, len(transformers))
	for i := range transformers {
		claims[i] = transformers[i].claims
	}

	return owners(claimable(pins), transformers, claims)
}

// claimable returns the setters of pins that a pin transformer may claim,
// sorted, once each: every one but those derived from a file of the workspace.
func claimable(pins []khrespins.Pin) []string {
	var setters []string

	for i := range pins {
		if _, ok := khrespins.SetterFile(pins[i].Setter); !ok {
			setters = append(setters, pins[i].Setter)
		}
	}

	slices.Sort(setters)

	return slices.Compact(setters)
}

// pinSet returns those of functions that move pins, in their order: each
// whose Claims over setters is not empty. A function that does not answer
// --claims, such as the kustomize formatter, claims none, so it is left out.
func pinSet(
	ctx context.Context, functions []*kustomize.KustomizeKrmFunction, setters []string,
) ([]*kustomize.KustomizeKrmFunction, error) {
	claims, err := claimsOf(ctx, functions, setters)
	if err != nil {
		return nil, err
	}

	moving := movesPins(claims)
	out := make([]*kustomize.KustomizeKrmFunction, len(moving))

	for k, i := range moving {
		out[k] = functions[i]
	}

	return out, nil
}

// claimsOf returns what each of functions claims of setters, as its Claims
// says, asking them all at once.
func claimsOf(
	ctx context.Context, functions []*kustomize.KustomizeKrmFunction, setters []string,
) ([][]string, error) {
	claims := make([][]string, len(functions))
	errs := make([]error, len(functions))

	var wg sync.WaitGroup

	for i, f := range functions {
		wg.Go(func() {
			if claims[i], errs[i] = f.Claims(ctx, setters); errs[i] != nil {
				name, _ := f.Name(ctx)
				errs[i] = fmt.Errorf("ask %s which setters it pins: %w", name, errs[i])
			}
		})
	}

	wg.Wait()

	return claims, errors.Join(errs...)
}

// movesPins returns the indexes, in order, of the functions that move pins,
// given what each claims: those that claim any setter.
func movesPins(claims [][]string) []int {
	var out []int

	for i, c := range claims {
		if len(c) > 0 {
			out = append(out, i)
		}
	}

	return out
}

// owners returns the transformer that claims each of setters, by setter, given
// what each of transformers claims. It fails on a setter none claims, or more
// than one does.
func owners(
	setters []string, transformers []pinTransformer, claims [][]string,
) (map[string]string, error) {
	out := map[string]string{}

	var errs []error

	for i, claimed := range claims {
		for _, s := range claimed {
			if other, ok := out[s]; ok {
				errs = append(errs, fmt.Errorf("both %s and %s pin ${%s}", other, transformers[i].name, s))

				continue
			}

			out[s] = transformers[i].name
		}
	}

	for _, s := range setters {
		if _, ok := out[s]; !ok {
			errs = append(errs, fmt.Errorf("no pin transformer pins ${%s}: name a source "+
				"one reads, or a file a generator derives the value from", s))
		}
	}

	return out, errors.Join(errs...)
}

// setter returns the setter that says what moves p: the one a template of
// several is named by, such as the tag's of ${S}@sha1:${S?ref/hash/string}, or
// the first of a value that holds several facts of a file. It is empty for a
// pin with none beside it.
func (p *markedPin) setter() string {
	if len(p.set) == 0 {
		return ""
	}

	if bare, ok := khrespins.BareSetter(p.set[0].Template); ok && len(p.set) > 1 {
		return bare
	}

	return p.set[0].Setter
}

// from says what moves p: the pin transformer that owns its setter, and
// whether along a branch and by commit, or the file of the workspace its value
// is derived from. A pin with no setter is moved by hand.
func (s pinSources) from(p *markedPin) string {
	setter := p.setter()
	if setter == "" {
		return "by hand"
	}

	from := source(setter, s.owners)
	if s.branches[setter] {
		from += ", a branch"
	}

	if _, ok := p.TagCommit(); ok {
		from += ", by commit"
	}

	return from
}

// pinRow is one row of a pins table: a package at one version, and the files
// that pin it, sorted.
type pinRow struct {
	purl, from, verified, value string

	files []string
}

// rows returns the rows of pins, for a README in dir, by package and then by
// value. A package's purl is as its shortest marker writes it, since one may
// escape what another does not.
func (s pinSources) rows(dir string, pins []markedPin) ([]pinRow, error) {
	byPin := map[[2]string]*pinRow{}

	for i := range pins {
		p := &pins[i]
		id := [2]string{p.Purl, p.Value()}

		r, ok := byPin[id]
		if !ok {
			verified, err := s.verified(dir, p.setter())
			if err != nil {
				return nil, err
			}

			r = &pinRow{purl: p.Written, from: s.from(p), verified: verified, value: p.Value()}
			byPin[id] = r
		}

		if len(p.Written) < len(r.purl) {
			r.purl = p.Written
		}

		if !slices.Contains(r.files, p.File) {
			r.files = append(r.files, p.File)
		}
	}

	out := make([]pinRow, 0, len(byPin))
	for _, id := range slices.SortedFunc(maps.Keys(byPin), func(a, b [2]string) int {
		return slices.Compare(a[:], b[:])
	}) {
		slices.Sort(byPin[id].files)
		out = append(out, *byPin[id])
	}

	return out, nil
}

// allPinsTable returns a Markdown table of every marked pin of the workspace,
// one row per package at one version, as pins.json lists them and as Talos's
// release notes list every image a release uses: the package, what moves it,
// what verifies it, the value, and the files that hold it, linked from a README
// in dir.
func (t *tables) allPinsTable(ctx context.Context, dir string) (string, error) {
	pins, err := t.markedPins(ctx)
	if err != nil {
		return "", err
	}

	sources, err := t.pinSources(ctx)
	if err != nil {
		return "", err
	}

	rows, err := sources.rows(dir, pins)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Package | Pinned by | Verified by | Value | In |\n" +
		"| :--- | :--- | :--- | :--- | :--- |\n")

	for i := range rows {
		r := &rows[i]

		links := make([]string, 0, len(r.files))
		for _, f := range r.files {
			l, err := mdtable.Link(dir, "`"+f+"`", f, 0)
			if err != nil {
				return "", err
			}

			links = append(links, l)
		}

		fmt.Fprintf(&b, "| %#q | %s | %s | %#q | %s |\n",
			r.purl, r.from, r.verified, r.value, strings.Join(links, ", "))
	}

	return b.String(), nil
}
