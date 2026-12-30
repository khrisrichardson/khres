// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requests

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/sumdb/dirhash"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
)

const (
	// Dir is the directory of the planted workspaces' one Go module.
	Dir = "planted"
	// Module is that module's path.
	Module = "example.com/planted"

	// Library is the private module it requires, at libraryVersion.
	Library        = Private + "/planted/library"
	libraryVersion = "v1.0.0"
	olderVersion   = "v0.9.0"

	// Public is a public module it requires at PublicVersion, that has newer releases. The
	// package it takes from it requires no other module, and nothing in this repository
	// requires it: what building the modules under test asks for is then never taken for
	// what a case does. Renovate looks it up at the module proxy alone, where it asks
	// GitHub about others, which refuses one with no token.
	Public = "golang.org/x/image"
	// PublicVersion is the version of Public the planted workspaces require.
	PublicVersion = "v0.25.0"
	// PublicNext is the release of Public after that.
	PublicNext = "v0.26.0"

	// publicHash is what go.sum says of PublicVersion.
	publicHash = "h1:Y6uW6rH1y5y/LK1J8BPWZtr6yZ7hrsy6hFrXjgsc2fQ="

	// releaseTag is the tag of the first commit of a planted repository, and application the
	// directory of its second Go module, which requires the planted one.
	releaseTag  = "v1.0.0"
	application = "application"
)

// policy is the planted workspaces' update policy, which lets the public module move, and
// listed the part of it that says which modules are private.
const (
	listed = "env:\n  GOPRIVATE: " + Private + "\n"
	policy = "packageRules:\n- description: any release\n  matchDepNames:\n  - pkg:golang/" + Public +
		"\n  allowedVersions: \"*\"\n"
)

// Planted returns the files that Listed, Unlisted, Released and Lacking hold, by path, each
// below one of those.
func Planted() (map[string][]byte, error) {
	files := map[string][]byte{}

	sum, err := release(files, Released, libraryVersion)
	if err != nil {
		return nil, err
	}

	if _, err := release(files, Lacking, olderVersion); err != nil {
		return nil, err
	}

	for workspace, says := range map[string]string{Listed: listed + policy, Unlisted: policy} {
		in := module(sum, PublicVersion, publicHash)
		in["dagger.toml"], in["update-policy.yaml"] = "", says

		for name, contents := range in {
			files[path.Join(workspace, name)] = []byte(contents)
		}
	}

	return files, nil
}

// Histories returns the commits of the repository that each check which loads packages runs
// on, by its directory below Loaded.
//
// Each holds the planted module and one that requires it, so the planted one is a library,
// and import rules that deny nothing it imports. The first commit is a release, and the
// second adds to the library, so that a check of what changed since has a change to load.
func Histories() (map[string][]planted.Commit, error) {
	sum, err := release(map[string][]byte{}, Released, libraryVersion)
	if err != nil {
		return nil, err
	}

	histories := make(map[string][]planted.Commit, len(loads))

	for i := range loads {
		l := &loads[i]
		files := module(sum, l.public, l.sum)
		files["dagger.toml"] = ""
		files[Dir+"/.importvet.yaml"] = "rules:\n- action: deny\n  regexp: ^planted$\n"
		files[application+"/go.mod"] = "module example.com/" + application + "\n\ngo 1.24.0\n\n" +
			"require " + Module + " v0.0.0\n\nrequire (\n\t" + Library + " " + libraryVersion +
			" // indirect\n\t" + Public + " " + l.public + " // indirect\n)\n\n" +
			"replace " + Module + " => ../" + Dir + "\n"
		files[application+"/go.sum"] = files[Dir+"/go.sum"]
		files[application+"/main.go"] = "package main\n\nimport \"" + Module + "\"\n\n" +
			"func main() { println(planted.Answer) }\n"

		histories[l.workspace()] = []planted.Commit{
			{Message: "feat: release", Tag: releaseTag, Files: files},
			{Message: "feat: plant", Files: map[string]string{
				Dir + "/added.go": "package planted\n\n// Added is planted too.\nconst Added = Answer\n",
			}},
		}
	}

	return histories, nil
}

