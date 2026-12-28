// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// UpdateRulesEnv names the environment variable that holds the workspace's update
// rules: a JSON object of an UpdateRule for each setter that has one. A source no rule
// names, and every source when it is unset, keeps its own default. An explicit
// Transformer states its own policy, so a rule for one fails the run.
//
// It is keyed by setter, so it goes away with the setters:
// https://github.com/khrisrichardson/khres/issues/124.
const UpdateRulesEnv = "KHRES_UPDATE_RULES"

// UpdateRule is what a workspace lets the pins of one source move to.
type UpdateRule struct {
	// AllowedVersions is the SemVer range they may move to, such as "< 2.0.0". Empty,
	// or "*", is any version the source's own default picks.
	AllowedVersions string `json:"allowedVersions,omitempty"`
	// PreReleases is true when they may move to a pre-release.
	PreReleases bool `json:"preReleases,omitempty"`
	// ReleasedBefore is the release-age floor's cutoff for them, an RFC 3339 time.
	// Empty, it is the one ReleasedBeforeEnv holds.
	ReleasedBefore string `json:"releasedBefore,omitempty"`
	// Held is true when they stay where they are, and the run reports the version the
	// source's default would move them to. It takes no AllowedVersions.
	Held bool `json:"held,omitempty"`
}

// Follower is an Engine that can follow an UpdateRule.
type Follower interface {
	// Follow holds the engine to rule, in place of its default policy. It fails when
	// the source's versions cannot be held to it.
	Follow(rule *UpdateRule) error
}

// anyVersion is the range that admits every version, and anyPreRelease the one that
// admits pre-releases too.
const (
	anyVersion    = "*"
	anyPreRelease = ">= 0.0.0-0"
)

// updateRules returns the rules UpdateRulesEnv holds, by setter.
var updateRules = func() (map[string]*UpdateRule, error) {
	v := os.Getenv(UpdateRulesEnv)
	if v == "" {
		return nil, nil //nolint:nilnil // an unset variable holds no rule, which is no error
	}

	strict := json.NewDecoder(strings.NewReader(v))
	strict.DisallowUnknownFields()

	var rules map[string]*UpdateRule
	if err := strict.Decode(&rules); err != nil {
		return nil, fmt.Errorf("%s: %w", UpdateRulesEnv, err)
	}

	if _, err := strict.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: want one JSON object", UpdateRulesEnv)
	}

	for setter, rule := range rules {
		if strings.ContainsAny(setter, "{}") {
			return nil, fmt.Errorf("%s: %q is not one setter", UpdateRulesEnv, setter)
		}

		if rule == nil {
			return nil, fmt.Errorf("%s: ${%s} has no rule", UpdateRulesEnv, setter)
		}
	}

	return rules, nil
}

// Policy returns the policy that holds a source's versions to r, or nil when r leaves
// the source its own default.
func (r *UpdateRule) Policy() *version.Policy {
	switch allowed := r.AllowedVersions; {
	case allowed != "" && allowed != anyVersion:
		return &version.Policy{SemVer: &version.SemVer{Constraints: allowed}}
	case r.PreReleases:
		return &version.Policy{SemVer: &version.SemVer{Constraints: anyPreRelease}}
	default:
		return nil
	}
}

// Cutoff returns the release-age floor's cutoff r states, or nil when it states none.
func (r *UpdateRule) Cutoff() (*time.Time, error) {
	if r.ReleasedBefore == "" {
		return nil, nil //nolint:nilnil // no cutoff of its own, which is no error
	}

	at, err := time.Parse(time.RFC3339, r.ReleasedBefore)
	if err != nil {
		return nil, fmt.Errorf("releasedBefore: %w", err)
	}

	return &at, nil
}

// check returns why r cannot be followed, whatever the source, or nil.
func (r *UpdateRule) check() error {
	if _, err := r.Cutoff(); err != nil {
		return err
	}

	if r.Held && (r.AllowedVersions != "" || r.PreReleases) {
		return errors.New("held with allowedVersions or preReleases: a held pin moves to none")
	}

	p := r.Policy()
	if p == nil {
		return nil
	}

	// A range admits a pre-release only where it names one.
	if r.PreReleases && p.SemVer.Constraints != anyPreRelease {
		return fmt.Errorf("allowedVersions %q with preReleases: only %q takes both",
			r.AllowedVersions, anyVersion)
	}

	return p.Validate()
}

// Follow implements Follower.
func (e *ListEngine[M]) Follow(rule *UpdateRule) error {
	cutoff, err := rule.Cutoff()
	if err != nil {
		return err
	}

	if p := rule.Policy(); p != nil || rule.Held {
		if p != nil && e.OwnOrder {
			return errors.New("its versions follow an order of their own, so no range can hold them")
		}

		e.rule, e.unruled = rule, e.Policy
		if p != nil {
			e.Policy = p
		}
	}

	e.Base.ReleasedBefore, e.Base.AllowedVersions = cutoff, rule.AllowedVersions

	return nil
}

// ruled are the update rules of the sources a kind reads, by the URL discovery finds
// each by.
type ruled map[string]*UpdateRule

// ruledBy returns the rules of rules whose setters k's signature reads. Setters that write
// parts of one source's version share its engine, so they share a rule; two that
// differ fail, as does a rule for a setter of named, an explicit Transformer's.
func (k *Kind) ruledBy(rules map[string]*UpdateRule, named map[string]Engine) (ruled, error) {
	if len(rules) == 0 || k.Signature == nil {
		return nil, nil //nolint:nilnil // no rule is about k's sources
	}

	out := ruled{}
	from := map[string]string{}

	for _, setter := range slices.Sorted(maps.Keys(rules)) {
		text := "${" + setter + "}"

		m := k.Signature.FindStringSubmatch(text)
		if len(m) < 2 {
			continue
		}

		rule, url := rules[setter], strings.TrimSpace(m[1])
		if name, ok := setters.BoundTo(setter, maps.Keys(named)); ok {
			return nil, fmt.Errorf("the update rule for %s: the Transformer %s states its policy",
				text, name)
		}

		if err := rule.check(); err != nil {
			return nil, fmt.Errorf("the update rule for %s: %w", text, err)
		}

		if was := out[url]; was != nil && *was != *rule {
			return nil, fmt.Errorf("the update rules for ${%s} and %s differ, and both write %s",
				from[url], text, url)
		}

		out[url], from[url] = rule, setter
	}

	return out, nil
}

// hold holds e, the engine of the source at url, to the rule r has for it, if any.
func (r ruled) hold(e Engine, url string) error {
	rule := r[url]
	if rule == nil {
		return nil
	}

	f, ok := e.(Follower)
	if !ok {
		return errors.New("its transformer follows no update rule")
	}

	return f.Follow(rule)
}
