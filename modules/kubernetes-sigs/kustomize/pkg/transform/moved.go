// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"fmt"
	"slices"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// pinnedScalars returns the scalars of node that carry a setter comment, by node,
// with the template and the value each holds.
func pinnedScalars(node *yaml.RNode) map[*yaml.Node][2]string {
	found := map[*yaml.Node][2]string{}

	setters.Walk(node.YNode(), func(n *yaml.Node) {
		if n.Kind != yaml.ScalarNode {
			return
		}

		if template, ok := setters.Default.Template(n.LineComment); ok {
			found[n] = [2]string{template, n.Value}
		}
	})

	return found
}

// pinOf returns the tag and the content, a digest or a commit, that the setters
// of the source name hold in values, each "" when no setter names it. A setter
// named name alone holds the tag, or tag@digest when the engine writes both. A
// suffix can name both, as ?name:tag@digest does, and a value can lead with the
// source's name, as registry/repo:tag does.
func (e *BaseEngine[T]) pinOf(name string, values map[string]string) (tag, content string) {
	for setter, v := range values {
		suffix, ok := strings.CutPrefix(setter, name)
		if !ok {
			continue
		}

		head, tail, both := strings.Cut(v, "@")
		if suffix == "" {
			tag = head

			if both {
				content = tail
			}

			continue
		}

		if slices.Contains(e.TagSuffixes, suffix) {
			tag = tagOf(head)
		}

		if slices.Contains(e.ContentSuffixes, suffix) {
			content = v
			if both {
				content = tail
			}
		}
	}

	return tag, content
}

// tagOf returns the tag ref names: what follows its last colon when that colon
// follows its last slash, as in registry:5000/repo:tag, or else ref itself.
func tagOf(ref string) string {
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		return ref[i+1:]
	}

	return ref
}

// movedTag returns an error when a scalar's setters keep their tag and change
// what it names: a tag its publisher moved to another digest or commit since it
// was pinned. Such a tag no longer names what was reviewed, so the engine fails
// rather than write it, unless its Transformer says its tags move on purpose.
// A pin that holds content but no tag, as a GitHub Action's commit does, cannot
// say which tag it followed, so the engine asks whether any tag still names
// the content it is about to replace: a release leaves the old commit tagged,
// but a tag moved off it leaves it untagged.
func (e *BaseEngine[T]) movedTag(before map[*yaml.Node][2]string) error {
	if e.MutableTags {
		return nil
	}

	for n, was := range before {
		if n.Value == was[1] {
			continue
		}

		old, ok := setters.Values(was[0], was[1])
		if !ok {
			continue
		}

		now, ok := setters.Values(was[0], n.Value)
		if !ok {
			continue
		}

		for _, name := range e.setterNames() {
			oldTag, oldContent := e.pinOf(name, old)

			newTag, newContent := e.pinOf(name, now)
			if oldContent == "" || oldContent == newContent {
				continue
			}

			if oldTag != "" && oldTag == newTag {
				return fmt.Errorf("%s: tag %s moved from %s to %s; review the change "+
					"and pin it by hand, or set mutableTags on a Transformer whose tags move on purpose",
					name, oldTag, oldContent, newContent)
			}

			if oldTag == "" && e.Tagged != nil && !e.Tagged(oldContent) {
				return fmt.Errorf("%s: no tag names %s any more, so a tag was moved off it or "+
					"deleted; review the change to %s and pin it by hand, or set mutableTags on a "+
					"Transformer whose tags move on purpose", name, oldContent, newContent)
			}
		}
	}

	return nil
}

// keeps reports whether a target whose pinned scalars are pinned is already at a
// version the release-age floor passed over as too new: one set by hand, which
// moving to the older winner would undo.
func (e *BaseEngine[T]) keeps(pinned map[*yaml.Node][2]string) bool {
	if len(e.Young) == 0 {
		return false
	}

	for _, was := range pinned {
		values, ok := setters.Values(was[0], was[1])
		if !ok {
			continue
		}

		for setter, value := range values {
			if !e.writes(setter) {
				continue
			}

			for tag := range e.Young {
				if namesTag(value, tag) {
					return true
				}
			}
		}
	}

	return false
}

// pinnedIn reports whether one of targets has a pin of e's: a scalar with a setter
// it writes.
func (e *BaseEngine[T]) pinnedIn(targets []*yaml.RNode) bool {
	for _, node := range targets {
		for _, was := range pinnedScalars(node) {
			if slices.ContainsFunc(setters.Names(was[0]), e.writes) {
				return true
			}
		}
	}

	return false
}

// writes reports whether setter is one of e's: a name it writes, or one with a
// suffix, such as :tag, ?name:tag@digest or ?semver/major.
func (e *BaseEngine[T]) writes(setter string) bool {
	for _, name := range e.setterNames() {
		if setter == name || strings.HasPrefix(setter, name+"?") ||
			strings.HasPrefix(setter, name+":") || strings.HasPrefix(setter, name+"@") {
			return true
		}
	}

	return false
}

// namesTag reports whether a setter's value names tag, in any form a setter
// writes it: the tag alone, tag@content, or name:tag with or without @content.
func namesTag(value, tag string) bool {
	if before, _, ok := strings.Cut(value, "@"); ok {
		value = before
	}

	return value == tag || strings.HasSuffix(value, ":"+tag)
}
