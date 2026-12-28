// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/iancoleman/strcase"

	daggerflag "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/flag"

	"dagger/cobra-generate/internal/dagger"
)

// Kinds of value a flag takes, which decide its argument's Go type.
const (
	kindBool      = "bool"
	kindString    = "string"
	kindInt       = "int"
	kindStrings   = "strings"
	kindFile      = "file"
	kindDirectory = "directory"
	// Secret material, never a command-line value or a cached File: set in the
	// environment variable the flag's Env names, or, with none, a file such as
	// a private key, mounted for the flag to take its path.
	kindSecret = "secret"
)

// Cobra's completion directives, ShellCompDirectiveFilterFileExt and
// ShellCompDirectiveFilterDirs, which MarkFlagFilename and MarkFlagDirname set.
const (
	directiveFilterFileExt = 8
	directiveFilterDirs    = 16
)

// cobraHelp is the name of Cobra's built-in help command and --help flag.
const cobraHelp = "help"

// printedTrue is true as --help prints a boolean default, and as Go source.
const printedTrue = "true"

// flag is one flag of a subcommand, as its --help and __complete describe it.
type flag struct {
	Name    string   // e.g. "dry-run", without the dashes
	Usage   string   // its help text
	Kind    string   // one of the kind constants
	Many    bool     // whether it takes a list, passed once per element
	Default string   // the default --help prints, as Go source for its kind
	Values  []string // the values __complete offers, if any
	Param   string   // Go parameter name
	// Env is the environment variable a secret flag is set in, "" when it is
	// mounted as a file.
	Env string
	// LeftOut is whether the bindings leave it out, as one that may take a
	// secret only on the command line, which Dagger records.
	LeftOut bool
}

// boolValues follow a boolean flag's name in the --help of a pflag that prints
// the values it takes. An earlier pflag prints nothing there.
const boolValues = "[=true|false]"

// numberTypes are pflag's type words for whole numbers.
var numberTypes = []string{
	"int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64",
	"count",
}

// usageLine matches one line of pflag's FlagUsages: an optional shorthand, the
// long name, an optional type word, an optional [=value] it takes when given
// none, then at least two spaces and the usage.
var usageLine = regexp.MustCompile(
	`^\s+(?:-\w, )?--(\w[\w.-]*)(?: ([^\s\[]+))?(\[=[^\]]*\])?(?:\s{2,}(.*))?$`)

// defaultValue matches the default pflag appends to a flag's usage.
var defaultValue = regexp.MustCompile(` \(default (.*)\)$`)

// templateLine matches a flag as kubectl's help template prints it, which
// cosign and other CLIs use: an optional shorthand, the long name and its
// default, with the usage on the next line, indented by a tab.
var templateLine = regexp.MustCompile(`^\s+(?:-\w, )?--(\w[\w.-]*)=(.*):$`)

// secretPhrase matches, as whole words and case aside, what a usage says a
// flag's value is, when that is secret material, or "public key", which names
// material that is not.
var secretPhrase = regexp.MustCompile(
	`(?i)\b(public key|private key|password|passphrase|token|secret|credential)s?\b`)

// namesSecret reports whether usage, a file flag's, names secret material: a
// private key, password, passphrase, token, secret or credential. The phrase it
// names first decides, so "path to the public key file, KMS URI or Kubernetes
// Secret" names a public key, not a secret.
func namesSecret(usage string) bool {
	m := secretPhrase.FindStringSubmatch(usage)

	return len(m) > 1 && !strings.EqualFold(m[1], "public key")
}

// parseHelp returns the flags in the "Flags:" section of a subcommand's --help,
// without --help itself, as pflag prints them or kubectl's help template does.
// Global flags belong to the root command and are left out: every subcommand
// would repeat them.
func parseHelp(help string) []flag {
	var flags []flag

	in := false

	for line := range strings.SplitSeq(help, "\n") {
		var heading bool
		if in, heading = flagsSection(line, in); heading || !in {
			continue
		}

		flags = parseFlagLine(flags, line)
	}

	return flags
}

// flagsSection reports whether line is in the "Flags:" section, given whether
// the line before it was, and whether line is that section's heading.
func flagsSection(line string, in bool) (inSection, heading bool) {
	switch {
	case strings.TrimSpace(line) == "Flags:":
		return true, true
	case in && line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t"):
		// The next section, such as "Global Flags:".
		return false, false
	}

	return in, false
}

