// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"dagger.io/dagger/core"

	"dagger/kustomize/internal/dagger"
	gotool "dagger/kustomize/internal/dagger/clients/golang"
	"dagger/kustomize/internal/dagger/clients/wolfi"
)

const (
	// mount is where a function's source is mounted when it runs.
	mount = "/mnt"
	// resultsDir is where a function writes results.yaml.
	resultsDir = "/tmp"
	// sourceDateEpoch is the fixed time, in seconds since the Unix epoch, that a
	// function image records for its files and its creation, as
	// SOURCE_DATE_EPOCH fixes it in a reproducible build: one second, since
	// Dagger takes zero to mean unset.
	sourceDateEpoch = 1
)

// KrmFunction is a KRM function built from a Go module in a repository, as
// Functions finds it. (Not "Function": that name is taken by the Dagger core API.)
type KrmFunction struct {
	// Name is the path of the function's Go module, its identity, such as
	// example.com/tools/git.
	Name string

	// +private
	Repo *dagger.Directory

	// The container the function runs in, unless a method is given another.
	// +private
	Runtime *dagger.Container

	// +private
	Paths FnPaths

	// The repository paths of the function's own module, then the modules it
	// depends on through replace directives: every module of this workspace it
	// is built from.
	Modules []string

	// The repository path of the function's own module, such as tools/git.
	Root string

	// The repository path of the function's main package, such as
	// tools/git/cmd/transform.
	Main string

	// The repository path of the package of the function's config API, which
	// embeds its CustomResourceDefinition, such as tools/git/api/v1; empty
	// for a function that serves none.
	API string

	// The group of the function's config API: a resource whose apiVersion is
	// of it configures the function; empty when API is.
	Group string

	// The names of the functions it runs after, those whose modules its own
	// replaces.
	After []string
}

// Binary builds the function. Each module is mounted where it lies relative to
// the function's module in the repository, so the replace directives between
// them resolve. Its CRD is committed, so the build compiles the source as it is.
func (f *KrmFunction) Binary() (*dagger.File, error) {
	return f.build("")
}

// image returns runtime with bin at execPath as its entrypoint and no arguments, and
// notices, those of what bin is built from, in noticesDir. The timestamps of both are
// fixed to sourceDateEpoch: otherwise a layer records when its files were made, and two
// builds of the same binary give two images. The image's creation time is fixed where it
// is exported.
func image(
	runtime *dagger.Container, execPath string, bin *dagger.File, notices *dagger.Directory,
	labels []label,
) *dagger.Container {
	ctr := runtime.
		WithDirectory(noticesDir, notices.WithTimestamps(sourceDateEpoch)).
		WithFile(execPath, bin.WithTimestamps(sourceDateEpoch)).
		WithWorkdir("/").
		WithEntrypoint([]string{execPath}).
		WithDefaultArgs([]string{})
	for _, l := range labels {
		ctr = ctr.WithLabel(l.key, l.value)
	}

	return ctr
}

// Builds are the digests of a function's two builds, its ordinary one and one
// from scratch, as Builds gives them.
type Builds struct {
	// The binary each build gave, the ordinary build's first.
	Binaries []string
	// The image each build gave, with the same runtime, in the canonical form
	// Digest and Publish give it, the ordinary build's first.
	Images []string
}

