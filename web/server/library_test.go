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
	"os"
	"path/filepath"
	"testing"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/web/sheet"
)

func TestLibrary(t *testing.T) {
	s := newSite(t)
	luck := gurps.NewTrait(nil, nil, false)
	luck.Name = "Luck"
	s.c.NoError(os.Mkdir(filepath.Join(s.libraryDir, "Basic Set"), 0o700))
	s.c.NoError(gurps.SaveTraits([]*gurps.Trait{luck}, filepath.Join(s.libraryDir, "Basic Set", "a.adq")))
	s.library.Open(t.Context())
	s.c.Equal("unauthorized", s.client().do("GET", "/api/library/items?list=traits&q=luck", "").errorCode())
	gm := s.gm()
	player := s.player(gm, "Jana")
	s.c.Equal("forbidden", player.do("POST", "/api/library/update", "{}").errorCode())
	s.c.Equal(http.StatusAccepted, gm.do("POST", "/api/library/update", "{}").status)
	s.c.Contains(player.do("GET", "/api/library", "").body, `"books":["Basic Set"]`)

	var found struct {
		Items []sheet.LibraryItem
		Total int
	}
	rsp := player.do("GET", "/api/library/items?list=traits&q=luck", "")
	s.c.NoError(json.Unmarshal([]byte(rsp.body), &found))
	s.c.Equal(1, found.Total)
	s.c.Equal("Luck", found.Items[0].Name)

	path := fmt.Sprintf("/api/characters/%d", player.upload(character("Hero")))
	take := fmt.Sprintf(`{"op":"take","list":"traits","file":%q,"id":%q}`, found.Items[0].File, found.Items[0].ID)
	s.c.Contains(player.do("POST", path+"/parts", take).body, `"name":"Luck"`)
	s.c.Equal("not_found", s.player(gm, "Petr").do("POST", path+"/parts", take).errorCode())
	s.c.Equal("invalid_request", player.do("POST", path+"/parts", "x").errorCode())
	s.c.Equal("not_in_library", player.do("POST", path+"/parts", `{"op":"take","list":"traits"}`).errorCode())
	edit := fmt.Sprintf(`{"key":"a","edit":%s}`, take)
	after := player.open("POST", path+"/edits", edit)
	s.c.Equal("Luck", after.Sheet.Traits[len(after.Sheet.Traits)-1].Name)
	s.c.Equal(len(after.Sheet.Traits), len(player.open("POST", path+"/edits", edit).Sheet.Traits))
	s.c.Equal(len(after.Sheet.Traits)-1, len(player.open("POST", path+"/undo", version(after)).Sheet.Traits))
}
