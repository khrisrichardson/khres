// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package bounds keeps the Kubernetes a cluster pins within what its Talos supports, by
// rules of the update policy.
//
// A Talos release supports a range of Kubernetes versions, and says so itself. The rules
// stand in a region of the policy, after the ones people write, since a later rule's range
// replaces an earlier one's. So each states what the earlier ones allow too, and only ever
// narrows it.
package bounds

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/pattern"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"
)

const (
	// Region names the region of the update policy that holds the rules.
	Region = "talos-transform/kubernetes-versions"
	// CommentPrefix starts the comments that mark the region.
	CommentPrefix = "#"

	begin = CommentPrefix + " BEGIN " + Region + "\n"
	end   = CommentPrefix + " END " + Region + "\n"
)

// kubernetes is the GitHub repository whose releases are Kubernetes's own.
const kubernetes = "kubernetes/kubernetes"

// Support is what a Talos release says of Kubernetes.
type Support struct {
	// Oldest is the oldest version it supports, and Bound what its newest stays below.
	Oldest, Bound string
	// Images are the images a node of it runs at the Kubernetes version.
	Images []string
}

// Ask returns what the Talos release tag says of Kubernetes.
type Ask func(ctx context.Context, tag string) (Support, error)

// Rules returns the edit that gives the update policy of source a rule for the Kubernetes
// pins of each of clusters, each a pattern of the files that pin one cluster, by what ask
// says of the Talos releases those files pin.
//
// A pin that the policy lets move to patches only goes on doing so. One it holds to a range
// stays in it, until the day the range holds until when its rule states one. Rules fails
// for a cluster that pins no Talos or no Kubernetes, for one whose Talos releases support no
// version in common, and when a rule after the region would undo one in it.
func Rules(
	ctx context.Context, source tree.Tree, clusters []string, ask Ask,
) (tree.Edits, error) {
	was, err := stated(ctx, source)
	if err != nil {
		return nil, err
	}

	before, after, ok := around(was)
	if !ok {
		if len(clusters) == 0 {
			return nil, nil
		}

		return nil, fmt.Errorf("%s has no region for the rules: add the lines %q and %q, as they "+
			"are, after the last of its packageRules", policy.File, strings.TrimSpace(begin),
			strings.TrimSpace(end))
	}

	rules, capped, err := rulesOf(ctx, source, before, clusters, ask)
	if err != nil {
		return nil, err
	}

	is := before + begin + rules + end + after

	if err := holds(is, capped); err != nil {
		return nil, err
	}

	if is == was {
		return nil, nil
	}

	return tree.Edits{tree.Write(policy.File, is)}, nil
}

// stated returns the update policy of source, empty when it has none.
func stated(ctx context.Context, source tree.Tree) (string, error) {
	ok, err := source.Exists(ctx, policy.File)
	if err != nil || !ok {
		return "", err
	}

	return source.Contents(ctx, policy.File)
}

// around returns what contents hold before and after the region, and false without one.
func around(contents string) (before, after string, ok bool) {
	before, rest, opens := strings.Cut(contents, begin)
	_, after, closes := strings.Cut(rest, end)

	return before, after, opens && closes
}

// A limit is a pin and the range a rule gives it, until the day the rule holds until, which
// it states as the policy's matchJsonata, empty for one that always holds.
type limit struct {
	pin            marker.Pin
	allowed, until string
}

// rulesOf returns the text of the rules for clusters, that follow the rules before, and
// the pins they are about.
func rulesOf(
	ctx context.Context, source tree.Tree, before string, clusters []string, ask Ask,
) (text string, capped []limit, err error) {
	if len(clusters) == 0 {
		return "", nil, nil
	}

	earlier, err := policy.Read(before)
	if err != nil {
		return "", nil, fmt.Errorf("%s, before the region %s: %w", policy.File, Region, err)
	}

	talos, err := releases.Read(ctx, source)
	if err != nil {
		return "", nil, err
	}

	pins, err := khrespins.Markers(ctx, source)
	if err != nil {
		return "", nil, err
	}

	var (
		b    strings.Builder
		errs []error
	)

	for _, files := range clusters {
		c, err := clusterOf(ctx, files, talos, pins, ask)
		if err != nil {
			errs = append(errs, fmt.Errorf("the cluster of %s: %w", files, err))

			continue
		}

		limits, err := c.limits(earlier)
		if err != nil {
			errs = append(errs, fmt.Errorf("the cluster of %s: %w", files, err))

			continue
		}

		b.WriteString(c.rules(files, limits))

		capped = append(capped, limits...)
	}

	return b.String(), capped, errors.Join(errs...)
}

