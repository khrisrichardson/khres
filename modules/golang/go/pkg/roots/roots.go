// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package roots reads the root certificates of registries in the layout of Docker's
// certs.d, and trusts each for the one host that it is named with, beside the usual ones.
package roots

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// Roots are root certificates, each with the host it counts for. A nil *Roots has none.
type Roots struct{ byHost map[string]*host }

// host is what a folder of a certs.d holds.
type host struct {
	// written is the folder's name, and pem its certificates.
	written, pem string
	// transport asks the host.
	transport http.RoundTripper
	// used is true once the host was asked, or its certificates taken by Of.
	used atomic.Bool
}

// errNone is why a certs.d with no folder is refused: whoever gives one has a root for some
// host.
var errNone = errors.New("the registry certificates name no host: each host has a folder, " +
	"as registry.example.com/ca.crt")

// Parse returns the roots that files hold: the contents of each file of a certs.d by its
// path there, as registry.example.com:5000/ca.crt. An empty folder is a path that ends in a
// slash.
//
// It refuses what would count for nothing or for another host than was meant: a folder that
// names no host, or one that another names as well, since a host with no port is the same as
// one with port 443; a folder with no certificate; a client's certificate or key, as Docker
// has them there too; and any other file. No error holds the contents of a file.
//
// https://docs.docker.com/engine/security/certificates/ has the layout.
func Parse(files map[string]string) (*Roots, error) {
	if len(files) == 0 {
		return nil, errNone
	}

	found := &Roots{byHost: map[string]*host{}}

	for _, file := range slices.Sorted(maps.Keys(files)) {
		folder, name := path.Split(file)
		folder = strings.TrimSuffix(folder, "/")

		server, err := serverOf(folder)
		if err != nil {
			return nil, fmt.Errorf("the registry certificates' %s: %w", file, err)
		}

		of := found.byHost[server]
		if of == nil {
			of = &host{written: folder}
			found.byHost[server] = of
		}

		if of.written != folder {
			return nil, fmt.Errorf("the registry certificates name one host twice, as %s and as %s",
				of.written, folder)
		}

		if name == "" {
			continue
		}

		certificates, err := rootsOf(name, files[file])
		if err != nil {
			return nil, fmt.Errorf("the registry certificates' %s: %w", file, err)
		}

		of.pem += certificates
	}

	for _, server := range slices.Sorted(maps.Keys(found.byHost)) {
		if err := found.byHost[server].trust(); err != nil {
			return nil, err
		}
	}

	return found, nil
}

// Folder is a certs.d that is not in memory.
type Folder interface {
	// Glob returns what matches pattern, a directory with a slash at its end.
	Glob(ctx context.Context, pattern string) ([]string, error)
	// Contents returns those of the file name.
	Contents(ctx context.Context, name string) (string, error)
}

// Read returns the roots that certificates holds, as Parse does. It reads no file whose name
// says that it is no root certificate, as a key.
func Read(ctx context.Context, certificates Folder) (*Roots, error) {
	found, err := certificates.Glob(ctx, "**")
	if err != nil {
		return nil, fmt.Errorf("list the registry certificates: %w", err)
	}

	files := make(map[string]string, len(found))

	for _, file := range found {
		files[file] = ""

		if path.Ext(file) != extension {
			continue
		}

		if files[file], err = certificates.Contents(ctx, file); err != nil {
			return nil, fmt.Errorf("read the registry certificates: %w", err)
		}
	}

	return Parse(files)
}

// extension ends the name of a root certificate's file.
const extension = ".crt"

// trust gives h the transport that trusts its certificates beside the usual ones.
func (h *host) trust() error {
	if h.pem == "" {
		return fmt.Errorf("the registry certificates' %s has no certificate, as ca.crt", h.written)
	}

	pool, err := x509.SystemCertPool()
	if err != nil {
		return fmt.Errorf("read the usual root certificates: %w", err)
	}

	pool.AppendCertsFromPEM([]byte(h.pem))

	usual, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return errors.New("the usual transport takes no root certificates")
	}

	transport := usual.Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	h.transport = transport

	return nil
}

