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
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/richardwilkes/gcs/v5/web/store"
	"golang.org/x/crypto/argon2"
)

const (
	sessionCookie     = "gcs_session"
	minPasswordLength = 8
	maxPasswordLength = 128
	maxNameLength     = 64

	argonTime           = 2
	argonMemory         = 19 << 10 // KiB
	argonKeySize        = 32
	argonSaltSize       = 16
	maxConcurrentHashes = 4

	maxLoginFailures   = 10
	loginFailureWindow = 15 * time.Minute
)

func (s *Server) argon(password string, salt []byte) []byte {
	s.hashing <- struct{}{} // Each hash takes argonMemory, so only so many may run at once
	defer func() { <-s.hashing }()
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, 1, argonKeySize)
}

func (s *Server) hashPassword(password string) string {
	salt := make([]byte, argonSaltSize)
	rand.Read(salt) //nolint:errcheck // Never fails
	return "v1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(s.argon(password, salt))
}

func (s *Server) checkPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 3 || parts[0] != "v1" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(key, s.argon(password, salt)) == 1
}

// loginLimiter counts the failed logins for each name.
type loginLimiter struct {
	lock     sync.Mutex
	failures map[string]*loginFailures
}

type loginFailures struct {
	count int
	until time.Time
}

// begin returns whether a login for the name may be tried, counting it as failed until succeeded is called.
func (l *loginLimiter) begin(name string) bool {
	l.lock.Lock()
	defer l.lock.Unlock()
	now := time.Now()
	for key, f := range l.failures {
		if now.After(f.until) {
			delete(l.failures, key)
		}
	}
	key := limiterKey(name)
	f := l.failures[key]
	if f == nil {
		if l.failures == nil {
			l.failures = make(map[string]*loginFailures)
		}
		f = &loginFailures{until: now.Add(loginFailureWindow)}
		l.failures[key] = f
	}
	if f.count >= maxLoginFailures {
		return false
	}
	f.count++
	return true
}

func (l *loginLimiter) succeeded(name string) {
	l.lock.Lock()
	defer l.lock.Unlock()
	delete(l.failures, limiterKey(name))
}

func limiterKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

type credentials struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

func validPassword(password string) error {
	if n := utf8.RuneCountInString(password); n < minPasswordLength || n > maxPasswordLength {
		return fail(http.StatusBadRequest, "bad_password")
	}
	return nil
}

func validName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= maxNameLength
}

func (c *credentials) validate() error {
	if !validName(strings.TrimSpace(c.Name)) {
		return fail(http.StatusBadRequest, codeBadName)
	}
	return validPassword(c.Password)
}

func sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// currentUser returns the logged in user, or nil if there is none.
func (s *Server) currentUser(r *http.Request) (*store.User, error) {
	token := sessionToken(r)
	if token == "" {
		return nil, nil
	}
	user, err := s.store.SessionUser(r.Context(), token)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	return user, err
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure would keep it from working over plain HTTP
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user *store.User) error {
	token, err := s.store.CreateSession(r.Context(), user.ID)
	if err != nil {
		return err
	}
	setSessionCookie(w, r, token, int(store.SessionDuration.Seconds()))
	return writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) error {
	user, err := s.currentUser(r)
	if err != nil {
		return err
	}
	hasUsers, err := s.store.HasUsers(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"user": user, "needsSetup": !hasUsers})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := readJSON(w, r, maxJSONSize, &c); err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(c.Code)), []byte(s.setupCode)) != 1 {
		return fail(http.StatusForbidden, "bad_setup_code")
	}
	if err := c.validate(); err != nil {
		return err
	}
	user, err := s.store.CreateFirstUser(r.Context(), c.Name, s.hashPassword(c.Password))
	if errors.Is(err, store.ErrExists) {
		return fail(http.StatusConflict, "already_set_up")
	}
	if err != nil {
		return err
	}
	return s.startSession(w, r, user)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := readJSON(w, r, maxJSONSize, &c); err != nil {
		return err
	}
	if len(c.Name) > maxNameLength*utf8.UTFMax || len(c.Password) > maxPasswordLength*utf8.UTFMax {
		return fail(http.StatusUnauthorized, "bad_login")
	}
	if !s.logins.begin(c.Name) {
		return fail(http.StatusTooManyRequests, "too_many_logins")
	}
	user, hash, err := s.store.UserByName(r.Context(), c.Name)
	if errors.Is(err, store.ErrNotFound) {
		hash = s.dummyHash // Take as long as for a name that exists
	} else if err != nil {
		return err
	}
	if !s.checkPassword(hash, c.Password) || user == nil {
		return fail(http.StatusUnauthorized, "bad_login")
	}
	s.logins.succeeded(c.Name)
	return s.startSession(w, r, user)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if err := s.store.DeleteSession(r.Context(), sessionToken(r)); err != nil {
		return err
	}
	setSessionCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, user *store.User) error {
	var body struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, maxJSONSize, &body); err != nil {
		return err
	}
	if err := validPassword(body.Password); err != nil {
		return err
	}
	if !s.logins.begin(user.Name) {
		return fail(http.StatusTooManyRequests, "too_many_logins")
	}
	_, hash, err := s.store.UserByName(r.Context(), user.Name)
	if err != nil {
		return err
	}
	if !s.checkPassword(hash, body.Current) {
		return fail(http.StatusForbidden, "bad_current_password")
	}
	s.logins.succeeded(user.Name)
	if err = s.store.SetPassword(r.Context(), user.ID, s.hashPassword(body.Password), sessionToken(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) error {
	users, err := s.store.Users(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, users)
}

func (s *Server) addUser(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := readJSON(w, r, maxJSONSize, &c); err != nil {
		return err
	}
	if err := c.validate(); err != nil {
		return err
	}
	user, err := s.store.CreateUser(r.Context(), c.Name, s.hashPassword(c.Password), store.RolePlayer)
	if errors.Is(err, store.ErrExists) {
		return fail(http.StatusConflict, "name_taken")
	}
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, user)
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var c credentials
	if err = readJSON(w, r, maxJSONSize, &c); err != nil {
		return err
	}
	if err = validPassword(c.Password); err != nil {
		return err
	}
	if err = s.store.SetPassword(r.Context(), id, s.hashPassword(c.Password), sessionToken(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
