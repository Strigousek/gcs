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
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/richardwilkes/toolbox/v3/check"
)

// history is a character whose file is always its name.
type history struct {
	c   check.Checker
	ctx context.Context
	s   *Store
	id  int64
}

func newHistory(t *testing.T) *history {
	t.Helper()
	h := &history{c: check.New(t), ctx: t.Context(), s: open(t, filepath.Join(t.TempDir(), "db"))}
	user, err := h.s.CreateFirstUser(h.ctx, "GM", "hash")
	h.c.NoError(err)
	h.id, err = h.s.AddCharacter(h.ctx, user.ID, KindCharacter, "", "0", "0", []byte("0"))
	h.c.NoError(err)
	return h
}

func (h *history) version() int64 {
	f, err := h.s.CharacterFile(h.ctx, h.id)
	h.c.NoError(err)
	return f.Version
}

func (h *history) edit(name string) {
	h.c.NoError(h.s.SaveEdit(h.ctx, h.id, h.version(), "key "+name, name, name, []byte(name)))
}

func (h *history) is(name string, canUndo, canRedo bool) {
	c, err := h.s.Character(h.ctx, h.id)
	h.c.NoError(err)
	f, err := h.s.CharacterFile(h.ctx, h.id)
	h.c.NoError(err)
	h.c.Equal(name, c.Name)
	h.c.Equal(name, c.Points)
	h.c.Equal(name, string(f.Data))
	h.c.Equal(c.Version, f.Version)
	h.c.Equal(canUndo, c.CanUndo, name)
	h.c.Equal(canRedo, c.CanRedo, name)
}

func TestHistory(t *testing.T) {
	h := newHistory(t)
	h.is("0", false, false)
	h.c.True(errors.Is(h.s.Undo(h.ctx, h.id, h.version()), ErrNotFound))
	h.is("0", false, false)
	h.edit("1")
	h.edit("2")
	h.is("2", true, false)
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.is("1", true, true)
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.is("0", false, true)
	h.c.NoError(h.s.Redo(h.ctx, h.id, h.version()))
	h.c.NoError(h.s.Redo(h.ctx, h.id, h.version()))
	h.is("2", true, false)
	h.c.True(errors.Is(h.s.Redo(h.ctx, h.id, h.version()), ErrNotFound))
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.edit("3")
	h.is("3", true, false)
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.is("1", true, true)
}

func TestStaleChangesAreRefused(t *testing.T) {
	h := newHistory(t)
	stale := h.version()
	h.edit("1")
	h.c.True(errors.Is(h.s.SaveEdit(h.ctx, h.id, stale, "", "x", "x", nil), ErrConflict))
	h.c.True(errors.Is(h.s.Undo(h.ctx, h.id, stale), ErrConflict))
	h.c.True(errors.Is(h.s.Redo(h.ctx, h.id, stale), ErrConflict))
	h.is("1", true, false)
	h.c.True(errors.Is(h.s.SaveEdit(h.ctx, 99, 1, "", "x", "x", nil), ErrNotFound))
}

func TestHistoryIsLimited(t *testing.T) {
	h := newHistory(t)
	for i := range maxRevisions + 5 {
		h.edit(fmt.Sprint(i + 1))
	}
	count := 0
	for h.s.Undo(h.ctx, h.id, h.version()) == nil {
		count++
	}
	h.c.Equal(maxRevisions, count)
	h.is("5", false, true)

	h = newHistory(t)
	large := make([]byte, maxRevisionSize*2/5)
	_, err := rand.Read(large)
	h.c.NoError(err)
	for i := range 4 {
		h.c.NoError(h.s.SaveEdit(h.ctx, h.id, h.version(), fmt.Sprint(i), fmt.Sprint(i), "", large))
	}
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.c.True(errors.Is(h.s.Undo(h.ctx, h.id, h.version()), ErrNotFound))
}

func TestDeletingDropsTheHistory(t *testing.T) {
	h := newHistory(t)
	h.edit("1")
	h.c.NoError(h.s.DeleteCharacter(h.ctx, h.id))
	var count int
	h.c.NoError(h.s.db.QueryRowContext(h.ctx, "SELECT count(*) FROM revisions").Scan(&count))
	h.c.Equal(0, count)
}

