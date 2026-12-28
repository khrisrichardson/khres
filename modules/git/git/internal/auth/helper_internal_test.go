// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing/format/pktline"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helperCall records one invocation of the stubbed runHelper.
type helperCall struct {
	name string
	args []string
}

// stubHelper replaces runHelper for the duration of the test. tokens maps a CLI
// name to the token it prints; CLIs not in the map fail.
func stubHelper(t *testing.T, tokens map[string]string) *[]helperCall {
	t.Helper()

	calls := &[]helperCall{}
	orig := runHelper

	t.Cleanup(func() { runHelper = orig })

	runHelper = func(_ context.Context, name string, args ...string) (string, error) {
		*calls = append(*calls, helperCall{name: name, args: args})
		if tok, ok := tokens[name]; ok {
			return tok, nil
		}

		return "", errors.New("exec: not found")
	}

	return calls
}

// fakeAgent listens on a unix socket in a temp dir and points SSH_AUTH_SOCK at
// it, so ssh.NewSSHAgentAuth succeeds without a real agent.
func fakeAgent(t *testing.T) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "agent.sock")

	var lc net.ListenConfig

	ln, err := lc.Listen(context.Background(), "unix", sock)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	t.Setenv("SSH_AUTH_SOCK", sock)
}

// lookalikeHosts are hosts whose names contain github.com or gitlab without
// being either, which no token may reach.
var lookalikeHosts = []string{
	"github.com.example.net", "evilgithub.com", "api.github.com.example.net",
	"gitlab.example.com", "gitlab.com.example.net", "mygitlab.com",
}

// clearTokens unsets every token variable ResolveGitAuth reads.
func clearTokens(t *testing.T) {
	t.Helper()

	for _, k := range []string{envGHToken, envGitHubToken, envGitLabToken, envGitToken} {
		t.Setenv(k, "")
		require.NoError(t, os.Unsetenv(k))
	}
}

func TestGetAuthFromHelper(t *testing.T) {
	tests := slices.Grow([]struct {
		name     string
		host     string
		tokens   map[string]string
		wantCLI  string
		wantUser string
		wantPass string
	}{
		{
			name:     "gitlab uses glab",
			host:     "gitlab.com",
			tokens:   map[string]string{cliGLab: "glpat_z"},
			wantCLI:  cliGLab,
			wantUser: userGitLab,
			wantPass: "glpat_z",
		},
		{
			name:   "github never runs a helper",
			host:   "github.com",
			tokens: map[string]string{cliGH: tokUnused, cliGLab: tokUnused},
		},
		{
			name:    "gitlab helper failure gives no credentials",
			host:    "gitlab.com",
			tokens:  map[string]string{},
			wantCLI: cliGLab,
		},
		{
			name:   "unknown host never runs a helper",
			host:   "bitbucket.org",
			tokens: map[string]string{cliGH: tokUnused, cliGLab: tokUnused},
		},
	}, len(lookalikeHosts))
	// A host whose name only contains github.com or gitlab never runs a helper,
	// so its token never reaches a host that is not GitHub's or GitLab's.
	for _, host := range lookalikeHosts {
		tests = append(tests, struct {
			name     string
			host     string
			tokens   map[string]string
			wantCLI  string
			wantUser string
			wantPass string
		}{
			name:   "lookalike " + host + " never runs a helper",
			host:   host,
			tokens: map[string]string{cliGH: tokUnused, cliGLab: tokUnused},
		})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubHelper(t, tt.tokens)

			got, err := GetAuthFromHelper(context.Background(), tt.host)
			require.NoError(t, err)

			if tt.wantCLI == "" {
				assert.Empty(t, *calls)
			} else {
				require.Len(t, *calls, 1)
				assert.Equal(t, tt.wantCLI, (*calls)[0].name)
				assert.Equal(t, []string{"auth", "token"}, (*calls)[0].args)
			}

			if tt.wantPass == "" {
				assert.Nil(t, got)

				return
			}

			require.NotNil(t, got)
			assert.Equal(t, tt.wantUser, got.Username)
			assert.Equal(t, tt.wantPass, got.Password)
		})
	}
}

func TestGetAuthFromHelper_PassesDeadline(t *testing.T) {
	orig := runHelper

	t.Cleanup(func() { runHelper = orig })

	var hadDeadline bool

	runHelper = func(ctx context.Context, _ string, _ ...string) (string, error) {
		_, hadDeadline = ctx.Deadline()

		return "tok", nil
	}

	_, err := GetAuthFromHelper(context.Background(), "gitlab.com")
	require.NoError(t, err)
	assert.True(t, hadDeadline, "helper must run under a timeout")
}

