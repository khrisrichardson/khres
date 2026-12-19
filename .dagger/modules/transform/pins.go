// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"dagger/transform/internal/dagger/clients/kustomize"
)

// component is one line of the versions list: what the workspace builds on,
// and the setter that pins it, which the version is read from.
type component struct {
	label string
	// setter matches the setter that pins it.
	setter *regexp.Regexp
}

// components are what the workspace is built on, as Talos's release notes list
// the Linux, etcd and Go they are built with. Each version is read from the
// pin itself, so the list cannot drift from it.
var components = []component{
	{"Dagger", regexp.MustCompile(`^dagger\.toml$`)},
	{"Go", regexp.MustCompile(`^https://packages\.wolfi\.dev/os\?name=go-[0-9.]+$`)},
	{"Talos", regexp.MustCompile(`^ghcr\.io/siderolabs/talos$`)},
}

// wolfiRelease is the release suffix of a Wolfi package version, such as -r0.
var wolfiRelease = regexp.MustCompile(`-r\d+$`)

// workspacePins returns every pin of the workspace, read once.
func (t *tables) workspacePins(ctx context.Context) ([]khrespins.Pin, error) {
	return t.pins.get(func() ([]khrespins.Pin, error) {
		return khrespins.Read(ctx, directory.Tree{Directory: t.source})
	})
}

// gitTransformers is where a project declares the git pin transformer's
// Transformers, each named for the setter whose pin it moves.
const gitTransformers = "**/krm/transformers/khres.dev/git/git/resources.yaml"

// branchPins returns the setters whose pin follows a branch rather than the
// newest tag: those of each git Transformer whose ref is a branch. Read once.
func (t *tables) branchPins(ctx context.Context) (map[string]bool, error) {
	return t.branches.get(func() (map[string]bool, error) { return t.readBranchPins(ctx) })
}

// readBranchPins reads what branchPins returns.
func (t *tables) readBranchPins(ctx context.Context) (map[string]bool, error) {
	files, err := t.source.Glob(ctx, gitTransformers)
	if err != nil {
		return nil, fmt.Errorf("find the git Transformers, %s: %w", gitTransformers, err)
	}

	branches := map[string]bool{}

	for _, file := range files {
		contents, err := t.source.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		nodes, err := (&kio.ByteReader{Reader: strings.NewReader(contents)}).Read()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		for _, n := range nodes {
			ref, err := n.Pipe(yaml.Lookup("spec", "gitRepository", "ref", "type"))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}

			if n.GetKind() == "Transformer" && ref != nil && yaml.GetValue(ref) == "branch" {
				branches[n.GetName()] = true
			}
		}
	}

	return branches, nil
}

