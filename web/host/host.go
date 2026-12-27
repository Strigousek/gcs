// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Package host puts the web version of GCS together and runs it, for each of the programs that offer it.
package host

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/richardwilkes/gcs/v5/web/library"
	"github.com/richardwilkes/gcs/v5/web/server"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/gcs/v5/web/store"
	"github.com/richardwilkes/gcs/v5/web/ui"
)

// What a character file may use up while its sheet is calculated.
const (
	sheetTimeout     = 10 * time.Second
	sheetMemoryLimit = 1 << 30
)

const (
	libraryTimeout     = 5 * time.Minute // For listing everything that is in the library
	defaultLibraryRepo = "Strigousek/gcs_master_library"
)

// Options are what can be chosen about a Host.
type Options struct {
	Addr        string
	DataDir     string
	LibraryDir  string
	LibraryRepo string
}

// AddFlags adds the command line flags that set the options. The data is kept in dataDir unless a flag says otherwise.
func (o *Options) AddFlags(flags *flag.FlagSet, dataDir string) {
	flags.StringVar(&o.Addr, "addr", "localhost:8080", "The `address` to listen on; use :8080 to accept other computers")
	flags.StringVar(&o.DataDir, "data", dataDir, "The `directory` to keep the database and settings in")
	flags.StringVar(&o.LibraryDir, "library", "",
		"The `directory` of a GCS library to use as it is, instead of downloading one")
	flags.StringVar(&o.LibraryRepo, "library-repo", defaultLibraryRepo,
		"The GitHub repository, as `owner/name`, to download the library from")
}

// Host is a running server and what it needs.
type Host struct {
	// URL is where this computer finds the site.
	URL string
	// SetupCode is what creating the GM account asks for. It is empty once there is an account.
	SetupCode string
	store     *store.Store
	engine    *sheet.Engine
	server    *http.Server
	failed    chan error
}

// Start starts the server, which runs until the context ends. Call Wait to know when it has.
func Start(ctx context.Context, options *Options) (h *Host, err error) {
	var source library.Source
	libraryDir := options.LibraryDir
	if libraryDir == "" {
		libraryDir = filepath.Join(options.DataDir, "library")
		if source, err = library.ParseGitHub(options.LibraryRepo); err != nil {
			return nil, err
		}
	} else if _, err = os.Stat(libraryDir); err != nil {
		return nil, err
	}
	// First, so that a second server started by mistake does not touch the data of the one that runs.
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", options.Addr)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, listener.Close())
		}
	}()
	if err = os.MkdirAll(options.DataDir, 0o700); err != nil {
		return nil, err
	}
	st, err := store.Open(filepath.Join(options.DataDir, "gcsweb.db"))
	if err != nil {
		return nil, err
	}
	hasUsers, err := st.HasUsers(ctx)
	if err != nil {
		return nil, errors.Join(err, st.Close())
	}
	engine := sheet.NewEngine(options.DataDir, libraryDir, sheetTimeout, sheetMemoryLimit)
	lib := library.New(libraryDir, source, func(ctx context.Context) ([]*sheet.LibraryItem, error) {
		reader := sheet.NewEngine(options.DataDir, libraryDir, libraryTimeout, sheetMemoryLimit)
		defer reader.Close()
		return reader.Library(ctx)
	})
	setupCode := rand.Text()
	h = &Host{
		URL:    localURL(listener.Addr()),
		store:  st,
		engine: engine,
		server: &http.Server{
			Handler:           server.New(ctx, st, engine, lib, setupCode, ui.FS()),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       2 * time.Minute,
			IdleTimeout:       2 * time.Minute,
		},
		failed: make(chan error, 1),
	}
	if !hasUsers {
		h.SetupCode = setupCode
	}
	slog.Info("listening", "address", listener.Addr().String())
	go lib.Open(ctx)
	go func() { h.failed <- h.server.Serve(listener) }()
	return h, nil
}

// Wait returns once the context given to Start has ended and the server has stopped, or when the server fails.
func (h *Host) Wait(ctx context.Context) (err error) {
	defer func() { err = errors.Join(err, h.store.Close()) }()
	defer h.engine.Close()
	select {
	case err = <-h.failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return h.server.Shutdown(shutdownCtx)
}

// localURL returns the URL of a server listening on addr, as seen from this computer.
func localURL(addr net.Addr) string {
	host := "localhost"
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return "http://" + addr.String()
	}
	if !tcp.IP.IsLoopback() && !tcp.IP.IsUnspecified() {
		host = tcp.IP.String()
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(tcp.Port))
}
