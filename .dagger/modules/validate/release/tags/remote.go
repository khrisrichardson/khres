// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/pktline"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/storage/memory"
)

// peeled ends the name a remote lists the commit of an annotated tag under, beside the tag's
// own object.
const peeled = "^{}"

// hexLength is the length of a commit's name.
const hexLength = 40

// Tagged returns the commit that each tag of the Git repository at address names, by the
// tag. It asks the remote each time, and reads no clone, which may lack a tag or keep one
// that the remote has moved.
func Tagged(ctx context.Context, address string) (map[string]string, error) {
	remote := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{
		Name: "origin", URLs: []string{address},
	})

	refs, err := remote.ListContext(ctx, &gogit.ListOptions{PeelingOption: gogit.AppendPeeled})
	if err != nil {
		return nil, fmt.Errorf("list the tags of %s: %w", address, err)
	}

	commits, annotated := map[string]string{}, map[string]string{}

	for _, ref := range refs {
		if !ref.Name().IsTag() {
			continue
		}

		if tag, ok := strings.CutSuffix(ref.Name().Short(), peeled); ok {
			annotated[tag] = ref.Hash().String()
		} else {
			commits[tag] = ref.Hash().String()
		}
	}

	maps.Copy(commits, annotated)

	return commits, nil
}

// Remote returns a handler that lists commits, by the tag that names each, as a Git
// repository's remote does over HTTP. It has nothing to fetch: it is for planting what
// Tagged reads.
func Remote(commits map[string]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		listed := packp.NewAdvRefs()
		listed.Prefix = [][]byte{[]byte("# service=git-upload-pack"), pktline.Flush}

		// A repository has a branch, whatever its tags.
		listed.References[plumbing.Main.String()] = plumbing.NewHash(strings.Repeat("1", hexLength))
		for tag, commit := range commits {
			listed.References[Ref(tag)] = plumbing.NewHash(commit)
		}

		w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")

		if err := listed.Encode(w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}