// Builds builds the function twice and returns the digests of what each build
// gave: its ordinary build, as Binary gives it, which may come from Dagger's or
// Go's cache, built at another time and in another run, and a build from
// scratch, sharing no cached result with it. A function builds reproducibly
// when the two binaries and the two images are the same; the caller judges.
func (f *KrmFunction) Builds(
	ctx context.Context,
	// The container the function runs in.
	// +optional
	runtime *dagger.Container,
) (*Builds, error) {
	runtime = f.runtimeOr(runtime)

	labels, err := f.labels(ctx)
	if err != nil {
		return nil, err
	}

	notices, err := f.Notices(ctx)
	if err != nil {
		return nil, err
	}

	builds := &Builds{}

	for _, b := range [...]struct{ name, salt string }{{"ordinary", ""}, {"from-scratch", "scratch"}} {
		bin, err := f.build(b.salt)
		if err != nil {
			return nil, err
		}

		binary, err := bin.Digest(ctx)
		if err != nil {
			return nil, fmt.Errorf("%s build: %w", b.name, err)
		}

		img, err := canonicalDigest(ctx, image(runtime, f.Paths.ExecPath, bin, notices, labels))
		if err != nil {
			return nil, fmt.Errorf("%s build image: %w", b.name, err)
		}

		builds.Binaries = append(builds.Binaries, binary)
		builds.Images = append(builds.Images, img)
	}

	return builds, nil
}

// Run runs the function in runtime over source and returns what it changed,
// for review before it is applied. runtime is the container the function runs
// in, with any tools it calls. Run fails when the function reports errors.
func (f *KrmFunction) Run(
	ctx context.Context,
	// The container to run the function in.
	// +optional
	runtime *dagger.Container,
	// The files the function reads and updates.
	source *dagger.Directory,
) (*dagger.Changeset, error) {
	o, err := f.runIn(ctx, runtime, source)
	if err != nil {
		return nil, err
	}

	return o.Changes, nil
}

// Outcome is what a run of a function changed and what it reported.
type Outcome struct {
	// Changes is what the function changed of its source.
	Changes *dagger.Changeset
	// Results are what it reported, such as why each pin it moved moved.
	Results []Result
}

// Claims returns those of setters the function pins: each that names a source
// it reads, in whatever form, as a kpt-set comment writes it between ${ and }.
// A function that does not answer --claims, such as one that formats files and
// pins nothing, claims none, and a line on standard error, in the trace, says
// so.
func (f *KrmFunction) Claims(ctx context.Context, setters []string) ([]string, error) {
	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	ctr, err := f.runtimeOr(nil).
		WithFile(f.Paths.ExecPath, bin).
		WithExec([]string{f.Paths.ExecPath, "--claims"}, dagger.ContainerWithExecOpts{
			Stdin:  strings.Join(setters, "\n") + "\n",
			Expect: core.ReturnTypeAny,
		}).
		Sync(ctx)
	if err != nil {
		return nil, err
	}

	code, err := ctr.ExitCode(ctx)
	if err != nil {
		return nil, err
	}

	if code != 0 {
		stderr, stderrErr := ctr.Stderr(ctx)
		if stderrErr != nil {
			return nil, stderrErr
		}

		fmt.Fprintf(os.Stderr, "debug: %s claims no setter: --claims exited %d: %s\n",
			f.Name, code, strings.TrimSpace(stderr))

		return nil, nil
	}

	out, err := ctr.Stdout(ctx)
	if err != nil {
		return nil, err
	}

	return strings.Fields(out), nil
}

// Container returns runtime with the function as its entrypoint and no arguments: a KRM
// container function image, which kustomize and kpt run with a ResourceList on its stdin.
// runtime is the container the function runs in, with any tools it calls. The image
// carries the OCI annotations labels reads from the repository, as its labels, and the
// notices of what the function is built from, as Notices gives them, in /licenses.
// Digest and Publish give it in its canonical form, as canonical gives it.
func (f *KrmFunction) Container(
	ctx context.Context,
	// The container to run the function in.
	// +optional
	runtime *dagger.Container,
) (*dagger.Container, error) {
	runtime = f.runtimeOr(runtime)

	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	labels, err := f.labels(ctx)
	if err != nil {
		return nil, err
	}

	notices, err := f.Notices(ctx)
	if err != nil {
		return nil, err
	}

	return image(runtime, f.Paths.ExecPath, bin, notices, labels), nil
}

