// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"cmp"
	"fmt"
	"regexp"
	"time"

	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version/policy"
)

// verbosityDebug is the klog verbosity used for debug-level messages.
const verbosityDebug = 4

// BaseEngine resolves a version from candidates and writes it into matching KRM resources.
// T is the protocol carrier (e.g., *plumbing.Reference for Git).
type BaseEngine[T any] struct {
	// Name identifies the engine and is the setter name; usually the source URL.
	Name string

	// Setters are the setter names it writes, its Name's when empty. An explicit
	// Transformer's engine writes only the resource's own name: a setter names the
	// Transformer whose configuration it wants, and one that names a source wants the
	// source's defaults, not the policy of whichever Transformer reads that source.
	Setters []string

	// Index is the lookup index of the ResourceList.
	Index *krm.Index

	// Selectors define which resources this engine updates.
	Selectors []krm.TargetSelector

	// Paths are YAML field paths set directly to the resolved version.
	Paths []string

	// NameFn extracts a string from the protocol type T for semver comparison.
	NameFn func(T) string

	// ValueFn, if non-nil, produces the primary setter value from the winner's Data;
	// otherwise the winner's Value is used. It is for values that differ from the
	// semver-comparable name, such as "tag@digest" for OCI.
	ValueFn func(T) string

	// SelectionPolicy picks the winning version from the candidates.
	SelectionPolicy policy.Selector[T]

	// MutableTags lets a pinned tag's digest or commit change while the tag stays,
	// for a tag its publisher moves on purpose, such as an image published only as
	// latest. Without it, a moved tag fails the run: see movedTag.
	MutableTags bool

	// TagSuffixes and ContentSuffixes are the setter suffixes, after Name, whose
	// values name a version's tag and what that tag names, a digest or a commit,
	// as the transformer's API declares them; a suffix whose value holds both,
	// tag@content, is in both. movedTag compares the two to find a tag its
	// publisher moved; the bare setter, which holds tag@content when the engine
	// writes both, is compared without them.
	TagSuffixes, ContentSuffixes []string

	// Tagged reports false for content, a digest or a commit, that no tag
	// names any more, for a pin that holds content but no tag, as a GitHub
	// Action's commit does. Nil when the engine cannot tell. See movedTag.
	Tagged func(content string) bool

	// Status holds the candidates and the resolved and latest versions.
	Status *version.Status[T]

	// ReleasedBefore is the release-age floor's cutoff for this source, the zero time
	// for none, or nil for the one ReleasedBeforeEnv holds.
	ReleasedBefore *time.Time

	// Young holds, by name, or by hash for a branch's commits, when each candidate
	// the release-age floor passed over was published, the zero time when that is
	// unknown. A target already pinned at one keeps it: moving it to the older winner
	// would undo a pin that was set by hand.
	Young map[string]time.Time

	// Why says why the pins move to the version they do, when not because it is
	// the newest the policy picks; the result of each pin it moves carries it.
	Why Reason

	// RuledOut is the newest version the source's default picks that its update rule
	// does not allow, or nil. RuleOut records it.
	RuledOut *version.Version[T]
	// AllowedVersions is the range of its update rule, or empty when that has none.
	AllowedVersions string

	// withdrawn says that the source's publisher withdrew every version, empty when
	// it has not.
	withdrawn string

	// newest is the newest version the release-age floor passed over, and
	// newestAt when it was published; Pass records both.
	newest   string
	newestAt time.Time

	// results are the framework results reported for the ResourceList.
	results []*framework.Result
}

// Reason says why an engine's pins move to the version they do: its Kind, one
// of the Reason constants, and a Detail that says more, such as which release
// the release-age floor passed over.
type Reason struct {
	Kind, Detail string
}

