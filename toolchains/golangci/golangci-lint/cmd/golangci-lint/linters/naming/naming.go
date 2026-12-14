// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package naming is a golangci-lint module plugin that holds package names to
// whole words, with the hierarchy of the import path carrying the domain, as
// Go's encoding/json does.
//
// A package name that runs two words together, such as pintransformers, is
// reported with the split it suggests, pin/transformers. The words come from
// the package itself: its comments and the words of its identifiers, split at
// their case boundaries. A package's doc comment nearly always spells its name
// out, so no dictionary is needed, and a word the package never uses is never
// a reason to report it. A name that is itself one of those words passes, as
// does Go's <package>test convention, such as httptest. A repository extends
// the words with terms of its own, each with a reason.
//
// It also reports names Go's style rules out outright (util, common, misc and
// their kin) and any package path element or identifier longer than the
// limit, 80 characters by default: a title belongs in a file's content, not
// its name.
package naming

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"strings"
	"unicode"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

//nolint:gochecknoinits // a golangci-lint module plugin registers itself in init
func init() {
	register.Plugin("naming", New)
}

const (
	// defaultMaxLength is the longest a path element or identifier may be.
	defaultMaxLength = 80
	// minWordLength is the shortest piece of a name that counts as a word, so
	// that a name never splits into fragments such as "a" or "in"; a term may
	// be shorter.
	minWordLength = 3
)

// Reasons are the prefixes a term's reason may start with.
var Reasons = []string{"upstream:", "initialism:", "convention:", "domain:"}

// meaningless are names that say nothing about what a package provides.
var meaningless = map[string]bool{
	"base": true, "common": true, "helper": true, "helpers": true, "misc": true,
	"shared": true, "util": true, "utils": true, "utility": true, "utilities": true,
}

// Term is a word a repository adds to every package's words, with why.
type Term struct {
	Term   string `json:"term"`
	Reason string `json:"reason"`
}

// Settings configure the analyzer.
type Settings struct {
	// Terms are words every package may use as a name or as part of one.
	Terms []Term `json:"terms"`
	// MaxLength is the longest a path element or identifier may be; 80 when zero.
	MaxLength int `json:"max-length"`
}

// Analyzer is the analyzer with no terms and the default length limit.
var Analyzer = mustAnalyzer(Settings{})

// plugin is the golangci-lint module plugin.
type plugin struct{ analyzer *analysis.Analyzer }

// New returns the plugin for its settings, refusing a term without a known reason.
func New(settings any) (register.LinterPlugin, error) {
	s, err := register.DecodeSettings[Settings](settings)
	if err != nil {
		return nil, fmt.Errorf("decode naming settings: %w", err)
	}

	analyzer, err := NewAnalyzer(s)
	if err != nil {
		return nil, err
	}

	return plugin{analyzer: analyzer}, nil
}

// BuildAnalyzers returns the plugin's analyzer.
func (p plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{p.analyzer}, nil
}

