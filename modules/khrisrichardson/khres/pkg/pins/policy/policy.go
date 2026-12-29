// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package policy reads which releases a workspace lets each of its pins move to,
// and how long one waits.
//
// The rules have Renovate's names and meanings, those of the options in packageRules
// that a pin lookup here follows, so a kind of pin Renovate takes over keeps its rules.
//
// It is a strict subset. A rule names its pins by name or by a pattern with * and **,
// and states a range, whether pre-releases count, an age in whole days and whether its
// pins wait for someone's approval. Read refuses any other option, a name or range that
// is a regular expression, a name that starts with ! to leave pins out, an age in
// another unit, and a rule without a description, since what is passed over would look
// as if it held.
//
// It also names the workspace's private Go modules, in Renovate's env option, since
// what looks a pin up must not ask a public host about one.
package policy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/module"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/pattern"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// File is a workspace's update policy, from its root.
const File = "update-policy.yaml"

// Policy is a workspace's rules for its pins. A later rule overrides an earlier one
// that matches the same pin, option by option.
type Policy struct {
	Env          Env    `yaml:"env"`
	PackageRules []Rule `yaml:"packageRules"`
}

// Env are the variables that a lookup runs with.
type Env struct {
	// GoPrivate names the workspace's private Go modules, as GOPRIVATE does for the go
	// command: patterns of the start of a module path, separated by commas.
	GoPrivate string `yaml:"GOPRIVATE"`
}

// GoPrivate is the go command's variable for its private modules. With it set, Go reads
// one from its own host, and never asks a module proxy or a checksum database about it.
const GoPrivate = "GOPRIVATE"

// Private reports whether the Go module of that path is a private one, as the go command
// reads GoPrivate. No public host is to be asked about it.
func (p *Policy) Private(modulePath string) bool {
	return module.MatchPrefixPatterns(p.Env.GoPrivate, modulePath)
}

// Rule is what the pins it matches may move to. It matches a pin that every matcher
// it states does.
type Rule struct {
	// Description says why the rule is there. Every rule has one.
	Description string `yaml:"description"`
	// MatchDepNames are the pins' packages, each a purl as a pin's marker writes it, or
	// a pattern of them: * stands for any part of one path element, and ** for any
	// number of elements.
	MatchDepNames []string `yaml:"matchDepNames"`
	// MatchFileNames are the files the pins are in, from the workspace's root, or
	// patterns of them. They tell apart two pins of one package.
	MatchFileNames []string `yaml:"matchFileNames"`
	// AllowedVersions is the range of versions a pin may move to, such as "< 2.0.0", or
	// "*" for any newer one.
	AllowedVersions string `yaml:"allowedVersions"`
	// IgnoreUnstable is false for pins that may move to a pre-release.
	IgnoreUnstable *bool `yaml:"ignoreUnstable"`
	// MinimumReleaseAge is how long a release waits before a pin moves to it, in whole
	// days, such as "7 days".
	MinimumReleaseAge string `yaml:"minimumReleaseAge"`
	// DependencyDashboardApproval is true for pins that are looked up and move only when
	// someone moves them, by hand or by a step of the workspace's own. A fix for a
	// vulnerability waits as any other release does.
	DependencyDashboardApproval *bool `yaml:"dependencyDashboardApproval"`
}

// Update is what the rules say of one pin.
type Update struct {
	// AllowedVersions is the range of versions it may move to, empty when no rule
	// states one.
	AllowedVersions string
	// Description is that of the rule that states AllowedVersions.
	Description string
	// PreReleases is true when it may move to a pre-release.
	PreReleases bool
	// ReleaseAgeDays is how many days a release waits, nil when no rule states it.
	ReleaseAgeDays *int
	// Approval is the description of the rule that has it wait for approval, empty when
	// it waits for none.
	Approval string
}

