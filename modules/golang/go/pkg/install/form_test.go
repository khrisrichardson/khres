// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
)

// TestRegisteredForm checks that the registered form keeps a tool by the Go its
// workspace pins, wherever that is, and refuses to choose between two or to do
// without one.
func TestRegisteredForm(t *testing.T) {
	const name = "go-1.27"

	first := goWorkspace(t, []string{other, name}, []string{name})
	first[envFile] = pin(pinned)

	second := maps.Clone(first)
	second["modules/example/another/env.yaml"] = first[goModule+"/env.yaml"]

	none := tree.Files{envFile: pin(pinned)}

	for want, workspace := range map[string]tree.Files{
		"": first, "want one": second, "no module pins": none,
	} {
		forms, release := host.Forms(workspace)

		got, err := forms[cli.InstallSource](t.Context(), tool(nil))

		switch {
		case want == "" && (err != nil || !strings.HasPrefix(got.Key, `["Q1`)):
			t.Errorf("got %v, %v; want a key that starts with the Go's checksum", got, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("got %v, want an error that says %q", err, want)
		}

		if err := release(); err != nil {
			t.Error(err)
		}
	}
}
