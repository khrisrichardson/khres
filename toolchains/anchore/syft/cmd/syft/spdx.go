// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "dagger/syft/internal/dagger"

// Spdx returns an SPDX software bill of materials, as JSON, of image: every
// package in it and every Go module in its Go binaries, as syft reads them from
// the image itself.
func (m *Syft) Spdx(
	// The container image to describe.
	image *dagger.Container,
) *dagger.File {
	const archive, sbom = "/image.tar", "/sbom.spdx.json"

	return m.Ctr.
		WithMountedFile(archive, image.AsTarball()).
		WithExec([]string{"scan", "oci-archive:" + archive, "--output", "spdx-json=" + sbom},
			dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		File(sbom)
}
