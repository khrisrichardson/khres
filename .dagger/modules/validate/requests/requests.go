// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package requests judges what commands asked of the network, by what a proxy between
// them and it recorded: whether the name of a private module went to any host but its own.
//
// A command that asks nothing sends no name either. So each case says how its command
// must end and a request it must be seen to make, and a run of the same command with
// nothing said to be private must be seen to send the name.
package requests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Private is the host of the private modules the cases require: one that no network has.
const Private = "corp.invalid"

// Request is a request the proxy recorded.
type Request struct {
	// At is when it began.
	At time.Time
	// Host is the host it was for, with no port.
	Host string
	// Method and URL are the request's own, and Body what it sent.
	Method, URL, Body string
	// Headers are the values of its headers.
	Headers []string
}

// Read returns the requests of an HTTP Archive, in the order they began.
func Read(archive io.Reader) ([]Request, error) {
	var har struct {
		Log struct {
			Entries []struct {
				StartedDateTime time.Time `json:"startedDateTime"`
				Request         struct {
					Method  string `json:"method"`
					URL     string `json:"url"`
					Headers []struct {
						Value string `json:"value"`
					} `json:"headers"`
					PostData struct {
						Text string `json:"text"`
					} `json:"postData"`
				} `json:"request"`
			} `json:"entries"`
		} `json:"log"`
	}

	if err := json.NewDecoder(archive).Decode(&har); err != nil {
		return nil, fmt.Errorf("read the requests recorded: %w", err)
	}

	all := make([]Request, len(har.Log.Entries))

	for i := range har.Log.Entries {
		entry := &har.Log.Entries[i]

		at, err := url.Parse(entry.Request.URL)
		if err != nil {
			return nil, fmt.Errorf("read a request recorded: %w", err)
		}

		all[i] = Request{
			At: entry.StartedDateTime, Host: strings.TrimSuffix(at.Hostname(), "."),
			Method: entry.Request.Method, URL: entry.Request.URL, Body: entry.Request.PostData.Text,
		}
		for _, h := range entry.Request.Headers {
			all[i].Headers = append(all[i].Headers, h.Value)
		}
	}

	slices.SortStableFunc(all, func(a, b Request) int { return a.At.Compare(b.At) })

	return all, nil
}

// names reports whether r has text anywhere in it, escaped or not, in either case.
func (r *Request) names(text string) bool {
	return slices.ContainsFunc(append([]string{r.URL, r.Body}, r.Headers...), func(in string) bool {
		if unescaped, err := url.QueryUnescape(in); err == nil {
			in += "\n" + unescaped
		}

		return strings.Contains(strings.ToLower(in), strings.ToLower(text))
	})
}

// private reports whether r is for the private modules' own host.
func (r *Request) private() bool {
	return r.Host == Private || strings.HasSuffix(r.Host, "."+Private)
}
