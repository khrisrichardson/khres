// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

//nolint:gochecknoinits // an owner registers its parts in init, as a database/sql driver does
func init() {
	declaration.RegisterPart(SourceSetters)
	declaration.RegisterPart(FileSetters)
	declaration.RegisterPart(PinLines)
	declaration.RegisterPart(GoPins)
}

// The kinds of part of a file a generator may own of its pins, one for each
// constructor below.
var (
	sourceSetters = &declaration.PartKind{
		Name: "SourceSetters",
		Mask: func(contents string, _ []string) (declaration.Masked, error) {
			alone, err := placedAlone(contents)
			if err != nil {
				return declaration.Masked{}, err
			}

			return maskSetters(contents, NamesSource, alone)
		},
		Owns:  "setter",
		Keeps: keepsPins,
		Order: orderValues,
	}
	goPins = &declaration.PartKind{
		Name: "GoPins", Mask: maskGoPins, Owns: "pin", Keeps: keepsPins, Order: orderValues,
	}
	fileSetters = &declaration.PartKind{
		Name: "FileSetters",
		Mask: func(contents string, args []string) (declaration.Masked, error) {
			return maskSetters(contents, func(s string) bool {
				file, ok := SetterFile(s)

				return ok && file == args[0]
			}, nil)
		},
		Owns: "setter",
	}
	pinLines = &declaration.PartKind{Name: "PinLines", Normalizes: true, ChoosesValues: true}
)

// SourceSetters is the values of the setters that name a source, such as
// ${https://github.com/siderolabs/talos.git}, which the pin transformers
// resolve: in a value whose template has several setters, only the part each
// writes. The values of the pins that a marker alone names, with no setter on the
// line, are among them, each named as the setter its marker implies. Their values
// are ordered as RegisterOrder registers for each setter, so a floor may raise one.
func SourceSetters() declaration.Part {
	return sourceSetters.Part()
}

// GoPins is the values of the pins a Go file marks, as marker.Read reads them, which
// the pin transformers' lookup resolves. Each is named and ordered as the setter its
// marker implies, so a floor may raise one as it raises that of SourceSetters.
func GoPins() declaration.Part {
	return goPins.Part()
}

// FileSetters is the values of the setters that name file, such as
// ${dagger.toml} and ${dagger.toml@digest}, which the generator that derives
// them from the file writes.
func FileSetters(file string) declaration.Part {
	return fileSetters.Part(file)
}

// PinLines is which pins a file holds: the lines that name a source's setter, or
// mark a pin in Go, with the comments above them, as workspace.Tidy is which requirements a
// go.mod holds. It is a normalizer's claim, and its holder may add a pin or
// drop one, as the form a tool module installs its CLI in calls for, but
// not change the value of one it keeps, which SourceSetters or GoPins owns.
func PinLines() declaration.Part {
	return pinLines.Part()
}

// keepsPins reports whether a normalizer that changes the pins of a file from was to is
// leaves them to their owner: one that chooses which there are may add or drop one.
func keepsPins(was, is []declaration.Value, choosesValues bool) bool {
	if !choosesValues {
		return slices.Equal(was, is)
	}

	return declaration.KeepsEachValue(was, is)
}

// An order compares the values of the setters owns reports true for, as
// cmp.Compare does.
type order struct {
	owns    func(setter string) bool
	compare func(a, b string) (int, error)
}

// orders is the orders RegisterOrder registers.
var orders []order

// RegisterOrder registers the order of the values of the setters owns reports
// true for, so a floor may raise them. The package that knows how a source
// versions its values registers it in init, as a part's owner registers the
// part. A pin whose source no setter names is asked for by its purl, which has the scheme pkg.
func RegisterOrder(owns func(setter string) bool, compare func(a, b string) (int, error)) {
	orders = append(orders, order{owns: owns, compare: compare})
}

// OrderOn returns the order RegisterOrder registers for the value on line, a line
// of contents from 1, by its setter, and false when none is.
func OrderOn(contents string, line int) (compare func(a, b string) (int, error), ok bool) {
	set := settersOn(contents, line)
	for i := range set {
		if compare, ok := OrderOf(set[i].Setter); ok {
			return compare, true
		}
	}

	return nil, false
}

// OrderOf returns the order RegisterOrder registers for the values of setter, and false
// when none is.
func OrderOf(setter string) (compare func(a, b string) (int, error), ok bool) {
	for _, o := range orders {
		if o.owns(setter) {
			return o.compare, true
		}
	}

	return nil, false
}

// OrderOfPin returns what OrderOf does for p, a pin that a marker alone names: by the setter
// its marker implies, or by its purl when it implies none.
func OrderOfPin(p *marker.Pin) (compare func(a, b string) (int, error), ok bool) {
	return OrderOf(valueName(p))
}

// orderValues orders two values of setter by the order registered for it. It
// fails on a setter none is registered for, whose values have no order.
func orderValues(setter, a, b string) (int, error) {
	if compare, ok := OrderOf(setter); ok {
		return compare(a, b)
	}

	return 0, fmt.Errorf("${%s} has no registered order", setter)
}

