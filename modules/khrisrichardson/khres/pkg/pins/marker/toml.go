// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
)

// errSetter is why a setter beside a marker in TOML is refused.
var errSetter = errors.New("no setter writes TOML: write the marker alone")

// tomlValue is a value of a TOML file that holds no other, by its keys.
type tomlValue struct {
	node   unstable.Node
	symbol string
	// raw is the value's text.
	raw string
	// start and end are the lines it starts and ends on, from 1.
	start, end int
}

// readTOML returns the pins of contents, a TOML file.
func readTOML(contents string) ([]held, error) {
	r := tomlReader{contents: contents, tables: map[string]int{}}
	if err := r.read(); err != nil {
		return nil, err
	}

	var pins []held

	for i := range r.comments {
		c := &r.comments[i]
		if len(Key.Marked(c.raw)) == 0 {
			continue
		}

		// A comment alone on its line that says something before a marker is text.
		text := strings.TrimSpace(strings.TrimPrefix(c.raw, "#"))
		if strings.TrimSpace(r.before(c)) == "" && !strings.HasPrefix(text, Key.Search()) {
			continue
		}

		pin, err := r.pin(c)
		if err != nil {
			return nil, at(c.start, err)
		}

		pins = append(pins, pin)
	}

	return pins, nil
}

// tomlStrings returns the strings of contents, a TOML file, that are values.
func tomlStrings(contents string) ([]Value, error) {
	r := tomlReader{contents: contents, tables: map[string]int{}}
	if err := r.read(); err != nil {
		return nil, err
	}

	var values []Value

	for i := range r.values {
		if v := &r.values[i]; v.node.Kind == unstable.String {
			values = append(values, Value{Line: v.start, Text: string(v.node.Data)})
		}
	}

	return values, nil
}

// tomlReader reads the values and the comments of a TOML file, contents.
type tomlReader struct {
	contents         string
	parser           unstable.Parser
	values, comments []tomlValue
	// table names the table whose keys are read, and tables counts those of each array
	// of tables, by its name.
	table  string
	tables map[string]int
}

// read fills r's values and comments, each in the order the file holds them.
func (r *tomlReader) read() error {
	r.parser.KeepComments = true
	r.parser.Reset([]byte(r.contents))

	for r.parser.NextExpression() {
		e := r.parser.Expression()

		if e.Kind == unstable.Comment {
			r.comments = append(r.comments, r.at(e, ""))

			continue
		}

		if e.Kind == unstable.KeyValue {
			r.keyed(e, r.table)
		} else {
			r.table = r.header(e)
		}

		// The comment at the end of an expression's line stands beside it.
		if comment := e.Next(); comment != nil {
			r.comments = append(r.comments, r.at(comment, ""))
		}
	}

	if err := r.parser.Error(); err != nil {
		return fmt.Errorf("read the TOML: %w", err)
	}

	return nil
}

// header returns the name of the table whose header e is. One of an array of tables has
// its place there, from 0, and a table under an array is of its last.
func (r *tomlReader) header(e *unstable.Node) string {
	name := ""

	for it := e.Key(); it.Next(); {
		name = under(name, string(it.Node().Data))

		if it.IsLast() && e.Kind == unstable.ArrayTable {
			r.tables[name]++
		}

		if count := r.tables[name]; count > 0 {
			name += "[" + strconv.Itoa(count-1) + "]"
		}
	}

	return name
}

// keyed reads the value of e, a key and its value in what symbol names.
func (r *tomlReader) keyed(e *unstable.Node, symbol string) {
	for it := e.Key(); it.Next(); {
		symbol = under(symbol, string(it.Node().Data))
	}

	r.value(e.Value(), symbol)
}

// value reads node, a value that symbol names, and every one in it.
func (r *tomlReader) value(node *unstable.Node, symbol string) {
	if node.Kind != unstable.Array && node.Kind != unstable.InlineTable {
		r.values = append(r.values, r.at(node, symbol))

		return
	}

	index := 0

	for it := node.Children(); it.Next(); {
		child := it.Node()

		if child.Kind == unstable.Comment {
			r.comments = append(r.comments, r.at(child, ""))

			// Those on the lines after it, with no value between, are under it.
			for more := child.Children(); more.Next(); {
				r.comments = append(r.comments, r.at(more.Node(), ""))
			}

			continue
		}

		if child.Kind == unstable.KeyValue {
			r.keyed(child, symbol)

			continue
		}

		r.value(child, symbol+"["+strconv.Itoa(index)+"]")

		index++
	}
}

// at returns node, which symbol names, with where it stands.
func (r *tomlReader) at(node *unstable.Node, symbol string) tomlValue {
	raw := string(r.parser.Raw(node.Raw))
	start := strings.Count(r.contents[:node.Raw.Offset], "\n") + 1

	return tomlValue{
		node: *node, symbol: symbol, raw: raw, start: start, end: start + strings.Count(raw, "\n"),
	}
}

// before returns the text before v on the line it starts on.
func (r *tomlReader) before(v *tomlValue) string {
	text := r.contents[:v.node.Raw.Offset]

	return text[strings.LastIndex(text, "\n")+1:]
}

// pin returns the pin that comment, which holds a marker, makes of the one value on its
// line.
func (r *tomlReader) pin(comment *tomlValue) (held, error) {
	if strings.Contains(comment.raw, setters.Default.Search()) {
		return held{}, errSetter
	}

	var beside []*tomlValue

	for i := range r.values {
		if v := &r.values[i]; v.start <= comment.start && comment.start <= v.end {
			beside = append(beside, v)
		}
	}

	if len(beside) != 1 || beside[0].node.Kind != unstable.String ||
		strings.HasPrefix(beside[0].raw, `"""`) || strings.HasPrefix(beside[0].raw, "'''") {
		return held{}, errBeside
	}

	of := beside[0]
	value := string(of.node.Data)

	pin, _, err := pinOf(comment.raw, value)
	if err != nil {
		return held{}, err
	}

	pin.Line, pin.Symbol = of.start, of.symbol

	return held{
		Pin: pin, value: value,
		token: inplace.Replacement{
			Line: of.start, Column: utf8.RuneCountInString(r.before(of)) + 1, Old: of.raw,
		},
		written: func(value string) (string, bool) {
			quote := of.raw[:1]

			// No version, digest or name needs an escape. Write refuses a value that does,
			// since it reads back as another.
			return quote + value + quote, true
		},
	}, nil
}

// under returns the name of key in the table symbol names, or of a key of the file
// itself when it names none.
func under(symbol, key string) string {
	return strings.TrimPrefix(symbol+"."+key, ".")
}
