// Package main is a Dagger module that writes bindings for a Cobra CLI: one
// method per subcommand, or one for the root command of a CLI with none,
// discovered by walking the CLI's hidden __complete
// command inside the tool's own pinned image.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"bytes"
	"context"
	"fmt"
	"go/format"
	"iter"
	"maps"
	"slices"
	"strings"
	"text/template"

	"dagger/cobra-generate/internal/dagger"

	"github.com/iancoleman/strcase"

	"dagger.io/dagger/core"
)

// cobraGenerator is the generator Commands names in the generated file's header,
// as module/function, as a check names it.
const cobraGenerator = "cobra-generate/commands"

// parentField is the field of a namespace type that holds its parent module.
const parentField = "M"

// CobraGenerate walks Cobra CLIs and renders their Dagger command bindings.
type CobraGenerate struct{}

// command is one subcommand found by the walk.
type command struct {
	Path      []string // e.g. ["fn", "run"]
	Short     string   // one-line help from __complete
	Name      string   // Go method name
	Namespace string   // Go type for the parent verb, when nested
	Flags     []flag   // its own flags, one optional argument each
	LeftOut   []string // the flags it has no argument for, with their dashes
}

// Commands walks a Cobra CLI and returns commands.gen.go for its Dagger module.
//
// Example:
//
//	dagger call commands --ctr=registry.k8s.io/kustomize/kustomize:v5.8.3 \
//	  --bin=kustomize --type=Kustomize export --path=commands.gen.go
func (*CobraGenerate) Commands(
	ctx context.Context,
	// Container with the CLI on its PATH, usually the tool's pinned image.
	ctr *dagger.Container,
	// The CLI binary, e.g. "kustomize".
	bin string,
	// Go type of the module, e.g. "Kustomize". Methods hang off *Type, and each
	// returns *{Type}Command built by New{Type}Command(m, verb), which the module
	// defines by hand.
	typeName string,
	// How many verbs deep to walk, e.g. 3 for "kustomize edit add resource".
	// +optional
	// +default=3
	depth int,
	// The Dagger module's name, e.g. "kustomize", which the bindings import
	// its generated dagger package by when a flag takes a file or directory.
	// +optional
	module string,
	// The types the tool's record sets for flags whose type the CLI does not
	// declare, or declares wrong, each "[verbs ]--flag=Type[:ENV]", Type one
	// of String, File, Directory, Secret or None, and ENV the variable a Secret
	// is set in, such as "sign --key=Secret": a Secret with none is mounted as a
	// file whose path the flag takes, and None leaves the flag out, as one that
	// takes a secret only on the command line.
	// +optional
	types []string,
) (*dagger.File, error) {
	sets, err := parseTypes(types)
	if err != nil {
		return nil, err
	}

	cmds, err := walk(ctx, ctr, bin, depth)
	if err != nil {
		return nil, err
	}

	// A CLI with no subcommands is bound by its root command, which has no
	// path, so its flags are read too.
	if len(cmds) == 0 {
		cmds = []command{{}}
	}

	if err := discoverFlags(ctx, ctr, bin, cmds); err != nil {
		return nil, err
	}

	if err := applyTypes(bin, cmds, sets); err != nil {
		return nil, err
	}

	return render(bin, typeName, module, cobraGenerator, cmds)
}

