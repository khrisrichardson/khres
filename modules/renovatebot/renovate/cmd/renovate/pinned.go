// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// Renovate's image, by tag and digest. The tag with no suffix is the image that holds
// Renovate alone, without the package managers it runs to update a lockfile.
const renovatePin = "45.59.1@sha256:37c3d096c292b6ceae286c3de2b1403cbf759baf3e1e4915ed83fba87286405a" // pin: pkg:oci/renovate?repository_url=ghcr.io/renovatebot/renovate
