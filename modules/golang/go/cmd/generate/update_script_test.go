// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// shell names the shell the script runs in.
const shell = "sh"

// standInGo answers as the go command would in a module that requires a, b and held
// directly at v1.0.0. The v1.2.0 of a and b is younger than the cutoff and their v1.1.0 is
// not. It refuses the query that FAILS names, and any it does not know, such as one about
// held.
const standInGo = `#!/bin/sh
for last; do :; done
[ -z "$FAILS" ] || case $last in *"$FAILS"*) echo "$last: not found" >&2; exit 1 ;; esac
case "$1 $last" in
"env GOVERSION") echo go1.27.5 ;;
"mod "*) ;;
"list all") printf 'a v1.0.0\n\nheld v1.0.0\nb v1.0.0\n' ;;
"list b@upgrade")
	[ $# = 6 ] || exit 1
	printf '%s v1.2.0 2026-12-20T00:00:00Z\n' a b
	;;
"list "[ab]"@>v1.0.0") echo v1.1.0 ;;
"list "[ab]"@<v1.2.0") echo v1.1.0 2026-12-01T00:00:00Z ;;
"get "*) shift; echo "moved $*" ;;
*) echo "go $*: no such query" >&2; exit 1 ;;
esac
`

// The script moves every requirement to its newest release that is old enough, but for one
// the workspace holds, and fails when any query does, so that a host that does not answer
// never reads as nothing to move.
func TestUpdateScript(t *testing.T) {
	const moved = "moved a@v1.1.0 b@v1.1.0"

	shells := map[string][]string{shell: {shell}}
	// The shell of the image the script runs in, whose set -e differs from others'.
	if busybox, err := exec.LookPath("busybox"); err == nil {
		shells["busybox"] = []string{busybox, shell}
	}

	for name, fails := range map[string]string{
		"every query answered":       "",
		"the requirements not read":  "all",
		"the newest not found":       "@upgrade",
		"the oldest newer not found": "@>",
		"an older one not found":     "@<",
	} {
		for kind, run := range shells {
			t.Run(name+"/"+kind, func(t *testing.T) {
				out, err := runUpdate(t, run, fails, "")

				if failed := err != nil; failed != (fails != "") {
					t.Errorf("the script ended with %v:\n%s", err, out)
				}

				if got := strings.Contains(out, moved); got != (fails == "") {
					t.Errorf("printed %q: %t:\n%s", moved, got, out)
				}
			})
		}
	}
}

// A requirement that has a cutoff of its own is held to it, in its own module alone.
func TestUpdateScript_Ruled(t *testing.T) {
	const young, old = " 2026-12-25T00:00:00Z", " 2026-11-01T00:00:00Z"

	for ruled, want := range map[string]string{
		". a" + young:                   "moved a@v1.2.0 b@v1.1.0\n",
		". a" + young + "\n. b" + young: "moved a@v1.2.0 b@v1.2.0\n",
		"lib a" + young:                 "moved a@v1.1.0 b@v1.1.0\n",
		". b" + old:                     "moved a@v1.1.0\n",
	} {
		out, err := runUpdate(t, []string{shell}, "", ruled)
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("with %q the script ended with %v, want %q:\n%s", ruled, err, want, out)
		}
	}
}

// runUpdate runs the script with run on a module of the stand-in's, which refuses the
// query that fails names, and returns what it printed. ruled are the requirements with a
// cutoff of their own.
func runUpdate(t *testing.T, run []string, fails, ruled string) (string, error) {
	t.Helper()

	dir, bin := t.TempDir(), t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module m\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // the stand-in has to be executable
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(standInGo), 0o700); err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // the shell is one of the test's own
	cmd := exec.CommandContext(t.Context(), run[0], append(run[1:], "-c", updateScript)...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"FAILS=" + fails,
		"DAGGER_SDK_VERSION=",
		"GO_MODULES=.",
		"GO_LIBRARIES=",
		"GO_HELD=other\nheld",
		"GO_LIBRARY_FLOOR=1.26.0",
		"RELEASED_BEFORE=2026-12-10T00:00:00Z",
		"RULED_BEFORE=" + ruled,
	}

	out, err := cmd.CombinedOutput()

	return string(out), err
}
