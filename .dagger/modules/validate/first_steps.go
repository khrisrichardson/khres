// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/validate/steps"
)

// firstStepsScript follows the steps in a container.
//
//go:embed first_steps.sh
var firstStepsScript string

// firstSteps is the document whose steps FirstSteps follows.
const firstSteps = "docs/first-steps.md"

// agedAdvisories is the control of what is left to guard the known vulnerabilities where a
// workspace skips the check that asks for them anew.
const agedAdvisories = `sed -i 's/"askedOn": "[^"]*"/"askedOn": "2020-01-01"/' advisories.json
dagger check pins/advisories-age
`

// FirstSteps fails when a repository that holds nothing of this one can't be set up, or kept
// current, by the steps of docs/first-steps.md.
//
// It plants a repository whose pins are years old and follows the document there from top to
// bottom, with the modules at commit: it runs each shell block, and writes each other block
// to the file that the text before it names. It finds:
//
//   - a step that fails, the plain dagger check at the end of each run among them;
//   - a pin that the steps leave where it was;
//   - advisories that are years old and that no check reports, with the check skipped that
//     the document says to skip.
//
// The modules carry no marker here, where the document has one: the commit may have no tag
// yet, and then what is newer is unknown.
//
// It is not a check, since commit has to be public before a module can be installed at it,
// and since it asks the registries and the vulnerability databases.
// +cache="session"
func (*Validate) FirstSteps(
	ctx context.Context,
	// The GitHub repository the modules are in, as owner/name.
	repository string,
	// The commit to install them at, in full.
	commit string,
	// The image of an engine, by digest, whose Dagger CLI the steps are followed with.
	engineImage string,
	// The token that the document asks for. It needs no permission.
	githubToken *core.Secret,
	// The document to follow in place of the one at commit, such as a change to it.
	// +optional
	document *core.File,
	// A value made for this one run, which its receipt repeats.
	// +optional
	nonce string,
) error {
	return judgeSteps(ctx, nonce, func() (*steps.Followed, error) {
		if !namedEngine.MatchString(engineImage) {
			return nil, fmt.Errorf("%q: %w", engineImage, errEngineTag)
		}

		if document == nil {
			document = core.Git(github + repository).Commit(commit).Tree().File(firstSteps)
		}

		text, err := document.Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s at %s: %w", firstSteps, commit, err)
		}

		ctr := core.NewContainer().From(engineImage).
			WithEnvVariable("COMMIT", commit).
			WithSecretVariable("GITHUB_TOKEN", githubToken)

		return follow(ctx, ctr, text, commit, nonce)
	})
}

// judgeSteps is FirstSteps of what came of the steps that followed follows.
func judgeSteps(
	ctx context.Context, nonce string, followed func() (*steps.Followed, error),
) error {
	return keep(ctx, "validate first-steps", func(run *sarif.Run) error {
		outcome.Repeat(run, nonce)

		f, err := followed()
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, firstSteps)
		judge(run, f.Judge())

		return nil
	})
}

// follow follows the steps of document in ctr, with the modules at commit, and returns what
// came of them.
func follow(
	ctx context.Context, ctr *core.Container, document, commit, nonce string,
) (*steps.Followed, error) {
	all, err := steps.Of(document)
	if err != nil {
		return nil, fmt.Errorf("read the steps of %s: %w", firstSteps, err)
	}

	followed := &steps.Followed{
		Document: firstSteps, Steps: all, Before: steps.Pinned(steps.Repository()),
		Guards: []steps.Guard{{Name: "a check of advisories that are years old", Says: "14 days"}},
	}

	in := core.NewDirectory().WithNewFile("guards/"+guardFile(0), agedAdvisories)
	for _, f := range steps.Repository() {
		in = in.WithNewFile("repository/"+f.Name, string(f.Data))
	}

	for i, step := range all {
		at := "steps/" + caseFile(i)
		if step.File != "" {
			in = in.WithNewFile(at+"/file", step.File)
			step.Text = unmarked(strings.ReplaceAll(step.Text, "$COMMIT", commit))
		}

		in = in.WithNewFile(at+"/text", step.Text)
	}

	ctr = ctr.WithDirectory("/", in).WithNewFile("/follow", firstStepsScript)

	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		ctr = ctr.WithEnvVariable("GIT_"+who+"_NAME", "First").
			WithEnvVariable("GIT_"+who+"_EMAIL", "first@example.com")
	}

	dir, err := os.MkdirTemp("", "first-steps-")
	if err != nil {
		return nil, fmt.Errorf("make a directory for what the steps leave: %w", err)
	}

	// Each command gets a session of its own, as it does in a terminal.
	_, err = declaration.WithNonce(ctr, nonce).
		WithExec([]string{shell, "/follow"}, core.ContainerWithExecOpts{DaggerInDaggerNewSession: true}).
		Directory(endedDir).Export(ctx, dir)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("follow the steps: %w", err), os.RemoveAll(dir))
	}

	return followed, errors.Join(readFollowed(os.DirFS(dir), followed), os.RemoveAll(dir))
}

// guardFile returns the name of the file and directory of control i.
func guardFile(i int) string { return "guard-" + caseFile(i) }

// unmarked returns the text of a dagger.toml without the markers of its modules.
func unmarked(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "source = ") {
			lines[i], _, _ = strings.Cut(line, " # pin: ")
		}
	}

	return strings.Join(lines, "\n")
}

// readFollowed fills followed with what the script left. Steps after one that failed left
// nothing, and nor did the controls then.
func readFollowed(left fs.FS, followed *steps.Followed) error {
	for i := range followed.Steps {
		ended, err := readStep(left, caseFile(i))
		if err != nil {
			return err
		}

		followed.Ended = append(followed.Ended, ended)

		if ended.Status != 0 {
			return nil
		}
	}

	followed.After = make(map[string]string, len(followed.Before))

	for file := range followed.Before {
		text, err := fs.ReadFile(left, path.Join("repository", file))
		if err != nil {
			return fmt.Errorf("read a file that the steps left: %w", err)
		}

		followed.After[file] = string(text)
	}

	for i := range followed.Guards {
		ended, err := readStep(left, guardFile(i))
		if err != nil {
			return err
		}

		followed.Guards[i].Ended = ended
	}

	return nil
}

// readStep returns how the step or control that left the directory name of left ended.
func readStep(left fs.FS, name string) (steps.Ended, error) {
	output, outputErr := fs.ReadFile(left, path.Join(name, "output"))
	status, statusErr := fs.ReadFile(left, path.Join(name, "status"))
	code, codeErr := strconv.Atoi(strings.TrimSpace(string(status)))

	if err := errors.Join(outputErr, statusErr, codeErr); err != nil {
		return steps.Ended{}, fmt.Errorf("read how %s ended: %w", name, err)
	}

	return steps.Ended{Status: code, Output: string(output)}, nil
}
