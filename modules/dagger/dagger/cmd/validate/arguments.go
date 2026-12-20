// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/secret"

	"dagger.io/dagger/core"

	"dagger/dagger-validate/internal/dagger/clients/shfmt"
	"dagger/dagger-validate/internal/dagger/clients/syft"
)

// argumentsPrinter is an entrypoint that prints what it was run with in place
// of a CLI: each argument, the contents of a file one names, the entries of a
// directory one names, whether a file one names holds $TOKEN, and whether
// $TOKEN is set. It never prints $TOKEN, which Dagger would hide, but says when
// an argument is $TOKEN itself.
var argumentsPrinter = []string{"/bin/sh", "-c", `
for a; do
	printf 'argument %s\n' "$a"
	if [ -n "$TOKEN" ] && [ "$a" = "$TOKEN" ]; then echo 'a secret in the arguments'; fi
	if [ -f "$a" ] && [ "$(cat "$a")" = "$TOKEN" ]; then echo 'a secret file'
	elif [ -f "$a" ]; then printf 'file %s\n' "$(cat "$a")"
	elif [ -d "$a" ]; then printf 'directory %s\n' "$(ls "$a")"; fi
done
if [ -n "$TOKEN" ]; then echo 'TOKEN set'; fi`, "sh"}

// passedArguments is what argumentsPrinter prints when it is passed a file
// after -f, a directory as a positional argument, a secret as a file after
// --token-file and the same secret as TOKEN, after the arguments before.
func passedArguments(before ...string) string {
	var b strings.Builder
	for _, a := range before {
		b.WriteString("argument " + a + "\n")
	}

	// Each value is mounted at its position in the arguments: the file's after
	// those before, the directory's after the file and its flag, and the
	// secret's after the directory.
	n := len(before)
	fmt.Fprintf(&b, "argument -f\nargument /arguments/%d/%s\nfile %s\n", n, formattedScript,
		strings.TrimSpace(formattedContents))
	fmt.Fprintf(&b, "argument /arguments/%d\ndirectory %s\n", n+2, formattedScript)
	fmt.Fprintf(&b, "argument --token-file\nargument /run/secrets/%d\na secret file\n", n+3)
	b.WriteString("TOKEN set\n")

	return b.String()
}

// formattedContents is formattedScript's contents, which shfmt leaves as they are.
const formattedContents = "echo b\n"

// Arguments fails when a tool module passes its CLI a file or secret wrongly.
//
// It must pass a File or Directory mounted, by its path, and a Secret by a
// mounted file's path or in the environment, never on the command line: a
// caller hands a tool module the value itself, identified by its content,
// rather than a path it must arrange to exist in the CLI's container. It runs
// each template's module with an entrypoint that prints what it was given:
// shfmt, from the flag template, and syft's scan, from the subcommand
// template, each passed a file, a directory, a secret as a file and the same
// secret in the environment. Then it runs shfmt itself on a file passed by its
// path, which it prints formatted, so a real CLI reads what was mounted.
//
// +check
func (*DaggerValidate) Arguments(ctx context.Context) error {
	file := core.NewDirectory().WithNewFile(formattedScript, formattedContents).
		File(formattedScript)
	dir := core.NewDirectory().WithFile(formattedScript, file)
	token := secret.New("arguments-token", []byte("planted"), "planted-token")

	flagCLI := shfmt.New(shfmt.ShfmtOpts{Args: []string{"-l"}})
	flagCLI = flagCLI.WithCtr(flagCLI.Ctr().WithEntrypoint(argumentsPrinter))

	printed, err := flagCLI.WithFile("-f", file).WithDirectory("", dir).
		WithSecretFile("--token-file", token).WithSecretVariable("TOKEN", token).
		Run(ctx)
	if err != nil {
		return fmt.Errorf("shfmt: %w", err)
	}

	var wrong []string
	if want := passedArguments("-l"); printed != want {
		wrong = append(wrong, fmt.Sprintf("shfmt was given:\n%s\nwant:\n%s", printed, want))
	}

	subcommands := syft.New()
	subcommands = subcommands.WithCtr(subcommands.Ctr().WithEntrypoint(argumentsPrinter))

	printed, err = subcommands.Scan().WithFile("-f", file).WithDirectory("", dir).
		WithSecretFile("--token-file", token).WithSecretVariable("TOKEN", token).
		Stdout(ctx)
	if err != nil {
		return fmt.Errorf("syft scan: %w", err)
	}

	// The verb is passed before the arguments, but numbers no path.
	if want := "argument scan\n" + passedArguments(); printed != want {
		wrong = append(wrong, fmt.Sprintf("syft scan was given:\n%s\nwant:\n%s", printed, want))
	}

	unformatted := core.NewDirectory().
		WithNewFile(unformattedScript, "if true;then\necho a\nfi\n").
		File(unformattedScript)

	formatted, err := shfmt.New().WithFile("", unformatted).Run(ctx)
	if err != nil {
		return fmt.Errorf("shfmt: %w", err)
	}

	if want := "if true; then\n\techo a\nfi\n"; formatted != want {
		wrong = append(wrong, fmt.Sprintf("shfmt printed %q for %s; want %q",
			formatted, unformattedScript, want))
	}

	if len(wrong) > 0 {
		return fmt.Errorf("these tool modules pass their CLI arguments wrongly:\n%s",
			strings.Join(wrong, "\n"))
	}

	return nil
}
