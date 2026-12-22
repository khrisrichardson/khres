// Package main is a Dagger module that checks the repository's commits with
// the grammar releases read them by, and that a release announces each break
// of a Dagger interface.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/conventionalcommits-org-validate/internal/dagger"
	"dagger/conventionalcommits-org-validate/internal/dagger/clients/wolfi"
)

// ConventionalcommitsOrgValidate checks the repository's commits with the
// grammar releases read them by, and that a release announces each break of a
// Dagger interface.
type ConventionalcommitsOrgValidate struct{}

// commitsFiles is what Commits reads: the history it reads HEAD's message and
// changes from, and .conform.yaml, whose copy of the types it holds to the
// grammar's.
var commitsFiles = declaration.Files{Inputs: []string{conformFile}, History: true}

// conformFile is conform's policy, which lists the types its own header check
// admits besides feat and fix.
const conformFile = ".conform.yaml"

// markdownFiles are the files a decision record may be, wherever the workspace
// keeps them and whatever it names them: a record is known by its sections,
// as templates gives them, not by its path.
const markdownFiles = "**/*.md"

// A template is an established form of a decision record: the top-level
// sections that mark a Markdown file as a record of it, and the one of them
// that holds the decision.
type template struct {
	name     string
	sections []string
	decision string
}

// templates are the forms of decision record a file is read as, each by the
// sections every record of it has. adr-tools writes Michael Nygard's form,
// Status, Context, Decision and Consequences, and its Context and Decision
// are what every record of that form keeps, whatever else it adds or leaves
// out; MADR's template marks its Considered Options and Decision Outcome as
// required, and the Decision Outcome holds the decision, with its optional
// Consequences and Confirmation subsections.
var templates = []template{
	{name: "adr-tools", sections: []string{"Context", "Decision"}, decision: "Decision"},
	{
		name:     "MADR",
		sections: []string{"Considered Options", "Decision Outcome"},
		decision: "Decision Outcome",
	},
}

// Commits fails when HEAD's message breaks the grammar releases read it by.
//
// It fails too when it could not read what it judges.
//
// It fails when HEAD's header is not one a release counts, when git reads a
// trailer the grammar does not know or misses one, or when HEAD changes a
// decision without saying why.
//
// A release counts a Conventional Commits header that release.Parse reads, of
// a type the release package knows, with a lower-case scope if it has one.
// Releases read every commit with that grammar to decide the version and the
// notes, so a header it misreads drops its change from both. It reads HEAD's
// message as its author wrote it, without the suffix a squash merge appends;
// of a merge, such as the one a forge checks a pull request at, the last
// parent's, the commit merged in.
//
// Its trailers are read with git interpret-trailers --parse, so they are the
// ones git and every tool on it read, and held to release.CheckTrailers. A
// commit that changes a decision record's decision section carries a
// Decision-Reason and a Link to the issue that decided it, as
// release.CheckDecisionReason holds. The change is HEAD's against its first
// parent: of a merge, everything the merge brings in.
//
// conform reads the header too, for its style rules, and needs the types to
// do so: it reads the description for its imperative and case rules only under
// its conventional policy, which also checks the type. A .conform.yaml must
// list the release package's types, so the two cannot admit different headers.
//
// Of a merge, it also fails when the commit merged in brings more than one
// commit onto the first parent: a pull request, checked at the merge a forge
// makes of it, must hold one commit, so that a squash merge lands that
// commit's message, the one these checks read, rather than the pull request's
// title, which none reads. A commit with one parent, such as a push to main,
// has no base to count from, and passes.
//
// Its receipt examines HEAD's commit, the one merged in of a merge, and
// .conform.yaml when there is one, and finds each rule broken, one result
// each. Reading HEAD, its trailers or its changes failing could not run,
// never a pass.
// +check
func (*ConventionalcommitsOrgValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	run, err := commitReceipt(ctx, commitsFiles.Source(ws), commitsFiles.Git(ws).Head())
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// commits is the name Commits' receipt gives the check that judged, which
// runs no tool but this module's own code and git's trailer parser.
const commits = "conventionalcommits-org-validate commits"

// commitReceipt returns Commits' receipt for head, read with src: the commit
// it judged, and .conform.yaml when it read one, and each rule it breaks. It
// returns why it could not run, if it could not.
func commitReceipt(
	ctx context.Context, src *core.Directory, head *core.GitRef,
) (*sarif.Run, error) {
	version, err := module.Version(ctx)
	run := outcome.NewRun(commits, version)

	if err != nil {
		return run, err
	}

	conform, err := conformAgrees(ctx, src)
	if err != nil {
		return run, err
	}

	commit, err := headCommit(ctx, head)
	if err != nil {
		return run, err
	}

	sha, err := commit.SHA(ctx)
	if err != nil {
		return run, fmt.Errorf("read HEAD's SHA: %w", err)
	}

	message, err := headMessage(ctx, head)
	if err != nil {
		return run, err
	}

	trailers, err := readTrailers(ctx, message)
	if err != nil {
		return run, err
	}

	changed, err := changedDecisions(ctx, head.TargetCommit())
	if err != nil {
		return run, err
	}

	merged, err := mergedCommits(ctx, head)
	if err != nil {
		return run, err
	}

	found := checkMessage(message, trailers, changed)
	if err := oneCommit(merged); err != nil {
		found = append(found, violation{rule: "one-commit", err: err})
	}

	judgeCommit(run, "git:"+sha, conform, found)

	return run, nil
}

// A violation is a rule HEAD breaks, and how.
type violation struct {
	rule string
	err  error
}

// conformCheck is what conformAgrees read of .conform.yaml: whether there was
// one, and, when its types are not the release package's, how they differ.
type conformCheck struct {
	read     bool
	disagree error
}

// judgeCommit fills run with what Commits examined, the commit at uri and the
// .conform.yaml conform says it read, and what it found: each violation of the
// commit's, and conform's types disagreeing, located at .conform.yaml.
func judgeCommit(run *sarif.Run, uri string, conform conformCheck, found []violation) {
	run.Results = []*sarif.Result{}

	run.AddDistinctArtifact(uri)

	for _, v := range found {
		run.Results = append(run.Results, commitResult(v.rule, uri, v.err))
	}

	if conform.read {
		run.AddDistinctArtifact(conformFile)

		if conform.disagree != nil {
			run.Results = append(run.Results, commitResult("conform-types", conformFile,
				conform.disagree))
		}
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// commitResult returns a result of rule at uri, saying err.
func commitResult(rule, uri string, err error) *sarif.Result {
	return sarif.NewRuleResult(rule).
		WithMessage(sarif.NewTextMessage(err.Error())).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(uri)))})
}

