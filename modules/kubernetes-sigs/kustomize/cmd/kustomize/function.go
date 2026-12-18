// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"dagger.io/dagger/core"

	imgname "github.com/google/go-containerregistry/pkg/name"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"

	"dagger/kustomize/internal/dagger"
	"dagger/kustomize/internal/dagger/clients/cosign"
	gotool "dagger/kustomize/internal/dagger/clients/golang"
	"dagger/kustomize/internal/dagger/clients/syft"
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

// KrmFunction is a transformer KRM function built from a Go module in a
// repository. (Not "Function": that name is taken by the Dagger core API.)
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
	// embeds its CustomResourceDefinition, such as tools/git/api/v1, for one
	// Functions found.
	API string

	// The group of the function's config API: a resource whose apiVersion is
	// of it configures the function, for one Functions found.
	Group string

	// The names of the functions it runs after, those whose modules its own
	// replaces, for one Functions found.
	After []string
}

// KrmFunction returns the transformer KRM function with module path name, such
// as example.com/tools/git, built from the Go module at root in repo, whose
// main package is the module's cmd/transform.
func (*Kustomize) KrmFunction(
	// The repository holding the function's module and its dependencies.
	repo *dagger.Directory,
	// The function's module path.
	name string,
	// The function module's directory in repo.
	root string,
	// Directories in repo of the modules the function's module replaces.
	// +optional
	deps []string,
) *KrmFunction {
	const main = "cmd/transform"

	return &KrmFunction{
		Name:    name,
		Repo:    repo,
		Paths:   transformerPaths(name, main),
		Modules: append([]string{root}, deps...),
		Root:    root,
		Main:    path.Join(root, main),
	}
}

// Binary builds the function. Each module is mounted where it lies relative to
// the function's module in the repository, so the replace directives between
// them resolve. Its CRD is committed, so the build compiles the source as it is.
func (f *KrmFunction) Binary() (*dagger.File, error) {
	return f.build("")
}

