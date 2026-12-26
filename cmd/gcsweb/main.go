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
	"github.com/richardwilkes/gcs/v5/web/server"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/gcs/v5/web/store"
	"github.com/richardwilkes/gcs/v5/web/ui"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "The `address` to listen on; use :8080 to accept other computers")
	dataDir := flag.String("data", "gcsweb-data", "The `directory` to keep the database and settings in")
	flag.Parse()
	if err := run(*addr, *dataDir); err != nil {
		slog.Error("unable to run the server", "error", err)
		os.Exit(1)
	}
}

func run(addr, dataDir string) (err error) {
	early.Configure()
	if err = os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	sheet.Init(dataDir)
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
		Handler:           server.New(st, setupCode, ui.FS()),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	slog.Info("listening", "address", listener.Addr().String())
	if !hasUsers {
		fmt.Printf("\nOpen the site and create the GM account with this setup code: %s\n\n", setupCode)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