// checkMessage returns each rule message breaks, whose trailers git reads as
// trailers: the grammar's header and trailers, and, when it changes the
// decision section of each record in changed, saying why.
func checkMessage(message string, trailers []release.Trailer, changed []string) []violation {
	var found []violation

	if err := release.Check(message); err != nil {
		found = append(found, violation{rule: "header", err: err})
	}

	if err := release.CheckTrailers(message, trailers); err != nil {
		found = append(found, violation{rule: "trailers", err: err})
	}

	if len(changed) > 0 {
		if err := release.CheckDecisionReason(trailers); err != nil {
			found = append(found, violation{rule: "decision-reason", err: fmt.Errorf(
				"it changes the decision section of %s: %w", strings.Join(changed, ", "), err)})
		}
	}

	return found
}

// readTrailers returns the trailers git reads from message.
func readTrailers(ctx context.Context, message string) ([]release.Trailer, error) {
	const file = "/message"

	parsed, err := wolfi.New().Container(wolfi.WolfiContainerOpts{
		Packages: wolfiPackages, Lock: wolfiLock(),
	}).
		WithNewFile(file, message).
		WithExec([]string{"git", "interpret-trailers", "--parse", file}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("read HEAD's trailers: %w", declaration.Explain(err))
	}

	return release.ParseTrailers(parsed)
}

// changedDecisions returns the decision records whose decision section commit
// changes from its first parent's, sorted. Every Markdown file commit modifies
// is read, and one that is a record, before or after, as decision reads it, is
// compared. A record commit adds holds a decision made, not one changed, so it
// needs no reason: only the files commit modifies are compared.
func changedDecisions(ctx context.Context, commit *core.GitCommit) ([]string, error) {
	changes := commit.Changes().Filter(core.ChangesetFilterOpts{Include: []string{markdownFiles}})

	paths, err := changes.ModifiedPaths(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the Markdown files HEAD changes: %w", err)
	}

	var changed []string

	for _, p := range paths {
		before, err := changes.Before().File(p).Contents(ctx)
		if err != nil {
			return nil, err
		}

		after, err := changes.After().File(p).Contents(ctx)
		if err != nil {
			return nil, err
		}

		if decisionChanged(before, after) {
			changed = append(changed, p)
		}
	}

	slices.Sort(changed)

	return changed, nil
}

// decisionChanged reports whether a change of a Markdown file from before to
// after changes a decision: whether either is a decision record and their
// decision sections differ.
func decisionChanged(before, after string) bool {
	was, wasRecord := decision(before)
	is, isRecord := decision(after)

	return (wasRecord || isRecord) && was != is
}