// Stated returns the policy source states, an empty one when it has no File.
func Stated(ctx context.Context, source tree.Tree) (*Policy, error) {
	if ok, err := source.Exists(ctx, File); err != nil || !ok {
		return &Policy{}, err
	}

	contents, err := source.Contents(ctx, File)
	if err != nil {
		return nil, err
	}

	p, err := Read(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}

	return p, nil
}

// Read returns the policy contents state. It fails on an option that is not a Rule's,
// and on a rule that matches or states nothing.
func Read(contents string) (*Policy, error) {
	strict := yaml.NewDecoder(strings.NewReader(contents))
	strict.KnownFields(true)

	var p Policy
	if err := strict.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read the update policy: %w", err)
	}

	if err := strict.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return nil, errors.New("read the update policy: want one YAML document")
	}

	var errs []error

	if err := checkPrivate(p.Env.GoPrivate); err != nil {
		errs = append(errs, fmt.Errorf("env: %s: %w", GoPrivate, err))
	}

	for i := range p.PackageRules {
		if err := p.PackageRules[i].check(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.name(i), err))
		}
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return &p, nil
}

// For returns what p says of the pin.
func (p *Policy) For(pin *marker.Pin) Update {
	var u Update

	for i := range p.PackageRules {
		r := &p.PackageRules[i]
		if !r.matches(pin) {
			continue
		}

		if r.AllowedVersions != "" {
			u.AllowedVersions, u.Description = r.AllowedVersions, r.Description
		}

		if r.IgnoreUnstable != nil {
			u.PreReleases = !*r.IgnoreUnstable
		}

		if r.DependencyDashboardApproval != nil {
			u.Approval = ""
			if *r.DependencyDashboardApproval {
				u.Approval = r.Description
			}
		}

		// Read refused an age days cannot read, but for none.
		if n, err := days(r.MinimumReleaseAge); err == nil {
			u.ReleaseAgeDays = &n
		}
	}

	return u
}

// Unmatched returns an error that names each rule of p, and each name in one, that
// matches none of pins, or nil. A misspelled name would otherwise leave its pins to
// another rule, or to none, unseen.
func (p *Policy) Unmatched(pins []marker.Pin) error {
	return p.namesNone(pins, func(*Rule) bool { return true })
}

// UnmatchedMoves returns what Unmatched does of the rules that say which releases a pin
// moves to, and leaves out one that only says whether it waits for approval.
func (p *Policy) UnmatchedMoves(pins []marker.Pin) error {
	return p.namesNone(pins, (*Rule).moves)
}

// namesNone returns what Unmatched does of the rules that about picks.
func (p *Policy) namesNone(pins []marker.Pin, about func(r *Rule) bool) error {
	var errs []error

	for i := range p.PackageRules {
		r := &p.PackageRules[i]
		if !about(r) {
			continue
		}

		before := len(errs)

		for _, name := range r.MatchDepNames {
			names := func(pin marker.Pin) bool { return matchPackage(name, pin.Purl) }
			if !slices.ContainsFunc(pins, names) {
				errs = append(errs, fmt.Errorf("%s: %q names no pin's package", p.name(i), name))
			}
		}

		for _, name := range r.MatchFileNames {
			names := func(pin marker.Pin) bool { return match(name, pin.File) }
			if !slices.ContainsFunc(pins, names) {
				errs = append(errs, fmt.Errorf("%s: %q names no file with a pin", p.name(i), name))
			}
		}

		matched := slices.ContainsFunc(pins, func(pin marker.Pin) bool { return r.matches(&pin) })
		if !matched && len(errs) == before {
			errs = append(errs, fmt.Errorf("%s: no pin of those packages is in those files", p.name(i)))
		}
	}

	return errors.Join(errs...)
}

// name returns what an error calls the rule at i, by its place in the list.
func (p *Policy) name(i int) string {
	return fmt.Sprintf("packageRules[%d] (%s)", i, p.PackageRules[i].Description)
}

// matches reports whether r is about the pin.
func (r *Rule) matches(pin *marker.Pin) bool {
	among := func(names []string, value string, is func(name, value string) bool) bool {
		return len(names) == 0 ||
			slices.ContainsFunc(names, func(name string) bool { return is(name, value) })
	}

	return among(r.MatchDepNames, pin.Purl, matchPackage) &&
		among(r.MatchFileNames, pin.File, match)
}

