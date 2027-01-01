// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// built starts a setting that Dagger fills with what another module of the workspace makes.
const built = "dag://"

// settingsOf returns what source's dagger.toml sets each module, by its name, or nothing
// when source has none.
func settingsOf(ctx context.Context, source tree.Tree) (map[string]map[string]any, error) {
	found, err := source.Exists(ctx, model.Config)
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", model.Config, err)
	}

	if !found {
		return map[string]map[string]any{}, nil
	}

	config, err := source.Contents(ctx, model.Config)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", model.Config, err)
	}

	settings, err := daggertoml.Settings(config)
	if err != nil {
		return nil, fmt.Errorf("read the settings: %w", err)
	}

	return settings, nil
}

// settings is a change as what dagger.toml sets the modules sees it.
type settings struct {
	// files are the files the change adds, modifies or removes.
	files []string
	// ends holds, before the change and after it, what is set each module, by its name.
	ends [2]map[string]map[string]any
	// anew is whether what was set before is not known, so each module may be set anew.
	anew bool
}

// settingsAround returns change as the settings see it, now being the workspace with it. It
// reads them of the change's own ends only when the change is to them: a generator's change
// may hold none of the files it leaves as they are. Settings from before that can't be read
// are ones the change repairs, so it sets every module anew.
func settingsAround(ctx context.Context, change tree.Changes, now tree.Tree) (*settings, error) {
	paths, err := change.Changed(ctx, nil, nil)
	if err != nil {
		return nil, err
	}

	s := &settings{files: filesOf(paths)}

	if !slices.Contains(s.files, model.Config) {
		if s.ends[1], err = settingsOf(ctx, now); err != nil {
			return nil, err
		}

		s.ends[0] = s.ends[1]

		return s, nil
	}

	if s.ends[1], err = settingsOf(ctx, change.After()); err != nil {
		return nil, err
	}

	s.ends[0], err = settingsOf(ctx, change.Before())
	s.anew = err != nil

	return s, nil
}

// given returns the files of the change that the settings give name, a check or generator,
// through its module: dagger.toml when it sets the module anything else than before, and
// each file at or below a path that a setting is, before or after. It reports whether every
// change affects name, as one does when a setting is what another module makes, since
// nothing says from what. No declaration of name can have these, since the workspace
// chooses them.
func (s *settings) given(name string) (files []string, every bool) {
	module, _, _ := strings.Cut(name, "/")
	before, after := s.ends[0][module], s.ends[1][module]
	reset := s.anew || !maps.EqualFunc(before, after, reflect.DeepEqual)

	var values []string

	for _, settings := range []map[string]any{before, after} {
		for _, value := range settings {
			values = append(values, stringsOf(value)...)
		}
	}

	every = slices.ContainsFunc(values, func(value string) bool {
		return strings.HasPrefix(value, built)
	})

	return slices.DeleteFunc(slices.Clone(s.files), func(file string) bool {
		return (!reset || file != model.Config) &&
			!slices.ContainsFunc(values, func(value string) bool { return gives(value, file) })
	}), every && len(s.files) > 0
}

// stringsOf returns the strings of value, a setting: itself, or those of a list.
func stringsOf(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{value}
	case []any:
		var out []string
		for _, element := range value {
			out = append(out, stringsOf(element)...)
		}

		return out
	default:
		return nil
	}
}

// gives reports whether value, a setting, gives a module file: whether file is at the path
// it is, or below it. Dagger takes a path from the directory it is run in, which is taken to
// be the workspace's root, and no character of one as a pattern's. A setting that is no
// path, such as a version, is one no file is at.
func gives(value, file string) bool {
	at := path.Clean(strings.TrimPrefix(value, "file://"))

	return value != "" && (at == "." || file == at || strings.HasPrefix(file, at+"/"))
}
