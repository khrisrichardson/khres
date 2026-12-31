// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package settings

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// The settings of a registry that log in to it. A name with an underscore is one that npm
// takes for a registry's alone, never for every one.
const (
	authToken = "_authToken"
	basicAuth = "_auth"
	basicPart = "_password"
	username  = "username"
)

// errNone is why a file without a token is refused: whoever gives one means to log in
// somewhere.
var errNone = errors.New("the .npmrc holds no token of a registry, as " + example)

// example is the name of the token of a registry.
const example = "//npm.example.com/:_authToken="

// Tokens are the tokens of an .npmrc, each of one registry. A nil *Tokens has none.
type Tokens struct {
	// logins are the values of the settings above, by the whole name of each.
	logins map[string]string
	// ignored are those that Ignored names.
	ignored []string
}

// Parse returns the tokens that contents, an .npmrc, holds. It reads nothing else of it:
// which registry a package is from is for the workspace to say, and not for whoever has a
// token. Ignored names what of it whoever gave it may have meant to count. It refuses a file
// with no login to any registry.
func Parse(contents string) (*Tokens, error) {
	t := &Tokens{logins: map[string]string{}}

	for key, value := range Read(contents) {
		of, name := "", key
		if before, after, ok := strings.CutLast(key, ":"); ok {
			of, name = before, after
		}

		if value == "" {
			continue
		}

		switch ofRegistry := strings.HasPrefix(of, "//"); {
		case name == "registry":
			t.ignore("registry and @scope:registry are not read: a pin's repository_url, or the " +
				".npmrc beside a package-lock.json, says which registry a package is from")
		case name == authToken && !ofRegistry:
			t.ignore(authToken + " is not read with no registry before it, as in " + example)
		case name == username, name == basicAuth, name == basicPart:
			t.ignore(name + " is not supported: only " + authToken + " logs in to a registry")
		}

		if strings.HasPrefix(of, "//") && slices.Contains(
			[]string{authToken, basicAuth, basicPart}, name) {
			t.logins[key] = value
		}
	}

	if len(t.logins) == 0 {
		return nil, errNone
	}

	return t, nil
}

// Ignored returns why each kind of setting of the .npmrc that would say where a package is
// from, or log in to a registry, does neither here. It names the setting, and neither its
// value nor its registry or scope.
func (t *Tokens) Ignored() []string {
	if t == nil {
		return nil
	}

	return slices.Clone(t.ignored)
}

// lastPart matches the last element of a path, or the slash after it.
var lastPart = regexp.MustCompile(`([^/]+|/)$`)

// Of returns the token of the registry at address, a URL, and whether there is one. As npm
// does, it takes that of the longest path the address is under, and that of no other host or
// port. It fails for a registry whose login is not a token that is written there, and for
// one with a token that would get it in the clear: a line of an .npmrc says nothing of the
// scheme, so the address alone would decide that. A registry on this machine may. It fails
// too for an address that could be read as one under another path.
// https://github.com/npm/npm-registry-fetch/blob/main/lib/auth.js finds it so.
func (t *Tokens) Of(address string) (token string, ok bool, err error) {
	if t == nil {
		return "", false, nil
	}

	at, err := url.Parse(address)
	if err != nil {
		return "", false, fmt.Errorf("read the registry's address: %w", err)
	}

	if steps(at.Path) {
		return "", false, errors.New("the registry's address has a . or .. in its path, so which " +
			"token it is for is not clear: write the path without")
	}

	host := strings.ToLower(at.Host)
	host = strings.TrimSuffix(host, map[string]string{"https": ":443", "http": ":80"}[at.Scheme])

	of := "//" + host + strings.TrimSuffix(at.EscapedPath(), "/") + "/"
	for ; len(of) > len("//"); of = lastPart.ReplaceAllString(of, "") {
		token, ok = t.logins[of+":"+authToken]

		switch {
		case ok && strings.Contains(token, "${"):
			return "", false, fmt.Errorf("the .npmrc's token of %s names a variable, which is "+
				"not set here: write the token itself", of)
		case ok && at.Scheme != "https" && !local(at.Hostname()):
			return "", false, fmt.Errorf("the registry's address begins with %s://, which would send "+
				"the .npmrc's token of %s unencrypted: write it with https://", at.Scheme, of)
		case ok:
			return token, true, nil
		}

		for _, name := range []string{basicAuth, basicPart} {
			if t.logins[of+":"+name] != "" {
				return "", false, fmt.Errorf("the .npmrc logs in to %s by %s, and only %s is read",
					of, name, authToken)
			}
		}
	}

	return "", false, nil
}

// steps reports whether an element of path, decoded, stands for its directory or the one
// above. A backslash counts as a slash, as it does for whoever reads a URL as browsers do.
func steps(path string) bool {
	return slices.ContainsFunc(
		strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }),
		func(element string) bool { return element == "." || element == ".." },
	)
}

// local reports whether host is this machine, which no network is between.
func local(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

// ignore has Ignored say why, once.
func (t *Tokens) ignore(why string) {
	if !slices.Contains(t.ignored, why) {
		t.ignored = append(t.ignored, why)
	}
}

// key is what With keeps tokens under.
type key struct{}

// With returns a context whose calls ask registries with tokens.
func With(ctx context.Context, tokens *Tokens) context.Context {
	return context.WithValue(ctx, key{}, tokens)
}

// From returns the tokens that With gave ctx, or nil.
func From(ctx context.Context) *Tokens {
	tokens, _ := ctx.Value(key{}).(*Tokens)

	return tokens
}
