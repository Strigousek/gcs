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
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/richardwilkes/toolbox/v3/check"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err = s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestCharacterSurvivesReopening(t *testing.T) {
	c := check.New(t)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "a b?#%.db")
	s, err := Open(path)
	c.NoError(err)
	user, err := s.CreateFirstUser(ctx, "Jana", "h")
	c.NoError(err)
	data := []byte("\xef\xbb\xbf{ \"x\" : 1 }\r\n\x00")
	id, err := s.AddCharacter(ctx, user.ID, KindCharacter, "", "Řehoř", "150", data)
	c.NoError(err)
	c.NoError(s.Close())
	s = open(t, path)
	got, err := s.CharacterFile(ctx, id)
	c.NoError(err)
	c.Equal(data, got.Data)
	one, err := s.Character(ctx, id)
	c.NoError(err)
	c.Equal("Řehoř", one.Name)
	c.Equal("Jana", one.OwnerName)
	c.NoError(s.DeleteCharacter(ctx, id))
	c.True(errors.Is(s.DeleteCharacter(ctx, id), ErrNotFound))
	_, err = s.CharacterFile(ctx, id)
	c.True(errors.Is(err, ErrNotFound))
}

func TestCharactersByOwner(t *testing.T) {
	c := check.New(t)
	ctx := t.Context()
	s := open(t, filepath.Join(t.TempDir(), "db"))
	gm, err := s.CreateFirstUser(ctx, "GM", "h")
	c.NoError(err)
	player, err := s.CreateUser(ctx, "Petr", "h", RolePlayer)
	c.NoError(err)
	for _, owner := range []int64{gm.ID, player.ID, player.ID} {
		_, err = s.AddCharacter(ctx, owner, KindCharacter, "", "x", "0", []byte("x"))
		c.NoError(err)
	}
	for owner, want := range map[int64]int{0: 3, gm.ID: 1, player.ID: 2, 99: 0} {
		list, listErr := s.Characters(ctx, owner)
		c.NoError(listErr)
		c.Equal(want, len(list))
	}
}

func TestUserNamesIgnoreCase(t *testing.T) {
	c := check.New(t)
	ctx := t.Context()
	s := open(t, filepath.Join(t.TempDir(), "db"))
	_, err := s.CreateUser(ctx, " Žofie ", "h", RolePlayer)
	c.NoError(err)
	_, err = s.CreateUser(ctx, "žOFIE", "h", RolePlayer)
	c.True(errors.Is(err, ErrExists))
	user, hash, err := s.UserByName(ctx, "ŽOFIE")
	c.NoError(err)
	c.Equal("Žofie", user.Name)
	c.Equal("h", hash)
	_, _, err = s.UserByName(ctx, "nobody")
	c.True(errors.Is(err, ErrNotFound))
}

func TestOnlyOneFirstUser(t *testing.T) {
	c := check.New(t)
	ctx := t.Context()
	s := open(t, filepath.Join(t.TempDir(), "db"))
	var created atomic.Int32
	var wg sync.WaitGroup
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		wg.Go(func() {
			if _, err := s.CreateFirstUser(ctx, name, "h"); err == nil {
				created.Add(1)
			} else {
				c.True(errors.Is(err, ErrExists), err)
			}
		})
	}
	wg.Wait()
	c.Equal(int32(1), created.Load())
}

func TestSessions(t *testing.T) {
	c := check.New(t)
	ctx := t.Context()
	s := open(t, filepath.Join(t.TempDir(), "db"))
	now := time.Now()
	s.now = func() time.Time { return now }
	user, err := s.CreateFirstUser(ctx, "GM", "h")
	c.NoError(err)
	first, err := s.CreateSession(ctx, user.ID)
	c.NoError(err)
	second, err := s.CreateSession(ctx, user.ID)
	c.NoError(err)
	got, err := s.SessionUser(ctx, first)
	c.NoError(err)
	c.Equal(user, got)
	c.NoError(s.SetPassword(ctx, user.ID, "h2", second))
	_, err = s.SessionUser(ctx, first)
	c.True(errors.Is(err, ErrNotFound))
	_, err = s.SessionUser(ctx, second)
	c.NoError(err)
	now = now.Add(SessionDuration)
	_, err = s.SessionUser(ctx, second)
	c.True(errors.Is(err, ErrNotFound))
	c.True(errors.Is(s.SetPassword(ctx, 99, "h", ""), ErrNotFound))
}
