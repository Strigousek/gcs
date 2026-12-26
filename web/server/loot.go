// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package server

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/gcs/v5/web/store"
)

// visible returns the character or loot the request names for reading, which all players can do with shared loot.
func (s *Server) visible(r *http.Request, user *store.User) (*store.Character, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return s.reachable(r, user, id)
}

// reachable returns the character or loot with the ID if the user may see it, and thereby transfer equipment from and
// to it.
func (s *Server) reachable(r *http.Request, user *store.User, id int64) (*store.Character, error) {
	c, err := s.store.Character(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if !owns(user, c) && !c.Shared {
		return nil, store.ErrNotFound
	}
	return c, nil
}

func (s *Server) listLoot(w http.ResponseWriter, r *http.Request, user *store.User) error {
	list, err := s.store.Loot(r.Context(), user.Role != store.RoleGM)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) newLoot(w http.ResponseWriter, r *http.Request, user *store.User) error {
	if user.Role != store.RoleGM {
		return fail(http.StatusForbidden, codeForbidden)
	}
	var body struct{ Key, Name string }
	if err := readJSON(w, r, maxJSONSize, &body); err != nil {
		return err
	}
	name := strings.TrimSpace(body.Name)
	switch {
	case !validKey(body.Key):
		return fail(http.StatusBadRequest, codeInvalid)
	case !validName(name):
		return fail(http.StatusBadRequest, codeBadName)
	}
	created, data, err := s.engine.New(r.Context(), name, "", "0", "")
	if err != nil {
		return sheetError(r, err)
	}
	return s.storeCharacter(w, r, user, store.KindLoot, body.Key, created, data)
}

func (s *Server) importLoot(w http.ResponseWriter, r *http.Request, user *store.User) error {
	if user.Role != store.RoleGM {
		return fail(http.StatusForbidden, codeForbidden)
	}
	data, err := readFile(w, r)
	if err != nil {
		return err
	}
	loaded, data, err := s.engine.ImportLoot(r.Context(), data)
	if err != nil {
		return sheetError(r, err)
	}
	return s.storeCharacter(w, r, user, store.KindLoot, "", loaded, data)
}

func (s *Server) shareLoot(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct{ Shared bool }
	if err = readJSON(w, r, maxJSONSize, &body); err != nil {
		return err
	}
	if err = s.store.SetShared(r.Context(), id, body.Shared); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// transfer moves equipment between two characters or loot.
func (s *Server) transfer(w http.ResponseWriter, r *http.Request, user *store.User) error {
	var body struct {
		Key      string
		List     string
		ID       string
		Quantity string
		From, To int64
	}
	if err := readJSON(w, r, maxJSONSize, &body); err != nil {
		return err
	}
	if !validKey(body.Key) || body.From == body.To {
		return fail(http.StatusBadRequest, codeInvalid)
	}
	for range maxEditAttempts {
		from, err := s.reachable(r, user, body.From)
		if err != nil {
			return err
		}
		to, err := s.reachable(r, user, body.To)
		if err != nil {
			return err
		}
		var files [2]*store.File
		for i, id := range []int64{from.ID, to.ID} {
			if files[i], err = s.store.CharacterFile(r.Context(), id); err != nil {
				return err
			}
		}
		// Only looked up now, as in editCharacter.
		saved, err := s.store.HasEdit(r.Context(), from.ID, body.Key)
		if err != nil {
			return err
		}
		if saved {
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
		newFrom, newTo, err := s.engine.Transfer(r.Context(), files[0].Data, files[1].Data, &sheet.Transfer{
			List:     body.List,
			ID:       body.ID,
			Quantity: body.Quantity,
			ToLoot:   to.Kind == store.KindLoot,
		})
		if err != nil {
			return sheetError(r, err)
		}
		if max(len(newFrom), len(newTo)) > maxCharacterSize {
			return fail(http.StatusRequestEntityTooLarge, codeTooLarge)
		}
		// Neither the name nor the points change, but they must be those of the version that was read.
		if from.Version != files[0].Version || to.Version != files[1].Version {
			continue
		}
		err = s.store.SaveEdits(r.Context(), body.Key,
			&store.Edited{ID: from.ID, Version: from.Version, Name: from.Name, Points: from.Points, Data: newFrom},
			&store.Edited{ID: to.ID, Version: to.Version, Name: to.Name, Points: to.Points, Data: newTo})
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
		if !errors.Is(err, store.ErrConflict) {
			return err
		}
	}
	return store.ErrConflict
}

// readFile returns the file that is the body of the request.
func readFile(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCharacterSize))
	if err != nil {
		if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok && tooLarge != nil {
			return nil, fail(http.StatusRequestEntityTooLarge, codeTooLarge)
		}
		return nil, fail(http.StatusBadRequest, codeInvalid)
	}
	return data, nil
}
