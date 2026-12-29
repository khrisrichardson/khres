// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package generatedtest_test

import (
	"slices"
	"strings"
	"testing"
	"text/template"

	"dagger/generate/generated/generatedtest"
)

// nested has a branch of each kind, one in another and one in a template it calls.
const nested = `{{define "called"}}{{with .Name}}{{.}}{{end}}{{end -}}
{{if .All}}all{{range .All}}, {{if eq . "a"}}first{{end}}{{.}}{{end}}
{{- else if .Name}}{{template "called" .}}{{else}}none
{{- range .All}}{{else}}{{if .Name}}, named{{end}}{{end}}{{end}}`

// data is what the tests render nested with.
type data struct {
	All  []string
	Name string
}

// The copy renders what the template does, and each rendering takes from what is left the
// outcomes it took, those in a called template and in a range over nothing too. The
// template itself counts nothing.
func TestCounted(t *testing.T) {
	const (
		all    = `nested:2:5: if .All is `
		named  = `nested:3:12: if .Name is `
		first  = `nested:2:35: if eq . "a" is `
		called = `nested:1:26: with .Name is `
		ranged = `nested:2:22: range .All is not empty`
		empty  = `nested:4:10: range .All is not empty`
		within = `nested:4:29: if .Name is `
	)

	plain := template.Must(template.New("nested").Parse(nested))

	counted, unrendered, err := generatedtest.Counted(plain)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		called + "false", called + "true", all + "false", all + "true", first + "false",
		first + "true", ranged, named + "false", named + "true",
		empty, within + "false", within + "true",
	}

	for _, step := range []struct {
		data     data
		text     string
		rendered []string
	}{
		{
			data: data{}, text: "none",
			rendered: []string{all + "false", named + "false", within + "false"},
		},
		{data: data{Name: "x"}, text: "x", rendered: []string{named + "true", called + "true"}},
		{
			data: data{All: []string{"b"}}, text: "all, b",
			rendered: []string{all + "true", ranged, first + "false"},
		},
		{data: data{All: []string{"a"}}, text: "all, firsta", rendered: []string{first + "true"}},
	} {
		want = slices.DeleteFunc(want, func(outcome string) bool {
			return slices.Contains(step.rendered, outcome)
		})

		for _, of := range []*template.Template{plain, counted} {
			var text strings.Builder
			if err := of.Execute(&text, step.data); err != nil || text.String() != step.text {
				t.Errorf("%+v renders %q, %v; want %q", step.data, text.String(), err, step.text)
			}
		}

		slices.Sort(want)

		if got := unrendered(); !slices.Equal(got, want) {
			t.Errorf("after %+v, %q are not rendered; want %q", step.data, got, want)
		}
	}
}
