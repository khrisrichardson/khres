// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"slices"
	"strings"
)

// secretVariable matches the environment variable a flag's usage says the
// tool reads the same value from, as "(overrides AWS_ACCESS_KEY_ID)" or "(or
// set GITHUB_TOKEN)" says it, the first when it names several, as
// "HUGGINGFACE_TOKEN/HF_TOKEN" does.
var secretVariable = regexp.MustCompile(
	`\((?:overrides|or set) ([A-Z][A-Z0-9_]*)(?:/[A-Z][A-Z0-9_]*)*\)`)

// fileAlternative matches a usage that says the value may be given as a file
// too, a form the tool's record decides, not its help.
var fileAlternative = regexp.MustCompile(`(?i)\bfile\b`)

// secretWords are the last words of the names of flags that take a secret.
var secretWords = []string{"auth", "credentials", "passphrase", "password", "secret", "token"}

// typeSecret makes f a secret when it takes text that its usage says the tool
// also reads from an environment variable, and says no file may hold it
// instead. Text it does not make a secret, under a name that ends in a secret's
// word, is left out of the bindings: it may take a secret on the command line,
// and a caller must not learn that from a leak. The tool's record says
// otherwise for one that takes none, as a name alone cannot. Its usage does not
// say so either: "namespace of the secret" takes none.
func typeSecret(f *flag) {
	if f.Kind != kindString && f.Kind != kindStrings {
		return
	}

	// A variable holds one value, so a list is never set in one.
	if m := secretVariable.FindStringSubmatch(f.Usage); m != nil && !f.Many &&
		!fileAlternative.MatchString(f.Usage) {
		f.Kind, f.Env, f.Default, f.Values = kindSecret, m[1], "", nil

		return
	}

	words := strings.Split(f.Name, "-")
	f.LeftOut = slices.Contains(secretWords, words[len(words)-1])
}
