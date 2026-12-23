// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"testing"
)

func TestReleaseFiles(t *testing.T) {
	registered := releaseFileReaders

	t.Cleanup(func() { releaseFileReaders = registered })

	releaseFileReaders = nil
	file := ReleaseFile{Name: "tool"}
	look := ReleaseFiles("secret")

	if _, _, err := look(t.Context(), file); err == nil {
		t.Error("with nothing registered, the lookup answered")
	}

	read := func(_ context.Context, f ReleaseFile, token string) (Sums, bool, error) {
		return Sums{Digest: f.Name + " " + token}, true, nil
	}

	RegisterReleaseFiles(read)

	if sums, ok, err := look(t.Context(), file); err != nil || !ok || sums.Digest != "tool secret" {
		t.Errorf("the lookup = %v, %v, %v, want what the registered one returns", sums, ok, err)
	}

	RegisterReleaseFiles(read)

	if _, _, err := look(t.Context(), file); err == nil {
		t.Error("with two registered, the lookup answered")
	}
}
