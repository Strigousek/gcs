// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Command gcsweb serves the web version of GCS.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/richardwilkes/gcs/v5/early"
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

func main() {
	early.Configure()
	sheet.RunWorkerIfRequested()
	addr := flag.String("addr", "localhost:8080", "The `address` to listen on; use :8080 to accept other computers")
	dataDir := flag.String("data", "gcsweb-data", "The `directory` to keep the database and settings in")
	libraryDir := flag.String("library", "",
		"The `directory` of a GCS library to use as it is, instead of downloading one")
	libraryRepo := flag.String("library-repo", defaultLibraryRepo,
		"The GitHub repository, as `owner/name`, to download the library from")
	flag.Parse()
	if err := run(*addr, *dataDir, *libraryDir, *libraryRepo); err != nil {
		slog.Error("unable to run the server", "error", err)
		os.Exit(1)
	}
}

func run(addr, dataDir, libraryDir, libraryRepo string) (err error) {
	var source library.Source
	if libraryDir == "" {
		libraryDir = filepath.Join(dataDir, "library")
		if source, err = library.ParseGitHub(libraryRepo); err != nil {
			return err
		}
	} else if _, err = os.Stat(libraryDir); err != nil {
		return err
	}
	if err = os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	engine := sheet.NewEngine(dataDir, libraryDir, sheetTimeout, sheetMemoryLimit)
	lib := library.New(libraryDir, source, func(ctx context.Context) ([]*sheet.LibraryItem, error) {
		reader := sheet.NewEngine(dataDir, libraryDir, libraryTimeout, sheetMemoryLimit)
		defer reader.Close()
		return reader.Library(ctx)
	})
	st, err := store.Open(filepath.Join(dataDir, "gcsweb.db"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	setupCode := rand.Text()
	hasUsers, err := st.HasUsers(ctx)
	if err != nil {
		return err
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           server.New(ctx, st, engine, lib, setupCode, ui.FS()),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	slog.Info("listening", "address", listener.Addr().String())
	if !hasUsers {
		fmt.Printf("\nOpen the site and create the GM account with this setup code: %s\n\n", setupCode)
	}
	go lib.Open(ctx)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	engine.Close()
	return nil
}
