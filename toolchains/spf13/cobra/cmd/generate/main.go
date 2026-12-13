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
) (*dagger.File, error) {
	var cmds []command
	if err := walk(ctx, ctr, bin, nil, depth, map[string]bool{}, &cmds); err != nil {
		return nil, err
	}

	return render(bin, typeName, cobraGenerator, cmds)
}

// Render returns commands.gen.go for a CLI whose command tree was walked
// elsewhere, such as by alecthomas/kingpin/cmd/generate, so every generator
// shares one template.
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
) (*dagger.File, error) {
	cmds := make([]command, 0, len(commands))
	for _, entry := range commands {
		verbs, short, _ := strings.Cut(entry, "\t")
		cmds = append(cmds, command{Path: strings.Fields(verbs), Short: strings.TrimSpace(short)})
	}

	return render(bin, typeName, generator, cmds)
}

// render turns a walked command tree into commands.gen.go.
func render(bin, typeName, generator string, cmds []command) (*dagger.File, error) {
	src, err := renderSource(bin, typeName, generator, cmds)
	if err != nil {
		return nil, err
	}

	return core.NewDirectory().WithNewFile("commands.gen.go", src).File("commands.gen.go"), nil
}

// renderSource turns a walked command tree into gofmt-ed Go source.
func renderSource(bin, typeName, generator string, cmds []command) (string, error) {
	// A verb with children becomes a namespace; the rest are top-level methods.
	parents := map[string]bool{}

	for _, c := range cmds {
		if len(c.Path) > 1 {
			parents[c.Path[0]] = true
		}
	}

	var leaves []command

	groups := map[string][]command{}

	for _, c := range cmds {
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
	byPath := func(a, b command) int {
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

	var buf bytes.Buffer

	err := tmpl.Execute(&buf, map[string]any{
		"Bin":       bin,
		"Type":      typeName,
		"Generator": generator,
		"Leaves":    leaves,
		"Names":     names,
		"Groups":    groups,
		"Parent":    parentField,
		// A CLI with no subcommands runs as itself, so its one binding is its
		// root command.
		"Root": len(cmds) == 0,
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

// walk lists the subcommands under path and recurses into each one.
func walk(
	ctx context.Context,
	ctr *dagger.Container,
	bin string,
	path []string,
	depth int,
	seen map[string]bool,
	out *[]command,
) error {
	if len(path) >= depth {
		return nil
	}

	args := append(append([]string{bin, "__complete"}, path...), "")

	stdout, err := ctr.WithExec(args).Stdout(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}

	for verb, short := range completions(stdout) {
		// Copy, so sibling paths never share a backing array.
		next := append(append([]string{}, path...), verb)

		key := strings.Join(next, " ")
		if seen[key] {
			continue
		}

		seen[key] = true

		*out = append(*out, command{Path: next, Short: short})
		if err := walk(ctx, ctr, bin, next, depth, seen, out); err != nil {
			return err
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
				verb == "help" || verb == "completion" {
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
	"firstVerb": func(c command) string { return c.Path[0] },
}).Parse(`// Code generated by {{.Generator}}; DO NOT EDIT.

package main
{{$t := .Type}}{{$bin := .Bin}}{{if .Names}}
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
// {{.Short}}{{end}}
func (n *{{$ns}}) {{.Name}}() *{{$t}}Command {
	return New{{$t}}Command(n.{{$.Parent}}, "{{index .Path 0}}").WithExec([]string{ {{- /* wrap */ -}}
		{{range rest .Path}}"{{.}}", {{end}} })
}
{{end}}{{end}}
// --- Top-Level Commands ---
{{if .Root}}
// Root prepares the "{{$bin}}" command itself, as {{$bin}} has no subcommands.
func (m *{{$t}}) Root() *{{$t}}Command {
	return New{{$t}}Command(m, "")
}
{{end}}{{range .Leaves}}
// {{.Name}} prepares the "{{$bin}} {{index .Path 0}}" command.{{if .Short}}
// {{.Short}}{{end}}
func (m *{{$t}}) {{.Name}}() *{{$t}}Command {
	return New{{$t}}Command(m, "{{index .Path 0}}")
}
{{end}}`))