// decision returns the decision section of document, a Markdown file, and
// whether it is a decision record: whether its top-level sections, those its
// level-two headings open, include every section of one of templates. The
// section is the lines from the heading of that template's decision to the
// next level-two heading or the end, its subsections included. A heading is
// matched as it is written, case aside, and a line in a fenced code block is
// no heading.
func decision(document string) (string, bool) {
	sections := map[string][]string{}

	var (
		current string
		fence   string
	)

	for line := range strings.SplitSeq(document, "\n") {
		trimmed := strings.TrimSpace(line)

		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
		case strings.HasPrefix(line, "## "):
			current = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "## ")))
		case strings.HasPrefix(line, "# "):
			current = ""
		}

		if current != "" {
			sections[current] = append(sections[current], line)
		}
	}

	for _, t := range templates {
		if !slices.ContainsFunc(t.sections, func(name string) bool {
			_, ok := sections[strings.ToLower(name)]

			return !ok
		}) {
			return strings.Join(sections[strings.ToLower(t.decision)], "\n"), true
		}
	}

	return "", false
}

// conformAgrees returns whether src has a .conform.yaml, and when it does
// and its types are not the release package's, how they differ.
func conformAgrees(ctx context.Context, src *core.Directory) (conformCheck, error) {
	ok, err := src.Exists(ctx, conformFile)
	if err != nil || !ok {
		return conformCheck{}, err
	}

	contents, err := src.File(conformFile).Contents(ctx)
	if err != nil {
		return conformCheck{}, err
	}

	got, err := conformTypes(contents)
	if err != nil {
		return conformCheck{}, fmt.Errorf("%s: %w", conformFile, err)
	}

	check := conformCheck{read: true}
	if want := withoutDefaults(release.Types); !slices.Equal(got, want) {
		check.disagree = fmt.Errorf("%s lists the types %s, but releases read %s besides "+
			"feat and fix", conformFile, strings.Join(got, ", "), strings.Join(want, ", "))
	}

	return check, nil
}

// conformTypes returns the types each commit policy of a .conform.yaml lists,
// sorted and once each.
func conformTypes(contents string) ([]string, error) {
	var policy struct {
		Policies []struct {
			Type string `yaml:"type"`
			Spec struct {
				Conventional struct {
					Types []string `yaml:"types"`
				} `yaml:"conventional"`
			} `yaml:"spec"`
		} `yaml:"policies"`
	}

	// Lenient: conform owns .conform.yaml's keys, and this reads only the commit types.
	if err := yaml.Unmarshal([]byte(contents), &policy); err != nil {
		return nil, err
	}

	var types []string

	for _, p := range policy.Policies {
		if p.Type == "commit" {
			types = append(types, p.Spec.Conventional.Types...)
		}
	}

	slices.Sort(types)

	return slices.Compact(types), nil
}

// withoutDefaults returns types, sorted, without feat and fix, which conform
// admits without being told.
func withoutDefaults(types []string) []string {
	out := slices.DeleteFunc(slices.Clone(types), func(t string) bool {
		return t == "feat" || t == "fix"
	})
	slices.Sort(out)

	return out
}

// mergedCommits returns how many commits, up to two, the last parent of the
// merge head names brings onto its first parent, or 0 when head names no merge.
func mergedCommits(ctx context.Context, head *core.GitRef) (int, error) {
	parents, err := head.TargetCommit().ParentSHAs(ctx)
	if err != nil {
		return 0, fmt.Errorf("read HEAD's parents: %w", err)
	}

	if len(parents) < 2 {
		return 0, nil
	}

	repo := head.AsRepository()

	commits, err := repo.Ref(parents[len(parents)-1]).Log(ctx, core.GitRefLogOpts{
		Limit: 2, Base: repo.Ref(parents[0]),
	})
	if err != nil {
		return 0, fmt.Errorf("list the commits HEAD merges: %w", err)
	}

	return len(commits), nil
}

// oneCommit returns an error when a merge brings merged commits, more than one,
// onto its first parent: a squash merge would land them under the pull
// request's title, which no check reads.
func oneCommit(merged int) error {
	if merged > 1 {
		return errors.New("it merges more than one commit, which a squash merge would land " +
			"under the pull request's title, a header nothing checks: squash them into one")
	}

	return nil
}

// headCommit returns the commit head names, or of a merge, its last parent:
// the commit merged in, whose message a squash merge lands.
func headCommit(ctx context.Context, head *core.GitRef) (*core.GitCommit, error) {
	commit := head.TargetCommit()

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return nil, fmt.Errorf("read HEAD's parents: %w", err)
	}

	if len(parents) > 1 {
		commit = head.AsRepository().Commit(parents[len(parents)-1])
	}

	return commit, nil
}

// headMessage returns the message of the commit head names, or of a merge, its
// last parent's.
func headMessage(ctx context.Context, head *core.GitRef) (string, error) {
	commit, err := headCommit(ctx, head)
	if err != nil {
		return "", err
	}

	message, err := commit.Message(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's message: %w", err)
	}

	return message, nil
}
