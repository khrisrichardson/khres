// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"go/build"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"dagger.io/dagger/core"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// contextFormat is what go list prints of the build it lists for, a line for each field
// of its context that a constraint can depend on, as contextOf reads them.
const contextFormat = `{{context.GOOS}}
{{context.GOARCH}}
{{context.Compiler}}
{{context.CgoEnabled}}
{{join context.BuildTags " "}}
{{join context.ToolTags " "}}
{{join context.ReleaseTags " "}}`

// tagsFlag starts the go command's flag for the tags of a build.
const tagsFlag = "-tags="

// A declaredBuild is a build of the workspace's Go code that no check runs, as the
// setting builds names it.
type declaredBuild struct {
	// name is the setting's text.
	name string
	// goos and goarch are its platform, or empty for the engine's.
	goos, goarch string
	// flags are the go command's flags for its tags, if it has any.
	flags []string
}

// declaredBuilds returns the builds that names, the setting builds, declares.
func declaredBuilds(names []string) ([]declaredBuild, error) {
	builds := make([]declaredBuild, 0, len(names))

	for _, name := range names {
		b := declaredBuild{name: name}

		for word := range strings.FieldsSeq(name) {
			goos, goarch, platform := strings.Cut(word, "/")
			tags, tagged := strings.CutPrefix(word, tagsFlag)

			switch {
			case tagged && tags != "" && b.flags == nil:
				b.flags = []string{word}
			case !tagged && platform && goos != "" && goarch != "" && b.goos == "":
				b.goos, b.goarch = goos, goarch
			default:
				return nil, badBuild(name)
			}
		}

		if b.goos == "" && b.flags == nil {
			return nil, badBuild(name)
		}

		builds = append(builds, b)
	}

	return builds, nil
}

// badBuild returns the error of a build that the setting builds does not declare as it
// should.
func badBuild(name string) error {
	return fmt.Errorf("builds declares %q: want a platform, such as windows/amd64, "+
		"the go command's flag for tags, such as -tags=integration, or both", name)
}

// on returns ctr, the Go toolchain's container, with the platform of b.
func (b *declaredBuild) on(ctr *core.Container) *core.Container {
	if b.goos == "" {
		return ctr
	}

	return ctr.WithEnvVariable("GOOS", b.goos).WithEnvVariable("GOARCH", b.goarch)
}

// checkedContexts returns the contexts of the builds the checks run in ctr, the Go
// toolchain's container: go test's, with cgo and the race detector, and that of
// everything else, with neither.
func checkedContexts(ctx context.Context, ctr *core.Container) ([]build.Context, error) {
	tested, err := listContext(ctx, ctr.WithEnvVariable("CGO_ENABLED", "1"), "-race")
	if err != nil {
		return nil, err
	}

	rest, err := listContext(ctx, ctr)
	if err != nil {
		return nil, err
	}

	return []build.Context{tested, rest}, nil
}

// declaredContexts returns the context of each of builds in ctr, the Go toolchain's
// container.
func declaredContexts(
	ctx context.Context, ctr *core.Container, builds []declaredBuild,
) ([]build.Context, error) {
	contexts := make([]build.Context, 0, len(builds))

	for i := range builds {
		c, err := listContext(ctx, builds[i].on(ctr), builds[i].flags...)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", builds[i].name, err)
		}

		contexts = append(contexts, c)
	}

	return contexts, nil
}

// listContext returns the context of the build go list lists for in ctr with flags.
func listContext(
	ctx context.Context, ctr *core.Container, flags ...string,
) (build.Context, error) {
	// It needs a package to list, and unsafe is in every toolchain.
	args := slices.Concat([]string{"list"}, flags, []string{"-f", contextFormat, "unsafe"})

	printed, err := ctr.WithExec(args, core.ContainerWithExecOpts{UseEntrypoint: true}).Stdout(ctx)
	if err != nil {
		return build.Context{}, fmt.Errorf("read the build's context: %w", err)
	}

	return contextOf(printed)
}

