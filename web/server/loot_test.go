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
	"testing"
)

func TestLoot(t *testing.T) {
	s := newSite(t)
	gm := s.gm()
	player := s.player(gm, "Jana")
	s.c.Equal("forbidden", player.do("POST", "/api/loot/new", `{"key":"k","name":"Hoard"}`).errorCode())
	s.c.Equal(http.StatusCreated, gm.do("POST", "/api/loot/new", `{"key":"k","name":"Hoard"}`).status)
	s.c.Equal(http.StatusCreated, gm.do("POST", "/api/loot/new", `{"key":"k","name":"Hoard"}`).status)
	var list []struct{ ID int64 }
	s.c.NoError(json.Unmarshal([]byte(gm.do("GET", "/api/loot", "").body), &list))
	s.c.Equal(1, len(list))
	s.c.Equal("[]", gm.do("GET", "/api/characters", "").body)
	loot := fmt.Sprintf("/api/characters/%d", list[0].ID)
	opened := gm.open("POST", loot+"/edits", `{"key":"a","edit":{"op":"add","list":"other","fields":{"name":"Coin","quantity":"10"}}}`)
	coin := opened.Sheet.Other[0].ID

	s.c.Equal("[]", player.do("GET", "/api/loot", "").body)
	s.c.Equal("not_found", player.do("GET", loot, "").errorCode())
	hero := player.upload(character("Hero"))
	take := func(key, quantity string) string {
		return fmt.Sprintf(`{"key":%q,"from":%d,"to":%d,"list":"other","id":%q,"quantity":%q}`, key, list[0].ID, hero, coin, quantity)
	}
	s.c.Equal("not_found", player.do("POST", "/api/transfers", take("t", "4")).errorCode())
	s.c.Equal("forbidden", player.do("POST", fmt.Sprintf("/api/loot/%d/shared", list[0].ID), `{"shared":true}`).errorCode())
	s.c.Equal(http.StatusNoContent, gm.do("POST", fmt.Sprintf("/api/loot/%d/shared", list[0].ID), `{"shared":true}`).status)

	s.c.Contains(player.do("GET", "/api/loot", "").body, "Hoard")
	s.c.Equal("10", player.open("GET", loot, "").Sheet.Other[0].Quantity)
	s.c.Equal("not_found", player.do("POST", loot+"/edits", hit("a")).errorCode())
	s.c.Equal("not_found", player.do("DELETE", loot, "").errorCode())
	s.c.Equal("bad_number", player.do("POST", "/api/transfers", take("t", "11")).errorCode())
	s.c.Equal(http.StatusNoContent, player.do("POST", "/api/transfers", take("t", "4")).status)
	s.c.Equal(http.StatusNoContent, player.do("POST", "/api/transfers", take("t", "4")).status) // Sent again
	s.c.Equal("6", player.open("GET", loot, "").Sheet.Other[0].Quantity)
	sheet := player.open("GET", fmt.Sprintf("/api/characters/%d", hero), "").Sheet
	s.c.Equal("4", sheet.Carried[len(sheet.Carried)-1].Quantity)

	other := s.player(gm, "Petr")
	s.c.Equal("not_found", other.do("POST", "/api/transfers", take("u", "1")).errorCode())

	file := gm.do("GET", loot+"/file", "")
	s.c.Contains(file.body, `"description": "Coin"`)
	s.c.True(strings.Contains(file.header.Get("Content-Disposition"), "Hoard.loot"))
	s.c.Equal(http.StatusCreated, gm.do("POST", "/api/loot", file.body).status)
	s.c.Equal("invalid_file", gm.do("POST", "/api/loot", character("Hero")).errorCode())
}