// The kinds of Reason a pin's result carries, in its tags, under the keys
// ReasonTag and DetailTag.
const (
	// ReasonNewest is a move to the newest version the policy picks.
	ReasonNewest = "newest"
	// ReasonFloor is a move to the newest version published by the release-age
	// floor's cutoff, when a newer one was published after it.
	ReasonFloor = "floor"
	// ReasonVulnerability is a move past the release-age floor, to the oldest
	// version that fixes a known vulnerability of the one the floor allows.
	ReasonVulnerability = "vulnerability"
	// ReasonFollows is a move to the version a file of another source names.
	ReasonFollows = "follows"
	// ReasonHeldFloor is pins held where they are, since every selectable version
	// was published after the release-age floor's cutoff.
	ReasonHeldFloor = "held-floor"
	// ReasonHeldUndated is pins held where they are, since no selectable version is
	// known to have been published by the cutoff, and the newest has no known date.
	ReasonHeldUndated = "held-undated"

	// ReasonHeldPolicy is pins held where they are, since their update rule does not
	// allow the newer version the result names under YoungTag.
	ReasonHeldPolicy = "held-policy"
	// ReasonHeldAllWithdrawn is pins held where they are, since their publisher
	// withdrew every version of the source, so there is none to move to.
	ReasonHeldAllWithdrawn = "held-all-withdrawn"
	// ReasonCurrent is pins that stay where they are, since they are at the
	// version the policy and the release-age floor pick, or at a newer one the
	// floor passed over.
	ReasonCurrent = "current"
	// ReasonUnreadable is pins of a source that could not be read or resolved, so
	// nothing is known of them; the Detail is the error.
	ReasonUnreadable = "unreadable"

	// ReasonTag and DetailTag are the tags of a pin's result that hold its
	// Reason, SourceTag the source the pins are read from, SetterTag the name
	// their setters give, which is the source or the Transformer they name, and
	// VersionTag the version the pins move to or are current at.
	ReasonTag  = "reason"
	DetailTag  = "detail"
	SourceTag  = "source"
	SetterTag  = "setter"
	VersionTag = "version"
	// YoungTag is the tag that holds the newest version the release-age floor
	// passed over, and PublishedTag when it was published, as RFC 3339, which a
	// version with no known date lacks. A result has neither when the floor passed
	// over none.
	YoungTag     = "young"
	PublishedTag = "published"
)

// tags returns the tags of a result for e's pins moved to release, current at
// it, or held, for why.
func (e *BaseEngine[T]) tags(why Reason, release string) map[string]string {
	t := map[string]string{
		ReasonTag: cmp.Or(why.Kind, ReasonNewest), SourceTag: e.Name,
		SetterTag: e.setterNames()[0], VersionTag: release,
	}
	if why.Detail != "" {
		t[DetailTag] = why.Detail
	}

	if why.Kind == ReasonHeldPolicy {
		t[YoungTag] = e.RuledOut.Value
	} else if e.newest != "" {
		t[YoungTag] = e.newest
		if !undated(e.newestAt) {
			t[PublishedTag] = e.newestAt.UTC().Format(time.RFC3339)
		}
	}

	return t
}

// Process resolves the version if not already resolved and applies it to the targets selected
// from items.
func (e *BaseEngine[T]) Process(items []*yaml.RNode, re *regexp.Regexp) error {
	targets := e.Index.SelectTargets(e.Selectors, items)
	if len(targets) == 0 {
		return nil
	}

	if e.Status != nil && e.Status.Held {
		if e.RuledOut != nil && e.at(e.RuledOut, targets) {
			at := e.RuledOut
			e.RuledOut = nil
			e.reportCurrent(at.Value)

			return nil
		}

		e.reportHeld()

		return nil
	}

	// A setter left unwritten would read as current, so a target with no version
	// to write fails the run.
	if err := e.Resolve(re); err != nil {
		return err
	}

	winner := e.Status.Resolved

	klog.V(2).InfoS("resolution result",
		"engine", e.Name,
		"winner", winner.Value,
		"candidates_count", len(e.Status.Candidates))

	changed, err := e.ApplySetters(targets, items)
	if err != nil {
		return fmt.Errorf("%s: failed to apply setters: %w", e.Name, err)
	}

	if len(changed) == 0 && e.pinnedIn(targets) {
		e.reportCurrent(winner.Value)
	}

	if err := e.ApplyPathOverrides(targets); err != nil {
		return fmt.Errorf("%s: failed to apply path overrides: %w", e.Name, err)
	}

	for _, node := range changed {
		e.reportChange(node, winner.Value)
	}

	if len(changed) > 0 {
		klog.V(2).InfoS("transformation successful", "engine", e.Name, "version", winner.Value)
	}

	return nil
}

