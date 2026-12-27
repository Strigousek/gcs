// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package sheet_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/richardwilkes/gcs/v5/web/sheet"
)

// details returns the parts of the item with the name.
func (g *game) details(list, name string) *sheet.Details {
	g.t.Helper()
	details, err := g.engine.Details(g.t.Context(), g.data, fmt.Appendf(nil, `{"list":%q,"id":%q}`, list, g.ids[name]))
	g.c.NoError(err)
	return details
}

// field returns a field of the details the way they are sent.
func (g *game) field(details *sheet.Details, name string) string {
	g.t.Helper()
	data, err := json.Marshal(details.Fields[name])
	g.c.NoError(err)
	return string(data)
}

func (g *game) setDetail(list, name, field, value string) {
	g.t.Helper()
	g.edit(fmt.Sprintf(`{"op":"edit","list":%q,"id":%q,"fields":{%q:%s}}`, list, g.ids[name], field, value))
}

func TestDetails(t *testing.T) {
	g := newGame(t)
	g.setDetail("traits", "Talent", "features", `[{"type":"attribute_bonus","attribute":"st","amount":"2","per_level":true}]`)
	g.c.Equal("14", g.sheet.Primary[0].Maximum)
	g.setDetail("traits", "Talent", "weapons", `[{"type":"melee_weapon","sv":1,"usage":"Bite","reach":"C,1","parry":"No",
		"damage":{"type":"cut","st":"thr","base":"-1"},"defaults":[{"type":"dx","modifier":-2}]}]`)
	g.c.True(len(g.sheet.Melee) > 0)
	bite := g.sheet.Melee[len(g.sheet.Melee)-1]
	g.c.Equal("Bite", bite.Usage)
	g.c.Equal("8", bite.Level)
	g.setDetail("traits", "Talent", "prereqs", `{"type":"prereq_list","all":true,"prereqs":[
		{"type":"attribute_prereq","has":true,"which":"iq","qualifier":{"compare":"at_least","qualifier":12}}]}`)
	details := g.details("traits", "Talent")
	g.c.Contains(g.field(details, "prereqs"), `"which":"iq"`)
	g.c.True(len(details.Attributes) > 4)
	g.c.True(len(details.Locations) > 4)
	// What was read changes nothing when it is written back.
	for _, name := range []string{"features", "weapons", "prereqs", "modifierTree"} {
		_, data, err := g.engine.Edit(t.Context(), g.data, fmt.Appendf(nil,
			`{"op":"edit","list":"traits","id":%q,"fields":{%q:%s}}`, g.ids["Talent"], name, g.field(details, name)))
		g.c.NoError(err)
		g.c.Equal("", string(data), name)
	}
	g.setDetail("traits", "Talent", "prereqs", `{"all":true}`)
	g.c.NotContains(string(g.data), "attribute_prereq")
}

func TestSwitch(t *testing.T) {
	g := newGame(t)
	g.setDetail("traits", "Talent", "features", `[{"type":"attribute_bonus","attribute":"st","amount":2,"switchable":true}]`)
	g.c.Equal("10", g.sheet.Primary[0].Maximum)
	g.setDetail("traits", "Talent", "switchedOn", "true")
	g.c.Equal("12", g.sheet.Primary[0].Maximum)
}

func TestDetailsOfModifiers(t *testing.T) {
	g := newGame(t)
	g.setDetail("traits", "Luck", "modifierTree", `[
		{"name":"Group","type":"modifier_container","children":[{"name":"Wide","type":"modifier","cost_adj":"+100%",
			"features":[{"type":"attribute_bonus","attribute":"iq","amount":1}]}]},
		{"name":"Limited","type":"modifier","cost_adj":"-50%","disabled":true}]`)
	g.c.Equal("20", g.sheet.Traits[1].Points)
	g.c.Equal("11", g.sheet.Primary[2].Maximum)
	g.setDetail("carried", "Arrows", "modifierTree", `[{"name":"Fine","cost":"+10","cost_type":"to_original_cost"}]`)
	g.c.Contains(g.field(g.details("carried", "Arrows"), "modifierTree"), "Fine")
}

func TestDetailsOfSkills(t *testing.T) {
	g := newGame(t)
	g.setDetail("skills", "Sword", "defaults", `[{"type":"dx","modifier":-5}]`)
	g.c.Contains(string(g.data), `"modifier": -5`)
	g.edit(`{"op":"add","list":"skills","technique":true,"fields":{"name":"Feint","difficulty":"h","points":"2",
		"technique":{"default":{"type":"skill","name":{"compare":"is","qualifier":"Sword"},"modifier":-2},"limit":0}}}`)
	feint := g.sheet.Skills[len(g.sheet.Skills)-1]
	g.c.Equal("Feint", feint.Name)
	g.c.Contains(string(g.data), `"limit": 0`)
	g.rejects("bad_edit", "", `{"op":"add","list":"traits","technique":true}`)
}

func TestInvalidDetails(t *testing.T) {
	g := newGame(t)
	set := `{"op":"edit","list":"traits","id":"` + g.ids["Talent"] + `","fields":{%q:%s}}`
	g.rejects("bad_detail", "features", fmt.Sprintf(set, "features", `[{"type":"attribute_bonus","amount":"much"}]`))
	g.rejects("bad_detail", "weapons", fmt.Sprintf(set, "weapons", `[null]`))
	g.rejects("bad_detail", "prereqs", fmt.Sprintf(set, "prereqs", `null`))
	g.rejects("bad_weapon", "weapons", fmt.Sprintf(set, "weapons",
		`[{"type":"ranged_weapon","damage":{"type":"cr"},"range":"far"}]`))
	g.rejects("bad_edit", "defaults", fmt.Sprintf(set, "defaults", `[]`))
}

func TestPortrait(t *testing.T) {
	g := newGame(t)
	const pixel = "R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"
	g.edit(`{"op":"portrait","value":"` + pixel + `"}`)
	g.c.Equal("data:image/gif;base64,"+pixel, g.sheet.Profile.Portrait)
	g.rejects("bad_image", "", `{"op":"portrait","value":"aGVsbG8="}`)
	g.edit(`{"op":"portrait","value":""}`)
	g.c.Equal("", g.sheet.Profile.Portrait)
}
