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
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"unicode"

	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/gcs/v5/web/store"
)

// character returns the character the request names. One the user may not see is reported as not existing.
func (s *Server) character(r *http.Request, user *store.User) (*store.Character, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	c, err := s.store.Character(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if c.OwnerID != user.ID && user.Role != store.RoleGM {
		return nil, store.ErrNotFound
	}
	return c, nil
}

func (s *Server) listCharacters(w http.ResponseWriter, r *http.Request, user *store.User) error {
	owner := user.ID
	if user.Role == store.RoleGM {
		owner = 0
	}
	list, err := s.store.Characters(r.Context(), owner)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) addCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCharacterSize))
	if err != nil {
		if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok && tooLarge != nil {
			return fail(http.StatusRequestEntityTooLarge, "file_too_large")
		}
		return fail(http.StatusBadRequest, codeInvalid)
	}
	loaded, err := s.loadSheet(r, data)
	if err != nil {
		return err
	}
	id, err := s.store.AddCharacter(r.Context(), user.ID, loaded.Profile.Name, loaded.Points.Total, data)
	if err != nil {
		return err
	}
	c, err := s.store.Character(r.Context(), id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, c)
}

func (s *Server) loadSheet(r *http.Request, data []byte) (*sheet.Sheet, error) {
	loaded, err := s.engine.Load(r.Context(), data)
	if err == nil {
		return loaded, nil
	}
	reason, _, _ := strings.Cut(err.Error(), "\n") // The rest is a stack trace
	slog.Info("unable to load character file", "path", r.URL.Path, "error", reason)
	switch {
	case errors.Is(err, sheet.ErrInvalid):
		return nil, fail(http.StatusUnprocessableEntity, "invalid_file")
	case errors.Is(err, sheet.ErrTooCostly):
		return nil, fail(http.StatusUnprocessableEntity, "file_too_costly")
	default:
		return nil, err
	}
}

func (s *Server) getCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	c, err := s.character(r, user)
	if err != nil {
		return err
	}
	data, err := s.store.CharacterData(r.Context(), c.ID)
	if err != nil {
		return err
	}
	loaded, err := s.loadSheet(r, data)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"character": c, "sheet": loaded})
}

func (s *Server) downloadCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	c, err := s.character(r, user)
	if err != nil {
		return err
	}
	data, err := s.store.CharacterData(r.Context(), c.ID)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": fileName(c.Name),
	}))
	if _, err = w.Write(data); err != nil {
		slog.Debug("unable to write file", "error", err)
	}
	return nil
}

// fileName returns a name for the character's file that is valid on every platform.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.ToValidUTF8(name, "_"))
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "character"
	}
	if runes := []rune(name); len(runes) > 100 {
		name = string(runes[:100])
	}
	return name + ".gcs"
}

func (s *Server) deleteCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	c, err := s.character(r, user)
	if err != nil {
		return err
	}
	if err = s.store.DeleteCharacter(r.Context(), c.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
