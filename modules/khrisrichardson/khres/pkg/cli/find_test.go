// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"context"
	"path"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// files is a source tree in which every pattern looks for a name at any depth, as Find's does.
type files map[string]string

func (f files) Glob(_ context.Context, pattern string) ([]string, error) {
	var matches []string

	for name := range f {
		if path.Base(name) == path.Base(pattern) {
			matches = append(matches, name)
		}
	}

	return matches, nil
}

func (f files) Contents(_ context.Context, name string) (string, error) {
	return f[name], nil
}

// TestFind checks that Find returns each record, with its header or without, passes over another
// tool's file of the same name or one that says nothing, and fails for a record that it can't
// read.
func TestFind(t *testing.T) {
	const (
		record  = "cli:\n  repo: github.com/a/b\n  pkg: .\ninstall:\n  release: {}\n"
		another = "name: a chart's tool\nversion: 1.0.0\n"
	)

	source := files{
		"charts/a/tool.yaml":          another,
		"charts/b/tool.yaml":          "# No YAML of a record: {{ .Values.tool }}\n{{ .Values.tool }}\n",
		"charts/c/tool.yaml":          "",
		"charts/d/tool.yaml":          "{}\n",
		"charts/e/tool.yaml":          "null\n",
		"charts/f/tool.yaml":          "---\n# Nothing is set here.\n",
		"modules/a/b/cmd/b/tool.yaml": cli.Header + record,
		"modules/a/c/cmd/c/tool.yaml": record,
		// REUSE-IgnoreStart
		"modules/a/d/cmd/d/tool.yaml": "# SPDX-License-Identifier: MIT\n" + cli.Header + record,
		// REUSE-IgnoreEnd
	}

	found, err := cli.Find(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	at := make([]string, 0, len(found))

	for _, f := range found {
		at = append(at, f.File)

		if f.Record.CLI.Repo != "github.com/a/b" {
			t.Errorf("%s: Find read the repository %q", f.File, f.Record.CLI.Repo)
		}
	}

	const want = "modules/a/b/cmd/b/tool.yaml modules/a/c/cmd/c/tool.yaml modules/a/d/cmd/d/tool.yaml"
	if got := strings.Join(at, " "); got != want {
		t.Errorf("Find = %s, want %s", got, want)
	}

	const unread = "modules/a/e/cmd/e/tool.yaml"

	headed := cli.Header + "nobody: knows\n" + record
	for name, contents := range map[string]string{
		"its lines end as Linux's do":   headed,
		"its lines end as Windows's do": strings.ReplaceAll(headed, "\n", "\r\n"),
	} {
		source[unread] = contents
		if _, err := cli.Find(t.Context(), source); err == nil || !strings.Contains(err.Error(), unread) {
			t.Errorf("Find of a record with an unknown field, when %s = %v, want an error that names it",
				name, err)
		}
	}
}