// moves reports whether r says which releases a pin moves to, or when.
func (r *Rule) moves() bool {
	return r.AllowedVersions != "" || r.IgnoreUnstable != nil || r.MinimumReleaseAge != ""
}

// check returns why r is not one a lookup can follow, or nil.
func (r *Rule) check() error {
	if strings.TrimSpace(r.Description) == "" {
		return errors.New("it has no description; say why it is there")
	}

	if len(r.MatchDepNames)+len(r.MatchFileNames) == 0 {
		return errors.New("it matches every pin; state matchDepNames or matchFileNames")
	}

	if !r.moves() && r.DependencyDashboardApproval == nil {
		return errors.New("it states nothing; state allowedVersions, ignoreUnstable, " +
			"minimumReleaseAge or dependencyDashboardApproval")
	}

	for _, name := range slices.Concat(r.MatchDepNames, r.MatchFileNames) {
		if err := checkName(name); err != nil {
			return err
		}
	}

	if isExpression(r.AllowedVersions) {
		return fmt.Errorf("allowedVersions %q is a regular expression; state a range",
			r.AllowedVersions)
	}

	if r.MinimumReleaseAge != "" {
		_, err := days(r.MinimumReleaseAge)

		return err
	}

	return nil
}

// checkPrivate returns why a pattern of patterns, a value of GOPRIVATE, can match no
// module path, or nil. Go passes over such a one, and the path it is for goes to public
// hosts with nothing said.
func checkPrivate(patterns string) error {
	if patterns == "" {
		return nil
	}

	for of := range strings.SplitSeq(patterns, ",") {
		if of == "" || strings.HasPrefix(of, "/") || strings.ContainsAny(of, " \t\r\n:@") {
			return fmt.Errorf("%q does not start a module path; state one as example.com/team", of)
		}

		if _, err := path.Match(of, ""); err != nil {
			return fmt.Errorf("%q is a pattern that cannot be read", of)
		}
	}

	return nil
}

// checkName returns why name, a matcher's, cannot be matched, or nil. Renovate's
// regular expressions and exclusions are not followed here.
func checkName(name string) error {
	if name == "" || isExpression(name) || strings.HasPrefix(name, "!") {
		return fmt.Errorf("%q is neither a name nor a pattern with * and **", name)
	}

	if _, ok := compile(name); !ok {
		return fmt.Errorf("%q is a pattern that cannot be read", name)
	}

	return nil
}

// isExpression reports whether value is a regular expression as Renovate writes one,
// between slashes, or the exclusion of one.
func isExpression(value string) bool {
	return strings.HasPrefix(strings.TrimPrefix(value, "!"), "/")
}

// matchPackage reports whether name, a purl or a pattern of them, is about purl, a
// pin's canonical one. As a marker, name may be escaped or not.
func matchPackage(name, purl string) bool {
	if canonical, err := marker.Canonical(name); err == nil && canonical == purl {
		return true
	}

	readable, err := marker.Readable(purl)

	return err == nil && match(name, readable)
}

// match reports whether value is name, or matches it as a pattern.
func match(name, value string) bool {
	compiled, ok := compile(name)

	return ok && compiled.Matches(value)
}

// compile returns the pattern name is, of a whole path. Git would match one without a
// slash with a path's last element, and Renovate does not.
func compile(name string) (pattern.Pattern, bool) {
	return pattern.Compile("/" + name)
}

// wholeDays matches a number of days as Renovate writes one.
var wholeDays = regexp.MustCompile(`^(\d+) days?$`)

// days returns how many days age says.
func days(age string) (int, error) {
	m := wholeDays.FindStringSubmatch(age)
	if m == nil {
		return 0, fmt.Errorf("minimumReleaseAge %q is not a whole number of days, as \"3 days\"", age)
	}

	return strconv.Atoi(m[1])
}
