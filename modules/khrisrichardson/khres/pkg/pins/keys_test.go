// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import "testing"

// The setters the tests use of Wolfi's git package, Talos's repository and
// taplo's crate.
const (
	gitSetter   = "https://packages.wolfi.dev/os?name=git"
	talosSetter = "https://github.com/siderolabs/talos.git"
	taploSetter = "https://crates.io/crates/taplo-cli"
)

func TestKey(t *testing.T) {
	for _, tc := range []struct{ setter, want string }{
		{gitSetter, "PACKAGES_WOLFI_DEV_OS_NAME_GIT"},
		{talosSetter, "GITHUB_COM_SIDEROLABS_TALOS_GIT"},
		{"cgr.dev/chainguard/wolfi-base", "CGR_DEV_CHAINGUARD_WOLFI_BASE"},
		{
			"https://www.npmjs.com/package/@commitlint/cli?semver/major",
			"WWW_NPMJS_COM_PACKAGE_COMMITLINT_CLI_SEMVER_MAJOR",
		},
		{
			"https://github.com/o/x/releases/latest/download/x-*.linux.tar.gz?asset",
			"GITHUB_COM_O_X_RELEASES_LATEST_DOWNLOAD_X_LINUX_TAR_GZ_ASSET",
		},
		{talosSetter + "?next", "GITHUB_COM_SIDEROLABS_TALOS_GIT_NEXT"},
	} {
		if got := Key(tc.setter); got != tc.want {
			t.Errorf("Key(%q) = %s, want %s", tc.setter, got, tc.want)
		}
	}
}

func TestBareSetter(t *testing.T) {
	const repo = "https://github.com/org/repo.git"
	for template, want := range map[string]string{
		"${" + gitSetter + "}":                                 gitSetter,
		"git=${" + gitSetter + "}":                             gitSetter,
		"${" + repo + "}@sha1:${" + repo + "?ref/hash/string}": repo,
		"image://e:${dagger.toml}@${dagger.toml@digest}":       "",
		"${dagger.toml}@${dagger.toml@linux/arm64}":            "",
		"${" + repo + "}@${" + gitSetter + "}":                 "",
		"plain":                                                "",
	} {
		got, ok := BareSetter(template)
		if got != want || ok != (want != "") {
			t.Errorf("BareSetter(%q) = %q, %v; want %q", template, got, ok, want)
		}
	}
}

func TestMisnamedKey(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"PACKAGES_WOLFI_DEV_OS_NAME_GIT: 2.56.1-r3 # kpt-set: ${" + gitSetter + "}", false},
		{"WOLFI_GIT: 2.56.1-r3 # kpt-set: ${" + gitSetter + "}", true},
		{"version: v1.14.7 # kpt-set: ${https://github.com/siderolabs/talos.git}", false},
		{"PACKAGES_WOLFI_DEV_OS_NAME_GIT: git=2.56.1-r3 # kpt-set: git=${" + gitSetter + "}", false},
		{"APK_GIT: git=2.56.1-r3 # kpt-set: git=${" + gitSetter + "}", true},
		{
			"DAGGER_ENGINE: image://e:v1@sha256:aa # kpt-set: " +
				"image://e:${dagger.toml}@${dagger.toml@digest}",
			false,
		},
		{
			"DAGGER_TOML_LINUX_ARM64: v1@sha256:aa # kpt-set: " +
				"${dagger.toml}@${dagger.toml@linux/arm64}",
			false,
		},
		{
			"GITHUB_COM_ORG_REPO_GIT: v1@sha1:" + commit + " # kpt-set: " +
				"${https://github.com/org/repo.git}@sha1:${https://github.com/org/repo.git?ref/hash/string}",
			false,
		},
		{
			"REPO_COMMIT: v1@sha1:" + commit + " # kpt-set: " +
				"${https://github.com/org/repo.git}@sha1:${https://github.com/org/repo.git?ref/hash/string}",
			true,
		},
	} {
		pins, ok := Parse(tc.line)
		if !ok {
			t.Fatalf("Parse(%q) is not a pin", tc.line)
		}

		if got := MisnamedKey(&pins[0]); got != tc.want {
			t.Errorf("MisnamedKey(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestPinned(t *testing.T) {
	env := []byte("# pins\n" +
		"PACKAGES_WOLFI_DEV_OS_NAME_GIT: 2.56.1-r3 # kpt-set: ${" + gitSetter + "}\n" +
		"GIT_TAG: v2.56.1 # kpt-set: ${" + gitSetter + "?tag}\n")

	got, err := Pinned(env, gitSetter)
	if err != nil || got != "2.56.1-r3" {
		t.Errorf("Pinned = %q, %v; want 2.56.1-r3", got, err)
	}

	if _, err := Pinned(env, "https://packages.wolfi.dev/os?name=gh"); err == nil {
		t.Error("Pinned found a setter env does not pin")
	}
}
