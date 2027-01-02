// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package login_test

import (
	"context"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/login"
)

// unasked is a registry that no test asks.
const unasked = "other.example"

// The one login that private accepts.
const (
	reader = "reader"
	opens  = "opens"
	// other opens nothing.
	other = "other"
)

// config returns a Docker configuration with the login of reader with password to address.
func config(address, password string) string {
	auth := base64.StdEncoding.EncodeToString([]byte(reader + ":" + password))

	return fmt.Sprintf(`{"auths":{%q:{"auth":%q}}}`, address, auth)
}

// two returns a Docker configuration with the login of reader to first, and one with
// password to second.
func two(first, second, password string) string {
	return strings.TrimSuffix(config(first, opens), "}}") + "," +
		strings.TrimPrefix(config(second, password), `{"auths":{`)
}

// parse returns the logins of contents.
func parse(t *testing.T, contents string) *login.Logins {
	t.Helper()

	logins, err := login.Parse(contents)
	if err != nil {
		t.Fatal(err)
	}

	return logins
}

// private returns a registry that start serves and that answers reader with opens alone, and
// what says how many requests came with any login.
func private(
	t *testing.T, start func(http.Handler) *httptest.Server,
) (server *httptest.Server, tried func() int) {
	t.Helper()

	serve := registry.New(registry.Logger(log.New(io.Discard, "", 0)))

	var count atomic.Int32

	server = start(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if ok {
			count.Add(1)
		}

		if username != reader || password != opens {
			w.Header().Set("WWW-Authenticate", `Basic realm="private"`)
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		serve.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	return server, func() int { return int(count.Load()) }
}

// trusting returns t's context with the root of server, which is at host.
func trusting(t *testing.T, server *httptest.Server, host string) context.Context {
	t.Helper()

	trusted, err := roots.Parse(map[string]string{host + "/ca.crt": string(pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))})
	if err != nil {
		t.Fatal(err)
	}

	return roots.With(t.Context(), trusted)
}

// A login is found by its registry's host however the configuration writes it, and Docker
// Hub's by any of its names. A registry without one has none, and a token alone is no user
// name and password.
func TestOf(t *testing.T) {
	const port = "registry.example:5000"

	for _, c := range []struct{ address, registry string }{
		{port, port},
		{"https://" + port + "/v2/", port},
		{"Registry.Example:5000", port},
		{port + "/team", port},
		{"https://index.docker.io/v1/", "docker.io"},
		{"https://index.docker.io/v1/", "index.docker.io"},
	} {
		username, password, ok, err := parse(t, config(c.address, opens)).Of(c.registry)
		if username != reader || password != opens || !ok || err != nil {
			t.Errorf("the login to %s of %s = %q, %t, %v", c.registry, c.address, username, ok, err)
		}
	}

	for _, elsewhere := range []string{"registry.example", unasked, "docker.io"} {
		if _, _, ok, err := parse(t, config(port, opens)).Of(elsewhere); ok || err != nil {
			t.Errorf("the login to %s = %t, %v; want none", elsewhere, ok, err)
		}
	}

	token := parse(t, `{"auths":{"registry.example":{"identitytoken":"t"}}}`)
	if _, _, ok, err := token.Of("registry.example"); ok || err == nil {
		t.Errorf("a token alone = %t, %v; want an error", ok, err)
	}

	half := parse(t, `{"auths":{"registry.example":{"username":"reader"}}}`)
	if _, _, ok, err := half.Of("registry.example"); ok || err == nil {
		t.Errorf("a user name alone = %t, %v; want an error", ok, err)
	}
}

// A configuration that leaves its logins to a helper is refused, as is one that holds none,
// one with an entry that has none, and one with two to a registry.
func TestParseRefuses(t *testing.T) {
	for _, contents := range []string{
		`{"credsStore":"desktop"}`,
		`{"credHelpers":{"registry.example":"example"}}`,
		`{"credsStore":"desktop",` + strings.TrimPrefix(config("registry.example", opens), "{"),
		`{"credHelpers":{"other.example":"example"},` +
			strings.TrimPrefix(config("registry.example", opens), "{"),
		`{"auths":`,
		`{"auths":{}}`,
		`{"auths":{"registry.example":{}}}`,
		two("registry.example/a", "registry.example/b", other),
		two("registry.example", "https://Registry.Example/v2/", other),
		two("docker.io", "https://index.docker.io/v1/", other),
		"",
	} {
		if _, err := login.Parse(contents); err == nil {
			t.Errorf("%q was read", contents)
		}
	}
}

// Two registries keep a login each, and a registry that is written twice with the same one
// has one.
func TestParseTwo(t *testing.T) {
	const one = "one.example"

	logins := parse(t, two(one, "two.example", other))

	for host, want := range map[string]string{one: opens, "two.example": other} {
		if _, password, ok, err := logins.Of(host); password != want || !ok || err != nil {
			t.Errorf("the login to %s = %q, %t, %v; want %q", host, password, ok, err, want)
		}
	}

	same := parse(t, two(one, one+"/team", opens))
	if _, password, ok, err := same.Of(one); password != opens || !ok || err != nil {
		t.Errorf("the login written twice = %q, %t, %v; want %q", password, ok, err, opens)
	}
}

// Keychain opens a registry with the login the context has to it. A wrong password is
// refused, and a login to another registry is not tried.
func TestKeychain(t *testing.T) {
	server, tried := private(t, httptest.NewTLSServer)
	host := strings.TrimPrefix(server.URL, "https://")
	ctx := trusting(t, server, host)

	repository, err := name.NewRepository(host + "/o/x")
	if err != nil {
		t.Fatal(err)
	}

	ask := func(contents string) error {
		_, err := remote.Head(repository.Tag("v1"), remote.WithAuthFromKeychain(login.Keychain),
			remote.WithTransport(login.Transport{Registry: host}),
			remote.WithContext(login.With(ctx, parse(t, contents))))
		if err != nil {
			return fmt.Errorf("ask for the tag: %w", err)
		}

		return nil
	}

	status := func(err error) int {
		if refused, ok := errors.AsType[*transport.Error](err); ok {
			return refused.StatusCode
		}

		return 0
	}

	if err := ask(config(unasked, opens)); status(err) != http.StatusUnauthorized {
		t.Errorf("with a login to another registry: %v, want it refused", err)
	}

	if n := tried(); n != 0 {
		t.Errorf("the login to another registry was tried %d times", n)
	}

	if err := ask(config(host, "wrong")); status(err) != http.StatusUnauthorized {
		t.Errorf("with a wrong password: %v, want it refused", err)
	}

	if tried() == 0 {
		t.Error("the wrong password was never tried")
	}

	if err := remote.Write(repository.Tag("v1"), empty.Image,
		remote.WithAuthFromKeychain(login.Keychain),
		remote.WithTransport(login.Transport{Registry: host}),
		remote.WithContext(login.With(ctx, parse(t, config(host, opens))))); err != nil {
		t.Fatal(err)
	}

	if err := ask(config(host, opens)); err != nil {
		t.Errorf("with the login: %v", err)
	}
}

// A registry on this host that serves http alone is asked without a login, and is sent
// nothing once there is one to it.
func TestTransport(t *testing.T) {
	server, tried := private(t, httptest.NewServer)
	host := strings.TrimPrefix(server.URL, "http://")

	repository, err := name.NewRepository(host + "/o/x")
	if err != nil {
		t.Fatal(err)
	}

	for to, refused := range map[string]bool{unasked: false, host: true} {
		_, err := remote.Head(repository.Tag("v1"), remote.WithAuthFromKeychain(login.Keychain),
			remote.WithTransport(login.Transport{Registry: host}),
			remote.WithContext(login.With(t.Context(), parse(t, config(to, opens)))))
		if err == nil || strings.Contains(err.Error(), "https alone") != refused {
			t.Errorf("with a login to %s: %v; want it refused before it is sent: %t", to, err, refused)
		}
	}

	if n := tried(); n != 0 {
		t.Errorf("%d requests came with a login by http", n)
	}
}

// A login of this machine's own Docker configuration, which is used when none is given, is not
// sent by http either, and without one to the registry it is asked as before.
func TestTransportOwnLogin(t *testing.T) {
	server, tried := private(t, httptest.NewServer)
	host := strings.TrimPrefix(server.URL, "http://")

	repository, err := name.NewRepository(host + "/o/x")
	if err != nil {
		t.Fatal(err)
	}

	for to, refused := range map[string]bool{unasked: false, host: true} {
		dir := t.TempDir()
		t.Setenv("DOCKER_CONFIG", dir)

		at, contents := filepath.Join(dir, "config.json"), []byte(config(to, opens))
		if err := os.WriteFile(at, contents, 0o600); err != nil {
			t.Fatal(err)
		}

		_, err := remote.Head(repository.Tag("v1"), remote.WithAuthFromKeychain(login.Keychain),
			remote.WithTransport(login.Transport{Registry: host}), remote.WithContext(t.Context()))
		if err == nil || strings.Contains(err.Error(), "https alone") != refused {
			t.Errorf("with a login to %s: %v; want it refused before it is sent: %t", to, err, refused)
		}
	}

	if n := tried(); n != 0 {
		t.Errorf("%d requests came with a login by http", n)
	}
}
