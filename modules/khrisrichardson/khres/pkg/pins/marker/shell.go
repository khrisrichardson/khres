// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// shellFiles are the endings of the names of the files that are read as shell scripts.
var shellFiles = []string{".sh", ".bash"}

// isShell reports whether file is a shell script, by its name.
func isShell(file string) bool {
	return slices.ContainsFunc(shellFiles, func(end string) bool {
		return strings.HasSuffix(file, end)
	})
}

// defaults are the operators of an expansion that gives a variable's value, or else the
// word after it, as in ${VERSION:-1.2.3}.
var defaults = []syntax.ParExpOperator{
	syntax.DefaultUnset, syntax.DefaultUnsetOrNull, syntax.AssignUnset, syntax.AssignUnsetOrNull,
}

// readShell returns the pins of contents, a shell script.
func readShell(contents string) ([]held, error) {
	values, comments, err := shellTexts(contents)
	if err != nil {
		return nil, err
	}

	return pinsBeside(contents, comments, values, "a shell script")
}

// shellStrings returns the strings that contents, a shell script, assigns.
func shellStrings(contents string) ([]Value, error) {
	texts, _, err := shellTexts(contents)
	if err != nil {
		return nil, err
	}

	var values []Value

	for i := range texts {
		if texts[i].plain {
			values = append(values, Value{Line: texts[i].start, Text: texts[i].value})
		}
	}

	return values, nil
}

// shellTexts returns the values that contents, a shell script, assigns to variables and to
// the elements of arrays, and its comments, each in the order the script holds them.
func shellTexts(contents string) (values, comments []text, err error) {
	script, err := syntax.NewParser(syntax.KeepComments(true)).Parse(strings.NewReader(contents), "")
	if err != nil {
		return nil, nil, fmt.Errorf("read the shell script: %w", err)
	}

	// functions are those that the walk is in, so that each value is named within its own.
	var functions []*syntax.FuncDecl

	syntax.Walk(script, func(node syntax.Node) bool {
		if node == nil {
			return true
		}

		for len(functions) > 0 && !functions[len(functions)-1].End().After(node.Pos()) {
			functions = functions[:len(functions)-1]
		}

		switch n := node.(type) {
		case *syntax.FuncDecl:
			functions = append(functions, n)
		case *syntax.Comment:
			comments = append(comments, textAt(contents, n))
		case *syntax.Assign:
			if n.Name == nil {
				break
			}

			name := n.Name.Value
			if len(functions) > 0 && functions[len(functions)-1].Name != nil {
				name = under(functions[len(functions)-1].Name.Value, name)
			}

			values = append(values, assigned(contents, n, name)...)
		}

		return true
	})

	byPlace := func(a, b text) int { return a.offset - b.offset }
	slices.SortFunc(values, byPlace)
	slices.SortFunc(comments, byPlace)

	return values, comments, nil
}

// assigned returns the values that a, of the variable name, assigns.
func assigned(contents string, a *syntax.Assign, name string) []text {
	if a.Value != nil {
		return []text{wordOf(contents, a.Value, name)}
	}

	if a.Array == nil {
		return nil
	}

	var values []text

	for i, element := range a.Array.Elems {
		if element.Value != nil {
			values = append(values, wordOf(contents, element.Value, name+"["+strconv.Itoa(i)+"]"))
		}
	}

	return values
}

// wordOf returns word, the value of what symbol names. Of an expansion with a default
// alone, it is the default.
func wordOf(contents string, word *syntax.Word, symbol string) text {
	parts := word.Parts

	if len(parts) == 1 {
		if quoted, ok := parts[0].(*syntax.DblQuoted); ok && !quoted.Dollar && len(quoted.Parts) == 1 {
			if _, isDefault := defaultOf(quoted.Parts[0]); isDefault {
				parts = quoted.Parts
			}
		}

		if inner, ok := defaultOf(parts[0]); ok {
			word = inner
		}
	}

	out := textAt(contents, word)
	out.symbol = symbol
	out.value, out.plain = literal(word)

	return out
}

// defaultOf returns the word that part, an expansion, gives a variable that has no value,
// and false for any other part.
func defaultOf(part syntax.WordPart) (*syntax.Word, bool) {
	p, ok := part.(*syntax.ParamExp)
	if !ok || p.Exp == nil || p.Exp.Word == nil || !slices.Contains(defaults, p.Exp.Op) {
		return nil, false
	}

	return p.Exp.Word, true
}

// literal returns the string that word is, and false when the shell expands a part of it,
// reads an escape in it or puts it together from several.
func literal(word *syntax.Word) (string, bool) {
	if len(word.Parts) != 1 {
		return "", false
	}

	part := word.Parts[0]

	if quoted, ok := part.(*syntax.DblQuoted); ok {
		if quoted.Dollar || len(quoted.Parts) != 1 {
			return "", false
		}

		part = quoted.Parts[0]
	}

	switch p := part.(type) {
	case *syntax.SglQuoted:
		return p.Value, !p.Dollar
	case *syntax.Lit:
		return p.Value, !strings.Contains(p.Value, `\`)
	default:
		return "", false
	}
}

// textAt returns the text of node in contents, with where it stands.
func textAt(contents string, node syntax.Node) text {
	from, to := int(node.Pos().Offset()), int(node.End().Offset())

	return textOf(contents, from, contents[from:to])
}