// StaticRuntime returns a runtime for a function that is a static Go binary
// and needs nothing else to run: CA certificates, from the pinned Wolfi
// image, a /tmp, and HOME and PATH. It has no shell and no package manager,
// so a scan of its image finds only the Go binaries put into it.
func (*Kustomize) StaticRuntime() *dagger.Container {
	return staticRuntime()
}

// staticRuntime is StaticRuntime, for the package.
func staticRuntime() *dagger.Container {
	const certs = "/etc/ssl/certs/ca-certificates.crt"

	return core.NewContainer().
		WithFile(certs, wolfi.New().Container().File(certs)).
		WithDirectory("/tmp", core.NewDirectory()).
		WithEnvVariable("HOME", "/root").
		WithEnvVariable("PATH", "/usr/local/bin:/usr/bin:/bin")
}

// Digest returns the digest Publish pushes the function's image under, that of
// its canonical form, as canonical gives it, so nothing is pushed. The build is
// reproducible, so every build of the same source has this digest, and a
// consumer can pin it before the image is published.
func (f *KrmFunction) Digest(
	ctx context.Context,
	// The container to run the function in.
	// +optional
	runtime *dagger.Container,
) (string, error) {
	runtime = f.runtimeOr(runtime)

	ctr, err := f.Container(ctx, runtime)
	if err != nil {
		return "", err
	}

	return canonicalDigest(ctx, ctr)
}

// SBOM returns an SPDX software bill of materials of the function's container
// image, every package in the runtime and every Go module in the function, as
// syft reads them from the image itself. syft gives the workspace's own modules
// no version, since the build sees no version control, so version names them.
func (f *KrmFunction) SBOM(
	ctx context.Context,
	// The container to run the function in.
	// +optional
	runtime *dagger.Container,
	// The version to give the workspace's modules the function is built from,
	// which a build from a directory leaves unknown: a Go module version, such
	// as the pseudo-version of the commit built.
	// +optional
	version string,
) (*dagger.File, error) {
	runtime = f.runtimeOr(runtime)

	ctr, err := f.Container(ctx, runtime)
	if err != nil {
		return nil, err
	}

	return f.stamped(ctx, imageBOM(ctr), version, stampSPDX)
}

// checkPublish fails on arguments Publish cannot use together, before it
// pushes anything.
func checkPublish(
	signingKey, identityToken *dagger.Secret,
	registryUsername string, registryPassword *dagger.Secret,
	version string,
) error {
	if signingKey != nil && identityToken != nil {
		return errors.New("sign with a key or keyless, not both")
	}

	if (registryUsername == "") != (registryPassword == nil) {
		return errors.New("registry-username and registry-password go together")
	}

	if version != "" {
		return checkVersion(version)
	}

	return nil
}

