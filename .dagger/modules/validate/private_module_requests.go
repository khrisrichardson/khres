// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/certificate"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/wolfi"
	"dagger/validate/requests"
)

// casesScript runs the cases in the container that calls the second engine.
//
//go:embed private_module_requests.sh
var casesScript string

// namedEngine matches an image named by its digest.
var namedEngine = regexp.MustCompile(`^[^\s@]+@sha256:[0-9a-f]{64}$`)

var errEngineTag = errors.New("the engine is not an image named by its digest, as " +
	"registry.dagger.io/engine:v1.0.0@sha256:<hex>")

const (
	// proxyHost is the name the second engine and its containers know the proxy by, and
	// engineHost the one the cases know that engine by.
	proxyHost, proxyPort   = "recorder", 3128
	engineHost, enginePort = "engine", 1234

	// proxyLifetime is how long the proxy's certificate is good for: longer than a run.
	proxyLifetime = 24 * time.Hour

	// endedDir is where the script leaves how each case ended, and flowsFile, in that, what
	// the proxy recorded, in mitmproxy's own form.
	endedDir, flowsFile = "/ended", "flows"
	// archiveFile is flowsFile as an HTTP Archive.
	archiveFile = "flows.har"
	// recordsDir is the volume the proxy writes to and the script reads.
	recordsDir = "/records"

	// shell runs a script, or with shellCommand the text of one.
	shell, shellCommand = "sh", "-c"
)

// PrivateModuleRequests runs the commands that look up, move, scan and load Go modules on
// a workspace that requires a private one, and fails when the private module's name goes
// to any host but its own. It returns a Markdown table of what each asked.
//
// The commands are those of the workspace, as they are: lookup-requirements,
// apply-requirements and advisories of transform, update and move-to of go-generate,
// modules/test of go-validate, and the checks that load packages with a loader of their own:
// exported-api of exp-validate, unreachable of tools-validate, imports of importvet-validate
// and go of codeql-action-validate. They run in a second engine, whose every container and
// function sends what it asks through a proxy that records it, mitmproxy. The proxy
// answers a request that names the private module with 404, so the name goes no further,
// and passes on any other, so this needs the network.
//
// A command that asks nothing sends no name, so nothing found is not enough. This could
// not run, and does not pass, when a command did not end as it must, when a request it has
// to make was not recorded, or when the same command, told nothing of private modules, was
// not seen to send the name to the public host it asks.
//
// It shows nothing of the checksum database. Go asks that about a module only once a
// proxy has it, and none has a private one, so no run here ever asked, told or not. Nor
// does it see a request that goes past HTTPS_PROXY, as one over SSH does.
//
// It is not a check, since it starts an engine with nothing cached and takes minutes.
// +cache="session"
func (*Validate) PrivateModuleRequests(
	ctx context.Context,
	ws *dagger.Workspace,
	// The image of the engine to run the commands in, by digest, as
	// registry.dagger.io/engine:v1.0.0@sha256:<hex>: the release the workspace's modules
	// are generated for.
	engineImage string,
	// A value made for this one run, which its receipt repeats.
	// +optional
	nonce string,
) (string, error) {
	var seen []requests.Seen

	err := keep(ctx, "validate private-module-requests", func(run *sarif.Run) error {
		outcome.Repeat(run, nonce)

		if !namedEngine.MatchString(engineImage) {
			return fmt.Errorf("%q: %w", engineImage, errEngineTag)
		}

		dir, err := os.MkdirTemp("", "private-module-requests-")
		if err != nil {
			return fmt.Errorf("make a directory for the cases: %w", err)
		}

		asked, found, askedErr := askedBy(ctx, declaration.Sources(ws), engineImage, nonce, dir)
		seen = asked

		err = errors.Join(askedErr, os.RemoveAll(dir))
		if err != nil {
			return err
		}

		for i := range seen {
			outcome.Reported(run, outcome.KindDirectory, seen[i].Of())
		}

		judge(run, found)

		return nil
	})

	return requestsTable(seen), err
}

