// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package advisories

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
)

// Recording is where a workspace keeps what Write returns, from its root.
const Recording = "advisories.json"

// Answer is what one source says of packages: in a file that Write wrote, or asked now. A
// check that judges by it has one way to judge, whichever of the two it was given.
type Answer struct {
	// Section is the source's section, or nil when a file has none.
	Section json.RawMessage
	// Asked are the packages that the source was asked about, sorted. Nothing in Section
	// says whether another has a known vulnerability.
	Asked []string
	// On is the day a file was written, as AskedOn returns it, or "" for what was asked now.
	On string
}

// Ask returns what the registered source name says of packages, by name, each with its
// versions, read now through client.
func Ask(
	ctx context.Context, client *http.Client, name string, packages map[string][]string,
) (*Answer, error) {
	s, err := named(name)
	if err != nil {
		return nil, err
	}

	section, asked, err := s.askAbout(ctx, client, packages)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}

	return &Answer{Section: section, Asked: asked}, nil
}

// Recorded returns what file, which Write wrote, has of the registered source name. It reads
// no network. A file that lacks the source was asked about none of its packages.
func Recorded(file []byte, name string) (*Answer, error) {
	if _, err := named(name); err != nil {
		return nil, err
	}

	var (
		sections map[string]json.RawMessage
		asked    map[string][]string
	)

	if err := json.Unmarshal(file, &sections); err != nil {
		return nil, fmt.Errorf("parse the advisories: %w", err)
	}

	if of, ok := sections[askedKey]; ok {
		if err := json.Unmarshal(of, &asked); err != nil {
			return nil, fmt.Errorf("parse what the advisories were asked about: %w", err)
		}
	}

	on, err := AskedOn(file)
	if err != nil {
		return nil, err
	}

	answer := &Answer{On: on}

	// Without its section, nothing says what the source answered.
	if section, ok := sections[name]; ok {
		answer.Section = section
		answer.Asked = slices.Sorted(slices.Values(asked[name]))
	}

	return answer, nil
}

// Unasked returns those of packages, by name, that a's source was not asked about, sorted.
func (a *Answer) Unasked(packages map[string][]string) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(packages)), func(name string) bool {
		_, asked := slices.BinarySearch(a.Asked, name)

		return asked
	})
}

// named returns the registered source name.
func named(name string) (*Source, error) {
	if err := Refused(); err != nil {
		return nil, err
	}

	for _, s := range registered() {
		if s.Name == name {
			return s, nil
		}
	}

	return nil, fmt.Errorf("advisories: no source %q is registered", name)
}