func TestOneOfConcurrentEditsWins(t *testing.T) {
	h := newHistory(t)
	version := h.version()
	var saved atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			err := h.s.SaveEdit(h.ctx, h.id, version, "", fmt.Sprint(i), "", []byte("x"))
			if err == nil {
				saved.Add(1)
			} else {
				h.c.True(errors.Is(err, ErrConflict), err)
			}
		})
	}
	wg.Wait()
	h.c.Equal(int32(1), saved.Load())
}

func TestEditsAreRemembered(t *testing.T) {
	h := newHistory(t)
	has := func(key string) bool {
		found, err := h.s.HasEdit(h.ctx, h.id, key)
		h.c.NoError(err)
		return found
	}
	h.edit("a")
	h.edit("b")
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.c.True(has("key a"))
	h.c.True(has("key b"))
	h.c.False(has("key c"))
	_, err := h.s.db.ExecContext(h.ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO edits (character_id, key) SELECT ?, i FROM n`, maxEdits-2, h.id)
	h.c.NoError(err)
	h.edit("c")
	h.c.False(has("key a"))
	h.c.True(has("key b"))
}

func TestCreationIsNotRepeated(t *testing.T) {
	h := newHistory(t)
	owner := int64(1)
	add := func(key string) int64 {
		id, err := h.s.AddCharacter(h.ctx, owner, KindCharacter, key, "x", "", []byte("x"))
		h.c.NoError(err)
		return id
	}
	first := add("a")
	h.c.Equal(first, add("a"))
	h.c.NotEqual(first, add("b"))
	h.c.NotEqual(add(""), add(""))
}

// TestUpgrade opens a database of the first release.
func TestUpgrade(t *testing.T) {
	c := check.New(t)
	path := filepath.Join(t.TempDir(), "db")
	db, err := sql.Open("sqlite", path)
	c.NoError(err)
	_, err = db.ExecContext(t.Context(), migrations[0]+`
		INSERT INTO users (name, name_key, role, password_hash) VALUES ('GM', 'gm', 'gm', 'hash');
		INSERT INTO characters (owner_id, name, points, updated, data) VALUES (1, '0', '0', 1, x'30');
		PRAGMA user_version = 1`)
	c.NoError(err)
	c.NoError(db.Close())
	h := &history{c: c, ctx: t.Context(), s: open(t, path), id: 1}
	h.is("0", false, false)
	h.edit("1")
	h.c.NoError(h.s.Undo(h.ctx, h.id, h.version()))
	h.is("0", false, true)
}

func TestEditsOfSeveralAreSavedTogether(t *testing.T) {
	h := newHistory(t)
	other, err := h.s.AddCharacter(h.ctx, 1, KindLoot, "", "Loot", "", []byte("0"))
	h.c.NoError(err)
	one := &Edited{ID: h.id, Version: h.version(), Name: "1", Data: []byte("1")}
	stale := &Edited{ID: other, Version: 9, Name: "1", Data: []byte("1")}
	h.c.True(errors.Is(h.s.SaveEdits(h.ctx, "key", one, stale), ErrConflict))
	file, err := h.s.CharacterFile(h.ctx, h.id)
	h.c.NoError(err)
	h.c.Equal("0", string(file.Data))
	stale.Version = 1
	h.c.NoError(h.s.SaveEdits(h.ctx, "key", one, stale))
	file, err = h.s.CharacterFile(h.ctx, other)
	h.c.NoError(err)
	h.c.Equal("1", string(file.Data))
}

func TestLootIsListedApart(t *testing.T) {
	h := newHistory(t)
	id, err := h.s.AddCharacter(h.ctx, 1, KindLoot, "", "Loot", "", []byte("0"))
	h.c.NoError(err)
	list, err := h.s.Characters(h.ctx, 0)
	h.c.NoError(err)
	h.c.Equal(1, len(list))
	h.c.Equal(h.id, list[0].ID)
	list, err = h.s.Loot(h.ctx, true)
	h.c.NoError(err)
	h.c.Equal(0, len(list))
	h.c.NoError(h.s.SetShared(h.ctx, id, true))
	h.c.True(errors.Is(h.s.SetShared(h.ctx, h.id, true), ErrNotFound)) // Not loot
	list, err = h.s.Loot(h.ctx, true)
	h.c.NoError(err)
	h.c.Equal(1, len(list))
}
