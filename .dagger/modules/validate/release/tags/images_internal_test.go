// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags

import (
	"testing"
	"time"

	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
)

func TestSignedAt(t *testing.T) {
	stored := func(kind, at string) ggcrv1.Descriptor {
		return ggcrv1.Descriptor{Annotations: map[string]string{predicateKey: kind, signedKey: at}}
	}

	const early, late = "2026-12-23T14:26:51Z", "2026-12-23T14:32:16.056Z"

	for name, c := range map[string]struct {
		beside []ggcrv1.Descriptor
		want   string
		ok     bool
	}{
		"nothing": {},
		"another statement alone": {
			beside: []ggcrv1.Descriptor{stored("https://spdx.dev/Document", late)},
		},
		"beside a later one of another kind": {
			beside: []ggcrv1.Descriptor{
				stored(provenanceType, early), stored("https://spdx.dev/Document", late),
			},
			want: early, ok: true,
		},
		"the later of two": {
			beside: []ggcrv1.Descriptor{stored(provenanceType, late), stored(provenanceType, early)},
			want:   late, ok: true,
		},
		"no time": {beside: []ggcrv1.Descriptor{stored(provenanceType, "")}, ok: true},
	} {
		t.Run(name, func(t *testing.T) {
			var want time.Time

			if c.want != "" {
				var err error
				if want, err = time.Parse(time.RFC3339, c.want); err != nil {
					t.Fatal(err)
				}
			}

			if got, ok := signedAt(c.beside); !got.Equal(want) || ok != c.ok {
				t.Errorf("signedAt = %s, %t, want %s, %t", got, ok, want, c.ok)
			}
		})
	}
}
