// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package library_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/richardwilkes/gcs/v5/web/library"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/toolbox/v3/check"
)

// remote is a Source whose downloads consist of a file with the version in its name.
type remote struct {
	version   string
	err       error
	during    func()
	downloads int
}

func (r *remote) Latest(context.Context) (string, error) {
	return r.version, r.err
}

func (r *remote) Download(_ context.Context, version, dir string, progress func(fraction float64)) error {
	r.downloads++
	progress(0.5)
	if r.during != nil {
		r.during()
	}
	return errors.Join(r.err, os.WriteFile(filepath.Join(dir, version+".adq"), nil, 0o600),
		os.WriteFile(filepath.Join(dir, "release.txt"), []byte(version+"\n1\n"), 0o600))
}

// files lists the library files in dir as items.
func files(dir string) func(ctx context.Context) ([]*sheet.LibraryItem, error) {
	return func(context.Context) ([]*sheet.LibraryItem, error) {
		names, err := filepath.Glob(filepath.Join(dir, "*.adq"))
		items := make([]*sheet.LibraryItem, 0, len(names))
		for _, name := range names {
			items = append(items, &sheet.LibraryItem{List: "traits", Name: filepath.Base(name)})
		}
		return items, err
	}
}

func names(l *library.Library, list, book, query string) []string {
	items, _ := l.Search(list, book, query, 10)
	result := make([]string, 0, len(items))
	for _, one := range items {
		result = append(result, one.Name)
	}
	return result
}

func TestDownloadAndUpdate(t *testing.T) {
	c := check.New(t)
	dir := filepath.Join(t.TempDir(), "library")
	source := &remote{version: "v1"}
	l := library.New(dir, source, files(dir))
	l.Open(t.Context())
	c.Equal([]string{"v1.adq"}, names(l, "traits", "", ""))
	status := l.Status()
	c.Equal("", status.Busy)
	c.Equal("", status.Problem)
	c.Equal(1, status.Items)
	c.False(status.Updated.IsZero())

	l.Update(t.Context())
	c.Equal(1, source.downloads)

	source.version = "v2"
	source.during = func() {
		c.Equal(library.Downloading, l.Status().Busy)
		c.Equal([]string{"v1.adq"}, names(l, "traits", "", "")) // Still in use
		l.Update(t.Context())                                   // Does nothing while busy
	}
	l.Update(t.Context())
	c.Equal(2, source.downloads)
	c.Equal([]string{"v2.adq"}, names(l, "traits", "", ""))

	reopened := library.New(dir, source, files(dir))
	reopened.Open(t.Context())
	c.Equal(2, source.downloads)
	c.Equal([]string{"v2.adq"}, names(reopened, "traits", "", ""))
}

func TestFailedDownload(t *testing.T) {
	c := check.New(t)
	dir := filepath.Join(t.TempDir(), "library")
	source := &remote{version: "v1", err: errors.New("offline")}
	l := library.New(dir, source, files(dir))
	l.Open(t.Context())
	c.Equal(library.ErrFailed, l.Status().Problem)
	source.err = nil
	l.Update(t.Context())
	c.Equal("", l.Status().Problem)
	c.Equal([]string{"v1.adq"}, names(l, "traits", "", ""))

	source.version = "v2"
	source.during = func() { source.err = errors.New("interrupted") }
	l.Update(t.Context())
	c.Equal(library.ErrFailed, l.Status().Problem)
	c.Equal([]string{"v1.adq"}, names(l, "traits", "", ""))
	left, err := os.ReadDir(filepath.Dir(dir))
	c.NoError(err)
	c.Equal(1, len(left))
}

func TestOwnDirectoryIsNotChanged(t *testing.T) {
	c := check.New(t)
	dir := t.TempDir()
	c.NoError(os.WriteFile(filepath.Join(dir, "own.adq"), nil, 0o600))
	l := library.New(dir, nil, files(dir))
	l.Open(t.Context())
	c.False(l.Status().Updatable)
	c.NoError(os.WriteFile(filepath.Join(dir, "second.adq"), nil, 0o600))
	l.Update(t.Context())
	c.Equal([]string{"own.adq", "second.adq"}, names(l, "traits", "", ""))
}

func TestSearch(t *testing.T) {
	c := check.New(t)
	item := func(file, name string) *sheet.LibraryItem {
		return &sheet.LibraryItem{List: "skills", File: file, Name: name}
	}
	tagged := item("Magic/a.skl", "Ritual")
	tagged.Tags = []string{"Sword"}
	l := library.New("", nil, func(context.Context) ([]*sheet.LibraryItem, error) {
		return []*sheet.LibraryItem{
			tagged, item("Action/a.skl", "Broadsword"), item("Action/a.skl", "Two-Handed Sword"),
			item("Action/a.skl", "Sword (Long)"), item("Basic Set/a.skl", "Swordplay"), item("Basic Set/a.skl", "Sword"),
			{List: "spells", File: "Magic/a.spl", Name: "Sword"},
		}, nil
	})
	l.Open(t.Context())
	c.Equal([]string{"Action", "Basic Set", "Magic"}, l.Status().Books)
	c.Equal([]string{"Sword", "Sword (Long)", "Swordplay", "Two-Handed Sword", "Broadsword", "Ritual"},
		names(l, "skills", "", " SWORD "))
	c.Equal([]string{"Sword", "Swordplay"}, names(l, "skills", "Basic Set", "sword"))
	c.Equal([]string{"Two-Handed Sword"}, names(l, "skills", "", "sword two"))
	c.Equal([]string{}, names(l, "skills", "", "axe"))
	items, total := l.Search("skills", "", "", 2)
	c.Equal(2, len(items))
	c.Equal(6, total)
}

func TestSearchWhileUpdating(t *testing.T) {
	c := check.New(t)
	dir := filepath.Join(t.TempDir(), "library")
	l := library.New(dir, &remote{version: "v1"}, files(dir))
	var wg sync.WaitGroup
	wg.Go(func() { l.Open(t.Context()) })
	for range 4 {
		wg.Go(func() {
			for range 100 {
				l.Search("traits", "", "v", 1)
				l.Status()
			}
		})
	}
	wg.Wait()
	c.Equal(1, l.Status().Items)
}

func TestParseGitHub(t *testing.T) {
	c := check.New(t)
	g, err := library.ParseGitHub("a/b")
	c.NoError(err)
	c.Equal(&library.GitHub{Owner: "a", Repo: "b"}, g)
	for _, name := range []string{"", "a", "a/", "/b", "a/b/c", "https://github.com/a/b"} {
		_, err = library.ParseGitHub(name)
		c.HasError(err, name)
	}
}
