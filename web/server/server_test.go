// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package server_test

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/richardwilkes/gcs/v5/web/library"
	"github.com/richardwilkes/gcs/v5/web/server"
	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/gcs/v5/web/store"
	"github.com/richardwilkes/toolbox/v3/check"
)

const (
	setupCode  = "CODE"
	gmPassword = "gm password"
	password   = "player password"
)

func TestMain(m *testing.M) {
	sheet.RunWorkerIfRequested()
	os.Exit(m.Run())
}

type client struct {
	c    check.Checker
	http *http.Client
	url  string
}

type response struct {
	header http.Header
	body   string
	status int
}

func (r *response) errorCode() string {
	var body struct{ Error string }
	if json.Unmarshal([]byte(r.body), &body) != nil {
		return "not JSON: " + r.body
	}
	return body.Error
}

func (cl *client) do(method, path, body string, header ...string) *response {
	req, err := http.NewRequest(method, cl.url+path, strings.NewReader(body))
	cl.c.NoError(err)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rsp, err := cl.http.Do(req)
	cl.c.NoError(err)
	defer rsp.Body.Close() //nolint:errcheck // Only read from
	data, err := io.ReadAll(rsp.Body)
	cl.c.NoError(err)
	return &response{status: rsp.StatusCode, header: rsp.Header, body: string(data)}
}

func (cl *client) upload(data string) int64 {
	rsp := cl.do("POST", "/api/characters", data)
	cl.c.Equal(http.StatusCreated, rsp.status, rsp.body)
	var character store.Character
	cl.c.NoError(json.Unmarshal([]byte(rsp.body), &character))
	return character.ID
}

type site struct {
	c          check.Checker
	library    *library.Library
	url        string
	libraryDir string
}

