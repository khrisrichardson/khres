// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package policy reads which releases a workspace lets each of its pins move to,
// and how long one waits.
//
// The rules have Renovate's names and meanings, those of the options in packageRules
// that a pin lookup here follows, so a kind of pin Renovate takes over keeps its rules.
//
// It is a strict subset. A rule names its pins by name or by a pattern with * and **,
// and states a range, whether pre-releases count, an age in whole days, whether a release
// needs a date to have that age, whether its pins wait for someone's approval or are left
// to something else, and the group they move with. It may state the day it holds until.
// Beside the rules, the policy may state the age of every release that no rule states one
// for. Read refuses any other option, a name or range that is a regular expression, a name
// that starts with ! to leave pins out, an age in another unit, any condition but a day, and
// a rule without a description, since what is passed over would look as if it held.
//
// A Policy has every rule, one whose day has passed too, so what is written from it does
// not change by itself. What looks for a newer version asks On for the rules of its day.
//
// It also names the workspace's private Go modules, in Renovate's env option, since
// what looks a pin up must not ask a public host about one, and there too the module proxies
// and the checksum database that Go asks in place of the public ones. A rule names the
// registry that npm's packages, crates or Wolfi's packages are read from in place of the
// public one, by its registryUrls. And the policy names the mirrors of a public registry
// that a pin or a lock may name, in its registryAliases, since a public host may be asked
// about what is there.
package policy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/module"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/pattern"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
)

// File is a workspace's update policy, from its root.
const File = "update-policy.yaml"

// What a rule's MinimumReleaseAgeBehaviour may be, in Renovate's words.
const (
	DateOptional = "timestamp-optional"
	DateRequired = "timestamp-required"
)

// Policy is a workspace's rules for its pins. A later rule overrides an earlier one
// that matches the same pin, option by option.
type Policy struct {
	Env Env `yaml:"env"`
	// RegistryAliases has, by the place of a mirror, a host or a path under one, the
	// registry it mirrors, one of registry.Hosts. Mirrored reads it. Unlike the rules, it says
	// nothing to Renovate here: Renovate's option of this name means the same, for a
	// pull-through cache, but Renovate doesn't follow it for these packages.
	RegistryAliases map[string]string `yaml:"registryAliases"`
	// MinimumReleaseAge is how long a release waits before anything of the workspace moves
	// to it, in whole days, such as "7 days", where no rule states another age. ReleaseAgeDays
	// reads it.
	MinimumReleaseAge string `yaml:"minimumReleaseAge"`
	PackageRules      []Rule `yaml:"packageRules"`
}

// Mirrored reports whether address, a URL, is at a mirror of the registry whose hosts are
// public: at the place of one, or under it, by whole path elements. One with a ${variable},
// as npm's settings may have, is at none.
func (p *Policy) Mirrored(address string, public ...string) bool {
	for place, of := range p.RegistryAliases {
		if slices.Contains(public, of) && IsAt(address, strings.TrimSuffix(place, "/")) {
			return true
		}
	}

	return false
}

// IsAt reports whether address, a URL, is at place, a host or a path under one, or under it,
// by whole path elements.
func IsAt(address, place string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || strings.Contains(address, "${") {
		return false
	}

	host := strings.ToLower(u.Host)
	host = strings.TrimSuffix(host, map[string]string{"https": ":443", "http": ":80"}[u.Scheme])

	return strings.HasPrefix(host+strings.TrimSuffix(path.Clean("/"+u.Path), "/")+"/", place+"/")
}

// Public returns pins with the Purl of each that names a mirror of the public registry of its
// type made that of the public package, so that it is looked up as that. Written stays, and
// so does every other pin.
func (p *Policy) Public(pins []marker.Pin) []marker.Pin {
	for i := range pins {
		pins[i].Purl = marker.Public(pins[i].Purl, func(address string, public []string) bool {
			// A purl may leave out the scheme.
			if !strings.Contains(address, "://") {
				address = "https://" + address
			}

			return p.Mirrored(address, public...)
		})
	}

	return pins
}

