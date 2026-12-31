// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requests_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/sumdb/dirhash"

	"dagger/validate/requests"
)

const (
	proxy = "proxy.golang.org"
	named = "https://" + proxy + "/" + requests.Library + "/@v/list"
	other = "https://" + proxy + "/" + requests.Public + "/@v/list"
	own   = "https://" + requests.Private + "/planted/library?go-get=1"

	toldUnasked = "told: no such request was recorded"
)

// began is when the first case of a test starts, and each later one starts a second on.
var began = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// asked returns a request of rawURL made in the case at i.
func asked(i int, host, rawURL, body string) requests.Request {
	return requests.Request{
		At:   began.Add(time.Duration(i)*time.Second + time.Millisecond),
		Host: host, Method: http.MethodGet, URL: rawURL, Body: body,
	}
}

// A case that was told what is private shows it by asking for the public module and never
// for the private one, and one that was not told by asking for it.
func TestJudge(t *testing.T) {
	cases := []requests.Case{
		{Name: "told", Says: "fine", Host: proxy, About: requests.Public},
		{Name: "lacking", Fails: true, Says: "404", Host: requests.Private, About: requests.Library},
		{Name: "untold", Fails: true, Says: "404", Host: proxy, About: requests.Library, Unlisted: true},
	}
	fine := []requests.Request{
		asked(0, proxy, other, ""), asked(1, requests.Private, own, ""),
		asked(2, proxy, named, ""), asked(2, requests.Private, own, ""),
	}

	for name, c := range map[string]struct {
		ends    func(ended map[string]requests.Ended)
		all     []requests.Request
		leak    string
		because string
	}{
		"nothing wrong": {all: fine},
		"told, and sent in the path": {
			all: append([]requests.Request{asked(0, proxy, named, "")}, fine...), leak: "told: " + proxy,
		},
		"told, and sent in the body": {
			all: append([]requests.Request{
				asked(0, "api.osv.dev", "https://api.osv.dev/v1/querybatch", requests.Library),
			}, fine...), leak: "told: api.osv.dev",
		},
		"told, and sent escaped": {
			all: append([]requests.Request{
				asked(0, "example.com", "https://example.com/?q=CORP%2Einvalid", ""),
			}, fine...), leak: "told: example.com",
		},
		"told, and sent in a header": {
			all: append([]requests.Request{{
				At: began, Host: "example.com", URL: "https://example.com/", Headers: []string{own},
			}}, fine...), leak: "told: example.com",
		},
		"told, and sent to a host that ends like its own": {
			all: append([]requests.Request{
				asked(0, "not"+requests.Private, "https://not"+requests.Private+"/", ""),
			}, fine...), leak: "told: not" + requests.Private,
		},
		"told, and asked nothing": {
			all: fine[1:], because: toldUnasked,
		},
		"told, and asked before it began": {
			all:     append([]requests.Request{asked(-1, proxy, other, "")}, fine[1:]...),
			because: toldUnasked,
		},
		"told, and asked by the next one": {
			all:     append([]requests.Request{asked(1, proxy, other, "")}, fine[1:]...),
			because: toldUnasked,
		},
		"told, and asked that host about another": {
			all: append([]requests.Request{
				asked(0, proxy, "https://"+proxy+"/example.com/other/@v/list", ""),
			}, fine[1:]...),
			because: toldUnasked,
		},
		"untold, and sent to its own host alone": {
			all:     []requests.Request{fine[0], fine[1], fine[3]},
			because: "untold: no such request was recorded",
		},
		"untold, and not sent": {
			all: fine[:2], because: "untold: no such request was recorded",
		},
		"told, and failed": {
			ends: func(ended map[string]requests.Ended) {
				ended["told"] = requests.Ended{Began: began, Status: 1, Output: "fine"}
			},
			all: fine, because: "told: it did not end as it must",
		},
		"told, and said something else": {
			ends: func(ended map[string]requests.Ended) {
				ended["told"] = requests.Ended{Began: began, Output: "nothing"}
			},
			all: fine, because: "told: it did not end as it must",
		},
		"lacking, and passed": {
			ends: func(ended map[string]requests.Ended) {
				ended["lacking"] = requests.Ended{Began: began.Add(time.Second), Output: "404"}
			},
			all: fine, because: "lacking: it did not end as it must",
		},
		"not run": {
			ends: func(ended map[string]requests.Ended) { delete(ended, "untold") },
			all:  fine[:2], because: "untold: it did not run",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ended := map[string]requests.Ended{
				"told":    {Began: began, Output: "all fine"},
				"lacking": {Began: began.Add(time.Second), Status: 1, Output: "404 Not Found"},
				"untold":  {Began: began.Add(2 * time.Second), Status: 1, Output: "404 Not Found"},
			}
			if c.ends != nil {
				c.ends(ended)
			}

			seen, leaks, err := requests.Judge(cases, ended, c.all)
			if len(seen) != len(cases) {
				t.Errorf("Judge saw %d cases; want %d", len(seen), len(cases))
			}

			if (c.leak != "") != (len(leaks) == 1) || len(leaks) > 1 ||
				len(leaks) == 1 && !strings.HasPrefix(leaks[0].String(), c.leak) {
				t.Errorf("Judge found %v; want one of %q", leaks, c.leak)
			}

			if (err != nil) != (c.because != "") ||
				err != nil && !strings.HasPrefix(err.Error(), c.because) {
				t.Errorf("Judge: %v; want %q", err, c.because)
			}
		})
	}
}