// GetLoadMode returns the load mode the analyzer needs: syntax only.
func (plugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

// NewAnalyzer returns an analyzer for settings, refusing a term whose reason
// starts with none of Reasons.
func NewAnalyzer(s Settings) (*analysis.Analyzer, error) {
	terms := map[string]bool{}

	for _, t := range s.Terms {
		if !hasReason(t.Reason) {
			return nil, fmt.Errorf("naming term %q: reason %q must start with one of %s",
				t.Term, t.Reason, strings.Join(Reasons, " "))
		}

		terms[strings.ToLower(t.Term)] = true
	}

	limit := s.MaxLength
	if limit == 0 {
		limit = defaultMaxLength
	}

	c := checker{terms: terms, limit: limit}

	return &analysis.Analyzer{
		Name: "naming",
		Doc:  "checks that package names are whole words and that names stay within a length limit",
		Run:  c.run,
	}, nil
}

func mustAnalyzer(s Settings) *analysis.Analyzer {
	a, err := NewAnalyzer(s)
	if err != nil {
		panic(err)
	}

	return a
}

func hasReason(reason string) bool {
	for _, r := range Reasons {
		if strings.HasPrefix(reason, r) && strings.TrimSpace(strings.TrimPrefix(reason, r)) != "" {
			return true
		}
	}

	return false
}

type checker struct {
	terms map[string]bool
	limit int
}

func (c checker) run(pass *analysis.Pass) (any, error) {
	if len(pass.Files) == 0 {
		return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
	}

	at := pass.Files[0].Name.Pos()
	name := strings.TrimSuffix(pass.Pkg.Name(), "_test")

	if name == "main" {
		// A command is named by its directory.
		name = path.Base(pass.Pkg.Path())
	}

	for element := range strings.SplitSeq(pass.Pkg.Path(), "/") {
		if len(element) > c.limit {
			pass.Reportf(at, "path element %q is %d characters, over the limit of %d",
				element, len(element), c.limit)
		}
	}

	for part := range strings.SplitSeq(name, "-") {
		c.checkName(pass, at, part, c.words(pass.Files, part))
	}

	c.checkIdentifiers(pass)

	return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
}

func (c checker) checkName(pass *analysis.Pass, at token.Pos, name string, words map[string]bool) {
	lower := strings.ToLower(name)

	switch {
	case meaningless[lower]:
		pass.Reportf(at, "package name %q says nothing about what it provides; name it for that", name)
	case c.word(lower, words):
	case strings.HasSuffix(lower, "test") && c.word(strings.TrimSuffix(lower, "test"), words):
		// Go's <package>test convention, as in httptest.
	default:
		if split := c.split(lower, words); len(split) > 1 {
			pass.Reportf(at, "package name %q runs words together; give each its own path element: %s",
				name, strings.Join(split, "/"))
		}
	}
}

func (c checker) checkIdentifiers(pass *analysis.Pass) {
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && len(id.Name) > c.limit {
				pass.Reportf(id.Pos(), "identifier %s is %d characters, over the limit of %d",
					id.Name, len(id.Name), c.limit)
			}

			return true
		})
	}
}

// word reports whether s is one of the words or terms, or the plural of one.
func (c checker) word(s string, words map[string]bool) bool {
	if s == "" {
		return false
	}

	for _, w := range []string{s, strings.TrimSuffix(s, "s"), strings.TrimSuffix(s, "es")} {
		if w != "" && (words[w] || c.terms[w]) {
			return true
		}
	}

	return false
}

// split returns the fewest words, each of at least three letters unless it is
// a term, that s is made of, or nil when it is made of none.
func (c checker) split(s string, words map[string]bool) []string {
	best := make([][]string, len(s)+1)
	best[0] = []string{}

	for end := 1; end <= len(s); end++ {
		for start := range end {
			if best[start] == nil {
				continue
			}

			piece := s[start:end]
			if !c.terms[piece] && (len(piece) < minWordLength || !c.word(piece, words)) {
				continue
			}

			if best[end] == nil || len(best[start])+1 < len(best[end]) {
				best[end] = append(append([]string{}, best[start]...), piece)
			}
		}
	}

	return best[len(s)]
}

// words returns the lower-cased words of files' comments and identifiers,
// splitting identifiers at their case boundaries and digits, without name
// itself: a package's doc names it, which proves nothing about its words.
func (checker) words(files []*ast.File, name string) map[string]bool {
	words := map[string]bool{}
	add := func(text string) {
		for _, w := range splitWords(text) {
			words[strings.ToLower(w)] = true
		}
	}

	for _, file := range files {
		for _, group := range file.Comments {
			add(group.Text())
		}

		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				add(id.Name)
			}

			return true
		})
	}

	delete(words, strings.ToLower(name))

	return words
}

// splitWords splits text into runs of letters, breaking a run where a lower-case
// letter meets an upper-case one, and where an initialism meets a word, as in
// HTTPServer.
func splitWords(text string) []string {
	var words []string

	runes := []rune(text)
	start := -1

	for i, r := range runes {
		if !unicode.IsLetter(r) {
			if start >= 0 {
				words = append(words, string(runes[start:i]))
				start = -1
			}

			continue
		}

		if start < 0 {
			start = i

			continue
		}

		prev := runes[i-1]
		if unicode.IsLower(prev) && unicode.IsUpper(r) ||
			unicode.IsUpper(prev) && unicode.IsUpper(r) && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
			words = append(words, string(runes[start:i]))
			start = i
		}
	}

	if start >= 0 {
		words = append(words, string(runes[start:]))
	}

	return words
}
