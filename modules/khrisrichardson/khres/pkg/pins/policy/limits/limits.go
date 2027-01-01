// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package limits writes rules into a workspace's update policy that keep pins within a
// range that something other than a person sets.
//
// The rules stand in a region of the policy, after the ones people write, since a later
// rule's range replaces an earlier one's. So each states what the earlier ones allow too,
// and only ever narrows it.
//
// No two regions of one policy may limit the same pin: each would state the range the other
// has written, and so hold it to that range after the other's own has moved.
package limits

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// CommentPrefix starts the comments that mark a region.
const CommentPrefix = "#"

// Region is the part of the update policy that holds the rules of one generator.
type Region struct {
	// Name is the generator's, as talos-transform/kubernetes-versions.
	Name string
	// Beyond says which versions no later rule may let a pin move to, and Remedy what else
	// than moving that rule undoes it. Both are for the error that names one.
	Beyond, Remedy string
}

// A Limit is a pin and the range a rule gives it.
type Limit struct {
	Pin     marker.Pin
	Allowed string
	// Until is the day the rule holds until, as the policy's matchJsonata, or empty for one
	// that always holds.
	Until string
}

// A Group is limits that have one reason.
type Group struct {
	// Description says why, as that of each rule.
	Description string
	// Files is the pattern of the files that the pins are in.
	Files  string
	Limits []Limit
}

