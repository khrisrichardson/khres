// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"go/format"
	"path"
	"strings"
	"text/template"
	"unicode"

	"dagger/generate/generated"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

//go:embed *.tmpl
var files embed.FS

// workspaceModules are the modules whose packages a written module may import:
// it declares its files, names its arguments, runs its CLI and ends its checks
// with them. Tidying its go.mod drops those it doesn't.
var workspaceModules = []string{
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg",
	"github.com/khrisrichardson/khres/modules/golang/go/pkg",
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine",
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome",
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg",
}

// wolfiModule is the module of the library a module reads its Wolfi package
// pins with.
const wolfiModule = "github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg"

// tmpl holds every file template, by name, such as "main.go.tmpl".
var tmpl = template.Must(template.New("").Funcs(template.FuncMap{
	// toJSON renders a value as JSON, the form of a list's +default.
	"toJSON": func(v any) (string, error) {
		b, err := json.Marshal(v)

		return string(b), err
	},
	"base": path.Base,
	// comment writes text as a Go comment, wrapped at commentWidth.
	"comment": Comment,
	// pinName names the constant of a pinned.go that pins a package.
	"pinName": pinName,
	// The setters that name what a module installs its CLI from, and the purl of
	// each, which marks its pin.
	"wolfiSetter":      wolfios.Setter,
	"assetSetter":      record.AssetSetter,
	"sourceSetter":     record.SourceSetter,
	"npmSetter":        record.NpmSetter,
	"purl":             khrespins.Purl,
	"workspaceModules": func() []string { return workspaceModules },
	"wolfiModule":      func() string { return wolfiModule },
}).ParseFS(files, "*.tmpl"))

// Render executes the named template with data, a Go file as generated.Go
// renders one.
func Render(name string, data any) (string, error) {
	return executed(tmpl, name, data)
}

// executed is Render of the template that t has by name.
func executed(t *template.Template, name string, data any) (string, error) {
	if strings.HasSuffix(name, ".go.tmpl") {
		return generated.Go(t, name, data)
	}

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}

	return buf.String(), nil
}

// Pins returns t's pinned.go, a hand-written file from then on: what installs its CLI
// and what the CLI runs with, as constants, each marked with its purl.
func Pins(t *Tool) (string, error) {
	return formatted("pinned.tmpl", t)
}

// PinLines returns the lines of Pins that pin what installs t's CLI, without those of
// the packages it runs with.
func PinLines(t *Tool) ([]string, error) {
	alone := *t
	alone.Runtime = nil

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "pins", &alone); err != nil {
		return nil, fmt.Errorf("render the pins of %s: %w", t.Bin, err)
	}

	return strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n"), nil
}

// formatted returns the Go that template name renders with data, as gofmt formats it.
func formatted(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}

	src, err := format.Source(buf.Bytes())
	if err != nil {
		return "", fmt.Errorf("gofmt %s: %w", name, err)
	}

	return string(src), nil
}

// pinName returns the name of the constant that pins the package or file name, its
// words in camel case, as dprintTomlPin of @dprint/toml.
func pinName(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})

	for i, word := range words {
		if i > 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}

	return strings.Join(words, "") + "Pin"
}

// commentWidth is where Comment wraps a line, as the workspace's hand-written
// comments wrap.
const commentWidth = 80

// Comment returns text as // lines no wider than commentWidth, but for a word
// longer than the line.
func Comment(text string) string {
	var b, line strings.Builder
	for word := range strings.FieldsSeq(text) {
		if line.Len() > 0 && len("// ")+line.Len()+1+len(word) > commentWidth {
			b.WriteString("// " + line.String() + "\n")
			line.Reset()
		}

		if line.Len() > 0 {
			line.WriteByte(' ')
		}

		line.WriteString(word)
	}

	b.WriteString("// " + line.String())

	return b.String()
}
