// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package lock

import (
	"cmp"
	"encoding/json"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// settingsFile is npm's settings of the project in its directory.
const settingsFile = ".npmrc"

// registries are where the packages of a lock are installed from when it does not say.
type registries struct {
	// mirrors are the places that npm's own registry is mirrored at.
	mirrors []string
	// all is the registry set for every package, and scoped those set for the packages of a
	// scope, by the scope with its @. One is "" when none is set.
	all    string
	scoped map[string]string
	// unknown are those set for a scope with one of npm's ${variables} in its name, which
	// may be any.
	unknown []string
}

// read takes the registries that contents, an .npmrc, sets, as npm reads it. It takes nothing
// else from it, and says nothing of it, since the file can hold a token.
func (r *registries) read(contents string) {
	r.scoped = map[string]string{}

	lines := strings.FieldsFunc(contents, func(c rune) bool { return c == '\r' || c == '\n' })
	for _, line := range lines {
		// What follows is under the section, where npm looks for no setting.
		if section.MatchString(line) {
			return
		}

		key, value, _ := strings.Cut(line, "=")
		key, value = plain(key), plain(value)

		switch scope, isScoped := strings.CutSuffix(key, ":registry"); {
		case isScoped && strings.Contains(scope, "${"):
			r.unknown = append(r.unknown, value)
		case isScoped:
			r.scoped[scope] = value
		case key == "registry":
			r.all = value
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

// npm reports whether the package name that a lock resolves from resolved, or from nowhere
// it says when that is empty, is from npm's own registry or a mirror of it.
func (r *registries) npm(name, resolved string) bool {
	if resolved != "" && !isAt(placeOf(resolved), policy.NpmRegistry) {
		return r.mirrored(resolved)
	}

	scope, _, _ := strings.Cut(name, "/")

	set := r.scoped[scope]
	if set == "" && strings.HasPrefix(scope, "@") &&
		slices.ContainsFunc(r.unknown, func(address string) bool { return !r.mirrored(address) }) {
		return false
	}

	set = cmp.Or(set, r.all)

	return set == "" || r.mirrored(set)
}

// mirrored reports whether address is npm's own registry or a mirror of it.
func (r *registries) mirrored(address string) bool {
	place := placeOf(address)
	if isAt(place, policy.NpmRegistry) {
		return true
	}

	for _, mirror := range r.mirrors {
		if isAt(place, mirror) {
			return true
		}
	}

	return false
}

// placeOf returns the host of address, a URL, in lower case, with its path, or "" for what
// is no URL of a host, or has one of npm's ${variables}, which only npm knows the value of.
func placeOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || strings.Contains(address, "${") {
		return ""
	}

	host := strings.ToLower(u.Host)
	host = strings.TrimSuffix(host, map[string]string{"https": ":443", "http": ":80"}[u.Scheme])

	return host + strings.TrimSuffix(path.Clean("/"+u.Path), "/")
}

// isAt reports whether place is registry, a host or a path under one, or under it, by whole
// path elements.
func isAt(place, registry string) bool {
	return strings.HasPrefix(place+"/", registry+"/")
}
