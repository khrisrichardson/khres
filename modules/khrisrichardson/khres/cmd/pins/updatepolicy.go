// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/pins/behind"
	"dagger/pins/internal/dagger"
)

// The rules of the check: a rule of the policy, or a name the clients setting leaves out,
// that does nothing, a client ahead of its server, and one with no version to move to.
const (
	updatePolicyRule  = "update-policy"
	clientAheadRule   = "client-ahead"
	clientNowhereRule = "client-without-version"
)

// updatePolicyFiles is what UpdatePolicy reads: the policy, and what finding the
// marked pins and the requirements of each go.mod reads.
var updatePolicyFiles = declaration.Files{
	Inputs: slices.Concat(
		khrespins.MarkedPatterns, requirements.Patterns,
		[]string{policy.File, declaration.AttributesFiles}),
}

// UpdatePolicy fails when update-policy.yaml has a rule that no pin or requirement matches.
//
// A misspelled name leaves the pins it was meant for to another rule, or to none, and
// nothing else says so: a lookup, apply and floors go by the rules that match. So a hold
// with a wrong name holds nothing. A name whose last pin was removed is found too.
//
// A rule matches the marked pins, and the modules each go.mod requires, indirect ones too,
// since floors goes by a rule for those. A rule that cannot be read is found as well.
//
// It fails too when a client library is ahead of the server that the clients setting keeps
// it behind, in any go.mod, as a direct requirement or an indirect one, and when the policy
// leaves such a client no version at all. A client that its go.mod replaces is judged by the
// version of the replacement. One replaced by a directory or another module can't be judged,
// and a note of the receipt names it. A statement of the setting that names nothing in
// the workspace, or a server at two versions, cannot be judged.
//
// A note of the receipt says so when the policy turns Go's checksum database off.
//
// Its receipt examines the policy, and the go.mod files where the setting names a client. It
// finds each rule and each name in one that matches nothing. A workspace without a policy
// has nothing to examine, so the check could not run there.
// +check
func (p *Pins) UpdatePolicy(ctx context.Context, ws *dagger.Workspace) error {
	return updatePolicy(ctx, treedirectory.Tree{Directory: updatePolicyFiles.Source(ws)}, p.Clients)
}

// updatePolicy is UpdatePolicy of source, with clients as the setting.
func updatePolicy(ctx context.Context, source tree.Tree, clients []string) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("pins update-policy", version)

	if err == nil {
		err = judgePolicy(ctx, run, source, clients)
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// judgePolicy fills run with what is wrong with source's update policy, and with the clients
// that the setting clients keeps behind a server, or returns why it could not judge them.
func judgePolicy(
	ctx context.Context, run *sarif.Run, source tree.Tree, clients []string,
) error {
	found, err := unmatchedRules(ctx, source)
	if err != nil {
		return err
	}

	checked, err := behind.Check(ctx, source, clients)
	if err != nil {
		return err
	}

	outcome.Reported(run, outcome.KindFile, append(checked.Files, policy.File)...)
	judge(run, append(found, clientsAhead(checked)...))
	noteUnjudged(run, checked.Unjudged)

	contents, err := source.Contents(ctx, policy.File)
	if err != nil {
		return err
	}

	// A policy that can't be read is a finding by now.
	if _, unread := policy.Read(contents); unread != nil {
		return nil //nolint:nilerr // unmatchedRules has it as a finding
	}

	return noteUnverified(ctx, run, source)
}

// unmatchedRules returns a finding for each thing wrong with source's update policy: a
// rule that cannot be read, or that names what no marked pin of source, nor a requirement
// of a go.mod, is.
func unmatchedRules(ctx context.Context, source tree.Tree) ([]finding, error) {
	ok, err := source.Exists(ctx, policy.File)
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, fmt.Errorf("there is no %s, so every pin moves to patches only: write one, "+
			"which needs no more than \"packageRules: []\" to keep it so", policy.File)
	}

	contents, err := source.Contents(ctx, policy.File)
	if err != nil {
		return nil, err
	}

	stated, wrong := policy.Read(contents)
	if wrong == nil {
		marked, err := khrespins.Marked(ctx, source)
		if err != nil {
			return nil, err
		}

		required, err := requirements.Pins(ctx, source)
		if err != nil {
			return nil, err
		}

		wrong = stated.Unmatched(append(marked, required...))
	}

	found := []finding{}

	for _, each := range apart(wrong) {
		found = append(found, finding{
			uri: policy.File, rule: updatePolicyRule, message: each.Error(),
		})
	}

	return found, nil
}

// clientsAhead returns a finding for each thing wrong with the clients that checked has.
func clientsAhead(checked *behind.Checked) []finding {
	rules := map[behind.Kind]string{
		behind.Ahead: clientAheadRule, behind.Empty: clientNowhereRule, behind.Unused: updatePolicyRule,
	}

	found := make([]finding, len(checked.Wrong))
	for i, wrong := range checked.Wrong {
		found[i] = finding{
			uri: wrong.File, line: wrong.Line, rule: rules[wrong.Kind], message: wrong.Message,
		}
	}

	return found
}

// unjudgedClientsID names the note of the clients that nothing judged.
const unjudgedClientsID = "clients-not-judged"

// noteUnjudged notes on run how many clients nothing judged, if any, and which they are.
func noteUnjudged(run *sarif.Run, unjudged []string) {
	if len(unjudged) > 0 {
		note(run, unjudgedClientsID, fmt.Sprintf("%d of the clients can't be judged, since their "+
			"version is not known: %s", len(unjudged), strings.Join(unjudged, "; ")))
	}
}

// apart returns the errors err joins, err alone when it joins none, or none when it
// is nil.
func apart(err error) []error {
	if err == nil {
		return nil
	}

	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		return joined.Unwrap()
	}

	return []error{err}
}