// Write returns the edit that gives the update policy of source the rules of what groups
// returns, given the rules before the region. A nil groups is of nothing to limit, for
// which the policy need not have the region.
//
// It fails when a rule after the region gives one of the pins another range. One of a later
// region may narrow the range further.
func (r *Region) Write(
	ctx context.Context, source tree.Tree, groups func(earlier *policy.Policy) ([]Group, error),
) (tree.Edits, error) {
	was, err := stated(ctx, source)
	if err != nil {
		return nil, err
	}

	before, after, ok := r.around(was)
	if !ok {
		if groups == nil {
			return nil, nil
		}

		return nil, fmt.Errorf("%s has no region for the rules: add the lines %q and %q, as they "+
			"are, after the last of its packageRules", policy.File, strings.TrimSpace(r.begin()),
			strings.TrimSpace(r.end()))
	}

	var all []Group

	if groups != nil {
		earlier, err := policy.Read(before)
		if err != nil {
			return nil, fmt.Errorf("%s, before the region %s: %w", policy.File, r.Name, err)
		}

		if all, err = groups(earlier); err != nil {
			return nil, err
		}
	}

	var b strings.Builder

	b.WriteString(before + r.begin())

	for i := range all {
		b.WriteString(all[i].rules())
	}

	b.WriteString(r.end() + after)

	is := b.String()

	if err := r.holds(is, all); err != nil {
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

// begin and end return the lines that mark the region.
func (r *Region) begin() string { return CommentPrefix + " BEGIN " + r.Name + "\n" }
func (r *Region) end() string   { return CommentPrefix + " END " + r.Name + "\n" }

// around returns what contents hold before and after the region, and false without one.
func (r *Region) around(contents string) (before, after string, ok bool) {
	before, rest, opens := strings.Cut(contents, r.begin())
	_, after, closes := strings.Cut(rest, r.end())

	return before, after, opens && closes
}

// Narrow returns the limits of pin within supported, a range such as ">=1.31.0 <1.37.0":
// what earlier, the rules before, let it move to always, then what they do until a day. A
// pin they let move to patches only goes on doing so, and one they hold to a range stays in
// it, until the day that range holds until when its rule states one.
func Narrow(earlier *policy.Policy, pin *marker.Pin, supported string) ([]Limit, error) {
	says := ranges(earlier, pin)

	for i := range says {
		allowed, err := within(says[i].Allowed, pin.Version, supported)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", pin.File, pin.Line, err)
		}

		says[i].Allowed = allowed
	}

	return says, nil
}

// ranges returns the ranges earlier states for pin that count: the last that always holds,
// empty when there is none, then each after it that holds until a day.
func ranges(earlier *policy.Policy, pin *marker.Pin) []Limit {
	says := []Limit{{Pin: *pin}}

	for i := range earlier.PackageRules {
		rule := earlier.PackageRules[i : i+1]

		one := policy.Policy{PackageRules: rule}
		if allowed := one.For(pin).AllowedVersions; allowed == "" {
			continue
		} else if len(rule[0].MatchJsonata) > 0 {
			says = append(says, Limit{Pin: *pin, Allowed: allowed, Until: rule[0].MatchJsonata[0]})
		} else {
			says = []Limit{{Pin: *pin, Allowed: allowed}}
		}
	}

	return says
}

// either stands between two ranges of which one is enough.
const either = " || "

// minor matches the minor release of a version.
var minor = regexp.MustCompile(`^v?(\d+\.\d+)\.\d+`)

// within returns the range of the versions that allowed has and supported does too, where
// allowed is empty for the patches of version alone. It is written as both the rules'
// readers read one: a space for and, || for or.
func within(allowed, version, supported string) (string, error) {
	switch allowed {
	case "*":
		return supported, nil
	case "":
		of := minor.FindStringSubmatch(version)
		if of == nil {
			return "", fmt.Errorf("the pinned version %q names no release", version)
		}

		allowed = "~" + of[1]
	}

	var sides []string

	for one := range strings.SplitSeq(allowed, "||") {
		one = strings.Join(strings.Fields(strings.ReplaceAll(one, ",", " ")), " ")
		sides = append(sides, one+" "+supported)
	}

	return strings.Join(sides, either), nil
}

// rules returns the text of the rules that give the limits of g: one for each range, those
// that always hold first, since a later one counts while it holds.
func (g *Group) rules() string {
	type kind struct{ until, allowed string }

	of := map[kind][]string{}

	var kinds []kind

	for i := range g.Limits {
		k := kind{g.Limits[i].Until, g.Limits[i].Allowed}
		if of[k] == nil {
			kinds = append(kinds, k)
		}

		// The marker's text is what a reader finds in the file.
		of[k] = append(of[k], g.Limits[i].Pin.Written)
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

		fmt.Fprintf(&b, "- description: %s\n", text(g.Description))
		fmt.Fprintf(&b, "  matchFileNames:\n  - %s\n  matchDepNames:\n", strconv.Quote(g.Files))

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

// text returns s as YAML has it in one line: as it is where that reads back as s, and
// quoted where it doesn't, as with a colon before a space.
func text(s string) string {
	var one struct {
		Is string `yaml:"is"`
	}

	if err := yaml.Unmarshal([]byte("is: "+s), &one); err == nil && one.Is == s {
		return s
	}

	return strconv.Quote(s)
}

// holds returns why contents, the update policy, does not give each pin of groups its
// ranges, or nil: the last rule about a pin that states a range is the one that counts.
func (r *Region) holds(contents string, groups []Group) error {
	rules, err := policy.Read(contents)
	if err != nil {
		return fmt.Errorf("%s: %w", policy.File, err)
	}

	var (
		limits []Limit
		errs   []error
	)

	for i := range groups {
		limits = append(limits, groups[i].Limits...)
	}

	for i := range limits {
		of := &limits[i]

		said := ranges(rules, &of.Pin)
		if kept(said, of) && allKept(said, limits) {
			continue
		}

		errs = append(errs, fmt.Errorf("%s:%d: a rule after the region %s of %s lets %s move to %s: "+
			"move that rule before the region, or %s", of.Pin.File, of.Pin.Line, r.Name, policy.File,
			of.Pin.Written, r.Beyond, r.Remedy))
	}

	return errors.Join(errs...)
}

// kept reports whether one of said, the ranges of a pin, is that of l or narrows it.
func kept(said []Limit, l *Limit) bool {
	return slices.ContainsFunc(said, func(s Limit) bool { return s.narrows(l) })
}

// allKept reports whether each of said is the range of one of limits or narrows it.
func allKept(said, limits []Limit) bool {
	for i := range said {
		if !slices.ContainsFunc(limits, func(l Limit) bool { return said[i].narrows(&l) }) {
			return false
		}
	}

	return true
}

// narrows reports whether l has the pin, the day and the range of other, or that range and
// more to hold it, as within writes what a later region adds.
func (l *Limit) narrows(other *Limit) bool {
	if l.Pin != other.Pin || l.Until != other.Until {
		return false
	}

	of, by := strings.Split(other.Allowed, either), strings.Split(l.Allowed, either)

	return slices.EqualFunc(of, by, func(was, is string) bool {
		return is == was || strings.HasPrefix(is, was+" ")
	})
}
