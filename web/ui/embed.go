// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Package ui embeds the built web client.
package ui

import (
	"embed"
	"io/fs"
)

// The placeholder in dist lets the server be built, without a client, where Node is not available.
//
//go:embed all:dist
var dist embed.FS

// FS returns the built client's files. It has no index.html if the client has not been built; see web/build.sh.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // Only possible for an invalid path
	}
	return sub
}
