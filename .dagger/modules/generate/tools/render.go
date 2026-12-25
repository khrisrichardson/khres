// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"text/template"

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
	"comment": comment,
	// The setters a module's env.yaml pins its CLI by, and the key and purl of
	// each.
	"wolfiSetter":      wolfios.Setter,
	"assetSetter":      record.AssetSetter,
	"sourceSetter":     record.SourceSetter,
	"npmSetter":        record.NpmSetter,
	"key":              khrespins.Key,
	"purl":             khrespins.Purl,
	"workspaceModules": func() []string { return workspaceModules },
	"wolfiModule":      func() string { return wolfiModule },
}).ParseFS(files, "*.tmpl"))

// Render executes the named template with data, a Go file as generated.Go
// renders one.
func Render(name string, data any) (string, error) {
	if strings.HasSuffix(name, ".go.tmpl") {
		return generated.Go(tmpl, name, data)
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}

	return buf.String(), nil
}

// commentWidth is where comment wraps a line, as the workspace's hand-written
// comments wrap.
const commentWidth = 80

// comment returns text as // lines no wider than commentWidth, but for a word
// longer than the line.
func comment(text string) string {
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
