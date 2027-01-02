// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package simple reads what an index of Python packages says of one, by the JSON form of its
// Simple API, which PyPI and the servers that stand in for it share.
package simple

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
	"github.com/khrisrichardson/khres/modules/pypi/warehouse/pkg/pins/version"
)

const (
	// form is the JSON form of the first version of the API.
	form = "application/vnd.pypi.simple.v1+json"
	// largest caps what an index says of one package, which names each file of each release.
	largest = 64 << 20
	// timeout bounds one request.
	timeout = time.Minute
	// quarantined is the status of a project that PyPI lets nobody install, as one that may
	// be malicious.
	quarantined = "quarantined"
)

// Index is an index of Python packages.
type Index struct {
	// URL is the address that the packages are under, with no slash at its end, and PyPI's
	// when empty.
	URL string
}

// Release is one version of a package.
type Release struct {
	// Version is as the index writes it.
	Version string
	// Files is how many files of it pip can install.
	Files int
	// Yanked is whether its publisher withdrew any of them, and Why what it says of that, which
	// may be nothing.
	Yanked bool
	Why    string
	// Published is when the last of its files was, or the zero time when the index doesn't say.
	Published time.Time
}

// Project is what an index says of a package.
type Project struct {
	// Quarantined is whether the index keeps everyone from installing any release of it.
	Quarantined bool
	Releases    []Release
}

// project is a package in the JSON form.
type project struct {
	Meta struct {
		Version string `json:"api-version"`
	} `json:"meta"`
	Status struct {
		Status string `json:"status"`
	} `json:"project-status"`
	Versions []string `json:"versions"`
	Files    []file   `json:"files"`
}

// file is one file of a release.
type file struct {
	Name   string `json:"filename"`
	Yanked yanked `json:"yanked"`
	// Uploaded is no time in an index that says nothing of it.
	Uploaded time.Time `json:"upload-time"`
}

// yanked is whether a file was withdrawn, which an index says by true or by the reason.
type yanked struct {
	is  bool
	why string
}

// UnmarshalJSON reads y from either form.
func (y *yanked) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &y.is) == nil {
		return nil
	}

	y.is = true

	if err := json.Unmarshal(data, &y.why); err != nil {
		return fmt.Errorf("yanked is neither true, false nor a reason: %w", err)
	}

	return nil
}

// Project returns what x says of the package name. Its error is fetch.ErrNotFound when x has
// no such package. An index that answers in HTML alone fails, since that form need not say
// what was withdrawn.
func (x *Index) Project(ctx context.Context, name string) (*Project, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	address := cmp.Or(x.URL, "https://"+hosts.PyPI+"/simple") + "/" + name + "/"

	body, header, err := fetch.Get(
		ctx, fetch.RetryClient, address, http.Header{"Accept": {form}}, largest)
	if err != nil {
		return nil, fmt.Errorf("read %s of the Python index: %w", name, err)
	}

	if kind, _, err := mime.ParseMediaType(header.Get("Content-Type")); err != nil || kind != form {
		return nil, fmt.Errorf("%s answers in %q, and not in the JSON form of the Simple API, %s, "+
			"which says what was withdrawn", address,
			header.Get("Content-Type"), form)
	}

	var read project
	if err := json.Unmarshal(body, &read); err != nil {
		return nil, fmt.Errorf("read %s: %w", address, err)
	}

	if major, _, _ := strings.Cut(read.Meta.Version, "."); major != "1" {
		return nil, fmt.Errorf("%s is of version %q of the Simple API, and only 1 is read", address,
			read.Meta.Version)
	}

	return &Project{
		Quarantined: read.Status.Status == quarantined, Releases: releases(name, &read),
	}, nil
}

// Of returns the release of p that is version, however it is written, and false when p has
// none.
func (p *Project) Of(of string) (Release, bool) {
	for _, r := range p.Releases {
		if version.Same(r.Version, of) {
			return r, true
		}
	}

	return Release{}, false
}

// releases returns the releases of read, the package name: those it lists and those that its
// files are of, since an index of an earlier minor version lists none.
func releases(name string, read *project) []Release {
	p := &Project{Releases: make([]Release, 0, len(read.Versions))}
	at := map[string]int{}

	// A file's name may write its version in another way than the list does.
	place := func(of string) int {
		i, ok := at[of]
		if ok {
			return i
		}

		for i = range p.Releases {
			if version.Same(p.Releases[i].Version, of) {
				at[of] = i

				return i
			}
		}

		p.Releases = append(p.Releases, Release{Version: of})
		at[of] = len(p.Releases) - 1

		return at[of]
	}

	for _, listed := range read.Versions {
		place(listed)
	}

	kind, _ := registry.For(registry.PyPI, "")
	isName := func(written string) bool { return kind.Form(written) == name }

	for i := range read.Files {
		f := &read.Files[i]

		of, ok := version.Of(f.Name, isName)
		if !ok {
			continue
		}

		r := &p.Releases[place(of)]
		r.Files++
		r.Yanked = r.Yanked || f.Yanked.is
		r.Why = cmp.Or(r.Why, f.Yanked.why)

		if f.Uploaded.After(r.Published) {
			r.Published = f.Uploaded
		}
	}

	return p.Releases
}