// parseFlagLine reads one line of the "Flags:" section into flags: a flag as
// kubectl's template or pflag prints it, or the usage of the flag the template
// printed last, and returns flags with it.
func parseFlagLine(flags []flag, line string) []flag {
	if t := templateLine.FindStringSubmatch(line); t != nil {
		if t[1] != cobraHelp {
			flags = append(flags, templateFlag(t[1], t[2]))
		}

		return flags
	}

	// The usage of the flag kubectl's template printed last.
	if strings.HasPrefix(line, "\t") && len(flags) > 0 && flags[len(flags)-1].Usage == "" {
		flags[len(flags)-1].Usage = strings.TrimSpace(line)

		return flags
	}

	m := usageLine.FindStringSubmatch(line)
	if len(m) == 0 || m[1] == cobraHelp {
		return flags
	}

	return append(flags, usageFlag(m))
}

// walkedFlags gives each of cmds, commands of bin walked elsewhere, the flags of
// flags that are its own, each entry its verbs, a tab and the flag as pflag
// prints it. It fails for an entry that is no flag of one of cmds.
func walkedFlags(bin string, cmds []command, flags []string) error {
	at := map[string]*command{}
	for i := range cmds {
		at[strings.Join(cmds[i].Path, " ")] = &cmds[i]
	}

	for _, entry := range flags {
		verbs, line, _ := strings.Cut(entry, "\t")

		m := usageLine.FindStringSubmatch("  " + line)
		if len(m) == 0 {
			return fmt.Errorf("flag %q: want verbs, a tab and a flag as pflag prints it", entry)
		}

		c, ok := at[strings.Join(strings.Fields(verbs), " ")]
		if !ok {
			return fmt.Errorf("flag %q: %s has no command %q", entry, bin, verbs)
		}

		f := usageFlag(m)
		typeSecret(&f)

		c.Flags = append(c.Flags, f)
	}

	for i := range cmds {
		if err := params(cmds[i].Flags); err != nil {
			return fmt.Errorf("%s %s: %w", bin, strings.Join(cmds[i].Path, " "), err)
		}
	}

	return nil
}

// usageFlag returns the flag of m, a match of usageLine, typed by its type
// word, with the default pflag appends to its usage.
func usageFlag(m []string) flag {
	f := flag{Name: m[1], Usage: strings.TrimSpace(m[4])}

	if d := defaultValue.FindStringSubmatch(f.Usage); d != nil {
		f.Usage = strings.TrimSuffix(f.Usage, d[0])
		f.Default = d[1]
	}

	f.Kind, f.Many = usageKind(m[2], m[3])
	f.Default = goDefault(f.Kind, f.Many, f.Default)

	return f
}

// usageKind returns the kind of a flag pflag prints with typeWord, and
// whether it takes a list; noValue is the [=value] it takes when given none.
func usageKind(typeWord, noValue string) (kind string, many bool) {
	switch {
	case typeWord == "" && (noValue == "" || noValue == boolValues):
		return kindBool, false
	case slices.Contains(numberTypes, typeWord):
		return kindInt, false
	case strings.HasSuffix(typeWord, "Slice") || strings.HasSuffix(typeWord, "Array") ||
		typeWord == "strings" || strings.HasPrefix(typeWord, "stringTo"):
		return kindStrings, true
	default:
		// string, duration, ip and the names a usage backquotes all take text.
		return kindString, false
	}
}

// templateFlag returns the flag kubectl's help template prints as
// --name=printed, typed by its default's form, since the template prints no
// type: quoted is text, true or false a boolean, [] a list, a whole number a
// number, and anything else text.
func templateFlag(name, printed string) flag {
	f := flag{Name: name}

	unquoted, quoted := strings.CutPrefix(printed, "'")
	if quoted {
		unquoted, quoted = strings.CutSuffix(unquoted, "'")
	}

	_, number := strconv.Atoi(printed)

	switch {
	case quoted:
		f.Kind, printed = kindString, strconv.Quote(unquoted)
	case printed == printedTrue || printed == "false":
		f.Kind = kindBool
	case strings.HasPrefix(printed, "["):
		f.Kind, f.Many = kindStrings, true
	case number == nil:
		f.Kind = kindInt
	default:
		f.Kind, printed = kindString, strconv.Quote(printed)
	}

	f.Default = goDefault(f.Kind, f.Many, printed)

	return f
}

