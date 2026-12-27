// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package host_test

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/richardwilkes/gcs/v5/web/host"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/toolbox/v3/check"
)

func TestMain(m *testing.M) {
	sheet.RunWorkerIfRequested()
	os.Exit(m.Run())
}

func TestHost(t *testing.T) {
	c := check.New(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	options := &host.Options{Addr: "127.0.0.1:0", DataDir: filepath.Join(t.TempDir(), "data"), LibraryDir: t.TempDir()}
	h, err := host.Start(ctx, options)
	c.NoError(err)
	c.True(strings.HasPrefix(h.URL, "http://localhost:"))
	c.NotEqual("", h.SetupCode)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.URL+"/api/session", http.NoBody)
	c.NoError(err)
	resp, err := http.DefaultClient.Do(req)
	c.NoError(err)
	_, err = io.Copy(io.Discard, resp.Body)
	c.NoError(err)
	c.NoError(resp.Body.Close())

	// A second one can't have the same address and leaves the data alone.
	second := *options
	second.Addr = strings.TrimPrefix(h.URL, "http://")
	second.DataDir = filepath.Join(t.TempDir(), "data")
	_, err = host.Start(ctx, &second)
	c.HasError(err)
	c.False(exists(second.DataDir))

	stop()
	c.NoError(h.Wait(ctx))
}

func TestHostNeedsTheLibraryItIsGiven(t *testing.T) {
	c := check.New(t)
	_, err := host.Start(t.Context(), &host.Options{
		Addr: "127.0.0.1:0", DataDir: t.TempDir(), LibraryDir: filepath.Join(t.TempDir(), "missing"),
	})
	c.HasError(err)
}

func exists(path string) bool {
	found, err := filepath.Glob(path)
	return err == nil && len(found) != 0
}
