// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Package library provides the GCS Master Library to the web server: it downloads it, keeps an index of it and searches
// that.
package library

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/richardwilkes/gcs/v5/model/library"
	"github.com/richardwilkes/gcs/v5/web/sheet"
)

const (
	releaseFile     = "release.txt" // Written last by a download, with the version on its first line
	downloadTimeout = 30 * time.Minute
	checkTimeout    = time.Minute
	// mainBook is the one whose items go ahead of others that match a search equally well.
	mainBook = "Basic Set"
)

// What a Library may be busy with.
const (
	Downloading = "downloading"
	Reading     = "reading"
)

// ErrFailed is the Problem of a library that could not be downloaded or read. The log has the details.
const ErrFailed = "failed"

// Status tells what can be done with the library.
type Status struct {
	Updated   time.Time `json:"updated,omitzero"` // When it was downloaded
	Busy      string    `json:"busy"`
	Problem   string    `json:"problem"`
	Books     []string  `json:"books"`
	Items     int       `json:"items"`
	Progress  float64   `json:"progress"` // Of the download, from 0 to 1
	Updatable bool      `json:"updatable"`
}

// Source is where a library is downloaded from.
type Source interface {
	// Latest returns the version there is to download.
	Latest(ctx context.Context) (string, error)
	// Download puts that version of the library into dir, which exists and is empty, and its name into the release file
	// there.
	Download(ctx context.Context, version, dir string, progress func(fraction float64)) error
}

// Library is a directory of library files. It is safe for concurrent use.
type Library struct {
	source Source
	read   func(ctx context.Context) ([]*sheet.LibraryItem, error)
	dir    string
	items  []*entry
	status Status
	lock   sync.RWMutex
}

type entry struct {
	item *sheet.LibraryItem
	name string
	more string // What else can be searched for
	book string
}

// New creates a Library of the files in dir, which the read function lists. With a source, dir is where the library
// goes once downloaded, and is replaced by updates. Without one, it is never changed.
func New(dir string, source Source, read func(ctx context.Context) ([]*sheet.LibraryItem, error)) *Library {
	return &Library{dir: dir, source: source, read: read, status: Status{Books: []string{}, Updatable: source != nil}}
}

// Open makes the library available, which takes a while, and downloads it first if there is none yet.
func (l *Library) Open(ctx context.Context) {
	l.run(ctx, func() error {
		if l.source != nil && l.version() == "" {
			latest, err := l.latest(ctx)
			if err != nil {
				return err
			}
			if err = l.download(ctx, latest); err != nil {
				return err
			}
		}
		return l.index(ctx)
	})
}

func (l *Library) latest(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return l.source.Latest(ctx)
}

// Update downloads the library again if there is a newer one, or makes up for a failure to open it. It does nothing if
// the library is busy.
func (l *Library) Update(ctx context.Context) {
	l.run(ctx, func() error {
		if l.source != nil {
			latest, err := l.latest(ctx)
			if err != nil {
				return err
			}
			if latest != l.version() {
				if err = l.download(ctx, latest); err != nil {
					return err
				}
			} else if l.Status().Items != 0 {
				return nil
			}
		}
		return l.index(ctx)
	})
}

// Status returns the current status.
func (l *Library) Status() Status {
	l.lock.RLock()
	defer l.lock.RUnlock()
	return l.status
}

func (l *Library) run(ctx context.Context, work func() error) {
	l.lock.Lock()
	if l.status.Busy != "" {
		l.lock.Unlock()
		return
	}
	l.status.Busy = Reading
	l.status.Problem = ""
	l.lock.Unlock()
	err := work()
	if err != nil && ctx.Err() == nil {
		slog.Error("unable to prepare the library", "error", err)
	}
	l.lock.Lock()
	defer l.lock.Unlock()
	l.status.Busy = ""
	if err != nil {
		l.status.Problem = ErrFailed
	}
}

// version returns the version of the library in dir, or an empty string if there is none that is complete.
func (l *Library) version() string {
	data, err := os.ReadFile(filepath.Join(l.dir, releaseFile))
	if err != nil {
		return ""
	}
	version, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(version)
}

