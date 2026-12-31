// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/coreos/go-systemd/v22/unit"
)

// units match the names of the files that are read as units of systemd: a service, what
// Podman makes services of, and what is added to either.
var units = []string{
	"*.service", "*.container", "*.image", "*.build", "*.volume", "*.network", "*.pod", "*.kube",
	"*.service.d/*.conf", "*.container.d/*.conf",
}

// isUnit reports whether file is a unit, by its name and that of its directory.
func isUnit(file string) bool {
	name := path.Base(file)
	within := path.Join(path.Base(path.Dir(file)), name)

	return slices.ContainsFunc(units, func(pattern string) bool {
		of := name
		if strings.Contains(pattern, "/") {
			of = within
		}

		matched, err := path.Match(pattern, of)

		return err == nil && matched
	})
}

// errAboveSetting is why a marker of a unit that stands above no value is refused.
var errAboveSetting = errors.New("a pin's marker stands above no value of its own: write it on a " +
	"line of its own, right above the line of the one setting it pins")

// environment is the setting that gives variables, each as name=value.
const environment = "Environment"

// readUnit returns the pins of contents, a unit.
func readUnit(contents string) ([]held, error) {
	values, err := unitTexts(contents)
	if err != nil {
		return nil, err
	}

	return pinsAbove(contents, values, "#;", "a unit", errAboveSetting)
}

// unitStrings returns the values that contents, a unit, gives its settings.
func unitStrings(contents string) ([]Value, error) {
	texts, err := unitTexts(contents)
	if err != nil {
		return nil, err
	}

	return plainValues(texts), nil
}

// unitTexts returns the values that contents, a unit, gives its settings, in the order the
// file holds them. That of an Environment is each variable's.
func unitTexts(contents string) ([]text, error) {
	sections, err := unit.DeserializeSections(strings.NewReader(contents))
	if err != nil {
		return nil, fmt.Errorf("read the unit: %w", err)
	}

	var values []text

	left := settings{contents: contents}

	for _, section := range sections {
		for _, entry := range section.Entries {
			offset, ok := left.next(entry)
			if !ok {
				continue
			}

			symbol := under(section.Section, entry.Name)
			if entry.Name == environment {
				values = append(values, variablesOf(contents, offset, entry.Value, symbol)...)

				continue
			}

			value := textOf(contents, offset, entry.Value)
			value.symbol = symbol
			value.value, value.plain = entry.Value, isPlainWord(entry.Value)
			values = append(values, value)
		}
	}

	return values, nil
}

// settings finds the settings of a unit, contents, one after another, from the byte at.
type settings struct {
	contents string
	at       int
}

// next returns the byte that the value of entry, the next setting, starts at, and false for
// one that goes on in the line below, which stands nowhere as it is read.
func (s *settings) next(entry *unit.UnitEntry) (int, bool) {
	from := s.at

	for line := range strings.Lines(s.contents[s.at:]) {
		name, value, _ := strings.Cut(line, "=")
		start := from + len(name) + len("=")
		from += len(line)

		if strings.TrimSpace(name) == entry.Name && entry.Value != "" &&
			strings.TrimSpace(value) == entry.Value {
			s.at = from

			return start + strings.Index(value, entry.Value), true
		}
	}

	return 0, false
}

// variablesOf returns the values of the variables that value, which starts at the byte offset
// of contents and which symbol names, gives. One in quotes has them around its name too.
func variablesOf(contents string, offset int, value, symbol string) []text {
	var values []text

	for word := range strings.FieldsSeq(value) {
		start := strings.Index(value, word)
		offset += start + len(word)
		value = value[start+len(word):]

		end := offset
		quote := word[:1]

		if strings.ContainsAny(quote, `"'`) && len(word) > 1 && strings.HasSuffix(word, quote) {
			word = word[1 : len(word)-1]
			end--
		}

		name, given, _ := strings.Cut(word, "=")

		variable := textOf(contents, end-len(given), given)
		variable.symbol = under(symbol, name)
		variable.value, variable.plain = given, isPlainWord(given)
		values = append(values, variable)
	}

	return values
}

// isPlainWord reports whether value is one word that systemd reads as it is written: it puts
// a value for what follows a % or a $, and reads quotes and escapes.
func isPlainWord(value string) bool {
	return !strings.ContainsAny(value, " \t\r\n\"'\\%$")
}
