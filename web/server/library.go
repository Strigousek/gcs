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
	"encoding/json"
	"io"
	"net/http"

	"github.com/richardwilkes/gcs/v5/web/store"
)

const maxLibraryResults = 60

func (s *Server) getLibrary(w http.ResponseWriter, _ *http.Request, _ *store.User) error {
	return writeJSON(w, http.StatusOK, s.library.Status())
}

func (s *Server) updateLibrary(w http.ResponseWriter, _ *http.Request) error {
	// It goes on after the request, for as long as the server runs.
	go s.library.Update(s.ctx)
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (s *Server) searchLibrary(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	items, total := s.library.Search(r.FormValue("list"), r.FormValue("book"), r.FormValue("q"), maxLibraryResults)
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// getParts responds with what there is to decide before a library item can be put on the character.
func (s *Server) getParts(w http.ResponseWriter, r *http.Request, user *store.User) error {
	return s.preview(w, r, user, func(file, body []byte) (any, error) { return s.engine.Parts(r.Context(), file, body) })
}

// getTemplate responds with what applying a template would do to the character.
func (s *Server) getTemplate(w http.ResponseWriter, r *http.Request, user *store.User) error {
	return s.preview(w, r, user, func(file, body []byte) (any, error) { return s.engine.Template(r.Context(), file, body) })
}

// getDetails responds with the parts of an item that have forms of their own.
func (s *Server) getDetails(w http.ResponseWriter, r *http.Request, user *store.User) error {
	return s.preview(w, r, user, func(file, body []byte) (any, error) { return s.engine.Details(r.Context(), file, body) })
}

// calculate responds with what a calculator comes to for the character.
func (s *Server) calculate(w http.ResponseWriter, r *http.Request, user *store.User) error {
	return s.preview(w, r, user, func(file, body []byte) (any, error) { return s.engine.Calculate(r.Context(), file, body) })
}

// preview responds with what the function makes of the character file and the body of the request, which is an edit.
func (s *Server) preview(w http.ResponseWriter, r *http.Request, user *store.User,
	view func(file, body []byte) (any, error),
) error {
	c, err := s.character(r, user)
	if err != nil {
		return err
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEditSize))
	if err != nil || !json.Valid(body) {
		return fail(http.StatusBadRequest, codeInvalid)
	}
	file, err := s.store.CharacterFile(r.Context(), c.ID)
	if err != nil {
		return err
	}
	result, err := view(file.Data, body)
	if err != nil {
		return sheetError(r, err)
	}
	return writeJSON(w, http.StatusOK, result)
}
