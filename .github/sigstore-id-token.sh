#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Print an OIDC token for Sigstore, minted by GitHub Actions for this job, with
# the audience Fulcio expects. publish.yaml passes it to Dagger as
# cmd://sh .github/sigstore-id-token.sh, so the Dagger CLI runs this when the
# signer first reads the secret: the token goes from this script's output into
# a Dagger secret, and never into the job's environment, a file or a log. The
# request token is sent on curl's standard input, not its command line.
set -eu
printf 'Authorization: bearer %s\n' "$ACTIONS_ID_TOKEN_REQUEST_TOKEN" |
	curl -fsSL -H @- "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=sigstore" |
	jq -er .value
