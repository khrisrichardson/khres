// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package frameworks_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/validate/frameworks"
)

const (
	cobra = "cobra"
	// recorded is where a module keeps its record.
	recorded = "/" + cli.File
	// differs is the rule of each finding.
	differs = "framework-differs"
	// again ends each finding's message.
	again = ": write the module again with generate tool"
	// widget and gadget are Go CLIs' modules, and script an npm CLI's.
	widget = "modules/a/widget/cmd/widget"
	gadget = "modules/a/gadget/cmd/gadget"
	script = "modules/a/script/cmd/script"
)

// record returns the record of a CLI of framework, installed by install.
func record(framework, install string) string {
	return "cli:\n  repo: github.com/a/b\n  pkg: cmd/b\nframework:\n  " + framework +
		"\ninstall:\n  " + install + "\n"
}

// workspace returns a tree with a cobra CLI, one of neither framework, and one npm
// installs.
func workspace() tree.Files {
	const wolfi, flag = "wolfi:\n    apk: b\n    binPath: /usr/bin/b", "flag: {}"

	return tree.Files{
		widget + recorded: record("cobra:\n    depth: 1", wolfi),
		gadget + recorded: record(flag, wolfi),
		script + recorded: record(flag, "npm:\n    package: b"),
	}
}

// Judge examines every record, asks for the framework of each Go CLI and of no npm
// one, and finds each record that names another.
func TestJudge(t *testing.T) {
	for name, tc := range map[string]struct {
		uses map[string]string
		want []checks.Finding
	}{
		"each as recorded": {map[string]string{widget: cobra, gadget: cli.Flag}, nil},
		"each another": {map[string]string{widget: cli.Flag, gadget: "kingpin"}, []checks.Finding{
			{
				URI: gadget + recorded, Rule: differs,
				Message: "records flag, but cmd/b imports kingpin" + again,
			},
			{
				URI: widget + recorded, Rule: differs,
				Message: "records cobra, but cmd/b imports none of cobra, kingpin and kong" + again,
			},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			var (
				mu    sync.Mutex
				asked []string
			)

			got, err := frameworks.Judge(t.Context(), workspace(),
				func(_ context.Context, module string) (string, error) {
					mu.Lock()
					defer mu.Unlock()

					asked = append(asked, module)

					return tc.uses[module], nil
				})
			if err != nil {
				t.Fatal(err)
			}

			slices.Sort(asked)

			if !slices.Equal(asked, []string{gadget, widget}) {
				t.Errorf("it asked for the framework of %q", asked)
			}

			want := []string{gadget + recorded, script + recorded, widget + recorded}
			if !slices.Equal(got.Examined, want) {
				t.Errorf("it examined %q, want %q", got.Examined, want)
			}

			if !slices.Equal(got.Found, tc.want) {
				t.Errorf("it found %+v, want %+v", got.Found, tc.want)
			}
		})
	}
}

// A record that can't be read and a framework that can't be found are no verdict:
// Judge fails, and names the record.
func TestJudgeFails(t *testing.T) {
	unread := workspace()
	unread[widget+recorded] = cli.Header + "cli: [\n"

	for name, tc := range map[string]struct {
		source tree.Files
		err    error
	}{
		"a record that is no YAML": {unread, nil},
		"a CLI not listed":         {workspace(), errors.New("not listed")},
	} {
		got, err := frameworks.Judge(t.Context(), tc.source,
			func(_ context.Context, module string) (string, error) {
				if module == widget {
					return "", tc.err
				}

				return cli.Flag, nil
			})
		if err == nil || !strings.HasPrefix(err.Error(), widget+recorded+": ") {
			t.Errorf("%s: Judge = %+v, %v; want an error that names the record", name, got, err)
		}
	}
}