// unstatedDays is how many days a release waits in a workspace that states no age: a
// compromised release is usually found and pulled within days.
const unstatedDays = 3

// ReleaseAgeDays returns how many days a release waits where no rule states an age: the
// workspace's own minimumReleaseAge, or 3 without one.
func (p *Policy) ReleaseAgeDays() int {
	// Read refused an age days cannot read, but for none.
	if n, err := days(p.MinimumReleaseAge); err == nil {
		return n
	}

	return unstatedDays
}

// Env are the variables that a lookup runs with.
type Env struct {
	// GoPrivate names the workspace's private Go modules, as GOPRIVATE does for the go
	// command: patterns of the start of a module path, separated by commas.
	GoPrivate string `yaml:"GOPRIVATE"`
	// GoProxy says where Go modules are read, as GOPROXY does for the go command:
	// ModuleProxies reads it. Without it they are read as Go does by default, from the public
	// module proxy.
	GoProxy string `yaml:"GOPROXY"`
	// GoSumDB is the checksum database that a module go.sum does not have yet is checked by, as
	// GOSUMDB names it for the go command, and "off" for none.
	GoSumDB string `yaml:"GOSUMDB"`
}

// GoPrivate is the go command's variable for its private modules. With it set, Go reads
// one from its own host, and never asks a module proxy or a checksum database about it.
const GoPrivate = "GOPRIVATE"

// Private reports whether the Go module of that path is a private one, as the go command
// reads GoPrivate. No public host is to be asked about it.
func (p *Policy) Private(modulePath string) bool {
	return module.MatchPrefixPatterns(p.Env.GoPrivate, modulePath)
}

