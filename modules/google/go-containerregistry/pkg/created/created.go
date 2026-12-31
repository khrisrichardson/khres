// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package created reads the build date a container image states from its registry.
package created

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/go-containerregistry/pkg/crane"
	"github.com/google/go-containerregistry/pkg/name"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/login"
)

// amd64 is the platform whose config At reads from an image of several platforms.
var amd64 = &ggcrv1.Platform{OS: "linux", Architecture: "amd64"}

// firstImage is the year of Docker's first release, 2013: no container image is
// older. A reproducible build writes a fixed date such as 1970-01-01 or 1980-01-01
// for when it ran, which says nothing of when.
const firstImage = 2013

// At returns the build date that image, a repository with a tag or a digest, states in
// its config, the linux/amd64 one for an image of several platforms, and the zero time
// when that is before there were images. The date is its publisher's word, which nothing
// here checks. It logs in with the logins ctx has, by login.With, and without them from the
// Docker config, as the crane CLI does, and trusts the roots ctx has, by roots.With.
func At(ctx context.Context, image string) (time.Time, error) {
	ref, err := name.ParseReference(image)
	if err != nil {
		return time.Time{}, fmt.Errorf("name the image: %w", err)
	}

	raw, err := crane.Config(image, crane.WithContext(ctx),
		crane.WithAuthFromKeychain(login.Keychain), crane.WithPlatform(amd64),
		crane.WithTransport(login.Transport{Registry: ref.Context().RegistryStr()}))
	if err != nil {
		return time.Time{}, fmt.Errorf("read the config of %s: %w", image, err)
	}

	var config ggcrv1.ConfigFile
	if err := json.Unmarshal(raw, &config); err != nil {
		return time.Time{}, fmt.Errorf("read the config of %s: %w", image, err)
	}

	if config.Created.UTC().Year() < firstImage {
		return time.Time{}, nil
	}

	return config.Created.Time, nil
}
