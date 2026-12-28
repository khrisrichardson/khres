// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"strings"
	"testing"

	"dagger.io/dagger/core"
)

// TestFor checks that a command is built for the platform named, that the command it
// came from is not, and that a platform of another form is refused.
func TestFor(t *testing.T) {
	t.Parallel()

	c := &Command{Package: "./cmd/widget"}

	got, err := c.For("darwin/arm64")
	if err != nil {
		t.Fatal(err)
	}

	if got.goos != "darwin" || got.goarch != "arm64" || got.Package != c.Package {
		t.Errorf("For = %+v, want the same command for darwin/arm64", got)
	}

	if c.goos != "" || c.goarch != "" {
		t.Errorf("For changed the command it was asked of: %+v", c)
	}

	for _, bad := range []core.Platform{"", "darwin", "/arm64", "linux/", "linux/arm/v7"} {
		if got, err := c.For(bad); err == nil || !strings.Contains(err.Error(), "darwin/arm64") {
			t.Errorf("For(%q) = %+v, %v, want an error that shows the form", bad, got, err)
		}
	}
}
