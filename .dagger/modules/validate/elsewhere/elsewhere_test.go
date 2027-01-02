// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package elsewhere_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/validate/elsewhere"
)

const (
	widget = "modules/a/widget/cmd/widget"
	gadget = "modules/a/gadget/cmd/gadget"
	head   = "cli:\n  repo: github.com/a/b\n  pkg: cmd/b\nframework:\n  flag: {}\n" +
		"install:\n  wolfi:\n    apk: b\n    binPath: /usr/bin/b\n"
	source = "cli:\n  repo: github.com/a/c\n  pkg: cmd/c\nframework:\n  flag: {}\n" +
		"install:\n  source: {}\n"
	built = head + "    elsewhere:\n      ref: v1.0.0\n      commit: abc\n      module: .\n" +
		"      main: ./cmd/b\n"
)

// Judge examines every record, asks which release is pinned of a module that installs a
// Wolfi package alone, and finds one of another release and one not written yet.
func TestJudge(t *testing.T) {
	for name, tc := range map[string]struct {
		record, pinned, says string
	}{
		"the release pinned": {built, "v1.0.0", ""},
		"another release":    {built, "v1.0.1", "builds v1.0.0 for hosts Wolfi has no"},
		"not written yet":    {head, "v1.0.0", "builds nothing for hosts Wolfi has no"},
	} {
		files := tree.Files{widget + "/" + cli.File: tc.record, gadget + "/" + cli.File: source}

		got, err := elsewhere.Judge(t.Context(), files,
			func(_ context.Context, module string) (string, error) {
				if module != widget {
					t.Errorf("%s: it asked of %s", name, module)
				}

				return tc.pinned, nil
			})
		if err != nil || len(got.Examined) != 2 {
			t.Fatalf("%s: Judge = %+v, %v; want both records examined", name, got, err)
		}

		if tc.says == "" {
			if len(got.Found) != 0 {
				t.Errorf("%s: it found %+v, want nothing", name, got.Found)
			}

			continue
		}

		if len(got.Found) != 1 || got.Found[0].URI != widget+"/"+cli.File ||
			got.Found[0].Rule != elsewhere.Rule || !strings.Contains(got.Found[0].Message, tc.says) {
			t.Errorf("%s: it found %+v, want %q", name, got.Found, tc.says)
		}
	}
}

// A record that can't be read and a release that can't be found are no verdict.
func TestJudgeFails(t *testing.T) {
	for name, record := range map[string]string{"unread": cli.Header + "cli: [\n", "unpinned": built} {
		files := tree.Files{widget + "/" + cli.File: record}

		got, err := elsewhere.Judge(t.Context(), files,
			func(context.Context, string) (string, error) { return "", errors.New("no pin") })
		if err == nil || !strings.HasPrefix(err.Error(), widget+"/"+cli.File+": ") {
			t.Errorf("%s: Judge = %+v, %v; want an error that names the record", name, got, err)
		}
	}
}