// askedBy runs the cases on source's modules in engine and returns what each asked, with a
// finding for each name it sent. The error says why some case shows nothing, and what was
// sent all the same. dir is an empty directory, for the files of the run.
func askedBy(
	ctx context.Context, source *core.Directory, engine, nonce, dir string,
) ([]requests.Seen, []checks.Finding, error) {
	cases := requests.Cases()

	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	if err := writeCases(in, cases); err != nil {
		return nil, nil, err
	}

	ended, err := runCases(source, core.NewHost().Directory(in), engine, nonce)
	if err != nil {
		return nil, nil, err
	}

	if _, err = ended.Export(ctx, out); err != nil {
		return nil, nil, fmt.Errorf("run the cases: %w", err)
	}

	left := os.DirFS(out)

	archive, err := fs.ReadFile(left, archiveFile)
	if err != nil {
		return nil, nil, fmt.Errorf("read what the proxy recorded: %w", err)
	}

	all, err := requests.Read(bytes.NewReader(archive))
	if err != nil {
		return nil, nil, err
	}

	how, err := readEnded(left, cases)
	if err != nil {
		return nil, nil, err
	}

	seen, leaks, err := requests.Judge(cases, how, all)
	found := make([]checks.Finding, len(leaks))

	for i := range leaks {
		found[i] = checks.Finding{
			URI: leaks[i].Of, Rule: "private-module-sent", Message: leaks[i].String(),
		}

		if err != nil {
			err = errors.Join(err, errors.New(leaks[i].String()))
		}
	}

	return seen, found, err
}

// caseFile returns the name of the file and directory of case i, in the order they run.
func caseFile(i int) string { return fmt.Sprintf("%02d", i) }

// The modes of what is planted.
const (
	traversable = 0o750
	readable    = 0o600
)

// writeCases writes below dir the planted workspaces, repositories and private modules, and a
// file of the arguments of each of cases.
func writeCases(dir string, cases []requests.Case) error {
	files, err := requests.Planted()
	if err != nil {
		return err
	}

	for i := range cases {
		files["cases/"+caseFile(i)] = []byte(strings.Join(cases[i].Args, "\n") + "\n")
	}

	for name, contents := range files {
		at := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(at), traversable); err != nil {
			return fmt.Errorf("make the directory of a planted file: %w", err)
		}

		if err := os.WriteFile(at, contents, readable); err != nil {
			return fmt.Errorf("write a planted file: %w", err)
		}
	}

	return writeHistories(dir)
}

// writeHistories writes below dir the planted repositories.
func writeHistories(dir string) error {
	histories, err := requests.Histories()
	if err != nil {
		return err
	}

	for name, commits := range histories {
		at := filepath.Join(dir, name)
		if err := os.MkdirAll(at, traversable); err != nil {
			return fmt.Errorf("make the directory of a planted repository: %w", err)
		}

		if _, err := planted.Write(at, commits...); err != nil {
			return fmt.Errorf("plant %s: %w", name, err)
		}
	}

	return nil
}

// readEnded returns how each of cases ended, by its name, as the script left it in left. One
// that left nothing is not among them.
func readEnded(left fs.FS, cases []requests.Case) (map[string]requests.Ended, error) {
	ended := map[string]requests.Ended{}

	for i := range cases {
		read := func(name string) (string, error) {
			text, err := fs.ReadFile(left, path.Join(caseFile(i), name))

			return strings.TrimSpace(string(text)), err
		}

		began, err := read("began")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		status, statusErr := read("status")
		output, outputErr := read("output")
		at, atErr := strconv.ParseInt(began, 10, 64)

		code, codeErr := strconv.Atoi(status)
		if err = errors.Join(err, statusErr, outputErr, atErr, codeErr); err != nil {
			return nil, fmt.Errorf("read how %s ended: %w", cases[i].Name, err)
		}

		ended[cases[i].Name] = requests.Ended{
			Began: time.UnixMilli(at), Status: code, Output: output,
		}
	}

	return ended, nil
}

// runCases returns what the script leaves of the cases of in, run on source's modules in a
// second engine of image, and what the proxy recorded meanwhile, as an HTTP Archive.
func runCases(
	source, in *core.Directory, image, nonce string,
) (*core.Directory, error) {
	cert, key, err := certificate.SelfSigned(proxyHost, proxyLifetime, "recorder-tls-key")
	if err != nil {
		return nil, fmt.Errorf("make the proxy's certificate: %w", err)
	}

	sum := sha256.Sum256([]byte(nonce + cert))
	flows := path.Join(recordsDir, hex.EncodeToString(sum[:]))
	records := core.NewCacheVolume("private-module-requests-records")
	proxy := recorder(cert, key, records, flows)

	ctr := core.NewContainer().From(image).
		WithDirectory(requests.Modules, source).
		WithDirectory("/", in).
		WithNewFile("/run-cases", casesScript).
		WithMountedCache(recordsDir, records).
		WithEnvVariable("FLOWS", flows).
		WithEnvVariable("DO_NOT_TRACK", "1").
		WithEnvVariable("NO_COLOR", "1").
		WithEnvVariable("_EXPERIMENTAL_DAGGER_RUNNER_HOST",
			"tcp://"+net.JoinHostPort(engineHost, strconv.Itoa(enginePort))).
		WithServiceBinding(engineHost, secondEngine(image, cert, proxy))

	// The Dagger CLI would otherwise call the engine this runs in.
	ended := declaration.WithNonce(ctr, nonce).
		WithExec([]string{shell, "/run-cases"},
			core.ContainerWithExecOpts{DisableDaggerInDagger: true}).
		Directory(endedDir)

	archive := mitmproxy().
		WithMountedFile("/flows", ended.File(flowsFile)).
		WithExec([]string{
			"mitmdump", "--quiet", "--no-server", "--rfile=/flows", "--set=hardump=/" + archiveFile,
		}).
		File("/" + archiveFile)

	return ended.WithoutFile(flowsFile).WithFile(archiveFile, archive), nil
}