// download puts the library in place only once it is complete, so that the one there is stays in use meanwhile.
func (l *Library) download(ctx context.Context, version string) error {
	l.setBusy(Downloading, 0)
	slog.Info("downloading the library", "to", l.dir)
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	fresh := l.dir + ".new"
	old := l.dir + ".old"
	if err := errors.Join(os.RemoveAll(fresh), os.MkdirAll(fresh, 0o750)); err != nil {
		return err
	}
	err := l.source.Download(ctx, version, fresh, func(fraction float64) { l.setBusy(Downloading, fraction) })
	debug.FreeOSMemory() // A download holds the whole library in memory, which nothing else ever needs
	if err != nil {
		return errors.Join(err, os.RemoveAll(fresh))
	}
	if err = os.RemoveAll(old); err != nil {
		return err
	}
	if err = os.Rename(l.dir, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err = os.Rename(fresh, l.dir); err != nil {
		if restoreErr := os.Rename(old, l.dir); !errors.Is(restoreErr, fs.ErrNotExist) {
			err = errors.Join(err, restoreErr)
		}
		return err
	}
	if err = os.RemoveAll(old); err != nil {
		slog.Warn("unable to remove the previous library", "error", err)
	}
	return nil
}

func (l *Library) setBusy(with string, progress float64) {
	l.lock.Lock()
	defer l.lock.Unlock()
	l.status.Busy = with
	l.status.Progress = progress
}

func (l *Library) index(ctx context.Context) error {
	l.setBusy(Reading, 0)
	items, err := l.read(ctx)
	if err != nil {
		return err
	}
	entries := make([]*entry, len(items))
	var books []string
	for i, item := range items {
		book, _, nested := strings.Cut(item.File, "/")
		if !nested {
			book = ""
		}
		entries[i] = &entry{
			item: item,
			name: strings.ToLower(item.Name),
			more: strings.ToLower(strings.Join([]string{item.Name, item.Group, item.Colleges, strings.Join(item.Tags, " "), item.File}, " ")),
			book: book,
		}
		if book != "" && (len(books) == 0 || books[len(books)-1] != book) {
			books = append(books, book)
		}
	}
	slices.Sort(books)
	books = slices.Compact(books)
	var updated time.Time
	if info, statErr := os.Stat(filepath.Join(l.dir, releaseFile)); statErr == nil {
		updated = info.ModTime().Truncate(time.Second)
	}
	l.lock.Lock()
	defer l.lock.Unlock()
	l.items = entries
	l.status.Items = len(entries)
	l.status.Books = append([]string{}, books...)
	l.status.Updated = updated
	slog.Info("the library is ready", "items", len(entries))
	return nil
}

// Search returns the items of the list that have every word of the query, the best matches first and at most limit of
// them, along with how many there are. Without a query, they are in the order of the library's files. An empty book is
// any.
func (l *Library) Search(list, book, query string, limit int) (items []*sheet.LibraryItem, total int) {
	l.lock.RLock()
	entries := l.items
	l.lock.RUnlock()
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	type match struct {
		*entry
		rank int
	}
	var matches []match
	for _, one := range entries {
		if one.item.List != list || (book != "" && one.book != book) ||
			slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(one.more, word) }) {
			continue
		}
		matches = append(matches, match{entry: one, rank: rank(one.name, query, words)})
	}
	if query != "" {
		slices.SortStableFunc(matches, func(a, b match) int {
			return cmp.Or(cmp.Compare(a.rank, b.rank), compareFalseFirst(a.book != mainBook, b.book != mainBook),
				compareFalseFirst(a.item.Group != "", b.item.Group != ""))
		})
	}
	items = make([]*sheet.LibraryItem, min(limit, len(matches)))
	for i := range items {
		items[i] = matches[i].item
	}
	return items, len(matches)
}

func compareFalseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}

// rank returns how well the name matches the query, 0 being best.
func rank(name, query string, words []string) int {
	rest, isPrefix := strings.CutPrefix(name, query)
	switch {
	case isPrefix && (rest == "" || strings.HasPrefix(rest, " (")): // The latter is a specialization or a note
		return 0
	case isPrefix:
		return 1
	case strings.Contains(" "+name, " "+query):
		return 2
	case !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(name, word) }):
		return 3
	default:
		return 4
	}
}

// GitHub is a Source that provides the latest commit of a library's repository.
type GitHub struct {
	Owner string
	Repo  string
}

// ParseGitHub returns the repository that owner/repo names.
func ParseGitHub(name string) (*GitHub, error) {
	owner, repo, ok := strings.Cut(name, "/")
	if !ok || owner == "" || repo == "" || strings.ContainsAny(repo, "/?#") {
		return nil, errors.New("not in the form owner/repository: " + name)
	}
	return &GitHub{Owner: owner, Repo: repo}, nil
}

// Latest implements Source.
func (g *GitHub) Latest(ctx context.Context) (string, error) {
	releases, err := library.LoadReleases(ctx, http.DefaultClient, g.Owner, "", g.Repo, "", nil, true)
	if err != nil {
		return "", err
	}
	if len(releases) == 0 {
		return "", errors.New("the library has no releases")
	}
	return releases[0].Version, nil
}

// Download implements Source.
func (g *GitHub) Download(ctx context.Context, version, dir string, progress func(fraction float64)) error {
	release := library.Release{
		Version:    version,
		ZipFileURL: "https://codeload.github.com/" + g.Owner + "/" + g.Repo + "/zip/" + version,
	}
	return library.NewLibrary("", g.Owner, "", g.Repo, dir).Download(ctx, http.DefaultClient, &release,
		func(phase library.UpdatePhase, fraction float64) {
			fraction /= 2
			if phase != library.UpdateDownloading {
				fraction += 0.5
			}
			progress(fraction)
		})
}