// Read gives what was sent of each request, in the order they began.
func TestRead(t *testing.T) {
	all, err := requests.Read(strings.NewReader(`{"log": {"entries": [
		{"startedDateTime": "2026-01-01T00:00:02.5+00:00", "request": {
			"method": "POST", "url": "https://API.osv.dev:443/v1/query",
			"headers": [{"name": "a", "value": "b"}], "postData": {"text": "body"}}},
		{"startedDateTime": "2026-01-01T00:00:01+00:00", "request": {
			"method": "GET", "url": "http://metadata.google.internal./"}}
	]}}`))
	if err != nil {
		t.Fatal(err)
	}

	if len(all) != 2 || all[0].Host != "metadata.google.internal" ||
		!strings.EqualFold(all[1].Host, "api.osv.dev") || all[1].Body != "body" ||
		all[1].Method != http.MethodPost || !slices.Equal(all[1].Headers, []string{"b"}) ||
		!all[1].At.Equal(began.Add(2500*time.Millisecond)) {
		t.Errorf("Read = %+v", all)
	}

	if _, err := requests.Read(strings.NewReader("{")); err == nil {
		t.Error("Read took half an archive")
	}
}

// told returns whether c says which modules are private, by its workspace's update policy or
// by a setting.
func told(c *requests.Case) bool {
	return slices.Contains(c.Args, requests.Listed) ||
		slices.Contains(c.Args, "--private="+requests.Private)
}

// Each command that is told what is private runs once more told nothing, so that a run
// shows that its name would be seen, and every case says what it must be seen to do.
func TestCases(t *testing.T) {
	const untold = ", with none said to be private"

	names := map[string]bool{}

	for _, c := range requests.Cases() {
		if names[c.Name] {
			t.Errorf("two cases are called %q", c.Name)
		}

		names[c.Name] = true

		if c.Says == "" || c.Host == "" || c.About == "" || c.Of() == "" {
			t.Errorf("%+v does not say all that it must be seen to do", c)
		}

		if c.Unlisted != strings.HasSuffix(c.Name, untold) || c.Unlisted == told(&c) ||
			c.Unlisted && (c.About != requests.Library || c.Host == requests.Private) {
			t.Errorf("%+v does not show that a name is seen", c)
		}
	}

	for name := range names {
		command, _, _ := strings.Cut(strings.TrimSuffix(name, untold), " without ")
		if !names[command] || !names[command+untold] {
			t.Errorf("%q has no case told what is private, or none told nothing", command)
		}
	}
}

// Go takes the planted private module for what the planted go.sum names, and the workspace
// that is told nothing differs in that alone.
func TestPlanted(t *testing.T) {
	files, err := requests.Planted()
	if err != nil {
		t.Fatal(err)
	}

	const release = requests.Released + "/" + requests.Library + "/@v/v1.0.0"

	at := filepath.Join(t.TempDir(), "library.zip")
	if err = os.WriteFile(at, files[release+".zip"], 0o600); err != nil {
		t.Fatal(err)
	}

	sum, err := dirhash.HashZip(at, dirhash.Hash1)
	if err != nil {
		t.Fatal(err)
	}

	sums := string(files[requests.Listed+"/"+requests.Dir+"/go.sum"])
	if !strings.Contains(sums, requests.Library+" v1.0.0 "+sum+"\n") {
		t.Errorf("go.sum is %q; want it to have %s", sums, sum)
	}

	for name := range files {
		if strings.HasPrefix(name, requests.Lacking) && strings.Contains(name, "v1.0.0") {
			t.Errorf("%s is planted; want that version lacking", name)
		}

		of, ok := strings.CutPrefix(name, requests.Listed)
		if ok && bytes.Equal(files[name], files[requests.Unlisted+of]) ==
			(of == "/update-policy.yaml") {
			t.Errorf("%s: only the update policy is to differ", of)
		}
	}
}

// Each case on a repository runs on one that is planted, whose module requires a version of
// the public one that no other case downloads, so that it is asked for.
func TestHistories(t *testing.T) {
	histories, err := requests.Histories()
	if err != nil {
		t.Fatal(err)
	}

	ran, versions := map[string]bool{}, map[string]string{requests.PublicVersion: requests.Listed}

	for _, c := range requests.Cases() {
		at := slices.IndexFunc(c.Args, func(arg string) bool {
			return strings.HasPrefix(arg, requests.Loaded+"/")
		})
		if at < 0 {
			continue
		}

		commits := histories[c.Args[at]]
		if len(commits) != 2 || commits[0].Tag == "" {
			t.Fatalf("%s runs on %+v; want a release and a commit after it", c.Name, commits)
		}

		_, version, _ := strings.Cut(c.About, requests.Public+"/@v/")
		if version == "" {
			continue
		}

		ran[c.Args[at]] = true

		if other, ok := versions[version]; ok {
			t.Errorf("%s requires %s, as %s does", c.Name, version, other)
		}

		versions[version] = c.Name

		if goMod := commits[0].Files[requests.Dir+"/go.mod"]; !strings.Contains(goMod,
			requests.Public+" "+version+"\n") {
			t.Errorf("%s asks for %s, and its go.mod is %q", c.Name, version, goMod)
		}

		// Go would ask for a checksum that go.sum lacks.
		goSum := commits[0].Files[requests.Dir+"/go.sum"]
		for _, sum := range []string{" h1:", "/go.mod h1:"} {
			if !strings.Contains(goSum, requests.Public+" "+version+sum) {
				t.Errorf("%s requires %s, and its go.sum is %q", c.Name, version, goSum)
			}
		}
	}

	if len(ran) != len(histories) {
		t.Errorf("cases run on %d of %d repositories", len(ran), len(histories))
	}
}