// module returns the files of the planted Go module, which requires the private module,
// whose go.sum is sum, and version of the public one, whose zip's hash is hash.
func module(sum, version, hash string) map[string]string {
	return map[string]string{
		Dir + "/go.mod": "module " + Module + "\n\ngo 1.24.0\n\nrequire (\n\t" + Library + " " +
			libraryVersion + "\n\t" + Public + " " + version + "\n)\n",
		Dir + "/go.sum": sum + Public + " " + version + " " + hash + "\n" +
			Public + " " + version + "/go.mod " + goModHashes[version] + "\n",
		Dir + "/planted.go": "package planted\n\nimport (\n\t\"" + Library + "\"\n\t\"" + Public +
			"/math/fixed\"\n)\n\n// One and Answer are planted.\nconst (\n\tOne    = fixed.Int26_6(64)\n" +
			"\tAnswer = library.Answer\n)\n",
		Dir + "/planted_test.go": "package planted\n\nimport \"testing\"\n\n" +
			"func TestAnswer(t *testing.T) {\n\tif Answer != 42 {\n\t\tt.Error(Answer)\n\t}\n}\n",
	}
}

// goModHashes are what go.sum says of the go.mod of each version of Public required.
var goModHashes = map[string]string{
	"v0.21.0":     "h1:vUbsLavqK/W303ZroQQVKQ+Af3Yl6Uz1Ppu5J/cLz78=",
	"v0.22.0":     "h1:9hPFhljd4zZ1GNSIZJ49sqbp45GKK9t6w+iXvGqZUz4=",
	"v0.23.0":     "h1:wJJBTdLfCCf3tiHa1fNxpZmUI4mmoZvwMCPP0ddoNKY=",
	"v0.24.0":     "h1:4b/ITuLfqYq1hqZcjofwctIhi7sZh2WaCjvsBNjjya8=",
	PublicVersion: "h1:tCAmOEGthTtkalusGp1g3xa2gke8J6c2N565dTyl9Rs=",
}

// release adds version of the private module to files, below dir, as a Go module proxy
// serves it, and returns the go.sum of what requires it.
func release(files map[string][]byte, dir, version string) (string, error) {
	const goMod = "module " + Library + "\n\ngo 1.24.0\n"

	required := Library + " " + version
	contents := map[string]string{
		Library + "@" + version + "/go.mod":     goMod,
		Library + "@" + version + "/library.go": "package library\n\nconst Answer = 42\n",
	}

	archive, err := zipped(contents)
	if err != nil {
		return "", fmt.Errorf("zip the planted private module: %w", err)
	}

	sum, err := hash(contents)
	if err != nil {
		return "", err
	}

	modSum, err := hash(map[string]string{"go.mod": goMod})
	if err != nil {
		return "", err
	}

	at := path.Join(dir, Library, "@v", version)
	files[at+".info"] = []byte(`{"Version":"` + version + `","Time":"2026-01-01T00:00:00Z"}`)
	files[at+".mod"] = []byte(goMod)
	files[at+".zip"] = archive

	return required + " " + sum + "\n" + required + "/go.mod " + modSum + "\n", nil
}

// zipped returns the zip of contents, by path.
//
//nolint:wrapcheck // release, its one caller, says what failed.
func zipped(contents map[string]string) ([]byte, error) {
	var archive bytes.Buffer

	w := zip.NewWriter(&archive)

	for _, name := range slices.Sorted(maps.Keys(contents)) {
		file, err := w.Create(name)
		if err != nil {
			return nil, err
		}

		if _, err := io.WriteString(file, contents[name]); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}

	return archive.Bytes(), nil
}

// hash returns the hash go.sum has of contents, by path.
func hash(contents map[string]string) (string, error) {
	sum, err := dirhash.Hash1(slices.Sorted(maps.Keys(contents)),
		func(name string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(contents[name])), nil
		})
	if err != nil {
		return "", fmt.Errorf("hash the planted private module: %w", err)
	}

	return sum, nil
}
