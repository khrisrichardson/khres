// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package fenced finds the fenced code blocks of Markdown, by the language each
// names, and writes other code in their place, so that a formatter of a
// language can format what Markdown holds of it.
//
// It finds them with goldmark, a CommonMark parser, so a block is what the
// specification says one is: fenced with backticks or tildes, three or more, and
// in a list or a block quote too.
package fenced

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// A Block is a fenced code block of a Markdown file.
type Block struct {
	// Language is the first word of its info string, in lower case.
	Language string
	// Body is the code it holds, as CommonMark reads it: without what indents the
	// block or quotes it.
	Body string
	// Line is the number of the line of the file its body starts on.
	Line int

	// start and end are where the lines of its body are in the file.
	start, end int
	// prefix is what indents or quotes them: the longest, since a line of the body may
	// be indented less than its fence.
	prefix string
}

// Blocks returns the blocks of in, a Markdown file, in one of langs, in order. A block
// names its language in the first word of its info string, in any case, so one of
// shellsession is not one of shell.
func Blocks(in string, langs ...string) []Block {
	var (
		blocks []Block
		source = []byte(in)
	)

	parsed := goldmark.DefaultParser().Parse(text.NewReader(source))

	// It fails only when the function it is given does.
	_ = ast.Walk(parsed, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		code, ok := node.(*ast.FencedCodeBlock)
		if !ok || !entering || code.Info == nil {
			return ast.WalkContinue, nil
		}

		info := code.Info.Segment

		words := strings.Fields(string(info.Value(source)))
		if len(words) == 0 || !slices.ContainsFunc(langs, func(lang string) bool {
			return strings.EqualFold(lang, words[0])
		}) {
			return ast.WalkContinue, nil
		}

		b := Block{
			Language: strings.ToLower(words[0]),
			Body:     string(code.Lines().Value(source)),
			Line:     strings.Count(in[:info.Start], "\n") + 2,
			start:    len(in),
		}

		if _, below, ok := strings.Cut(in[info.Stop:], "\n"); ok {
			b.start = len(in) - len(below)
		}

		b.end = b.start

		for _, line := range code.Lines().Sliced(0, code.Lines().Len()) {
			at := strings.LastIndex(in[:line.Start], "\n") + 1
			b.end = line.Stop

			if p := prefix(in[at:line.Start], line.Padding); len(p) > len(b.prefix) {
				b.prefix = p
			}
		}

		blocks = append(blocks, b)

		return ast.WalkContinue, nil
	})

	return blocks
}

// tabStop is how many columns apart CommonMark's tab stops are.
const tabStop = 4

// prefix returns before, what comes before a line of code, without the last padding
// columns of it, which are the code's: a tab can stand for both.
func prefix(before string, padding int) string {
	if padding == 0 {
		return before
	}

	var b strings.Builder

	for _, r := range before {
		if r != '\t' {
			b.WriteRune(r)

			continue
		}

		b.WriteString(strings.Repeat(" ", tabStop-b.Len()%tabStop))
	}

	return b.String()[:max(0, b.Len()-padding)]
}

// Splice returns in, a Markdown file, with the body of each block in one of langs, as
// Blocks returns them, replaced by what body returns for it, given the block's index
// among them and its body. What indents or quotes the block is put before each line,
// and a block whose body stays the same is left as it is. It fails naming the line of
// every block body fails on, or whose new body the block could not hold, as one with a
// line that closes its fence.
func Splice(
	in string, langs []string, body func(i int, body string) (string, error),
) (string, error) {
	var (
		b      strings.Builder
		errs   []error
		blocks = Blocks(in, langs...)
		want   = make([]string, len(blocks))
	)

	last := 0

	for i := range blocks {
		block := &blocks[i]

		got, err := body(i, block.Body)
		if err != nil {
			errs = append(errs, block.fails(err))

			continue
		}

		want[i] = got
		if got == block.Body {
			continue
		}

		b.WriteString(in[last:block.start])

		for line := range strings.Lines(got) {
			if strings.TrimSpace(line) == "" {
				b.WriteString(strings.TrimRight(block.prefix, " \t") + line)
			} else {
				b.WriteString(block.prefix + line)
			}
		}

		last = block.end
	}

	b.WriteString(in[last:])
	out := b.String()

	if len(errs) == 0 {
		errs = held(blocks, Blocks(out, langs...), want)
	}

	if len(errs) > 0 {
		return "", errors.Join(errs...)
	}

	return out, nil
}

// held returns an error for the first of blocks that does not hold its body of want
// once spliced, as spliced, the blocks of the new file, says. Those after it may be
// other blocks.
func held(blocks, spliced []Block, want []string) []error {
	for i := range blocks {
		if i >= len(spliced) || spliced[i].Body != want[i] {
			return []error{blocks[i].fails(errors.New("its fence can't hold the new code"))}
		}
	}

	return nil
}

// fails returns err at the line of b's opening fence.
func (b *Block) fails(err error) error {
	return fmt.Errorf("line %d: %w", b.Line-1, err)
}