// rootsOf returns the certificates of contents, the file name of a folder.
func rootsOf(name, contents string) (string, error) {
	switch path.Ext(name) {
	case extension:
	case ".cert", ".key":
		return "", errors.New("a client's certificate is not supported, only a root, as ca.crt")
	default:
		return "", errors.New("is no root certificate, whose name ends in .crt")
	}

	var out strings.Builder

	rest := []byte(contents)

	for {
		var block *pem.Block

		if block, rest = pem.Decode(rest); block == nil {
			break
		}

		if block.Type != "CERTIFICATE" {
			return "", errors.New("holds something else than certificates")
		}

		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return "", errors.New("holds a certificate that can't be read")
		}

		out.Write(pem.EncodeToMemory(&pem.Block{Type: block.Type, Bytes: block.Bytes}))
	}

	if out.Len() == 0 {
		return "", errors.New("holds no certificate in PEM form")
	}

	return out.String(), nil
}

// named matches a host's name or its IPv4 address.
var named = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// errNoHost is why a folder's name is refused.
var errNoHost = errors.New("its folder names no host, as registry.example.com or " +
	"registry.example.com:5000")

// serverOf returns the host and port that written names, in lower case and without the port
// that https has.
func serverOf(written string) (string, error) {
	at, err := url.Parse("https://" + written)
	if err != nil || at.Host != written || at.Host == "" {
		return "", errNoHost
	}

	bare, port := strings.ToLower(at.Hostname()), at.Port()
	if !named.MatchString(bare) && !strings.HasPrefix(written, "[") {
		return "", errNoHost
	}

	if number, err := strconv.ParseUint(port, 10, 16); port != "" && (err != nil || number == 0) ||
		port == "" && strings.HasSuffix(written, ":") {
		return "", errNoHost
	}

	if port == "" || port == "443" {
		return strings.TrimSuffix(strings.ToLower(written), ":443"), nil
	}

	return strings.ToLower(written), nil
}

// Of returns the roots of server, a host with its port if it has one, in PEM form, and
// whether there are any.
func (r *Roots) Of(server string) (certificates string, ok bool) {
	of := r.find(server)
	if of == nil {
		return "", false
	}

	of.used.Store(true)

	return of.pem, true
}

// ByHost returns the roots of each host in PEM form. A host is in lower case, with its port
// unless that is 443.
func (r *Roots) ByHost() map[string]string {
	if r == nil {
		return nil
	}

	certificates := make(map[string]string, len(r.byHost))
	for server, of := range r.byHost {
		certificates[server] = of.pem
	}

	return certificates
}

// Unused returns the hosts, as their folders name them, that nothing has asked and whose
// roots Of has not returned. One may be misspelled.
func (r *Roots) Unused() []string {
	if r == nil {
		return nil
	}

	var hosts []string

	for _, server := range slices.Sorted(maps.Keys(r.byHost)) {
		if of := r.byHost[server]; !of.used.Load() {
			hosts = append(hosts, of.written)
		}
	}

	return hosts
}

// find returns what r has for server, or nil.
func (r *Roots) find(server string) *host {
	if r == nil {
		return nil
	}

	canonical, err := serverOf(server)
	if err != nil {
		return nil
	}

	return r.byHost[canonical]
}

// key is what With keeps roots under.
type key struct{}

// With returns a context whose requests through Transport trust roots, each for its host.
func With(ctx context.Context, roots *Roots) context.Context {
	return context.WithValue(ctx, key{}, roots)
}

// From returns the roots that With gave ctx, or nil.
func From(ctx context.Context) *Roots {
	roots, _ := ctx.Value(key{}).(*Roots)

	return roots
}

// Transport sends a request as http.DefaultTransport does, and trusts for its host the roots
// that With gave its context. A host with roots is never asked in the clear, where they
// would count for nothing. A redirect is a request of its own, so the roots of the host that
// redirects don't count where it leads.
type Transport struct{}

// RoundTrip sends req.
func (Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	of := From(req.Context()).find(req.URL.Host)
	if of == nil {
		return http.DefaultTransport.RoundTrip(req)
	}

	if req.URL.Scheme != "https" {
		if req.Body != nil {
			_ = req.Body.Close()
		}

		return nil, fmt.Errorf("%s is not asked by %s: it has a root certificate, so https alone "+
			"is used", of.written, req.URL.Scheme)
	}

	of.used.Store(true)

	return of.transport.RoundTrip(req)
}
