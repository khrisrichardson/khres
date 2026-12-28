// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// An image that is too new is held in every file, whether or not its signature passes,
// which is no fault. One whose age can't be found is not judged. A floating tag that
// names another digest does not wait, but one that moves to another tag does.
func TestRunTooNew(t *testing.T) {
	const (
		a, b   = "a/env.yaml", "b/env.yaml"
		why    = "its image was built today"
		minor2 = "3.21"
	)

	errAge := errors.New("no config")

	for name, tt := range map[string]struct {
		repository, tag, to string
		why                 string
		err                 error
		moves, asked        bool
	}{
		"old enough":       {tag: first, to: newer, moves: true, asked: true},
		"too new":          {tag: first, to: newer, why: why, asked: true},
		"unsigned too":     {repository: unsigned, tag: first, to: newer, why: why, asked: true},
		"age not found":    {tag: first, to: newer, err: errAge, asked: true},
		"a rebuilt latest": {tag: latest, to: latest, why: why, moves: true},
		"a newer minor":    {tag: minor, to: minor2, why: why, asked: true},
	} {
		t.Run(name, func(t *testing.T) {
			repository := cmp.Or(tt.repository, imageRepository)
			line := imageAt(repository, tt.tag, imageOld)
			_, purl, _ := strings.Cut(strings.TrimSpace(line), "# pin: ")
			ask := lookups("")
			find := ask.Digest
			ask.Digest = func(ctx context.Context, from, tag string) (string, bool, error) {
				if tag == minor2 {
					tag = minor
				}

				return find(ctx, from, tag)
			}
			asked := false
			ask.TooNew = func(_ context.Context, of []marker.Pin, image string) (string, error) {
				asked = true

				if len(of) != 2 || image != repository+"@sha256:"+imageNew {
					t.Errorf("TooNew was asked of %d pins and %s", len(of), image)
				}

				return tt.why, tt.err
			}

			got, err := Run(t.Context(), tree.Files{a: line, b: line, zotFile: workspace()[zotFile]},
				reportOf(dep(t, purl, tt.tag, "sha256:"+imageOld, offer{tt.to, "sha256:" + imageNew}),
					zotMoves(t)), ask)
			if err != nil {
				t.Fatal(err)
			}

			want := map[string]string{zotFile: zotMoved}
			if tt.moves {
				want[a] = imageAt(repository, tt.to, imageNew)
				want[b] = want[a]
			}

			if !maps.Equal(got.Written, want) || len(got.Refused) > 0 || asked != tt.asked {
				t.Errorf("Run = %+v, having asked: %v; want it to write %v", got, asked, want)
			}

			if !errorSays(got.Err(), tt.err) {
				t.Errorf("Err = %v; want %v", got.Err(), tt.err)
			}

			var held []Refusal
			if tt.asked && tt.why != "" {
				held = refusals([]marker.Pin{{File: a, Line: 1, Symbol: "X"}, {File: b, Line: 1, Symbol: "X"}},
					RuleTooNew, tt.to+" waits: "+why)
			}

			if !slices.Equal(got.Held, held) {
				t.Errorf("Held = %+v; want %+v", got.Held, held)
			}
		})
	}
}

// errorSays reports whether err says what want does, and is none when want is none.
func errorSays(err, want error) bool {
	if want == nil || err == nil {
		return want == nil && err == nil
	}

	return strings.Contains(err.Error(), want.Error())
}
