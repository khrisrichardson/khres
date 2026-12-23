// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
)

// errBlock is why a marker in a /* */ comment is refused.
var errBlock = errors.New("a pin's marker is a // comment")

// another finds the // that starts another comment after the first of a line, as
// a # does in YAML.
var another = regexp.MustCompile(`(\s)//`)

// goValue is a string literal of a Go file, by where it stands and the name
// it is given to.
type goValue struct {
	literal *ast.BasicLit
	// column is the byte the literal starts at on its line, from 1.
	column      int
	start, end  int
	declaration string
}

// readGo returns the pins of contents, a Go file.
func readGo(contents string) ([]held, error) {
	set := token.NewFileSet()

	file, err := parser.ParseFile(set, "", contents, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}

	values := goValues(set, file)
	lines := strings.Split(contents, "\n")

	var pins []held

	for _, group := range file.Comments {
		for _, comment := range group.List {
			line := set.Position(comment.Pos()).Line

			text, ok := strings.CutPrefix(comment.Text, "//")
			if !ok && marks.MatchString("#"+strings.TrimPrefix(comment.Text, "/*")) {
				return nil, at(line, errBlock)
			}

			text = "#" + another.ReplaceAllString(text, "$1#")

			if !ok || len(Key.Marked(text)) == 0 || isProse(contents, set.Position(comment.Pos())) {
				continue
			}

			pin, err := goPin(values, lines, line, text)
			if err != nil {
				return nil, err
			}

			pins = append(pins, pin)
		}
	}

	return pins, nil
}

// isProse reports whether the comment at place in contents, alone on its line,
// says something before its marker, as an example in a package's documentation
// does: it is text, not the marker of a value.
func isProse(contents string, place token.Position) bool {
	before := contents[place.Offset-place.Column+1 : place.Offset]
	line, _, _ := strings.Cut(contents[place.Offset:], "\n")
	text := strings.TrimSpace(strings.TrimPrefix(line, "//"))

	return strings.TrimSpace(before) == "" && !strings.HasPrefix(text, Key.Search())
}

// goPin returns the pin comment, a marker in YAML's form, makes of the one of
// values on its line, one of the file's lines.
func goPin(values []goValue, lines []string, line int, comment string) (held, error) {
	var beside []goValue

	for _, v := range values {
		if v.start <= line && line <= v.end {
			beside = append(beside, v)
		}
	}

	if len(beside) != 1 {
		return held{}, at(line, errBeside)
	}

	value, err := strconv.Unquote(beside[0].literal.Value)
	if err != nil {
		return held{}, at(line, err)
	}

	pin, _, err := pinOf(comment, value)
	if err != nil {
		return held{}, at(line, err)
	}

	pin.Line, pin.Symbol = line, beside[0].declaration

	before := lines[beside[0].start-1][:beside[0].column-1]

	return held{
		Pin: pin, value: value,
		token: inplace.Replacement{
			Line: beside[0].start, Column: utf8.RuneCountInString(before) + 1,
			Old: beside[0].literal.Value,
		},
		written: func(value string) (string, bool) {
			if strings.HasPrefix(beside[0].literal.Value, "`") {
				return "`" + value + "`", true
			}

			return strconv.Quote(value), true
		},
	}, nil
}

// goValues returns the string literals of file that are values, in the order it
// holds them.
func goValues(set *token.FileSet, file *ast.File) []goValue {
	var (
		values []goValue
		stack  []ast.Node
	)

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]

			return true
		}

		if literal, ok := n.(*ast.BasicLit); ok && isValue(stack, literal) {
			values = append(values, goValue{
				literal:     literal,
				column:      set.Position(literal.Pos()).Column,
				start:       set.Position(literal.Pos()).Line,
				end:         set.Position(literal.End()).Line,
				declaration: goSymbol(stack, literal),
			})
		}

		stack = append(stack, n)

		return true
	})

	return values
}

// isValue reports whether literal, under the nodes of stack, is a string that is
// a value: not the key of one, an import's path or a field's tag.
func isValue(stack []ast.Node, literal *ast.BasicLit) bool {
	if literal.Kind != token.STRING {
		return false
	}

	switch parent := stack[len(stack)-1].(type) {
	case *ast.KeyValueExpr:
		return parent.Key != literal
	case *ast.ImportSpec, *ast.Field:
		return false
	default:
		return true
	}
}

// goSymbol returns the name of what literal, under the nodes of stack, is given
// to: the constant or variable, or the function that holds it, and each key of
// a composite literal, joined by dots.
func goSymbol(stack []ast.Node, literal *ast.BasicLit) string {
	var names []string

	for i, n := range stack {
		switch n := n.(type) {
		case *ast.FuncDecl:
			names = append(names, n.Name.Name)
		case *ast.ValueSpec:
			names = append(names, specName(n, append(stack, literal)[i+1]))
		case *ast.KeyValueExpr:
			switch key := n.Key.(type) {
			case *ast.Ident:
				names = append(names, key.Name)
			case *ast.BasicLit:
				if text, err := strconv.Unquote(key.Value); err == nil {
					names = append(names, text)
				}
			}
		}
	}

	return strings.Join(names, ".")
}

// specName returns the name spec gives to value, one of its values.
func specName(spec *ast.ValueSpec, value ast.Node) string {
	for i, v := range spec.Values {
		if v == value && i < len(spec.Names) {
			return spec.Names[i].Name
		}
	}

	return spec.Names[0].Name
}