// Render returns commands.gen.go for a CLI whose command tree was walked
// elsewhere, such as by alecthomas/kingpin/cmd/generate, so every generator
// shares one template.
//
// It types a flag as Commands does one the CLI completes no value of: a flag
// that may take a secret on the command line gets no argument unless types says
// what it takes.
func (*CobraGenerate) Render(
	// The CLI binary, e.g. "trufflehog".
	bin string,
	// Go type of the module, e.g. "Trufflehog".
	typeName string,
	// One entry per subcommand: its verbs separated by spaces, a tab, then its
	// one-line help, e.g. "analyze github\tAnalyze a GitHub token".
	commands []string,
	// The generator named in the file header, as module/function.
	// +optional
	// +default="cobra-generate/render"
	generator string,
	// The Dagger module's name, e.g. "trufflehog", as Commands takes it.
	// +optional
	module string,
	// The subcommands' own flags, one entry each: the subcommand's verbs separated
	// by spaces, a tab, then the flag as pflag's help prints it, on one line, e.g.
	// "analyze github\t--depth int   Levels to read (default 3)".
	// +optional
	flags []string,
	// The types the tool's record sets for flags, as Commands takes them.
	// +optional
	types []string,
) (*dagger.File, error) {
	sets, err := parseTypes(types)
	if err != nil {
		return nil, err
	}

	cmds := make([]command, 0, len(commands))
	for _, entry := range commands {
		verbs, short, _ := strings.Cut(entry, "\t")
		cmds = append(cmds, command{Path: strings.Fields(verbs), Short: strings.TrimSpace(short)})
	}

	if err := walkedFlags(bin, cmds, flags); err != nil {
		return nil, err
	}

	if err := applyTypes(bin, cmds, sets); err != nil {
		return nil, err
	}

	return render(bin, typeName, module, generator, cmds)
}

// render turns a walked command tree into commands.gen.go.
func render(bin, typeName, module, generator string, cmds []command) (*dagger.File, error) {
	src, err := renderSource(bin, typeName, module, generator, cmds)
	if err != nil {
		return nil, err
	}

	return core.NewDirectory().WithNewFile("commands.gen.go", src).File("commands.gen.go"), nil
}

// renderSource turns a walked command tree into gofmt-ed Go source. A command
// with no path is the root command, bound as Root when there is no other.
func renderSource(bin, typeName, module, generator string, cmds []command) (string, error) {
	cmds = slices.Clone(cmds)
	root := command{Name: "Root"}

	for i := range cmds {
		leaveOut(&cmds[i])

		if len(cmds[i].Path) == 0 {
			root.Flags, root.LeftOut = cmds[i].Flags, cmds[i].LeftOut
		}
	}

	cmds = slices.DeleteFunc(cmds, func(c command) bool { return len(c.Path) == 0 })

	// A verb with children becomes a namespace; the rest are top-level methods.
	parents := map[string]bool{}

	for _, c := range cmds {
		if len(c.Path) > 1 {
			parents[c.Path[0]] = true
		}
	}

	var leaves []*command

	groups := map[string][]*command{}

	for i := range cmds {
		c := &cmds[i]

		switch {
		case len(c.Path) == 1 && !parents[c.Path[0]]:
			c.Name = strcase.ToCamel(strings.Join(c.Path, " "))
			leaves = append(leaves, c)
		case len(c.Path) > 1:
			c.Namespace = strcase.ToCamel(c.Path[0])
			c.Name = strcase.ToCamel(strings.Join(c.Path[1:], " "))
			groups[c.Namespace] = append(groups[c.Namespace], c)
		}
	}

	// Sort everything, so the output does not depend on the order the CLI listed
	// its subcommands in.
	byPath := func(a, b *command) int {
		return strings.Compare(strings.Join(a.Path, " "), strings.Join(b.Path, " "))
	}
	slices.SortFunc(leaves, byPath)

	names := slices.Sorted(maps.Keys(groups))
	for _, ns := range names {
		slices.SortFunc(groups[ns], byPath)

		for _, c := range groups[ns] {
			// Each namespace keeps its parent in the field M, which a method
			// may not shadow.
			if c.Name == parentField {
				return "", fmt.Errorf("%s %s: method %s.%s would shadow the field %s",
					bin, strings.Join(c.Path, " "), ns, c.Name, parentField)
			}
		}
	}

	pkgs, err := imports(module, append(slices.Clone(cmds), root))
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer

	err = tmpl.Execute(&buf, map[string]any{
		"Bin":       bin,
		"Type":      typeName,
		"Generator": generator,
		"Leaves":    leaves,
		"Names":     names,
		"Groups":    groups,
		"Parent":    parentField,
		// A CLI with no subcommands runs as itself, so its one binding is its
		// root command.
		"Root":    len(cmds) == 0,
		"RootCmd": &root,
		"Imports": pkgs,
	})
	if err != nil {
		return "", fmt.Errorf("render: %w", err)
	}

	src, err := format.Source(buf.Bytes())
	if err != nil {
		return "", fmt.Errorf("gofmt generated code: %w", err)
	}

	return string(src), nil
}

