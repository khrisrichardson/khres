// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"
)

// databaseRoot is where grype keeps its database.
const databaseRoot = "/grype-db"

// errNoDatabase is why a check could not run when grype does not say which
// database it scanned with.
var errNoDatabase = errors.New("grype names no database it scanned with")

// errUnpinned is why a check could not run with a database that names no digest.
var errUnpinned = errors.New("it has no digest: end it in ?checksum=sha256:<digest>")

// digested is a SHA-256 digest, as a database's checksum names one.
var digested = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// withDatabase returns ctr, which grype runs in, with the database it scans
// with: the one database names, whose digest it returns too, or, when database
// is empty, the newest.
//
// By default grype goes on with the database it has when it cannot tell whether
// there is a newer one, so it is told to fail then.
func withDatabase(
	ctr *core.Container, database string, now time.Time,
) (*core.Container, string, error) {
	ctr = ctr.
		WithEnvVariable("GRYPE_DB_CACHE_DIR", databaseRoot).
		WithEnvVariable("GRYPE_CHECK_FOR_APP_UPDATE", "false")

	if database == "" {
		// Each image is a check of its own, and they run at once: grype replaces
		// its database when it refreshes it, so one scan at a time holds it.
		// Dagger would give a later day this one's result, the scan being the
		// same but for the day.
		return ctr.
			WithEnvVariable("GRYPE_DB_REQUIRE_UPDATE_CHECK", "true").
			WithEnvVariable("SCANNED_ON", now.UTC().Format(time.DateOnly)).
			WithMountedCache(databaseRoot, core.NewCacheVolume("grype-db"),
				core.ContainerWithMountedCacheOpts{Sharing: core.CacheSharingModeLocked}), "", nil
	}

	url, digest, err := archive(database)
	if err != nil {
		return nil, "", err
	}

	// Every image's scan reads one import. grype tells the archive's format by
	// its name.
	at := "/archive/" + path.Base(url)
	imported := ctr.
		WithMountedFile(at, core.HTTP(url, core.HTTPOpts{Checksum: digest})).
		WithExec([]string{"db", "import", at}, core.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(databaseRoot)

	return ctr.
		WithEnvVariable("GRYPE_DB_AUTO_UPDATE", "false").
		WithEnvVariable("GRYPE_DB_VALIDATE_AGE", "false").
		WithMountedDirectory(databaseRoot, imported), digest, nil
}

// archive returns the URL and the digest database names, or why it does not.
func archive(database string) (url, digest string, err error) {
	url, digest, _ = strings.Cut(database, "?checksum=")
	if !digested.MatchString(digest) {
		return "", "", fmt.Errorf("the database %s: %w", database, errUnpinned)
	}

	return url, digest, nil
}

// stateDatabase gives run's driver, as its db property, the database scan used,
// as grype's own JSON states it, with the digest of the archive the caller gave.
// It fails when grype does not say when the database was built.
func stateDatabase(run *sarif.Run, scan *imageScan) error {
	var document struct {
		Descriptor struct {
			DB struct {
				Status map[string]any `json:"status"`
			} `json:"db"`
		} `json:"descriptor"`
	}
	if err := json.Unmarshal([]byte(scan.document), &document); err != nil {
		return fmt.Errorf("read grype's JSON: %w", err)
	}

	database := map[string]any{}

	for _, name := range []string{"built", "schemaVersion", "from"} {
		if value, ok := document.Descriptor.DB.Status[name]; ok {
			database[name] = value
		}
	}

	if built, ok := database["built"].(string); !ok || built == "" {
		return errNoDatabase
	}

	if scan.digest != "" {
		database["digest"] = scan.digest
	}

	properties := sarif.NewPropertyBag()
	properties.Add("db", database)
	run.Tool.Driver.Properties = properties

	return nil
}
