// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

const (
	// proxyPort is where the planted module proxy listens, and closedPort one where nothing
	// does.
	proxyPort  = 3000
	closedPort = "http://127.0.0.1:1"

	// proxyProgram serves the directory served as a Go module proxy.
	proxyProgram = `package main

import "net/http"

func main() {
	panic(http.ListenAndServe(":3000", http.FileServer(http.Dir("served"))))
}
`
)

// proxyControls returns the controls of a test whose module requires one that only a planted
// module proxy has, by a host that no network has.
func proxyControls(ctx context.Context) ([]control.Control, error) {
	// The module cache outlives a run, so a version is a new one in each, and is read from
	// the proxy.
	now := "v1." + strconv.FormatInt(time.Now().Unix(), 10)
	released, changed, absent := now+".0", now+".1", now+".2"

	right, releasedSum, err := privateModule(released, "42")
	if err != nil {
		return nil, err
	}

	_, changedSum, err := privateModule(changed, "42")
	if err != nil {
		return nil, err
	}

	wrong, _, err := privateModule(changed, "7")
	if err != nil {
		return nil, err
	}

	address, err := serveModules(ctx, right.WithDirectory(".", wrong))
	if err != nil {
		return nil, err
	}

	on := func(version, sum, proxy string) func(context.Context) error {
		m := &GoModule{
			Path: ".", ModuleProxy: proxy,
			Source: goModule(plantedGoMod+"\nrequire "+privateLibrary+" "+version+"\n").
				WithNewFile("go.sum", sum).WithNewFile(plantedTest, failsWithAnswer),
		}

		return m.Test
	}

	return []control.Control{
		{
			Check: testCheck, Input: "a test that a module of a named module proxy fails",
			Want: outcome.Findings, At: plantedPackage, Says: ruleFailingTest,
			Run: on(released, releasedSum, address),
		},
		{
			Check: testCheck, Input: "a module proxy whose module is not what go.sum says",
			Want: outcome.CouldNotRun, Says: mismatch, Run: on(changed, changedSum, address),
		},
		{
			Check: testCheck, Input: "a module proxy that does not answer, and no other named",
			Want: outcome.CouldNotRun, Says: closedPort, Run: on(absent, releasedSum, closedPort),
		},
		{
			Check: testCheck, Input: "a module proxy with a login",
			Want: outcome.CouldNotRun, Says: "has a user or a password",
			Run: on(released, releasedSum, "https://reader:planted@"+privateHost),
		},
	}, nil
}

// serveModules starts a Go module proxy that has modules, and returns its address.
func serveModules(ctx context.Context, modules *core.Directory) (string, error) {
	started, err := gotool.New().Ctr().
		WithWorkdir("/planted").
		WithNewFile("proxy.go", proxyProgram).
		WithExec([]string{goCommand, "build", "-o", "proxy", "proxy.go"}).
		WithDirectory("served", modules).
		WithExposedPort(proxyPort).
		AsService(core.ContainerAsServiceOpts{Args: []string{"./proxy"}}).
		Start(ctx)
	if err != nil {
		return "", fmt.Errorf("start the planted module proxy: %w", err)
	}

	host, err := started.Hostname(ctx)
	if err != nil {
		return "", fmt.Errorf("find the planted module proxy: %w", err)
	}

	return "http://" + host + ":" + strconv.Itoa(proxyPort), nil
}