func TestRunHelper_RealProcess(t *testing.T) {
	// "echo" stands in for a CLI helper: output is trimmed.
	out, err := runHelper(context.Background(), "echo", "  tok-123  ")
	require.NoError(t, err)
	assert.Equal(t, "tok-123", out)

	_, err = runHelper(context.Background(), "false")
	require.Error(t, err)

	_, err = runHelper(context.Background(), filepath.Join(t.TempDir(), "no-such-cli"))
	require.Error(t, err)
}

func TestResolveGitAuth_TokenPrecedence(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		env      map[string]string
		wantUser string
		wantPass string
	}{
		{
			name:     "github token beats generic",
			url:      urlGitHubRepo,
			env:      map[string]string{envGitHubToken: tokGitHubEnv, envGitToken: tokGeneric},
			wantUser: userGitHub,
			wantPass: tokGitHubEnv,
		},
		{
			name:     "gitlab token beats generic",
			url:      "https://gitlab.com/o/r",
			env:      map[string]string{envGitLabToken: tokGitLabEnv, envGitToken: tokGeneric},
			wantUser: userGitLab,
			wantPass: tokGitLabEnv,
		},
		{
			name:     "GH_TOKEN beats GITHUB_TOKEN, as for gh",
			url:      urlGitHubRepo,
			env:      map[string]string{envGHToken: tokGHEnv, envGitHubToken: tokGitHubEnv},
			wantUser: userGitHub,
			wantPass: tokGHEnv,
		},
		{
			name:     "GH_TOKEN alone",
			url:      urlGitHubRepo,
			env:      map[string]string{envGHToken: tokGHEnv, envGitToken: tokGeneric},
			wantUser: userGitHub,
			wantPass: tokGHEnv,
		},
		{
			name:     "host with a port",
			url:      "https://github.com:443/o/r",
			env:      map[string]string{envGitHubToken: tokGitHubEnv},
			wantUser: userGitHub,
			wantPass: tokGitHubEnv,
		},
		{
			name:     "host matched case-insensitively",
			url:      "https://GitHub.com/o/r",
			env:      map[string]string{envGitHubToken: tokGitHubEnv},
			wantUser: userGitHub,
			wantPass: tokGitHubEnv,
		},
		{
			name:     "gitlab token ignored for github",
			url:      urlGitHubRepo,
			env:      map[string]string{envGitLabToken: tokGitLabEnv, envGitToken: tokGeneric},
			wantUser: userGitHub,
			wantPass: tokGeneric,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearTokens(t)

			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			calls := stubHelper(t, nil)

			got := ResolveGitAuth(context.Background(), tt.url)

			basic, ok := got.(*http.BasicAuth)
			require.True(t, ok, "got %T", got)
			assert.Equal(t, tt.wantUser, basic.Username)
			assert.Equal(t, tt.wantPass, basic.Password)
			assert.Empty(t, *calls, "a token from the environment must not run a helper")
		})
	}
}

func TestResolveGitAuth_GitLabHelper(t *testing.T) {
	clearTokens(t)
	stubHelper(t, map[string]string{cliGLab: "glab-tok"})

	got := ResolveGitAuth(context.Background(), "https://gitlab.com/o/r")

	basic, ok := got.(*http.BasicAuth)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, userGitLab, basic.Username)
	assert.Equal(t, "glab-tok", basic.Password)
}

// An address reached over SSH gets SSH credentials, and never a token, which go-git
// refuses to send there.
func TestResolveGitAuth_SSH(t *testing.T) {
	for _, url := range []string{
		"ssh://git@github.com/o/r.git", "git@github.com:o/r.git", "ssh://git@example.com:2222/o/r",
	} {
		t.Run(url, func(t *testing.T) {
			clearTokens(t)
			t.Setenv(envGitHubToken, tokUnused)
			t.Setenv(envGitToken, tokUnused)
			fakeAgent(t)

			got := ResolveGitAuth(context.Background(), url)

			agentAuth, ok := got.(*ssh.PublicKeysCallback)
			require.True(t, ok, "expected SSH agent auth, got %T", got)
			assert.Equal(t, "git", agentAuth.User)
		})
	}
}