// Publish pushes the function's container image to address, such as
// ttl.sh/khres-git-git:1h, and returns its reference by digest. A release tag,
// such as v0.2.0, is written once: when it already names the image, as on a
// rerun of a release, nothing is pushed, and when it names another image,
// Publish fails rather than move it. Given a
// cosign key, or an OIDC identity token for keyless signing, such as GitHub
// Actions issues, it also signs the image's digest and attaches three signed
// attestations: its SBOM, in SPDX; its CBOM, in CycloneDX, the cryptography
// the function's binary can run; and its VEX, in OpenVEX, which says which
// known vulnerabilities of the modules the SBOM lists the function's code
// cannot reach. An image that already carries the signature and all three,
// made with the same key or by the same keyless identity, as an unchanged
// function's image or a rerun's does, is not signed again, and its VEX is
// attested again only when what it states changes. A key's signature
// is recorded in no transparency log, so verify it with the public key and
// --insecure-ignore-tlog, through the cosign module, from the directory
// holding cosign.pub:
//
//	dagger call cosign --source=. verify \
//	  with-exec --args=--key,cosign.pub,--insecure-ignore-tlog,<ref> stdout
//	dagger call cosign --source=. verify-attestation \
//	  with-exec --args=--key,cosign.pub,--insecure-ignore-tlog,--type,openvex,<ref> stdout
//
// A keyless one is recorded in Sigstore's public log, with the certificate Fulcio
// issued for the token's identity, so verify it by that identity, with
// --certificate-identity and --certificate-oidc-issuer in place of the key.
//
// It runs on every call: the registry may have lost what an earlier call with
// the same arguments pushed, as when a tag expires.
// +cache="never"
func (f *KrmFunction) Publish(
	ctx context.Context,
	// The container to run the function in.
	// +optional
	runtime *dagger.Container,
	// The image reference to push to.
	address string,
	// A cosign private key, from cosign generate-key-pair, to sign the image with.
	// +optional
	signingKey *dagger.Secret,
	// The password of the signing key.
	// +optional
	signingPassword *dagger.Secret,
	// An OIDC identity token to sign the image keyless with, such as GitHub Actions
	// issues for the sigstore audience.
	// +optional
	identityToken *dagger.Secret,
	// The user to push the image and its signature as.
	// +optional
	registryUsername string,
	// The password or token of registryUsername.
	// +optional
	registryPassword *dagger.Secret,
	// The version to give the workspace's modules the function is built from,
	// which a build from a directory leaves unknown: a Go module version, such
	// as the pseudo-version of the commit built.
	// +optional
	version string,
) (string, error) {
	runtime = f.runtimeOr(runtime)

	if err := checkPublish(signingKey, identityToken, registryUsername, registryPassword,
		version); err != nil {
		return "", err
	}

	ctr, err := f.Container(ctx, runtime)
	if err != nil {
		return "", err
	}

	ref, err := push(ctx, ctr, address, registryUsername, registryPassword)
	if err != nil {
		return "", err
	}

	if signingKey == nil && identityToken == nil {
		return ref, nil
	}

	sbom, err := f.SBOM(ctx, runtime, version)
	if err != nil {
		return "", err
	}

	cryptography, err := f.CBOM(ctx, runtime, version)
	if err != nil {
		return "", err
	}

	vex, err := f.VEX(ctx, ref)
	if err != nil {
		return "", err
	}

	by := signer{
		key: signingKey, password: signingPassword, token: identityToken,
		registryUsername: registryUsername, registryPassword: registryPassword,
	}
	// Look just before signing, since it reads the identity token, which
	// expires soon after it is first read.
	signed, err := by.signed(ctx, ref, attestationKinds)
	if err != nil {
		return "", err
	}

	if signed {
		return ref, reattestVEX(ctx, ref, vex, by)
	}

	err = by.sign(ctx, ref, []attested{
		{sbom, kindSPDX, "/sbom.spdx.json"},
		{cryptography, kindCycloneDX, "/bom.cdx.json"},
		{vex, kindOpenVEX, openvexPredicate},
	}, false)
	if err != nil {
		return "", err
	}

	return ref, nil
}

// Exec runs the function through kustomize fn run, for functions that speak the
// KRM function protocol (a ResourceList on stdin and stdout) rather than walk
// the source themselves, and returns what changed, for review before it is
// applied. runtime must provide kustomize, as the kustomize image does.
func (f *KrmFunction) Exec(
	// The container to run kustomize and the function in.
	runtime *dagger.Container,
	// The manifests the function reads and updates.
	source *dagger.Directory,
) (*dagger.Changeset, error) {
	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	return runtime.
		WithFile(f.Paths.ExecPath, bin).
		WithMountedDirectory(mount, source).
		WithWorkdir(mount).
		WithExec([]string{
			kustomizeBin, verbFn, subFnRun, flagEnableExec, "--log-steps",
			"--exec-path", f.Paths.ExecPath, ".",
		}).
		Directory(mount).
		Changes(source), nil
}

