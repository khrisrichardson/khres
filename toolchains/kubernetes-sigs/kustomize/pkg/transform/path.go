// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"fmt"

	"sigs.k8s.io/kustomize/kyaml/utils"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// ApplyPathOverrides sets each of the engine's Paths in every target to the resolved version.
// A target without one of the fields fails, since the path or the targets are then wrong and
// the field the Transformer means to keep current would go stale.
func (e *BaseEngine[T]) ApplyPathOverrides(targets []*yaml.RNode) error {
	if len(e.Paths) == 0 {
		return nil
	}

	if e.Status == nil || e.Status.Resolved == nil {
		return fmt.Errorf("%s: no version to set its paths to", e.Name)
	}

	winner := e.Status.Resolved.Value
	for _, target := range targets {
		for _, path := range e.Paths {
			// SmarterPathSplitter keeps bracketed keys that contain dots intact.
			field, err := target.Pipe(yaml.Lookup(utils.SmarterPathSplitter(path, ".")...))
			if err != nil {
				return fmt.Errorf("%s: path %s in %s: %w", e.Name, path, target.GetName(), err)
			}

			if field == nil {
				return fmt.Errorf("%s: %s %s has no field %s to set", e.Name, target.GetKind(),
					target.GetName(), path)
			}

			if _, err := field.Pipe(yaml.FieldSetter{StringValue: winner}); err != nil {
				return fmt.Errorf("%s: set %s in %s: %w", e.Name, path, target.GetName(), err)
			}
		}
	}

	return nil
}
