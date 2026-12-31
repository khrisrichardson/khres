// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

// readTOML returns the pins of contents, a TOML file.
func readTOML(contents string) ([]held, error) {
	r := tomlReader{
		contents: contents, tables: map[string]int{}, strings: map[int]bool{},
	}
	if err := r.read(); err != nil {
		return nil, err
	}

	return pinsBeside(contents, r.comments, r.values, "TOML")
}

// tomlStrings returns the strings of contents, a TOML file, that are values.
func tomlStrings(contents string) ([]Value, error) {
	r := tomlReader{
		contents: contents, tables: map[string]int{}, strings: map[int]bool{},
	}
	if err := r.read(); err != nil {
		return nil, err
	}

	var values []Value

	for i := range r.values {
		if v := &r.values[i]; r.strings[v.offset] {
			values = append(values, Value{Line: v.start, Text: v.value})
		}
	}

	return values, nil
}

// tomlReader reads the values and the comments of a TOML file, contents.
type tomlReader struct {
	contents         string
	parser           unstable.Parser
	values, comments []text
	// strings has the offset of each value that is a string.
	strings map[int]bool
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
func (r *tomlReader) at(node *unstable.Node, symbol string) text {
	out := textOf(r.contents, int(node.Raw.Offset), string(r.parser.Raw(node.Raw)))
	out.symbol, out.value = symbol, string(node.Data)

	if node.Kind == unstable.String {
		r.strings[out.offset] = true
		out.plain = !strings.HasPrefix(out.raw, `"""`) && !strings.HasPrefix(out.raw, "'''")
	}

	return out
}

// under returns the name of key in the table symbol names, or of a key of the file
// itself when it names none.
func under(symbol, key string) string {
	return strings.TrimPrefix(symbol+"."+key, ".")
}
