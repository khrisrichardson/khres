// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package generatedtest counts what a test renders of a generator's templates, so that a
// branch no test renders is found before a module renders it first.
package generatedtest

import (
	"fmt"
	"slices"
	"strconv"
	"text/template"
	"text/template/parse"
)

// marker is the function that a counted template calls in each outcome of a branch.
const marker = "outcome"

// Counted returns a copy of t, with every template associated with it, that renders what t
// does, and unrendered, which returns the outcomes of their branches that the copy has not
// rendered so far, sorted, each as "main.go.tmpl:22:5: if .Files is true".
//
// An if and a with have two outcomes, whether the template says what the second renders
// or not. A range has one, since over nothing it renders no text of its own.
func Counted(
	t *template.Template,
) (counted *template.Template, unrendered func() []string, err error) {
	left := map[string]bool{}

	counted, err = t.Clone()
	if err != nil {
		return nil, nil, fmt.Errorf("copy the templates: %w", err)
	}

	counted.Funcs(template.FuncMap{marker: func(outcome string) string {
		delete(left, outcome)

		return ""
	}})

	for _, each := range t.Templates() {
		if each.Tree == nil {
			continue
		}

		marked := marking{Tree: each.Copy(), left: left}
		if err := marked.list(marked.Root); err != nil {
			return nil, nil, err
		}

		if _, err := counted.AddParseTree(each.Name(), marked.Tree); err != nil {
			return nil, nil, fmt.Errorf("add %s to the copy: %w", each.Name(), err)
		}
	}

	return counted, func() []string {
		names := make([]string, 0, len(left))
		for outcome := range left {
			names = append(names, outcome)
		}

		slices.Sort(names)

		return names
	}, nil
}

// marking is a template whose branches are being marked, and the outcomes marked so far.
type marking struct {
	*parse.Tree

	left map[string]bool
}

// list marks each outcome of the branches in l, and of those in them.
func (m *marking) list(l *parse.ListNode) error {
	if l == nil {
		return nil
	}

	for _, node := range l.Nodes {
		var err error

		switch node := node.(type) {
		case *parse.IfNode:
			err = m.both("if", &node.BranchNode)
		case *parse.WithNode:
			err = m.both("with", &node.BranchNode)
		case *parse.RangeNode:
			if err = m.list(node.ElseList); err == nil {
				err = m.outcome(node.List, "range", &node.BranchNode, "is not empty")
			}
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// both marks the two outcomes of b, an if or a with.
func (m *marking) both(kind string, b *parse.BranchNode) error {
	if b.ElseList == nil {
		b.ElseList = &parse.ListNode{NodeType: parse.NodeList}
	}

	if err := m.outcome(b.List, kind, b, "is true"); err != nil {
		return err
	}

	return m.outcome(b.ElseList, kind, b, "is false")
}

// outcome marks l, what b renders when its pipeline is as is says, and the branches in it.
func (m *marking) outcome(l *parse.ListNode, kind string, b *parse.BranchNode, is string) error {
	if err := m.list(l); err != nil {
		return err
	}

	at, _ := m.ErrorContext(b.Pipe)
	name := fmt.Sprintf("%s: %s %s %s", at, kind, b.Pipe, is)

	call, err := parse.Parse(marker, "{{"+marker+" "+strconv.Quote(name)+"}}", "", "",
		map[string]any{marker: true})
	if err != nil {
		return fmt.Errorf("mark %s: %w", name, err)
	}

	m.left[name] = true
	l.Nodes = slices.Concat(call[marker].Root.Nodes, l.Nodes)

	return nil
}
