// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"io"
)

// How much history is kept for each character. The oldest goes first.
const (
	maxRevisions    = 200
	maxRevisionSize = 50 << 20
	maxEdits        = 1000 // How many edits are recognized when they are repeated
)

// The revisions table holds every state of a character other than the current one, which is at the character's position:
// those at lower positions can be undone to, those at higher ones redone to.

// SaveEdit stores the character's file after an edit of the given version, and keeps the file it replaces for Undo. It
// returns ErrConflict if there is a later version. The key identifies the edit to HasEdit.
func (s *Store) SaveEdit(ctx context.Context, id, version int64, key, name, points string, data []byte) error {
	return s.SaveEdits(ctx, key, &Edited{ID: id, Version: version, Name: name, Points: points, Data: data})
}

// Edited is a character after an edit of the given version.
type Edited struct {
	Name    string
	Points  string
	Data    []byte
	ID      int64
	Version int64
}

// SaveEdits is SaveEdit for an edit of several characters, which it either saves all of or none.
func (s *Store) SaveEdits(ctx context.Context, key string, edited ...*Edited) error {
	return s.update(ctx, func(tx *sql.Tx) error {
		for _, one := range edited {
			if err := s.saveEdit(ctx, tx, key, one); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) saveEdit(ctx context.Context, tx *sql.Tx, key string, edited *Edited) error {
	id := edited.ID
	position, err := s.archive(ctx, tx, id, edited.Version)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM revisions WHERE character_id = ? AND position > ?", id,
		position); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE characters SET name = ?, points = ?, data = ?, updated = ?,
			version = version + 1, position = position + 1 WHERE id = ?`, edited.Name, edited.Points, edited.Data, s.now().UnixMilli(),
		id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO edits (character_id, key) VALUES (?, ?)", id, key); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM edits WHERE character_id = ?1 AND id <= (
			SELECT id FROM edits WHERE character_id = ?1 ORDER BY id DESC LIMIT 1 OFFSET ?2)`, id,
		maxEdits); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM revisions WHERE character_id = ?1 AND position <= (
			SELECT max(position) FROM (
				SELECT position, row_number() OVER newest AS count, sum(length(data)) OVER newest AS size
				FROM revisions WHERE character_id = ?1 WINDOW newest AS (ORDER BY position DESC)
			) WHERE count > ?2 OR size > ?3)`, id, maxRevisions, maxRevisionSize)
	return err
}

// HasEdit returns whether the edit with the key was saved, even if it has been undone since.
func (s *Store) HasEdit(ctx context.Context, id int64, key string) (bool, error) {
	var has bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM edits WHERE character_id = ? AND key = ?)", id, key).
		Scan(&has)
	return has, err
}

// Undo brings back the character as it was before its last edit. It returns ErrConflict unless the character is at the
// given version, and ErrNotFound if there is nothing to undo.
func (s *Store) Undo(ctx context.Context, id, version int64) error {
	return s.travel(ctx, id, version, -1)
}

// Redo reverses the last Undo. It fails as Undo does.
func (s *Store) Redo(ctx context.Context, id, version int64) error {
	return s.travel(ctx, id, version, 1)
}

func (s *Store) travel(ctx context.Context, id, version, step int64) error {
	return s.update(ctx, func(tx *sql.Tx) error {
		position, err := s.archive(ctx, tx, id, version)
		if err != nil {
			return err
		}
		position += step
		var name, points string
		var data []byte
		if err = tx.QueryRowContext(ctx, `DELETE FROM revisions WHERE character_id = ? AND position = ?
			RETURNING name, points, data`, id, position).Scan(&name, &points, &data); err != nil {
			return notFound(err)
		}
		if data, err = decompress(data); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE characters SET name = ?, points = ?, data = ?, updated = ?,
			version = version + 1, position = ? WHERE id = ?`, name, points, data, s.now().UnixMilli(), position, id)
		return err
	})
}

// archive copies the character's current state to the revisions and returns its position.
func (s *Store) archive(ctx context.Context, tx *sql.Tx, id, version int64) (position int64, err error) {
	var current int64
	var name, points string
	var data []byte
	if err = tx.QueryRowContext(ctx, "SELECT version, position, name, points, data FROM characters WHERE id = ?", id).
		Scan(&current, &position, &name, &points, &data); err != nil {
		return 0, notFound(err)
	}
	if current != version {
		return 0, ErrConflict
	}
	if data, err = compress(data); err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO revisions (character_id, position, name, points, data)
		VALUES (?, ?, ?, ?, ?)`, id, position, name, points, data)
	return position, err
}

func compress(data []byte) ([]byte, error) {
	var buffer bytes.Buffer
	w, err := gzip.NewWriterLevel(&buffer, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err = w.Write(data); err != nil {
		return nil, err
	}
	err = w.Close()
	return buffer.Bytes(), err
}

func decompress(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	data, err = io.ReadAll(r)
	return data, errors.Join(err, r.Close())
}