// maskGoPins masks the values of the pins contents, a Go file, marks.
func maskGoPins(contents string, _ []string) (declaration.Masked, error) {
	placed, err := marker.PlacedInGo(contents)
	if err != nil {
		return declaration.Masked{}, err
	}

	var (
		b      strings.Builder
		masked declaration.Masked
		last   int
	)

	for i := range placed {
		p := &placed[i]

		name := valueName(&p.Pin)
		masked.Values = append(masked.Values, declaration.Value{Name: name, Content: p.Value()})
		masked.Ranges = append(masked.Ranges, declaration.Range{Name: name, From: p.From, To: p.To})

		b.WriteString(contents[last:p.From] + declaration.Owned)

		last = p.To
	}

	b.WriteString(contents[last:])
	masked.Text = b.String()

	return masked, nil
}

// valueName returns what a part names the value of p, a marked pin: the setter its marker
// implies, or the package itself when it implies none.
func valueName(p *marker.Pin) string {
	if name, err := SetterOf(p); err == nil {
		return name
	}

	return p.Purl
}

// placedAlone returns the pins of contents, a YAML file, that a marker names on a line with
// no setter, by where their lines start.
func placedAlone(contents string) (map[int]marker.Placed, error) {
	starts := map[int]int{}
	at, line := 0, 0

	for text := range strings.Lines(contents) {
		line++

		if strings.Contains(text, marker.Key.Search()) &&
			!strings.Contains(text, setters.Default.Search()) {
			starts[line] = at
		}

		at += len(text)
	}

	alone := map[int]marker.Placed{}
	if len(starts) == 0 {
		return alone, nil
	}

	placed, err := marker.PlacedInYAML(contents)
	if err != nil {
		return nil, err
	}

	for i := range placed {
		if start, ok := starts[placed[i].Line]; ok {
			alone[start] = placed[i]
		}
	}

	return alone, nil
}

// maskSetters masks the values of the setters mine reports true for, and of the pins of
// alone, by where their lines start.
func maskSetters(
	contents string, mine func(setter string) bool, alone map[int]marker.Placed,
) (declaration.Masked, error) {
	var (
		b      strings.Builder
		masked declaration.Masked
		next   int
	)

	for line := range strings.Lines(contents) {
		start := next
		next += len(line)

		if p, ok := alone[start]; ok {
			name := valueName(&p.Pin)
			masked.Values = append(masked.Values, declaration.Value{Name: name, Content: p.Value()})
			masked.Ranges = append(masked.Ranges, declaration.Range{Name: name, From: p.From, To: p.To})

			b.WriteString(contents[start:p.Start] + p.Name + declaration.Owned + contents[p.End:next])

			continue
		}

		pins, ok := Parse(line)
		if !ok {
			b.WriteString(line)

			continue
		}

		p := pins[0]
		values, _ := setters.Values(p.Template, p.Value)
		written := maps.Clone(values)
		_, scalar, _ := pinNode(line)
		hit := false

		for _, pin := range pins {
			if !mine(pin.Setter) {
				continue
			}

			content := values[pin.Setter]
			masked.Values = append(masked.Values, declaration.Value{Name: pin.Setter, Content: content})

			for _, r := range setterRanges(line, scalar, p.Template, pin.Setter, written) {
				r.From, r.To = start+r.From, start+r.To
				masked.Ranges = append(masked.Ranges, r)
			}

			values[pin.Setter] = declaration.Owned
			hit = true
		}

		if !hit {
			b.WriteString(line)

			continue
		}

		value, ok := setters.Render(p.Template, values)
		if !ok {
			return declaration.Masked{}, fmt.Errorf("render the masked pin of %s", strings.TrimSpace(line))
		}

		// Whoever owns the value owns none of the line's comments, and nothing
		// before it, which stays as written: a key may be quoted.
		fmt.Fprintf(&b, "%s %s %s\n", beforeValue(line, scalar), value, scalar.LineComment)
	}

	masked.Text = b.String()

	return masked, nil
}

// setterRanges returns where in line, whose value pinNode reads as scalar, is each part
// that setter writes of it, as template says, given what each setter writes, values: the
// whole value where it is not written as it reads, such as one with an escape.
func setterRanges(
	line string, scalar *yaml.Node, template, setter string, values map[string]string,
) []declaration.Range {
	at := valueAt(line, scalar)
	if scalar.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		at++
	}

	if !strings.HasPrefix(line[at:], scalar.Value) {
		return []declaration.Range{{
			Name: setter, From: at, To: strings.LastIndex(line, scalar.LineComment),
		}}
	}

	content := values[setter]
	marked := maps.Clone(values)
	marked[setter] = declaration.Owned
	rendered, _ := setters.Render(template, marked)
	pieces := strings.Split(rendered, declaration.Owned)

	ranges := make([]declaration.Range, 0, len(pieces)-1)

	for _, piece := range pieces[:len(pieces)-1] {
		at += len(piece)
		ranges = append(ranges, declaration.Range{Name: setter, From: at, To: at + len(content)})
		at += len(content)
	}

	return ranges
}

// beforeValue returns what line, whose value pinNode reads as value, holds
// before it, without the space between: its indentation and its key, as written.
func beforeValue(line string, value *yaml.Node) string {
	return strings.TrimRight(line[:valueAt(line, value)], " \t")
}

// valueAt returns where in line, whose value pinNode reads as value, the value begins.
func valueAt(line string, value *yaml.Node) int {
	text := strings.TrimLeftFunc(line, unicode.IsSpace)

	// A column counts characters, from 1.
	return len(line) - len(text) + len(string([]rune(text)[:value.Column-1]))
}
