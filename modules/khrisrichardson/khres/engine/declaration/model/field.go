// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"fmt"
	"math/big"
	"regexp"

	"go.yaml.in/yaml/v3"
)

// FieldKind returns a kind of part called name that owns the value of a field, as Field does, and
// orders its values as order does, so that a floor may raise one. order is given two values as
// YAML reads them, with no quotes or comment, and fails for one that it can't order. A value that
// is no scalar, such as a list, is an error before it is asked.
func FieldKind(name string, order func(a, b string) (int, error)) *PartKind {
	return &PartKind{
		Name: name, Mask: maskField, Owns: field.Owns,
		Order: func(at, a, b string) (int, error) {
			was, err := scalar(a)
			if err != nil {
				return 0, fmt.Errorf("the field %s: %w", at, err)
			}

			is, err := scalar(b)
			if err != nil {
				return 0, fmt.Errorf("the field %s: %w", at, err)
			}

			by, err := order(was, is)
			if err != nil {
				return 0, fmt.Errorf("the field %s: %w", at, err)
			}

			return by, nil
		},
	}
}

// IntegerField is Field for one whose value is an integer, which orders it, so a floor may
// raise it. Its owner and each floor of it declare it alike.
func IntegerField(keys ...string) Part {
	return integerField.Part(keys...)
}

// scalar returns the value that content, a field's as maskField gives it, holds as text.
func scalar(content string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return "", fmt.Errorf("read YAML: %w", err)
	}

	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.ScalarNode {
		return "", fmt.Errorf("%q is not one value, so it has no order", content)
	}

	return doc.Content[0].Value, nil
}

// integer matches an integer in decimal. One that starts with a 0 is octal to some readers of
// YAML and decimal to others, so it is none.
var integer = regexp.MustCompile(`^(0|-?[1-9]\d*)$`)

// orderIntegers orders two integers of any size. It fails for one that is none.
func orderIntegers(a, b string) (int, error) {
	was, err := readInteger(a)
	if err != nil {
		return 0, err
	}

	is, err := readInteger(b)
	if err != nil {
		return 0, err
	}

	return was.Cmp(is), nil
}

// readInteger returns the integer that text is in decimal.
func readInteger(text string) (*big.Int, error) {
	const decimal = 10

	number, ok := new(big.Int).SetString(text, decimal)
	if !ok || !integer.MatchString(text) {
		return nil, fmt.Errorf("%q is no integer", text)
	}

	return number, nil
}
