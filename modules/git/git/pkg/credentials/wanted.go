// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package credentials

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

const (
	// maxAnswer caps what a server says it has, which with version 2 of git's protocol is
	// what it can do, and with an older one every branch and tag.
	maxAnswer = 64 << 20
	// timeout bounds the requests to one repository.
	timeout = time.Minute
	// advertised is the content type of a Git server's answer.
	advertised = "application/x-git-upload-pack-advertisement"
)

// Wanted reports whether the repository at address, over HTTP, is read with login alone. It
// asks as git does first, without login, and with it, at the same address, only when that was
// refused. It fails, with what the server answered, when login is refused too.
//
// It fails as well when the repository redirects to another scheme, host or port: a login is
// for the server it names alone, so git is to be given none for such an address. This says
// what the repository answers now, and not what it will when git reads it.
func (login Login) Wanted(ctx context.Context, client *http.Client, address string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	header := version2()

	switch err := ask(ctx, client, address, header); {
	case err == nil:
		return false, nil
	case !refused(err):
		return false, err
	}

	header.Set("Authorization", "Basic "+
		base64.StdEncoding.EncodeToString([]byte(login.Username+":"+login.Password)))

	switch err := ask(ctx, client, address, header); {
	case err == nil:
		return true, nil
	case errors.Is(err, fetch.ErrNotFound), errors.Is(err, errNoRepository):
		return false, fmt.Errorf("asked again with the login given for it: %w", err)
	case refused(err):
		return false, fmt.Errorf("the login given for it was refused: %w", err)
	default:
		return false, err
	}
}

// Refusal returns what the repository at address, over HTTP, answers to who has no login when
// it refuses them, or nil when it does not.
func Refusal(ctx context.Context, client *http.Client, address string) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := ask(ctx, client, address, version2()); refused(err) {
		return err
	}

	return nil
}

// version2 returns the header that asks a server for version 2 of git's protocol, whose
// answer is short.
func version2() http.Header { return http.Header{"Git-Protocol": {"version=2"}} }

// errNoRepository is why an answer is not taken for a repository's.
var errNoRepository = errors.New("no Git repository answers there")

// ask reads what the repository at address has, with client and header.
func ask(ctx context.Context, client *http.Client, address string, header http.Header) error {
	stays := *client
	stays.CheckRedirect = sameServer

	_, answer, err := fetch.Get(ctx, &stays,
		strings.TrimSuffix(address, "/")+"/info/refs?service=git-upload-pack", header, maxAnswer)

	switch elsewhere, isElsewhere := errors.AsType[*elsewhereError](err); {
	case isElsewhere:
		return fmt.Errorf("%s: %w", address, elsewhere)
	case err != nil:
		return fmt.Errorf("ask the repository: %w", err)
	case answer.Get("Content-Type") != advertised:
		return fmt.Errorf("%s: %w", address, errNoRepository)
	}

	return nil
}

// refused reports whether err is that of a server which may want a login, or another one: a
// server may hide a repository that a login can't read, or answer with a page to log in at.
func refused(err error) bool {
	status, ok := errors.AsType[*fetch.StatusError](err)

	return ok && (status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden) ||
		errors.Is(err, fetch.ErrNotFound) || errors.Is(err, errNoRepository)
}

// elsewhereError is why a redirect is not followed.
type elsewhereError struct{ to *url.URL }

func (e *elsewhereError) Error() string {
	return fmt.Sprintf("it redirects to %s://%s, and the login is for the server asked alone: "+
		"write the address it has moved to", e.to.Scheme, e.to.Host)
}

// mostRedirects is how many redirects are followed on one server.
const mostRedirects = 10

// sameServer follows a redirect within the server asked, and no other.
func sameServer(req *http.Request, via []*http.Request) error {
	switch {
	case serverOf(req.URL) != serverOf(via[0].URL):
		return &elsewhereError{to: req.URL}
	case len(via) >= mostRedirects:
		return fmt.Errorf("stopped after %d redirects", mostRedirects)
	}

	return nil
}
