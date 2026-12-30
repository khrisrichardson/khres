// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package bounds keeps the Kubernetes a cluster pins within what its Talos supports, by
// rules of the update policy.
//
// A Talos release supports a range of Kubernetes versions, and says so itself. It reads the
// Talos releases that a cluster's files pin, and limits writes the rules.
package bounds

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/pattern"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy/limits"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"
)

const (
	// Region names the region of the update policy that holds the rules.
	Region = "talos-transform/kubernetes-versions"
	// CommentPrefix starts the comments that mark the region.
	CommentPrefix = limits.CommentPrefix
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
	region := limits.Region{
		Name: Region, Beyond: "other versions than its Talos supports",
		Remedy: "let one cluster alone name the file",
	}

	if len(clusters) == 0 {
		return region.Write(ctx, source, nil)
	}

	return region.Write(ctx, source, func(earlier *policy.Policy) ([]limits.Group, error) {
		return groups(ctx, source, earlier, clusters, ask)
	})
}

// groups returns the limits of the Kubernetes pins of each of clusters, given the rules
// earlier.
func groups(
	ctx context.Context, source tree.Tree, earlier *policy.Policy, clusters []string, ask Ask,
) ([]limits.Group, error) {
	talos, err := releases.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	pins, err := khrespins.Markers(ctx, source)
	if err != nil {
		return nil, err
	}

	var (
		all  []limits.Group
		errs []error
	)

	for _, files := range clusters {
		c, err := clusterOf(ctx, files, talos, pins, ask)
		if err == nil {
			var one limits.Group

			one, err = c.group(files, earlier)
			all = append(all, one)
		}

		if err != nil {
			errs = append(errs, fmt.Errorf("the cluster of %s: %w", files, err))
		}
	}

	return all, errors.Join(errs...)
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

// group returns the limits of the pins of c, whose files the pattern files matches, within
// what its Talos supports and what earlier, the rules before, let each move to.
func (c *cluster) group(files string, earlier *policy.Policy) (limits.Group, error) {
	g := limits.Group{
		Description: fmt.Sprintf("Talos %s supports Kubernetes from %s to below %s; "+
			"a newer one waits for a newer Talos.", strings.Join(c.releases, " and "),
			c.support.Oldest, c.support.Bound),
		Files: files,
	}

	for i := range c.pins {
		of, err := limits.Narrow(earlier, &c.pins[i],
			">="+c.support.Oldest+" <"+c.support.Bound)
		if err != nil {
			return limits.Group{}, err
		}

		g.Limits = append(g.Limits, of...)
	}

	return g, nil
}