// versionsList returns a Markdown list of the components the workspace builds
// on, each with the version its pin holds: the tag of an image pinned by tag
// and digest, and a Wolfi package's version without its release.
func (t *tables) versionsList(ctx context.Context) (string, error) {
	pins, err := t.workspacePins(ctx)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	for _, c := range components {
		i := slices.IndexFunc(pins, func(p khrespins.Pin) bool { return c.setter.MatchString(p.Setter) })
		if i < 0 {
			return "", fmt.Errorf("no pin's setter matches %s, which components "+
				"expects of %s: if %s moved to another source, change its pattern there",
				c.setter, c.label, c.label)
		}

		fmt.Fprintf(&b, "- %s: %s\n", c.label, version(pins[i].Tag()))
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
// that file; and for any other, what its pin transformer says verifies it. It
// reads the setter alone, so every pin of one setter gives one answer.
func (s pinSources) verified(dir, setter string) (string, error) {
	if repo, ok := policy.Source(setter); ok {
		r, ok := policy.Match(s.rules, repo)
		if !ok {
			return "", fmt.Errorf("no %s rule governs %s, which cosign-validate/signatures "+
				"also fails on", policy.Kind, repo)
		}

		return linkTo(dir, cell(policy.Signer(r)), r.File, r.Line)
	}

	if file, _, ok := derived(setter); ok {
		return "its source, `" + file + "`", nil
	}

	return cell(s.verifies[s.owners[setter]]), nil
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
		if _, _, ok := derived(pins[i].Setter); !ok {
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

// row returns what a pins table shows for p: its setter, what pins it, and the
// value. A template that pins a Git tag with its commit,
// ${S}@sha1:${S?ref/hash/string}, pins one value, so it gives one row, for its
// bare setter S, with the whole value, tag@sha1:<commit>, as an image shows
// tag@sha256:<digest>; when a Transformer moves it along a branch, it pins the
// branch, branch@sha1:<commit>. It returns false for a setter another row
// shows: such a template's commit setter, or a release asset's name, which its
// release pins.
func (s pinSources) row(p *khrespins.Pin) (setter, from, pinned string, ok bool) {
	if strings.HasSuffix(p.Setter, "?asset") {
		return "", "", "", false
	}

	bare, ok := khrespins.BareSetter(p.Template)
	if !ok || strings.Count(p.Template, "${") == 1 {
		return p.Setter, source(p.Setter, s.owners), p.Pinned(), true
	}

	if p.Setter != bare {
		return "", "", "", false
	}

	from = source(bare, s.owners)
	if s.branches[bare] {
		from += ", a branch"
	}

	if strings.Contains(p.Template, bare+"?ref/hash/string}") {
		from += ", by commit"
	}

	return bare, from, p.Value, true
}

// widerSource returns whichever of a and b says more of how a setter is
// pinned, so a setter pinned by a tag in one file and by tag@sha1:<commit> in
// another shows the commit, however the workspace is read: the longer, as
// each qualifier row adds lengthens it, and of two as long, the first sorted.
func widerSource(a, b string) string {
	if len(b) > len(a) || len(b) == len(a) && b < a {
		return b
	}

	return a
}

// allPinsTable returns a Markdown table of every pin of the workspace, one row per
// pin, as pinRow reads it, as Talos's release notes list every image a release uses: what it
// pins, where it comes from, the value, and the files that hold it, linked
// from a README in dir.
func (t *tables) allPinsTable(ctx context.Context, dir string) (string, error) {
	pins, err := t.workspacePins(ctx)
	if err != nil {
		return "", err
	}

	sources, err := t.pinSources(ctx)
	if err != nil {
		return "", err
	}

	type row struct {
		from     string
		verified string
		pinned   []string
		files    []string
	}

	bySetter := map[string]*row{}

	for i := range pins {
		setter, from, value, ok := sources.row(&pins[i])
		if !ok {
			continue
		}

		r, ok := bySetter[setter]
		if !ok {
			verified, verErr := sources.verified(dir, setter)
			if verErr != nil {
				return "", verErr
			}

			r = &row{from: from, verified: verified}
			bySetter[setter] = r
		}

		r.from = widerSource(r.from, from)
		if !slices.Contains(r.pinned, value) {
			r.pinned = append(r.pinned, value)
		}

		if file := pins[i].File; !slices.Contains(r.files, file) {
			r.files = append(r.files, file)
		}
	}

	setters := make([]string, 0, len(bySetter))
	for s := range bySetter {
		setters = append(setters, s)
	}

	slices.Sort(setters)

	var b strings.Builder
	b.WriteString("| Pin | Pinned by | Verified by | Value | In |\n" +
		"| :--- | :--- | :--- | :--- | :--- |\n")

	for _, s := range setters {
		r := bySetter[s]
		// Sorted, so the table is the same however the workspace is read.
		slices.Sort(r.files)
		slices.Sort(r.pinned)

		links := make([]string, 0, len(r.files))
		for _, f := range r.files {
			l, err := linkTo(dir, "`"+f+"`", f, 0)
			if err != nil {
				return "", err
			}

			links = append(links, l)
		}

		pinned := make([]string, 0, len(r.pinned))
		for _, p := range r.pinned {
			pinned = append(pinned, "`"+p+"`")
		}

		fmt.Fprintf(&b, "| %#q | %s | %s | %s | %s |\n",
			s, r.from, r.verified, strings.Join(pinned, ", "), strings.Join(links, ", "))
	}

	return b.String(), nil
}