func newSite(t *testing.T) *site {
	t.Helper()
	c := check.New(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	c.NoError(err)
	libraryDir := t.TempDir()
	engine := sheet.NewEngine(t.TempDir(), libraryDir, time.Minute, 0)
	lib := library.New(libraryDir, nil, engine.Library)
	ts := httptest.NewServer(server.New(t.Context(), st, engine, lib, setupCode, fstest.MapFS{
		"index.html":    {Data: []byte("<html>index</html>")},
		"assets/app.js": {Data: []byte("app")},
	}))
	t.Cleanup(func() {
		ts.Close()
		engine.Close()
		c.NoError(st.Close())
	})
	return &site{c: c, url: ts.URL, library: lib, libraryDir: libraryDir}
}

func (s *site) client() *client {
	jar, err := cookiejar.New(nil)
	s.c.NoError(err)
	return &client{c: s.c, http: &http.Client{Jar: jar}, url: s.url}
}

func credentials(name, pass string) string {
	return fmt.Sprintf(`{"code":%q,"name":%q,"password":%q}`, setupCode, name, pass)
}

func (s *site) gm() *client {
	gm := s.client()
	s.c.Equal(http.StatusOK, gm.do("POST", "/api/setup", credentials("GM", gmPassword)).status)
	return gm
}

func (s *site) player(gm *client, name string) *client {
	s.c.Equal(http.StatusCreated, gm.do("POST", "/api/users", credentials(name, password)).status)
	player := s.client()
	s.c.Equal(http.StatusOK, player.do("POST", "/api/login", credentials(name, password)).status)
	return player
}

func character(name string) string {
	return fmt.Sprintf(`{"file_type":"character","version":5,"total_points":100,"profile":{"name":%q}}`, name)
}

func TestSetup(t *testing.T) {
	s := newSite(t)
	cl := s.client()
	s.c.Equal(`{"needsSetup":true,"user":null}`, cl.do("GET", "/api/session", "").body)
	s.c.Equal("bad_setup_code", cl.do("POST", "/api/setup", `{"code":"x","name":"GM","password":"12345678"}`).errorCode())
	s.c.Equal("bad_password", cl.do("POST", "/api/setup", credentials("GM", "1234567")).errorCode())
	s.c.Equal("bad_name", cl.do("POST", "/api/setup", credentials("  ", gmPassword)).errorCode())
	s.gm()
	s.c.Equal("already_set_up", cl.do("POST", "/api/setup", credentials("Other", gmPassword)).errorCode())
	s.c.Equal(`{"needsSetup":false,"user":null}`, cl.do("GET", "/api/session", "").body)
}

func TestCharacterRoundTrip(t *testing.T) {
	s := newSite(t)
	player := s.player(s.gm(), "Jana")
	data := character("Řehoř / Zlý") + "\r\n"
	path := fmt.Sprintf("/api/characters/%d", player.upload(data))
	rsp := player.do("GET", path, "")
	s.c.Equal(http.StatusOK, rsp.status)
	var got struct {
		Character store.Character
		Sheet     sheet.Sheet
	}
	s.c.NoError(json.Unmarshal([]byte(rsp.body), &got))
	s.c.Equal("Řehoř / Zlý", got.Character.Name)
	s.c.Equal("Jana", got.Character.OwnerName)
	s.c.Equal("Řehoř / Zlý", got.Sheet.Profile.Name)
	s.c.Equal("10", got.Sheet.Primary[0].Current)
	rsp = player.do("GET", path+"/file", "")
	s.c.Equal(data, rsp.body)
	_, params, err := mime.ParseMediaType(rsp.header.Get("Content-Disposition"))
	s.c.NoError(err)
	s.c.Equal("Řehoř _ Zlý.gcs", params["filename"])
	s.c.Equal(http.StatusNoContent, player.do("DELETE", path, "").status)
	s.c.Equal(http.StatusNotFound, player.do("GET", path, "").status)
}

func TestUnnamedCharacterFileName(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	rsp := gm.do("GET", fmt.Sprintf("/api/characters/%d/file", gm.upload(character(""))), "")
	s.c.Equal("attachment; filename=character.gcs", rsp.header.Get("Content-Disposition"))
}

func TestInvalidUploadsStoreNothing(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	s.c.Equal("invalid_file", gm.do("POST", "/api/characters", "hello").errorCode())
	s.c.Equal("invalid_file", gm.do("POST", "/api/characters", `{"file_type":"template","version":5}`).errorCode())
	rsp := gm.do("POST", "/api/characters", strings.Repeat(" ", 20<<20+1))
	s.c.Equal(http.StatusRequestEntityTooLarge, rsp.status)
	s.c.Equal("file_too_large", rsp.errorCode())
	s.c.Equal("[]", gm.do("GET", "/api/characters", "").body)
}

func TestPermissions(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	owner := s.player(gm, "Owner")
	other := s.player(gm, "Other")
	anonymous := s.client()
	path := fmt.Sprintf("/api/characters/%d", owner.upload(character("Mine")))
	for _, one := range []struct{ method, path string }{
		{"GET", path},
		{"GET", path + "/file"},
		{"POST", path + "/edits"},
		{"POST", path + "/undo"},
		{"POST", path + "/redo"},
		{"DELETE", path},
	} {
		s.c.Equal(http.StatusNotFound, other.do(one.method, one.path, "").status, one)
		s.c.Equal(http.StatusUnauthorized, anonymous.do(one.method, one.path, "").status, one)
	}
	s.c.Equal("[]", other.do("GET", "/api/characters", "").body)
	s.c.Contains(gm.do("GET", "/api/characters", "").body, "Mine")
	s.c.Equal(http.StatusOK, gm.do("GET", path, "").status)
	for _, one := range []struct{ method, path string }{
		{"GET", "/api/users"},
		{"POST", "/api/users"},
		{"POST", "/api/users/1/password"},
	} {
		body := credentials("New", password)
		s.c.Equal(http.StatusForbidden, owner.do(one.method, one.path, body).status, one)
		s.c.Equal(http.StatusUnauthorized, anonymous.do(one.method, one.path, body).status, one)
	}
	for _, one := range []struct{ method, path string }{
		{"GET", "/api/characters"},
		{"POST", "/api/characters"},
		{"POST", "/api/characters/new"},
		{"POST", "/api/password"},
	} {
		s.c.Equal(http.StatusUnauthorized, anonymous.do(one.method, one.path, "{}").status, one)
	}
	s.c.Equal(http.StatusNoContent, gm.do("DELETE", path, "").status)
}

func TestCrossOriginWritesAreRefused(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	rsp := gm.do("POST", "/api/characters", character("x"), "Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site")
	s.c.Equal(http.StatusForbidden, rsp.status)
	s.c.Equal("[]", gm.do("GET", "/api/characters", "").body)
}

func TestLoginLimit(t *testing.T) {
	s := newSite(t)
	s.player(s.gm(), "Jana")
	cl := s.client()
	for i := range 10 {
		s.c.Equal("bad_login", cl.do("POST", "/api/login", credentials("JANA", "wrong password")).errorCode(), i)
	}
	s.c.Equal("too_many_logins", cl.do("POST", "/api/login", credentials("Jana", password)).errorCode())
	s.c.Equal("bad_login", cl.do("POST", "/api/login", credentials("Nobody", password)).errorCode())
	s.c.Equal(http.StatusOK, cl.do("POST", "/api/login", credentials("GM", gmPassword)).status)
}

func TestPasswords(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	jana := s.player(gm, "Jana")
	s.c.Equal("name_taken", gm.do("POST", "/api/users", credentials("jana", password)).errorCode())
	phone := s.client()
	s.c.Equal(http.StatusOK, phone.do("POST", "/api/login", credentials("Jana", password)).status)
	s.c.Equal("bad_current_password",
		jana.do("POST", "/api/password", `{"current":"wrong","password":"new password"}`).errorCode())
	s.c.Equal(http.StatusNoContent,
		jana.do("POST", "/api/password", `{"current":"player password","password":"new password"}`).status)
	s.c.Equal(http.StatusOK, jana.do("GET", "/api/characters", "").status)
	s.c.Equal(http.StatusUnauthorized, phone.do("GET", "/api/characters", "").status)
	s.c.Equal(http.StatusNoContent, gm.do("POST", "/api/users/2/password", `{"password":"reset password"}`).status)
	s.c.Equal(http.StatusUnauthorized, jana.do("GET", "/api/characters", "").status)
	s.c.Equal(http.StatusOK, jana.do("POST", "/api/login", credentials("Jana", "reset password")).status)
	s.c.Equal(http.StatusNoContent, jana.do("POST", "/api/logout", "").status)
	s.c.Equal(http.StatusUnauthorized, jana.do("GET", "/api/characters", "").status)
}

func TestSessionCookie(t *testing.T) {
	s := newSite(t)
	s.gm()
	cl := s.client()
	cookie := cl.do("POST", "/api/login", credentials("GM", gmPassword), "X-Forwarded-Proto", "https").
		header.Get("Set-Cookie")
	for _, want := range []string{"HttpOnly", "Secure", "SameSite=Lax"} {
		s.c.Contains(cookie, want)
	}
}

func TestStaticFiles(t *testing.T) {
	s := newSite(t)
	cl := s.client()
	for _, path := range []string{"/", "/characters/1", "/index.html"} {
		rsp := cl.do("GET", path, "")
		s.c.Equal(http.StatusOK, rsp.status, path)
		s.c.Equal("<html>index</html>", rsp.body, path)
	}
	s.c.Equal("app", cl.do("GET", "/assets/app.js", "").body)
	s.c.Equal(http.StatusNotFound, cl.do("GET", "/assets/missing.js", "").status)
	s.c.Equal("not_found", cl.do("GET", "/api/missing", "").errorCode())
}

func TestConcurrentRequests(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			rsp := gm.do("POST", "/api/characters", character("x"))
			s.c.Equal(http.StatusCreated, rsp.status, rsp.body)
			cl := s.client()
			s.c.Equal(http.StatusOK, cl.do("POST", "/api/login", credentials("GM", gmPassword)).status)
			s.c.Equal(http.StatusOK, cl.do("GET", "/api/characters", "").status)
		})
	}
	wg.Wait()
}