// walk lists the subcommands of bin, depth verbs deep, running every
// __complete call of one level in one exec.
func walk(ctx context.Context, ctr *dagger.Container, bin string, depth int) ([]command, error) {
	var cmds []command

	seen := map[string]bool{}
	level := [][]string{nil}

	for range depth {
		calls := make([][]string, len(level))
		for i, path := range level {
			calls[i] = append(append([]string{bin, "__complete"}, path...), "")
		}

		outs, err := batch(ctx, ctr, calls)
		if err != nil {
			return nil, err
		}

		var next [][]string

		for i, path := range level {
			for verb, short := range completions(outs[i]) {
				// Copy, so sibling paths never share a backing array.
				sub := append(append([]string{}, path...), verb)

				key := strings.Join(sub, " ")
				if seen[key] {
					continue
				}

				seen[key] = true

				cmds = append(cmds, command{Path: sub, Short: short})
				next = append(next, sub)
			}
		}

		level = next
	}

	return cmds, nil
}

// discoverFlags reads each command's flags from its --help, in one exec, then
// types each flag that takes a value from `__complete <path> --<flag> ""`, in
// another, and each that takes a secret from its usage. A CLI with no
// subcommands is bound by its root, whose flags are read instead, into a
// command with no path that render binds as Root.
func discoverFlags(ctx context.Context, ctr *dagger.Container, bin string, cmds []command) error {
	if len(cmds) == 0 {
		return nil
	}

	helps := make([][]string, len(cmds))
	for i, c := range cmds {
		helps[i] = append(append([]string{bin}, c.Path...), "--help")
	}

	outs, err := batch(ctx, ctr, helps)
	if err != nil {
		return err
	}

	type at struct{ cmd, flag int }

	var (
		calls [][]string
		where []at
	)

	for i := range cmds {
		cmds[i].Flags = parseHelp(outs[i])
		if err = params(cmds[i].Flags); err != nil {
			return fmt.Errorf("%s %s: %w", bin, strings.Join(cmds[i].Path, " "), err)
		}

		for j := range cmds[i].Flags {
			f := &cmds[i].Flags[j]
			if f.Kind == kindBool {
				continue
			}

			call := append(append([]string{bin, "__complete"}, cmds[i].Path...), "--"+f.Name, "")
			calls = append(calls, call)
			where = append(where, at{i, j})
		}
	}

	outs, err = batch(ctx, ctr, calls)
	if err != nil {
		return err
	}

	for k, w := range where {
		applyCompletion(&cmds[w.cmd].Flags[w.flag], outs[k])
	}

	for i := range cmds {
		for j := range cmds[i].Flags {
			typeSecret(&cmds[i].Flags[j])
		}
	}

	return nil
}

// completions yields each subcommand and its one-line help from the output of a
// Cobra CLI's hidden __complete command.
func completions(stdout string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for line := range strings.SplitSeq(strings.TrimSpace(stdout), "\n") {
			// A subcommand with no short help is listed without the tab.
			verb, short, _ := strings.Cut(line, "\t")
			verb = strings.TrimSpace(verb)
			// Lines starting with ":" are Cobra's completion directives, and Cobra
			// also completes a command's required flags, which are not subcommands.
			if verb == "" || strings.HasPrefix(verb, ":") || strings.HasPrefix(verb, "-") ||
				verb == cobraHelp || verb == "completion" {
				continue
			}

			if !yield(verb, strings.TrimSpace(short)) {
				return
			}
		}
	}
}

