// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// hclFiles are the endings of the names of the files that are read as HCL: its own, and
// those of Terraform and OpenTofu.
var hclFiles = []string{".hcl", ".tf", ".tofu", ".tfvars"}

// isHCL reports whether file is HCL, by its name.
func isHCL(file string) bool {
	return slices.ContainsFunc(hclFiles, func(end string) bool {
		return strings.HasSuffix(file, end)
	})
}

// errBlockHCL is why a marker in a /* */ comment of HCL is refused.
var errBlockHCL = errors.New("a pin's marker is a # or a // comment")

// readHCL returns the pins of contents, an HCL file.
func readHCL(contents string) ([]held, error) {
	values, err := hclTexts(contents)
	if err != nil {
		return nil, err
	}

	comments, err := hclComments(contents)
	if err != nil {
		return nil, err
	}

	return pinsBeside(contents, comments, values, "HCL")
}

// hclStrings returns the strings that contents, an HCL file, gives its attributes.
func hclStrings(contents string) ([]Value, error) {
	texts, err := hclTexts(contents)
	if err != nil {
		return nil, err
	}

	return plainValues(texts), nil
}

// hclComments returns the comments of contents, an HCL file, each as one that starts with
// a #, in the order the file holds them.
func hclComments(contents string) ([]text, error) {
	tokens, diagnostics := hclsyntax.LexConfig([]byte(contents), "", hcl.InitialPos)
	if diagnostics.HasErrors() {
		return nil, hclError(diagnostics)
	}

	var comments []text

	for _, token := range tokens {
		if token.Type != hclsyntax.TokenComment {
			continue
		}

		comment := textOf(contents, token.Range.Start.Byte, strings.TrimSpace(string(token.Bytes)))

		if block, ok := strings.CutPrefix(comment.raw, "/*"); ok {
			if marks.MatchString("#" + block) {
				return nil, at(comment.start, errBlockHCL)
			}

			continue
		}

		if said, ok := strings.CutPrefix(comment.raw, "//"); ok {
			comment.raw = "#" + another.ReplaceAllString(said, "$1#")
		}

		comments = append(comments, comment)
	}

	return comments, nil
}

// hclTexts returns the values that contents, an HCL file, gives its attributes, those in a
// list or an object each by itself, in the order the file holds them.
func hclTexts(contents string) ([]text, error) {
	file, diagnostics := hclsyntax.ParseConfig([]byte(contents), "", hcl.InitialPos)
	if diagnostics.HasErrors() {
		return nil, hclError(diagnostics)
	}

	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, nil
	}

	values := hclBody(contents, body, "")
	slices.SortFunc(values, func(a, b text) int { return a.offset - b.offset })

	return values, nil
}

// hclError returns the first error of diagnostics, with its line.
func hclError(diagnostics hcl.Diagnostics) error {
	for _, d := range diagnostics {
		if d.Severity == hcl.DiagError && d.Subject != nil {
			return at(d.Subject.Start.Line, fmt.Errorf("read the HCL: %s: %s", d.Summary, d.Detail))
		}
	}

	return fmt.Errorf("read the HCL: %w", diagnostics)
}

// hclBody returns the values of body, the block of contents that symbol names, and of the
// blocks in it, each of which is named by its type and its labels.
func hclBody(contents string, body *hclsyntax.Body, symbol string) []text {
	values := make([]text, 0, len(body.Attributes))

	for name, attribute := range body.Attributes {
		values = append(values, hclValues(contents, attribute.Expr, under(symbol, name))...)
	}

	for _, block := range body.Blocks {
		name := strings.Join(append([]string{block.Type}, block.Labels...), ".")
		values = append(values, hclBody(contents, block.Body, under(symbol, name))...)
	}

	return values
}

// hclValues returns the value that expression, which symbol names, is, or each value of a
// list or an object. Of one that is worked out, it is the whole expression, which is no
// plain string.
func hclValues(contents string, expression hclsyntax.Expression, symbol string) []text {
	var values []text

	switch e := expression.(type) {
	case *hclsyntax.TupleConsExpr:
		for i, element := range e.Exprs {
			values = append(values, hclValues(contents, element, symbol+"["+strconv.Itoa(i)+"]")...)
		}
	case *hclsyntax.ObjectConsExpr:
		for _, item := range e.Items {
			key := strings.Trim(within(contents, item.KeyExpr.Range()), `"`)
			values = append(values, hclValues(contents, item.ValueExpr, under(symbol, key))...)
		}
	default:
		value := textOf(contents, e.Range().Start.Byte, within(contents, e.Range()))
		value.symbol = symbol
		value.value, value.plain = hclString(value.raw)

		values = append(values, value)
	}

	return values
}

// hclString returns the string that raw, an expression, is, and false for one that is no
// string in quotes, or in which HCL puts a value or reads an escape.
func hclString(raw string) (string, bool) {
	if len(raw) < len(`""`) || !strings.HasPrefix(raw, `"`) || !strings.HasSuffix(raw, `"`) {
		return "", false
	}

	value := raw[1 : len(raw)-1]

	return value, !strings.ContainsAny(value, `"\`) &&
		!strings.Contains(value, "${") && !strings.Contains(value, "%{")
}

// within returns the text of contents that place spans.
func within(contents string, place hcl.Range) string {
	return contents[place.Start.Byte:place.End.Byte]
}