// PrivatePackage reports whether purl is that of a Go module that Private reports. A purl
// has a module's path in lower case, so the case of neither counts here: a module whose
// path differs from a private one's in case alone is not asked about either.
func (p *Policy) PrivatePackage(purl string) bool {
	modulePath, ok := strings.CutPrefix(purl, "pkg:golang/")
	if !ok {
		return false
	}

	modulePath, _ = cut(modulePath)

	return module.MatchPrefixPatterns(strings.ToLower(p.Env.GoPrivate), strings.ToLower(modulePath))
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
	// MatchDatasources are the kinds of registry that the pins' packages are of, by
	// Renovate's names: npm, crate or apk. Several kinds may have one name, as those of two
	// distributions whose packages are in one format, and MatchDepNames tells them apart.
	MatchDatasources []string `yaml:"matchDatasources"`
	// MatchJsonata is the day the rule holds until, in UTC, as the one condition
	// $now() < '2027-06-01'. That day it no longer holds. Renovate reads JSONata, where
	// $now() is the time of the run.
	MatchJsonata []string `yaml:"matchJsonata"`
	// AllowedVersions is the range of versions a pin may move to, such as "< 2.0.0", or
	// "*" for any newer one.
	AllowedVersions string `yaml:"allowedVersions"`
	// IgnoreUnstable is false for pins that may move to a pre-release.
	IgnoreUnstable *bool `yaml:"ignoreUnstable"`
	// MinimumReleaseAge is how long a release waits before a pin moves to it, in whole
	// days, such as "7 days".
	MinimumReleaseAge string `yaml:"minimumReleaseAge"`
	// MinimumReleaseAgeBehaviour is timestamp-optional for pins that may move to a release
	// whose source gives no date, as a Git branch does not, and timestamp-required for ones
	// that wait then, as every pin does that no rule says it of.
	MinimumReleaseAgeBehaviour string `yaml:"minimumReleaseAgeBehaviour"`
	// DependencyDashboardApproval is true for pins that are looked up and move only when
	// someone moves them, by hand or by a step of the workspace's own. A fix for a
	// vulnerability waits as any other release does.
	DependencyDashboardApproval *bool `yaml:"dependencyDashboardApproval"`
	// Enabled is false for pins that something else moves. No registry is asked about one,
	// and it stays where it is whatever is offered for it. A known vulnerability of one is
	// still found.
	Enabled *bool `yaml:"enabled"`
	// GroupName names the group its pins move with: each of them, or none. Renovate puts
	// the updates of a group in one pull request, and a pin that cannot move holds none of
	// the others there.
	// The name null takes a pin out of the group an earlier rule put it in.
	GroupName yaml.Node `yaml:"groupName"`
	// RegistryURLs is the one address that the packages of the rule's one datasource are read
	// from, in the form Renovate has for it, and no public registry is then asked about one.
	// RegistryFor reads it.
	RegistryURLs []string `yaml:"registryUrls"`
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
	// Undated is true when it may move to a release whose source gives no date.
	Undated bool
	// Approval is the description of the rule that has it wait for approval, empty when
	// it waits for none.
	Approval string
	// Disabled is the description of the rule that leaves it to something else, empty when
	// it is looked up as any other.
	Disabled string
	// Group names the pins it moves with, empty when it moves alone.
	Group string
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
// on a rule that matches or states nothing, and when a registry that a package registers is
// refused.
func Read(contents string) (*Policy, error) {
	if err := registry.Invalid(); err != nil {
		return nil, fmt.Errorf("read the update policy: %w", err)
	}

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

	errs = append(errs, p.Env.checkModules()...)
	errs = append(errs, checkMirrors(p.RegistryAliases)...)

	if p.MinimumReleaseAge != "" {
		if _, err := days(p.MinimumReleaseAge); err != nil {
			errs = append(errs, err)
		}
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

	of := &p.Public([]marker.Pin{*pin})[0]

	for i := range p.PackageRules {
		r := &p.PackageRules[i]
		if !r.matches(of) {
			continue
		}

		if r.AllowedVersions != "" {
			u.AllowedVersions, u.Description = r.AllowedVersions, r.Description
		}

		if r.IgnoreUnstable != nil {
			u.PreReleases = !*r.IgnoreUnstable
		}

		if r.MinimumReleaseAgeBehaviour != "" {
			u.Undated = r.MinimumReleaseAgeBehaviour == DateOptional
		}

		if r.DependencyDashboardApproval != nil {
			u.Approval = ""
			if *r.DependencyDashboardApproval {
				u.Approval = r.Description
			}
		}

		if r.Enabled != nil {
			u.Disabled = ""
			if !*r.Enabled {
				u.Disabled = r.Description
			}
		}

		if name, ok := r.group(); ok {
			u.Group = name
		}

		// Read refused an age days cannot read, but for none.
		if n, err := days(r.MinimumReleaseAge); err == nil {
			u.ReleaseAgeDays = &n
		}
	}

	return u
}

// Groups returns the names of the groups that p's rules put pins in, sorted.
func (p *Policy) Groups() []string {
	var names []string

	for i := range p.PackageRules {
		if name, _ := p.PackageRules[i].group(); name != "" {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return slices.Compact(names)
}

// On returns p with only the rules that hold at now: those that state no day, and those
// whose day is still to come.
func (p *Policy) On(now time.Time) *Policy {
	on := *p
	on.PackageRules = slices.DeleteFunc(slices.Clone(p.PackageRules), func(r Rule) bool {
		return r.passed(now)
	})

	return &on
}

// Passed returns the rules of p whose day has passed at now, each by its place and
// description, with the day.
func (p *Policy) Passed(now time.Time) []string {
	var passed []string

	for i := range p.PackageRules {
		if r := &p.PackageRules[i]; r.passed(now) {
			until, _ := r.until()
			passed = append(passed, p.name(i)+" held until "+until.Format(time.DateOnly))
		}
	}

	return passed
}

// Unmatched returns an error that names each rule of p, and each name in one, that
// matches none of pins, or nil. A misspelled name would otherwise leave its pins to
// another rule, or to none, unseen.
func (p *Policy) Unmatched(pins []marker.Pin) error {
	return p.namesNone(pins, func(*Rule) bool { return true })
}

// UnmatchedMoves returns what Unmatched does of the rules that say which releases a pin
// moves to, and leaves out one that only says whether it waits for approval, whether
// something else moves it, or with which others it moves.
func (p *Policy) UnmatchedMoves(pins []marker.Pin) error {
	return p.namesNone(pins, (*Rule).moves)
}

// namesNone returns what Unmatched does of the rules that about picks.
func (p *Policy) namesNone(pins []marker.Pin, about func(r *Rule) bool) error {
	var errs []error

	pins = p.Public(slices.Clone(pins))

	for i := range p.PackageRules {
		r := &p.PackageRules[i]
		if !about(r) {
			continue
		}

		before := len(errs)

		for _, name := range r.MatchDepNames {
			names := func(pin marker.Pin) bool { return matchPin(name, &pin) }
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
		// A registry named for every package of its kind holds for those that a lock has too.
		if !matched && len(errs) == before && (r.RegistryURLs == nil || r.MatchDepNames != nil) {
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
	among := func(names []string, is func(name string) bool) bool {
		return len(names) == 0 || slices.ContainsFunc(names, is)
	}

	return among(r.MatchDepNames, func(name string) bool { return matchPin(name, pin) }) &&
		among(r.MatchFileNames, func(name string) bool { return match(name, pin.File) }) &&
		among(r.MatchDatasources, func(name string) bool { return name == datasourceOf(pin.Purl) })
}

// untilDay matches the condition of a rule that holds until a day.
var untilDay = regexp.MustCompile(`^\$now\(\) < '(\d{4}-\d{2}-\d{2})'$`)

// until returns the start of the day r holds until, the zero time when it states none. It
// fails for a condition that is not untilDay's.
func (r *Rule) until() (time.Time, error) {
	if r.MatchJsonata == nil {
		return time.Time{}, nil
	}

	if len(r.MatchJsonata) == 1 {
		if day := untilDay.FindStringSubmatch(r.MatchJsonata[0]); day != nil {
			if until, err := time.Parse(time.DateOnly, day[1]); err == nil {
				return until, nil
			}
		}
	}

	return time.Time{}, fmt.Errorf("matchJsonata %q is not the one condition of a day, as "+
		"\"$now() < '2027-06-01'\"", r.MatchJsonata)
}

// passed reports whether the day r holds until has come at now.
func (r *Rule) passed(now time.Time) bool {
	// Read refused a condition until cannot read.
	until, err := r.until()

	return err == nil && !until.IsZero() && !now.Before(until)
}

// group returns the name of the group r puts its pins in, empty when it takes them out of
// one, and false when it says nothing of that, or what is no name.
func (r *Rule) group() (name string, ok bool) {
	const null, text = "!!null", "!!str"

	switch r.GroupName.ShortTag() {
	case null:
		return "", !r.GroupName.IsZero()
	case text:
		return r.GroupName.Value, strings.TrimSpace(r.GroupName.Value) != ""
	}

	return "", false
}

// moves reports whether r says which releases a pin moves to, or when.
func (r *Rule) moves() bool {
	return r.AllowedVersions != "" || r.IgnoreUnstable != nil || r.MinimumReleaseAge != "" ||
		r.MinimumReleaseAgeBehaviour != ""
}

// states reports whether r says anything of the pins it matches.
func (r *Rule) states() bool {
	return r.moves() || r.DependencyDashboardApproval != nil || r.Enabled != nil ||
		!r.GroupName.IsZero() || r.RegistryURLs != nil
}

// check returns why r is not one a lookup can follow, or nil.
func (r *Rule) check() error {
	if strings.TrimSpace(r.Description) == "" {
		return errors.New("it has no description; say why it is there")
	}

	if len(r.MatchDepNames)+len(r.MatchFileNames)+len(r.MatchDatasources) == 0 {
		return errors.New("it matches every pin; state matchDepNames, matchFileNames or " +
			"matchDatasources")
	}

	if !r.states() {
		return errors.New("it states nothing; state allowedVersions, ignoreUnstable, " +
			"minimumReleaseAge, minimumReleaseAgeBehaviour, dependencyDashboardApproval, enabled, " +
			"groupName or registryUrls")
	}

	for _, name := range slices.Concat(r.MatchDepNames, r.MatchFileNames) {
		if err := checkName(name); err != nil {
			return err
		}
	}

	if _, err := r.until(); err != nil {
		return err
	}

	if err := r.checkRegistry(); err != nil {
		return err
	}

	if isExpression(r.AllowedVersions) {
		return fmt.Errorf("allowedVersions %q is a regular expression; state a range",
			r.AllowedVersions)
	}

	if _, ok := r.group(); !ok && !r.GroupName.IsZero() {
		return errors.New("groupName is not a name, or null for none")
	}

	switch r.MinimumReleaseAgeBehaviour {
	case "", DateOptional, DateRequired:
	default:
		return fmt.Errorf("minimumReleaseAgeBehaviour %q is neither %s nor %s",
			r.MinimumReleaseAgeBehaviour, DateOptional, DateRequired)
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

// checkMirrors returns why each of aliases, a value of registryAliases, is no mirror that
// anything reads, in order.
func checkMirrors(aliases map[string]string) []error {
	var errs []error

	for _, place := range slices.Sorted(maps.Keys(aliases)) {
		host, _, _ := strings.Cut(place, "/")

		switch of := aliases[place]; {
		case host == "" || host != strings.ToLower(host) || strings.ContainsAny(place, " \t\r\n@?#*$") ||
			strings.Contains(place, "://"):
			errs = append(errs, fmt.Errorf("registryAliases: %q is no host, in lower case, or path "+
				"under one; state one as npm.example.com/mirror", place))
		case !slices.Contains(registry.Hosts(), of):
			errs = append(errs, fmt.Errorf("registryAliases: %s mirrors %q, and only a mirror of %s "+
				"is read", place, of, strings.Join(registry.Hosts(), ", ")))
		}
	}

	return errs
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

// matchPin reports whether name, a purl or a pattern of them, is about pin's package, as the
// public one that a mirror has or as the marker writes it.
func matchPin(name string, pin *marker.Pin) bool {
	if matchPackage(name, pin.Purl) {
		return true
	}

	written, err := marker.Canonical(pin.Written)

	return err == nil && matchPackage(name, written)
}

// matchPackage reports whether name, a purl or a pattern of them, is about purl, a
// pin's canonical one. As a marker, name may be escaped or not.
func matchPackage(name, purl string) bool {
	if canonical, err := marker.Canonical(name); err == nil && canonical == purl {
		return true
	}

	readable, err := marker.Readable(purl)

	return err == nil && match(folded(name, purl), readable)
}

// cut returns name, a purl or a pattern of them, up to its qualifiers and its subpath, and
// those with what starts them.
func cut(name string) (is, rest string) {
	end := strings.IndexAny(name+"?", "?#")

	return name[:end], name[end:]
}

// folded returns name, a pattern of purls, with its namespace and its name in lower case where
// a purl of purl's type has them so, such as a Go module's: "github.com/Azure/**" is about
// what a purl calls github.com/azure. Its qualifiers, such as an address, and its subpath keep
// their case.
func folded(name, purl string) string {
	kind, _, _ := strings.Cut(purl, "/")

	shown, err := marker.Canonical(kind + "/A/A")
	if err != nil {
		return name
	}

	is, rest := cut(name)
	namespace, last := path.Split(is)

	if strings.Contains(shown, "/a/") {
		namespace = strings.ToLower(namespace)
	}

	if strings.HasSuffix(shown, "/a") {
		last = strings.ToLower(last)
	}

	return namespace + last + rest
}

// match reports whether value is name, or matches it as a pattern.
func match(name, value string) bool {
	compiled, ok := compile(name)

	return ok && compiled.Matches(value)
}

// plain matches what a name holds that only Git gives a meaning, or an escaped character.
var plain = regexp.MustCompile(`\\.|[][?]`)

// compile returns the pattern name is, of a whole path. Git would match one without a
// slash with a path's last element, and Renovate does not. Only a star stands for other
// characters, so a file such as app/[slug]/pins.yaml is named as it is.
func compile(name string) (pattern.Pattern, bool) {
	return pattern.Compile("/" + plain.ReplaceAllStringFunc(name, func(of string) string {
		if len(of) > 1 {
			return of
		}

		return `\` + of
	}))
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
