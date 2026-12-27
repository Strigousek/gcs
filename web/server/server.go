// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Package server is the HTTP server of the web version of GCS.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/richardwilkes/gcs/v5/web/library"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/gcs/v5/web/store"
)

// Error codes the client translates.
const (
	codeInternal     = "internal"
	codeInvalid      = "invalid_request"
	codeUnauthorized = "unauthorized"
	codeForbidden    = "forbidden"
	codeNotFound     = "not_found"
	codeConflict     = "conflict"
	codeTooLarge     = "file_too_large"
	codeBadName      = "bad_name"
)

const (
	maxJSONSize      = 64 << 10
	maxEditSize      = 1 << 20
	maxCharacterSize = 20 << 20
	maxKeyLength     = 64
	maxEditAttempts  = 10
)

// apiError is an error to report to the client as is.
type apiError struct {
	code   string
	field  string
	status int
}

func (e *apiError) Error() string {
	return e.code
}

func fail(status int, code string) error {
	return &apiError{status: status, code: code}
}

// Server handles all requests to the web version of GCS.
type Server struct {
	store     *store.Store
	engine    *sheet.Engine
	library   *library.Library
	ctx       context.Context //nolint:containedctx // For work that outlives the request that starts it
	setupCode string
	dummyHash string
	logins    loginLimiter
	hashing   chan struct{}
	handler   http.Handler
}

// New creates a Server. The context ends the work that goes on in the background, the setup code is what creating the
// first user requires, and ui holds the built client.
func New(ctx context.Context, st *store.Store, engine *sheet.Engine, lib *library.Library, setupCode string,
	ui fs.FS,
) *Server {
	s := &Server{
		ctx:       ctx,
		store:     st,
		engine:    engine,
		library:   lib,
		setupCode: setupCode,
		hashing:   make(chan struct{}, maxConcurrentHashes),
	}
	s.dummyHash = s.hashPassword("no user has this password")
	mux := http.NewServeMux()
	public := func(pattern string, f func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if err := f(w, r); err != nil {
				writeError(w, r, err)
			}
		})
	}
	private := func(pattern string, f func(w http.ResponseWriter, r *http.Request, user *store.User) error) {
		public(pattern, func(w http.ResponseWriter, r *http.Request) error {
			user, err := s.currentUser(r)
			if err != nil {
				return err
			}
			if user == nil {
				return fail(http.StatusUnauthorized, codeUnauthorized)
			}
			return f(w, r, user)
		})
	}
	gmOnly := func(pattern string, f func(w http.ResponseWriter, r *http.Request) error) {
		private(pattern, func(w http.ResponseWriter, r *http.Request, user *store.User) error {
			if user.Role != store.RoleGM {
				return fail(http.StatusForbidden, codeForbidden)
			}
			return f(w, r)
		})
	}
	public("GET /api/session", s.getSession)
	public("POST /api/setup", s.setup)
	public("POST /api/login", s.login)
	public("POST /api/logout", s.logout)
	private("POST /api/password", s.changePassword)
	gmOnly("GET /api/users", s.listUsers)
	gmOnly("POST /api/users", s.addUser)
	gmOnly("POST /api/users/{id}/password", s.resetPassword)
	private("GET /api/characters", s.listCharacters)
	private("POST /api/characters", s.addCharacter)
	private("POST /api/characters/new", s.newCharacter)
	private("GET /api/characters/{id}", s.getCharacter)
	private("POST /api/characters/{id}/edits", s.editCharacter)
	private("POST /api/characters/{id}/undo", s.undo)
	private("POST /api/characters/{id}/redo", s.redo)
	private("GET /api/characters/{id}/file", s.downloadCharacter)
	private("DELETE /api/characters/{id}", s.deleteCharacter)
	private("POST /api/characters/{id}/parts", s.getParts)
	private("POST /api/characters/{id}/template", s.getTemplate)
	private("POST /api/characters/{id}/details", s.getDetails)
	private("POST /api/characters/{id}/calculate", s.calculate)
	private("GET /api/characters/{id}/export", s.exportCharacter)
	private("GET /api/loot", s.listLoot)
	private("POST /api/loot", s.importLoot)
	private("POST /api/loot/new", s.newLoot)
	gmOnly("POST /api/loot/{id}/shared", s.shareLoot)
	private("POST /api/transfers", s.transfer)
	private("GET /api/export-templates", s.listExportTemplates)
	private("GET /api/library", s.getLibrary)
	private("GET /api/library/items", s.searchLibrary)
	gmOnly("POST /api/library/update", s.updateLibrary)
	public("/api/", func(http.ResponseWriter, *http.Request) error {
		return fail(http.StatusNotFound, codeNotFound)
	})
	mux.Handle("/", staticHandler(ui))
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, fail(http.StatusForbidden, codeForbidden))
	}))
	s.handler = securityHeaders(protection.Handler(mux))
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; "+
			"base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, limit int64, into any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(into); err != nil {
		return fail(http.StatusBadRequest, codeInvalid)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err = w.Write(data); err != nil {
		slog.Debug("unable to write response", "error", err)
	}
	return nil
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var api *apiError
	if !errors.As(err, &api) {
		switch {
		case errors.Is(err, store.ErrNotFound):
			api = &apiError{status: http.StatusNotFound, code: codeNotFound}
		case errors.Is(err, store.ErrConflict):
			api = &apiError{status: http.StatusConflict, code: codeConflict}
		default:
			slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
			api = &apiError{status: http.StatusInternalServerError, code: codeInternal}
		}
	}
	body := map[string]string{"error": api.code}
	if api.field != "" {
		body["field"] = api.field
	}
	if err = writeJSON(w, api.status, body); err != nil {
		slog.Error("unable to write error", "error", err)
	}
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}
