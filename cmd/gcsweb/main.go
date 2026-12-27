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
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/richardwilkes/gcs/v5/early"
	"github.com/richardwilkes/gcs/v5/web/host"
	"github.com/richardwilkes/gcs/v5/web/sheet"
)

func main() {
	early.Configure()
	sheet.RunWorkerIfRequested()
	var options host.Options
	options.AddFlags(flag.CommandLine, "gcsweb-data")
	flag.Parse()
	if err := run(&options); err != nil {
		slog.Error("unable to run the server", "error", err)
		os.Exit(1)
	}
}

func run(options *host.Options) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h, err := host.Start(ctx, options)
	if err != nil {
		return err
	}
	if h.SetupCode != "" {
		fmt.Printf("\nOpen the site and create the GM account with this setup code: %s\n\n", h.SetupCode)
	}
	return h.Wait(ctx)
}
