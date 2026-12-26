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
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/richardwilkes/gcs/v5/web/sheet"
	"github.com/richardwilkes/gcs/v5/web/store"
)

type opened struct {
	Character store.Character
	Sheet     sheet.Sheet
}

func (o *opened) hp() string {
	for _, one := range o.Sheet.Pools {
		if one.ID == "hp" {
			return one.Current
		}
	}
	return "none"
}

// open makes a request that must respond with a character.
func (cl *client) open(method, path, body string) *opened {
	rsp := cl.do(method, path, body)
	cl.c.Equal(http.StatusOK, rsp.status, rsp.body)
	var result opened
	cl.c.NoError(json.Unmarshal([]byte(rsp.body), &result))
	return &result
}

func hit(key string) string {
	return fmt.Sprintf(`{"key":%q,"edit":{"op":"pool","id":"hp","delta":-1}}`, key)
}

func version(o *opened) string {
	return fmt.Sprintf(`{"version":%d}`, o.Character.Version)
}

func TestEditAndUndo(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	player := s.player(gm, "Jana")
	original := character("Hero")
	path := fmt.Sprintf("/api/characters/%d", player.upload(original))
	first := player.open("GET", path, "")
	s.c.Equal(http.StatusNoContent, player.do("GET", fmt.Sprintf("%s?known=%d", path, first.Character.Version), "").status)
	s.c.False(first.Character.CanUndo)
	s.c.Equal("9", player.open("POST", path+"/edits", hit("a")).hp())
	second := gm.open("POST", path+"/edits", hit("b"))
	s.c.Equal("8", second.hp())
	s.c.True(second.Character.CanUndo)
	s.c.Equal("8", gm.open("GET", fmt.Sprintf("%s?known=%d", path, first.Character.Version), "").hp())

	stale := player.do("POST", path+"/undo", version(first))
	s.c.Equal(http.StatusConflict, stale.status)
	s.c.Equal("conflict", stale.errorCode())
	back := player.open("POST", path+"/undo", version(second))
	s.c.Equal("9", back.hp())
	back = player.open("POST", path+"/undo", version(back))
	s.c.Equal("10", back.hp())
	s.c.False(back.Character.CanUndo)
	s.c.True(back.Character.CanRedo)
	s.c.Equal(original, player.do("GET", path+"/file", "").body)
	s.c.Equal("conflict", player.do("POST", path+"/undo", version(back)).errorCode())
	s.c.Equal("9", player.open("POST", path+"/redo", version(back)).hp())

	renamed := player.open("POST", path+"/edits", `{"key":"c","edit":{"op":"profile","fields":{"name":"Zed"}}}`)
	s.c.Equal("Zed", renamed.Character.Name)
	s.c.Contains(player.do("GET", path+"/file", "").body, `"name": "Zed"`)
	s.c.Contains(player.do("POST", path+"/calculate", `{"calculator":"jump"}`).body, `"highJump"`)
	s.c.Equal("bad_number", player.do("POST", path+"/calculate", `{"calculator":"jump","inputs":{"runningStart":"x"}}`).errorCode())
	s.c.Equal("not_in_library", player.do("GET", path+"/export?template=x", "").errorCode())
	s.c.Equal("not_found", s.player(gm, "Other").do("GET", path+"/export?template=x", "").errorCode())
}

func TestEditIsNotRepeated(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	path := fmt.Sprintf("/api/characters/%d", gm.upload(character("Hero")))
	first := gm.open("POST", path+"/edits", hit("a"))
	again := gm.open("POST", path+"/edits", hit("a"))
	s.c.Equal("9", again.hp())
	s.c.Equal(first.Character.Version, again.Character.Version)
	gm.open("POST", path+"/edits", hit("other"))
	s.c.Equal("8", gm.open("POST", path+"/edits", hit("a")).hp())
	first = gm.open("GET", path, "")
	heal := gm.open("POST", path+"/edits", `{"key":"b","edit":{"op":"pool","id":"hp","delta":0}}`)
	s.c.Equal(first.Character.Version, heal.Character.Version)
}

func TestInvalidEditsChangeNothing(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	path := fmt.Sprintf("/api/characters/%d", gm.upload(character("Hero")))
	for body, want := range map[string]string{
		"":                       "invalid_request",
		`{"edit":{"op":"pool"}}`: "invalid_request",
		`{"key":"` + strings.Repeat("x", 65) + `","edit":{}}`: "invalid_request",
		`{"key":"a"}`: "bad_edit",
		`{"key":"a","edit":{"op":"pool","id":"x","delta":1}}`:            "gone",
		`{"key":"a","edit":{"op":"profile","fields":{"height":"tall"}}}`: "bad_length",
	} {
		s.c.Equal(want, gm.do("POST", path+"/edits", body).errorCode(), body)
	}
	s.c.Contains(gm.do("POST", path+"/edits",
		`{"key":"a","edit":{"op":"profile","fields":{"height":"tall"}}}`).body, `"field":"height"`)
	s.c.Equal(int64(1), gm.open("GET", path, "").Character.Version)
}

func TestNewCharacter(t *testing.T) {
	s := newSite(t)
	player := s.player(s.gm(), "Jana")
	s.c.Equal("bad_name", player.do("POST", "/api/characters/new", `{"key":"a","name":" ","points":"100"}`).errorCode())
	s.c.Equal("bad_number", player.do("POST", "/api/characters/new", `{"key":"a","name":"x","points":"x"}`).errorCode())
	s.c.Equal("invalid_request", player.do("POST", "/api/characters/new", `{"name":"x","points":"1"}`).errorCode())
	request := `{"key":"a","name":"Řehoř","points":"100","reason":"Start"}`
	rsp := player.do("POST", "/api/characters/new", request)
	s.c.Equal(rsp.body, player.do("POST", "/api/characters/new", request).body)
	s.c.Equal(http.StatusCreated, rsp.status, rsp.body)
	var c store.Character
	s.c.NoError(json.Unmarshal([]byte(rsp.body), &c))
	s.c.Equal("Řehoř", c.Name)
	created := player.open("GET", fmt.Sprintf("/api/characters/%d", c.ID), "")
	s.c.Equal("Jana", created.Sheet.Profile.Player)
	s.c.Equal("100", created.Sheet.Points.Total)
}

func TestConcurrentEditsAllCount(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	path := fmt.Sprintf("/api/characters/%d", gm.upload(character("Hero")))
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() { gm.open("POST", path+"/edits", hit(fmt.Sprint(i))) })
	}
	wg.Wait()
	s.c.Equal("4", gm.open("GET", path, "").hp())
}
