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
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	pseudorand "math/rand/v2"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/jio"
)

var (
	// ErrInvalid is returned for data that is not a character sheet this version of GCS can load.
	ErrInvalid = errors.New("invalid character file")
	// ErrTooCostly is returned for a character sheet that takes too much time or memory to calculate.
	ErrTooCostly = errors.New("character file takes too long or too much memory to calculate")
)

// parse reads and recalculates the character file in data. It must only run in a worker process, on one goroutine: the
// model's global settings are meant for a single thread, and the scripts in the file can hang or crash the process.
func parse(data []byte) (*gurps.Entity, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	header, err := jio.ReadHeader(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err = jio.CheckHeader(header, gurps.CharacterDataKind, jio.MinimumDataVersion); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	// Items in files of older versions get new IDs. They must be the same each time, for an edit to find its item.
	random := rand.Reader
	rand.Reader = pseudorand.NewChaCha8(sha256.Sum256(data))
	defer func() { rand.Reader = random }()
	var entity gurps.Entity
	entity.DiscardCaches()
	if err = jio.Unmarshal(data, &entity); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return &entity, nil
}
