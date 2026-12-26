// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Package sheet turns the bytes of a GCS character file into the recalculated sheet the web client shows.
package sheet

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/jio"
)

// ErrInvalid is returned for data that is not a character sheet this version of GCS can load.
var ErrInvalid = errors.New("invalid character file")

// engineLock serializes all use of the model, whose global settings are only meant for a single thread.
var engineLock sync.Mutex

// Init loads the global GCS settings, which live in dataDir. Call it once, before anything else in this package.
func Init(dataDir string) {
	engineLock.Lock()
	defer engineLock.Unlock()
	gurps.SettingsPath = filepath.Join(dataDir, "gcs_prefs.json")
	gurps.GlobalSettings()
}

// Load recalculates the character file in data and returns its sheet. Any failure to do so wraps ErrInvalid.
func Load(data []byte) (sheet *Sheet, err error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	header, err := jio.ReadHeader(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err = jio.CheckHeader(header, gurps.CharacterDataKind, jio.MinimumDataVersion); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	engineLock.Lock()
	defer engineLock.Unlock()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic while loading a character", "panic", r)
			sheet = nil
			err = fmt.Errorf("%w: %v", ErrInvalid, r)
		}
	}()
	var entity gurps.Entity
	entity.DiscardCaches()
	if err = jio.Unmarshal(data, &entity); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return build(&entity), nil
}