// contextOf returns the context printed is, as go list prints contextFormat.
func contextOf(printed string) (build.Context, error) {
	lines := strings.Split(strings.TrimSuffix(printed, "\n"), "\n")
	if want := strings.Count(contextFormat, "\n") + 1; len(lines) != want {
		return build.Context{}, fmt.Errorf("go list printed a context of %d lines, not %d: %q",
			len(lines), want, printed)
	}

	cgo, err := strconv.ParseBool(lines[3])
	if err != nil {
		return build.Context{}, fmt.Errorf("read whether the build has cgo: %w", err)
	}

	return build.Context{
		GOOS: lines[0], GOARCH: lines[1], Compiler: lines[2], CgoEnabled: cgo,
		BuildTags:   strings.Fields(lines[4]),
		ToolTags:    strings.Fields(lines[5]),
		ReleaseTags: strings.Fields(lines[6]),
	}, nil
}

// A vetting is a run of go vet: the packages of one Go module that hold files only a
// declared build includes, for that build.
type vetting struct {
	build declaredBuild
	// module is the module's directory.
	module string
	// packages are the packages' directories, relative to the module's, as the go
	// command takes them.
	packages []string
}

// vettings returns the runs of go vet for files, those of the checks' builds and b only
// b includes, each in a module of modules.
func vettings(b declaredBuild, files []string, modules moduleIgnores) ([]vetting, error) {
	var runs []vetting

	for _, file := range files {
		module, _, _ := modules.moduleOf(file)

		rel, err := filepath.Rel(module, path.Dir(file))
		if err != nil {
			return nil, err
		}

		pkg := "./" + filepath.ToSlash(rel)

		at := slices.IndexFunc(runs, func(v vetting) bool { return v.module == module })
		if at < 0 {
			at = len(runs)
			runs = append(runs, vetting{build: b, module: module})
		}

		if !slices.Contains(runs[at].packages, pkg) {
			runs[at].packages = append(runs[at].packages, pkg)
		}
	}

	return runs, nil
}

// vetAll returns what each of runs finds in src, all at once.
func (v *GoValidate) vetAll(
	ctx context.Context, src *core.Directory, runs []vetting,
) ([]finding, error) {
	golang := v.toolchain(src)
	found := make([][]finding, len(runs))
	errs := make([]error, len(runs))

	var wg sync.WaitGroup
	for i := range runs {
		wg.Go(func() {
			found[i], errs[i] = runs[i].vet(ctx, golang)
			if errs[i] != nil {
				errs[i] = fmt.Errorf("go vet for %s in %s: %w", runs[i].build.name, runs[i].module, errs[i])
			}
		})
	}

	wg.Wait()

	return slices.Concat(found...), errors.Join(errs...)
}

// vet returns what go vet finds in the source of golang: it compiles the packages with
// their tests, so one that does not build is a finding too.
func (v *vetting) vet(ctx context.Context, golang *gotool.Golang) ([]finding, error) {
	g := golang.WithWorkDir(v.module)
	g = g.WithModules(g.Modules())

	proxy, err := g.Ctr().EnvVariable(ctx, "GOPROXY")
	if err != nil {
		return nil, err
	}

	ran := g.WithCtr(v.build.on(g.Ctr())).Vet().
		WithExec(slices.Concat(v.build.flags, v.packages)).
		Container(gotool.GolangCommandContainerOpts{Expect: dagger.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return nil, err
	}

	printed, err := ran.Stderr(ctx)
	if err != nil {
		return nil, err
	}

	return v.judged(code, printed, proxy)
}

// vetLine matches a line go vet prints of what it finds, or of why a package does not
// build: a file, a line, a column if it has one, and a message.
var vetLine = regexp.MustCompile(`^(?:vet: )?(\S+\.go):(\d+)(?::\d+)?: (.+)$`)

// judged returns what go vet found, from the status it exited with and what it printed
// on stderr, or why it could not run: it failed and named no file, or needs a module
// that proxy, the GOPROXY it ran with, does not have.
func (v *vetting) judged(code int, printed, proxy string) ([]finding, error) {
	if code == 0 {
		return nil, nil
	}

	var found []finding

	for line := range strings.Lines(printed) {
		line = strings.TrimSpace(line)
		if strings.Contains(line, ": reading "+proxy+"/") {
			return nil, fmt.Errorf("a module was not fetched: %s", line)
		}

		match := vetLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}

		number, err := strconv.Atoi(match[2])
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", line, err)
		}

		file := match[1]
		if !path.IsAbs(file) {
			file = path.Join(v.module, file)
		}

		found = append(found, finding{
			file: file, line: number, message: "go vet for " + v.build.name + ": " + match[3],
		})
	}

	if len(found) == 0 {
		return nil, fmt.Errorf("it exited %d and named no file: %s", code, strings.TrimSpace(printed))
	}

	return found, nil
}