// build builds the function. A non-empty salt, as Reproducible passes, gives
// this build a cache key of its own, so Dagger cannot reuse another build's
// result, and compiles every package again with go build -a, so Go cannot
// either: the build starts from the source alone.
func (f *KrmFunction) build(salt string) (*dagger.File, error) {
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

	args := []string{"go", "build", "-C", f.Paths.BuildContext, "-o", f.Paths.ExecPath}

	if salt != "" {
		ctr = ctr.WithEnvVariable("KHRES_REPRODUCIBILITY_BUILD", salt)

		args = append(args, "-a")
	}

	return ctr.
		WithWorkdir(f.Paths.SourceRoot).
		WithExec(args).
		File(f.Paths.ExecPath), nil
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

// image returns runtime with bin at execPath as its entrypoint and no arguments.
// The binary's timestamps are fixed to sourceDateEpoch: otherwise the layer
// records when the file was built, and two builds of the same binary give two
// images. The image's creation time is fixed where it is exported.
func image(
	runtime *dagger.Container, execPath string, bin *dagger.File, labels []label,
) *dagger.Container {
	ctr := runtime.
		WithFile(execPath, bin.WithTimestamps(sourceDateEpoch)).
		WithWorkdir("/").
		WithEntrypoint([]string{execPath}).
		WithDefaultArgs([]string{})
	for _, l := range labels {
		ctr = ctr.WithLabel(l.key, l.value)
	}

	return ctr
}

// Reproducible fails unless the function builds reproducibly: its ordinary
// build, as Binary gives it, and a build from scratch, sharing no cached
// result, must give a byte-identical binary, and with the same runtime, an
// image with the same digest. The ordinary build may come from Dagger's or
// Go's cache, built at another time and in another run, so a match also shows
// that the caches give what the source gives.
func (f *KrmFunction) Reproducible(
	ctx context.Context,
	// The container the function runs in.
	// +optional
	runtime *dagger.Container,
) error {
	runtime = f.runtimeOr(runtime)

	labels, err := f.labels(ctx)
	if err != nil {
		return err
	}

	var binaries, images [2]string

	builds := [2]struct{ name, salt string }{{"ordinary", ""}, {"from-scratch", "scratch"}}
	for i, b := range builds {
		build := b.name

		bin, err := f.build(b.salt)
		if err != nil {
			return err
		}

		if binaries[i], err = bin.Digest(ctx); err != nil {
			return fmt.Errorf("%s build: %w", build, err)
		}

		tarball := image(runtime, f.Paths.ExecPath, bin, labels).AsTarball(
			dagger.ContainerAsTarballOpts{SourceDateEpoch: sourceDateEpoch})
		if images[i], err = tarball.Digest(ctx); err != nil {
			return fmt.Errorf("%s build image: %w", build, err)
		}
	}

	if binaries[0] != binaries[1] {
		return fmt.Errorf("%s is not reproducible: its ordinary build gave binary %s, "+
			"a build from scratch %s", f.Paths.ExecPath, binaries[0], binaries[1])
	}

	if images[0] != images[1] {
		return fmt.Errorf("%s image is not reproducible: its ordinary build gave image %s, "+
			"a build from scratch %s", f.Paths.ExecPath, images[0], images[1])
	}

	return nil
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

// runIn runs the function in runtime over source, as Run does, and returns
// what it changed and what it reported.
func (f *KrmFunction) runIn(
	ctx context.Context, runtime *dagger.Container, source *dagger.Directory,
) (*Outcome, error) {
	runtime = f.runtimeOr(runtime)

	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	ctr := runtime.
		WithFile(f.Paths.ExecPath, bin).
		WithMountedDirectory(mount, source).
		WithWorkdir(mount).
		WithExec([]string{f.Paths.ExecPath, "--results-dir", resultsDir, "-v=4", "."})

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

// Claims returns those of setters the function pins: each that names a source
// it reads, in whatever form, as a kpt-set comment writes it between ${ and }.
func (f *KrmFunction) Claims(ctx context.Context, setters []string) ([]string, error) {
	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	out, err := f.runtimeOr(nil).
		WithFile(f.Paths.ExecPath, bin).
		WithExec([]string{f.Paths.ExecPath, "--claims"}, dagger.ContainerWithExecOpts{
			Stdin: strings.Join(setters, "\n") + "\n",
		}).
		Stdout(ctx)
	if err != nil {
		return nil, err
	}

	return strings.Fields(out), nil
}

// Container returns runtime with the function as its entrypoint and no arguments: a KRM
// container function image, which kustomize and kpt run with a ResourceList on its stdin.
// runtime is the container the function runs in, with any tools it calls. The image
// carries the OCI annotations labels reads from the repository, as its labels.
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

	return image(runtime, f.Paths.ExecPath, bin, labels), nil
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

// Digest returns the digest Publish pushes the function's image under, read
// from the image's OCI layout, so nothing is pushed. The build is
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

	tarball := ctr.AsTarball(dagger.ContainerAsTarballOpts{SourceDateEpoch: sourceDateEpoch})

	layout, err := ociIndex(ctx, tarball)
	if err != nil {
		return "", fmt.Errorf("read the image's OCI index: %w", err)
	}

	index, err := ggcrv1.ParseIndexManifest(bytes.NewReader(layout))
	if err != nil {
		return "", fmt.Errorf("parse the image's OCI index: %w", err)
	}

	if len(index.Manifests) != 1 {
		return "", fmt.Errorf("the image's OCI index has %d manifests, want 1", len(index.Manifests))
	}

	return index.Manifests[0].Digest.String(), nil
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

	return f.stamped(ctx, syft.New().Spdx(ctr), version, stampSPDX)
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

	ref, err := f.push(ctx, runtime, ctr, address, registryUsername, registryPassword)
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

	vex, err := f.VEX(ref)
	if err != nil {
		return "", err
	}
	// Look just before signing, since it reads the identity token, which
	// expires soon after it is first read.
	signed, err := cosign.New().Signed(ctx, ref, cosign.CosignSignedOpts{
		Attestations:     []string{"spdxjson", "cyclonedx", "openvex"},
		SigningKey:       signingKey,
		SigningPassword:  signingPassword,
		IdentityToken:    identityToken,
		RegistryUsername: registryUsername,
		RegistryPassword: registryPassword,
	})
	if err != nil {
		return "", err
	}

	if signed {
		return ref, reattestVEX(ctx, ref, vex, signingKey, signingPassword, identityToken,
			registryUsername, registryPassword)
	}

	err = cosign.New().SignImage(ctx, ref, cosign.CosignSignImageOpts{
		Spdx:             sbom,
		Cyclonedx:        cryptography,
		Openvex:          vex,
		SigningKey:       signingKey,
		SigningPassword:  signingPassword,
		IdentityToken:    identityToken,
		RegistryUsername: registryUsername,
		RegistryPassword: registryPassword,
	})
	if err != nil {
		return "", err
	}

	return ref, nil
}

// push pushes ctr, the function's image, to address, and returns its reference
// by digest, unless address's tag is a release tag that already names it, as
// written finds; a release tag that names another image fails.
func (f *KrmFunction) push(
	ctx context.Context, runtime, ctr *dagger.Container, address, registryUsername string,
	registryPassword *dagger.Secret,
) (string, error) {
	want, err := f.Digest(ctx, runtime)
	if err != nil {
		return "", err
	}

	ref, err := written(ctx, address, want, registryUsername, registryPassword)
	if err != nil || ref != "" {
		return ref, err
	}

	if registryPassword != nil {
		ctr = ctr.WithRegistryAuth(address, registryUsername, registryPassword)
	}

	published, err := ctr.Publish(ctx, address,
		dagger.ContainerPublishOpts{SourceDateEpoch: sourceDateEpoch})
	if err != nil {
		return "", err
	}
	// Sign the digest, not the tag, which can move.
	digest, err := imgname.NewDigest(published)
	if err != nil {
		return "", fmt.Errorf("published %q is not an image by digest: %w", published, err)
	}

	return digest.Context().Digest(digest.DigestStr()).String(), nil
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

// ociIndex returns the index.json of tarball, an OCI image layout as a tar
// archive, read with archive/tar.
func ociIndex(ctx context.Context, tarball *dagger.File) (index []byte, err error) {
	dir, err := os.MkdirTemp("", "image")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	const tarName = "image.tar"

	if _, err = tarball.Export(ctx, filepath.Join(dir, tarName)); err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	f, err := root.Open(tarName)
	if err != nil {
		return nil, err
	}

	defer func() { err = errors.Join(err, f.Close()) }()

	r := tar.NewReader(f)
	for {
		h, nextErr := r.Next()
		if errors.Is(nextErr, io.EOF) {
			return nil, errors.New("no index.json")
		}

		if nextErr != nil {
			return nil, nextErr
		}

		if h.Name == "index.json" {
			return io.ReadAll(r)
		}
	}
}