// mitmproxy returns a container with mitmproxy, from Wolfi.
func mitmproxy() *core.Container {
	return wolfi.New().Container(wolfi.WolfiContainerOpts{
		Packages: wolfiPackages, Lock: wolfiLock(),
	})
}

// recorder returns the proxy, which records in flows, a file of the volume records, what is
// asked through it. It answers for the private modules' host, and for the public ones when
// a request names a private module. It answers for Google's metadata server too, which
// Renovate's client waits minutes for elsewhere.
func recorder(
	cert string, key *core.Secret, records *core.CacheVolume, flows string,
) *core.Service {
	const (
		start = `cat /key /cert >/authority/mitmproxy-ca.pem && exec mitmdump "$@"`
		// kept is the largest body it records: more than a query of osv.dev, and less than
		// the images and packages the engine pulls.
		kept = "256k"
	)

	answered := strings.Join([]string{
		"~u " + requests.Private, "~bq " + requests.Private,
		"~d metadata.google.internal", "~d 169.254.169.254",
	}, " | ")

	return mitmproxy().
		WithNewFile("/cert", cert).
		WithMountedSecret("/key", key).
		WithDirectory("/authority", core.NewDirectory()).
		WithMountedCache(recordsDir, records).
		WithExposedPort(proxyPort).
		AsService(core.ContainerAsServiceOpts{Args: []string{
			shell, shellCommand, start, "mitmdump", "--quiet",
			"--listen-port=" + strconv.Itoa(proxyPort),
			"--set=confdir=/authority",
			// It answers without asking the host first whether it is there.
			"--set=connection_strategy=lazy",
			"--set=stream_large_bodies=" + kept,
			"--set=block_list=@" + answered + "@404",
			"--save-stream-file=" + flows,
		}})
}

// secondEngine returns an engine of image that gives each container it runs, a module's
// functions among them, proxy to ask through and cert to trust it by. It starts with
// nothing cached, so that what a command needs is asked for.
//
// It runs with the engine's root capabilities, as an engine does, to run containers.
func secondEngine(image, cert string, proxy *core.Service) *core.Service {
	const (
		state = "/var/lib/dagger"
		start = "rm -rf " + state + `/* && exec dagger-entrypoint.sh "$@"`
	)

	through := "http://" + net.JoinHostPort(proxyHost, strconv.Itoa(proxyPort))

	return core.NewContainer().From(image).
		WithNewFile("/usr/local/share/ca-certificates/recorder.crt", cert).
		WithEnvVariable("HTTP_PROXY", through).
		WithEnvVariable("HTTPS_PROXY", through).
		WithEnvVariable("NO_PROXY", "localhost,127.0.0.1").
		WithServiceBinding(proxyHost, proxy).
		// An engine's state can't lie on another's overlay file system. One run has it
		// at a time.
		WithMountedCache(state, core.NewCacheVolume("private-module-requests-engine"),
			core.ContainerWithMountedCacheOpts{Sharing: core.CacheSharingModeLocked}).
		WithExposedPort(enginePort).
		AsService(core.ContainerAsServiceOpts{
			Args: []string{
				shell, shellCommand, start, "engine",
				"--addr=tcp://0.0.0.0:" + strconv.Itoa(enginePort),
				// Its network must not be the one it is in itself.
				"--network-name=second", "--network-cidr=10.89.0.0/16",
			},
			InsecureRootCapabilities: true,
		})
}

// requestsTable returns seen, what each case asked, as a Markdown table.
func requestsTable(seen []requests.Seen) string {
	var b strings.Builder

	b.WriteString("| Command | Requests | Named the private module to another host |\n" +
		"| :-- | --: | --: |\n")

	for i := range seen {
		fmt.Fprintf(&b, "| %s | %d | %d |\n", seen[i].Name, seen[i].Requests, seen[i].Named)
	}

	return b.String()
}