// A cluster is what one cluster's files pin, and what its Talos supports.
type cluster struct {
	releases []string
	support  Support
	pins     []marker.Pin
}

// clusterOf returns the cluster whose files the pattern files matches.
func clusterOf(
	ctx context.Context, files string, talos []releases.Pin, pins []marker.Pin, ask Ask,
) (*cluster, error) {
	is, ok := pattern.Compile("/" + files)
	if !ok {
		return nil, errors.New("the pattern of its files cannot be read")
	}

	var c cluster

	for i := range talos {
		release, runs := compat.Runs(talos[i].Source, talos[i].Version)
		if runs && is.Matches(talos[i].File) {
			c.releases = append(c.releases, release)
		}
	}

	slices.Sort(c.releases)

	c.releases = slices.Compact(c.releases)
	if len(c.releases) == 0 {
		return nil, errors.New("no pin in its files names the Talos it runs")
	}

	var err error
	if c.support, err = Common(ctx, c.releases, ask); err != nil {
		return nil, err
	}

	for i := range pins {
		if is.Matches(pins[i].File) && versioned(&pins[i], c.support.Images) {
			c.pins = append(c.pins, pins[i])
		}
	}

	if len(c.pins) == 0 {
		return nil, errors.New("no pin in its files is of Kubernetes")
	}

	return &c, nil
}

// Common returns what every one of the Talos releases tags supports: the newest of their
// oldest versions up to the oldest of their bounds, and each image that any of them runs.
// It fails when they have no version in common.
func Common(ctx context.Context, tags []string, ask Ask) (Support, error) {
	var all Support

	for _, tag := range tags {
		one, err := ask(ctx, tag)
		if err != nil {
			return Support{}, fmt.Errorf("release %s of Talos: %w", tag, err)
		}

		if all.Oldest == "" || semver.Compare("v"+one.Oldest, "v"+all.Oldest) > 0 {
			all.Oldest = one.Oldest
		}

		if all.Bound == "" || semver.Compare("v"+one.Bound, "v"+all.Bound) < 0 {
			all.Bound = one.Bound
		}

		all.Images = append(all.Images, one.Images...)
	}

	if semver.Compare("v"+all.Oldest, "v"+all.Bound) >= 0 {
		return Support{}, fmt.Errorf("releases %s of Talos support no Kubernetes version in common",
			strings.Join(tags, ", "))
	}

	slices.Sort(all.Images)

	all.Images = slices.Compact(all.Images)

	return all, nil
}

// versioned reports whether pin's version is Kubernetes's own: that of its repository, or
// of one of images. etcd, CoreDNS and the like have versions of their own.
func versioned(pin *marker.Pin, images []string) bool {
	of, err := packageurl.FromString(pin.Purl)
	if err != nil {
		return false
	}

	switch of.Type {
	case packageurl.TypeGithub:
		return of.Namespace+"/"+of.Name == kubernetes
	case packageurl.TypeOCI:
		return slices.Contains(images, of.Qualifiers.Map()["repository_url"])
	default:
		return false
	}
}

// limits returns the ranges of each pin of c, within what its Talos supports: what
// earlier, the rules before, let it move to always, then what they do until a day.
func (c *cluster) limits(earlier *policy.Policy) ([]limit, error) {
	var limits []limit

	for i := range c.pins {
		pin := &c.pins[i]

		says := ranges(earlier, pin)
		for j := range says {
			allowed, err := within(says[j].allowed, pin.Version, &c.support)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", pin.File, pin.Line, err)
			}

			limits = append(limits, limit{*pin, allowed, says[j].until})
		}
	}

	return limits, nil
}

// ranges returns the ranges earlier states for pin that count: the last that always holds,
// empty when there is none, then each after it that holds until a day.
func ranges(earlier *policy.Policy, pin *marker.Pin) []limit {
	says := []limit{{}}

	for i := range earlier.PackageRules {
		rule := earlier.PackageRules[i : i+1]

		one := policy.Policy{PackageRules: rule}
		if allowed := one.For(pin).AllowedVersions; allowed == "" {
			continue
		} else if len(rule[0].MatchJsonata) > 0 {
			says = append(says, limit{allowed: allowed, until: rule[0].MatchJsonata[0]})
		} else {
			says = []limit{{allowed: allowed}}
		}
	}

	return says
}

