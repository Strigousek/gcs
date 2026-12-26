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
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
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
	if !owns(user, c) {
		return nil, store.ErrNotFound
	}
	return c, nil
}

// owns returns whether the user may do anything with the character.
func owns(user *store.User, c *store.Character) bool {
	return c.OwnerID == user.ID || user.Role == store.RoleGM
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
	data, err := readFile(w, r)
	if err != nil {
		return err
	}
	loaded, err := s.engine.Load(r.Context(), data)
	if err != nil {
		return sheetError(r, err)
	}
	return s.storeCharacter(w, r, user, store.KindCharacter, "", loaded, data)
}

func (s *Server) newCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	var body struct{ Key, Name, Points, Reason string }
	if err := readJSON(w, r, maxJSONSize, &body); err != nil {
		return err
	}
	if !validKey(body.Key) {
		return fail(http.StatusBadRequest, codeInvalid)
	}
	name := strings.TrimSpace(body.Name)
	if !validName(name) {
		return fail(http.StatusBadRequest, codeBadName)
	}
	created, data, err := s.engine.New(r.Context(), name, user.Name, body.Points, body.Reason)
	if err != nil {
		return sheetError(r, err)
	}
	return s.storeCharacter(w, r, user, store.KindCharacter, body.Key, created, data)
}

// validKey returns whether the key can identify a request, so that the client can repeat it if it gets no response.
func validKey(key string) bool {
	return key != "" && len(key) <= maxKeyLength
}

func (s *Server) storeCharacter(w http.ResponseWriter, r *http.Request, user *store.User, kind store.Kind, key string,
	sh *sheet.Sheet, data []byte,
) error {
	id, err := s.store.AddCharacter(r.Context(), user.ID, kind, key, sh.Profile.Name, sh.Points.Total, data)
	if err != nil {
		return err
	}
	c, err := s.store.Character(r.Context(), id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, c)
}

func sheetError(r *http.Request, err error) error {
	if rejected, ok := errors.AsType[*sheet.EditError](err); ok {
		return &apiError{status: http.StatusUnprocessableEntity, code: rejected.Code, field: rejected.Field}
	}
	reason, _, _ := strings.Cut(err.Error(), "\n") // The rest is a stack trace
	slog.Info("unable to calculate character file", "path", r.URL.Path, "error", reason)
	switch {
	case errors.Is(err, sheet.ErrInvalid):
		return fail(http.StatusUnprocessableEntity, "invalid_file")
	case errors.Is(err, sheet.ErrTooCostly):
		return fail(http.StatusUnprocessableEntity, "file_too_costly")
	default:
		return err
	}
}

func (s *Server) getCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	c, err := s.visible(r, user)
	if err != nil {
		return err
	}
	if r.FormValue("known") == strconv.FormatInt(c.Version, 10) {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	return s.writeCharacter(w, r, c.ID)
}

// writeCharacter responds with the character as it is stored.
func (s *Server) writeCharacter(w http.ResponseWriter, r *http.Request, id int64) error {
	file, err := s.store.CharacterFile(r.Context(), id)
	if err != nil {
		return err
	}
	loaded, err := s.engine.Load(r.Context(), file.Data)
	if err != nil {
		return sheetError(r, err)
	}
	return s.writeSheet(w, r, id, file.Version, loaded)
}

func (s *Server) writeSheet(w http.ResponseWriter, r *http.Request, id, version int64, sh *sheet.Sheet) error {
	c, err := s.store.Character(r.Context(), id)
	if err != nil {
		return err
	}
	// The character may have changed since. The version must be that of the sheet for the client to notice.
	c.Version = version
	return writeJSON(w, http.StatusOK, map[string]any{"character": c, "sheet": sh})
}

func (s *Server) editCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	c, err := s.character(r, user)
	if err != nil {
		return err
	}
	var body struct {
		Key  string
		Edit json.RawMessage
	}
	if err = readJSON(w, r, maxEditSize, &body); err != nil {
		return err
	}
	if !validKey(body.Key) {
		return fail(http.StatusBadRequest, codeInvalid)
	}
	for range maxEditAttempts {
		var file *store.File
		if file, err = s.store.CharacterFile(r.Context(), c.ID); err != nil {
			return err
		}
		// Only looked up now, as an edit saved since the file was read makes SaveEdit fail.
		var saved bool
		if saved, err = s.store.HasEdit(r.Context(), c.ID, body.Key); err != nil {
			return err
		}
		if saved {
			break
		}
		edited, data, editErr := s.engine.Edit(r.Context(), file.Data, body.Edit)
		if editErr != nil {
			return sheetError(r, editErr)
		}
		if data == nil {
			return s.writeSheet(w, r, c.ID, file.Version, edited)
		}
		if len(data) > maxCharacterSize {
			return fail(http.StatusRequestEntityTooLarge, codeTooLarge)
		}
		err = s.store.SaveEdit(r.Context(), c.ID, file.Version, body.Key, edited.Profile.Name, edited.Points.Total, data)
		if err == nil {
			return s.writeSheet(w, r, c.ID, file.Version+1, edited)
		}
		if !errors.Is(err, store.ErrConflict) {
			return err
		}
	}
	if err != nil {
		return err
	}
	return s.writeCharacter(w, r, c.ID)
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request, user *store.User) error {
	return s.travel(w, r, user, s.store.Undo)
}

func (s *Server) redo(w http.ResponseWriter, r *http.Request, user *store.User) error {
	return s.travel(w, r, user, s.store.Redo)
}

func (s *Server) travel(w http.ResponseWriter, r *http.Request, user *store.User,
	to func(ctx context.Context, id, version int64) error,
) error {
	c, err := s.character(r, user)
	if err != nil {
		return err
	}
	var body struct{ Version int64 }
	if err = readJSON(w, r, maxJSONSize, &body); err != nil {
		return err
	}
	if err = to(r.Context(), c.ID, body.Version); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			err = store.ErrConflict // The client only offers what there was when it last loaded the character
		}
		return err
	}
	return s.writeCharacter(w, r, c.ID)
}

func (s *Server) downloadCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	c, err := s.visible(r, user)
	if err != nil {
		return err
	}
	file, err := s.store.CharacterFile(r.Context(), c.ID)
	if err != nil {
		return err
	}
	if c.Kind == store.KindLoot {
		data, lootErr := s.engine.ExportLoot(r.Context(), file.Data)
		if lootErr != nil {
			return sheetError(r, lootErr)
		}
		writeFile(w, fileName(c.Name)+".loot", data)
		return nil
	}
	writeFile(w, fileName(c.Name)+".gcs", file.Data)
	return nil
}

// writeFile responds with a file to download.
func writeFile(w http.ResponseWriter, name string, data []byte) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	if _, err := w.Write(data); err != nil { //nolint:gosec // It is only ever downloaded
		slog.Debug("unable to write file", "error", err)
	}
}

func (s *Server) listExportTemplates(w http.ResponseWriter, _ *http.Request, _ *store.User) error {
	names, err := s.engine.ExportTemplates()
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, names)
}

func (s *Server) exportCharacter(w http.ResponseWriter, r *http.Request, user *store.User) error {
	c, err := s.character(r, user)
	if err != nil {
		return err
	}
	file, err := s.store.CharacterFile(r.Context(), c.ID)
	if err != nil {
		return err
	}
	data, name, err := s.engine.Export(r.Context(), file.Data, r.FormValue("template"), fileName(c.Name))
	if err != nil {
		return sheetError(r, err)
	}
	writeFile(w, name, data)
	return nil
}

// fileName returns a name for the character's file, without an extension, that is valid on every platform.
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
	return name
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