var tmpl = template.Must(template.New("commands").Funcs(template.FuncMap{
	"join":      strings.Join,
	"rest":      func(p []string) []string { return p[1:] },
	"firstVerb": func(c *command) string { return c.Path[0] },
	"params":    parameters,
	"results":   results,
	"passing":   passing,
	"ctx":       takesContext,
}).Parse(`// Code generated by {{.Generator}}; DO NOT EDIT.

package main
{{if .Imports}}
import (
{{range .Imports}}{{.}}
{{end}})
{{end}}{{$t := .Type}}{{$bin := .Bin}}{{if .Names}}
// --- Namespaces ---
{{end}}{{range $ns := .Names}}
// {{$ns}} groups the "{{$bin}} {{index (index $.Groups $ns) 0 | firstVerb}}" subcommands.
type {{$ns}} struct {
	{{$.Parent}} *{{$t}}
}

// {{$ns}} returns the "{{$bin}} {{index (index $.Groups $ns) 0 | firstVerb}}" subcommands.
func (m *{{$t}}) {{$ns}}() *{{$ns}} {
	return &{{$ns}}{ {{- $.Parent}}: m}
}
{{range index $.Groups $ns}}
// {{.Name}} prepares the "{{$bin}} {{join .Path " "}}" command.{{if .Short}}
// {{.Short}}{{end}}{{if .LeftOut}}
//
// It has no argument for {{join .LeftOut " or "}}, which {{$bin}} takes only on
// the command line, where a secret would be recorded.{{end}}
func (n *{{$ns}}) {{.Name}}({{params .}}) {{results $t .}} {
{{- if .Flags}}
	cmd := New{{$t}}Command(n.{{$.Parent}}, "{{index .Path 0}}").WithExec([]string{ {{- /* wrap */ -}}
		{{range rest .Path}}"{{.}}", {{end}} })
{{passing .}}
	return cmd{{if ctx .}}, nil{{end}}
{{- else}}
	return New{{$t}}Command(n.{{$.Parent}}, "{{index .Path 0}}").WithExec([]string{ {{- /* wrap */ -}}
		{{range rest .Path}}"{{.}}", {{end}} })
{{- end}}
}
{{end}}{{end}}
// --- Top-Level Commands ---
{{if .Root}}
// Root prepares the "{{$bin}}" command itself, as {{$bin}} has no subcommands.{{if .RootCmd.LeftOut}}
//
// It has no argument for {{join .RootCmd.LeftOut " or "}}, which {{$bin}} takes only on
// the command line, where a secret would be recorded.{{end}}
func (m *{{$t}}) Root({{params .RootCmd}}) {{results $t .RootCmd}} {
{{- if .RootCmd.Flags}}
	cmd := New{{$t}}Command(m, "")
{{passing .RootCmd}}
	return cmd{{if ctx .RootCmd}}, nil{{end}}
{{- else}}
	return New{{$t}}Command(m, "")
{{- end}}
}
{{end}}{{range .Leaves}}
// {{.Name}} prepares the "{{$bin}} {{index .Path 0}}" command.{{if .Short}}
// {{.Short}}{{end}}{{if .LeftOut}}
//
// It has no argument for {{join .LeftOut " or "}}, which {{$bin}} takes only on
// the command line, where a secret would be recorded.{{end}}
func (m *{{$t}}) {{.Name}}({{params .}}) {{results $t .}} {
{{- if .Flags}}
	cmd := New{{$t}}Command(m, "{{index .Path 0}}")
{{passing .}}
	return cmd{{if ctx .}}, nil{{end}}
{{- else}}
	return New{{$t}}Command(m, "{{index .Path 0}}")
{{- end}}
}
{{end}}`))
