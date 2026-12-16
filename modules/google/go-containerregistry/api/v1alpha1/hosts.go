// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// Hosts are the hosts this transformer's setters may name, the one list of
// them: a setter that names one must be in its form, or the run fails.
var Hosts = []string{
	"cgr.dev",
	"cr.step.sm",
	"docker.io",
	"gcr.io",
	"ghcr.io",
	"mirror.gcr.io",
	"oci.external-secrets.io",
	"public.ecr.aws",
	"quay.io",
	"reg.kyverno.io",
	"registry.dagger.io",
	"registry.gitlab.com",
	"registry.k8s.io",
	"us-docker.pkg.dev",
}