// minor matches the minor release of a version.
var minor = regexp.MustCompile(`^v?(\d+\.\d+)\.\d+`)

// within returns the range of the versions that allowed has and support does too, where
// allowed is empty for the patches of version alone. It is written as both the rules'
// readers read one: a space for and, || for or.
func within(allowed, version string, support *Support) (string, error) {
	supported := ">=" + support.Oldest + " <" + support.Bound

	switch allowed {
	case "*":
		return supported, nil
	case "":
		of := minor.FindStringSubmatch(version)
		if of == nil {
			return "", fmt.Errorf("the pinned version %q of Kubernetes names no release", version)
		}

		allowed = "~" + of[1]
	}

	var either []string

	for one := range strings.SplitSeq(allowed, "||") {
		one = strings.Join(strings.Fields(strings.ReplaceAll(one, ",", " ")), " ")
		either = append(either, one+" "+supported)
	}

	return strings.Join(either, " || "), nil
}

// rules returns the text of the rules that give limits to the pins of c, whose files the
// pattern files matches: one for each range, those that always hold first, since a later
// one counts while it holds.
func (c *cluster) rules(files string, limits []limit) string {
	type kind struct{ until, allowed string }

	of := map[kind][]string{}

	var kinds []kind

	for i := range limits {
		k := kind{limits[i].until, limits[i].allowed}
		if of[k] == nil {
			kinds = append(kinds, k)
		}

		// The marker's text is what a reader finds in the file.
		of[k] = append(of[k], limits[i].pin.Written)
	}

	slices.SortStableFunc(kinds, func(a, b kind) int {
		switch {
		case (a.until == "") == (b.until == ""):
			return 0
		case a.until == "":
			return -1
		default:
			return 1
		}
	})

	var b strings.Builder

	for _, k := range kinds {
		names := of[k]
		slices.Sort(names)

		fmt.Fprintf(&b, "- description: Talos %s supports Kubernetes from %s to below %s; "+
			"a newer one waits for a newer Talos.\n", strings.Join(c.releases, " and "),
			c.support.Oldest, c.support.Bound)
		fmt.Fprintf(&b, "  matchFileNames:\n  - %s\n  matchDepNames:\n", strconv.Quote(files))

		for _, name := range slices.Compact(names) {
			fmt.Fprintf(&b, "  - %s\n", strconv.Quote(name))
		}

		if k.until != "" {
			fmt.Fprintf(&b, "  matchJsonata:\n  - %s\n", strconv.Quote(k.until))
		}

		fmt.Fprintf(&b, "  allowedVersions: %s\n", strconv.Quote(k.allowed))
	}

	return b.String()
}

// holds returns why contents, the update policy, does not give each of capped its range,
// or nil: the last rule about a pin that states a range is the one that counts.
func holds(contents string, capped []limit) error {
	rules, err := policy.Read(contents)
	if err != nil {
		return fmt.Errorf("%s: %w", policy.File, err)
	}

	var errs []error

	for i := range capped {
		of := &capped[i]

		said := ranges(rules, &of.pin)
		if among(said, of) && allAmong(said, &of.pin, capped) {
			continue
		}

		errs = append(errs, fmt.Errorf("%s:%d: a rule after the region %s of %s lets %s move to "+
			"other versions than its Talos supports: move that rule before the region, or let one "+
			"cluster alone name the file", of.pin.File, of.pin.Line, Region, policy.File,
			of.pin.Written))
	}

	return errors.Join(errs...)
}

// among reports whether one of said has the range of l, until the same day.
func among(said []limit, l *limit) bool {
	for i := range said {
		if said[i].allowed == l.allowed && said[i].until == l.until {
			return true
		}
	}

	return false
}

// allAmong reports whether capped gives pin every range of said.
func allAmong(said []limit, pin *marker.Pin, capped []limit) bool {
	var given []limit

	for i := range capped {
		if capped[i].pin == *pin {
			given = append(given, capped[i])
		}
	}

	for i := range said {
		if !among(given, &said[i]) {
			return false
		}
	}

	return true
}
