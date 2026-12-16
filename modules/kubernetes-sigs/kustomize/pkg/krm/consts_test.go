// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

// Shared fixture values for the krm tests.
const (
	groupApps = "apps"
	versionV1 = "v1"

	kindConfigMap  = "ConfigMap"
	kindDeployment = "Deployment"
	kindService    = "Service"

	nameWeb = "web"
	nsProd  = "prod"
	nsDev   = "dev"

	selAppWeb = "app=web"

	idConfigMapSettings = "ConfigMap/settings"
	idDeploymentWeb     = "Deployment/web"
	idServiceWeb        = "Service/web"

	fileA       = "a.yaml"
	fileCM      = "cm.yaml"
	fileWeb     = "web.yaml"
	fileAppsWeb = "apps/web.yaml"

	manifestCM    = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cm\n"
	manifestKindA = "kind: A\n"
)