// build builds the function. A non-empty salt, as Builds passes for its build
// from scratch, gives this build a cache key of its own, so Dagger cannot reuse
// another build's result, and compiles every package again with go build -a,
// so Go cannot either: the build starts from the source alone.
func (f *KrmFunction) build(salt string) (*dagger.File, error) {
	ctr, err := f.builder()
	if err != nil {
		return nil, err
	}

	args := []string{"go", "build", "-C", f.Paths.BuildContext, "-o", f.Paths.ExecPath}

	if salt != "" {
		ctr = ctr.WithEnvVariable("KHRES_REPRODUCIBILITY_BUILD", salt)

		args = append(args, "-a")
	}

	return ctr.WithExec(args).File(f.Paths.ExecPath), nil
}

// builder returns the Go toolchain's container with the function's modules, in the
// directory of its own.
func (f *KrmFunction) builder() (*dagger.Container, error) {
	root := f.Modules[0]

	ctr := gotool.New().Ctr()

	for _, mod := range f.Modules {
		// Each module is mounted where it lies relative to the function's own
		// module, so the relative replace directives between them resolve.
		rel, err := filepath.Rel(root, mod)
		if err != nil {
			return nil, fmt.Errorf("place %s beside %s: %w", mod, root, err)
		}
		// Dagger module code never affects the function, so it does not
		// invalidate the build.
		ctr = ctr.WithDirectory(path.Join(f.Paths.SourceRoot, filepath.ToSlash(rel)),
			f.Repo.Directory(mod), dagger.ContainerWithDirectoryOpts{Exclude: []string{"**/.dagger"}})
	}

	return ctr.WithWorkdir(f.Paths.SourceRoot), nil
}

// runtimeOr returns runtime, or, when it is nil, the function's own runtime, or else
// the static runtime.
func (f *KrmFunction) runtimeOr(runtime *dagger.Container) *dagger.Container {
	switch {
	case runtime != nil:
		return runtime
	case f.Runtime != nil:
		return f.Runtime
	}

	return staticRuntime()
}

// runIn runs the function in runtime over source, as Run does, and returns
// what it changed and what it reported.
func (f *KrmFunction) runIn(
	ctx context.Context, runtime *dagger.Container, source *dagger.Directory,
) (*Outcome, error) {
	ctr, err := f.ran(runtime, source)
	if err != nil {
		return nil, err
	}

	summary, err := readResults(ctx, ctr, path.Join(resultsDir, "results.yaml"))
	if err != nil {
		return nil, err
	}

	summary.Log()

	if summary.Errors > 0 {
		return nil, fmt.Errorf("%s: %d errors", f.Paths.ExecPath, summary.Errors)
	}

	return &Outcome{Changes: ctr.Directory(mount).Changes(source), Results: summary.Results}, nil
}

// ran returns the container of a run of the function in runtime over source, where
// it writes its results to resultsDir.
func (f *KrmFunction) ran(
	runtime *dagger.Container, source *dagger.Directory,
) (*dagger.Container, error) {
	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	return f.runtimeOr(runtime).
		WithFile(f.Paths.ExecPath, bin).
		WithMountedDirectory(mount, source).
		WithWorkdir(mount).
		WithExec([]string{f.Paths.ExecPath, "--results-dir", resultsDir, "-v=4", "."}), nil
}

// WithSSHPrivateKey mounts key as root's SSH key, for functions that reach
// private Git remotes over SSH. With no key it changes nothing.
func (m *Kustomize) WithSSHPrivateKey(
	// The private key.
	// +optional
	key *dagger.Secret,
) *Kustomize {
	if key == nil {
		return m
	}
	// The key's mode is set as it is mounted, with no command run, so this works
	// in a container without a shell; SSH clients check the key file's mode only.
	return &Kustomize{
		Ctr: m.Ctr.WithMountedSecret("/root/.ssh/id_rsa", key,
			dagger.ContainerWithMountedSecretOpts{Mode: 0o600}),
	}
}