// Any other address with no token gets no credentials, though an SSH agent runs: go-git
// refuses SSH's there, so a public repository could not be read.
func TestResolveGitAuth_NoToken(t *testing.T) {
	urls := []string{
		urlGitHubRepo, "https://gitlab.com/o/r", "https://bitbucket.org/o/r", "http://example.com/o/r",
		"git://example.com/o/r", "file:///srv/r", "/srv/r", ":::not-a-url", "https://%zz/o/r",
	}

	for _, url := range urls {
		t.Run(url, func(t *testing.T) {
			clearTokens(t)
			stubHelper(t, nil)
			fakeAgent(t)

			assert.Nil(t, ResolveGitAuth(context.Background(), url))
		})
	}
}

// A public repository is read over HTTPS, where an SSH agent runs and no token is set.
func TestResolveGitAuth_PublicRepository(t *testing.T) {
	clearTokens(t)
	stubHelper(t, nil)
	fakeAgent(t)

	server := httptest.NewServer(nethttp.HandlerFunc(
		func(w nethttp.ResponseWriter, _ *nethttp.Request) {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")

			lines := pktline.NewEncoder(w)
			_ = lines.EncodeString("# service=git-upload-pack\n")
			_ = lines.Flush()
			_ = lines.EncodeString(strings.Repeat("a", 40) + " refs/heads/main\x00agent=git\n")
			_ = lines.Flush()
		}))
	t.Cleanup(server.Close)

	url := server.URL + "/o/r"
	remote := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: "o", URLs: []string{url}})

	refs, err := remote.List(&git.ListOptions{Auth: ResolveGitAuth(context.Background(), url)})
	require.NoError(t, err)
	assert.Len(t, refs, 1)
}

// A token is sent over HTTPS alone, never where the network could read it.
func TestResolveGitAuth_NoTokenInTheClear(t *testing.T) {
	for _, url := range []string{
		"http://github.com/o/r", "http://gitlab.com/o/r", "git://github.com/o/r",
	} {
		t.Run(url, func(t *testing.T) {
			clearTokens(t)
			t.Setenv(envGitToken, tokUnused)
			fakeAgent(t)

			assert.Nil(t, ResolveGitAuth(context.Background(), url))
		})
	}
}

func TestDefaultSSHAuth_UsesAgentWhenAvailable(t *testing.T) {
	fakeAgent(t)

	got := DefaultSSHAuth()

	agentAuth, ok := got.(*ssh.PublicKeysCallback)
	require.True(t, ok, "got %T", got)
	assert.Equal(t, "git", agentAuth.User)
}

// writeECDSAKey writes a fresh unencrypted ECDSA private key in PEM form.
func writeECDSAKey(t *testing.T, path string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)

	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	require.NoError(t, os.WriteFile(path, pemBytes, 0o600))
}

func TestDiscoverSSHAuth_KeyFiles(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string // file name -> "valid" or literal contents
		want  bool
	}{
		{name: "valid ecdsa key", files: map[string]string{keyECDSA: keyValid}, want: true},
		{name: "valid rsa slot", files: map[string]string{keyRSA: keyValid}, want: true},
		{
			name:  "invalid earlier key is skipped",
			files: map[string]string{keyRSA: "not a key", keyECDSA: keyValid},
			want:  true,
		},
		{
			name:  "only unparsable keys",
			files: map[string]string{keyRSA: "garbage", "id_ed25519": "garbage"},
			want:  false,
		},
		{
			name:  "non-default key name ignored",
			files: map[string]string{"id_custom": keyValid},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			sshDir := filepath.Join(home, ".ssh")
			require.NoError(t, os.Mkdir(sshDir, 0o700))

			for name, content := range tt.files {
				p := filepath.Join(sshDir, name)
				if content == keyValid {
					writeECDSAKey(t, p)

					continue
				}

				require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
			}

			got := discoverSSHAuth(home)

			if !tt.want {
				assert.Nil(t, got)

				return
			}

			keys, ok := got.(*ssh.PublicKeys)
			require.True(t, ok, "got %T", got)
			assert.Equal(t, "git", keys.User)
			assert.NotNil(t, keys.Signer)
		})
	}
}

// No token from the environment reaches a host whose name only contains
// github.com or gitlab: it gets none, as any other host does.
func TestResolveGitAuth_LookalikeHostsGetNoToken(t *testing.T) {
	for _, host := range lookalikeHosts {
		t.Run(host, func(t *testing.T) {
			for _, k := range []string{envGHToken, envGitHubToken, envGitLabToken, envGitToken} {
				t.Setenv(k, "secret-"+k)
			}

			calls := stubHelper(t, map[string]string{cliGH: tokUnused, cliGLab: tokUnused})
			fakeAgent(t)

			assert.Nil(t, ResolveGitAuth(context.Background(), "https://"+host+"/o/r"))
			assert.Empty(t, *calls)
		})
	}
}