// Resolve runs the selection policy on the candidates and stores the winner and latest in
// Status, unless a caller such as a pinned GitEngine has already resolved it. Unlike Process,
// it needs no target nodes and changes no YAML. It fails when no version can be chosen: with
// no policy, no candidates, or none the policy selects, since the caller has a pin to write.
func (e *BaseEngine[T]) Resolve(re *regexp.Regexp) error {
	if e.Status != nil && e.Status.Resolved != nil {
		return nil
	}

	if e.SelectionPolicy == nil {
		return fmt.Errorf("%s: no selection policy", e.Name)
	}

	if e.Status == nil || len(e.Status.Candidates) == 0 {
		return fmt.Errorf("%s: no candidate versions", e.Name)
	}

	winner, latest, err := e.SelectionPolicy.Apply(e.Status.Candidates, re)
	if err != nil {
		return fmt.Errorf("%s: %w", e.Name, err)
	}

	if winner == nil {
		return fmt.Errorf("%s: no version of %d candidates is selectable",
			e.Name, len(e.Status.Candidates))
	}

	klog.V(2).InfoS("resolution result", "engine", e.Name, "winner", winner.Value)
	e.Status.Resolved = winner
	e.Status.Latest = latest

	return nil
}

// RecordResult adds a result with the given message and severity, attributed to node or, when
// nil, to the engine.
func (e *BaseEngine[T]) RecordResult(msg string, severity framework.Severity, node *yaml.RNode) {
	res := &framework.Result{
		Message:  msg,
		Severity: severity,
	}

	if node != nil {
		meta, _ := node.GetMeta()
		res.ResourceRef = &yaml.ResourceIdentifier{
			APIVersion: meta.APIVersion, Kind: meta.Kind,
			Name: meta.Name, Namespace: meta.Namespace,
		}
		res.File = &framework.File{Path: krm.Path(node)}
	} else {
		klog.V(verbosityDebug).InfoS("recording global result", "engine", e.Name, "msg", msg)

		// Without a node, the engine name identifies the result.
		res.ResourceRef = &yaml.ResourceIdentifier{
			Name: e.Name,
		}
	}

	e.results = append(e.results, res)
}

// setterNames returns the setter names e writes.
func (e *BaseEngine[T]) setterNames() []string {
	if len(e.Setters) == 0 {
		return []string{e.Name}
	}

	return e.Setters
}

// Results returns the results recorded so far.
func (e *BaseEngine[T]) Results() []*framework.Result {
	return e.results
}

// reportHeld records that the pins stay, since no selectable version is known to have
// been published by the release-age floor's cutoff, or since every one was withdrawn.
func (e *BaseEngine[T]) reportHeld() {
	if e.withdrawn != "" {
		e.RecordResult(fmt.Sprintf("[%s] held: %s", e.Name, e.withdrawn), framework.Warning, nil)
		e.results[len(e.results)-1].Tags = e.tags(
			Reason{Kind: ReasonHeldAllWithdrawn, Detail: e.withdrawn}, "")

		return
	}

	if e.newest == "" && e.RuledOut != nil {
		e.reportHeldByRule("")

		return
	}

	// The latest version may be one that is not selectable, such as a pre-release,
	// which the floor never dated.
	newest, at := e.newest, e.newestAt
	if e.Status.Latest != nil {
		if latest, ok := e.Young[e.Status.Latest.Value]; ok {
			newest, at = e.Status.Latest.Value, latest
		}
	}

	kind, after := ReasonHeldFloor, ", after the release-age floor's cutoff"
	if undated(at) {
		kind, after = ReasonHeldUndated, ""
	}

	published := publishedOn(at)
	e.RecordResult(fmt.Sprintf("[%s] held: %s, its newest version, %s%s",
		e.Name, newest, published, after), framework.Warning, nil)
	e.results[len(e.results)-1].Tags = e.tags(
		Reason{Kind: kind, Detail: newest + ", the newest, " + published}, "")
}

