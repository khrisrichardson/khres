// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package steps reads the steps of a document that shows how to set something up, and finds
// what went wrong when they were followed in a repository that holds nothing of this one.
package steps

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	goldmarktext "github.com/yuin/goldmark/text"
	"golang.org/x/tools/txtar"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
)

// The rules of what Judge finds.
const (
	// RuleFails is a step that fails.
	RuleFails = "step-fails"
	// RuleIdle is a pin that the steps leave where it was.
	RuleIdle = "step-moves-nothing"
	// RuleUnguarded is a control that ends otherwise than it must.
	RuleUnguarded = "step-guard-missing"
)

// Shell is the language of a block that is run. The others are of files.
const Shell = "bash"

// ErrNoSteps is why a document that shows no command was not followed.
var ErrNoSteps = errors.New("it shows no command to run")

// errNoFile is why a block could not be written to a file.
var errNoFile = errors.New("no text before it names the file it is, as `dagger.toml`")

// Step is a block of a document: a command to run, or the contents of a file.
type Step struct {
	// Line is where the block starts in the document.
	Line int
	// File is what the block is the contents of, or "" for a command.
	File string
	// Text is the block's.
	Text string
}

// Of returns the steps of a document, in order. The file of a block that is no command is
// the last that the text before it names with the block's language for its ending. A block in
// a list or a quote, or in another language, is an example, and no step.
func Of(document string) ([]Step, error) {
	var (
		all  []Step
		runs bool
	)

	lines := strings.SplitAfter(document, "\n")

	source := []byte(document)
	parsed := goldmark.DefaultParser().Parse(goldmarktext.NewReader(source))

	for node := parsed.FirstChild(); node != nil; node = node.NextSibling() {
		block, ok := node.(*ast.FencedCodeBlock)
		if !ok || block.Lines().Len() == 0 {
			continue
		}

		step := Step{
			Line: strings.Count(document[:block.Lines().At(0).Start], "\n") + 1,
			Text: string(block.Lines().Value(source)),
		}

		switch language := string(block.Language(source)); language {
		case Shell:
			runs = true
		case "toml", "yaml":
			named := regexp.MustCompile("`([\\w.-]+\\."+language+")`").
				FindAllStringSubmatch(strings.Join(lines[:step.Line-1], ""), -1)
			if len(named) == 0 {
				return nil, fmt.Errorf("line %d: %w", step.Line, errNoFile)
			}

			step.File = named[len(named)-1][1]
		default:
			continue
		}

		all = append(all, step)
	}

	if !runs {
		return nil, ErrNoSteps
	}

	return all, nil
}

// Ended is how a step or a control ended.
type Ended struct {
	Status int
	Output string
}

// Guard is a control that is run after the steps, and has to fail.
type Guard struct {
	// Name says what it shows, and Says what it has to say as it fails.
	Name, Says string
	Ended      Ended
}

// Followed is what came of the steps of a document.
type Followed struct {
	// Document is its path, and Steps its steps, of which Ended has those that ran.
	Document string
	Steps    []Step
	Ended    []Ended
	// Before and After are the files with a pin, by path, before the first step and after the
	// last.
	Before, After map[string]string
	Guards        []Guard
}

// Judge returns what is wrong with f. A step after one that failed was not run, so nothing
// more is judged then.
func (f *Followed) Judge() []checks.Finding {
	var found []checks.Finding

	add := func(rule, format string, args ...any) {
		found = append(found, checks.Finding{
			URI: f.Document, Rule: rule, Message: fmt.Sprintf(format, args...),
		})
	}

	for i, e := range f.Ended {
		if e.Status != 0 {
			add(RuleFails, "the step at line %d ended with status %d: %s",
				f.Steps[i].Line, e.Status, end(e.Output))

			return found
		}
	}

	for _, file := range slices.Sorted(maps.Keys(f.Before)) {
		if f.After[file] == f.Before[file] {
			add(RuleIdle, "the steps leave %s as it was, with a pin that is years old", file)
		}
	}

	for _, g := range f.Guards {
		if g.Ended.Status == 0 || !strings.Contains(g.Ended.Output, g.Says) {
			add(RuleUnguarded, "%s ended with status %d, and had to fail and say %q: %s",
				g.Name, g.Ended.Status, g.Says, end(g.Ended.Output))
		}
	}

	return found
}

// longestEnd is how many characters of an output a finding has.
const longestEnd = 1000

// end returns the last of output, on one line.
func end(output string) string {
	text := []rune(strings.Join(strings.Fields(output), " "))
	if len(text) > longestEnd {
		return "…" + string(text[len(text)-longestEnd:])
	}

	return string(text)
}

// repository is a repository's files, in one, since Go embeds no directory with a go.mod.
//
//go:embed repository.txtar
var repository []byte

// Repository returns the files of a repository before the first step, each with a pin that is
// years old but for the code.
func Repository() []txtar.File { return txtar.Parse(repository).Files }

// Pinned returns those of files with a pin.
func Pinned(files []txtar.File) map[string]string {
	pinned := map[string]string{}

	for _, f := range files {
		if text := string(f.Data); path.Base(f.Name) == "go.mod" || strings.Contains(text, "# pin: ") {
			pinned[f.Name] = text
		}
	}

	return pinned
}
