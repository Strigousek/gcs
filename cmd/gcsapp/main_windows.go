// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Command gcsapp is the web version of GCS as a Windows application: it runs the server and shows the site in a window
// of its own, drawn by the WebView2 that comes with Windows. Closing the window can leave the server running for the
// players, with an icon next to the clock.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/richardwilkes/gcs/v5/early"
	"github.com/richardwilkes/gcs/v5/web/host"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch amd64,arm64

const (
	textTitle   = "GCS"
	textOpen    = "Otevřít GCS"
	textQuit    = "Ukončit"
	textClosing = "Chceš GCS úplně ukončit?\n\n" +
		"Ano: aplikace se ukončí a hráči se odpojí.\n" +
		"Ne: okno se zavře a GCS poběží dál. Najdeš ho u hodin."
	textStartFailed = "GCS se nepodařilo spustit."
	textAddrInUse   = "Adresu %s už používá jiný program. Nejspíš běží gcsweb.exe, tak ho nejdřív ukonči."
	textStopped     = "Server GCS se zastavil, takže se aplikace ukončí."
	textWindow      = "Okno aplikace se nepodařilo zobrazit."
	textDetails     = "Podrobnosti:"
	textNoWebView   = "Chybí Microsoft Edge WebView2 Runtime, který GCS potřebuje k zobrazení okna.\n\n" +
		"Chceš otevřít stránku, kde se dá stáhnout?"
)

const webViewDownloadURL = "https://developer.microsoft.com/microsoft-edge/webview2/"

func main() {
	early.Configure()
	sheet.RunWorkerIfRequested()
	// Windows belong to the thread that creates them.
	runtime.LockOSThread()
	var options host.Options
	options.AddFlags(flag.CommandLine, defaultDataDir())
	flag.Parse()
	if !isFirstInstance() {
		showFirstInstance()
		return
	}
	if err := run(&options); err != nil {
		slog.Error("unable to run the application", "error", err)
		showError(startFailure(&options, err), err)
		os.Exit(1)
	}
}

// defaultDataDir returns the directory gcsweb uses when started from where the executable is. A shortcut may start the
// application from anywhere.
func defaultDataDir() string {
	const name = "gcsweb-data"
	path, err := os.Executable()
	if err != nil {
		return name
	}
	return filepath.Join(filepath.Dir(path), name)
}

func run(options *host.Options) error {
	if err := logToFile(options.DataDir); err != nil {
		return err
	}
	version, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || version == "" {
		slog.Error("no WebView2 runtime", "error", err)
		if ask(textNoWebView, windows.MB_YESNO|windows.MB_ICONWARNING) == idYes {
			return openURL(webViewDownloadURL)
		}
		return nil
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	h, err := host.Start(ctx, options)
	if err != nil {
		return err
	}
	w, err := newWindow()
	if err != nil {
		stop()
		return errors.Join(err, h.Wait(ctx))
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		waitErr := h.Wait(ctx)
		if waitErr != nil {
			slog.Error("the server has stopped", "error", waitErr)
		}
		if ctx.Err() == nil {
			w.serverStopped(waitErr)
		}
	}()
	url := h.URL
	if h.SetupCode != "" {
		url += "/#setup=" + h.SetupCode
	}
	w.run(url, filepath.Join(options.DataDir, "window"))
	stop()
	select {
	case <-stopped:
	case <-time.After(15 * time.Second):
		slog.Error("the server did not stop in time")
	}
	return nil
}

// logToFile sends what the server would print to a file, as an application with a window has nowhere to print to.
func logToFile(dataDir string) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	file, err := os.Create(filepath.Join(dataDir, "gcs.log"))
	if err != nil {
		return err
	}
	os.Stdout = file
	os.Stderr = file // The sheet workers get this one, too
	log.SetOutput(file)
	return debug.SetCrashOutput(file, debug.CrashOptions{})
}
