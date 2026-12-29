// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestReleaseFiles(t *testing.T) {
	registered := releaseFileReaders

	t.Cleanup(func() { releaseFileReaders = registered })

	releaseFileReaders = nil
	file := ReleaseFile{Name: "tool"}
	look := ReleaseFiles("secret")

	if _, _, err := look(t.Context(), file); err == nil {
		t.Error("with nothing registered, the lookup answered")
	}

	read := func(_ context.Context, f ReleaseFile, token string) (Sums, bool, error) {
		return Sums{Digest: f.Name + " " + token}, true, nil
	}

	RegisterReleaseFiles(read)

	if sums, ok, err := look(t.Context(), file); err != nil || !ok || sums.Digest != "tool secret" {
		t.Errorf("the lookup = %v, %v, %v, want what the registered one returns", sums, ok, err)
	}

	RegisterReleaseFiles(read)

	if _, _, err := look(t.Context(), file); err == nil {
		t.Error("with two registered, the lookup answered")
	}
}

func TestBuildDates(t *testing.T) {
	registered := buildDateReaders

	t.Cleanup(func() { buildDateReaders = registered })

	buildDateReaders = nil
	look := BuildDates()

	if _, err := look(t.Context(), "x"); err == nil {
		t.Error("with nothing registered, the lookup answered")
	}

	read := func(_ context.Context, image string) (time.Time, error) {
		return time.Unix(int64(len(image)), 0), nil
	}

	RegisterBuildDates(read)

	if at, err := look(t.Context(), "four"); err != nil || at.Unix() != 4 {
		t.Errorf("the lookup = %v, %v, want what the registered one returns", at, err)
	}

	RegisterBuildDates(read)

	if _, err := look(t.Context(), "x"); err == nil {
		t.Error("with two registered, the lookup answered")
	}
}

func TestRegisteredArchives(t *testing.T) {
	registered := archiveReaders

	t.Cleanup(func() { archiveReaders = registered })

	archiveReaders = nil

	const one, two = "one.example.com", "two.example.com"

	read := func(_ context.Context, address, version string) (Sums, bool, error) {
		return Sums{Digest: address + " " + version}, true, nil
	}

	RegisterArchives(one, read)
	RegisterArchives(two, read)
	RegisterArchives(two, read)

	got := RegisteredArchives()
	if len(got) != 2 {
		t.Fatalf("%d hosts are registered, want 2", len(got))
	}

	if s, ok, err := got[one](t.Context(), "a", "1"); err != nil || !ok || s.Digest != "a 1" {
		t.Errorf("a host's reader = %+v, %v, %v, want what the registered one says", s, ok, err)
	}

	_, _, err := got[two](t.Context(), "a", "1")
	if err == nil || !strings.Contains(err.Error(), two) {
		t.Errorf("a host two packages register = %v, want an error naming it", err)
	}
}

func TestRegisteredArchiveDates(t *testing.T) {
	registered := archiveDaters

	t.Cleanup(func() { archiveDaters = registered })

	archiveDaters = nil

	const one, two = "one.example.com", "two.example.com"

	read := func(_ context.Context, address, version string) (time.Time, error) {
		return time.Unix(int64(len(address+version)), 0), nil
	}

	RegisterArchiveDates(one, read)
	RegisterArchiveDates(two, read)
	RegisterArchiveDates(two, read)

	got := RegisteredArchiveDates()
	if len(got) != 2 {
		t.Fatalf("%d hosts are registered, want 2", len(got))
	}

	if at, err := got[one](t.Context(), "a", "1.0"); err != nil || at.Unix() != 4 {
		t.Errorf("a host's dater = %v, %v, want what the registered one says", at, err)
	}

	if _, err := got[two](t.Context(), "a", "1"); err == nil || !strings.Contains(err.Error(), two) {
		t.Errorf("a host two packages register = %v, want an error naming it", err)
	}
}
