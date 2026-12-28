// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// Renovate's image, by tag and digest. The tag with no suffix is the image that holds
// Renovate alone, without the package managers it runs to update a lockfile.
const renovatePin = "45.44.5@sha256:cd8c4b60e1fd612ad9d571919d31b55c8c628c1535fb3bd3801a8a105cf25d51" // pin: pkg:oci/renovate?repository_url=ghcr.io/renovatebot/renovate