// reportHeldByRule records that the pins stay at winner, the newest version their
// update rule allows, or where they are when it allows none, since it does not allow a
// newer one.
func (e *BaseEngine[T]) reportHeldByRule(winner string) {
	e.RecordResult(fmt.Sprintf("[%s] held: %s", e.Name, e.beyondRule()), framework.Warning, nil)
	e.results[len(e.results)-1].Tags = e.tags(
		Reason{Kind: ReasonHeldPolicy, Detail: e.beyondRule()}, winner)
}

// at reports whether the pins of targets are at v already. It writes v into copies.
func (e *BaseEngine[T]) at(v *version.Version[T], targets []*yaml.RNode) bool {
	copies := make([]*yaml.RNode, len(targets))
	for i, node := range targets {
		copies[i] = node.Copy()
	}

	resolved := e.Status.Resolved
	defer func() { e.Status.Resolved = resolved }()

	e.Status.Resolved = v
	changed, err := e.ApplySetters(copies, copies)

	return err == nil && len(changed) == 0 && e.pinnedIn(targets)
}

// beyondRule says which version the update rule holds the pins from.
func (e *BaseEngine[T]) beyondRule() string {
	says := e.RuledOut.Value + ", the newest, is outside its update policy"
	if e.AllowedVersions != "" {
		says += ", " + e.AllowedVersions
	}

	return says
}

// RuleOut records what the source's update rule holds its pins from: free, the version
// its default picks, when that is newer than winner, the one the rule allows. With no
// winner the pins are held where they are.
func (e *BaseEngine[T]) RuleOut(winner, free *version.Version[T]) {
	if free == nil {
		return
	}

	if winner == nil {
		e.RuledOut, e.Status.Held = free, true

		return
	}

	if winner.SemVer != nil && free.SemVer != nil && free.SemVer.GreaterThan(winner.SemVer) {
		e.RuledOut = free
	}
}

// reportCurrent records that the pins stay, since none is older than winner. Its
// detail is why winner is not the newest version, when it is not.
func (e *BaseEngine[T]) reportCurrent(winner string) {
	if e.newest == "" && e.RuledOut != nil {
		e.reportHeldByRule(winner)

		return
	}

	e.RecordResult(fmt.Sprintf("[%s] current at %s", e.Name, winner), framework.Info, nil)
	e.results[len(e.results)-1].Tags = e.tags(
		Reason{Kind: ReasonCurrent, Detail: e.Why.Detail}, winner)
}

// reportChange records that node was updated to winner, as a warning if a newer version exists.
func (e *BaseEngine[T]) reportChange(node *yaml.RNode, winner string) {
	path := krm.Path(node)
	meta, _ := node.GetMeta()

	msg := fmt.Sprintf("[%s] updated to %s", e.Name, winner)
	severity := framework.Info

	if e.Status.Latest != nil && e.Status.Latest.SemVer != nil && e.Status.Resolved.SemVer != nil {
		if e.Status.Latest.SemVer.GreaterThan(e.Status.Resolved.SemVer) {
			msg = fmt.Sprintf("%s (latest available: %s)", msg, e.Status.Latest.Value)
			severity = framework.Warning
		}
	}

	why := e.Why
	if why.Kind == "" && e.RuledOut != nil {
		why.Detail = e.beyondRule()
	}

	e.results = append(e.results, &framework.Result{
		Message:  msg,
		Severity: severity,
		Tags:     e.tags(why, winner),
		File: &framework.File{
			Path: path,
		},
		ResourceRef: &yaml.ResourceIdentifier{
			APIVersion: meta.APIVersion,
			Kind:       meta.Kind,
			Name:       meta.Name,
			Namespace:  meta.Namespace,
		},
	})
}
