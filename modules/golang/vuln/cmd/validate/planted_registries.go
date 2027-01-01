// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strconv"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
	npmlock "github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"

	gotool "dagger/vuln-validate/internal/dagger/clients/golang"
)

const (
	// registryPort is where the planted registries listen, and closedRegistry an address where
	// nothing does.
	registryPort   = 3000
	closedRegistry = "http://127.0.0.1:1"

	// The crates of the planted index that no other has: one that locks a version of regex with
	// a vulnerability long fixed, and one whose file is not what the index says.
	registryCrate = "planted-crate"
	alteredCrate  = "planted-crate-altered"
	crateVersion  = "1.0.0"

	// registryProgram serves an npm registry of one package, two crate indexes, the second of
	// which has crates downloaded from crates.io, and a repository of one Wolfi package.
	registryProgram = `package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
)

const lock = "version = 4\n[[package]]\nname = \"regex\"\nversion = \"1.5.4\"\n" +
	"source = \"registry+https://github.com/rust-lang/crates.io-index\"\n"

func packed(name, contents string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	t := tar.NewWriter(z)
	t.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(contents))})
	t.Write([]byte(contents))
	t.Close()
	z.Close()
	return b.Bytes()
}

func line(version string, sum any) []byte {
	return []byte(fmt.Sprintf("{\"vers\":%q,\"cksum\":\"%x\"}\n", version, sum))
}

func main() {
	crate := packed("planted-crate-1.0.0/Cargo.lock", lock)
	index := packed("APKINDEX", "P:busybox\nV:9999.0.1-r0\n\n")
	files := map[string][]byte{
		"/npm/minimist": []byte("{\"versions\": {\"0.0.8\": {}, \"0.2.4\": {}, \"1.2.6\": {}}}"),
		"/crates/pl/an/planted-crate":         line("1.0.0", sha256.Sum256(crate)),
		"/crates/pl/an/planted-crate-altered": line("1.0.0", "other"),
		"/crates/re/ge/regex":                 append(line("1.5.4", ""), line("1.5.5", "")...),
		"/back/cf/g-/cfg-if":                  line("1.0.4", ""),
		"/back/config.json":                   []byte("{\"dl\": \"https://static.crates.io/crates\"}"),
		"/dl/planted-crate/1.0.0/download":         crate,
		"/dl/planted-crate-altered/1.0.0/download": crate,
		"/os/security.json": []byte("{\"packages\": [{\"pkg\": {\"name\": \"busybox\", " +
			"\"secfixes\": {\"9999.0.1-r0\": [\"PLANTED-0000-0001\"]}}}]}"),
		"/os/x86_64/APKINDEX.tar.gz":  index,
		"/os/aarch64/APKINDEX.tar.gz": index,
	}
	panic(http.ListenAndServe(":3000", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if r.URL.Path == "/crates/config.json" {
			body, ok = []byte("{\"dl\": \"http://"+r.Host+"/dl\"}"), true
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	})))
}
`
)

// registryControls returns the controls of the checks of what is pinned in a workspace whose
// update policy names registries in place of the public ones. Those that the planted ones
// answer have what no public one has. In the others a public one has the package, and is not
// asked when the one named fails, or sends its crates there.
func registryControls(ctx context.Context, v *VulnValidate) ([]control.Control, error) {
	const (
		wolfiName = "busybox"
		npmName   = "minimist"
		lockFile  = "planted/" + npmlock.File
	)

	address, err := serveRegistries(ctx)
	if err != nil {
		return nil, err
	}

	planted := wolfiPackage{name: wolfiName, version: neverFixed + "-r0"}
	public := pinnedCrate{name: "cfg-if", version: "1.0.4"}

	crate := func(c pinnedCrate, index string) func(context.Context) error {
		return workspaceCheck(v.Crates).on(map[string]string{
			plantedPins: pinOf("pkg:cargo/"+c.name, c.version),
			policy.File: registryRule(registry.Crate, "sparse+"+index+"/"),
		})
	}

	apk := func(at string) func(context.Context) error {
		return workspaceCheck(v.Packages).on(map[string]string{
			plantedPins: pinOf("pkg:apk/wolfi/"+planted.name, planted.version),
			policy.File: registryRule(registry.Apk, at+"/os?arch=x86_64"),
		})
	}

	npm := func(at string) func(context.Context) error {
		return workspaceCheck(v.Npm).on(map[string]string{
			lockFile:    plantedLock("3", npmName, "0.0.8"),
			policy.File: registryRule(registry.Npm, at+"/npm"),
		})
	}

	return []control.Control{
		{
			Check: cratesCheck, Input: "a crate of a named registry that locks a vulnerable one",
			Want: outcome.Findings, At: "pkg:cargo/" + registryCrate, Says: ruleLockFixed,
			Run: crate(pinnedCrate{name: registryCrate, version: crateVersion}, address+"/crates"),
		},
		{
			Check: cratesCheck, Input: "a crate that is not what the named registry's index says",
			Want: outcome.CouldNotRun, Says: "not the index's",
			Run: crate(pinnedCrate{name: alteredCrate, version: crateVersion}, address+"/crates"),
		},
		{
			Check: cratesCheck, Input: "a named registry whose crates are crates.io's to download",
			Want: outcome.CouldNotRun, Says: "from crates.io itself", Run: crate(public, address+"/back"),
		},
		{
			Check: cratesCheck, Input: "a crate of crates.io, of a named registry that does not answer",
			Want: outcome.CouldNotRun, Says: closedRegistry, Run: crate(public, closedRegistry),
		},
		{
			Check: packagesCheck, Input: "a Wolfi package that a named repository has a fix of",
			Want: outcome.Findings, At: wolfiPURL(planted.name, planted.version),
			Says: rulePackageFixed, Run: apk(address),
		},
		{
			Check: packagesCheck, Input: "a named repository that does not answer",
			Want: outcome.CouldNotRun, Says: closedRegistry, Run: apk(closedRegistry),
		},
		{
			Check: npmCheck, Input: "a locked package that a named registry has a fix of",
			Want: outcome.Findings, At: "pkg:npm/" + npmName, Says: ruleLockFixed, Run: npm(address),
		},
		{
			Check: npmCheck, Input: "a package of npm's, of a named registry that does not answer",
			Want: outcome.CouldNotRun, Says: closedRegistry, Run: npm(closedRegistry),
		},
	}, nil
}

// registryRule returns an update policy that has the packages of datasource read at address.
func registryRule(datasource, address string) string {
	return "packageRules:\n- description: planted\n  matchDatasources: [" + datasource +
		"]\n  registryUrls: ['" + address + "']\n"
}

// serveRegistries starts the planted registries, and returns their address.
func serveRegistries(ctx context.Context) (string, error) {
	started, err := gotool.New().Ctr().
		WithWorkdir("/planted").
		WithNewFile("registries.go", registryProgram).
		WithExec([]string{"go", "build", "-o", "registries", "registries.go"}).
		WithExposedPort(registryPort).
		AsService(core.ContainerAsServiceOpts{Args: []string{"./registries"}}).
		Start(ctx)
	if err != nil {
		return "", fmt.Errorf("start the planted registries: %w", err)
	}

	host, err := started.Hostname(ctx)
	if err != nil {
		return "", fmt.Errorf("find the planted registries: %w", err)
	}

	return "http://" + host + ":" + strconv.Itoa(registryPort), nil
}