// goDefault returns printed, the default --help prints, as Go source for kind,
// or "" when the flag's zero value is its default.
func goDefault(kind string, many bool, printed string) string {
	switch {
	case many || printed == "" || printed == "[]":
		return ""
	case kind == kindBool:
		if printed == printedTrue {
			return printedTrue
		}
	case kind == kindInt:
		if n, err := strconv.Atoi(printed); err == nil && n != 0 {
			return strconv.Itoa(n)
		}
	default:
		if s, err := strconv.Unquote(printed); err == nil {
			printed = s
		}

		if printed != "" {
			return strconv.Quote(printed)
		}
	}

	return ""
}

// applyCompletion types f from what `__complete <path> --<flag> ""` printed: a
// file or directory flag by its directive, and the values it offers, if any.
// A file whose usage names secret material is a secret. The default directive,
// 0, says nothing about a flag, so it is never read as a file.
func applyCompletion(f *flag, stdout string) {
	var values []string

	directive := 0

	for line := range strings.SplitSeq(strings.TrimSpace(stdout), "\n") {
		value, _, _ := strings.Cut(line, "\t")
		value = strings.TrimSpace(value)

		if d, ok := strings.CutPrefix(value, ":"); ok {
			if n, err := strconv.Atoi(d); err == nil {
				directive = n
			}

			break
		}

		if value != "" {
			values = append(values, value)
		}
	}

	switch {
	case directive&directiveFilterDirs != 0:
		f.Kind, f.Default = kindDirectory, ""
	case directive&directiveFilterFileExt != 0 && namesSecret(f.Usage):
		f.Kind, f.Default = kindSecret, ""
	case directive&directiveFilterFileExt != 0:
		// Here what it printed is the file extensions, not values.
		f.Kind, f.Default = kindFile, ""
	default:
		f.Values = values
	}
}

// packageJSON is the name of encoding/json, which the dispatch code Dagger's Go
// SDK generates imports.
const packageJSON = "json"

// reserved are the names no parameter may take: those the generated methods
// use for their own variables, the packages commands.gen.go imports, and the
// packages and variables of the dispatch code Dagger's Go SDK generates, whose
// function bodies declare each parameter as a local variable, so a parameter
// named json hides encoding/json there.
var reserved = []string{
	"ctx", "cmd", "err", "v", "m", "n", "strconv",
	"bytes", "context", "core", "dagger", packageJSON, "fmt", "querybuilder", "gqlerror", "otel",
	"resource", "trace", "io", "os", "filepath", "regexp", "semconv", "sort", "strings",
	"telemetry", "parent", "parentJSON", "parentName", "fnName", "inputArgs",
}

// params sets each flag's Go parameter name, lowerCamelCase of its name, with
// "Flag" appended to one that is a Go keyword or reserved, or whose own flag
// Dagger's CLI has taken, and fails when two flags would share one.
func params(flags []flag) error {
	seen := map[string]string{}

	for i := range flags {
		p := strcase.ToLowerCamel(strings.ReplaceAll(flags[i].Name, ".", "-"))
		if token.IsKeyword(p) || slices.Contains(reserved, p) || daggerflag.Taken(p) {
			p += "Flag"
		}

		if other, ok := seen[p]; ok {
			return fmt.Errorf("flags --%s and --%s would share the parameter %s",
				other, flags[i].Name, p)
		}

		seen[p] = flags[i].Name
		flags[i].Param = p
	}

	return nil
}

// batchMarker separates the output of each command a batch runs.
const batchMarker = "\n--- cobra-generate batch ---\n"

// batch runs every command in cmds in one exec of ctr, its shell running each
// in turn, and returns what each printed on stdout, in order. A command's
// status and stderr are ignored: one that fails prints nothing useful, which
// its caller reads as nothing found.
func batch(ctx context.Context, ctr *dagger.Container, cmds [][]string) ([]string, error) {
	if len(cmds) == 0 {
		return nil, nil
	}

	var script strings.Builder

	for _, args := range cmds {
		quoted := make([]string, len(args))
		for i, a := range args {
			quoted[i] = shellQuote(a)
		}

		fmt.Fprintf(&script, "printf '%%s' %s; %s </dev/null 2>/dev/null || true\n",
			shellQuote(batchMarker), strings.Join(quoted, " "))
	}

	stdout, err := ctr.WithExec([]string{"sh", "-c", script.String()}).Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("batch of %d commands: %w", len(cmds), err)
	}

	outs := strings.Split(stdout, batchMarker)
	// What comes before the first marker is empty.
	outs = outs[1:]

	if len(outs) != len(cmds) {
		return nil, fmt.Errorf("batch of %d commands printed %d outputs", len(cmds), len(outs))
	}

	return outs, nil
}

// shellQuote quotes s for sh as one word, newlines included.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
