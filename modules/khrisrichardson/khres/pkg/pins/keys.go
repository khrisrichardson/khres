// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// scheme is a URL's scheme and its separator, such as https://.
var scheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://`)

// Key returns the key a value pinned by setter, a bare setter, goes under: the
// setter itself, without its scheme, upper-cased, with every run of characters
// that are neither letters nor digits written as one underscore. So the key
// says where its value comes from, and two setters cannot share one:
// https://packages.wolfi.dev/os?name=git gives PACKAGES_WOLFI_DEV_OS_NAME_GIT.
func Key(setter string) string {
	var b strings.Builder

	gap := false

	for _, r := range scheme.ReplaceAllString(setter, "") {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if gap && b.Len() > 0 {
				b.WriteByte('_')
			}

			b.WriteRune(unicode.ToUpper(r))

			gap = false

			continue
		}

		gap = true
	}

	return b.String()
}

// keyName matches a key named as Key names one: upper-case letters, digits and
// underscores, such as a variable's. A key in any other case, such as a
// schema's version field, is not one Key names.
var keyName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// BareSetter returns the setter a template pins one value by: its one setter,
// alone or inside a longer value, as git=${S}, or the setter it opens with when
// every other setter of the template extends it, as a source build's tag and
// commit, ${S}@sha1:${S?ref/hash/string}, extend S. A template that composes a
// value around setters, such as an engine image's, which names the image by its
// release and digest, pins by none of them, and BareSetter returns false. So
// does one of several facts of a file, as ${dagger.toml}@${dagger.toml@digest},
// since each is a fact of its own.
func BareSetter(template string) (string, bool) {
	names := setters.Names(template)
	if len(names) == 0 {
		return "", false
	}

	bare := names[0]
	if len(names) > 1 && !strings.HasPrefix(template, "${"+bare+"}") {
		return "", false
	}

	if _, isFile := SetterFile(bare); isFile && len(names) > 1 {
		return "", false
	}

	for _, name := range names[1:] {
		if !strings.HasPrefix(name, bare) {
			return "", false
		}
	}

	return bare, true
}

// MisnamedKey reports whether a pin's key should be Key of its setter and is
// not: an upper-case key whose template pins one value by a bare setter, as
// BareSetter reads one. A key whose template composes a value around setters
// mirrors none of them, so it is never misnamed.
func MisnamedKey(p *Pin) bool {
	if !keyName.MatchString(p.Key) {
		return false
	}

	bare, ok := BareSetter(p.Template)

	return ok && p.Key != Key(bare)
}
