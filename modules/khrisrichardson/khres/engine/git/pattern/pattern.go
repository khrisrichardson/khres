// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pattern matches paths as Git's .gitattributes and .gitignore files
// name them.
//
// Git's own rules are its wildmatch.c, which no Go package at hand follows for
// every pattern: go-git's and git-lfs's miss some paths under **, and
// doublestar lets a/** match a. The tests of git/attributes and git/ignore hold
// this to Git itself.
package pattern

import (
	"regexp"
	"slices"
	"strings"
)

// classes are the character classes a pattern may name, as in [[:alpha:]].
var classes = []string{
	"alnum", "alpha", "blank", "cntrl", "digit", "graph",
	"lower", "print", "punct", "space", "upper", "xdigit",
}

// Pattern is what a pattern of a .gitattributes or a .gitignore matches.
type Pattern struct{ expression *regexp.Regexp }

// Matches reports whether p matches name, a path from the directory p's file
// is in.
func (p Pattern) Matches(name string) bool {
	return p.expression.MatchString(latin1(name))
}

// Compile returns what pattern matches: one with a slash matches the whole
// path, and one without it the last element. It reports false for a pattern
// Git cannot read, which matches nothing, such as one with a bracket left open.
func Compile(pattern string) (Pattern, bool) {
	var b strings.Builder

	b.WriteString("(?s)^")

	if !strings.Contains(pattern, "/") {
		b.WriteString("(?:.*/)?")
	}

	pattern = strings.TrimPrefix(pattern, "/")

	for i := 0; i < len(pattern); {
		expression, n := token(pattern, i)
		if n == 0 {
			return Pattern{}, false
		}

		b.WriteString(expression)

		i += n
	}

	b.WriteString("$")

	return Pattern{expression: regexp.MustCompile(b.String())}, true
}

// token returns the expression of what starts at i of pattern, and its length,
// which is 0 when Git cannot read it.
func token(pattern string, i int) (expression string, n int) {
	rest := pattern[i:]

	switch rest[0] {
	case '*':
		return stars(pattern, i)
	case '?':
		return "[^/]", 1
	case '[':
		return bracket(rest)
	case '\\':
		if len(rest) == 1 {
			return "", 0
		}

		return literal(rest[1]), 2
	default:
		return literal(rest[0]), 1
	}
}

// stars returns the expression of the run of stars at i of pattern, and its
// length. Two or more that are a whole element match any number of elements,
// with the slash after them; any others match within one.
func stars(pattern string, i int) (expression string, n int) {
	rest := strings.TrimLeft(pattern[i:], "*")
	n = len(pattern) - i - len(rest)

	switch {
	case n == 1 || i > 0 && pattern[i-1] != '/':
		return "[^/]*", n
	case strings.HasPrefix(rest, "/"):
		return "(?:.*/)?", n + 1
	case rest == "" || strings.HasPrefix(rest, `\/`):
		return ".*", n
	default:
		return "[^/]*", n
	}
}

// characters are the bytes a bracket names.
type characters [256]bool

// bracket returns the expression of the bracket rest starts with, and its
// length, which is 0 when it is left open or names a class there is none of.
// A bracket never matches a slash.
func bracket(rest string) (expression string, n int) {
	var (
		named    characters
		previous byte
	)

	i := 1

	negated := len(rest) > i && (rest[i] == '!' || rest[i] == '^')
	if negated {
		i++
	}

	for first := i; i < len(rest); {
		if rest[i] == ']' && i > first {
			return members(&named, negated), i + 1
		}

		if name, ok := class(rest[i:]); ok {
			if !slices.Contains(classes, name) {
				return "", 0
			}

			named.include(name)

			i += len("[:" + name + ":]")
			previous = 0

			continue
		}

		if previous != 0 && rest[i] == '-' && !strings.HasPrefix(rest[i+1:], "]") {
			last, n := character(rest[i+1:])
			for c := int(previous); c <= int(last); c++ {
				named[c] = true
			}

			i += 1 + n
			previous = 0

			continue
		}

		c, n := character(rest[i:])
		named[c] = true
		i += n
		previous = c
	}

	return "", 0
}

// class returns the name of the class rest starts with, as in [:alpha:], and
// whether it starts with one.
func class(rest string) (name string, ok bool) {
	rest, opens := strings.CutPrefix(rest, "[:")
	name, _, _ = strings.Cut(rest, "]")
	name, closes := strings.CutSuffix(name, ":")

	return name, opens && closes
}

// character returns the character rest starts with, one after a backslash
// being itself, and the length it takes, which is past the end of rest when
// there is none.
func character(rest string) (c byte, n int) {
	rest, escaped := strings.CutPrefix(rest, `\`)
	if escaped {
		n++
	}

	if rest == "" {
		return 0, n + 1
	}

	return rest[0], n + 1
}

// include adds the characters of the class name.
func (c *characters) include(name string) {
	in := regexp.MustCompile("^[[:" + name + ":]]$")

	for i := range c {
		if in.MatchString(string(rune(i))) {
			c[i] = true
		}
	}
}

// members returns the expression of one character of named, or of one not in it
// when negated, but a slash. It names at least one, NUL, which no path holds,
// as an expression can't be an empty set.
func members(named *characters, negated bool) string {
	var b strings.Builder

	b.WriteString(`[\x00`)

	for c, in := range named {
		if in != negated && c != '/' {
			b.WriteString(literal(byte(c)))
		}
	}

	b.WriteString("]")

	return b.String()
}

// literal returns the expression of c alone, in a set or out of one.
func literal(c byte) string {
	const digits = "0123456789abcdef"

	return `\x` + string(digits[c>>4]) + string(digits[c&0xf])
}

// latin1 returns name with each byte as the character of that number, since
// Git matches bytes and an expression matches characters.
func latin1(name string) string {
	runes := make([]rune, len(name))
	for i := range len(name) {
		runes[i] = rune(name[i])
	}

	return string(runes)
}
