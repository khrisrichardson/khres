// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package settings reads npm's settings file, an .npmrc, as npm does, and gives the tokens
// it holds to what asks a registry by the context of the call, so none is ever written to
// a file.
package settings

import (
	"encoding/json"
	"iter"
	"regexp"
	"strings"
)

// File is the name npm gives a file of its settings.
const File = ".npmrc"

// Read returns each setting of contents, an .npmrc, with its value, in their order. One whose
// value names one of npm's ${variables} has it as written. It says nothing of what it cannot
// read, since the file can hold a token.
func Read(contents string) iter.Seq2[string, string] {
	return func(yield func(key, value string) bool) {
		lines := strings.FieldsFunc(contents, func(c rune) bool { return c == '\r' || c == '\n' })
		for _, line := range lines {
			// What follows is under the section, where npm looks for no setting.
			if section.MatchString(line) {
				return
			}

			key, value, _ := strings.Cut(line, "=")
			if !yield(plain(key), plain(value)) {
				return
			}
		}
	}
}

// section matches the line that starts a section of an INI file.
var section = regexp.MustCompile(`^\[[^\]]*\]\s*$`)

// plain returns text, a key or a value of an INI file, as npm's own reader takes it: without
// the quotes around it, or, with none, up to the first ; or # that no backslash is before,
// which starts a comment.
// https://github.com/npm/ini/blob/v6.0.0/lib/ini.js has it as unsafe.
func plain(text string) string {
	text = strings.TrimSpace(text)

	for _, quote := range []string{`"`, "'"} {
		if len(text) > 1 && strings.HasPrefix(text, quote) && strings.HasSuffix(text, quote) {
			bare := text[1 : len(text)-1]

			var read string
			if err := json.Unmarshal([]byte(`"`+bare+`"`), &read); quote == `"` && err == nil {
				return read
			}

			return bare
		}
	}

	var out strings.Builder

	escaped := false

	for _, c := range text {
		special := c == ';' || c == '#'

		switch {
		case escaped:
			if !special && c != '\\' {
				out.WriteByte('\\')
			}

			out.WriteRune(c)

			escaped = false
		case special:
			return strings.TrimSpace(out.String())
		case c == '\\':
			escaped = true
		default:
			out.WriteRune(c)
		}
	}

	return out.String()
}
